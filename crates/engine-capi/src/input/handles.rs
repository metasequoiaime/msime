//! 全局只登记线程身份和刷新请求；包含非 Send 提供者的会话仅由创建线程的 TLS 访问。

use crate::abi::{guard, msime_engine_input, panic_message, Failure, Outcome};
use crate::{
    MSIME_ENGINE_BUSY, MSIME_ENGINE_FAILED, MSIME_ENGINE_INVALID_ARGUMENT, MSIME_ENGINE_PANIC,
    MSIME_ENGINE_STALE, MSIME_ENGINE_STORAGE, MSIME_ENGINE_UNSUPPORTED, MSIME_ENGINE_WRONG_THREAD,
};
use msime_engine_runtime::session::dispatch::Dispatched;
use msime_engine_runtime::session::standalone::{StandaloneError, StandaloneSession};
use msime_engine_runtime::View;
use std::cell::RefCell;
use std::collections::HashMap;
use std::rc::{Rc, Weak};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex, MutexGuard, OnceLock};
use std::thread::{self, ThreadId};

struct Registration {
    owner: ThreadId,
    pending_flush: AtomicBool,
    callback_active: Arc<AtomicBool>,
}
struct Handle {
    registration: Arc<Registration>,
    state: RefCell<InputState>,
}

/// 后续 G4/G5 入口也经 `with_input` 借用；`session` 不得离开回调、跨线程移动或跨入口保留引用。
pub(crate) struct InputState {
    pub(crate) session: StandaloneSession,
    pub(crate) scripts: Option<crate::scripts::Bindings>,
    callback_active: Arc<AtomicBool>,
    pub(super) view: Option<View>,
    pub(super) result: Option<Dispatched>,
    poisoned: bool,
    closing: bool,
}

impl InputState {
    pub(crate) fn flush_scripts(&self) -> Outcome {
        self.script_callbacks(|| {
            self.scripts
                .as_ref()
                .map_or(Ok(()), crate::scripts::Bindings::flush)
        })
    }

    pub(crate) fn script_callbacks<T>(&self, body: impl FnOnce() -> T) -> T {
        struct Active<'a>(&'a AtomicBool);
        impl Drop for Active<'_> {
            fn drop(&mut self) {
                self.0.store(false, Ordering::Release);
            }
        }
        self.callback_active.store(true, Ordering::Release);
        let _active = Active(&self.callback_active);
        body()
    }

    fn attach_scripts(&mut self) {
        if let Some(scripts) = &self.scripts {
            scripts.attach(&mut self.session);
        }
    }
    pub(super) fn view(&mut self) -> &View {
        self.view
            .get_or_insert_with(|| self.session.input().runtime.view())
    }
    pub(super) fn revision(&mut self, generation: u64) -> Outcome {
        if self.view().generation != generation {
            return Err(Failure::new(
                MSIME_ENGINE_STALE,
                "candidate generation is stale",
            ));
        }
        Ok(())
    }
}

thread_local! { static LOCAL: RefCell<HashMap<usize, Weak<Handle>>> = RefCell::new(HashMap::new()); }
static REGISTRY: OnceLock<Mutex<HashMap<usize, Arc<Registration>>>> = OnceLock::new();
fn registry() -> MutexGuard<'static, HashMap<usize, Arc<Registration>>> {
    REGISTRY
        .get_or_init(Mutex::default)
        .lock()
        .unwrap_or_else(|error| error.into_inner())
}

pub(super) fn register(session: StandaloneSession) -> *mut msime_engine_input {
    let registration = Arc::new(Registration {
        owner: thread::current().id(),
        pending_flush: AtomicBool::new(false),
        callback_active: Arc::default(),
    });
    let handle = Rc::new(Handle {
        registration: registration.clone(),
        state: RefCell::new(InputState {
            session,
            scripts: None,
            callback_active: registration.callback_active.clone(),
            view: None,
            result: None,
            poisoned: false,
            closing: false,
        }),
    });
    let pointer = Rc::as_ptr(&handle) as usize;
    LOCAL.with(|local| local.borrow_mut().insert(pointer, Rc::downgrade(&handle)));
    registry().insert(pointer, registration);
    Rc::into_raw(handle).cast_mut().cast()
}

fn lookup(input: *const msime_engine_input) -> Outcome<Rc<Handle>> {
    if input.is_null() {
        return Err(Failure::null("input"));
    }
    let registration = registry()
        .get(&(input as usize))
        .cloned()
        .ok_or_else(|| Failure::invalid("unknown input handle"))?;
    if registration.owner != thread::current().id() {
        return Err(Failure::new(
            MSIME_ENGINE_WRONG_THREAD,
            "input handle belongs to another thread; call and free it on its owner thread",
        ));
    }
    LOCAL
        .with(|local| {
            local
                .borrow()
                .get(&(input as usize))
                .and_then(Weak::upgrade)
        })
        .ok_or_else(|| Failure::invalid("input handle is unavailable"))
}

/// 次序固定：核对 owner → try_borrow（重入报 BUSY）→ 核对 poison → 作废上次借出值 → 处理待 flush → 执行回调。刷新和回调的 panic 都作废句柄；BUSY 不消费待 flush 标记。
pub(crate) fn with_input(
    input: *const msime_engine_input,
    body: impl FnOnce(&mut InputState) -> Outcome,
) -> i32 {
    guard(|| call_input(input, true, false, body))
}

/// 已关闭但写回失败的会话仍可在 owner 安全点发布诊断，不能重新进入按键路径。
pub(crate) fn with_input_safe_point(
    input: *const msime_engine_input,
    body: impl FnOnce(&mut InputState) -> Outcome,
) -> i32 {
    guard(|| call_input(input, true, true, body))
}

// 同一个 flush_all 会访问多个句柄，跳过 BUSY 时不应留下嵌套 C guard 的 last_error。
fn call_input(
    input: *const msime_engine_input,
    invalidate_borrows: bool,
    allow_closing: bool,
    body: impl FnOnce(&mut InputState) -> Outcome,
) -> Outcome {
    let handle = lookup(input)?;
    let mut state = handle
        .state
        .try_borrow_mut()
        .map_err(|_| Failure::new(MSIME_ENGINE_BUSY, "reentrant call on input handle"))?;
    if state.closing && !allow_closing {
        return Err(Failure::new(
            MSIME_ENGINE_STORAGE,
            "input is closing; retry an owner flush or free",
        ));
    }
    if state.poisoned && !(allow_closing && state.closing) {
        return Err(Failure::new(
            MSIME_ENGINE_PANIC,
            "input handle is poisoned; free it on its owner thread",
        ));
    }
    if invalidate_borrows {
        state.view = None;
        state.result = None;
    }
    match std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        if handle
            .registration
            .pending_flush
            .swap(false, Ordering::AcqRel)
        {
            state.session.flush_statistics();
        }
        body(&mut state)?;
        state.attach_scripts();
        Ok(())
    })) {
        Ok(outcome) => outcome,
        Err(payload) => {
            state.poisoned = true;
            Err(Failure::new(
                MSIME_ENGINE_PANIC,
                panic_message(payload.as_ref()),
            ))
        }
    }
}

pub(super) fn release(input: *mut msime_engine_input) -> Outcome {
    release_with(input, |_| Ok(()))
}

pub(crate) fn release_with(
    input: *mut msime_engine_input,
    after_destroy: impl FnOnce(&InputState) -> Outcome,
) -> Outcome {
    if input.is_null() {
        return Ok(());
    }
    let handle = lookup(input)?;
    let mut state = handle
        .state
        .try_borrow_mut()
        .map_err(|_| Failure::new(MSIME_ENGINE_BUSY, "cannot free a busy input handle"))?;
    state.closing = true;
    state.view = None;
    state.result = None;
    state.session.prepare_close();
    state.flush_scripts()?;
    after_destroy(&state)?;
    drop(state);
    registry().remove(&(input as usize));
    LOCAL.with(|local| local.borrow_mut().remove(&(input as usize)));
    // SAFETY: register 交出了一个 Rc 强引用；只在 owner 核对和移除注册后归还它，别的线程从不解引用这个指针。
    drop(unsafe { Rc::from_raw(input.cast::<Handle>()) });
    Ok(())
}

pub(super) fn flush_all() -> Outcome {
    let owner = thread::current().id();
    if registry()
        .values()
        .any(|value| value.owner == owner && value.callback_active.load(Ordering::Acquire))
    {
        return Err(Failure::new(
            MSIME_ENGINE_BUSY,
            "reentrant flush during a script storage callback",
        ));
    }
    let own: Vec<usize> = registry()
        .iter()
        .filter_map(|(&key, value)| {
            value.pending_flush.store(true, Ordering::Release);
            (value.owner == owner).then_some(key)
        })
        .collect();
    let mut failure = None;
    for key in own {
        if let Err(error) = call_input(key as *const msime_engine_input, false, true, |state| {
            state.flush_scripts()
        }) {
            if error.code != MSIME_ENGINE_BUSY && failure.is_none() {
                failure = Some(error);
            }
        }
    }
    let spool = msime_engine_runtime::spool::flush()
        .map_err(|error| Failure::new(MSIME_ENGINE_STORAGE, error.to_string()));
    msime_engine::flush_personal_learning();
    spool?;
    failure.map_or(Ok(()), Err)
}

pub(super) fn standalone_failure(error: StandaloneError) -> Failure {
    use msime_engine_runtime::prefs::reader::ReadError;
    let code = match &error {
        StandaloneError::UnsupportedVersion
        | StandaloneError::Preferences(ReadError::UnsupportedFormat) => MSIME_ENGINE_UNSUPPORTED,
        StandaloneError::StaleRevision => MSIME_ENGINE_STALE,
        StandaloneError::DictionaryBusy => MSIME_ENGINE_BUSY,
        StandaloneError::DictionaryUnavailable | StandaloneError::Preferences(ReadError::Io(_)) => {
            MSIME_ENGINE_STORAGE
        }
        StandaloneError::Engine(_) => MSIME_ENGINE_FAILED,
        _ => MSIME_ENGINE_INVALID_ARGUMENT,
    };
    Failure::new(code, error.to_string())
}

#[cfg(test)]
#[path = "test_support.rs"]
pub(crate) mod test_support;

#[cfg(test)]
mod tests {
    use super::test_support as support;
    use super::*;

    fn input() -> (support::Fixture, *mut msime_engine_input) {
        let fixture = support::Fixture::new();
        let mut session = msime_engine_runtime::session::standalone::StandaloneSession::open(
            fixture.document.to_string().as_bytes(),
            msime_engine_runtime::session::standalone::SessionUse::Input,
        )
        .unwrap()
        .0;
        session.focus(true).unwrap();
        (fixture, register(session))
    }

    #[test]
    fn reentrant_calls_and_free_are_busy_and_leave_the_owner_usable() {
        let (_fixture, input) = input();
        assert_eq!(
            with_input(input, |_| {
                assert_eq!(with_input(input, |_| unreachable!()), MSIME_ENGINE_BUSY);
                assert_eq!(release(input).unwrap_err().code, MSIME_ENGINE_BUSY);
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        assert_eq!(with_input(input, |_| Ok(())), crate::MSIME_ENGINE_OK);
        release(input).unwrap();
    }

    #[test]
    fn panic_poisoning_rejects_future_calls_but_allows_owner_free() {
        let (_fixture, input) = input();
        assert_eq!(
            with_input(input, |_| panic!("synthetic input panic")),
            MSIME_ENGINE_PANIC
        );
        assert_eq!(with_input(input, |_| unreachable!()), MSIME_ENGINE_PANIC);
        let address = input as usize;
        assert_eq!(
            std::thread::spawn(move || with_input(
                address as *const msime_engine_input,
                |_| unreachable!()
            ))
            .join()
            .unwrap(),
            MSIME_ENGINE_WRONG_THREAD
        );
        release(input).unwrap();
    }

    #[test]
    fn flush_all_skips_a_busy_handle_and_preserves_its_pending_request() {
        let (_fixture, input) = input();
        assert_eq!(
            with_input(input, |_| {
                assert_eq!(crate::msime_engine_flush_all(), crate::MSIME_ENGINE_OK);
                assert!(
                    unsafe { std::ffi::CStr::from_ptr(crate::msime_engine_last_error()) }
                        .is_empty()
                );
                assert!(lookup(input)
                    .unwrap()
                    .registration
                    .pending_flush
                    .load(Ordering::Acquire));
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        assert_eq!(
            with_input(input, |_| {
                assert!(!lookup(input)
                    .unwrap()
                    .registration
                    .pending_flush
                    .load(Ordering::Acquire));
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        release(input).unwrap();
    }

    #[test]
    fn view_json_is_byte_identical_to_the_same_handles_runtime_value() {
        let (_fixture, input) = input();
        for byte in b"nihao" {
            assert_eq!(
                with_input(input, |state| {
                    state
                        .session
                        .dispatch(
                            msime_engine_runtime::session::actions::character(*byte, false),
                            None,
                        )
                        .unwrap();
                    Ok(())
                }),
                crate::MSIME_ENGINE_OK
            );
            let mut expected = String::new();
            assert_eq!(
                with_input(input, |state| {
                    expected = serde_json::to_string(&state.session.input().view_value().unwrap())
                        .unwrap();
                    Ok(())
                }),
                crate::MSIME_ENGINE_OK
            );
            let mut actual = std::ptr::null_mut();
            assert_eq!(
                unsafe { crate::msime_engine_input_view_json(input, &mut actual) },
                crate::MSIME_ENGINE_OK
            );
            let bytes = unsafe { std::ffi::CStr::from_ptr(actual) }.to_bytes();
            assert_eq!(bytes, expected.as_bytes());
            unsafe { crate::msime_engine_string_free(actual) };
        }
        release(input).unwrap();
    }

    #[test]
    fn invalid_key_arguments_leave_caps_lock_and_runtime_unchanged() {
        use crate::msime_engine_key_event;
        let (_fixture, input) = input();
        assert_eq!(
            with_input(input, |state| {
                state.session.input_mut().set_caps_lock(true);
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        let valid = msime_engine_key_event {
            struct_size: std::mem::size_of::<msime_engine_key_event>() as u32,
            kind: crate::MSIME_ENGINE_INPUT_KEY_CHAR,
            codepoint: u32::from(b'n'),
            modifiers: 0,
            press: 0,
            caps_lock: 0,
            context_before: 0,
            geometry_id: 0,
            x: 0.0,
            y: 0.0,
        };
        let mut invalid = Vec::new();
        let mut key = valid;
        key.struct_size = 4;
        invalid.push((key, crate::MSIME_ENGINE_INVALID_ARGUMENT));
        let mut key = valid;
        key.kind = 999;
        invalid.push((key, crate::MSIME_ENGINE_UNSUPPORTED));
        let mut key = valid;
        key.modifiers = 2;
        invalid.push((key, crate::MSIME_ENGINE_UNSUPPORTED));
        let mut key = valid;
        key.codepoint = 0xd800;
        invalid.push((key, crate::MSIME_ENGINE_INVALID_ARGUMENT));
        let mut key = valid;
        key.codepoint = 0x4e00;
        invalid.push((key, crate::MSIME_ENGINE_UNSUPPORTED));
        let mut key = valid;
        key.kind = crate::MSIME_ENGINE_INPUT_KEY_PUNCT;
        key.codepoint = u32::from(b',');
        key.context_before = 0xd800;
        invalid.push((key, crate::MSIME_ENGINE_INVALID_ARGUMENT));
        for kind in [
            crate::MSIME_ENGINE_INPUT_KEY_PUNCT,
            crate::MSIME_ENGINE_INPUT_KEY_PUNCT_ASCII,
        ] {
            let mut key = valid;
            key.kind = kind;
            invalid.push((key, crate::MSIME_ENGINE_INVALID_ARGUMENT));
        }
        for (key, expected) in invalid {
            assert_eq!(
                unsafe { crate::msime_engine_input_key(input, &key, std::ptr::null_mut()) },
                expected
            );
            assert_eq!(
                with_input(input, |state| {
                    assert!(state.session.input().caps_lock);
                    assert!(state.session.input().runtime.view().preedit.is_empty());
                    Ok(())
                }),
                crate::MSIME_ENGINE_OK
            );
        }
        let mut output: crate::msime_engine_input_result = unsafe { std::mem::zeroed() };
        output.struct_size = 4;
        assert_eq!(
            unsafe { crate::msime_engine_input_key(input, &valid, &mut output) },
            crate::MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(
            with_input(input, |state| {
                assert!(state.session.input().caps_lock);
                assert!(state.session.input().runtime.view().preedit.is_empty());
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        release(input).unwrap();
    }

    #[test]
    fn global_flush_keeps_borrowed_view_and_result_buffers_alive() {
        let (_fixture, input) = input();
        let key = crate::msime_engine_key_event {
            struct_size: std::mem::size_of::<crate::msime_engine_key_event>() as u32,
            kind: crate::MSIME_ENGINE_INPUT_KEY_CHAR,
            codepoint: u32::from(b'n'),
            modifiers: 0,
            press: 0,
            caps_lock: 0,
            context_before: 0,
            geometry_id: 0,
            x: 0.0,
            y: 0.0,
        };
        let mut result: crate::msime_engine_input_result = unsafe { std::mem::zeroed() };
        result.struct_size = std::mem::size_of_val(&result) as u32;
        assert_eq!(
            unsafe { crate::msime_engine_input_key(input, &key, &mut result) },
            crate::MSIME_ENGINE_OK
        );
        assert_eq!(crate::msime_engine_flush_all(), crate::MSIME_ENGINE_OK);
        // 先确认所有权仍在，再读取借出的指针；失败用例不解引用已经失效的地址。
        assert!(lookup(input).unwrap().state.borrow().result.is_some());
        assert_eq!(
            unsafe {
                std::slice::from_raw_parts(result.preedit.ptr.cast::<u8>(), result.preedit.len)
            },
            b"n"
        );
        let mut view: crate::msime_engine_input_view_data = unsafe { std::mem::zeroed() };
        view.struct_size = std::mem::size_of_val(&view) as u32;
        assert_eq!(
            unsafe { crate::msime_engine_input_view(input, &mut view) },
            crate::MSIME_ENGINE_OK
        );
        assert_eq!(crate::msime_engine_flush_all(), crate::MSIME_ENGINE_OK);
        assert!(lookup(input).unwrap().state.borrow().view.is_some());
        assert_eq!(
            unsafe { std::slice::from_raw_parts(view.preedit.ptr.cast::<u8>(), view.preedit.len) },
            b"n"
        );
        release(input).unwrap();
    }

    #[test]
    fn c_geometry_registration_installs_and_clears_the_runtime_geometry() {
        let (_fixture, input) = input();
        let keys: Vec<_> = (0..26)
            .map(|index| [10.0 * index as f32, 0.0, 10.0, 14.0])
            .collect();
        let json = serde_json::json!({"id":9,"keys":keys}).to_string();
        assert_eq!(
            unsafe {
                crate::msime_engine_input_set_key_geometry(input, json.as_ptr().cast(), json.len())
            },
            crate::MSIME_ENGINE_OK
        );
        assert_eq!(
            with_input(input, |state| {
                assert!(state
                    .session
                    .input()
                    .runtime
                    .key_touch(b'a', 9, 0.0, 0.0)
                    .is_some());
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        let invalid = b"{\"id\":10,\"keys\":[]}";
        assert_eq!(
            unsafe {
                crate::msime_engine_input_set_key_geometry(
                    input,
                    invalid.as_ptr().cast(),
                    invalid.len(),
                )
            },
            crate::MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(
            with_input(input, |state| {
                assert!(state
                    .session
                    .input()
                    .runtime
                    .key_touch(b'a', 9, 0.0, 0.0)
                    .is_some());
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        assert_eq!(
            unsafe { crate::msime_engine_input_set_key_geometry(input, std::ptr::null(), 0) },
            crate::MSIME_ENGINE_OK
        );
        assert_eq!(
            with_input(input, |state| {
                assert_eq!(
                    state.session.input().runtime.key_touch(b'a', 9, 0.0, 0.0),
                    None
                );
                Ok(())
            }),
            crate::MSIME_ENGINE_OK
        );
        release(input).unwrap();
    }
}
