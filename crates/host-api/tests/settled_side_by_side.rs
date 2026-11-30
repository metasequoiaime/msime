//! 同一引擎实例里的旧宿主入口与 G4 入口必须遵循相同的落定重排状态机；只归一化独立会话身份和后台线程的轮询次数。
#![allow(unsafe_code)]

#[path = "../../engine-capi/src/input/test_support.rs"]
mod support;

use msime_engine_capi as engine;
use msime_host_api as host;
use serde_json::{json, Value};
use std::ffi::CStr;
use std::mem::size_of;
use std::ptr::null_mut;
use std::time::{Duration, Instant};

fn take(pointer: *mut std::ffi::c_char) -> Value {
    assert!(!pointer.is_null());
    let value: Value =
        serde_json::from_slice(unsafe { CStr::from_ptr(pointer) }.to_bytes()).unwrap();
    unsafe { host::msime_client_string_free(pointer) };
    assert_eq!(value["ok"], true, "{value}");
    value["value"].clone()
}

fn normalized(mut value: Value) -> Value {
    fn visit(value: &mut Value) {
        match value {
            Value::Object(object) => {
                for (key, value) in object {
                    if key == "session" {
                        *value = json!(0);
                    } else {
                        visit(value);
                    }
                }
            }
            Value::Array(values) => values.iter_mut().for_each(visit),
            _ => {}
        }
    }
    visit(&mut value);
    value
}

struct Pair {
    host: u64,
    input: *mut engine::msime_engine_input,
    _host_fixture: support::Fixture,
    _input_fixture: support::Fixture,
}
impl Pair {
    fn new(model: &std::path::Path) -> Self {
        let mut host_fixture = support::Fixture::new();
        let mut input_fixture = support::Fixture::new();
        for fixture in [&mut host_fixture, &mut input_fixture] {
            fixture.document["preferences"]["doc"]["preferences"]["sentence_association"]
                ["neural_desktop"] = json!(true);
            fixture.document["preferences"]["doc"]["preferences"]["sentence_association"]
                ["neural_keyboard"] = json!(false);
        }
        input_fixture.document["resolved"] = json!({"settled_model":model});
        let mut preferences =
            serde_json::to_value(msime_client_core::preferences::Preferences::default()).unwrap();
        for (key, value) in host_fixture.document["preferences"]["doc"]["preferences"]
            .as_object()
            .unwrap()
        {
            preferences[key] = value.clone();
        }
        let paths = &host_fixture.document["paths"];
        let options = json!({"api_version":1,"resources":paths["resources"],"dictionaries":paths["dictionaries"],"user_data":paths["user_data"],"cache":paths["cache"],"preferences_directory":paths["state"],"preferences":preferences,"selection_statistics":false,"keyboard_reranker":false,"settled_model":model}).to_string();
        let host = take(unsafe { host::msime_client_create(options.as_ptr(), options.len()) })
            ["session"]
            .as_u64()
            .unwrap();
        take(host::msime_client_focus(host, true));
        let document = input_fixture.document.to_string();
        let mut input = null_mut();
        assert_eq!(
            unsafe {
                engine::msime_engine_input_new(document.as_ptr().cast(), document.len(), &mut input)
            },
            engine::MSIME_ENGINE_OK
        );
        let field = engine::msime_engine_field {
            struct_size: size_of::<engine::msime_engine_field>() as u32,
            op: engine::MSIME_ENGINE_FOCUS,
            traits: 0,
        };
        assert_eq!(
            unsafe { engine::msime_engine_input_focus(input, &field, null_mut()) },
            engine::MSIME_ENGINE_OK
        );
        Self {
            host,
            input,
            _host_fixture: host_fixture,
            _input_fixture: input_fixture,
        }
    }
    fn type_phrase(&self) {
        for byte in b"nihaonihao" {
            take(host::msime_client_character(self.host, *byte, false));
            let key = engine::msime_engine_key_event {
                struct_size: size_of::<engine::msime_engine_key_event>() as u32,
                kind: engine::MSIME_ENGINE_INPUT_KEY_CHAR,
                codepoint: u32::from(*byte),
                modifiers: 0,
                press: 0,
                caps_lock: 0,
                context_before: 0,
                geometry_id: 0,
                x: 0.0,
                y: 0.0,
            };
            assert_eq!(
                unsafe { engine::msime_engine_input_key(self.input, &key, null_mut()) },
                engine::MSIME_ENGINE_OK
            );
        }
        self.same_view();
    }
    fn same_view(&self) {
        let expected = take(host::msime_client_view(self.host));
        let mut text = null_mut();
        assert_eq!(
            unsafe { engine::msime_engine_input_view_json(self.input, &mut text) },
            engine::MSIME_ENGINE_OK
        );
        let actual: Value =
            serde_json::from_slice(unsafe { CStr::from_ptr(text) }.to_bytes()).unwrap();
        unsafe { engine::msime_engine_string_free(text) };
        assert_eq!(normalized(actual), normalized(expected));
    }
}
impl Drop for Pair {
    fn drop(&mut self) {
        take(host::msime_client_destroy(self.host));
        if !self.input.is_null() {
            assert_eq!(
                unsafe { engine::msime_engine_input_free(self.input) },
                engine::MSIME_ENGINE_OK
            );
        }
    }
}
fn output() -> engine::msime_engine_settled_result {
    engine::msime_engine_settled_result {
        struct_size: size_of::<engine::msime_engine_settled_result>() as u32,
        status: 99,
        token: 0,
        moved: 99,
        current: 99,
        view_changed: 99,
        padding: 99,
    }
}

#[test]
fn settled_calls_match_the_existing_host_state_machine() {
    let model_dir = tempfile::tempdir().unwrap();
    let model = model_dir.path().join("settled.safetensors");
    std::fs::write(
        &model,
        include_bytes!("../../engine-capi/tests/fixture/settled-model.safetensors"),
    )
    .unwrap();
    for accept in [false, true] {
        let pair = Pair::new(&model);
        pair.type_phrase();
        let host_start = take(host::msime_client_start_settled_rerank(pair.host));
        let mut input_start = output();
        assert_eq!(
            unsafe { engine::msime_engine_input_settled_start(pair.input, &mut input_start) },
            engine::MSIME_ENGINE_OK
        );
        assert_eq!(host_start["status"], "pending");
        assert_eq!(input_start.status, engine::MSIME_ENGINE_SETTLED_PENDING);
        let host_token = host_start["token"].as_u64().unwrap();
        assert_ne!(host_token, 0);
        assert_ne!(input_start.token, 0);
        assert_eq!(
            take(host::msime_client_start_settled_rerank(pair.host))["token"],
            host_token
        );
        let mut repeated = output();
        assert_eq!(
            unsafe { engine::msime_engine_input_settled_start(pair.input, &mut repeated) },
            engine::MSIME_ENGINE_OK
        );
        assert_eq!(repeated.token, input_start.token);
        let deadline = Instant::now() + Duration::from_secs(5);
        let host_done = loop {
            let value = take(host::msime_client_poll_settled_rerank(
                pair.host, host_token, accept,
            ));
            if value["status"] != "pending" {
                break value;
            }
            assert!(Instant::now() < deadline);
            std::thread::sleep(Duration::from_millis(1));
        };
        let input_done = loop {
            let mut value = output();
            assert_eq!(
                unsafe {
                    engine::msime_engine_input_settled_poll(
                        pair.input,
                        input_start.token,
                        i32::from(accept),
                        &mut value,
                    )
                },
                engine::MSIME_ENGINE_OK
            );
            if value.status != engine::MSIME_ENGINE_SETTLED_PENDING {
                break value;
            }
            assert!(Instant::now() < deadline);
            std::thread::sleep(Duration::from_millis(1));
        };
        assert_eq!(host_done["status"], "done");
        assert_eq!(input_done.status, engine::MSIME_ENGINE_SETTLED_DONE);
        assert_eq!(host_done["moved"].as_bool(), Some(input_done.moved != 0));
        assert_eq!(
            host_done["current"].as_bool(),
            Some(input_done.current != 0)
        );
        assert_eq!(
            host_done.get("view").is_some(),
            input_done.view_changed != 0
        );
        pair.same_view();
        let stale = take(host::msime_client_poll_settled_rerank(
            pair.host, host_token, true,
        ));
        let mut input_stale = output();
        assert_eq!(
            unsafe {
                engine::msime_engine_input_settled_poll(
                    pair.input,
                    input_start.token,
                    1,
                    &mut input_stale,
                )
            },
            engine::MSIME_ENGINE_OK
        );
        assert_eq!(stale["current"], false);
        assert_eq!(input_stale.current, 0);
        pair.same_view();
    }
    let synchronous = Pair::new(&model);
    synchronous.type_phrase();
    let expected = take(host::msime_client_rerank_settled(synchronous.host));
    let mut actual = output();
    assert_eq!(
        unsafe { engine::msime_engine_input_settled_rerank(synchronous.input, &mut actual) },
        engine::MSIME_ENGINE_OK
    );
    assert_eq!(
        (actual.status, actual.current),
        (engine::MSIME_ENGINE_SETTLED_DONE, 1)
    );
    assert_eq!(expected["moved"].as_bool(), Some(actual.moved != 0));
    synchronous.same_view();
    let jobs = msime_engine_runtime::settled::test_settled_job_count();
    for _ in 0..8 {
        let mut pair = Pair::new(&model);
        pair.type_phrase();
        let mut started = output();
        assert_eq!(
            unsafe { engine::msime_engine_input_settled_start(pair.input, &mut started) },
            engine::MSIME_ENGINE_OK
        );
        assert_eq!(started.status, engine::MSIME_ENGINE_SETTLED_PENDING);
        assert_eq!(
            msime_engine_runtime::settled::test_settled_job_count(),
            jobs + 1
        );
        assert_eq!(
            unsafe { engine::msime_engine_input_free(pair.input) },
            engine::MSIME_ENGINE_OK
        );
        pair.input = null_mut();
        assert_eq!(
            msime_engine_runtime::settled::test_settled_job_count(),
            jobs
        );
    }
}
