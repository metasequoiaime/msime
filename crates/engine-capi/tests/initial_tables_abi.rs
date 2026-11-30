//! 初始 G5 表走真实 C ABI：构造不推进代次，live 更新仍推进，两个文档的边界互不混用。
#![allow(unsafe_code)]

#[path = "../src/input/test_support.rs"]
mod support;

use msime_engine_capi::*;
use msime_engine_runtime::session::standalone::HOST_JSON_LIMIT;
use msime_engine_runtime::typing_effect::ANSWER_STYLE_SHIFT;
use serde_json::{json, Value};
use std::ffi::{c_char, CStr};
use std::ptr::{null, null_mut, NonNull};

fn fixture() -> support::Fixture {
    let mut fixture = support::Fixture::new();
    let preferences = &mut fixture.document["preferences"]["doc"]["preferences"];
    preferences["scheme"] = json!("quanpin");
    preferences["default_ime_mode"] = json!("chinese");
    preferences["learning"] = json!(false);
    preferences["local_modes"]["command"] = json!(true);
    preferences["local_modes"]["mention"] = json!(true);
    preferences["quanpin_helpcode"]["enabled"] = json!(false);
    for marker in [
        "smart_punctuation_migrated",
        "translation_ai_migrated",
        "keyboard_reranker_migrated",
    ] {
        preferences[marker] = json!(true);
    }
    fixture
}

struct Input(*mut msime_engine_input);
impl Drop for Input {
    fn drop(&mut self) {
        // SAFETY: 测试只在 owner 线程持有句柄，夹具目录仍存活，没有脚本存储回调。
        assert_eq!(unsafe { msime_engine_input_free(self.0) }, MSIME_ENGINE_OK);
    }
}

fn create(fixture: &support::Fixture, tables: Option<&str>) -> Input {
    let host = fixture.document.to_string();
    let mut input = null_mut();
    // SAFETY: 两个拥有的 UTF-8 缓冲覆盖同步调用，输出指针可写。
    let status = unsafe {
        match tables {
            Some(tables) => msime_engine_input_new_with_tables(
                host.as_ptr().cast(),
                host.len(),
                tables.as_ptr().cast(),
                tables.len(),
                &mut input,
            ),
            None => msime_engine_input_new(host.as_ptr().cast(), host.len(), &mut input),
        }
    };
    assert_eq!(status, MSIME_ENGINE_OK);
    assert!(!input.is_null());
    Input(input)
}

fn view(input: &Input) -> Value {
    let mut raw = null_mut();
    // SAFETY: 句柄有效且属于本线程，库交出的字符串只解析和释放一次。
    unsafe {
        assert_eq!(
            msime_engine_input_view_json(input.0, &mut raw),
            MSIME_ENGINE_OK
        );
        assert!(!raw.is_null());
        let value = serde_json::from_slice(CStr::from_ptr(raw).to_bytes());
        msime_engine_string_free(raw);
        value.unwrap()
    }
}

fn live(input: &Input, tables: &str) -> i32 {
    // SAFETY: 句柄属于本线程，表文本覆盖调用。
    unsafe { msime_engine_input_tables_set(input.0, tables.as_ptr().cast(), tables.len()) }
}

fn type_keys(input: &Input, text: &str) {
    // SAFETY: 先按真实宿主协议进入焦点，CANCEL 与每个完整事件均在创建线程执行，输出结构允许为空。
    unsafe {
        let field = msime_engine_field {
            struct_size: std::mem::size_of::<msime_engine_field>() as u32,
            op: MSIME_ENGINE_FOCUS,
            traits: 0,
        };
        assert_eq!(
            msime_engine_input_focus(input.0, &field, null_mut()),
            MSIME_ENGINE_OK
        );
        assert_eq!(
            msime_engine_input_command(input.0, MSIME_ENGINE_INPUT_COMMAND_CANCEL, null_mut()),
            MSIME_ENGINE_OK
        );
        for byte in text.bytes() {
            let key = msime_engine_key_event {
                struct_size: std::mem::size_of::<msime_engine_key_event>() as u32,
                kind: MSIME_ENGINE_INPUT_KEY_CHAR,
                codepoint: byte.into(),
                modifiers: if byte.is_ascii_uppercase() {
                    MSIME_ENGINE_INPUT_KEY_SHIFT
                } else {
                    0
                },
                press: 0,
                caps_lock: 0,
                context_before: 0,
                geometry_id: 0,
                x: 0.0,
                y: 0.0,
            };
            assert_eq!(
                msime_engine_input_key(input.0, &key, null_mut()),
                MSIME_ENGINE_OK
            );
        }
    }
}

fn style(input: &Input) -> u32 {
    let mut answer = 0;
    // SAFETY: 本线程有效句柄，整数输出可写。
    assert_eq!(
        unsafe { msime_engine_input_typing_effect(input.0, 0, &mut answer) },
        MSIME_ENGINE_OK
    );
    answer >> ANSWER_STYLE_SHIFT
}

#[test]
fn empty_tables_preserve_every_legacy_initial_view_field_except_instance_identity() {
    let fixture = fixture();
    let old = create(&fixture, None);
    let expected = view(&old);
    assert_eq!(expected["generation"], 0);
    for tables in [
        "{}",
        r#"{"command_table":[],"mention_entries":[],"quick_phrase_table":[],"helpcode_table":null}"#,
    ] {
        let input = create(&fixture, Some(tables));
        let actual = view(&input);
        assert_ne!(expected["session"], actual["session"]);
        assert_eq!(
            expected.as_object().unwrap().len(),
            actual.as_object().unwrap().len()
        );
        for (field, value) in expected.as_object().unwrap() {
            if field != "session" {
                assert_eq!(Some(value), actual.get(field), "{field}");
            }
        }
    }
}

#[test]
fn all_initial_table_types_are_ready_at_generation_zero_and_live_updates_still_advance() {
    let mut fixture = fixture();
    fixture.document["preferences"]["doc"]["preferences"]["quanpin_helpcode"] =
        json!({"enabled":true,"schema":"ziranma","show_in_candidate_window":true,"trigger_key":""});
    let tables = json!({"command_table":[{"trigger":"sig","title":"签名","template":"合成签名"}],"mention_entries":[{"text":"合成联系人","key":"he'cheng","phone":""}],"quick_phrase_table":[{"key":"dh","text":"合成电话"}],"helpcode_table":{"你":"ab","好":"cd"},"typing_effect":{"style":3}}).to_string();
    let input = create(&fixture, Some(&tables));
    assert_eq!(view(&input)["generation"], 0);
    assert_eq!(style(&input), 3);
    for (keys, expected) in [
        ("/sig", "合成签名"),
        ("@hc", "合成联系人"),
        ("Kdh", "合成电话"),
    ] {
        type_keys(&input, keys);
        let actual = view(&input);
        assert!(
            actual["candidates"]
                .as_array()
                .unwrap()
                .iter()
                .any(|row| row["text"] == expected),
            "{keys}: {actual}"
        );
    }
    type_keys(&input, "nihao");
    let actual = view(&input);
    assert!(
        actual["candidates"]
            .as_array()
            .unwrap()
            .iter()
            .any(|row| row["text"] == "你" && row["annotation"] == "(AB)"),
        "{actual}"
    );
    let before = actual["generation"].as_u64().unwrap();
    assert_eq!(
        live(
            &input,
            r#"{"quick_phrase_table":[{"key":"new","text":"新合成短语"}]}"#
        ),
        MSIME_ENGINE_OK
    );
    assert_eq!(view(&input)["generation"].as_u64().unwrap(), before + 1);
    assert_eq!(style(&input), 3);
    type_keys(&input, "Knew");
    assert_eq!(view(&input)["candidates"][0]["text"], "新合成短语");
    assert_eq!(
        live(&input, r#"{"quick_phrase_table":[]}"#),
        MSIME_ENGINE_OK
    );
    type_keys(&input, "Knew");
    assert!(!view(&input)["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["text"] == "新合成短语"));
}

#[test]
fn initial_typing_effect_overrides_host_effect_only_when_present() {
    let mut fixture = fixture();
    fixture.document["typing_effect"] = json!({"style":1});
    for (tables, expected) in [
        ("{}", 1),
        (r#"{"typing_effect":{"style":3}}"#, 3),
        (r#"{"typing_effect":{}}"#, 0),
    ] {
        let input = create(&fixture, Some(tables));
        assert_eq!(style(&input), expected);
        assert_eq!(view(&input)["generation"], 0);
    }
}

fn rejected(
    host: *const c_char,
    host_len: usize,
    tables: *const c_char,
    tables_len: usize,
    expected: i32,
) {
    let mut input = NonNull::<msime_engine_input>::dangling().as_ptr();
    // SAFETY: 用例提供真实可读缓冲或有定义的 NULL 组合；句柄输出是可写变量，哨兵从不解引用。
    assert_eq!(
        unsafe {
            msime_engine_input_new_with_tables(host, host_len, tables, tables_len, &mut input)
        },
        expected
    );
    assert!(input.is_null());
}

#[test]
fn constructor_and_live_set_share_shape_null_and_duplicate_field_rejection() {
    let fixture = fixture();
    let host = fixture.document.to_string();
    let input = create(&fixture, None);
    for tables in [
        "",
        "null",
        "[]",
        r#"{"unknown":[]}"#,
        r#"{"command_table":null}"#,
        r#"{"mention_entries":null}"#,
        r#"{"quick_phrase_table":null}"#,
        r#"{"typing_effect":null}"#,
        r#"{"command_table":[],"command_table":[]}"#,
        r#"{"helpcode_table":null,"helpcode_table":{}}"#,
        r#"{"command_table":[["sig","title","text"]]}"#,
        r#"{"mention_entries":[["text","key","phone"]]}"#,
        r#"{"quick_phrase_table":[["key","text"]]}"#,
        r#"{"typing_effect":[1,false,false]}"#,
        r#"{"command_table":[{"trigger":"x","title":"a","template":"b","trigger":"y"}]}"#,
        r#"{"mention_entries":[{"text":"a","key":"b","phone":"","text":"c"}]}"#,
        r#"{"quick_phrase_table":[{"key":"a","text":"b","text":"c"}]}"#,
        r#"{"typing_effect":{"style":1,"style":2}}"#,
    ] {
        assert_eq!(
            live(&input, tables),
            MSIME_ENGINE_INVALID_ARGUMENT,
            "{tables}"
        );
        rejected(
            host.as_ptr().cast(),
            host.len(),
            tables.as_ptr().cast(),
            tables.len(),
            MSIME_ENGINE_INVALID_ARGUMENT,
        );
        assert_eq!(view(&input)["generation"], 0);
    }
}

#[test]
fn both_input_buffers_and_the_output_pointer_keep_their_own_boundaries() {
    let fixture = fixture();
    let host = fixture.document.to_string();
    let tables = "{}";
    rejected(
        null(),
        0,
        tables.as_ptr().cast(),
        tables.len(),
        MSIME_ENGINE_NULL,
    );
    rejected(
        host.as_ptr().cast(),
        host.len(),
        null(),
        0,
        MSIME_ENGINE_INVALID_ARGUMENT,
    );
    rejected(
        host.as_ptr().cast(),
        host.len(),
        null(),
        1,
        MSIME_ENGINE_NULL,
    );
    rejected(
        [0xff].as_ptr().cast(),
        1,
        tables.as_ptr().cast(),
        tables.len(),
        MSIME_ENGINE_INVALID_ARGUMENT,
    );
    rejected(
        host.as_ptr().cast(),
        host.len(),
        [0xff].as_ptr().cast(),
        1,
        MSIME_ENGINE_INVALID_ARGUMENT,
    );
    rejected(
        b"{".as_ptr().cast(),
        1,
        tables.as_ptr().cast(),
        tables.len(),
        MSIME_ENGINE_INVALID_ARGUMENT,
    );
    let oversized_host = " ".repeat(HOST_JSON_LIMIT + 1);
    rejected(
        oversized_host.as_ptr().cast(),
        oversized_host.len(),
        tables.as_ptr().cast(),
        tables.len(),
        MSIME_ENGINE_INVALID_ARGUMENT,
    );
    // SAFETY: 缓冲有效；NULL 输出必须在构造任何句柄之前拒绝。
    assert_eq!(
        unsafe {
            msime_engine_input_new_with_tables(
                host.as_ptr().cast(),
                host.len(),
                tables.as_ptr().cast(),
                tables.len(),
                null_mut(),
            )
        },
        MSIME_ENGINE_NULL
    );
    let input = create(&fixture, Some(tables));
    assert_eq!(view(&input)["generation"], 0);
}

#[test]
fn a_valid_table_larger_than_the_preferences_limit_is_not_truncated_or_rejected() {
    let fixture = fixture();
    let text = "合".repeat(190);
    let rows: Vec<_> = (0..2000)
        .map(|mut index| {
            let mut key = String::from("q");
            for _ in 0..4 {
                key.push(char::from(b'a' + (index % 26) as u8));
                index /= 26;
            }
            json!({"key":key,"text":text})
        })
        .collect();
    let tables = json!({"quick_phrase_table":rows}).to_string();
    assert!(tables.len() > HOST_JSON_LIMIT);
    let input = create(&fixture, Some(&tables));
    assert_eq!(view(&input)["generation"], 0);
    type_keys(&input, "Kqaaaa");
    assert_eq!(view(&input)["candidates"][0]["text"], text);
}

#[test]
fn a_handle_created_with_tables_keeps_the_real_owner_thread_guard() {
    let fixture = fixture();
    let input = create(
        &fixture,
        Some(r#"{"quick_phrase_table":[{"key":"dh","text":"合成电话"}]}"#),
    );
    let address = input.0 as usize;
    let status = std::thread::spawn(move || {
        let mut raw = null_mut();
        // SAFETY: 有效句柄跨线程只交给正式 C 入口，由注册表拒绝，不在异线程解引用。
        let status =
            unsafe { msime_engine_input_view_json(address as *mut msime_engine_input, &mut raw) };
        assert!(raw.is_null());
        status
    })
    .join()
    .unwrap();
    assert_eq!(status, MSIME_ENGINE_WRONG_THREAD);
    assert_eq!(view(&input)["generation"], 0);
}
