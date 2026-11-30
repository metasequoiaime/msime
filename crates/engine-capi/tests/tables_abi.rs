//! G5 表的视图逐字段对照真实 RustHost 录制；只归一化会话身份，代次、候选和业务字段保持严格。
#![allow(unsafe_code)]
#[path = "../src/input/test_support.rs"]
mod support;
use msime_engine_capi::*;
use serde_json::{json, Value};
use std::ffi::CStr;
use std::mem::size_of;
use std::ptr::null_mut;

fn normalize(value: &mut Value) {
    match value {
        Value::Object(fields) => {
            for (key, value) in fields {
                if (key == "session" || key == "session_id") && value.is_u64() {
                    *value = json!(0);
                } else {
                    normalize(value);
                }
            }
        }
        Value::Array(values) => values.iter_mut().for_each(normalize),
        _ => {}
    }
}

#[test]
fn resolved_tables_replay_the_recorded_rust_host_views_without_business_normalization() {
    let fixture: Value = serde_json::from_slice(
        &std::fs::read(
            std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
                .join("tests/fixtures/tables/plugin_tables.json"),
        )
        .unwrap(),
    )
    .unwrap();
    let mut directory = support::Fixture::new();
    directory.document["preferences"]["doc"]["preferences"] = fixture["preferences"].clone();
    let text = directory.document.to_string();
    let mut input = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut input) },
        MSIME_ENGINE_OK
    );
    let tables = fixture["tables"].to_string();
    assert_eq!(
        unsafe { msime_engine_input_tables_set(input, tables.as_ptr().cast(), tables.len()) },
        MSIME_ENGINE_OK
    );
    for (index, step) in fixture["steps"].as_array().unwrap().iter().enumerate() {
        let op = &step["operation"];
        let code = if let Some(focus) = op["focus"].as_bool() {
            let field = msime_engine_field {
                struct_size: size_of::<msime_engine_field>() as u32,
                op: if focus {
                    MSIME_ENGINE_FOCUS
                } else {
                    MSIME_ENGINE_BLUR
                },
                traits: 0,
            };
            unsafe { msime_engine_input_focus(input, &field, null_mut()) }
        } else if let Some(text) = op["text"].as_str() {
            for byte in text.bytes() {
                let event = msime_engine_key_event {
                    struct_size: size_of::<msime_engine_key_event>() as u32,
                    kind: MSIME_ENGINE_INPUT_KEY_CHAR,
                    codepoint: u32::from(byte),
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
                    unsafe { msime_engine_input_key(input, &event, null_mut()) },
                    MSIME_ENGINE_OK,
                    "step {index}: {op}"
                );
            }
            MSIME_ENGINE_OK
        } else {
            unsafe {
                msime_engine_input_command(
                    input,
                    op["command"].as_u64().unwrap() as u32,
                    null_mut(),
                )
            }
        };
        assert_eq!(code, MSIME_ENGINE_OK, "step {index}: {op}");
        let mut raw = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_view_json(input, &mut raw) },
            MSIME_ENGINE_OK
        );
        let mut view: Value =
            unsafe { serde_json::from_slice(CStr::from_ptr(raw).to_bytes()) }.unwrap();
        unsafe { msime_engine_string_free(raw) };
        normalize(&mut view);
        assert_eq!(view, step["view"], "step {index}: {op}");
    }
    assert_eq!(unsafe { msime_engine_input_free(input) }, MSIME_ENGINE_OK);
}
