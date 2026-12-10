//! G1/G2 冻结接口的行为测试：以 runtime 作对照，检查布局、代次、动作、模式和序列化。
#![allow(unsafe_code)]
#[path = "../src/input/test_support.rs"]
mod support;
use msime_engine_capi::*;
use msime_engine_runtime::session::{
    actions,
    standalone::{SessionUse, StandaloneSession},
};
use serde_json::{json, Value};
use std::ffi::{c_char, CStr};
use std::mem::size_of;
use std::ptr::{null, null_mut};

struct Input {
    raw: *mut msime_engine_input,
    fixture: support::Fixture,
}
impl Input {
    fn new() -> Self {
        Self::document(|_| {})
    }
    fn document(edit: impl FnOnce(&mut Value)) -> Self {
        let mut fixture = support::Fixture::new();
        edit(&mut fixture.document);
        let text = fixture.document.to_string();
        let mut raw = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut raw) },
            MSIME_ENGINE_OK
        );
        assert!(!raw.is_null());
        let field = msime_engine_field {
            struct_size: size_of::<msime_engine_field>() as u32,
            op: MSIME_ENGINE_FOCUS,
            traits: 0,
        };
        assert_eq!(
            unsafe { msime_engine_input_focus(raw, &field, null_mut()) },
            MSIME_ENGINE_OK
        );
        Self { raw, fixture }
    }
    fn view(&self) -> msime_engine_input_view_data {
        let mut v: msime_engine_input_view_data = unsafe { std::mem::zeroed() };
        v.struct_size = size_of::<msime_engine_input_view_data>() as u32;
        assert_eq!(
            unsafe { msime_engine_input_view(self.raw, &mut v) },
            MSIME_ENGINE_OK
        );
        v
    }
    fn view_json(&self) -> String {
        let mut s = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_view_json(self.raw, &mut s) },
            MSIME_ENGINE_OK
        );
        unsafe { owned(s) }
    }
    fn key(&self, codepoint: u32, kind: u32) -> msime_engine_input_result {
        let event = msime_engine_key_event {
            struct_size: size_of::<msime_engine_key_event>() as u32,
            kind,
            codepoint,
            modifiers: 0,
            press: 0,
            caps_lock: 0,
            context_before: 0,
            geometry_id: 0,
            x: 0.0,
            y: 0.0,
        };
        let mut result = result();
        assert_eq!(
            unsafe { msime_engine_input_key(self.raw, &event, &mut result) },
            MSIME_ENGINE_OK
        );
        result
    }
    fn type_text(&self, text: &str) {
        for c in text.bytes() {
            self.key(u32::from(c), MSIME_ENGINE_INPUT_KEY_CHAR);
        }
    }
    fn mode(&self, mode: u32, value: i64) -> i64 {
        let mut applied = -1;
        let code = unsafe { msime_engine_input_set_mode(self.raw, mode, value, &mut applied) };
        assert_eq!(
            code,
            MSIME_ENGINE_OK,
            "mode {mode}/{value}: {}",
            unsafe { CStr::from_ptr(msime_engine_last_error()) }.to_string_lossy()
        );
        applied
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
fn result() -> msime_engine_input_result {
    let mut value: msime_engine_input_result = unsafe { std::mem::zeroed() };
    value.struct_size = size_of::<msime_engine_input_result>() as u32;
    value
}
unsafe fn owned(pointer: *mut c_char) -> String {
    assert!(!pointer.is_null());
    let text = unsafe { CStr::from_ptr(pointer) }
        .to_str()
        .unwrap()
        .to_owned();
    unsafe { msime_engine_string_free(pointer) };
    text
}
unsafe fn borrowed(value: msime_engine_str) -> String {
    String::from_utf8(
        unsafe { std::slice::from_raw_parts(value.ptr.cast::<u8>(), value.len) }.to_vec(),
    )
    .unwrap()
}
fn oracle(input: &Input) -> StandaloneSession {
    let mut session = StandaloneSession::open(
        input.fixture.document.to_string().as_bytes(),
        SessionUse::Input,
    )
    .unwrap()
    .0;
    session.focus(true).unwrap();
    session
}

// 对照会话有独立的 session 身份；只替换这些身份字段，其他字段和序列化字节原样比较。同一真实句柄的逐字节比较另在 owner 单测中覆盖。
fn assert_oracle(actual: &str, mut expected: Value, label: &str) {
    fn identities(value: &mut Value, session: &Value) {
        match value {
            Value::Object(object) => {
                for (key, child) in object {
                    if key == "session" {
                        *child = session.clone();
                    } else {
                        identities(child, session);
                    }
                }
            }
            Value::Array(array) => {
                for child in array {
                    identities(child, session);
                }
            }
            _ => {}
        }
    }
    let parsed: Value = serde_json::from_str(actual).unwrap();
    identities(&mut expected, &parsed["session"]);
    assert_eq!(actual, serde_json::to_string(&expected).unwrap(), "{label}");
}

#[test]
fn null_handles_and_required_pointers_are_rejected() {
    unsafe {
        assert_eq!(
            msime_engine_input_new(null(), 0, null_mut()),
            MSIME_ENGINE_NULL
        );
        let mut input = null_mut();
        assert_eq!(
            msime_engine_input_new(null(), 0, &mut input),
            MSIME_ENGINE_NULL
        );
        assert!(input.is_null());
        assert_eq!(msime_engine_input_free(null_mut()), MSIME_ENGINE_OK);
        let mut out = null_mut();
        let mut answer = 0;
        let cases = [
            msime_engine_input_reload(null_mut(), null(), 0),
            msime_engine_input_key(null_mut(), null(), null_mut()),
            msime_engine_input_command(null_mut(), 0, null_mut()),
            msime_engine_input_select(null_mut(), 0, 0, 0, 0, null_mut()),
            msime_engine_input_select_edge(null_mut(), 0, 0, 0, null_mut()),
            msime_engine_input_view(null_mut(), null_mut()),
            msime_engine_input_candidate(null_mut(), 0, 0, null_mut()),
            msime_engine_input_candidates_json(null_mut(), 0, 0, &mut out),
            msime_engine_input_view_json(null_mut(), &mut out),
            msime_engine_input_set_mode(null_mut(), 1, 0, null_mut()),
            msime_engine_input_focus(null_mut(), null(), null_mut()),
            msime_engine_input_reset_cache(null_mut()),
            msime_engine_input_take_events(null_mut(), &mut out),
            msime_engine_input_typing_effect(null_mut(), 0, &mut answer),
            msime_engine_input_set_key_geometry(null_mut(), null(), 0),
            msime_engine_input_grid_key(null_mut(), 0, 0, null_mut()),
            msime_engine_input_nine_key(null_mut(), 0, 0, 0, null(), 0, null_mut()),
            msime_engine_input_balance_paired(null_mut(), null(), 0, null_mut()),
        ];
        assert!(cases.into_iter().all(|code| code == MSIME_ENGINE_NULL));
        let input = Input::new();
        assert_eq!(
            msime_engine_input_view(input.raw, null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_input_view_json(input.raw, null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_input_key(input.raw, null(), null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_input_focus(input.raw, null(), null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_input_typing_effect(input.raw, 0, null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_input_reload(input.raw, null(), 1),
            MSIME_ENGINE_NULL
        );
    }
}

#[test]
fn malformed_host_documents_fail_without_publishing_a_handle() {
    let fixture = support::Fixture::new();
    for (text, expected) in [
        ("{".to_owned(), MSIME_ENGINE_INVALID_ARGUMENT),
        (
            json!({"api_version":2}).to_string(),
            MSIME_ENGINE_INVALID_ARGUMENT,
        ),
    ] {
        let mut handle = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut handle) },
            expected
        );
        assert!(handle.is_null());
    }
    let mut doc = fixture.document;
    doc["api_version"] = json!(2);
    let text = doc.to_string();
    let mut handle = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut handle) },
        MSIME_ENGINE_UNSUPPORTED
    );
    assert!(handle.is_null());
}

#[test]
fn small_structs_refuse_mutation_and_large_outputs_zero_the_extension() {
    let input = Input::new();
    let before = input.view_json();
    let mut key = msime_engine_key_event {
        struct_size: size_of::<msime_engine_key_event>() as u32,
        kind: 0,
        codepoint: u32::from(b'n'),
        modifiers: 0,
        press: 0,
        caps_lock: 0,
        context_before: 0,
        geometry_id: 0,
        x: 0.0,
        y: 0.0,
    };
    let mut output = result();
    output.struct_size -= 1;
    assert_eq!(
        unsafe { msime_engine_input_key(input.raw, &key, &mut output) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(input.view_json(), before);
    key.struct_size -= 1;
    assert_eq!(
        unsafe { msime_engine_input_key(input.raw, &key, null_mut()) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(input.view_json(), before);
    #[repr(C)]
    struct Extended {
        result: msime_engine_input_result,
        future: [u64; 3],
    }
    let mut extended = Extended {
        result: result(),
        future: [u64::MAX; 3],
    };
    extended.result.struct_size = size_of::<Extended>() as u32;
    assert_eq!(
        unsafe {
            msime_engine_input_command(
                input.raw,
                MSIME_ENGINE_INPUT_COMMAND_CANCEL,
                &mut extended.result,
            )
        },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        extended.result.struct_size,
        size_of::<msime_engine_input_result>() as u32
    );
    assert_eq!(extended.future, [0; 3]);
    let mut view = input.view();
    view.struct_size = 4;
    assert_eq!(
        unsafe { msime_engine_input_view(input.raw, &mut view) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
}

#[test]
fn every_command_uses_the_runtime_numbering_and_view_serializer() {
    for command in (0..=20).chain(100..=106) {
        let input = Input::new();
        let mut runtime = oracle(&input);
        for c in b"nihao" {
            input.key(u32::from(*c), 0);
            runtime
                .dispatch(actions::character(*c, false), None)
                .unwrap();
        }
        let (action, class) = actions::command(command).unwrap();
        let expected = runtime.dispatch(action, class).unwrap();
        let mut actual = result();
        assert_eq!(
            unsafe { msime_engine_input_command(input.raw, command, &mut actual) },
            MSIME_ENGINE_OK,
            "command {command}"
        );
        assert_eq!(
            unsafe { borrowed(actual.commit) },
            expected.transition.commit.as_deref().unwrap_or_default(),
            "command {command}"
        );
        assert_eq!(
            actual.status & MSIME_ENGINE_INPUT_HAS_COMMIT != 0,
            expected.transition.commit.is_some()
        );
        assert_oracle(
            &input.view_json(),
            runtime.input().view_value().unwrap(),
            &format!("command {command}"),
        );
    }
    let input = Input::new();
    assert_eq!(
        unsafe { msime_engine_input_command(input.raw, 999, null_mut()) },
        MSIME_ENGINE_UNSUPPORTED
    );
}

#[test]
fn hot_view_and_candidates_match_the_runtime_and_reject_stale_generations() {
    let input = Input::new();
    input.type_text("nihao");
    let serialized: Value = serde_json::from_str(&input.view_json()).unwrap();
    let view = input.view();
    assert_eq!(
        unsafe { borrowed(view.preedit) },
        serialized["preedit"].as_str().unwrap()
    );
    assert_eq!(view.generation, serialized["generation"].as_u64().unwrap());
    assert_eq!(
        view.candidate_count as usize,
        serialized["candidates"].as_array().unwrap().len()
    );
    let mut candidate: msime_engine_input_candidate_data = unsafe { std::mem::zeroed() };
    candidate.struct_size = size_of::<msime_engine_input_candidate_data>() as u32;
    assert_eq!(
        unsafe { msime_engine_input_candidate(input.raw, view.generation, 0, &mut candidate) },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        unsafe { borrowed(candidate.text) },
        serialized["candidates"][0]["text"].as_str().unwrap()
    );
    assert_eq!(
        candidate.seat,
        serialized["candidates"][0]["id"]["index"].as_u64().unwrap() as u32
    );
    assert_eq!(
        unsafe {
            msime_engine_input_candidate(
                input.raw,
                view.generation.wrapping_add(1),
                0,
                &mut candidate,
            )
        },
        MSIME_ENGINE_STALE
    );
    assert_eq!(
        unsafe {
            msime_engine_input_select(
                input.raw,
                view.generation.wrapping_add(1),
                0,
                0,
                0,
                null_mut(),
            )
        },
        MSIME_ENGINE_STALE
    );
    assert_eq!(
        unsafe {
            msime_engine_input_select_edge(
                input.raw,
                view.generation.wrapping_add(1),
                0,
                0,
                null_mut(),
            )
        },
        MSIME_ENGINE_STALE
    );
    assert_eq!(
        unsafe {
            msime_engine_input_nine_key(
                input.raw,
                0,
                view.generation.wrapping_add(1),
                0,
                null(),
                0,
                null_mut(),
            )
        },
        MSIME_ENGINE_STALE
    );
    assert_eq!(
        unsafe {
            msime_engine_input_candidate(input.raw, view.generation, u32::MAX, &mut candidate)
        },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    let mut selected = result();
    assert_eq!(
        unsafe {
            msime_engine_input_select(
                input.raw,
                view.generation,
                0,
                MSIME_ENGINE_SELECT,
                0,
                &mut selected,
            )
        },
        MSIME_ENGINE_OK
    );
    assert_ne!(selected.status & MSIME_ENGINE_INPUT_HAS_COMMIT, 0);
    assert_eq!(selected.selected_position, 1);
    assert_eq!(selected.commit_source, MSIME_ENGINE_COMMIT_SOURCE_SELECTION);
}

#[test]
fn each_mode_applies_through_the_runtime_and_bad_values_leave_it_alone() {
    let input = Input::new();
    for mode in [
        MSIME_ENGINE_INPUT_MODE_CHINESE_PUNCT,
        MSIME_ENGINE_INPUT_MODE_PAIRED_PUNCT,
        MSIME_ENGINE_INPUT_MODE_ENGLISH,
        MSIME_ENGINE_INPUT_MODE_WIDTH,
        MSIME_ENGINE_INPUT_MODE_MULTILINGUAL,
        MSIME_ENGINE_INPUT_MODE_NINE_KEY,
        MSIME_ENGINE_INPUT_MODE_CAPS_LOCK,
        MSIME_ENGINE_INPUT_MODE_PRIVATE_SESSION,
    ] {
        assert_eq!(input.mode(mode, 1), 1);
        assert_eq!(input.mode(mode, 0), 0);
        let before = input.view_json();
        assert_eq!(
            unsafe { msime_engine_input_set_mode(input.raw, mode, 2, null_mut()) },
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(input.view_json(), before);
    }
    for value in 0..=2 {
        assert_eq!(input.mode(MSIME_ENGINE_INPUT_MODE_PUNCT_LOCK, value), value);
    }
    for value in 0..=4 {
        assert_eq!(input.mode(MSIME_ENGINE_INPUT_MODE_KEY_GRID, value), value);
    }
    let shuangpin = Input::document(|doc| {
        doc["preferences"]["doc"]["preferences"]["scheme"] = json!("shuangpin")
    });
    assert_eq!(shuangpin.mode(MSIME_ENGINE_INPUT_MODE_KEY_GRID, 5), 5);
    input.mode(MSIME_ENGINE_INPUT_MODE_KEY_GRID, 0);
    assert_eq!(
        input.mode(MSIME_ENGINE_INPUT_MODE_PAGE_SIZE, 10),
        i64::from(msime_engine_runtime::session::options::host_page_size(10))
    );
    assert_eq!(input.mode(MSIME_ENGINE_INPUT_MODE_LIFECYCLE, 15), 13);
    for (mode, value) in [(3, 3), (8, 6), (10, 0), (10, 11), (12, -1)] {
        assert_eq!(
            unsafe { msime_engine_input_set_mode(input.raw, mode, value, null_mut()) },
            MSIME_ENGINE_INVALID_ARGUMENT
        );
    }
    assert_eq!(
        unsafe { msime_engine_input_set_mode(input.raw, 999, 0, null_mut()) },
        MSIME_ENGINE_UNSUPPORTED
    );
}

#[test]
fn lifecycle_focus_events_and_typing_effect_bits_are_returned() {
    let input = Input::document(|doc| {
        doc["typing_effect"] = json!({"style":2,"combo_counter":true,"tier_sound":true})
    });
    input.mode(
        MSIME_ENGINE_INPUT_MODE_LIFECYCLE,
        MSIME_ENGINE_LIFECYCLE_FEEDBACK as i64,
    );
    for (op, traits, answer) in [
        (
            MSIME_ENGINE_TRAITS,
            MSIME_ENGINE_TRAIT_KNOWN,
            MSIME_ENGINE_TRAIT_KNOWN,
        ),
        (MSIME_ENGINE_ACTIVATE, 0, 1),
        (MSIME_ENGINE_FOCUS, 0, 0),
        (MSIME_ENGINE_BLUR, 0, 0),
        (MSIME_ENGINE_DEACTIVATE, 0, 1),
    ] {
        let field = msime_engine_field {
            struct_size: size_of::<msime_engine_field>() as u32,
            op,
            traits,
        };
        let mut output = result();
        assert_eq!(
            unsafe { msime_engine_input_focus(input.raw, &field, &mut output) },
            MSIME_ENGINE_OK
        );
        assert_eq!(output.answer, answer);
    }
    let mut events = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_take_events(input.raw, &mut events) },
        MSIME_ENGINE_OK
    );
    let value: Value = serde_json::from_str(&unsafe { owned(events) }).unwrap();
    let names: Vec<_> = value
        .as_array()
        .unwrap()
        .iter()
        .map(|e| e["type"].as_str().unwrap())
        .collect();
    for name in [
        "traits_changed",
        "activated",
        "focus_in",
        "focus_out",
        "deactivated",
    ] {
        assert!(names.contains(&name), "{name}: {value}");
    }
    assert_eq!(
        unsafe { msime_engine_input_take_events(input.raw, &mut events) },
        MSIME_ENGINE_OK
    );
    assert_eq!(unsafe { owned(events) }, "[]");
    let mut answer = 0;
    for _ in 0..10 {
        assert_eq!(
            unsafe { msime_engine_input_typing_effect(input.raw, 0, &mut answer) },
            MSIME_ENGINE_OK
        );
    }
    assert_eq!(answer & 0xffff, 10);
    assert_ne!(answer & MSIME_ENGINE_TYPING_TIER_UP, 0);
    assert_eq!((answer >> 17) & 7, 2);
    assert_eq!(
        unsafe {
            msime_engine_input_typing_effect(
                input.raw,
                MSIME_ENGINE_TYPING_EVENT_COMMIT,
                &mut answer,
            )
        },
        MSIME_ENGINE_OK
    );
    assert_eq!(answer & 0xffff, 10);
    assert_eq!(
        unsafe {
            msime_engine_input_typing_effect(
                input.raw,
                MSIME_ENGINE_TYPING_EVENT_DELETE,
                &mut answer,
            )
        },
        MSIME_ENGINE_OK
    );
    assert_eq!(answer & 0xffff, 0);
}

#[test]
fn key_kinds_geometry_and_g2_subset_follow_runtime_actions() {
    let input = Input::new();
    let mut runtime = oracle(&input);
    for kind in [MSIME_ENGINE_INPUT_KEY_CHAR, MSIME_ENGINE_INPUT_KEY_TOUCH] {
        input.key(u32::from(b'n'), kind);
        runtime
            .dispatch(actions::character(b'n', false), None)
            .unwrap();
    }
    for (kind, action) in [
        (MSIME_ENGINE_INPUT_KEY_PUNCT, actions::punctuation(b',')),
        (
            MSIME_ENGINE_INPUT_KEY_PUNCT_ASCII,
            actions::punctuation_ascii(b'.'),
        ),
    ] {
        let got = input.key(
            if kind == 1 {
                u32::from(b',')
            } else {
                u32::from(b'.')
            },
            kind,
        );
        let expected = runtime.dispatch(action, None).unwrap();
        assert_eq!(
            unsafe { borrowed(got.commit) },
            expected.transition.commit.as_deref().unwrap_or_default()
        );
    }
    assert_oracle(
        &input.view_json(),
        runtime.input().view_value().unwrap(),
        "key kinds",
    );
    let mut event = msime_engine_key_event {
        struct_size: size_of::<msime_engine_key_event>() as u32,
        kind: 0,
        codepoint: 0x4e00,
        modifiers: 0,
        press: 0,
        caps_lock: 0,
        context_before: 0,
        geometry_id: 0,
        x: 0.0,
        y: 0.0,
    };
    assert_eq!(
        unsafe { msime_engine_input_key(input.raw, &event, null_mut()) },
        MSIME_ENGINE_UNSUPPORTED
    );
    event.codepoint = 0xd800;
    assert_eq!(
        unsafe { msime_engine_input_key(input.raw, &event, null_mut()) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    event.kind = MSIME_ENGINE_INPUT_KEY_PRESS;
    event.press = MSIME_ENGINE_KEY_CLASS_OTHER;
    assert_eq!(
        unsafe { msime_engine_input_key(input.raw, &event, null_mut()) },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        unsafe { msime_engine_input_set_key_geometry(input.raw, null(), 0) },
        MSIME_ENGINE_OK
    );
    for op in 0..=4 {
        assert_eq!(
            unsafe { msime_engine_input_grid_key(input.raw, u32::from(b'a'), op, null_mut()) },
            MSIME_ENGINE_OK
        );
    }
    assert_eq!(
        unsafe {
            msime_engine_input_nine_key(
                input.raw,
                MSIME_ENGINE_NINE_KEY_SET_FILTER,
                0,
                0,
                null(),
                0,
                null_mut(),
            )
        },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        unsafe { msime_engine_input_balance_paired(input.raw, c"<".as_ptr(), 1, null_mut()) },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        unsafe { msime_engine_input_reset_cache(input.raw) },
        MSIME_ENGINE_OK
    );
}

#[test]
fn reload_and_candidate_ranges_preserve_runtime_contracts() {
    let input = Input::new();
    let envelope = input.fixture.document["preferences"]["doc"].to_string();
    assert_eq!(
        unsafe { msime_engine_input_reload(input.raw, envelope.as_ptr().cast(), envelope.len()) },
        MSIME_ENGINE_OK
    );
    let mut stale = input.fixture.document["preferences"]["doc"].clone();
    stale["revision"] = json!(0);
    let stale = stale.to_string();
    assert_eq!(
        unsafe { msime_engine_input_reload(input.raw, stale.as_ptr().cast(), stale.len()) },
        MSIME_ENGINE_STALE
    );
    assert_eq!(
        unsafe { msime_engine_input_reload(input.raw, null(), 0) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    input.type_text("nihao");
    let mut runtime = oracle(&input);
    for c in b"nihao" {
        runtime
            .dispatch(actions::character(*c, false), None)
            .unwrap();
    }
    for count in [0, 1, 2] {
        let mut s = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_candidates_json(input.raw, 0, count, &mut s) },
            MSIME_ENGINE_OK
        );
        let got = unsafe { owned(s) };
        let expected = if count == 0 {
            runtime.input_mut().all_candidates_value()
        } else {
            runtime.input_mut().candidate_range_value(0, count as usize)
        }
        .unwrap();
        assert_oracle(&got, expected, "candidate ranges");
    }
}

#[test]
fn contextual_punctuation_uses_this_keys_caps_lock_before_routing() {
    let input = Input::document(|doc| {
        doc["preferences"]["doc"]["preferences"]["caps_lock_ascii_punctuation"] = json!(true)
    });
    let mut runtime = oracle(&input);
    for enabled in [true, false] {
        let key = msime_engine_key_event {
            struct_size: size_of::<msime_engine_key_event>() as u32,
            kind: MSIME_ENGINE_INPUT_KEY_PUNCT,
            codepoint: u32::from(b','),
            modifiers: 0,
            press: 0,
            caps_lock: u32::from(enabled),
            context_before: u32::from('一'),
            geometry_id: 0,
            x: 0.0,
            y: 0.0,
        };
        runtime.input_mut().set_caps_lock(enabled);
        let action = runtime.input().punctuation_with_context(b',', Some('一'));
        let expected = runtime.dispatch(action, None).unwrap();
        let mut got = result();
        assert_eq!(
            unsafe { msime_engine_input_key(input.raw, &key, &mut got) },
            MSIME_ENGINE_OK
        );
        assert_eq!(
            unsafe { borrowed(got.commit) },
            expected.transition.commit.as_deref().unwrap_or_default(),
            "caps_lock={enabled}"
        );
    }
}

#[test]
fn every_ascii_character_reaches_the_runtime_as_the_same_byte() {
    let input = Input::new();
    let mut runtime = oracle(&input);
    for byte in 0..=127u8 {
        assert_eq!(
            unsafe {
                msime_engine_input_command(input.raw, MSIME_ENGINE_INPUT_COMMAND_CANCEL, null_mut())
            },
            MSIME_ENGINE_OK
        );
        runtime
            .dispatch(
                actions::command(MSIME_ENGINE_INPUT_COMMAND_CANCEL)
                    .unwrap()
                    .0,
                None,
            )
            .unwrap();
        let expected = runtime
            .dispatch(actions::character(byte, false), None)
            .unwrap();
        let got = input.key(u32::from(byte), MSIME_ENGINE_INPUT_KEY_CHAR);
        assert_eq!(
            got.status & MSIME_ENGINE_INPUT_HANDLED != 0,
            expected.transition.handled,
            "ASCII {byte}"
        );
        assert_eq!(
            unsafe { borrowed(got.commit) },
            expected.transition.commit.as_deref().unwrap_or_default(),
            "ASCII {byte}"
        );
        assert_oracle(
            &input.view_json(),
            runtime.input().view_value().unwrap(),
            &format!("ASCII {byte}"),
        );
    }
}

#[test]
fn g2_grid_and_nine_key_spelling_change_the_live_runtime_view() {
    let input = Input::new();
    let mut runtime = oracle(&input);
    input.mode(MSIME_ENGINE_INPUT_MODE_NINE_KEY, 1);
    runtime.input_mut().set_nine_key_mode(true).unwrap();
    for byte in b"64" {
        input.key(u32::from(*byte), MSIME_ENGINE_INPUT_KEY_CHAR);
        runtime
            .dispatch(actions::character(*byte, false), None)
            .unwrap();
    }
    let filter = br#"{"single_character":true,"strokes":"h"}"#;
    let mut filtered = result();
    assert_eq!(
        unsafe {
            msime_engine_input_nine_key(
                input.raw,
                MSIME_ENGINE_NINE_KEY_SET_FILTER,
                0,
                0,
                filter.as_ptr().cast(),
                filter.len(),
                &mut filtered,
            )
        },
        MSIME_ENGINE_OK
    );
    runtime
        .dispatch(
            msime_engine_runtime::Action::SetNineKeyFilter {
                single_character: true,
                strokes: "h".to_owned(),
            },
            None,
        )
        .unwrap();
    assert_oracle(
        &input.view_json(),
        runtime.input().view_value().unwrap(),
        "nine-key filter",
    );
    let before: Value = serde_json::from_str(&input.view_json()).unwrap();
    assert!(!before["nine_key_spellings"].as_array().unwrap().is_empty());
    let mut selected = result();
    assert_eq!(
        unsafe {
            msime_engine_input_nine_key(
                input.raw,
                MSIME_ENGINE_NINE_KEY_CHOOSE_SPELLING,
                before["generation"].as_u64().unwrap(),
                0,
                null(),
                0,
                &mut selected,
            )
        },
        MSIME_ENGINE_OK
    );
    let action = actions::choose_nine_key_spelling(
        runtime.handle(),
        runtime.input().runtime.generation(),
        0,
    );
    let expected = runtime.dispatch(action, None).unwrap();
    assert!(expected.transition.handled);
    assert_ne!(selected.status & MSIME_ENGINE_INPUT_HANDLED, 0);
    assert_oracle(
        &input.view_json(),
        runtime.input().view_value().unwrap(),
        "choose nine-key spelling",
    );
    assert_eq!(
        unsafe {
            msime_engine_input_command(input.raw, MSIME_ENGINE_INPUT_COMMAND_CANCEL, null_mut())
        },
        MSIME_ENGINE_OK
    );
    runtime
        .dispatch(
            actions::command(MSIME_ENGINE_INPUT_COMMAND_CANCEL)
                .unwrap()
                .0,
            None,
        )
        .unwrap();
    input.mode(MSIME_ENGINE_INPUT_MODE_KEY_GRID, 2);
    runtime.input_mut().set_key_grid(2).unwrap();
    let mut output = result();
    assert_eq!(
        unsafe {
            msime_engine_input_grid_key(
                input.raw,
                u32::from(b'n'),
                MSIME_ENGINE_GRID_KEY,
                &mut output,
            )
        },
        MSIME_ENGINE_OK
    );
    let expected = runtime.dispatch(actions::grid_key(b'n'), None).unwrap();
    assert!(expected.transition.handled);
    assert_ne!(output.status & MSIME_ENGINE_INPUT_HANDLED, 0);
    assert_oracle(
        &input.view_json(),
        runtime.input().view_value().unwrap(),
        "fourteen-key grid input",
    );
}
