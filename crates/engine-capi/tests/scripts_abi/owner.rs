use super::*;
#[path = "../../src/input/test_support.rs"]
mod support;
use msime_engine_runtime::scripts::host::{
    insert_ready, insert_ready_with_data, TEST_SCRIPT_LOG, TEST_SWITCH,
};
use msime_engine_runtime::scripts::{compile_text, Capability, CapabilitySet, Declaration, Hook};
use serde_json::{json, Value};
use std::collections::VecDeque;
use std::ffi::{c_char, c_void};
use std::mem::size_of;
use std::ptr::null_mut;
use std::sync::atomic::{AtomicU64, Ordering};
use std::thread::{self, ThreadId};

static NEXT_HASH: AtomicU64 = AtomicU64::new(1);

struct Input {
    raw: *mut msime_engine_input,
    fixture: support::Fixture,
}
impl Input {
    fn new() -> Self {
        Self::document(|_| {})
    }
    fn document(edit: impl FnOnce(&mut Value)) -> Self {
        TEST_SWITCH.with(|switch| switch.set(Some(true)));
        TEST_SCRIPT_LOG.with(|log| log.borrow_mut().clear());
        let mut fixture = support::Fixture::new();
        edit(&mut fixture.document);
        let text = fixture.document.to_string();
        let mut raw = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut raw) },
            MSIME_ENGINE_OK
        );
        Self { raw, fixture }
    }
    fn bind(&self, pack: &Value, store: Option<&mut Store>) -> i32 {
        let text = json!({"packs":[pack]}).to_string();
        self.bind_text(&text, store)
    }
    fn bind_text(&self, text: &str, store: Option<&mut Store>) -> i32 {
        let callbacks = store.map(|store| store.callbacks(self.raw));
        unsafe {
            msime_engine_input_scripts_set(
                self.raw,
                text.as_ptr().cast(),
                text.len(),
                callbacks.as_ref().map_or(std::ptr::null(), |value| value),
            )
        }
    }
    fn opt_in(&self) {
        let mut applied = -1;
        assert_eq!(
            unsafe {
                msime_engine_input_set_mode(
                    self.raw,
                    MSIME_ENGINE_INPUT_MODE_LIFECYCLE,
                    0,
                    &mut applied,
                )
            },
            MSIME_ENGINE_OK
        );
        assert_eq!(applied, 0);
        assert_eq!(
            self.focus(MSIME_ENGINE_TRAITS, MSIME_ENGINE_TRAIT_KNOWN),
            MSIME_ENGINE_OK
        );
        assert_eq!(self.focus(MSIME_ENGINE_FOCUS, 0), MSIME_ENGINE_OK);
    }
    fn focus(&self, op: u32, traits: u32) -> i32 {
        let field = msime_engine_field {
            struct_size: size_of::<msime_engine_field>() as u32,
            op,
            traits,
        };
        unsafe { msime_engine_input_focus(self.raw, &field, null_mut()) }
    }
    fn key(&self, byte: u8) -> i32 {
        let event = msime_engine_key_event {
            struct_size: size_of::<msime_engine_key_event>() as u32,
            kind: MSIME_ENGINE_INPUT_KEY_CHAR,
            codepoint: u32::from(byte),
            modifiers: 0,
            press: 0,
            caps_lock: 0,
            context_before: 0,
            geometry_id: 0,
            x: 0.0,
            y: 0.0,
        };
        unsafe { msime_engine_input_key(self.raw, &event, null_mut()) }
    }
    fn close(&mut self) -> i32 {
        let code = unsafe { msime_engine_input_free(self.raw) };
        if code == MSIME_ENGINE_OK {
            self.raw = null_mut();
        }
        code
    }
}

#[path = "commands.rs"]
mod commands;
#[path = "health.rs"]
mod health;
#[path = "pending.rs"]
mod pending;
impl Drop for Input {
    fn drop(&mut self) {
        if !self.raw.is_null() {
            assert_eq!(self.close(), MSIME_ENGINE_OK);
        }
        TEST_SWITCH.with(|switch| switch.set(None));
    }
}

struct Store {
    owner: ThreadId,
    input: *mut msime_engine_input,
    initial: Vec<u8>,
    read_result: i32,
    reads: usize,
    writes: Vec<(String, u64, Vec<u8>)>,
    results: VecDeque<i32>,
    wrong_thread: bool,
    reentry: Vec<[i32; 3]>,
}
impl Store {
    fn new(initial: &[u8]) -> Self {
        Self {
            owner: thread::current().id(),
            input: null_mut(),
            initial: initial.to_vec(),
            read_result: MSIME_ENGINE_STORAGE_SAVED,
            reads: 0,
            writes: Vec::new(),
            results: VecDeque::new(),
            wrong_thread: false,
            reentry: Vec::new(),
        }
    }
    fn callbacks(&mut self, input: *mut msime_engine_input) -> msime_engine_script_storage {
        self.input = input;
        msime_engine_script_storage {
            struct_size: size_of::<msime_engine_script_storage>() as u32,
            context: (self as *mut Self).cast(),
            read: Some(read),
            write: Some(write),
        }
    }
    fn reenter(&mut self) {
        self.wrong_thread |= thread::current().id() != self.owner;
        let empty = br#"{"packs":[]}"#;
        self.reentry.push(unsafe {
            [
                msime_engine_input_free(self.input),
                msime_engine_input_scripts_set(
                    self.input,
                    empty.as_ptr().cast(),
                    empty.len(),
                    std::ptr::null(),
                ),
                msime_engine_flush_all(),
            ]
        });
    }
}
unsafe extern "C" fn read(
    context: *mut c_void,
    _id: *const c_char,
    _id_len: usize,
    buffer: *mut u8,
    capacity: usize,
    len: *mut usize,
    epoch: *mut u64,
) -> i32 {
    let store = unsafe { &mut *context.cast::<Store>() };
    store.reenter();
    store.reads += 1;
    if store.initial.len() > capacity {
        return MSIME_ENGINE_STORAGE_FAILED;
    }
    unsafe {
        std::ptr::copy_nonoverlapping(store.initial.as_ptr(), buffer, store.initial.len());
        len.write(store.initial.len());
        epoch.write(17);
    }
    store.read_result
}
unsafe extern "C" fn write(
    context: *mut c_void,
    id: *const c_char,
    id_len: usize,
    epoch: u64,
    bytes: *const u8,
    len: usize,
) -> i32 {
    let store = unsafe { &mut *context.cast::<Store>() };
    store.reenter();
    let id = String::from_utf8(unsafe { std::slice::from_raw_parts(id.cast(), id_len) }.to_vec())
        .unwrap();
    let bytes = unsafe { std::slice::from_raw_parts(bytes, len) }.to_vec();
    store.writes.push((id, epoch, bytes));
    store
        .results
        .pop_front()
        .unwrap_or(MSIME_ENGINE_STORAGE_SAVED)
}

// 与 host-api 的 memo 测试相同：真实 storage_read/write import 读取整块、记录旧值并追加一个字节。destroy 的 composition_end 追加 d，其余追加 x。
const MEMO: &str = r#"(module
  (import "msime" "storage_read" (func $read (param i32 i32 i32) (result i32)))
  (import "msime" "storage_write" (func $write (param i32 i32) (result i32)))
  (import "msime" "log" (func $log (param i32 i32 i32)))
  (memory (export "memory") 1)
  (func (export "msime_abi") (result i32) i32.const 1)
  (func (export "msime_on_event") (param $kind i32) (result i32) (local $n i32)
    (local.set $n (call $read (i32.const 0) (i32.const 0) (i32.const 64)))
    (call $log (local.get $kind) (i32.const 0) (local.get $n))
    (i32.store8 (local.get $n) (if (result i32) (i32.eq (local.get $kind) (i32.const 11)) (then (i32.const 100)) (else (i32.const 120))))
    (drop (call $write (i32.const 0) (i32.add (local.get $n) (i32.const 1))))
    i32.const 0))"#;

fn memo(input: &Input, hooks: &[Hook]) -> Value {
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    let declaration = Declaration {
        capabilities: CapabilitySet::EMPTY.with(Capability::PersistData),
        hooks: hooks.iter().copied().collect(),
        memory_pages: 1,
    };
    let module = compile_text(MEMO, declaration).unwrap();
    insert_ready(input.fixture.root.path(), &hash, module);
    json!({"id":"memo","hash":hash,"module":[0,97,115,109,1,0,0,0],"declaration":{"permissions":["persist_data"],"hooks":hooks.iter().map(|hook|hook.as_str()).collect::<Vec<_>>(),"memory_pages":1},"granted":["persist_data"]})
}
fn take_log() -> Vec<(i32, String)> {
    TEST_SCRIPT_LOG.with(|log| std::mem::take(&mut *log.borrow_mut()))
}
fn assert_owner(store: &Store) {
    assert!(!store.wrong_thread);
    assert!(!store.reentry.is_empty());
    assert!(
        store
            .reentry
            .iter()
            .all(|codes| *codes == [MSIME_ENGINE_BUSY; 3]),
        "{:?}",
        store.reentry
    );
}

#[test]
fn pending_binding_survives_lifecycle_opt_in_and_refusal_clears_the_real_plugin_buffer() {
    let mut store = Store::new(b"seed");
    let mut input = Input::new();
    let pack = memo(&input, &[Hook::Input]);
    assert_eq!(input.bind(&pack, Some(&mut store)), MSIME_ENGINE_OK);
    assert_eq!(store.reads, 1);
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    assert!(take_log().is_empty());
    input.opt_in();
    assert_eq!(input.key(b'i'), MSIME_ENGINE_OK);
    assert_eq!(take_log(), [(Hook::Input.code(), "seed".into())]);
    assert!(store.writes.is_empty());
    store.results.push_back(MSIME_ENGINE_STORAGE_REFUSED);
    assert_eq!(msime_engine_flush_all(), MSIME_ENGINE_OK);
    assert_eq!(store.writes[0], ("memo".into(), 17, b"seedx".to_vec()));
    assert_eq!(input.key(b'h'), MSIME_ENGINE_OK);
    assert_eq!(take_log(), [(Hook::Input.code(), "".into())]);
    assert_eq!(input.close(), MSIME_ENGINE_OK);
    assert_eq!(store.writes[1].2, b"x");
    assert_owner(&store);
}

#[test]
fn failed_free_retains_old_context_closes_once_and_explicit_owner_flush_can_retry() {
    let mut store = Store::new(b"");
    let mut input = Input::new();
    let pack = memo(&input, &[Hook::Input, Hook::CompositionEnd]);
    assert_eq!(input.bind(&pack, Some(&mut store)), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    store.results.push_back(MSIME_ENGINE_STORAGE_FAILED);
    assert_eq!(input.close(), MSIME_ENGINE_STORAGE);
    let events = take_log();
    assert_eq!(
        events.iter().map(|(hook, _)| *hook).collect::<Vec<_>>(),
        [Hook::Input.code(), Hook::CompositionEnd.code()]
    );
    assert_eq!(store.writes[0].2, b"xd");
    assert_eq!(input.key(b'i'), MSIME_ENGINE_STORAGE);
    assert_eq!(
        input.bind_text(r#"{"packs":[]}"#, None),
        MSIME_ENGINE_STORAGE
    );
    assert!(take_log().is_empty());
    assert_eq!(msime_engine_flush_all(), MSIME_ENGINE_OK);
    assert_eq!(store.writes[1], store.writes[0]);
    assert_eq!(input.close(), MSIME_ENGINE_OK);
    assert!(take_log().is_empty());
    assert_eq!(store.writes.len(), 2);
    assert_owner(&store);
}

#[test]
fn failed_replacement_keeps_only_old_context_and_success_stops_calling_it() {
    let mut old = Store::new(b"old");
    let mut new = Store::new(b"new");
    let mut input = Input::new();
    let pack = memo(&input, &[Hook::Input]);
    assert_eq!(input.bind(&pack, Some(&mut old)), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    old.results.push_back(MSIME_ENGINE_STORAGE_FAILED);
    assert_eq!(input.bind(&pack, Some(&mut new)), MSIME_ENGINE_STORAGE);
    assert_eq!(new.reads, 0);
    assert_eq!(old.writes[0].2, b"oldx");
    assert_eq!(input.key(b'i'), MSIME_ENGINE_OK);
    assert_eq!(
        take_log(),
        [
            (Hook::Input.code(), "old".into()),
            (Hook::Input.code(), "oldx".into())
        ]
    );
    assert_eq!(input.bind(&pack, Some(&mut new)), MSIME_ENGINE_OK);
    let old_counts = (old.reads, old.writes.len(), old.reentry.len());
    assert_eq!(input.key(b'h'), MSIME_ENGINE_OK);
    assert_eq!(take_log(), [(Hook::Input.code(), "new".into())]);
    assert_eq!(input.close(), MSIME_ENGINE_OK);
    assert_eq!((old.reads, old.writes.len(), old.reentry.len()), old_counts);
    assert_eq!(new.writes[0].2, b"newx");
    assert_owner(&old);
    assert_owner(&new);
}

#[test]
fn cross_thread_flush_only_marks_statistics_and_never_writes_on_the_next_key() {
    let mut store = Store::new(b"");
    let mut input = Input::new();
    let pack = memo(&input, &[Hook::Input]);
    assert_eq!(input.bind(&pack, Some(&mut store)), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    assert_eq!(
        thread::spawn(|| msime_engine_flush_all()).join().unwrap(),
        MSIME_ENGINE_OK
    );
    assert!(store.writes.is_empty());
    assert_eq!(input.key(b'i'), MSIME_ENGINE_OK);
    assert!(store.writes.is_empty());
    assert_eq!(input.focus(MSIME_ENGINE_BLUR, 0), MSIME_ENGINE_OK);
    assert_eq!(store.writes[0].2, b"xx");
    assert_eq!(input.close(), MSIME_ENGINE_OK);
    assert_owner(&store);
}

#[test]
fn read_failure_is_empty_and_invalid_json_never_touches_the_callback() {
    let mut store = Store::new(b"ignored");
    store.read_result = MSIME_ENGINE_STORAGE_FAILED;
    let mut input = Input::new();
    for text in [
        "[]",
        r#"{"packs":[],"packs":[]}"#,
        r#"{"packs":[[]]}"#,
        r#"{"packs":[],"unknown":0}"#,
    ] {
        assert_eq!(
            input.bind_text(text, Some(&mut store)),
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(store.reads, 0);
    }
    let pack = memo(&input, &[Hook::Input]);
    let valid = json!({"packs":[pack]}).to_string();
    for text in [
        valid.replace("\"id\":\"memo\"", "\"id\":\"memo\",\"id\":\"other\""),
        valid.replace(
            "\"permissions\":[\"persist_data\"]",
            "\"permissions\":[\"persist_data\"],\"permissions\":[]",
        ),
        valid.replace("\"module\":[", "\"unknown\":0,\"module\":["),
        valid.replace(
            "\"memory_pages\":1",
            "\"memory_pages\":1,\"storage_epoch\":99",
        ),
    ] {
        assert_ne!(text, valid);
        assert_eq!(
            input.bind_text(&text, Some(&mut store)),
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(store.reads, 0);
    }
    assert_eq!(input.bind(&pack, Some(&mut store)), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    assert_eq!(take_log(), [(Hook::Input.code(), "".into())]);
    assert_eq!(input.close(), MSIME_ENGINE_OK);
    assert_eq!(store.writes[0], ("memo".into(), 0, b"x".to_vec()));
    assert_owner(&store);
}

// 沿用 RustHost 后台编译回归的最小 wasm：导入 log，一页内存，事件回调记录 kind。它不经过 insert_ready。
fn logger_binary() -> Vec<u8> {
    fn section(id: u8, content: &[u8], out: &mut Vec<u8>) {
        out.extend_from_slice(&[id, u8::try_from(content.len()).unwrap()]);
        out.extend_from_slice(content);
    }
    fn name(text: &str, out: &mut Vec<u8>) {
        out.push(u8::try_from(text.len()).unwrap());
        out.extend_from_slice(text.as_bytes());
    }
    let mut out = b"\0asm\x01\0\0\0".to_vec();
    section(
        1,
        &[
            3, 0x60, 3, 0x7f, 0x7f, 0x7f, 0, 0x60, 0, 1, 0x7f, 0x60, 1, 0x7f, 1, 0x7f,
        ],
        &mut out,
    );
    let mut imports = vec![1];
    name("msime", &mut imports);
    name("log", &mut imports);
    imports.extend_from_slice(&[0, 0]);
    section(2, &imports, &mut out);
    section(3, &[2, 1, 2], &mut out);
    section(5, &[1, 0, 1], &mut out);
    let mut exports = vec![3];
    for (export, kind, index) in [
        ("memory", 2, 0),
        ("msime_abi", 0, 1),
        ("msime_on_event", 0, 2),
    ] {
        name(export, &mut exports);
        exports.extend_from_slice(&[kind, index]);
    }
    section(7, &exports, &mut out);
    let abi = [0, 0x41, 1, 0x0b];
    let on_event = [0, 0x20, 0, 0x41, 0, 0x41, 0, 0x10, 0, 0x41, 0, 0x0b];
    let mut code = vec![2, abi.len() as u8];
    code.extend_from_slice(&abi);
    code.push(on_event.len() as u8);
    code.extend_from_slice(&on_event);
    section(10, &code, &mut out);
    out
}

#[test]
fn owned_binary_compiles_in_the_background_and_runs_on_the_session_owner() {
    let mut input = Input::new();
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    let pack = json!({"id":"binary","hash":hash,"module":logger_binary(),"declaration":{"permissions":[],"hooks":["input"],"memory_pages":1},"granted":[]});
    assert_eq!(input.bind(&pack, None), MSIME_ENGINE_OK);
    input.opt_in();
    let deadline = std::time::Instant::now() + std::time::Duration::from_secs(5);
    loop {
        assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
        let log = take_log();
        if !log.is_empty() {
            assert_eq!(log, [(Hook::Input.code(), String::new())]);
            break;
        }
        assert!(
            std::time::Instant::now() < deadline,
            "owned binary did not compile"
        );
        thread::sleep(std::time::Duration::from_millis(10));
    }
    assert_eq!(input.close(), MSIME_ENGINE_OK);
}

#[test]
fn repeated_failed_free_retries_the_same_bytes_without_repeating_destroy() {
    let mut store = Store::new(b"");
    let mut input = Input::new();
    let pack = memo(&input, &[Hook::Input, Hook::CompositionEnd]);
    assert_eq!(input.bind(&pack, Some(&mut store)), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    store
        .results
        .extend([MSIME_ENGINE_STORAGE_FAILED, MSIME_ENGINE_STORAGE_FAILED]);
    assert_eq!(input.close(), MSIME_ENGINE_STORAGE);
    assert_eq!(take_log().len(), 2);
    assert_eq!(input.close(), MSIME_ENGINE_STORAGE);
    assert!(take_log().is_empty());
    assert_eq!(input.close(), MSIME_ENGINE_OK);
    assert!(take_log().is_empty());
    assert_eq!(store.writes.len(), 3);
    assert!(store
        .writes
        .iter()
        .all(|write| write == &("memo".into(), 17, b"xd".to_vec())));
    assert_owner(&store);
}

#[test]
fn identical_pack_ids_and_hashes_do_not_share_health_across_configuration_domains() {
    let mut first = Input::new();
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    let wat = r#"(module
      (import "msime" "log" (func $log (param i32 i32 i32)))
      (memory (export "memory") 1)
      (func (export "msime_abi") (result i32) i32.const 1)
      (func (export "msime_on_event") (param $kind i32) (result i32)
        (call $log (local.get $kind) (i32.const 0) (i32.const 0)) i32.const -1))"#;
    let module = compile_text(
        wat,
        Declaration {
            capabilities: CapabilitySet::EMPTY,
            hooks: [Hook::Input].into_iter().collect(),
            memory_pages: 1,
        },
    )
    .unwrap();
    insert_ready(first.fixture.root.path(), &hash, module);
    let pack = json!({"id":"failing","hash":hash,"module":[0,97,115,109,1,0,0,0],"declaration":{"permissions":[],"hooks":["input"],"memory_pages":1},"granted":[]});
    assert_eq!(first.bind(&pack, None), MSIME_ENGINE_OK);
    first.opt_in();
    for byte in b"nih" {
        assert_eq!(first.key(*byte), MSIME_ENGINE_OK);
    }
    assert_eq!(take_log().len(), 3);
    assert_eq!(first.key(b'a'), MSIME_ENGINE_OK);
    assert!(take_log().is_empty());
    assert_eq!(first.close(), MSIME_ENGINE_OK);
    let mut second = Input::new();
    assert_ne!(first.fixture.root.path(), second.fixture.root.path());
    assert_eq!(second.bind(&pack, None), MSIME_ENGINE_OK);
    second.opt_in();
    assert_eq!(second.key(b'n'), MSIME_ENGINE_OK);
    assert_eq!(take_log(), [(Hook::Input.code(), String::new())]);
    assert_eq!(second.close(), MSIME_ENGINE_OK);
}

#[test]
fn resolved_settings_and_pack_data_reach_the_existing_wasm_imports() {
    let mut input = Input::new();
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    let wat = r#"(module
      (import "msime" "setting_value" (func $setting (param i32 i32 i32) (result i32)))
      (import "msime" "data_read" (func $data (param i32 i32 i32 i32) (result i32)))
      (import "msime" "log" (func $log (param i32 i32 i32)))
      (memory (export "memory") 1)
      (func (export "msime_abi") (result i32) i32.const 1)
      (func (export "msime_on_event") (param i32) (result i32)
        (call $log (i32.const 100) (i32.const 0) (call $setting (i32.const 0) (i32.const 0) (i32.const 64)))
        (call $log (i32.const 101) (i32.const 128) (call $data (i32.const 0) (i32.const 2) (i32.const 128) (i32.const 64)))
        i32.const 0))"#;
    let module = compile_text(
        wat,
        Declaration {
            capabilities: CapabilitySet::EMPTY,
            hooks: [Hook::Input].into_iter().collect(),
            memory_pages: 1,
        },
    )
    .unwrap();
    let data: std::sync::Arc<[std::sync::Arc<[u8]>]> =
        vec![std::sync::Arc::from(b"01data".as_slice())].into();
    insert_ready_with_data(input.fixture.root.path(), &hash, module, data);
    let pack = json!({"id":"resources","hash":hash,"module":[0,97,115,109,1,0,0,0],"declaration":{"permissions":[],"hooks":["input"],"memory_pages":1},"granted":[],"settings":["合成设置"],"data":[b"01data".as_slice()]});
    assert_eq!(input.bind(&pack, None), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    assert_eq!(take_log(), [(100, "合成设置".into()), (101, "data".into())]);
    assert_eq!(input.close(), MSIME_ENGINE_OK);
}
