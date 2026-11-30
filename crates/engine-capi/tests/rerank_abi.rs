//! G4 使用真实 SQLite 词库和可加载的微型句子模型，检查进程登记、异步令牌与 owner 边界。
#![allow(unsafe_code)]

#[path = "../src/input/test_support.rs"]
mod support;

use msime_engine_capi::*;
use msime_engine_runtime::rerank::mount;
use serde_json::{json, Value};
use std::ffi::CStr;
use std::mem::size_of;
use std::ptr::{null, null_mut};
use std::sync::{Mutex, MutexGuard};
use std::time::{Duration, Instant};

const MODEL: &[u8] = include_bytes!("fixture/settled-model.safetensors");
static SERIAL: Mutex<()> = Mutex::new(());

struct Guard {
    _serial: MutexGuard<'static, ()>,
}
impl Guard {
    fn new() -> Self {
        let guard = SERIAL
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner);
        assert_eq!(msime_engine_rerank_unmount(), MSIME_ENGINE_OK);
        Self { _serial: guard }
    }
}
impl Drop for Guard {
    fn drop(&mut self) {
        assert_eq!(msime_engine_rerank_unmount(), MSIME_ENGINE_OK);
    }
}

fn register(value: Value) -> i32 {
    let text = value.to_string();
    unsafe { msime_engine_rerank_mount(text.as_ptr().cast(), text.len()) }
}

struct Input {
    raw: *mut msime_engine_input,
    _fixture: support::Fixture,
}
impl Input {
    fn new(model: bool, explicit: Option<&str>) -> Self {
        let mut fixture = support::Fixture::new();
        fixture.document["preferences"]["doc"]["preferences"]["sentence_association"]
            ["neural_desktop"] = json!(model);
        fixture.document["preferences"]["doc"]["preferences"]["sentence_association"]
            ["neural_keyboard"] = json!(false);
        if let Some(path) = explicit {
            fixture.document["resolved"] = json!({"settled_model":path});
        }
        let text = fixture.document.to_string();
        let mut raw = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut raw) },
            MSIME_ENGINE_OK
        );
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
            _fixture: fixture,
        }
    }
    fn type_phrase(&self) {
        for codepoint in b"nihaonihao".iter().map(|byte| u32::from(*byte)) {
            let key = msime_engine_key_event {
                struct_size: size_of::<msime_engine_key_event>() as u32,
                kind: MSIME_ENGINE_INPUT_KEY_CHAR,
                codepoint,
                modifiers: 0,
                press: 0,
                caps_lock: 0,
                context_before: 0,
                geometry_id: 0,
                x: 0.0,
                y: 0.0,
            };
            assert_eq!(
                unsafe { msime_engine_input_key(self.raw, &key, null_mut()) },
                MSIME_ENGINE_OK
            );
        }
    }
    fn view(&self) -> Value {
        let mut text = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_view_json(self.raw, &mut text) },
            MSIME_ENGINE_OK
        );
        let value = serde_json::from_slice(unsafe { CStr::from_ptr(text) }.to_bytes()).unwrap();
        unsafe { msime_engine_string_free(text) };
        value
    }
    fn start(&self) -> msime_engine_settled_result {
        let mut result = output();
        assert_eq!(
            unsafe { msime_engine_input_settled_start(self.raw, &mut result) },
            MSIME_ENGINE_OK
        );
        result
    }
    fn poll(&self, token: u64, accept: bool) -> msime_engine_settled_result {
        let mut result = output();
        assert_eq!(
            unsafe {
                msime_engine_input_settled_poll(self.raw, token, i32::from(accept), &mut result)
            },
            MSIME_ENGINE_OK
        );
        result
    }
    fn finish(&self, token: u64, accept: bool) -> msime_engine_settled_result {
        let deadline = Instant::now() + Duration::from_secs(5);
        loop {
            let result = self.poll(token, accept);
            if result.status != MSIME_ENGINE_SETTLED_PENDING {
                return result;
            }
            assert!(Instant::now() < deadline, "真实模型的后台评分未结束");
            std::thread::sleep(Duration::from_millis(1));
        }
    }
}
impl Drop for Input {
    fn drop(&mut self) {
        if !self.raw.is_null() {
            assert_eq!(
                unsafe { msime_engine_input_free(self.raw) },
                MSIME_ENGINE_OK
            );
        }
    }
}
fn output() -> msime_engine_settled_result {
    msime_engine_settled_result {
        struct_size: size_of::<msime_engine_settled_result>() as u32,
        status: 99,
        token: u64::MAX,
        moved: 99,
        current: 99,
        view_changed: 99,
        padding: 99,
    }
}
fn install_model() -> tempfile::TempDir {
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("settled.safetensors");
    std::fs::write(&path, MODEL).unwrap();
    msime_engine_runtime::SentenceModel::load(MODEL).unwrap();
    assert_eq!(register(json!({"settled_model":path})), MSIME_ENGINE_OK);
    dir
}

fn without_session_identity(mut view: Value) -> Value {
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
    visit(&mut view);
    view
}

#[test]
fn rerank_mount_is_atomic_strict_and_idempotent() {
    let _guard = Guard::new();
    let dir = install_model();
    let original = mount::current();
    assert_eq!(
        register(json!({"settled_model":dir.path().join("settled.safetensors")})),
        MSIME_ENGINE_OK
    );
    assert_eq!(mount::current(), original);
    for text in [
        "[]",
        "null",
        "{\"memory_budget\":125829120}",
        "{\"settled_model\":\"relative\"}",
        "{\"settled_model\":\"/first\",\"settled_model\":\"/second\"}",
    ] {
        assert_eq!(
            unsafe { msime_engine_rerank_mount(text.as_ptr().cast(), text.len()) },
            MSIME_ENGINE_INVALID_ARGUMENT,
            "{text}"
        );
        assert_eq!(mount::current(), original);
    }
    assert_eq!(
        unsafe { msime_engine_rerank_mount(null(), 0) },
        MSIME_ENGINE_NULL
    );
    let too_large = vec![b' '; 1024 * 1024 + 1];
    assert_eq!(
        unsafe { msime_engine_rerank_mount(too_large.as_ptr().cast(), too_large.len()) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        unsafe { msime_engine_rerank_mount([0xffu8].as_ptr().cast(), 1) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(msime_engine_rerank_unmount(), MSIME_ENGINE_OK);
    assert_eq!(msime_engine_rerank_unmount(), MSIME_ENGINE_OK);
    assert_eq!(mount::current(), Default::default());
}

#[test]
fn onnx_feature_gates_only_the_onnx_location() {
    let _guard = Guard::new();
    let dir = tempfile::tempdir().unwrap();
    let status = register(json!({"rerank_models":dir.path()}));
    #[cfg(feature = "onnx")]
    assert_eq!(status, MSIME_ENGINE_OK);
    #[cfg(not(feature = "onnx"))]
    assert_eq!(status, MSIME_ENGINE_UNSUPPORTED);
    let _model = install_model();
    let input = Input::new(true, None);
    input.type_phrase();
    assert_eq!(input.start().status, MSIME_ENGINE_SETTLED_PENDING);
}

#[test]
fn registered_model_and_explicit_paths_keep_their_precedence() {
    let _guard = Guard::new();
    let _model = install_model();
    let missing = tempfile::tempdir()
        .unwrap()
        .path()
        .join("absent.safetensors");
    let explicit = Input::new(true, Some(missing.to_str().unwrap()));
    explicit.type_phrase();
    assert_eq!(explicit.start().status, MSIME_ENGINE_SETTLED_DONE);
    let registered = Input::new(true, None);
    registered.type_phrase();
    assert_eq!(registered.start().status, MSIME_ENGINE_SETTLED_PENDING);
    assert_eq!(msime_engine_rerank_unmount(), MSIME_ENGINE_OK);
    let next = Input::new(true, None);
    next.type_phrase();
    assert_eq!(next.start().status, MSIME_ENGINE_SETTLED_DONE);
}

#[test]
fn asynchronous_tokens_are_session_owned_consumed_and_cancellable() {
    let _guard = Guard::new();
    let _model = install_model();
    let input = Input::new(true, None);
    input.type_phrase();
    let before = input.view();
    let started = input.start();
    assert_eq!(started.status, MSIME_ENGINE_SETTLED_PENDING);
    assert_ne!(started.token, 0);
    assert_eq!(input.start().token, started.token);
    let other = Input::new(true, None);
    let foreign = other.poll(started.token, true);
    assert_eq!(
        (foreign.status, foreign.current, foreign.moved),
        (MSIME_ENGINE_SETTLED_DONE, 0, 0)
    );
    let cancelled = input.finish(started.token, false);
    assert_eq!(
        (
            cancelled.status,
            cancelled.current,
            cancelled.moved,
            cancelled.view_changed,
            cancelled.token
        ),
        (MSIME_ENGINE_SETTLED_DONE, 0, 0, 0, 0)
    );
    assert_eq!(input.view(), before);
    assert_eq!(input.poll(started.token, true).current, 0);
    let next = input.start();
    assert_eq!(next.status, MSIME_ENGINE_SETTLED_PENDING);
    assert_ne!(next.token, started.token);
    let finished = input.finish(next.token, true);
    assert_eq!(
        (
            finished.status,
            finished.current,
            finished.token,
            finished.padding
        ),
        (MSIME_ENGINE_SETTLED_DONE, 1, 0, 0)
    );
    assert_eq!(input.poll(next.token, true).current, 0);
}

#[test]
fn synchronous_rerank_matches_the_async_path_and_disabled_models_are_inert() {
    let _guard = Guard::new();
    let _model = install_model();
    let synchronous = Input::new(true, None);
    synchronous.type_phrase();
    let mut result = output();
    assert_eq!(
        unsafe { msime_engine_input_settled_rerank(synchronous.raw, &mut result) },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        (result.status, result.current),
        (MSIME_ENGINE_SETTLED_DONE, 1)
    );
    let asynchronous = Input::new(true, None);
    asynchronous.type_phrase();
    let started = asynchronous.start();
    let finished = asynchronous.finish(started.token, true);
    assert_eq!(
        (result.moved, result.view_changed),
        (finished.moved, finished.view_changed)
    );
    assert_eq!(
        without_session_identity(synchronous.view()),
        without_session_identity(asynchronous.view())
    );
    let disabled = Input::new(false, None);
    disabled.type_phrase();
    let before = disabled.view();
    let done = disabled.start();
    assert_eq!(
        (done.status, done.token, done.moved),
        (MSIME_ENGINE_SETTLED_DONE, 0, 0)
    );
    assert_eq!(disabled.view(), before);
}

#[test]
fn output_errors_and_foreign_threads_do_not_start_or_consume_work() {
    let _guard = Guard::new();
    let _model = install_model();
    let input = Input::new(true, None);
    input.type_phrase();
    let before = input.view();
    let mut short = output();
    short.struct_size = 4;
    assert_eq!(
        unsafe { msime_engine_input_settled_start(input.raw, &mut short) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(short.status, 99);
    assert_eq!(
        unsafe { msime_engine_input_settled_start(input.raw, null_mut()) },
        MSIME_ENGINE_NULL
    );
    assert_eq!(
        unsafe { msime_engine_input_settled_poll(input.raw, 0, 2, &mut output()) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        unsafe { msime_engine_input_settled_rerank(null_mut(), &mut output()) },
        MSIME_ENGINE_NULL
    );
    let address = input.raw as usize;
    let status = std::thread::spawn(move || unsafe {
        msime_engine_input_settled_start(address as *mut msime_engine_input, &mut output())
    })
    .join()
    .unwrap();
    assert_eq!(status, MSIME_ENGINE_WRONG_THREAD);
    assert_eq!(input.view(), before);
}

#[test]
fn freeing_an_input_abandons_its_in_flight_score() {
    let _guard = Guard::new();
    let _model = install_model();
    for _ in 0..8 {
        let mut input = Input::new(true, None);
        input.type_phrase();
        assert_eq!(input.start().status, MSIME_ENGINE_SETTLED_PENDING);
        assert_eq!(
            unsafe { msime_engine_input_free(input.raw) },
            MSIME_ENGINE_OK
        );
        input.raw = null_mut();
    }
    let fresh = Input::new(true, None);
    fresh.type_phrase();
    let started = fresh.start();
    assert_eq!(fresh.finish(started.token, true).current, 1);
}
