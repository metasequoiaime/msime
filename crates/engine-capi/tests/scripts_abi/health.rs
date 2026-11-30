use super::*;

struct Published {
    input: *mut msime_engine_input,
    values: Vec<Value>,
    fail: bool,
}

unsafe extern "C" fn publish(context: *mut c_void, bytes: *const c_char, len: usize) -> i32 {
    // SAFETY: 本测试同步传入 Published，Engine 保证记录在回调期间有效。
    let state = unsafe { &mut *context.cast::<Published>() };
    state.values.push(
        serde_json::from_slice(unsafe { std::slice::from_raw_parts(bytes.cast::<u8>(), len) })
            .unwrap(),
    );
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_adopt(state.input, 0) },
        MSIME_ENGINE_BUSY
    );
    assert_eq!(
        unsafe { msime_engine_input_free(state.input) },
        MSIME_ENGINE_BUSY
    );
    if state.fail {
        MSIME_ENGINE_STORAGE_FAILED
    } else {
        MSIME_ENGINE_OK
    }
}

fn flush(input: &Input, state: &mut Published) -> i32 {
    unsafe {
        msime_engine_input_scripts_health_flush(
            input.raw,
            Some(publish),
            (state as *mut Published).cast(),
        )
    }
}

#[test]
fn owner_health_keeps_failed_writes_private_and_reports_initialization_failure() {
    let input = Input::new();
    let mut output = Published {
        input: input.raw,
        values: Vec::new(),
        fail: false,
    };
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    let module = include_bytes!("../fixtures/script-validation-trap-init.wasm").as_slice();
    let pack = json!({"id":"synthetic-health","hash":hash,"module":module,"declaration":{"permissions":[],"hooks":["input"],"memory_pages":1},"granted":[]});
    assert_eq!(input.bind(&pack, None), MSIME_ENGINE_OK);
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_adopt(input.raw, 1) },
        MSIME_ENGINE_OK
    );
    assert_eq!(flush(&input, &mut output), MSIME_ENGINE_OK);
    assert!(
        output.values.is_empty(),
        "unselected lifecycle adopted health"
    );
    input.opt_in();
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_adopt(input.raw, 2) },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_flush(input.raw, None, null_mut()) },
        MSIME_ENGINE_NULL
    );
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_adopt(input.raw, 1) },
        MSIME_ENGINE_OK
    );
    output.fail = true;
    assert_eq!(flush(&input, &mut output), MSIME_ENGINE_STORAGE);
    assert_eq!(output.values, [json!([])]);
    output.fail = false;
    assert_eq!(flush(&input, &mut output), MSIME_ENGINE_OK);
    assert_eq!(output.values, [json!([]), json!([])]);
    let deadline = std::time::Instant::now() + std::time::Duration::from_secs(10);
    loop {
        assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
        assert_eq!(flush(&input, &mut output), MSIME_ENGINE_OK);
        if output.values.len() == 3 {
            break;
        }
        assert!(
            std::time::Instant::now() < deadline,
            "initialization failure did not publish"
        );
        std::thread::yield_now();
    }
    assert_eq!(
        output.values[2],
        json!([{"id":"synthetic-health","hash":hash,"disabled":"init"}])
    );
    assert_eq!(flush(&input, &mut output), MSIME_ENGINE_OK);
    assert_eq!(output.values.len(), 3);
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_adopt(null_mut(), 0) },
        MSIME_ENGINE_NULL
    );
}

#[test]
fn close_publishes_destroy_composition_diagnostics_and_retains_the_owner_on_failure() {
    let mut input = Input::new();
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    insert_ready(
        input.fixture.root.path(),
        &hash,
        compile_text(
            include_str!("../fixtures/script-validation-trap-init.wat"),
            Declaration {
                capabilities: CapabilitySet::EMPTY,
                hooks: [Hook::CompositionEnd].into_iter().collect(),
                memory_pages: 1,
            },
        )
        .unwrap(),
    );
    let pack = json!({"id":"destroy-health","hash":hash,"module":[],"pending":true,"declaration":{"permissions":[],"hooks":["composition_end"],"memory_pages":1},"granted":[]});
    assert_eq!(input.bind(&pack, None), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    let mut output = Published {
        input: input.raw,
        values: Vec::new(),
        fail: true,
    };
    let close = |input: &Input, output: &mut Published| unsafe {
        msime_engine_input_free_with_script_health(
            input.raw,
            Some(publish),
            (output as *mut Published).cast(),
        )
    };
    assert_eq!(close(&input, &mut output), MSIME_ENGINE_STORAGE);
    assert_eq!(
        output.values,
        [json!([{"id":"destroy-health","hash":hash,"disabled":"init"}])]
    );
    assert_eq!(input.key(b'i'), MSIME_ENGINE_STORAGE);
    output.fail = false;
    assert_eq!(close(&input, &mut output), MSIME_ENGINE_OK);
    assert_eq!(output.values.len(), 2);
    assert_eq!(output.values[0], output.values[1]);
    input.raw = null_mut();
}

struct CompetingClose {
    second: *mut msime_engine_input,
    status: i32,
}

unsafe extern "C" fn accept(_: *mut c_void, _: *const c_char, _: usize) -> i32 {
    MSIME_ENGINE_OK
}

unsafe extern "C" fn close_during_publication(
    context: *mut c_void,
    _: *const c_char,
    _: usize,
) -> i32 {
    // SAFETY: 同步传入的上下文与第二个同线程句柄在外层发布结束前均有效。
    let state = unsafe { &mut *context.cast::<CompetingClose>() };
    state.status = unsafe {
        msime_engine_input_free_with_script_health(state.second, Some(accept), null_mut())
    };
    MSIME_ENGINE_OK
}

#[test]
fn a_competing_close_keeps_its_owner_until_the_in_flight_publication_finishes() {
    let input = Input::new();
    let empty = br#"{"packs":[]}"#;
    assert_eq!(
        input.bind_text(std::str::from_utf8(empty).unwrap(), None),
        MSIME_ENGINE_OK
    );
    input.opt_in();
    let text = input.fixture.document.to_string();
    let mut second = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut second) },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        unsafe {
            msime_engine_input_scripts_set(
                second,
                empty.as_ptr().cast(),
                empty.len(),
                std::ptr::null(),
            )
        },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        unsafe {
            msime_engine_input_set_mode(second, MSIME_ENGINE_INPUT_MODE_LIFECYCLE, 0, null_mut())
        },
        MSIME_ENGINE_OK
    );
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_adopt(input.raw, 1) },
        MSIME_ENGINE_OK
    );
    let mut state = CompetingClose {
        second,
        status: MSIME_ENGINE_OK,
    };
    assert_eq!(
        unsafe {
            msime_engine_input_scripts_health_flush(
                input.raw,
                Some(close_during_publication),
                (&mut state as *mut CompetingClose).cast(),
            )
        },
        MSIME_ENGINE_OK
    );
    assert_eq!(state.status, MSIME_ENGINE_STORAGE);
    let mut view = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_view_json(second, &mut view) },
        MSIME_ENGINE_STORAGE
    );
    assert_eq!(
        unsafe { msime_engine_input_free_with_script_health(second, Some(accept), null_mut()) },
        MSIME_ENGINE_OK
    );
}
