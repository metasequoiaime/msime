use super::*;

fn install(input: &Input, token: &str) -> i32 {
    unsafe { msime_engine_input_set_ai_credential(input.raw, token.as_ptr().cast(), token.len()) }
}

#[test]
fn rotation_repeat_and_revocation_preserve_session_contract() {
    let _serial = serial();
    let mut input = Input::standard();
    assert_eq!(install(&input, "synthetic-first"), MSIME_ENGINE_OK);
    input.type_text("nihao");
    let first = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert!(
        input
            .apply(
                first["generation"].as_u64().unwrap(),
                MSIME_ENGINE_ONLINE_AI,
                json!({"op":"candidates","source":1,"query":first,"candidates":["合成旧候选"]})
            )
            .applied
    );
    let old = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert!(input.view()["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["text"] == "合成旧候选"));
    assert_eq!(install(&input, "synthetic-second"), MSIME_ENGINE_OK);
    let next = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert_ne!(next["generation"], old["generation"]);
    assert!(!input.view()["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .any(|row| row["text"] == "合成旧候选"));
    assert!(
        !input
            .apply(
                old["generation"].as_u64().unwrap(),
                MSIME_ENGINE_ONLINE_AI,
                json!({"op":"candidates","source":1,"query":old,"candidates":["迟到旧候选"]})
            )
            .applied
    );
    assert!(
        input
            .apply(
                next["generation"].as_u64().unwrap(),
                MSIME_ENGINE_ONLINE_AI,
                json!({"op":"candidates","source":1,"query":next,"candidates":["合成新候选"]})
            )
            .applied
    );
    let stable = input.view();
    let query = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert_eq!(install(&input, "synthetic-second"), MSIME_ENGINE_OK);
    assert_eq!(input.view(), stable);
    assert_eq!(input.pending(MSIME_ENGINE_ONLINE_AI), query);
    let serialized = query.to_string();
    for forbidden in [
        "synthetic-first",
        "synthetic-second",
        "private-endpoint",
        "token",
    ] {
        assert!(!serialized.contains(forbidden));
    }
    assert_eq!(
        unsafe { msime_engine_input_set_ai_credential(input.raw, null(), 0) },
        MSIME_ENGINE_OK
    );
    assert_ne!(
        input.pending(MSIME_ENGINE_ONLINE_AI)["generation"],
        query["generation"]
    );
    let stable = input.view();
    assert_eq!(install(&input, ""), MSIME_ENGINE_OK);
    assert_eq!(input.view(), stable);
}

#[test]
fn endpoint_binding_uses_latest_requested_preferences() {
    let _serial = serial();
    let mut input = Input::standard();
    assert_eq!(install(&input, "synthetic-token"), MSIME_ENGINE_OK);
    input
        .oracle
        .set_ai_credential(Some("synthetic-token".into()))
        .unwrap();
    let credential = input.oracle.input().ai_credential().unwrap();
    assert_eq!(
        credential.endpoint,
        "https://fixture.invalid/private-endpoint"
    );
    assert_eq!(credential.token, "synthetic-token");
    input.type_text("nihao");
    input.reload(|preferences| {
        preferences["ai_assistant"]["endpoint"] = json!("https://next.invalid/chat");
    });
    let envelope = input.fixture.document["preferences"]["doc"].clone();
    let before = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert_eq!(install(&input, "synthetic-token"), MSIME_ENGINE_OK);
    let rebound = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert_ne!(rebound["generation"], before["generation"]);
    let view = input.view();
    assert_eq!(install(&input, "synthetic-token"), MSIME_ENGINE_OK);
    assert_eq!(input.pending(MSIME_ENGINE_ONLINE_AI), rebound);
    assert_eq!(input.view(), view);
    input
        .oracle
        .reload(Some(envelope.to_string().as_bytes()))
        .unwrap();
    assert_eq!(
        input.oracle.input().ai_credential().unwrap().endpoint,
        "https://fixture.invalid/private-endpoint"
    );
    input
        .oracle
        .set_ai_credential(Some("synthetic-token".into()))
        .unwrap();
    assert_eq!(
        input.oracle.input().ai_credential().unwrap().endpoint,
        "https://next.invalid/chat"
    );
    input.oracle.set_ai_credential(None).unwrap();
    assert!(input.oracle.input().ai_credential().is_none());
}

#[test]
fn utf8_credentials_use_the_existing_byte_bound() {
    let _serial = serial();
    let mut input = Input::standard();
    let valid = "合".repeat(1365) + "x";
    assert_eq!(valid.len(), 4096);
    assert_eq!(install(&input, &valid), MSIME_ENGINE_OK);
    input.type_text("nihao");
    let before = input.pending(MSIME_ENGINE_ONLINE_AI);
    assert!(!before.to_string().contains(&valid));
    assert_eq!(
        install(&input, &(valid + "x")),
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(input.pending(MSIME_ENGINE_ONLINE_AI), before);
}

#[test]
fn invalid_buffers_and_foreign_owner_leave_online_state_unchanged() {
    let _serial = serial();
    let mut input = Input::standard();
    assert_eq!(install(&input, "synthetic-first"), MSIME_ENGINE_OK);
    input.type_text("nihao");
    let before = input.view();
    let query = input.pending(MSIME_ENGINE_ONLINE_AI);
    for (bytes, expected) in [
        (&b"\xff"[..], MSIME_ENGINE_INVALID_ARGUMENT),
        (&b"secret\0suffix"[..], MSIME_ENGINE_INVALID_ARGUMENT),
    ] {
        assert_eq!(
            unsafe {
                msime_engine_input_set_ai_credential(input.raw, bytes.as_ptr().cast(), bytes.len())
            },
            expected
        );
    }
    assert_eq!(
        install(&input, &"x".repeat(4097)),
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        unsafe { msime_engine_input_set_ai_credential(input.raw, null(), 1) },
        MSIME_ENGINE_NULL
    );
    let raw = input.raw as usize;
    assert_eq!(
        std::thread::spawn(move || unsafe {
            msime_engine_input_set_ai_credential(raw as *mut msime_engine_input, null(), 0)
        })
        .join()
        .unwrap(),
        MSIME_ENGINE_WRONG_THREAD
    );
    assert_eq!(input.view(), before);
    assert_eq!(input.pending(MSIME_ENGINE_ONLINE_AI), query);
}
