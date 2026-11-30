#[test]
fn snapshot_module_is_present() {
    assert_eq!(super::HANDLE_LIMIT, 8);
}

#[cfg(unix)]
#[test]
fn activation_receipt_does_not_follow_a_fixed_temporary_symlink() {
    use std::fs;
    use std::os::unix::fs::symlink;

    let root = tempfile::tempdir().unwrap();
    let outside = tempfile::tempdir().unwrap();
    let temporary = root
        .path()
        .join(format!("{}.tmp", super::ACTIVATION_RECEIPT_NAME));
    let outside_file = outside.path().join("receipt");
    fs::write(&outside_file, b"keep me").unwrap();
    symlink(&outside_file, &temporary).unwrap();
    let path = root.path().join(super::ACTIVATION_RECEIPT_NAME);

    super::write_activation_receipt_at(&path, "10000000-0000-4000-8000-000000000001").unwrap();
    assert_eq!(fs::read(outside_file).unwrap(), b"keep me");
    assert_eq!(
        fs::read(path).unwrap(),
        b"10000000-0000-4000-8000-000000000001"
    );
}

#[cfg(unix)]
#[test]
fn activation_receipt_rejects_a_symlinked_receipt() {
    use msime_client_core::preferences::Preferences;
    use std::fs;
    use std::os::unix::fs::symlink;

    let root = tempfile::tempdir().unwrap();
    let user = root.path().join("user");
    let outside = tempfile::tempdir().unwrap();
    fs::create_dir(&user).unwrap();
    let outside_file = outside.path().join("receipt");
    fs::write(&outside_file, b"10000000-0000-4000-8000-000000000001").unwrap();
    symlink(&outside_file, user.join(super::ACTIVATION_RECEIPT_NAME)).unwrap();
    let options: super::HostOptions = serde_json::from_value(serde_json::json!({
        "api_version": 1,
        "resources": root.path().join("resources"),
        "user_data": user,
        "cache": root.path().join("cache"),
        "dictionaries": root.path().join("dictionaries"),
        "preferences": Preferences::default(),
    }))
    .unwrap();

    assert_eq!(
        super::activation_receipt(&options.into_engine_options()),
        Err("snapshot activation receipt unavailable")
    );
}

#[cfg(unix)]
#[test]
fn activation_receipt_rejects_a_symlinked_parent() {
    use msime_path_trust::untrusted_symlink as symlink;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    let outside = tempfile::tempdir().unwrap();
    let linked = root.path().join("linked");
    symlink(outside.path(), &linked).unwrap();
    let path = linked.join(super::ACTIVATION_RECEIPT_NAME);
    let outside_file = outside.path().join(super::ACTIVATION_RECEIPT_NAME);
    fs::write(&outside_file, b"keep me").unwrap();

    let result = super::write_activation_receipt_at(&path, "10000000-0000-4000-8000-000000000001");

    assert!(result.is_err());
    assert_eq!(fs::read(outside_file).unwrap(), b"keep me");
}

#[cfg(unix)]
#[test]
fn snapshot_file_open_does_not_follow_a_leaf_symlink() {
    use std::fs;
    use std::os::unix::fs::symlink;

    let root = tempfile::tempdir().unwrap();
    let outside = tempfile::tempdir().unwrap();
    let outside_file = outside.path().join("snapshot.ndjson");
    fs::write(&outside_file, b"synthetic snapshot").unwrap();
    let linked = root.path().join("snapshot.ndjson");
    symlink(&outside_file, &linked).unwrap();

    assert!(super::open_snapshot_file(&linked).is_err());
    assert_eq!(fs::read(outside_file).unwrap(), b"synthetic snapshot");
}

#[test]
fn queue_state_can_be_polled_while_an_engine_session_holds_shared_access() {
    use msime_client_core::preferences::Preferences;
    use msime_client_services::dictionary::access::DictionaryAccess;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    for name in ["resources", "user", "cache", "dictionaries"] {
        fs::create_dir(root.path().join(name)).unwrap();
    }
    let path = |name: &str| root.path().join(name).to_string_lossy().into_owned();
    let options: super::HostOptions = serde_json::from_value(serde_json::json!({
        "api_version": 1,
        "resources": path("resources"),
        "user_data": path("user"),
        "cache": path("cache"),
        "dictionaries": path("dictionaries"),
        "preferences": Preferences::default(),
    }))
    .unwrap();
    let _session =
        DictionaryAccess::try_session(&root.path().join("user"), &root.path().join("dictionaries"))
            .unwrap()
            .unwrap();
    let queue_root = tempfile::tempdir_in(root.path()).unwrap();
    let queue = super::snapshot_queue(queue_root.path().to_str().unwrap()).unwrap();

    let state = super::snapshot_queue_state(&queue, options, false, false).unwrap();

    assert!(state["request"].is_null());
    assert!(state["localVersion"].as_str().is_some());
}

#[test]
fn snapshot_line_buffer_is_lazy_and_reused_for_short_lines() {
    let root = tempfile::tempdir().unwrap();
    let path = root.path().join("snapshot.ndjson");
    std::fs::write(&path, b"").unwrap();
    let mut empty = super::SnapshotFileRecords::open(&path).unwrap();
    assert_eq!(empty.line.capacity(), 0);
    assert!(!empty.read_line().unwrap());
    assert_eq!(empty.line.capacity(), 0);

    std::fs::write(&path, b"synthetic first line\nshort\n").unwrap();
    let mut stream = super::SnapshotFileRecords::open(&path).unwrap();
    assert_eq!(stream.line.capacity(), 0);
    assert!(stream.read_line().unwrap());
    assert_eq!(stream.line, b"synthetic first line");
    let capacity = stream.line.capacity();
    let pointer = stream.line.as_ptr();
    assert!(capacity < 1024);
    assert!(stream.read_line().unwrap());
    assert_eq!(stream.line, b"short");
    assert_eq!(stream.line.capacity(), capacity);
    assert_eq!(stream.line.as_ptr(), pointer);
    assert!(!stream.read_line().unwrap());
}

#[test]
fn snapshot_line_buffer_preserves_limits_across_read_chunks() {
    let root = tempfile::tempdir().unwrap();
    let path = root.path().join("snapshot.ndjson");
    for newline in [false, true] {
        for accepted in [true, false] {
            let length = super::MAX_SNAPSHOT_LINE_BYTES - usize::from(accepted);
            let mut bytes = b"short\n".to_vec();
            bytes.extend(std::iter::repeat_n(b'x', length));
            if newline {
                bytes.push(b'\n');
            }
            std::fs::write(&path, bytes).unwrap();
            let mut stream = super::SnapshotFileRecords::open(&path).unwrap();
            assert!(stream.read_line().unwrap());
            if accepted {
                assert!(stream.read_line().unwrap());
                assert_eq!(stream.line, vec![b'x'; length]);
                assert!(!stream.read_line().unwrap());
            } else {
                assert!(stream.read_line().is_err());
            }
        }
    }
}

#[test]
fn inspection_preserves_checksum_for_a_line_at_the_byte_limit() {
    use sha2::{Digest, Sha256};

    let root = tempfile::tempdir().unwrap();
    let path = root.path().join("snapshot.ndjson");
    let header =
        r#"{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7}"#;
    let padding = " ".repeat(super::MAX_SNAPSHOT_LINE_BYTES - header.len() - 1);
    let body = format!("{header}{padding}\n");
    let digest = hex::encode(Sha256::digest(body.as_bytes()));
    let complete = format!("{body}{{\"type\":\"footer\",\"records\":1,\"sha256\":\"{digest}\"}}\n");
    std::fs::write(&path, &complete).unwrap();
    let metadata = super::inspect_snapshot(&path).unwrap();
    assert_eq!(metadata.bytes, complete.len() as u64);
    assert_eq!(metadata.records, 1);
    assert_eq!(metadata.file_sha256, hex::encode(Sha256::digest(&complete)));

    let oversized_body = format!(" {body}");
    let oversized_digest = hex::encode(Sha256::digest(oversized_body.as_bytes()));
    let oversized = format!(
        "{oversized_body}{{\"type\":\"footer\",\"records\":1,\"sha256\":\"{oversized_digest}\"}}\n"
    );
    std::fs::write(&path, oversized).unwrap();
    assert!(super::inspect_snapshot(&path).is_err());
}

#[test]
fn inspection_requires_the_complete_counted_snapshot_envelope() {
    use sha2::{Digest, Sha256};
    use std::fs;

    let directory = tempfile::tempdir().unwrap();
    let file = directory.path().join("snapshot.ndjson");
    let lines = [
        r#"{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7}"#,
        r#"{"type":"entry","data":{"id":"fixture","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}}"#,
        r#"{"type":"overlay","deleted":false,"data":{"id":"fixture","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}}"#,
    ];
    let body = format!("{}\n", lines.join("\n"));
    let digest = hex::encode(Sha256::digest(body.as_bytes()));
    let footer = format!(
        r#"{{"type":"footer","records":{},"sha256":"{}"}}"#,
        lines.len(),
        digest
    );
    let complete = format!("{body}{footer}\n");
    fs::write(&file, &complete).unwrap();
    let metadata = super::inspect_snapshot(&file).unwrap();
    assert_eq!(metadata.cloud_revision, 7);
    assert_eq!(metadata.records, 3);
    assert_eq!(metadata.entries, 1);
    assert_eq!(metadata.overlays, 1);
    assert_eq!(metadata.engine_records, 1);
    assert_eq!(metadata.bytes, complete.len() as u64);
    assert_eq!(
        metadata.file_sha256,
        hex::encode(Sha256::digest(complete.as_bytes()))
    );
    let staged = super::SnapshotFileRecords::open(&file)
        .unwrap()
        .collect::<Vec<_>>();
    assert_eq!(staged.len(), 1, "only the overlay is an Engine record");
    assert!(staged[0].is_ok());

    fs::write(&file, body.as_bytes()).unwrap();
    assert!(super::inspect_snapshot(&file).is_err());
    fs::write(&file, complete.replace("\"records\":3", "\"records\":2")).unwrap();
    assert!(super::inspect_snapshot(&file).is_err());
    fs::write(&file, complete.replacen("合成", "篡改", 1)).unwrap();
    assert!(super::inspect_snapshot(&file).is_err());
    fs::write(&file, format!("{complete}{{}}\n")).unwrap();
    assert!(super::inspect_snapshot(&file).is_err());

    let malformed_lines = [
        lines[0].to_owned(),
        lines[1].to_owned(),
        lines[2].replace("\"weight\":1", "\"weight\":2"),
    ];
    let malformed_body = format!("{}\n", malformed_lines.join("\n"));
    let malformed_digest = hex::encode(Sha256::digest(malformed_body.as_bytes()));
    let malformed = format!(
        "{malformed_body}{{\"type\":\"footer\",\"records\":3,\"sha256\":\"{malformed_digest}\"}}\n"
    );
    fs::write(&file, malformed).unwrap();
    assert!(super::inspect_snapshot(&file).is_err());
}

#[cfg(unix)]
#[test]
fn inspection_rejects_a_snapshot_below_a_symlinked_parent() {
    use msime_path_trust::untrusted_symlink as symlink;
    use sha2::{Digest, Sha256};
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    let outside = tempfile::tempdir().unwrap();
    let body = concat!(
        r#"{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7}"#,
        "\n"
    );
    let digest = hex::encode(Sha256::digest(body.as_bytes()));
    let snapshot = format!("{body}{{\"type\":\"footer\",\"records\":1,\"sha256\":\"{digest}\"}}\n");
    fs::write(outside.path().join("snapshot.ndjson"), snapshot).unwrap();
    symlink(outside.path(), root.path().join("linked")).unwrap();

    let path = root.path().join("linked/snapshot.ndjson");
    assert!(super::inspect_snapshot(&path).is_err());
}

#[cfg(unix)]
#[test]
fn snapshot_publication_rejects_a_symlinked_parent() {
    use msime_path_trust::untrusted_symlink as symlink;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    let outside = tempfile::tempdir().unwrap();
    let linked = root.path().join("linked");
    symlink(outside.path(), &linked).unwrap();
    let destination = linked.join("snapshot.ndjson");
    let outside_file = outside.path().join("snapshot.ndjson");
    fs::write(&outside_file, b"keep me").unwrap();

    let result = super::publish_snapshot(&destination, b"synthetic snapshot");

    assert!(result.is_err());
    assert_eq!(fs::read(outside_file).unwrap(), b"keep me");
}

#[test]
fn restore_reinspects_the_exact_file_before_upload() {
    use msime_client_services::account::AccountDictionarySnapshotRestore;
    use sha2::{Digest, Sha256};
    use std::fs;

    let directory = tempfile::tempdir().unwrap();
    let file = directory.path().join("snapshot.ndjson");
    let header =
        r#"{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7}"#;
    let body = format!("{header}\n");
    let body_sha256 = hex::encode(Sha256::digest(body.as_bytes()));
    let complete =
        format!("{body}{{\"type\":\"footer\",\"records\":1,\"sha256\":\"{body_sha256}\"}}\n");
    fs::write(&file, &complete).unwrap();
    let file_sha256 = hex::encode(Sha256::digest(complete.as_bytes()));
    let request = super::RestoreRequest {
        revision: 11,
        expected_sha256: file_sha256.clone(),
        access_token: "a".repeat(64),
    };
    let mut uploaded = false;

    let result = super::restore_snapshot_with(request, &file, |path, revision, token| {
        uploaded = true;
        assert_eq!(path, file);
        assert_eq!(revision, 11);
        assert_eq!(token, "a".repeat(64));
        Ok(AccountDictionarySnapshotRestore {
            revision: 12,
            reset: true,
        })
    })
    .unwrap();
    assert!(uploaded);
    assert_eq!(result, serde_json::json!({"revision": 12, "reset": true}));

    let changed = complete.replace("\"revision\":7", "\"revision\":8");
    fs::write(&file, changed).unwrap();
    let mut called = false;
    let request = super::RestoreRequest {
        revision: 11,
        expected_sha256: file_sha256,
        access_token: "a".repeat(64),
    };
    assert_eq!(
        super::restore_snapshot_with(request, &file, |_, _, _| {
            called = true;
            unreachable!()
        }),
        Err("account_invalid".to_owned())
    );
    assert!(!called);
}

#[test]
fn restore_maps_account_errors_without_exposing_snapshot_data() {
    use msime_client_services::account::AccountError;
    use sha2::{Digest, Sha256};
    use std::fs;

    let directory = tempfile::tempdir().unwrap();
    let file = directory.path().join("snapshot.ndjson");
    let header =
        r#"{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":0}"#;
    let body = format!("{header}\n");
    let body_sha256 = hex::encode(Sha256::digest(body.as_bytes()));
    let complete =
        format!("{body}{{\"type\":\"footer\",\"records\":1,\"sha256\":\"{body_sha256}\"}}\n");
    fs::write(&file, &complete).unwrap();
    let request = super::RestoreRequest {
        revision: 4,
        expected_sha256: hex::encode(Sha256::digest(complete.as_bytes())),
        access_token: "b".repeat(64),
    };

    let result: Result<serde_json::Value, String> =
        super::restore_snapshot_with(request, &file, |_, _, _| Err(AccountError::Conflict));
    assert_eq!(result, Err("account_conflict".to_owned()));
}

#[test]
fn activation_swaps_all_state_roots_and_consumes_handle() {
    activation_case(false, false, 123, false);
    activation_case(true, false, 123, false);
}

#[test]
fn publication_callback_runs_under_dictionary_maintenance_lease() {
    use super::publication::msime_client_snapshot_activate_with_publisher;
    use super::{discard, register, version, DictionaryAccess, Prepared};
    use std::ffi::CString;
    use std::path::Path;
    use std::sync::atomic::{AtomicBool, Ordering};

    static LEASE_HELD: AtomicBool = AtomicBool::new(false);
    unsafe extern "C" fn reject(bytes: *const u8, length: usize) -> i32 {
        let raw = unsafe { std::slice::from_raw_parts(bytes, length) };
        if let Ok(value) = serde_json::from_slice::<serde_json::Value>(raw) {
            let active = &value[0]["roots"];
            if let (Some(user), Some(dictionaries)) =
                (active[0]["path"].as_str(), active[2]["path"].as_str())
            {
                let lease = DictionaryAccess::try_session(Path::new(user), Path::new(dictionaries));
                LEASE_HELD.store(matches!(lease, Ok(None)), Ordering::SeqCst);
            }
        }
        0
    }

    let active = LearningDevice::new();
    let staged = LearningDevice::new();
    let expected = version(&active.options).unwrap();
    let registered = register(Prepared {
        directory: tempfile::tempdir().unwrap(),
        active_options: active.options,
        options: staged.options,
        source_version: expected.clone(),
        keep_local_learning: false,
    })
    .unwrap();
    let handle = registered["handle"].as_u64().unwrap();
    let response = unsafe {
        CString::from_raw(msime_client_snapshot_activate_with_publisher(
            handle,
            expected.as_ptr(),
            expected.len(),
            Some(reject),
        ))
    };
    let result: serde_json::Value = serde_json::from_slice(response.as_bytes()).unwrap();
    assert_eq!(result["error"], "snapshot activation failed");
    assert!(LEASE_HELD.load(Ordering::SeqCst));
    assert_eq!(discard(handle).unwrap()["discarded"], true);
}

#[test]
fn snapshot_publication_accepts_engine_staging_without_a_host_handle() {
    use super::publication::msime_client_snapshot_publish_staged;
    use super::{DictionaryAccess, Path};
    use std::ffi::CString;

    unsafe extern "C" fn reject(bytes: *const u8, length: usize) -> i32 {
        let raw = unsafe { std::slice::from_raw_parts(bytes, length) };
        let value: serde_json::Value = serde_json::from_slice(raw).unwrap();
        let roots = &value[0]["roots"];
        let user = Path::new(roots[0]["path"].as_str().unwrap());
        let dictionaries = Path::new(roots[2]["path"].as_str().unwrap());
        if matches!(DictionaryAccess::try_session(user, dictionaries), Ok(None)) {
            -1
        } else {
            1
        }
    }

    let active = LearningDevice::with_learning();
    let staging = tempfile::tempdir().unwrap();
    let content_id = "a".repeat(64);
    let staged = msime_engine::host::stage_dictionary_state(
        &active.options,
        staging.path().join("generation").to_str().unwrap(),
        &content_id,
        1,
        std::iter::empty(),
    )
    .unwrap();
    let expected_version = super::version(&active.options).unwrap();
    let call = |version: &str| {
        let request = serde_json::to_vec(&serde_json::json!({
            "options": active.host,
            "scratch": staging.path(),
            "content_id": content_id,
            "expected_version": version,
            "keep_local_learning": true,
        }))
        .unwrap();
        let output = unsafe {
            CString::from_raw(msime_client_snapshot_publish_staged(
                request.as_ptr(),
                request.len(),
                Some(reject),
            ))
        };
        let response: serde_json::Value = serde_json::from_slice(output.as_bytes()).unwrap();
        response
    };
    assert_eq!(call(&"0".repeat(64))["error"], "snapshot source changed");
    let session = DictionaryAccess::try_session(
        Path::new(&active.options.user_data),
        Path::new(&active.options.dictionaries),
    )
    .unwrap()
    .unwrap();
    assert_eq!(call(&expected_version)["error"], "snapshot access busy");
    drop(session);
    assert_eq!(
        call(&expected_version)["error"],
        "snapshot activation failed"
    );
    assert_eq!(super::version(&active.options).unwrap(), expected_version);
    let staged_db =
        rusqlite::Connection::open(Path::new(&staged.user_data).join("msime_user.db")).unwrap();
    let count: i64 = staged_db
        .query_row(
            "SELECT selection_count FROM candidate_selection_state",
            [],
            |row| row.get(0),
        )
        .unwrap();
    assert_eq!(count, 7);
}

#[test]
fn activation_rejects_live_session_before_swapping() {
    // The registry is process-global; use a distinct fixture handle so this
    // test can run in parallel with the successful activation cases.
    activation_case(false, true, 125, false);
    activation_case(true, true, 125, false);
}

#[cfg(unix)]
#[test]
fn activation_keeps_a_replaced_live_root_out_of_the_swap() {
    activation_case(false, false, 127, true);
}

#[test]
fn discard_does_not_require_maintenance_lock_for_live_paths() {
    use super::*;
    use msime_client_services::dictionary::access::DictionaryAccess;
    use msime_engine::host::EngineOptions;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    let user = root.path().join("user");
    let dictionaries = root.path().join("dictionaries");
    fs::create_dir_all(&user).unwrap();
    fs::create_dir_all(&dictionaries).unwrap();
    let session_access = DictionaryAccess::try_session(&user, &dictionaries)
        .unwrap()
        .unwrap();
    let directory = tempfile::tempdir_in(root.path()).unwrap();
    let options = EngineOptions {
        resources: root.path().join("resources").to_string_lossy().into_owned(),
        user_data: user.to_string_lossy().into_owned(),
        cache: root.path().join("cache").to_string_lossy().into_owned(),
        dictionaries: dictionaries.to_string_lossy().into_owned(),
        first_page_rows: 6,
        scheme: 0,
        enabled_schemes: msime_engine::SchemeSet::ALL,
        shuangpin_profile: 0,
        shuangpin_custom_profile: None,
        shuangpin_preedit_uses_raw: true,
        shuangpin_preedit_separated: false,
        force_cantonese_shuangpin: false,
        cantonese_output_conversion: None,
        single_character_only: false,
        caret_edit_suffix: false,
        learning: false,
        learn_english_on_enter: true,
        next_word_prediction: false,
        autocorrect_transposition: true,
        autocorrect_neighbor: true,
        fuzzy_pinyin_rules: 0,
        wubi_mixed_pinyin: false,
        wubi_z_wildcard: false,
        wubi_reverse_code: true,
        wubi_profile: 0,
        helpcode: false,
        strict_quanpin_helpcode: false,
        show_helpcode: true,
        shuangpin_helpcode_modes: msime_engine::ShuangpinHelpcodeModes::default(),
        grid_helpcode: false,
        helpcode_schema: "ziranma".into(),
        helpcode_trigger_key: None,
        chinese_punctuation: true,
        paired_punctuation: true,
        punctuation_lock: 0,
        corner_quotes: false,
        hollow_brackets: false,
        enumeration_comma_backslash: true,
        enumeration_comma_slash: false,
        frequency_mode: "promote".into(),
        frequency_trigger_count: 1,
        frequency_linear_step: 1,
        mixed_candidates: true,
        mixed_english: true,
        english_minimum_prefix: 2,
        english_first_page_count: 1,
        mixed_emoji: false,
        mixed_kaomoji: false,
        mixed_symbols: false,
        mixed_japanese: false,
        multilingual_languages: Vec::new(),
        local_unicode: true,
        local_date_time: true,
        local_date_time_inline: true,
        local_date_time_menu: true,
        local_quick_phrase: true,
        local_emoji: true,
        local_kaomoji: true,
        local_super_jianpin: true,
        local_super_jianpin_slash: true,
        local_temporary_english: true,
        local_temporary_japanese: true,
        local_expression: false,
        local_command: false,
        local_mention: false,
        local_chaizi: false,
        local_symbol: true,
        local_shift_letter_entry: true,
        chaizi_traditional_output: false,
        command_table: Vec::new(),
        plugin_commands: Vec::new(),
        mention_entries: Vec::new(),
        quick_phrase_table: Vec::new(),
        quick_phrase_candidates: false,
        quick_phrase_frequency: true,
        helpcode_table: None,
        helpcode_fallback_resources: None,
        custom_helpcode_root: None,
        sentence_association: msime_engine::SentenceAssociationOptions {
            word_lattice: true,
            neural_keyboard: false,
            show_next_on_duplicate: false,
            ..Default::default()
        },
        rescoring_context: String::new(),
        sentence_alternatives: true,
        vietnamese_input_method: 0,
        vietnamese_tone_style: 0,
        korean_layout: 0,
        cantonese_dictionary: String::new(),
        zhuyin_dictionary: String::new(),
        stroke_dictionary: String::new(),
        japanese_dictionary: String::new(),
        wubi_dictionary: String::new(),
    };
    registry().lock().unwrap().insert(
        456,
        Prepared {
            directory,
            active_options: options.clone(),
            options,
            source_version: String::new(),
            keep_local_learning: false,
        },
    );
    assert_eq!(
        discard(456).unwrap(),
        serde_json::json!({"discarded": true})
    );
    assert!(!registry().lock().unwrap().contains_key(&456));
    drop(session_access);
}

fn activation_case(
    nested_dictionaries: bool,
    hold_session: bool,
    handle: u64,
    replace_live_user: bool,
) {
    use super::*;
    use msime_client_services::dictionary::access::DictionaryAccess;
    use msime_engine::host::EngineOptions;
    use std::fs;
    use std::path::Path;

    let root = tempfile::tempdir().unwrap();
    let active = root.path().join("active");
    let staged = root.path().join("staged");
    let dictionaries = if nested_dictionaries {
        "user/dictionaries/generation"
    } else {
        "dictionaries"
    };
    for name in ["resources", "user", "cache", dictionaries] {
        fs::create_dir_all(active.join(name)).unwrap();
        fs::create_dir_all(staged.join(name)).unwrap();
        fs::write(active.join(name).join("marker"), b"old").unwrap();
        fs::write(staged.join(name).join("marker"), b"new").unwrap();
    }
    let activation_id = "00112233-4455-6677-8899-aabbccddeeff";
    fs::write(
        staged.join("user").join(super::ACTIVATION_RECEIPT_NAME),
        activation_id,
    )
    .unwrap();
    let make = |base: &Path| EngineOptions {
        resources: base.join("resources").to_str().unwrap().into(),
        user_data: base.join("user").to_str().unwrap().into(),
        cache: base.join("cache").to_str().unwrap().into(),
        dictionaries: base.join(dictionaries).to_str().unwrap().into(),
        first_page_rows: 6,
        scheme: 0,
        enabled_schemes: msime_engine::SchemeSet::ALL,
        shuangpin_profile: 0,
        shuangpin_custom_profile: None,
        shuangpin_preedit_uses_raw: true,
        shuangpin_preedit_separated: false,
        force_cantonese_shuangpin: false,
        cantonese_output_conversion: None,
        single_character_only: false,
        caret_edit_suffix: false,
        learning: false,
        learn_english_on_enter: true,
        next_word_prediction: false,
        autocorrect_transposition: true,
        autocorrect_neighbor: true,
        fuzzy_pinyin_rules: 0,
        wubi_mixed_pinyin: false,
        wubi_z_wildcard: false,
        wubi_reverse_code: true,
        wubi_profile: 0,
        helpcode: false,
        strict_quanpin_helpcode: false,
        show_helpcode: true,
        shuangpin_helpcode_modes: msime_engine::ShuangpinHelpcodeModes::default(),
        grid_helpcode: false,
        helpcode_schema: "ziranma".into(),
        helpcode_trigger_key: None,
        chinese_punctuation: true,
        paired_punctuation: true,
        punctuation_lock: 0,
        corner_quotes: false,
        hollow_brackets: false,
        enumeration_comma_backslash: true,
        enumeration_comma_slash: false,
        frequency_mode: "promote".into(),
        frequency_trigger_count: 1,
        frequency_linear_step: 1,
        mixed_candidates: true,
        mixed_english: true,
        english_minimum_prefix: 2,
        english_first_page_count: 1,
        mixed_emoji: false,
        mixed_kaomoji: false,
        mixed_symbols: false,
        mixed_japanese: false,
        multilingual_languages: Vec::new(),
        local_unicode: true,
        local_date_time: true,
        local_date_time_inline: true,
        local_date_time_menu: true,
        local_quick_phrase: true,
        local_emoji: true,
        local_kaomoji: true,
        local_super_jianpin: true,
        local_super_jianpin_slash: true,
        local_temporary_english: true,
        local_temporary_japanese: true,
        local_expression: false,
        local_command: false,
        local_mention: false,
        local_chaizi: false,
        local_symbol: true,
        local_shift_letter_entry: true,
        chaizi_traditional_output: false,
        command_table: Vec::new(),
        plugin_commands: Vec::new(),
        mention_entries: Vec::new(),
        quick_phrase_table: Vec::new(),
        quick_phrase_candidates: false,
        quick_phrase_frequency: true,
        helpcode_table: None,
        helpcode_fallback_resources: None,
        custom_helpcode_root: None,
        sentence_alternatives: true,
        vietnamese_input_method: 0,
        vietnamese_tone_style: 0,
        korean_layout: 0,
        cantonese_dictionary: String::new(),
        zhuyin_dictionary: String::new(),
        stroke_dictionary: String::new(),
        japanese_dictionary: String::new(),
        wubi_dictionary: String::new(),
        sentence_association: msime_engine::SentenceAssociationOptions {
            word_lattice: true,
            neural_keyboard: false,
            show_next_on_duplicate: false,
            ..Default::default()
        },
        rescoring_context: String::new(),
    };
    let active_options = make(&active);
    let staged_options = make(&staged);
    let expected = super::version_without_access(&active_options).unwrap();
    let directory = tempfile::tempdir_in(root.path()).unwrap();
    if !hold_session {
        // The replacement generation can be syntactically well-formed while
        // still being rejected by the Engine.  Probe that failure before any
        // state root is moved and keep the old generation readable.
        let translation_source = staged.join("user/custom_translations.txt");
        let translation_target = staged.join(dictionaries).join("custom_translations.txt");
        fs::write(&translation_source, b"fixture").unwrap();
        fs::create_dir(&translation_target).unwrap();
        let unusable_handle = super::NEXT.fetch_add(1, std::sync::atomic::Ordering::Relaxed);
        registry().lock().unwrap().insert(
            unusable_handle,
            Prepared {
                directory: tempfile::tempdir_in(root.path()).unwrap(),
                active_options: active_options.clone(),
                options: staged_options.clone(),
                source_version: expected.clone(),
                keep_local_learning: false,
            },
        );
        assert!(activate(unusable_handle, &expected).is_err());
        assert!(registry().lock().unwrap().contains_key(&unusable_handle));
        for name in ["user", "cache", dictionaries] {
            assert_eq!(fs::read(active.join(name).join("marker")).unwrap(), b"old");
        }
        discard(unusable_handle).unwrap();
        fs::remove_file(translation_source).unwrap();
        fs::remove_dir(translation_target).unwrap();
    }
    registry().lock().unwrap().insert(
        handle,
        Prepared {
            directory,
            active_options: active_options.clone(),
            options: staged_options,
            source_version: expected.clone(),
            keep_local_learning: false,
        },
    );
    let session_access = if hold_session {
        Some(
            DictionaryAccess::try_session(
                Path::new(&active_options.user_data),
                Path::new(&active_options.dictionaries),
            )
            .unwrap()
            .unwrap(),
        )
    } else {
        None
    };
    if let Some(session_access) = session_access {
        assert!(activate(handle, &expected).is_err());
        for name in ["user", "cache", dictionaries] {
            assert_eq!(fs::read(active.join(name).join("marker")).unwrap(), b"old");
        }
        drop(session_access);
    }
    let wrong = "0".repeat(64);
    assert!(activate(handle, &wrong).is_err());
    for name in ["user", "cache", dictionaries] {
        assert_eq!(fs::read(active.join(name).join("marker")).unwrap(), b"old");
    }
    fs::remove_dir_all(staged.join("cache")).unwrap();
    assert!(activate(handle, &expected).is_err());
    for name in ["user", "cache", dictionaries] {
        assert_eq!(fs::read(active.join(name).join("marker")).unwrap(), b"old");
    }
    let backup_path = |path: &Path| {
        path.with_file_name(format!(
            "{}.msime-snapshot-old-{handle}",
            path.file_name().unwrap().to_string_lossy(),
        ))
    };
    for path in [
        backup_path(&active.join("user")),
        backup_path(&active.join("cache")),
        backup_path(&active.join(dictionaries)),
    ] {
        assert!(!path.exists());
    }
    fs::create_dir_all(staged.join("cache")).unwrap();
    fs::write(staged.join("cache").join("marker"), b"new").unwrap();
    let outside_backup = tempfile::tempdir_in(root.path()).unwrap();
    fs::write(outside_backup.path().join("sentinel"), b"keep").unwrap();
    let linked_backup = backup_path(&active.join("user"));
    #[cfg(unix)]
    std::os::unix::fs::symlink(outside_backup.path(), &linked_backup).unwrap();
    #[cfg(windows)]
    std::os::windows::fs::symlink_dir(outside_backup.path(), &linked_backup).unwrap();
    assert!(activate(handle, &expected).is_err());
    assert_eq!(
        fs::read(outside_backup.path().join("sentinel")).unwrap(),
        b"keep"
    );
    fs::remove_file(&linked_backup).unwrap();
    // Other tests spawn processes concurrently, and a fork can briefly inherit the dropped session's locked file description before close-on-exec runs, so maintenance access may read busy for a moment. Same allowance as the access lock's own test.
    let deadline = std::time::Instant::now() + std::time::Duration::from_secs(2);
    let moved_user = active.with_file_name("moved-user");
    let mut injected = false;
    let activated = loop {
        let result = if replace_live_user && !injected {
            injected = true;
            activate_with_hook(handle, &expected, |root| {
                if root.is_none() {
                    fs::rename(active.join("user"), &moved_user).unwrap();
                    fs::create_dir(active.join("user")).unwrap();
                    fs::write(active.join("user").join("marker"), b"attacker").unwrap();
                }
            })
        } else {
            activate_with_hook(handle, &expected, |root| {
                if root == Some(0) {
                    assert!(
                        !active
                            .join("user")
                            .join(super::ACTIVATION_RECEIPT_NAME)
                            .exists(),
                        "回执只能在缓存和词库根目录都完成交换后发布"
                    );
                    assert_eq!(
                        fs::read(active.join("cache").join("marker")).unwrap(),
                        b"old"
                    );
                }
            })
        };
        match result {
            Err("snapshot access busy") => {
                assert!(
                    std::time::Instant::now() < deadline,
                    "released dictionary lock remained busy"
                );
                std::thread::sleep(std::time::Duration::from_millis(1));
            }
            result => break result.unwrap(),
        }
    };
    assert_eq!(activated, serde_json::json!({"activated": true}));
    for name in ["cache", dictionaries] {
        assert_eq!(fs::read(active.join(name).join("marker")).unwrap(), b"new");
    }
    if replace_live_user {
        assert_eq!(
            fs::read(active.join("user").join("marker")).unwrap(),
            b"attacker"
        );
        assert_eq!(fs::read(moved_user.join("marker")).unwrap(), b"new");
    } else {
        assert_eq!(
            fs::read(active.join("user").join("marker")).unwrap(),
            b"new"
        );
    }
    let receipt_options = if replace_live_user {
        let mut options = active_options.clone();
        options.user_data = moved_user.to_str().unwrap().into();
        options
    } else {
        active_options.clone()
    };
    assert_eq!(
        super::activation_receipt(&receipt_options)
            .unwrap()
            .as_deref(),
        Some(activation_id)
    );
    assert!(!registry().lock().unwrap().contains_key(&handle));
    assert!(activate(handle, &expected).is_err());
}

#[test]
fn a_backup_that_still_holds_the_user_s_data_survives_the_cleanup() {
    use std::fs;

    // Rollback puts the original contents back with renames that are best effort. One of those
    // failing is precisely the case where the backup is the only remaining copy, and the cleanup
    // that follows used to be `remove_dir_all` - it would have deleted the user's dictionaries on
    // the way out of a failure they had already survived.
    let root = tempfile::tempdir().unwrap();

    let recovered = root.path().join("rollback-emptied-this");
    fs::create_dir_all(&recovered).unwrap();
    super::discard_recovered_backup(&recovered);
    assert!(!recovered.exists(), "an emptied backup is cleaned up");

    let stranded = root.path().join("rollback-could-not-empty-this");
    fs::create_dir_all(&stranded).unwrap();
    fs::write(stranded.join("user.db"), b"the only copy").unwrap();
    super::discard_recovered_backup(&stranded);
    assert_eq!(
        fs::read(stranded.join("user.db")).unwrap(),
        b"the only copy",
        "a backup with anything left in it is kept, whatever it costs in space"
    );
}

/// Activation replaces `msime_user.db` at the same path, as `reset_learned_data` does, and must close the process's cached journal and personal-context connections first, as reset does (reset.rs). Otherwise the personal-context store keeps writing into the replaced, deleted journal and serving its counts, so what a new session learns after the restore is lost.
#[test]
fn activation_reopens_the_personal_context_store_on_the_restored_journal() {
    use super::*;
    use msime_engine::host::{EngineOptions, Session};
    use std::fs;
    use std::path::Path;

    let root = tempfile::tempdir().unwrap();
    let active = root.path().join("active");
    let staged = root.path().join("staged");
    let fixture = "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
                   INSERT INTO tbl_2_n VALUES('ni''hao','nh','你好',200),('ni''hao','nh','拟好',100);
                   CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
                   CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);";
    for base in [&active, &staged] {
        for name in ["resources", "user", "cache", "dictionaries"] {
            fs::create_dir_all(base.join(name)).unwrap();
        }
        for name in ["resources", "dictionaries"] {
            rusqlite::Connection::open(base.join(name).join("msime-pinyin.db"))
                .unwrap()
                .execute_batch(fixture)
                .unwrap();
        }
    }
    let make = |base: &Path| EngineOptions {
        resources: base.join("resources").to_str().unwrap().into(),
        user_data: base.join("user").to_str().unwrap().into(),
        cache: base.join("cache").to_str().unwrap().into(),
        dictionaries: base.join("dictionaries").to_str().unwrap().into(),
        first_page_rows: 6,
        scheme: 0,
        enabled_schemes: msime_engine::SchemeSet::ALL,
        shuangpin_profile: 0,
        shuangpin_custom_profile: None,
        shuangpin_preedit_uses_raw: true,
        shuangpin_preedit_separated: false,
        force_cantonese_shuangpin: false,
        cantonese_output_conversion: None,
        single_character_only: false,
        caret_edit_suffix: false,
        learning: true,
        learn_english_on_enter: true,
        next_word_prediction: false,
        autocorrect_transposition: true,
        autocorrect_neighbor: true,
        fuzzy_pinyin_rules: 0,
        wubi_mixed_pinyin: false,
        wubi_z_wildcard: false,
        wubi_reverse_code: true,
        wubi_profile: 0,
        helpcode: false,
        strict_quanpin_helpcode: false,
        show_helpcode: true,
        shuangpin_helpcode_modes: msime_engine::ShuangpinHelpcodeModes::default(),
        grid_helpcode: false,
        helpcode_schema: "ziranma".into(),
        helpcode_trigger_key: None,
        chinese_punctuation: true,
        paired_punctuation: true,
        punctuation_lock: 0,
        corner_quotes: false,
        hollow_brackets: false,
        enumeration_comma_backslash: true,
        enumeration_comma_slash: false,
        frequency_mode: "disabled".into(),
        frequency_trigger_count: 1,
        frequency_linear_step: 1,
        mixed_candidates: true,
        mixed_english: false,
        english_minimum_prefix: 2,
        english_first_page_count: 1,
        mixed_emoji: false,
        mixed_kaomoji: false,
        mixed_symbols: false,
        mixed_japanese: false,
        multilingual_languages: Vec::new(),
        local_unicode: true,
        local_date_time: true,
        local_date_time_inline: true,
        local_date_time_menu: true,
        local_quick_phrase: true,
        local_emoji: true,
        local_kaomoji: true,
        local_super_jianpin: true,
        local_super_jianpin_slash: true,
        local_temporary_english: true,
        local_temporary_japanese: true,
        local_expression: false,
        local_command: false,
        local_mention: false,
        local_chaizi: false,
        local_symbol: true,
        local_shift_letter_entry: true,
        chaizi_traditional_output: false,
        command_table: Vec::new(),
        plugin_commands: Vec::new(),
        mention_entries: Vec::new(),
        quick_phrase_table: Vec::new(),
        quick_phrase_candidates: false,
        quick_phrase_frequency: true,
        helpcode_table: None,
        helpcode_fallback_resources: None,
        custom_helpcode_root: None,
        sentence_alternatives: true,
        vietnamese_input_method: 0,
        vietnamese_tone_style: 0,
        korean_layout: 0,
        cantonese_dictionary: String::new(),
        zhuyin_dictionary: String::new(),
        stroke_dictionary: String::new(),
        japanese_dictionary: String::new(),
        wubi_dictionary: String::new(),
        sentence_association: msime_engine::SentenceAssociationOptions {
            word_lattice: true,
            neural_keyboard: false,
            show_next_on_duplicate: false,
            ..Default::default()
        },
        rescoring_context: String::new(),
    };
    let active_options = make(&active);
    let journal = active.join("user").join("msime_user.db");
    let pick = |word: &str| {
        let mut session = Session::new(&active_options).unwrap();
        for byte in b"nihao" {
            session.character(*byte, false).unwrap();
        }
        let snapshot = session.snapshot().unwrap();
        let index = snapshot
            .candidates
            .iter()
            .position(|candidate| candidate == word)
            .unwrap_or_else(|| panic!("{word} is not offered: {:?}", snapshot.candidates));
        assert!(session.select(index).unwrap().has_commit);
        // Dropping the session writes its queued context.
    };
    let learned = |word: &str| -> i64 {
        rusqlite::Connection::open(&journal)
            .unwrap()
            .query_row(
                "SELECT count(*) FROM personal_bigram WHERE previous=char(1) AND word=?1",
                [word],
                |row| row.get(0),
            )
            .unwrap_or(0)
    };
    pick("拟好");
    assert_eq!(learned("拟好"), 1);

    let handle = 131;
    let expected = super::version_without_access(&active_options).unwrap();
    registry().lock().unwrap().insert(
        handle,
        Prepared {
            directory: tempfile::tempdir_in(root.path()).unwrap(),
            active_options: active_options.clone(),
            options: make(&staged),
            source_version: expected.clone(),
            keep_local_learning: false,
        },
    );
    let deadline = std::time::Instant::now() + std::time::Duration::from_secs(2);
    loop {
        match activate(handle, &expected) {
            Err("snapshot access busy") if std::time::Instant::now() < deadline => {
                std::thread::sleep(std::time::Duration::from_millis(1));
            }
            result => {
                result.unwrap();
                break;
            }
        }
    }
    assert!(!journal.exists(), "the restored state had no journal");

    pick("你好");
    assert_eq!(learned("你好"), 1, "learning after the restore was lost");
    assert_eq!(learned("拟好"), 0, "the pre-restore context came back");
}

/// 快照准备与 `prepare_host_configuration` 用同一条发货规则：给出按需清单时，不含日文词典的资源目录通过校验；不给时照旧拒绝。
#[test]
fn snapshot_preparation_accepts_resources_shipped_without_the_on_demand_pair() {
    use super::*;
    use msime_client_core::resources::ON_DEMAND_JAPANESE_ARTIFACTS;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    let resources = root.path().join("resources");
    let specification = crate::tests::synthetic_desktop_lock(&resources);
    fs::remove_file(resources.join("msime-japanese.dat")).unwrap();
    fs::remove_file(resources.join("msime-mozc_dictionary_oss_README.txt")).unwrap();
    fs::remove_file(resources.join("msime-mozc_LICENSE.txt")).unwrap();
    for name in ["user", "cache", "dictionaries", "staging"] {
        fs::create_dir_all(root.path().join(name)).unwrap();
    }
    let document = serde_json::json!({
        "api_version": 1,
        "resources": resources,
        "user_data": root.path().join("user"),
        "cache": root.path().join("cache"),
        "dictionaries": root.path().join("dictionaries"),
        "preferences": msime_client_core::preferences::Preferences::default(),
    });
    let request = || -> PrepareRequest {
        let options: HostOptions = serde_json::from_value(document.clone()).unwrap();
        let expected_version = version(&options.clone().into_engine_options()).unwrap();
        PrepareRequest {
            options,
            staging_root: root.path().join("staging").to_str().unwrap().into(),
            expected_version,
            records: 0,
            activation_id: None,
            keep_local_learning: false,
        }
    };
    let rejected = |on_demand: &[&[&str]]| {
        matches!(
            prepare(request(), &specification, on_demand, std::iter::empty()),
            Err("snapshot resources rejected")
        )
    };
    assert!(rejected(&[]));
    assert!(!rejected(&[&ON_DEMAND_JAPANESE_ARTIFACTS]));
}

/// 输入记录（#5659）用例共用的一台「设备」：随包词库只有空表，日志里有一个用户自己的词，以及一条学习调权、一条删除记录、一个固定位置和一条选词计数。
struct LearningDevice {
    root: tempfile::TempDir,
    host: serde_json::Value,
    options: msime_engine::host::EngineOptions,
}

impl LearningDevice {
    fn new() -> Self {
        let root = tempfile::tempdir().unwrap();
        for name in ["resources", "user", "cache", "dictionaries"] {
            std::fs::create_dir_all(root.path().join(name)).unwrap();
        }
        for name in ["resources", "dictionaries"] {
            rusqlite::Connection::open(root.path().join(name).join("msime-pinyin.db"))
                .unwrap()
                .execute_batch(
                    "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
                     CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
                     CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);
                     CREATE INDEX idx_quick_parases_key_weight ON quick_parases(key,weight DESC);",
                )
                .unwrap();
            msime_engine::ensure_english_schema(&root.path().join(name).join("msime-english.db"))
                .unwrap();
        }
        let host = serde_json::json!({
            "api_version": 1,
            "resources": root.path().join("resources"),
            "user_data": root.path().join("user"),
            "cache": root.path().join("cache"),
            "dictionaries": root.path().join("dictionaries"),
            "preferences": crate::Preferences::default(),
            "preferences_directory": root.path(),
        });
        let options = super::parse_options(host.to_string().as_bytes()).unwrap();
        Self {
            root,
            host,
            options,
        }
    }

    fn with_learning() -> Self {
        let device = Self::new();
        msime_engine::host::dictionary_edit(
            &device.options,
            None,
            Some(&msime_engine::host::DictionaryEntry {
                kind: msime_engine::host::DictionaryKind::Pinyin,
                key: "ni'hao".into(),
                value: "你好".into(),
                weight: 100,
            }),
            "seed-own-word",
        )
        .unwrap();
        device.sql(
            "INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('pinyin','ni''hao','拟好','upsert',200,'',0),('pinyin','ni''hao','泥好','delete',0,'',1);
             INSERT INTO fixed_candidate_positions(context_key,entry_key,value,position) VALUES('ni''hao','ni''hao','拟好',2);
             INSERT INTO candidate_selection_state(context_key,entry_key,value,selection_count) VALUES('ni''hao','ni''hao','你好',7);",
        );
        device
    }

    fn journal(&self) -> std::path::PathBuf {
        self.root.path().join("user").join("msime_user.db")
    }

    fn sql(&self, statements: &str) {
        rusqlite::Connection::open(self.journal())
            .unwrap()
            .execute_batch(statements)
            .unwrap();
    }

    fn number(&self, query: &str) -> Option<i64> {
        use rusqlite::OptionalExtension;
        rusqlite::Connection::open(self.journal())
            .unwrap()
            .query_row(query, [], |row| row.get(0))
            .optional()
            .unwrap()
    }

    fn request(&self, action: serde_json::Value) -> Result<serde_json::Value, String> {
        crate::dictionary::dictionary_request_json(
            serde_json::json!({"options": self.host, "action": action})
                .to_string()
                .as_bytes(),
        )
    }

    fn merge_pending(&self) -> Result<serde_json::Value, String> {
        self.request(serde_json::json!({"operation": "merge_pending_learning"}))
    }

    fn export(&self, name: &str, action: serde_json::Value) -> std::path::PathBuf {
        let destination = self.root.path().join(name);
        let mut action = action;
        action["operation"] = serde_json::json!("export_snapshot");
        action["destination"] = serde_json::json!(destination);
        self.request(action).unwrap();
        destination
    }
}

/// 加这个参数之前的导出算法原样抄在这里，作为云同步快照不变的基准。
fn legacy_snapshot(rows: &[(&str, &str, &str, i64)], updated_at: &str) -> Vec<u8> {
    use serde_json::json;
    use sha2::{Digest, Sha256};
    let mut body = Vec::new();
    let mut push = |line: serde_json::Value| {
        body.extend_from_slice(line.to_string().as_bytes());
        body.push(b'\n');
    };
    push(json!({
        "type": "header",
        "format": "msime-dictionary-snapshot",
        "version": 1,
        "revision": 1,
    }));
    let id = |kind: &str, code: &str, word: &str| {
        let mut digest = Sha256::new();
        digest.update(kind.as_bytes());
        digest.update(b"\t");
        digest.update(code.as_bytes());
        digest.update(b"\t");
        digest.update(word.as_bytes());
        hex::encode(&digest.finalize()[..16])
    };
    for (kind, code, word, weight) in rows {
        push(json!({"type": "entry", "data": {
            "id": id(kind, code, word),
            "kind": kind,
            "code": code,
            "word": word,
            "weight": weight,
            "revision": 1,
            "updated_at": updated_at,
        }}));
    }
    for (kind, code, word, weight) in rows {
        push(json!({"type": "overlay", "deleted": false, "data": {
            "id": id(kind, code, word),
            "kind": kind,
            "code": code,
            "word": word,
            "weight": weight,
            "revision": 1,
            "updated_at": updated_at,
            "user_inserted": true,
        }}));
    }
    let records = 1 + rows.len() * 2;
    let checksum = hex::encode(Sha256::digest(&body));
    body.extend_from_slice(
        json!({"type": "footer", "records": records, "sha256": checksum})
            .to_string()
            .as_bytes(),
    );
    body.push(b'\n');
    body
}

/// 更新的版本加的词库种类（用不存在的 `wubi2030` 代表）这一版不认识：快照照常通过校验，那几条记录在读成 Engine 记录时跳过，但仍计入 `engine_records`，与 iOS 按行数核对的条数一致。种类不是名字的形状时整份仍不合规。
#[test]
fn snapshot_records_of_an_unknown_kind_are_skipped_not_rejected() {
    let directory = tempfile::tempdir().unwrap();
    let file = directory.path().join("snapshot.ndjson");
    let updated_at = "2026-09-01T00:00:00Z";
    let rows = [
        ("wubi2030", "ent", "力", 10),
        ("pinyin", "ni'hao", "你好", 100),
    ];
    std::fs::write(&file, legacy_snapshot(&rows, updated_at)).unwrap();
    let metadata = super::inspect_snapshot(&file).unwrap();
    assert_eq!(metadata.entries, 2);
    assert_eq!(metadata.overlays, 2);
    assert_eq!(metadata.engine_records, 2);
    let lines = super::SnapshotFileRecords::open(&file)
        .unwrap()
        .into_lines()
        .collect::<Vec<_>>();
    assert_eq!(lines.len(), 2);
    assert!(matches!(lines[0], Ok(None)));
    assert!(matches!(
        &lines[1],
        Ok(Some(msime_engine::DictionaryStateRecord::Entry { kind: msime_engine::host::DictionaryKind::Pinyin, key, .. })) if key == "ni'hao"
    ));
    let records = super::SnapshotFileRecords::open(&file)
        .unwrap()
        .collect::<Vec<_>>();
    assert_eq!(records.len(), 1);
    assert!(records[0].is_ok());
    // 宿主逐行交来的同一行也读成「跳过」。
    let text = std::fs::read_to_string(&file).unwrap();
    let foreign = text
        .lines()
        .find(|line| line.contains(r#""type":"overlay""#) && line.contains("wubi2030"))
        .unwrap();
    assert!(matches!(
        super::record::decode(foreign.as_bytes()),
        Ok(None)
    ));

    for malformed in ["Wubi-XSJ", "", &"x".repeat(33)] {
        let rows = [(malformed, "ent", "力", 10)];
        std::fs::write(&file, legacy_snapshot(&rows, updated_at)).unwrap();
        assert!(super::inspect_snapshot(&file).is_err(), "{malformed:?}");
        let text = std::fs::read_to_string(&file).unwrap();
        let overlay = text
            .lines()
            .find(|line| line.contains(r#""type":"overlay""#))
            .unwrap();
        assert!(
            super::record::decode(overlay.as_bytes()).is_err(),
            "{malformed:?}"
        );
    }
}

/// 新世纪五笔的词只进本地备份（`include_learning`），不进云同步上传的那份快照：服务端还不收这个种类。备份读回来时照常是新世纪的词。
#[test]
fn new_century_words_go_into_local_backups_but_not_the_cloud_snapshot() {
    let device = LearningDevice::new();
    rusqlite::Connection::open(device.root.path().join("dictionaries/msime-pinyin.db"))
        .unwrap()
        .execute_batch("CREATE TABLE wubixsj(key TEXT,value TEXT,weight INTEGER);")
        .unwrap();
    for (kind, key, value) in [
        (msime_engine::host::DictionaryKind::WubiXsj, "ent", "力"),
        (msime_engine::host::DictionaryKind::Wubi, "lt", "力"),
    ] {
        msime_engine::host::dictionary_edit(
            &device.options,
            None,
            Some(&msime_engine::host::DictionaryEntry {
                kind,
                key: key.into(),
                value: value.into(),
                weight: 100,
            }),
            &format!("seed-{key}"),
        )
        .unwrap();
    }
    let cloud = device.export("cloud.ndjson", serde_json::json!({}));
    let text = std::fs::read_to_string(&cloud).unwrap();
    assert!(!text.contains("wubixsj"), "{text}");
    assert!(text.contains(r#""kind":"wubi""#), "{text}");

    let backup = device.export(
        "backup.ndjson",
        serde_json::json!({"include_learning": true}),
    );
    let metadata = super::inspect_snapshot(&backup).unwrap();
    assert_eq!(metadata.entries, 2);
    let records = super::SnapshotFileRecords::open(&backup)
        .unwrap()
        .collect::<Result<Vec<_>, _>>()
        .unwrap();
    assert!(records.iter().any(|record| matches!(
        record,
        msime_engine::DictionaryStateRecord::Entry {
            kind: msime_engine::host::DictionaryKind::WubiXsj,
            key,
            ..
        } if key == "ent"
    )));
}

#[test]
fn an_export_without_learning_is_byte_for_byte_the_cloud_snapshot() {
    let device = LearningDevice::with_learning();
    for (name, action) in [
        ("omitted.ndjson", serde_json::json!({})),
        (
            "explicit.ndjson",
            serde_json::json!({"include_learning": false}),
        ),
    ] {
        let path = device.export(name, action);
        let bytes = std::fs::read(&path).unwrap();
        let text = std::str::from_utf8(&bytes).unwrap();
        let entry: serde_json::Value = serde_json::from_str(text.lines().nth(1).unwrap()).unwrap();
        let updated_at = entry["data"]["updated_at"].as_str().unwrap();
        assert_eq!(
            bytes,
            legacy_snapshot(&[("pinyin", "ni'hao", "你好", 100)], updated_at),
            "{name}"
        );
    }
    let exported = device
        .request(serde_json::json!({"operation": "export_snapshot", "destination": device.root.path().join("again.ndjson")}))
        .unwrap();
    assert!(exported.get("learning").is_none(), "{exported}");
}

#[test]
fn a_learning_export_carries_the_journal_and_restages_to_the_same_revision() {
    let device = LearningDevice::with_learning();
    let destination = device.root.path().join("learning.ndjson");
    let exported = device
        .request(serde_json::json!({"operation": "export_snapshot", "destination": destination, "include_learning": true}))
        .unwrap();
    assert_eq!(exported["entries"], 1, "{exported}");
    assert_eq!(exported["overlays"], 3, "{exported}");
    assert_eq!(exported["positions"], 1, "{exported}");
    assert_eq!(exported["selections"], 1, "{exported}");
    assert_eq!(exported["learning"], 4, "{exported}");
    assert_eq!(exported["learning_skipped"], 0, "{exported}");
    let metadata = super::inspect_snapshot(&destination).unwrap();
    let text = std::fs::read_to_string(&destination).unwrap();
    assert!(text.contains("\"user_inserted\":false"), "{text}");
    assert!(text.contains("\"deleted\":true"), "{text}");

    // 整份激活走的路：把快照读成记录、另建一代，日志与导出的那台一模一样。
    let generation = device.root.path().join("restaged");
    let staged = msime_engine::host::stage_dictionary_state(
        &device.options,
        generation.to_str().unwrap(),
        "fixture",
        metadata.engine_records,
        super::SnapshotFileRecords::open(&destination).unwrap(),
    )
    .unwrap();
    assert_eq!(
        msime_engine::host::dictionary_state_revision(&staged).unwrap(),
        msime_engine::host::dictionary_state_revision(&device.options).unwrap()
    );
    assert_eq!(
        device
            .request(serde_json::json!({"operation": "learning_count"}))
            .unwrap()["count"],
        4
    );
}

/// 粤语学到的东西（打字造的词、调频写下的权重、带 `cantonese:` 前缀的选词计数）不进本地备份的快照，也就不会经快照上传（#10544）：快照格式不收粤语。
#[test]
fn a_learning_export_leaves_out_cantonese_learning() {
    let device = LearningDevice::with_learning();
    device.sql(
        "INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('cantonese','nei hou','你號','upsert',10000,'',1),('cantonese','nei hou','妳好','upsert',901,'',0);
         INSERT INTO candidate_selection_state(context_key,entry_key,value,selection_count) VALUES('cantonese:nei hou','nei hou','妳好',1);",
    );
    let destination = device.root.path().join("learning.ndjson");
    let exported = device
        .request(serde_json::json!({"operation": "export_snapshot", "destination": destination, "include_learning": true}))
        .unwrap();
    assert_eq!(exported["entries"], 1, "{exported}");
    assert_eq!(exported["selections"], 1, "{exported}");
    assert_eq!(exported["learning"], 4, "{exported}");
    assert_eq!(exported["learning_skipped"], 2, "{exported}");
    let text = std::fs::read_to_string(&destination).unwrap();
    assert!(!text.contains("cantonese"), "{text}");
    assert!(!text.contains("你號") && !text.contains("妳好"), "{text}");
    super::inspect_snapshot(&destination).unwrap();
}

/// 键盘空闲时反复问的预览版本（`msime_client_snapshot_version`、队列的 `state`）与不缓存的 `version` 一致，日志改过之后也跟着变。命中缓存时不重读日志由引擎的 `cached_dictionary_state_revision` 用例覆盖。
#[test]
fn the_preview_version_matches_the_exact_version_before_and_after_a_write() {
    let device = LearningDevice::with_learning();
    let first = super::preview_version(&device.options).unwrap();
    assert_eq!(first, super::version(&device.options).unwrap());
    assert_eq!(super::preview_version(&device.options).unwrap(), first);

    device.sql(&format!(
        "INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('pinyin','hao','{}','upsert',100,'',1);",
        "好".repeat(1000)
    ));
    let changed = super::preview_version(&device.options).unwrap();
    assert_ne!(changed, first);
    assert_eq!(changed, super::version(&device.options).unwrap());
}

/// 快照格式装不下的输入记录跳过，选词计数截到 10，导出照样通过自检。
#[test]
fn a_learning_export_leaves_out_what_the_format_cannot_carry() {
    let device = LearningDevice::with_learning();
    device.sql(
        "UPDATE candidate_selection_state SET selection_count=12;
         INSERT INTO fixed_candidate_positions(context_key,entry_key,value,position) VALUES('a'||char(9)||'b','ni''hao','你好',1);",
    );
    let destination = device.root.path().join("learning.ndjson");
    let exported = device
        .request(serde_json::json!({"operation": "export_snapshot", "destination": destination, "include_learning": true}))
        .unwrap();
    assert_eq!(exported["learning"], 4, "{exported}");
    assert_eq!(exported["learning_skipped"], 1, "{exported}");
    let text = std::fs::read_to_string(&destination).unwrap();
    assert!(text.contains("\"count\":10"), "{text}");
}

#[test]
fn queued_learning_merges_when_idle_keeping_local_rows_and_the_larger_count() {
    let source = LearningDevice::with_learning();
    let backup = source.export(
        "backup.ndjson",
        serde_json::json!({"include_learning": true}),
    );

    // 新设备上已经学过一些：拟好有自己的调权，位置 2 固定了拟蒿，你好选过 9 次。
    let device = LearningDevice::new();
    device.sql(
        "CREATE TABLE IF NOT EXISTS user_dictionary_operations(dictionary TEXT NOT NULL,key TEXT NOT NULL,value TEXT NOT NULL,operation TEXT NOT NULL CHECK(operation IN ('upsert','delete')),weight INTEGER NOT NULL DEFAULT 0,display TEXT NOT NULL DEFAULT '',user_inserted INTEGER NOT NULL DEFAULT 0,updated_at INTEGER NOT NULL DEFAULT(unixepoch()),PRIMARY KEY(dictionary,key,value));
         CREATE TABLE IF NOT EXISTS candidate_selection_state(context_key TEXT NOT NULL,entry_key TEXT NOT NULL,value TEXT NOT NULL,selection_count INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(context_key,entry_key,value));
         CREATE TABLE IF NOT EXISTS fixed_candidate_positions(context_key TEXT NOT NULL,entry_key TEXT NOT NULL,value TEXT NOT NULL,position INTEGER NOT NULL CHECK(position BETWEEN 1 AND 5),PRIMARY KEY(context_key,entry_key,value),UNIQUE(context_key,position));
         INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('pinyin','ni''hao','拟好','upsert',50,'',0);
         INSERT INTO fixed_candidate_positions(context_key,entry_key,value,position) VALUES('ni''hao','ni''hao','拟蒿',2);
         INSERT INTO candidate_selection_state(context_key,entry_key,value,selection_count) VALUES('ni''hao','ni''hao','你好',9);",
    );
    let queued = device
        .request(serde_json::json!({"operation": "queue_learning_merge", "source": backup}))
        .unwrap();
    assert_eq!(queued, serde_json::json!({"queued": true, "learning": 4}));
    let pending = device.root.path().join(super::PENDING_LEARNING_NAME);
    let metadata = super::inspect_snapshot(&pending).unwrap();
    assert_eq!(
        (
            metadata.entries,
            metadata.overlays,
            metadata.positions,
            metadata.selections
        ),
        (0, 2, 1, 1)
    );

    // 还有会话开着时拿不到独占访问，文件留着下次再试。
    let session = msime_client_services::dictionary::access::DictionaryAccess::try_session(
        &device.root.path().join("user"),
        &device.root.path().join("dictionaries"),
    )
    .unwrap()
    .unwrap();
    assert_eq!(
        device.merge_pending().unwrap_err(),
        "dictionary maintenance busy"
    );
    assert!(pending.exists());
    drop(session);

    // 建会话前的个人词库同步不碰它：一份大备份不能拖慢恢复后第一次弹出键盘。
    let synced =
        crate::dictionary::personal_dictionary_sync_json(device.host.to_string().as_bytes())
            .unwrap();
    assert!(synced.get("learning_merged").is_none(), "{synced}");
    assert!(pending.exists());

    assert_eq!(
        device.merge_pending().unwrap(),
        serde_json::json!({"merged": true, "entries": 1, "positions": 0, "selections": 0, "kept": 3, "skipped": 0})
    );
    assert!(!pending.exists());
    assert!(!device
        .root
        .path()
        .join(super::CLAIMED_LEARNING_NAME)
        .exists());
    assert_eq!(
        device.number("SELECT weight FROM user_dictionary_operations WHERE value='拟好'"),
        Some(50)
    );
    assert_eq!(
        device.number("SELECT user_inserted FROM user_dictionary_operations WHERE value='泥好' AND operation='delete'"),
        Some(1)
    );
    // 用户自己的词走个人词库队列，不在待合并的文件里。
    assert_eq!(
        device.number("SELECT count(*) FROM user_dictionary_operations WHERE value='你好'"),
        Some(0)
    );
    assert_eq!(
        device.number("SELECT count(*) FROM fixed_candidate_positions WHERE value='拟好'"),
        Some(0)
    );
    assert_eq!(
        device.number("SELECT selection_count FROM candidate_selection_state WHERE value='你好'"),
        Some(9)
    );
    assert_eq!(
        device.merge_pending().unwrap(),
        serde_json::json!({"merged": false})
    );
}

/// 无效数据不能先覆盖已有队列，再在校验失败时删掉它。
#[test]
fn invalid_learning_queue_cannot_remove_an_existing_pending_file() {
    use sha2::Digest;

    let root = tempfile::tempdir().unwrap();
    let pending = root.path().join(super::PENDING_LEARNING_NAME);
    let mut newer = serde_json::json!({
        "type": "header", "format": "msime-dictionary-snapshot", "version": 1, "revision": 1
    })
    .to_string()
    .into_bytes();
    newer.push(b'\n');
    let checksum = hex::encode(super::Sha256::digest(&newer));
    newer.extend_from_slice(
        serde_json::json!({"type": "footer", "records": 1, "sha256": checksum})
            .to_string()
            .as_bytes(),
    );
    newer.push(b'\n');
    assert!(super::inspect_snapshot_bytes(&newer).is_ok());
    std::fs::write(&pending, &newer).unwrap();

    assert!(super::publish_learning_queue(&pending, b"invalid snapshot").is_err());
    assert_eq!(std::fs::read(&pending).unwrap(), newer);
}

/// 合并期间设置页又排了一份：只删认领的那份，新排的留到下一次。
#[test]
fn a_queue_made_while_a_claimed_merge_runs_survives_it() {
    let source = LearningDevice::with_learning();
    let first = source.export(
        "first.ndjson",
        serde_json::json!({"include_learning": true}),
    );
    source.sql("INSERT INTO candidate_selection_state(context_key,entry_key,value,selection_count) VALUES('ni','ni','泥',3);");
    let second = source.export(
        "second.ndjson",
        serde_json::json!({"include_learning": true}),
    );

    let device = LearningDevice::new();
    let pending = device.root.path().join(super::PENDING_LEARNING_NAME);
    let claimed = device.root.path().join(super::CLAIMED_LEARNING_NAME);
    let queue = |backup: &std::path::Path| {
        device
            .request(serde_json::json!({"operation": "queue_learning_merge", "source": backup}))
            .unwrap()
    };
    queue(&first);
    // 键盘已经认领了第一份、正在合并时，用户又从另一份备份恢复。
    std::fs::rename(&pending, &claimed).unwrap();
    assert_eq!(queue(&second)["learning"], 5);

    assert_eq!(device.merge_pending().unwrap()["selections"], 1);
    assert!(!claimed.exists());
    assert!(pending.exists(), "the newer queue must survive");
    assert_eq!(
        device.number("SELECT count(*) FROM candidate_selection_state WHERE value='泥'"),
        Some(0)
    );

    assert_eq!(device.merge_pending().unwrap()["selections"], 1);
    assert!(!pending.exists());
    assert_eq!(
        device.number("SELECT selection_count FROM candidate_selection_state WHERE value='泥'"),
        Some(3)
    );
}

/// 写库一直出错时保留文件重试，连续三次后放弃；格式不对的文件直接删掉。
#[test]
fn a_failing_merge_is_retried_then_abandoned() {
    let source = LearningDevice::with_learning();
    let backup = source.export(
        "backup.ndjson",
        serde_json::json!({"include_learning": true}),
    );
    let device = LearningDevice::new();
    // 模拟磁盘满一类的写库错误：往拼音表里插行一律失败。
    rusqlite::Connection::open(device.root.path().join("dictionaries").join("msime-pinyin.db"))
        .unwrap()
        .execute_batch("CREATE TRIGGER synthetic_failure BEFORE INSERT ON tbl_2_n BEGIN SELECT RAISE(ABORT,'synthetic write failure'); END;")
        .unwrap();
    device
        .request(serde_json::json!({"operation": "queue_learning_merge", "source": backup}))
        .unwrap();
    let claimed = device.root.path().join(super::CLAIMED_LEARNING_NAME);
    for _ in 0..2 {
        assert_eq!(
            device.merge_pending().unwrap_err(),
            "learning merge rejected"
        );
        assert!(claimed.exists());
    }
    // 同一事务里的选词计数也没有写进去。
    assert_eq!(
        device.number("SELECT count(*) FROM candidate_selection_state"),
        Some(0)
    );
    assert_eq!(
        device.merge_pending().unwrap_err(),
        "learning merge abandoned"
    );
    assert!(!claimed.exists());
    assert!(!device
        .root
        .path()
        .join(super::LEARNING_ATTEMPTS_NAME)
        .exists());
    assert_eq!(
        device.merge_pending().unwrap(),
        serde_json::json!({"merged": false})
    );

    std::fs::write(
        device.root.path().join(super::PENDING_LEARNING_NAME),
        b"not a snapshot\n",
    )
    .unwrap();
    assert_eq!(
        device.merge_pending().unwrap_err(),
        "invalid snapshot document"
    );
    assert!(!claimed.exists());
}

/// 日志整体读不出来（这里是一行不是 UTF-8 的学习调权）时备份照样导出词，告诉宿主输入记录没带上。
#[test]
fn a_learning_export_falls_back_to_words_when_the_journal_cannot_be_read() {
    let device = LearningDevice::with_learning();
    device.sql(
        "INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('pinyin','ni''hao',CAST(x'ff' AS TEXT),'upsert',90,'',0);",
    );
    let destination = device.root.path().join("learning.ndjson");
    let exported = device
        .request(serde_json::json!({"operation": "export_snapshot", "destination": destination, "include_learning": true}))
        .unwrap();
    assert_eq!(exported["entries"], 1, "{exported}");
    assert_eq!(exported["learning"], 0, "{exported}");
    assert_eq!(
        exported["learning_error"], "dictionary read rejected",
        "{exported}"
    );
    super::inspect_snapshot(&destination).unwrap();
}

/// 旧版本导出的备份（快照里只有词）照样能恢复：没有输入记录可排，什么也不写。
#[test]
fn a_backup_without_learning_queues_nothing() {
    let source = LearningDevice::with_learning();
    let backup = source.export("legacy.ndjson", serde_json::json!({}));
    let device = LearningDevice::new();
    assert_eq!(
        device
            .request(serde_json::json!({"operation": "queue_learning_merge", "source": backup}))
            .unwrap(),
        serde_json::json!({"queued": false, "learning": 0})
    );
    assert!(!device
        .root
        .path()
        .join(super::PENDING_LEARNING_NAME)
        .exists());
    assert_eq!(
        device
            .request(serde_json::json!({"operation": "learning_count"}))
            .unwrap()["count"],
        0
    );
    assert!(device
        .request(
            serde_json::json!({"operation": "queue_learning_merge", "source": "relative.ndjson"})
        )
        .is_err());
}

/// 输入习惯（#5659）：导出、校验、排队，键盘空闲时随输入记录一起合并，计数取大、置顶保留本机；计数也让整份激活的判断知道本机学过东西。
#[test]
fn learning_habits_export_queue_and_merge_when_idle() {
    let source = LearningDevice::with_learning();
    source.sql(
        "INSERT INTO personal_bigram(previous,word,count) VALUES(char(1),'我',4),('我','想',2);
         INSERT INTO pick_transitions(previous_key,previous_value,key,value,count,updated_at) VALUES('wo','我','xiang','想',3,100);
         INSERT INTO pinyin_typo_counts(typed,intended,accepted,updated_at) VALUES('jai','jia',5,100);
         INSERT INTO pinned_candidates(context_key,value,updated_at) VALUES('ni','你',100),('hao','好',100);",
    );
    let file = source.root.path().join("habits.ndjson");
    let exported = source
        .request(serde_json::json!({"operation": "export_habits", "destination": file}))
        .unwrap();
    assert_eq!(exported["habits"], 6);
    assert_eq!(exported["skipped"], 0);
    assert_eq!(
        source
            .request(serde_json::json!({"operation": "inspect_habits", "source": file}))
            .unwrap(),
        serde_json::json!({"habits": 6})
    );
    assert_eq!(
        source
            .request(serde_json::json!({"operation": "learning_count"}))
            .unwrap()["habits"],
        6
    );

    let device = LearningDevice::new();
    assert_eq!(
        device
            .request(serde_json::json!({"operation": "learning_count"}))
            .unwrap(),
        serde_json::json!({"count": 0, "habits": 0})
    );
    device.sql(
        "CREATE TABLE IF NOT EXISTS personal_bigram(previous TEXT NOT NULL,word TEXT NOT NULL,count INTEGER NOT NULL CHECK(count>0),PRIMARY KEY(previous,word)) WITHOUT ROWID;
         CREATE TABLE IF NOT EXISTS pinned_candidates(context_key TEXT PRIMARY KEY,value TEXT NOT NULL,updated_at INTEGER NOT NULL DEFAULT(unixepoch()));
         INSERT INTO personal_bigram(previous,word,count) VALUES('我','想',5);
         INSERT INTO pinned_candidates(context_key,value,updated_at) VALUES('ni','泥',200);",
    );
    assert_eq!(
        device
            .request(serde_json::json!({"operation": "queue_habits_merge", "source": file}))
            .unwrap(),
        serde_json::json!({"queued": true, "habits": 6})
    );
    let pending = device.root.path().join(super::habits::HABITS_FILES.pending);
    assert!(pending.exists());

    let session = msime_client_services::dictionary::access::DictionaryAccess::try_session(
        &device.root.path().join("user"),
        &device.root.path().join("dictionaries"),
    )
    .unwrap()
    .unwrap();
    assert_eq!(
        device.merge_pending().unwrap(),
        serde_json::json!({"merged": false, "habits": {"merged": false, "error": "dictionary maintenance busy"}})
    );
    assert!(pending.exists());
    drop(session);

    assert_eq!(
        device.merge_pending().unwrap(),
        serde_json::json!({"merged": false, "habits": {"merged": true, "written": 4, "kept": 2, "trimmed": 0}})
    );
    assert!(!pending.exists());
    assert_eq!(
        device.number("SELECT count FROM personal_bigram WHERE previous='我' AND word='想'"),
        Some(5)
    );
    assert_eq!(
        device.number("SELECT count FROM personal_bigram WHERE previous=char(1) AND word='我'"),
        Some(4)
    );
    assert_eq!(
        device
            .number("SELECT count(*) FROM pinned_candidates WHERE context_key='ni' AND value='泥'"),
        Some(1)
    );
    assert_eq!(
        device.number("SELECT accepted FROM pinyin_typo_counts WHERE typed='jai'"),
        Some(5)
    );
    assert_eq!(
        device.merge_pending().unwrap(),
        serde_json::json!({"merged": false})
    );
}

/// 坏掉的输入习惯文件在排队时就被拒，什么也不写；已经排下却坏了的文件在合并时直接删掉。
#[test]
fn a_damaged_habits_file_is_refused_and_a_damaged_queue_is_dropped() {
    let source = LearningDevice::new();
    source.sql(
        "CREATE TABLE IF NOT EXISTS personal_bigram(previous TEXT NOT NULL,word TEXT NOT NULL,count INTEGER NOT NULL CHECK(count>0),PRIMARY KEY(previous,word)) WITHOUT ROWID;
         INSERT INTO personal_bigram(previous,word,count) VALUES('我','想',2);",
    );
    let file = source.root.path().join("habits.ndjson");
    source
        .request(serde_json::json!({"operation": "export_habits", "destination": file}))
        .unwrap();
    let text = std::fs::read_to_string(&file)
        .unwrap()
        .replace("\"count\":2", "\"count\":3");
    std::fs::write(&file, text).unwrap();

    let device = LearningDevice::new();
    assert_eq!(
        device
            .request(serde_json::json!({"operation": "queue_habits_merge", "source": file}))
            .unwrap_err(),
        "invalid habits document"
    );
    let pending = device.root.path().join(super::habits::HABITS_FILES.pending);
    assert!(!pending.exists());

    std::fs::write(&pending, b"not habits\n").unwrap();
    assert_eq!(
        device.merge_pending().unwrap(),
        serde_json::json!({"merged": false, "habits": {"merged": false, "error": "invalid habits document"}})
    );
    assert!(!pending.exists());
    assert!(!device
        .root
        .path()
        .join(super::habits::HABITS_FILES.claimed)
        .exists());
}

/// 恢复前的只读校验：完整的快照返回元数据，截断的报错。
#[test]
fn a_snapshot_is_inspected_without_side_effects() {
    let source = LearningDevice::with_learning();
    let backup = source.export(
        "backup.ndjson",
        serde_json::json!({"include_learning": true}),
    );
    let inspected = source
        .request(serde_json::json!({"operation": "inspect_snapshot", "source": backup}))
        .unwrap();
    assert_eq!(inspected["entries"], 1);
    let bytes = std::fs::read(&backup).unwrap();
    std::fs::write(&backup, &bytes[..bytes.len() / 2]).unwrap();
    assert!(source
        .request(serde_json::json!({"operation": "inspect_snapshot", "source": backup}))
        .is_err());
}

#[test]
fn snapshot_queue_imports_the_android_v1_state_once() {
    // Java `DataOutputStream` 写的 state.bin：魔数、版本 1、有本机版本（writeUTF）、没有请求。
    let version = format!("local-v1:legacy:{}", "a".repeat(64));
    let mut legacy = b"MSQ1".to_vec();
    legacy.extend_from_slice(&1u32.to_be_bytes());
    legacy.push(1);
    legacy.extend_from_slice(&(version.len() as u16).to_be_bytes());
    legacy.extend_from_slice(version.as_bytes());
    legacy.push(0);
    let parent = tempfile::tempdir().unwrap();
    let directory = parent.path().join("dictionary-snapshots");
    std::fs::create_dir(&directory).unwrap();
    std::fs::write(directory.join("state.bin"), &legacy).unwrap();
    let request = serde_json::json!({"operation": "import_android_v1", "directory": directory});
    let request = serde_json::to_vec(&request).unwrap();

    let first = super::snapshot_queue_json(&request).unwrap();
    assert_eq!(first["imported"], true);
    assert_eq!(first["state"]["localVersion"], version.as_str());
    assert!(first["state"]["request"].is_null());
    assert!(!directory.join("state.bin").exists());
    assert!(directory.join("state.json").exists());

    let second = super::snapshot_queue_json(&request).unwrap();
    assert_eq!(second["imported"], false);
    assert_eq!(second["state"], first["state"]);

    let missing = parent.path().join("missing");
    let request = serde_json::json!({"operation": "import_android_v1", "directory": missing});
    let response = super::snapshot_queue_json(&serde_json::to_vec(&request).unwrap()).unwrap();
    assert_eq!(response["imported"], false);
    assert!(!missing.exists());

    std::fs::remove_file(directory.join("state.json")).unwrap();
    std::fs::write(directory.join("state.bin"), &legacy[..legacy.len() - 1]).unwrap();
    let request = serde_json::json!({"operation": "import_android_v1", "directory": directory});
    assert_eq!(
        super::snapshot_queue_json(&serde_json::to_vec(&request).unwrap()).unwrap_err(),
        "snapshot_invalid"
    );
    assert!(directory.join("state.bin").exists());
}

/// Android 原来的 Java 队列排的本地备份恢复请求（账号是 `local-backup`），与 client-core 的 `android_v1` 用例里的 `LOCAL_BACKUP` 是同一份 JDK 21 上生成的 `state.bin`，期望的本机版本是 `local-v1:legacy:aaa…`。
const LOCAL_BACKUP_STATE_BIN: &str = "4d535131000000010100506c6f63616c2d76313a6c65676163793a6161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616101802478538ffb4db6a49c509d2c2a4c8e000c6c6f63616c2d6261636b757000506c6f63616c2d76313a6c65676163793a61616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161616161004061373936386162383465303366306635366563663736626465373465363462363434323565613163346431346437323564346537646138656464346334623562000000000000000000";
const LOCAL_BACKUP_ID: &str = "80247853-8ffb-4db6-a49c-509d2c2a4c8e";

/// 一台空词库的设备上，队列目录里是 Java 留下的本地备份恢复请求，带着 `process` 的 `account_id`（不给是不知道当前账号是谁）处理一次。本机版本与请求期望的不同，所以请求被认领以后以 `conflict` 结束；没被认领时还是 `queued`，按别的账号取消时是 `cancelled`。
fn process_a_local_backup_request(
    account_id: Option<&str>,
    skip_when_idle: bool,
) -> serde_json::Value {
    use msime_client_core::preferences::Preferences;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    for name in ["resources", "user", "cache", "dictionaries"] {
        fs::create_dir(root.path().join(name)).unwrap();
    }
    let queue = root.path().join("dictionary-snapshots");
    fs::create_dir(&queue).unwrap();
    let private = |path: std::path::PathBuf, bytes: &[u8]| {
        fs::write(&path, bytes).unwrap();
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            fs::set_permissions(&path, fs::Permissions::from_mode(0o600)).unwrap();
        }
    };
    private(
        queue.join("state.bin"),
        &hex::decode(LOCAL_BACKUP_STATE_BIN).unwrap(),
    );
    let snapshot = queue.join(format!("{LOCAL_BACKUP_ID}.ndjson"));
    private(snapshot.clone(), b"synthetic snapshot\n");
    let mut request = serde_json::json!({
        "operation": "process",
        "directory": queue,
        "staging_root": root.path().join("staging"),
        "options": {
            "api_version": 1,
            "resources": root.path().join("resources"),
            "user_data": root.path().join("user"),
            "cache": root.path().join("cache"),
            "dictionaries": root.path().join("dictionaries"),
            "preferences": Preferences::default(),
        },
    });
    if let Some(account_id) = account_id {
        request["account_id"] = serde_json::json!(account_id);
    }
    if skip_when_idle {
        request["skip_when_idle"] = serde_json::json!(true);
    }
    let state = super::snapshot_queue_json(&serde_json::to_vec(&request).unwrap()).unwrap();
    assert_eq!(state["request"]["id"], LOCAL_BACKUP_ID);
    assert_eq!(state["request"]["accountId"], "local-backup");
    assert!(!queue.join("state.bin").exists());
    assert!(!snapshot.exists(), "{state}");
    state
}

#[test]
fn a_local_backup_request_is_processed_without_an_account() {
    assert_eq!(
        process_a_local_backup_request(None, false)["request"]["status"],
        "conflict"
    );
}

#[test]
fn a_local_backup_request_is_not_cancelled_for_the_signed_in_account() {
    assert_eq!(
        process_a_local_backup_request(Some("someone"), false)["request"]["status"],
        "conflict"
    );
}

/// `skip_when_idle` 只跳过空闲的队列：排着的请求照样认领、处理。
#[test]
fn a_queued_request_is_processed_when_idle_queues_are_skipped() {
    assert_eq!(
        process_a_local_backup_request(None, true)["request"]["status"],
        "conflict"
    );
}

/// 鸿蒙键盘每次构建会话都处理一次队列；带 `skip_when_idle` 时空队列直接返回状态，不算本机词库版本、不写 `state.json`，也不建队列目录。
#[test]
fn an_idle_queue_is_left_untouched_when_idle_queues_are_skipped() {
    use msime_client_core::preferences::Preferences;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    for name in ["resources", "user", "cache", "dictionaries"] {
        fs::create_dir(root.path().join(name)).unwrap();
    }
    let queue = root.path().join("dictionary-snapshots");
    let request = serde_json::json!({
        "operation": "process",
        "directory": queue,
        "staging_root": root.path().join("staging"),
        "options": {
            "api_version": 1,
            "resources": root.path().join("resources"),
            "user_data": root.path().join("user"),
            "cache": root.path().join("cache"),
            "dictionaries": root.path().join("dictionaries"),
            "preferences": Preferences::default(),
        },
        "skip_when_idle": true,
    });
    let state = super::snapshot_queue_json(&serde_json::to_vec(&request).unwrap()).unwrap();
    assert!(state["request"].is_null(), "{state}");
    assert!(state["localVersion"].is_null(), "{state}");
    assert!(!queue.exists());
}

/// 鸿蒙键盘每次显示后查一次队列；带 `skip_when_idle` 时空队列只读状态，不算本机词库版本、不写 `state.json`，也不建队列目录。不带时照旧发布本机版本。
#[test]
fn an_idle_queue_state_query_is_read_only_when_idle_queues_are_skipped() {
    use msime_client_core::preferences::Preferences;
    use std::fs;

    let root = tempfile::tempdir().unwrap();
    for name in ["resources", "user", "cache", "dictionaries"] {
        fs::create_dir(root.path().join(name)).unwrap();
    }
    let queue = root.path().join("dictionary-snapshots");
    let mut request = serde_json::json!({
        "operation": "state",
        "directory": queue,
        "options": {
            "api_version": 1,
            "resources": root.path().join("resources"),
            "user_data": root.path().join("user"),
            "cache": root.path().join("cache"),
            "dictionaries": root.path().join("dictionaries"),
            "preferences": Preferences::default(),
        },
        "skip_when_idle": true,
    });
    let state = super::snapshot_queue_json(&serde_json::to_vec(&request).unwrap()).unwrap();
    assert!(state["request"].is_null(), "{state}");
    assert!(state["localVersion"].is_null(), "{state}");
    assert!(!queue.exists());

    request["skip_when_idle"] = serde_json::json!(false);
    let state = super::snapshot_queue_json(&serde_json::to_vec(&request).unwrap()).unwrap();
    assert!(state["localVersion"].as_str().is_some(), "{state}");
    let published = fs::read(queue.join("state.json")).unwrap();

    request["skip_when_idle"] = serde_json::json!(true);
    let state = super::snapshot_queue_json(&serde_json::to_vec(&request).unwrap()).unwrap();
    assert!(state["localVersion"].as_str().is_some(), "{state}");
    assert_eq!(fs::read(queue.join("state.json")).unwrap(), published);
}

/// 云同步「下载」（#10043 第 0 期）用的一台设备：随包词库里有拟好和妮好，本机学过拟好的调权、删过妮好，固定、置顶了拟好，整句联想记着拟好之后打你；用户自己的词是你好，删过自己的词泥好（[`LearningDevice::with_learning`]）。
fn downloading_device() -> LearningDevice {
    let device = LearningDevice::with_learning();
    for name in ["resources", "dictionaries"] {
        rusqlite::Connection::open(device.root.path().join(name).join("msime-pinyin.db"))
            .unwrap()
            .execute_batch(
                "INSERT INTO tbl_2_n VALUES('ni''hao','nh','拟好',100),('ni''hao','nh','妮好',90);",
            )
            .unwrap();
    }
    device.sql(
        "INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('pinyin','ni''hao','妮好','delete',0,'',0);
         INSERT INTO pinned_candidates(context_key,value,updated_at) VALUES('ni''hao','拟好',100);
         INSERT INTO personal_bigram(previous,word,count) VALUES(char(1),'拟好',3),('拟好','你',2);",
    );
    device
}

/// 按云同步的路走一遍「下载」：云端快照来自另一台设备，有用户词你好和泥好，不带输入记录（云同步上传时 `include_learning` 为假）。`from_cloud_sync` 为真时就用云同步的 `HostLocal::replace_dictionary` 按键盘发布的本机版本排进队列，标记由它决定；为假时像本地备份恢复那样直接排一份不带标记的请求。再像键盘空闲时那样处理队列（`process`），断言请求已经激活。排队之后、激活之前本机又学到一条整句联想（它不在本机版本里，排队时的版本照样对得上）。
fn download_into(device: &LearningDevice, from_cloud_sync: bool) {
    let state = try_download_into(device, from_cloud_sync).unwrap();
    assert_eq!(state["request"]["status"], "applied", "{state}");
}

fn try_download_into(
    device: &LearningDevice,
    from_cloud_sync: bool,
) -> Result<serde_json::Value, String> {
    use sha2::Digest;
    let cloud_device = LearningDevice::new();
    for (request, word) in [("cloud-nihao", "你好"), ("cloud-nihao-2", "泥好")] {
        msime_engine::host::dictionary_edit(
            &cloud_device.options,
            None,
            Some(&msime_engine::host::DictionaryEntry {
                kind: msime_engine::host::DictionaryKind::Pinyin,
                key: "ni'hao".into(),
                value: word.into(),
                weight: 100,
            }),
            request,
        )
        .unwrap();
    }
    let cloud = cloud_device.export("cloud.ndjson", serde_json::json!({}));
    let text = std::fs::read_to_string(&cloud).unwrap();
    assert!(!text.contains("\"user_inserted\":false"), "{text}");
    assert!(!text.contains("\"deleted\":true"), "{text}");

    let specification = crate::tests::synthetic_desktop_lock(&device.root.path().join("resources"));
    let options = || -> crate::HostOptions { serde_json::from_value(device.host.clone()).unwrap() };
    let queue = super::snapshot_queue(device.root.path().join("queue").to_str().unwrap()).unwrap();
    super::snapshot_queue_state(&queue, options(), false, false).unwrap();
    if from_cloud_sync {
        use crate::cloud_sync::SyncLocal;
        let local = crate::cloud_sync::HostLocal {
            preferences: device.root.path().join("preferences"),
            options: None,
            snapshot_queue: Some(device.root.path().join("queue")),
            inputs: Default::default(),
        };
        local.replace_dictionary(&cloud, "account", 7).unwrap();
    } else {
        let local_version = queue.read().unwrap().local_version.unwrap();
        let sha256 = hex::encode(sha2::Sha256::digest(std::fs::read(&cloud).unwrap()));
        queue
            .enqueue(&cloud, "account", 7, &local_version, &sha256, false)
            .unwrap();
    }
    device.sql(
        "INSERT INTO personal_trigram(earlier,previous,word,count) VALUES(char(1),'拟好','你',2);",
    );

    let staging = device.root.path().join("staging");
    std::fs::create_dir(&staging).unwrap();
    super::snapshot_queue_process_with(
        &queue,
        staging.to_str().unwrap().into(),
        options(),
        Some("account".into()),
        false,
        |_| Ok(specification),
        &[],
    )
}

/// 激活以后本机还在的输入记录和输入习惯，以及丢掉的那些的名字。
fn lost_learning(device: &LearningDevice) -> Vec<&'static str> {
    [
        (
            "内置词拟好学到的权重",
            "SELECT count(*) FROM user_dictionary_operations WHERE value='拟好' AND operation='upsert' AND user_inserted=0 AND weight=200",
        ),
        (
            "内置词妮好的删除记录",
            "SELECT count(*) FROM user_dictionary_operations WHERE value='妮好' AND operation='delete'",
        ),
        (
            "固定位置",
            "SELECT count(*) FROM fixed_candidate_positions WHERE value='拟好' AND position=2",
        ),
        (
            "选词计数",
            "SELECT count(*) FROM candidate_selection_state WHERE value='你好' AND selection_count=7",
        ),
        (
            "置顶",
            "SELECT count(*) FROM pinned_candidates WHERE context_key='ni''hao' AND value='拟好'",
        ),
        (
            "整句联想 bigram",
            "SELECT count(*)=2 FROM personal_bigram WHERE (previous=char(1) AND word='拟好' AND count=3) OR (previous='拟好' AND word='你' AND count=2)",
        ),
        (
            "排队之后学到的整句联想 trigram",
            "SELECT count(*) FROM personal_trigram WHERE earlier=char(1) AND previous='拟好' AND word='你' AND count=2",
        ),
    ]
    .into_iter()
    .filter(|(_, query)| device.number(query).unwrap_or(0) == 0)
    .map(|(name, _)| name)
    .collect()
}

/// 云同步「下载」排的请求带 `keep_local_learning`（排队走的就是 `replace_dictionary`）：整份换上云端快照以后，本机学到的东西都还在，新的一代的工作词库里也按学到的调权和删除改过；用户自己的词以云端为准，本机删过、云端又有的泥好回来了。
#[test]
fn a_cloud_download_activation_keeps_local_learning() {
    let device = downloading_device();
    download_into(&device, true);
    let lost = lost_learning(&device);
    assert!(lost.is_empty(), "整份激活丢掉了本机学到的：{lost:?}");
    for word in ["你好", "泥好"] {
        assert_eq!(
            device.number(&format!("SELECT count(*) FROM user_dictionary_operations WHERE value='{word}' AND user_inserted=1 AND operation='upsert'")),
            Some(1),
            "{word}"
        );
    }
    let dictionary = rusqlite::Connection::open(
        device
            .root
            .path()
            .join("dictionaries")
            .join("msime-pinyin.db"),
    );
    let dictionary = dictionary.unwrap();
    let weight = |word: &str| -> Option<i64> {
        use rusqlite::OptionalExtension;
        dictionary
            .query_row("SELECT weight FROM tbl_2_n WHERE value=?1", [word], |row| {
                row.get(0)
            })
            .optional()
            .unwrap()
    };
    assert_eq!(weight("拟好"), Some(200));
    assert_eq!(weight("妮好"), None);
}

/// 不带 `keep_local_learning` 的请求（本地备份恢复排的）照旧整份换成快照里的那份：备份自己带着输入记录。
#[test]
fn an_activation_without_keep_local_learning_replaces_the_learning() {
    let device = downloading_device();
    download_into(&device, false);
    assert_eq!(lost_learning(&device).len(), 7);
}

/// 用户加的粤语词只在本机日志里，快照格式不收（#10544）：整份换上只有拼音词的快照以后，不论是云同步「应用到本机」（带 `keep_local_learning`）还是本地备份恢复（不带），它们都还在，个人词库照样列得出来。
#[test]
fn a_snapshot_activation_keeps_the_personal_cantonese_words() {
    for from_cloud_sync in [true, false] {
        let device = downloading_device();
        msime_engine::host::dictionary_edit(
            &device.options,
            None,
            Some(&msime_engine::host::DictionaryEntry {
                kind: msime_engine::host::DictionaryKind::Cantonese,
                key: "nei5 hou2".into(),
                value: "你好".into(),
                weight: 100_000,
            }),
            "cantonese-nei-hou",
        )
        .unwrap();
        // 粤语调频学到的权重和选词计数（#10544）。
        device.sql(
            "INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('cantonese','hou','號','upsert',4001,'',0);
             INSERT INTO candidate_selection_state(context_key,entry_key,value,selection_count) VALUES('cantonese:hou','hou','毫',1);",
        );
        download_into(&device, from_cloud_sync);
        assert_eq!(
            device.number("SELECT count(*) FROM user_dictionary_operations WHERE dictionary='cantonese' AND key='nei hou' AND value='你好' AND operation='upsert' AND user_inserted=1 AND weight=100000"),
            Some(1),
            "from_cloud_sync = {from_cloud_sync}"
        );
        // 学到的权重照样带过来，仍不算用户的词；粤语的选词计数不带。
        assert_eq!(
            device.number("SELECT weight FROM user_dictionary_operations WHERE dictionary='cantonese' AND key='hou' AND value='號' AND operation='upsert' AND user_inserted=0"),
            Some(4001),
            "from_cloud_sync = {from_cloud_sync}"
        );
        assert_eq!(
            device.number("SELECT count(*) FROM candidate_selection_state WHERE context_key LIKE 'cantonese:%'"),
            Some(0),
            "from_cloud_sync = {from_cloud_sync}"
        );
        let page = msime_engine::host::dictionary_entries_for_kind(
            &device.options,
            msime_engine::host::DictionaryKind::Cantonese,
            0,
            10,
        )
        .unwrap();
        assert_eq!(
            page.entries
                .iter()
                .map(|entry| (entry.key.as_str(), entry.value.as_str()))
                .collect::<Vec<_>>(),
            [("nei hou", "你好")],
            "from_cloud_sync = {from_cloud_sync}"
        );
        // 快照里的拼音用户词照样换上来了。
        assert_eq!(
            device.number("SELECT count(*) FROM user_dictionary_operations WHERE dictionary='pinyin' AND value='泥好' AND user_inserted=1 AND operation='upsert'"),
            Some(1),
            "from_cloud_sync = {from_cloud_sync}"
        );
    }
}

/// 新世纪五笔的词还不进云同步，云端快照里一条也没有：云同步「下载」整份换上云端快照以后，本机的新世纪个人词和删除记录照样在日志里，新的一代的工作词库也按它们改过。
#[test]
fn a_cloud_download_activation_keeps_the_local_new_century_words() {
    let device = downloading_device();
    for name in ["resources", "dictionaries"] {
        rusqlite::Connection::open(device.root.path().join(name).join("msime-pinyin.db"))
            .unwrap()
            .execute_batch(
                "CREATE TABLE wubixsj(key TEXT,value TEXT,weight INTEGER);
                 INSERT INTO wubixsj VALUES('lll','男',40);",
            )
            .unwrap();
    }
    msime_engine::host::dictionary_edit(
        &device.options,
        None,
        Some(&msime_engine::host::DictionaryEntry {
            kind: msime_engine::host::DictionaryKind::WubiXsj,
            key: "ent".into(),
            value: "力".into(),
            weight: 100,
        }),
        "seed-new-century-word",
    )
    .unwrap();
    device.sql(
        "INSERT INTO user_dictionary_operations(dictionary,key,value,operation,weight,display,user_inserted) VALUES('wubixsj','lll','男','delete',0,'',0);",
    );
    download_into(&device, true);
    assert_eq!(
        device.number("SELECT count(*) FROM user_dictionary_operations WHERE dictionary='wubixsj' AND key='ent' AND value='力' AND operation='upsert' AND user_inserted=1 AND weight=100"),
        Some(1)
    );
    assert_eq!(
        device.number("SELECT count(*) FROM user_dictionary_operations WHERE dictionary='wubixsj' AND value='男' AND operation='delete'"),
        Some(1)
    );
    let lost = lost_learning(&device);
    assert!(lost.is_empty(), "整份激活丢掉了本机学到的：{lost:?}");
    let dictionary = rusqlite::Connection::open(
        device
            .root
            .path()
            .join("dictionaries")
            .join("msime-pinyin.db"),
    )
    .unwrap();
    let count = |word: &str| -> i64 {
        dictionary
            .query_row(
                "SELECT count(*) FROM wubixsj WHERE value=?1",
                [word],
                |row| row.get(0),
            )
            .unwrap()
    };
    assert_eq!(count("力"), 1);
    assert_eq!(count("男"), 0);
}

/// 两份各自合法的状态合并后超限时，不能换入一代连版本都读不出的日志。
#[test]
fn a_cloud_download_over_the_combined_record_limit_keeps_the_active_generation() {
    let device = LearningDevice::with_learning();
    device.sql(
        "DELETE FROM user_dictionary_operations;
         DELETE FROM fixed_candidate_positions;
         DELETE FROM candidate_selection_state;
         WITH RECURSIVE rows(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM rows WHERE n<499999)
         INSERT INTO candidate_selection_state(context_key,entry_key,value,selection_count)
         SELECT printf('%06d',n),'a','x',1 FROM rows;",
    );
    let before = super::version(&device.options).unwrap();
    let result = try_download_into(&device, true);
    assert!(result.is_err(), "超限的新一代不能发布：{result:?}");
    assert_eq!(super::version(&device.options), Ok(before));
    assert_eq!(
        device.number("SELECT count(*) FROM candidate_selection_state"),
        Some(499999)
    );
    assert_eq!(
        device.number("SELECT count(*) FROM user_dictionary_operations"),
        Some(0)
    );
}
