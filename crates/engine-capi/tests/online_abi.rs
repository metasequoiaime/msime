//! G3 真实 C 入口：查询与 runtime 对照，覆盖配置时效、候选/翻译、语音、旧宿主云响应 golden 和边界拒绝。
#![allow(unsafe_code)]

#[path = "../src/input/test_support.rs"]
mod support;
use msime_engine_capi::*;
use msime_engine_runtime::lifecycle::CommitOrigin;
use msime_engine_runtime::session::{
    actions,
    online::{PendingTranslation, TranslationRows},
    standalone::{SessionUse, StandaloneSession},
};
use serde_json::{json, Value};
use std::ffi::{c_char, CStr};
use std::mem::size_of;
use std::ptr::{null, null_mut};
use std::sync::{Mutex, MutexGuard};

static SERIAL: Mutex<()> = Mutex::new(());
#[path = "online/ai_credential.rs"]
mod ai_credential;
fn serial() -> MutexGuard<'static, ()> {
    SERIAL.lock().unwrap_or_else(|error| error.into_inner())
}
struct Input {
    raw: *mut msime_engine_input,
    oracle: StandaloneSession,
    fixture: support::Fixture,
}
#[derive(Debug)]
struct Answer {
    applied: bool,
    commit: String,
    source: u32,
    status: u32,
}
fn result() -> msime_engine_input_result {
    let mut result: msime_engine_input_result = unsafe { std::mem::zeroed() };
    result.struct_size = size_of::<msime_engine_input_result>() as u32;
    result
}
unsafe fn owned(text: *mut c_char) -> String {
    assert!(!text.is_null());
    let value = unsafe { CStr::from_ptr(text) }.to_str().unwrap().to_owned();
    unsafe { msime_engine_string_free(text) };
    value
}
fn answer(result: &msime_engine_input_result) -> Answer {
    let commit = if result.commit.ptr.is_null() {
        String::new()
    } else {
        let bytes =
            unsafe { std::slice::from_raw_parts(result.commit.ptr.cast(), result.commit.len) };
        std::str::from_utf8(bytes).unwrap().to_owned()
    };
    Answer {
        applied: result.answer != 0,
        commit,
        source: result.commit_source,
        status: result.status,
    }
}
fn normalize_sessions(value: &mut Value) {
    match value {
        Value::Object(object) => {
            for (name, value) in object {
                if name == "session" || name == "session_id" {
                    *value = json!(0);
                } else {
                    normalize_sessions(value);
                }
            }
        }
        Value::Array(array) => array.iter_mut().for_each(normalize_sessions),
        _ => {}
    }
}
impl Input {
    fn new(edit: impl FnOnce(&mut support::Fixture)) -> Self {
        let mut fixture = support::Fixture::new();
        let preferences = &mut fixture.document["preferences"]["doc"]["preferences"];
        preferences["cloud_candidates"] = json!(true);
        preferences["cloud_candidate_provider"]["cache_enabled"] = json!(false);
        preferences["ai_assistant"]["enabled"] = json!(true);
        preferences["ai_assistant"]["endpoint"] = json!("https://fixture.invalid/private-endpoint");
        preferences["ai_assistant"]["model"] = json!("synthetic-model");
        preferences["candidate_translations"] = json!(true);
        preferences["candidate_english_gloss"] = json!(true);
        preferences["candidate_translation_scope"] = json!("all");
        edit(&mut fixture);
        let document = fixture.document.to_string();
        let mut raw = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(document.as_ptr().cast(), document.len(), &mut raw) },
            MSIME_ENGINE_OK
        );
        let (mut oracle, _) =
            StandaloneSession::open(document.as_bytes(), SessionUse::Input).unwrap();
        oracle.focus(true).unwrap();
        let field = msime_engine_field {
            struct_size: size_of::<msime_engine_field>() as u32,
            op: MSIME_ENGINE_FOCUS,
            traits: 0,
        };
        assert_eq!(
            unsafe { msime_engine_input_focus(raw, &field, null_mut()) },
            MSIME_ENGINE_OK
        );
        Self {
            raw,
            oracle,
            fixture,
        }
    }
    fn standard() -> Self {
        Self::new(|_| {})
    }
    fn type_text(&mut self, text: &str) {
        for c in text.bytes() {
            let event = msime_engine_key_event {
                struct_size: size_of::<msime_engine_key_event>() as u32,
                kind: MSIME_ENGINE_INPUT_KEY_CHAR,
                codepoint: u32::from(c),
                modifiers: 0,
                press: 0,
                caps_lock: 0,
                context_before: 0,
                geometry_id: 0,
                x: 0.0,
                y: 0.0,
            };
            assert_eq!(
                unsafe { msime_engine_input_key(self.raw, &event, null_mut()) },
                MSIME_ENGINE_OK
            );
            self.oracle
                .dispatch(actions::character(c, c.is_ascii_uppercase()), None)
                .unwrap();
        }
    }
    fn pending(&self, kind: u32) -> Value {
        let mut text = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_pending_query(self.raw, kind, &mut text) },
            MSIME_ENGINE_OK
        );
        serde_json::from_str(&unsafe { owned(text) }).unwrap()
    }
    fn view(&self) -> Value {
        let mut text = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_view_json(self.raw, &mut text) },
            MSIME_ENGINE_OK
        );
        serde_json::from_str(&unsafe { owned(text) }).unwrap()
    }
    fn cloud_provider(&self) -> Value {
        self.fixture.document["preferences"]["doc"]["preferences"]["cloud_candidate_provider"]
            .clone()
    }
    fn apply_text(&self, generation: u64, kind: u32, text: &str) -> (i32, Answer) {
        let mut output = result();
        let code = unsafe {
            msime_engine_input_apply_online(
                self.raw,
                generation,
                kind,
                text.as_ptr().cast(),
                text.len(),
                &mut output,
            )
        };
        (code, answer(&output))
    }
    fn apply(&self, generation: u64, kind: u32, document: Value) -> Answer {
        let (code, output) = self.apply_text(generation, kind, &document.to_string());
        assert_eq!(
            code,
            MSIME_ENGINE_OK,
            "{}",
            unsafe { CStr::from_ptr(msime_engine_last_error()) }.to_string_lossy()
        );
        output
    }
    fn clear(&self, kind: u32) -> Answer {
        let mut output = result();
        assert_eq!(
            unsafe { msime_engine_input_clear_online(self.raw, kind, &mut output) },
            MSIME_ENGINE_OK
        );
        answer(&output)
    }
    fn reload(&mut self, edit: impl FnOnce(&mut Value)) {
        let envelope = &mut self.fixture.document["preferences"]["doc"];
        let revision = envelope["revision"].as_u64().unwrap() + 1;
        envelope["revision"] = json!(revision);
        edit(&mut envelope["preferences"]);
        let document = envelope.to_string();
        assert_eq!(
            unsafe {
                msime_engine_input_reload(self.raw, document.as_ptr().cast(), document.len())
            },
            MSIME_ENGINE_OK,
            "{}",
            unsafe { CStr::from_ptr(msime_engine_last_error()) }.to_string_lossy()
        );
    }
}
impl Drop for Input {
    fn drop(&mut self) {
        assert_eq!(
            unsafe { msime_engine_input_free(self.raw) },
            MSIME_ENGINE_OK
        );
    }
}

#[test]
fn all_five_pending_kinds_match_runtime_without_provider_descriptors() {
    let _serial = serial();
    let mut input = Input::standard();
    assert!(input.pending(MSIME_ENGINE_ONLINE_CLOUD).is_null());
    input.type_text("nihao");
    for kind in [MSIME_ENGINE_ONLINE_CLOUD, MSIME_ENGINE_ONLINE_AI] {
        let mut actual = input.pending(kind);
        let mut expected =
            serde_json::to_value(input.oracle.pending_online_document().unwrap()).unwrap();
        normalize_sessions(&mut actual);
        normalize_sessions(&mut expected);
        assert_eq!(actual, expected);
        assert_eq!(actual["ai_config_id"].as_str().unwrap().len(), 64);
        for forbidden in [
            "cloud_request",
            "ai_assistant",
            "endpoint",
            "private-endpoint",
            "synthetic-model",
        ] {
            assert!(!actual.to_string().contains(forbidden), "{forbidden}");
        }
        let pending = input
            .oracle
            .input()
            .pending_online_query()
            .unwrap()
            .unwrap();
        assert_eq!(actual["query_text"], pending.query.query_text);
        assert_eq!(actual["cloud_candidates"], pending.cloud_candidates);
    }
    let PendingTranslation::Page(page) = input.oracle.input().pending_translation().unwrap() else {
        panic!("page query expected")
    };
    let TranslationRows::All {
        candidates,
        translate,
    } = page.rows
    else {
        panic!("all rows expected")
    };
    assert!(translate);
    for kind in [MSIME_ENGINE_ONLINE_TRANSLATION, MSIME_ENGINE_ONLINE_GLOSS] {
        let query = input.pending(kind);
        assert_eq!(query["generation"], page.generation);
        assert_eq!(
            query["target_languages"],
            serde_json::to_value(&page.target_languages).unwrap()
        );
        assert_eq!(query["english_gloss"], page.english_gloss);
        assert_eq!(
            query["candidates"],
            candidates
                .iter()
                .map(|row| json!({"text":row.text,"source":row.source}))
                .collect::<Value>()
        );
        assert!(!query.to_string().contains("provider"));
    }
    assert_eq!(
        input.pending(MSIME_ENGINE_ONLINE_VOICE),
        json!({"generation":input.oracle.voice_start().unwrap()})
    );
}

#[test]
fn highlighted_translation_and_explicit_command_use_runtime_rows() {
    let _serial = serial();
    let mut input = Input::new(|fixture| {
        fixture.document["preferences"]["doc"]["preferences"]["candidate_translation_scope"] =
            json!("highlighted")
    });
    input.type_text("nihao");
    let PendingTranslation::Page(page) = input.oracle.pending_translation().unwrap() else {
        panic!("page query expected")
    };
    let TranslationRows::Highlighted { highlighted, gloss } = page.rows else {
        panic!("highlighted query expected")
    };
    let highlighted = highlighted.unwrap();
    assert_eq!(
        input.pending(MSIME_ENGINE_ONLINE_TRANSLATION)["candidates"],
        json!([{"text":highlighted.text,"source":highlighted.source}])
    );
    assert_eq!(
        input.pending(MSIME_ENGINE_ONLINE_GLOSS)["candidates"]
            .as_array()
            .unwrap()
            .len(),
        gloss.len()
    );
    drop(input);
    let mut input = Input::new(|fixture| {
        fixture.document["preferences"]["doc"]["preferences"]["local_modes"]["command"] =
            json!(true)
    });
    input.type_text("/fyhello");
    let PendingTranslation::Command(command) = input.oracle.pending_translation().unwrap() else {
        panic!("command query expected")
    };
    let query = input.pending(MSIME_ENGINE_ONLINE_TRANSLATION);
    assert_eq!(query["generation"], command.generation);
    assert_eq!(query["candidates"][0]["text"], command.text);
    assert_eq!(query["sentence"], true);
    assert!(input.pending(MSIME_ENGINE_ONLINE_GLOSS).is_null());
}

#[test]
fn single_list_resolve_and_clear_keep_sources_separate() {
    let _serial = serial();
    let mut input = Input::standard();
    input.type_text("nihaoshijie");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    assert!(
        input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_CLOUD,
                json!({"op":"candidate","query":query,"source":0,"candidate":"合成云候选"})
            )
            .applied
    );
    assert!(input.view()["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["text"] == "合成云候选" && row["source"] == 2));
    let query = input.pending(MSIME_ENGINE_ONLINE_AI);
    let generation = query["generation"].as_u64().unwrap();
    assert!(input.apply(generation, MSIME_ENGINE_ONLINE_AI, json!({"op":"candidates","query":query,"source":1,"candidates":["合成 AI 一","合成 AI 二"]})).applied);
    assert!(input.view()["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["text"] == "合成 AI 一" && row["source"] == 3));
    let query = input.pending(MSIME_ENGINE_ONLINE_AI);
    let generation = query["generation"].as_u64().unwrap();
    let before = input.view();
    assert!(
        !input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_AI,
                json!({"op":"resolve","query":query})
            )
            .applied
    );
    assert_eq!(input.view(), before);
    assert!(input.clear(MSIME_ENGINE_ONLINE_CLOUD).applied);
    let view = input.view();
    assert!(!view["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["source"] == 2));
    assert!(view["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["source"] == 3));
    input.clear(MSIME_ENGINE_ONLINE_AI);
    assert!(!input.view()["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["source"] == 3));
}

#[test]
fn stale_queries_and_disagreeing_generations_never_apply() {
    let _serial = serial();
    let mut input = Input::standard();
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    let document = json!({"op":"candidate","query":query,"candidate":"过时合成候选"});
    assert_eq!(
        input
            .apply_text(
                generation + 1,
                MSIME_ENGINE_ONLINE_CLOUD,
                &document.to_string()
            )
            .0,
        MSIME_ENGINE_STALE
    );
    input.type_text("s");
    let before = input.view();
    assert!(
        !input
            .apply(generation, MSIME_ENGINE_ONLINE_CLOUD, document)
            .applied
    );
    assert_eq!(input.view(), before);
}

#[test]
fn custom_cloud_uses_existing_internal_codec_without_exposing_its_descriptor() {
    let _serial = serial();
    let mut input = Input::new(|fixture| {
        let provider =
            &mut fixture.document["preferences"]["doc"]["preferences"]["cloud_candidate_provider"];
        provider["source"] = json!("custom");
        provider["endpoint"] = json!("https://custom.invalid/secret-path?q={query}");
        provider["headers_json"] = json!("{\"X-Synthetic-Secret\":\"synthetic-secret\"}");
        provider["response_format"] = json!("candidates");
    });
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    for forbidden in [
        "custom.invalid",
        "secret-path",
        "headers",
        "synthetic-secret",
        "cloud_request",
    ] {
        assert!(!query.to_string().contains(forbidden));
    }
    let generation = query["generation"].as_u64().unwrap();
    let provider_json = input.cloud_provider();
    assert!(input.apply(generation, MSIME_ENGINE_ONLINE_CLOUD, json!({"op":"cloud_response","query":query,"provider_json":provider_json,"body":"{\"candidates\":[{\"text\":\"自定义合成云\"}]}"})).applied);
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    input.reload(|preferences| {
        preferences["cloud_candidate_provider"]["endpoint"] =
            json!("https://changed.invalid/?q={query}")
    });
    let before = input.view();
    assert!(!input.apply(generation, MSIME_ENGINE_ONLINE_CLOUD, json!({"op":"cloud_response","query":query,"provider_json":provider_json,"body":"{\"candidates\":[{\"text\":\"过时合成云\"}]}"})).applied);
    assert_eq!(input.view(), before);
}

#[test]
fn ai_configuration_identity_tracks_every_field_without_using_preferences_revision() {
    let _serial = serial();
    for (field, value) in [
        ("provider", "openai"),
        ("endpoint", "https://changed.invalid"),
        ("model", "changed-model"),
        ("prompt_id", "custom_2"),
        ("prompt_custom_1", "changed prompt"),
        ("thinking", "high"),
    ] {
        let mut input = Input::standard();
        input.type_text("nihaoshijie");
        let query = input.pending(MSIME_ENGINE_ONLINE_AI);
        let generation = query["generation"].as_u64().unwrap();
        // 直接验证 runtime 的同代次配置变化：完整偏好 reload 本身可以推进候选代次，这里不把它误称为同代次的外部 C 场景。
        let internal_query = input.oracle.pending_online_document().unwrap().unwrap();
        let internal_generation = input.oracle.input().runtime.generation();
        let mut config =
            serde_json::to_value(input.oracle.input().ai_provider_config().unwrap()).unwrap();
        config[field] = json!(value);
        input.oracle.input_mut().ai_provider_cache = Some(serde_json::from_value(config).unwrap());
        assert_eq!(
            input.oracle.input().runtime.generation(),
            internal_generation
        );
        assert!(
            input
                .oracle
                .restore_online_document(internal_query, 1, None)
                .unwrap()
                .is_none(),
            "{field}"
        );
        input.reload(|preferences| preferences["ai_assistant"][field] = json!(value));
        let document = json!({"op":"candidate","query":query,"candidate":"过时 AI"}).to_string();
        assert_eq!(
            input
                .apply_text(generation, MSIME_ENGINE_ONLINE_AI, &document)
                .0,
            MSIME_ENGINE_STALE,
            "{field}"
        );
    }
    let mut input = Input::standard();
    input.type_text("nihaoshijie");
    let query = input.pending(MSIME_ENGINE_ONLINE_AI);
    let generation = query["generation"].as_u64().unwrap();
    input.reload(|_| {});
    let current = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert_eq!(current["generation"], generation);
    assert_eq!(current["ai_config_id"], query["ai_config_id"]);
    assert!(
        input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_AI,
                json!({"op":"candidate","query":query,"candidate":"仍适用 AI"})
            )
            .applied
    );
}

#[test]
fn stale_composition_cloud_body_updates_codec_cache_before_runtime_refuses_it() {
    let _serial = serial();
    let mut input = Input::new(|fixture| {
        let provider =
            &mut fixture.document["preferences"]["doc"]["preferences"]["cloud_candidate_provider"];
        provider["source"] = json!("custom");
        provider["endpoint"] = json!("https://stale-body-fixture.invalid/?q={query}");
        provider["response_format"] = json!("candidates");
        provider["cache_enabled"] = json!(true);
    });
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    input.type_text("s");
    let before = input.view();
    assert!(!input.apply(generation, MSIME_ENGINE_ONLINE_CLOUD, json!({"op":"cloud_response","query":query,"provider_json":input.cloud_provider(),"body":"{\"candidates\":[{\"text\":\"过时但可缓存合成\"}]}"})).applied);
    assert_eq!(input.view(), before);
    let config = serde_json::from_value(
        input.fixture.document["preferences"]["doc"]["preferences"]["cloud_candidate_provider"]
            .clone(),
    )
    .unwrap();
    let descriptor = msime_engine_runtime::codec::cloud_candidates::build_request(
        &config,
        query["query_text"].as_str().unwrap(),
        false,
    )
    .unwrap();
    assert!(descriptor
        .cached_response
        .unwrap()
        .contains("过时但可缓存合成"));
}

#[test]
fn english_cloud_keeps_google_disabled_and_custom_codec_inside_the_library() {
    let _serial = serial();
    for custom in [false, true] {
        let mut input = Input::new(|fixture| {
            let preferences = &mut fixture.document["preferences"]["doc"]["preferences"];
            preferences["english_online_candidates"] = json!(true);
            if custom {
                let provider = &mut preferences["cloud_candidate_provider"];
                provider["source"] = json!("custom");
                provider["endpoint"] = json!("https://english-fixture.invalid/?q={query}");
                provider["response_format"] = json!("candidates");
            }
        });
        assert_eq!(
            unsafe {
                msime_engine_input_set_mode(
                    input.raw,
                    MSIME_ENGINE_INPUT_MODE_ENGLISH,
                    1,
                    null_mut(),
                )
            },
            MSIME_ENGINE_OK
        );
        input.oracle.set_english_mode(true).unwrap();
        input.type_text("he");
        let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
        assert_eq!(query["mode"], "english");
        assert_eq!(query["cloud_candidates"], custom);
        assert!(!query.to_string().contains("english-fixture.invalid"));
        let generation = query["generation"].as_u64().unwrap();
        let result = input.apply(generation, MSIME_ENGINE_ONLINE_CLOUD, json!({"op":"cloud_response","query":query,"provider_json":input.cloud_provider(),"body":"{\"candidates\":[{\"text\":\"Helpful\"}]}"}));
        assert_eq!(result.applied, custom);
    }
}

#[test]
fn translations_glosses_and_empty_clear_keep_runtime_generation_rules() {
    let _serial = serial();
    let mut input = Input::standard();
    input.type_text("nihao");
    let generation = input.view()["generation"].as_u64().unwrap();
    let text = input.view()["candidates"][0]["text"]
        .as_str()
        .unwrap()
        .to_owned();
    assert!(
        input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_TRANSLATION,
                json!([{"text":text,"translation":"synthetic translation"}])
            )
            .applied
    );
    assert!(input.view()["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["text"] == text && row["translation"] == "synthetic translation"));
    let generation = input.view()["generation"].as_u64().unwrap();
    assert!(
        input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_GLOSS,
                json!([{"text":text,"translation":"synthetic gloss"}])
            )
            .applied
    );
    assert!(input.view().to_string().contains("synthetic gloss"));
    input.clear(MSIME_ENGINE_ONLINE_GLOSS);
    assert!(!input.view().to_string().contains("synthetic gloss"));
    let generation = input.view()["generation"].as_u64().unwrap();
    input.type_text("s");
    let before = input.view();
    assert!(
        !input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_TRANSLATION,
                json!([{"text":text,"translation":"stale translation"}])
            )
            .applied
    );
    assert_eq!(input.view(), before);
}

#[test]
fn voice_start_apply_and_cancel_return_exact_text_without_rewriting_composition() {
    let _serial = serial();
    let mut input = Input::standard();
    input.type_text("nihao");
    let before = input.view();
    let old = input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"]
        .as_u64()
        .unwrap();
    let current = input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"]
        .as_u64()
        .unwrap();
    assert!(current > old);
    assert!(
        !input
            .apply(old, MSIME_ENGINE_ONLINE_VOICE, json!({"text":"旧语音"}))
            .applied
    );
    let text = "合成语音 ASCII 123";
    let output = input.apply(current, MSIME_ENGINE_ONLINE_VOICE, json!({"text":text}));
    assert!(output.applied);
    assert_eq!(output.commit, text);
    assert_eq!(output.source, CommitOrigin::SchemeText as u32);
    assert_ne!(output.status & MSIME_ENGINE_INPUT_HAS_COMMIT, 0);
    assert_eq!(input.view(), before);
    assert!(
        !input
            .apply(current, MSIME_ENGINE_ONLINE_VOICE, json!({"text":text}))
            .applied
    );
    let cancelled = input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"]
        .as_u64()
        .unwrap();
    input.clear(MSIME_ENGINE_ONLINE_VOICE);
    assert!(
        !input
            .apply(
                cancelled,
                MSIME_ENGINE_ONLINE_VOICE,
                json!({"text":"取消后语音"})
            )
            .applied
    );
    let next = input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"]
        .as_u64()
        .unwrap();
    assert!(next > cancelled);
    assert!(
        !input
            .apply(next, MSIME_ENGINE_ONLINE_VOICE, json!({"text":""}))
            .applied
    );
    assert!(
        input
            .apply(next, MSIME_ENGINE_ONLINE_VOICE, json!({"text":"新语音"}))
            .applied
    );
}

#[test]
fn cloud_body_matches_the_recorded_host_view() {
    let _serial = serial();
    let scenario: Value = serde_json::from_str(include_str!(
        "../../host-api/tests/golden/scenarios/online_cloud_response_body.json"
    ))
    .unwrap();
    let expected: Value = serde_json::from_str(include_str!(
        "../../host-api/tests/golden/expected/online_cloud_response_body.json"
    ))
    .unwrap();
    let mut input = Input::new(|fixture| {
        for directory in ["resources", "dictionaries"] {
            for (name, sql) in scenario["fixture"]["databases"].as_object().unwrap() {
                let file = fixture.root.path().join(directory).join(name);
                std::fs::remove_file(&file).unwrap();
                rusqlite::Connection::open(file)
                    .unwrap()
                    .execute_batch(sql.as_str().unwrap())
                    .unwrap();
            }
        }
        for (file, text) in scenario["fixture"]["files"].as_object().unwrap() {
            std::fs::write(fixture.root.path().join(file), text.as_str().unwrap()).unwrap();
        }
        let preferences = &mut fixture.document["preferences"]["doc"]["preferences"];
        for (key, value) in scenario["options"]["preferences"].as_object().unwrap() {
            preferences[key] = value.clone();
        }
        preferences["ai_assistant"]["enabled"] = json!(false);
    });
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    let before = input.view();
    assert!(
        !input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_CLOUD,
                json!({"op":"cloud_response","query":query,"provider_json":input.cloud_provider(),"body":"not json"})
            )
            .applied
    );
    assert_eq!(input.view(), before);
    assert!(input.apply(generation, MSIME_ENGINE_ONLINE_CLOUD, json!({"op":"cloud_response","query":query,"provider_json":input.cloud_provider(),"body":"[\"SUCCESS\", [[\"nihao\", [\"你好\"]]]]"})).applied);
    let mut actual = input.view();
    normalize_sessions(&mut actual);
    let expected = &expected["steps"]
        .as_array()
        .unwrap()
        .iter()
        .filter(|step| step["op"] == "apply_cloud_response")
        .nth(1)
        .unwrap()["view"];
    assert_eq!(&actual, expected);
}

#[test]
fn bad_documents_duplicate_fields_and_payload_limits_do_not_consume_voice() {
    let _serial = serial();
    let input = Input::standard();
    let generation = input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"]
        .as_u64()
        .unwrap();
    for text in [
        "{",
        "null",
        "[]",
        "{\"text\":3}",
        "{\"text\":\"a\",\"text\":\"b\"}",
        "{\"text\":\"a\",\"unknown\":true}",
    ] {
        assert_eq!(
            input
                .apply_text(generation, MSIME_ENGINE_ONLINE_VOICE, text)
                .0,
            MSIME_ENGINE_INVALID_ARGUMENT,
            "{text}"
        );
    }
    let too_long = json!({"text":"a".repeat(65537)}).to_string();
    assert_eq!(
        input
            .apply_text(generation, MSIME_ENGINE_ONLINE_VOICE, &too_long)
            .0,
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    let invalid_utf8 = [0xffu8];
    assert_eq!(
        unsafe {
            msime_engine_input_apply_online(
                input.raw,
                generation,
                MSIME_ENGINE_ONLINE_VOICE,
                invalid_utf8.as_ptr().cast(),
                1,
                null_mut(),
            )
        },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        unsafe {
            msime_engine_input_apply_online(
                input.raw,
                generation,
                MSIME_ENGINE_ONLINE_VOICE,
                null(),
                0,
                null_mut(),
            )
        },
        MSIME_ENGINE_NULL
    );
    assert_eq!(
        unsafe {
            msime_engine_input_apply_online(
                input.raw,
                generation,
                MSIME_ENGINE_ONLINE_VOICE,
                c"{}".as_ptr(),
                1_048_577,
                null_mut(),
            )
        },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    let mut short = [3u32, 0x55555555];
    let text = json!({"text":"布局失败后仍可用"}).to_string();
    assert_eq!(
        unsafe {
            msime_engine_input_apply_online(
                input.raw,
                generation,
                MSIME_ENGINE_ONLINE_VOICE,
                text.as_ptr().cast(),
                text.len(),
                short.as_mut_ptr().cast(),
            )
        },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(short[1], 0x55555555);
    assert!(
        input
            .apply(
                generation,
                MSIME_ENGINE_ONLINE_VOICE,
                json!({"text":"布局失败后仍可用"})
            )
            .applied
    );
}

#[test]
fn unknown_operations_sources_and_nested_query_fields_are_rejected() {
    let _serial = serial();
    let mut input = Input::standard();
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    for document in [
        json!({"op":"candidate","query":query,"source":1,"candidate":"合成"}),
        json!({"op":"candidate","query":query,"candidate":"合成","body":"wrong"}),
        json!({"op":"resolve","query":query,"unknown":true}),
    ] {
        assert_eq!(
            input
                .apply_text(generation, MSIME_ENGINE_ONLINE_CLOUD, &document.to_string())
                .0,
            MSIME_ENGINE_INVALID_ARGUMENT
        );
    }
    assert_eq!(
        input
            .apply_text(generation, MSIME_ENGINE_ONLINE_CLOUD, "{\"op\":\"future\"}")
            .0,
        MSIME_ENGINE_UNSUPPORTED
    );
    assert_eq!(
        input.apply_text(generation, 99, "{}").0,
        MSIME_ENGINE_UNSUPPORTED
    );
    let mut modified = query.clone();
    modified["cloud_request"] = json!({"url":"https://forbidden.invalid"});
    assert_eq!(
        input
            .apply_text(
                generation,
                MSIME_ENGINE_ONLINE_CLOUD,
                &json!({"op":"candidate","query":modified,"candidate":"合成"}).to_string()
            )
            .0,
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    let query_text = query.to_string();
    let duplicate = format!("{{\"op\":\"candidate\",\"query\":{query_text},\"query\":{query_text},\"candidate\":\"合成\"}}");
    assert_eq!(
        input
            .apply_text(generation, MSIME_ENGINE_ONLINE_CLOUD, &duplicate)
            .0,
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    let duplicate = format!(
        "{{\"op\":\"candidate\",\"query\":{},\"candidate\":\"合成\"}}",
        query_text.replacen('{', "{\"generation\":1,", 1)
    );
    assert_eq!(
        input
            .apply_text(generation, MSIME_ENGINE_ONLINE_CLOUD, &duplicate)
            .0,
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        unsafe {
            msime_engine_input_pending_query(input.raw, MSIME_ENGINE_ONLINE_VOICE, null_mut())
        },
        MSIME_ENGINE_NULL
    );
    assert_eq!(input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"], 1);
    assert_eq!(
        unsafe { msime_engine_input_clear_online(input.raw, 99, null_mut()) },
        MSIME_ENGINE_UNSUPPORTED
    );
}

#[test]
fn all_three_g3_entrypoints_enforce_owner_before_parameters() {
    let _serial = serial();
    let input = Input::standard();
    let address = input.raw as usize;
    std::thread::spawn(move || {
        let raw = address as *mut msime_engine_input;
        for code in unsafe {
            [
                msime_engine_input_pending_query(raw, 99, null_mut()),
                msime_engine_input_apply_online(raw, 0, 99, null(), 0, null_mut()),
                msime_engine_input_clear_online(raw, 99, null_mut()),
            ]
        } {
            assert_eq!(code, MSIME_ENGINE_WRONG_THREAD);
        }
    })
    .join()
    .unwrap();
    assert_eq!(input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"], 1);
}

#[test]
fn object_documents_and_translation_rows_refuse_serde_sequence_forms() {
    let _serial = serial();
    let mut input = Input::standard();
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    let voice = input.pending(MSIME_ENGINE_ONLINE_VOICE)["generation"]
        .as_u64()
        .unwrap();
    let query_sequence = json!([
        query.get("mode").cloned().unwrap_or(json!("pinyin")),
        query.get("ai_context").cloned().unwrap_or(json!("")),
        query["scheme"],
        query["generation"],
        query["identity"],
        query["query_text"],
        query["cache_key"],
        query["pinyin_segments"],
        query["cloud_eligible"],
        query["ai_eligible"],
        query["cloud_candidates"],
        query["session_id"],
        query["cloud_config_id"],
        query["ai_config_id"]
    ]);
    let mut codes = vec![
        input
            .apply_text(voice, MSIME_ENGINE_ONLINE_VOICE, "[\"array voice\"]")
            .0,
        input
            .apply_text(
                generation,
                MSIME_ENGINE_ONLINE_CLOUD,
                &json!(["candidate", query, 0, "数组结构候选", null, null]).to_string(),
            )
            .0,
        input
            .apply_text(
                generation,
                MSIME_ENGINE_ONLINE_CLOUD,
                &json!({"op":"candidate","query":query_sequence,"candidate":"数组查询候选"})
                    .to_string(),
            )
            .0,
    ];
    let generation = input.view()["generation"].as_u64().unwrap();
    let text = input.view()["candidates"][0]["text"]
        .as_str()
        .unwrap()
        .to_owned();
    for kind in [MSIME_ENGINE_ONLINE_TRANSLATION, MSIME_ENGINE_ONLINE_GLOSS] {
        codes.push(
            input
                .apply_text(
                    generation,
                    kind,
                    &json!([[text, "array row", true]]).to_string(),
                )
                .0,
        );
    }
    assert_eq!(codes, vec![MSIME_ENGINE_INVALID_ARGUMENT; 5]);
}

#[test]
fn an_old_provider_body_is_cached_before_current_provider_refuses_the_view() {
    let _serial = serial();
    let mut input = Input::new(|fixture| {
        let provider =
            &mut fixture.document["preferences"]["doc"]["preferences"]["cloud_candidate_provider"];
        provider["source"] = json!("custom");
        provider["endpoint"] = json!("https://old-provider-body-fixture.invalid/?q={query}");
        provider["response_format"] = json!("candidates");
        provider["cache_enabled"] = json!(true);
    });
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    let old_provider = input.fixture.document["preferences"]["doc"]["preferences"]
        ["cloud_candidate_provider"]
        .clone();
    input.reload(|preferences| {
        preferences["cloud_candidate_provider"]["endpoint"] =
            json!("https://new-provider-body-fixture.invalid/?q={query}")
    });
    let before = input.view();
    assert!(!input.apply(generation, MSIME_ENGINE_ONLINE_CLOUD, json!({"op":"cloud_response","query":query,"provider_json":old_provider,"body":"{\"candidates\":[{\"text\":\"旧配置缓存合成\"}]}"})).applied);
    assert_eq!(input.view(), before);
    let old_config = serde_json::from_value(old_provider).unwrap();
    let new_config = serde_json::from_value(
        input.fixture.document["preferences"]["doc"]["preferences"]["cloud_candidate_provider"]
            .clone(),
    )
    .unwrap();
    let old_request = msime_engine_runtime::codec::cloud_candidates::build_request(
        &old_config,
        query["query_text"].as_str().unwrap(),
        false,
    )
    .unwrap();
    let new_request = msime_engine_runtime::codec::cloud_candidates::build_request(
        &new_config,
        query["query_text"].as_str().unwrap(),
        false,
    )
    .unwrap();
    assert!(old_request
        .cached_response
        .unwrap()
        .contains("旧配置缓存合成"));
    assert!(new_request.cached_response.is_none());
}

#[test]
fn cloud_provider_payload_is_required_validated_and_tied_to_its_query() {
    let _serial = serial();
    let mut input = Input::standard();
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    let provider = input.cloud_provider();
    let mut wrong = provider.clone();
    wrong["endpoint"] = json!("https://mismatched-private-endpoint.invalid");
    let documents = [
        json!({"op":"cloud_response","query":query,"body":"not json"}),
        json!({"op":"cloud_response","query":query,"provider_json":wrong,"body":"not json"}),
        json!({"op":"candidate","query":query,"provider_json":provider,"candidate":"不能带配置"}),
        json!({"op":"cloud_response","query":query,"provider_json":[],"body":"not json"}),
    ];
    for document in documents {
        assert_eq!(
            input
                .apply_text(generation, MSIME_ENGINE_ONLINE_CLOUD, &document.to_string())
                .0,
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        let error = unsafe { CStr::from_ptr(msime_engine_last_error()) }
            .to_str()
            .unwrap();
        assert!(!error.contains("mismatched-private-endpoint"));
    }
    let mut invalid = provider.clone();
    invalid["timeout_ms"] = json!(0);
    let invalid_config: msime_engine_runtime::codec::cloud_candidates::CloudCandidatePreferences =
        serde_json::from_value(invalid.clone()).unwrap();
    let mut invalid_query = query.clone();
    invalid_query["cloud_config_id"] = json!(invalid_config.identity());
    assert_eq!(input.apply_text(generation, MSIME_ENGINE_ONLINE_CLOUD, &json!({"op":"cloud_response","query":invalid_query,"provider_json":invalid,"body":"not json"}).to_string()).0, MSIME_ENGINE_INVALID_ARGUMENT);
    let raw = format!("{{\"op\":\"cloud_response\",\"query\":{query},\"provider_json\":{provider},\"provider_json\":{provider},\"body\":\"not json\"}}");
    assert_eq!(
        input
            .apply_text(generation, MSIME_ENGINE_ONLINE_CLOUD, &raw)
            .0,
        MSIME_ENGINE_INVALID_ARGUMENT
    );
}

#[test]
fn released_handles_refuse_bodies_before_any_codec_cache_write() {
    let _serial = serial();
    let mut input = Input::new(|fixture| {
        let provider =
            &mut fixture.document["preferences"]["doc"]["preferences"]["cloud_candidate_provider"];
        provider["source"] = json!("custom");
        provider["endpoint"] = json!("https://released-handle-body-fixture.invalid/?q={query}");
        provider["response_format"] = json!("candidates");
        provider["cache_enabled"] = json!(true);
    });
    input.type_text("nihao");
    let query = input.pending(MSIME_ENGINE_ONLINE_CLOUD);
    let generation = query["generation"].as_u64().unwrap();
    let provider = input.cloud_provider();
    let document = json!({"op":"cloud_response","query":query,"provider_json":provider,"body":"{\"candidates\":[{\"text\":\"释放后不缓存\"}]}"}).to_string();
    let released = input.raw;
    assert_eq!(
        unsafe { msime_engine_input_free(released) },
        MSIME_ENGINE_OK
    );
    input.raw = null_mut();
    assert_eq!(
        unsafe {
            msime_engine_input_apply_online(
                released,
                generation,
                MSIME_ENGINE_ONLINE_CLOUD,
                document.as_ptr().cast(),
                document.len(),
                null_mut(),
            )
        },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    let config = serde_json::from_value(provider).unwrap();
    let request = msime_engine_runtime::codec::cloud_candidates::build_request(
        &config,
        query["query_text"].as_str().unwrap(),
        false,
    )
    .unwrap();
    assert!(request.cached_response.is_none());
}
