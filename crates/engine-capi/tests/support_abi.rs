// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

//! ABI 1.2 G7 through the C entry points: `msime_engine_preferences_read` and `_preferences_patch` on the six released preference documents, two threads patching the same document, a read-only directory, a stale revision, the quiesce lease and `msime_engine_typing_fields`. The merge and lock rules themselves are tested in `crates/engine-runtime/tests/prefs_patch.rs`; this file checks the boundary (pointers, status codes, the returned JSON) and that the wrapper keeps those rules.

// The test drives the library through its `extern "C"` functions, whose pointer arguments are the contract under test; the exemption is scoped to this test crate, like the crate's own `#![allow(unsafe_code)]`.
#![allow(unsafe_code)]

use msime_engine_capi::{
    msime_engine_last_error, msime_engine_preferences_patch, msime_engine_preferences_read,
    msime_engine_quiesce_state, msime_engine_string_free, msime_engine_typing_fields,
    MSIME_ENGINE_FAILED, MSIME_ENGINE_INVALID_ARGUMENT, MSIME_ENGINE_NULL, MSIME_ENGINE_OK,
    MSIME_ENGINE_STALE, MSIME_ENGINE_STORAGE,
};
use serde_json::{json, Value};
use std::ffi::{c_char, CStr};
use std::path::{Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

const DOCUMENT_FILE: &str = "preferences.json";
const LOCK_FILE: &str = "preferences.lock";
const RELEASED: [&str; 6] = [
    "android-v0.6.0",
    "harmony-v0.3.0-beta",
    "ios-v0.52.0",
    "linux-v0.14.0",
    "macos-v0.55.0",
    "windows7-v0.3.0",
];

fn repository() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../..")
}

fn released(name: &str) -> Vec<u8> {
    let path = repository()
        .join("crates/client-core/tests/fixtures/released-preferences")
        .join(format!("{name}.json"));
    std::fs::read(&path).unwrap_or_else(|error| panic!("{}: {error}", path.display()))
}

fn with_document(bytes: &[u8]) -> tempfile::TempDir {
    let directory = tempfile::tempdir().unwrap();
    std::fs::write(directory.path().join(DOCUMENT_FILE), bytes).unwrap();
    directory
}

fn last_error() -> String {
    // SAFETY: the library returns a NUL-terminated string valid until this thread's next call.
    unsafe { CStr::from_ptr(msime_engine_last_error()) }
        .to_str()
        .unwrap()
        .to_owned()
}

fn take_string(text: *mut c_char) -> String {
    assert!(!text.is_null());
    // SAFETY: a string the library handed over, freed exactly once below.
    let owned = unsafe { CStr::from_ptr(text) }.to_str().unwrap().to_owned();
    // SAFETY: allocated by the library, not used afterwards.
    unsafe { msime_engine_string_free(text) };
    owned
}

fn path_bytes(directory: &Path) -> &str {
    directory.to_str().unwrap()
}

/// `msime_engine_preferences_read` on `directory`: the status and, on success, the document.
fn try_read(directory: &str) -> Result<Value, (i32, String)> {
    let mut out: *mut c_char = std::ptr::null_mut();
    // SAFETY: `directory` is a live buffer of its length; `out` is writable.
    let status = unsafe {
        msime_engine_preferences_read(directory.as_ptr().cast(), directory.len(), &mut out)
    };
    if status != MSIME_ENGINE_OK {
        assert!(out.is_null());
        return Err((status, last_error()));
    }
    Ok(serde_json::from_str(&take_string(out)).unwrap())
}

fn read(directory: &Path) -> Value {
    try_read(path_bytes(directory))
        .unwrap_or_else(|(status, message)| panic!("{status}: {message}"))
}

/// `msime_engine_preferences_patch` on `directory`: the new revision, or the status and the message. `*new_revision` must stay untouched on failure.
fn patch(directory: &Path, patch: &str, expected_revision: u64) -> Result<u64, (i32, String)> {
    let directory = path_bytes(directory);
    let mut revision = u64::MAX;
    // SAFETY: both buffers are live for their lengths; `revision` is writable.
    let status = unsafe {
        msime_engine_preferences_patch(
            directory.as_ptr().cast(),
            directory.len(),
            patch.as_ptr().cast(),
            patch.len(),
            expected_revision,
            &mut revision,
        )
    };
    if status == MSIME_ENGINE_OK {
        Ok(revision)
    } else {
        assert_eq!(revision, u64::MAX, "a failed patch writes no revision");
        Err((status, last_error()))
    }
}

fn quiesced(directory: &str) -> Result<i32, i32> {
    let mut state = -1;
    // SAFETY: `directory` is a live buffer of its length; `state` is writable.
    let status = unsafe {
        msime_engine_quiesce_state(directory.as_ptr().cast(), directory.len(), &mut state)
    };
    if status == MSIME_ENGINE_OK {
        Ok(state)
    } else {
        Err(status)
    }
}

fn now_ms() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_millis() as i64
}

#[test]
fn released_documents_read_verbatim_and_a_patch_changes_only_its_key() {
    for name in RELEASED {
        let bytes = released(name);
        let stored: Value = serde_json::from_slice(&bytes).unwrap();
        let directory = with_document(&bytes);

        let document = read(directory.path());
        let keys: Vec<&str> = document
            .as_object()
            .unwrap()
            .keys()
            .map(String::as_str)
            .collect();
        assert_eq!(keys.len(), 4, "{name}: {keys:?}");
        assert_eq!(document["format_version"], json!(1), "{name}");
        assert_eq!(document["revision"], stored["revision"], "{name}");
        assert_eq!(document["preferences"], stored["preferences"], "{name}");
        assert_eq!(document["typing"]["learning"], json!(true), "{name}");
        assert_eq!(
            document["typing"]["scheme"], stored["preferences"]["scheme"],
            "{name}"
        );

        let revision = stored["revision"].as_u64().unwrap();
        assert_eq!(
            patch(directory.path(), r#"{"learning": false}"#, revision),
            Ok(revision + 1),
            "{name}"
        );
        let patched = read(directory.path());
        let mut expected = stored["preferences"].clone();
        expected["learning"] = json!(false);
        assert_eq!(patched["preferences"], expected, "{name}");
        assert_eq!(patched["revision"], json!(revision + 1), "{name}");
        assert_eq!(patched["typing"]["learning"], json!(false), "{name}");
        // The document on disk is the same envelope the read returned.
        let on_disk: Value =
            serde_json::from_slice(&std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap())
                .unwrap();
        assert_eq!(
            on_disk,
            json!({"format_version": 1, "revision": revision + 1, "preferences": expected}),
            "{name}"
        );
    }
}

#[test]
fn an_unchanged_patch_keeps_the_revision_and_the_bytes() {
    let directory = with_document(&released("macos-v0.55.0"));
    let before = std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap();
    assert_eq!(patch(directory.path(), r#"{"learning": true}"#, 1), Ok(1));
    assert_eq!(patch(directory.path(), "{}", 1), Ok(1));
    assert_eq!(
        std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap(),
        before
    );
}

#[test]
fn concurrent_patches_from_two_threads_lose_nothing() {
    const ROUNDS: u64 = 25;
    let directory = with_document(&released("linux-v0.14.0"));
    let start = read(directory.path());
    let keys = ["clipboard_history_limit", "candidate_font_size"];
    let initial: Vec<u64> = keys
        .iter()
        .map(|key| start["preferences"][key].as_u64().unwrap())
        .collect();
    std::thread::scope(|scope| {
        for key in keys {
            let directory = directory.path();
            scope.spawn(move || {
                let mut written = 0;
                let mut stale = 0;
                while written < ROUNDS {
                    let document = read(directory);
                    let revision = document["revision"].as_u64().unwrap();
                    let value = document["preferences"][key].as_u64().unwrap();
                    let change = json!({ key: value + 1 }).to_string();
                    match patch(directory, &change, revision) {
                        Ok(next) => {
                            assert!(next > revision);
                            written += 1;
                        }
                        Err((MSIME_ENGINE_STALE, _)) => stale += 1,
                        Err(other) => panic!("{key}: {other:?}"),
                    }
                    assert!(stale < 10_000, "{key} never got a turn");
                }
            });
        }
    });
    let end = read(directory.path());
    for (key, initial) in keys.iter().zip(&initial) {
        assert_eq!(end["preferences"][key], json!(initial + ROUNDS), "{key}");
    }
    assert_eq!(
        end["revision"],
        json!(start["revision"].as_u64().unwrap() + 2 * ROUNDS)
    );
    // Everything else is untouched.
    let mut expected = start["preferences"].clone();
    for (key, initial) in keys.iter().zip(&initial) {
        expected[key] = json!(initial + ROUNDS);
    }
    assert_eq!(end["preferences"], expected);
}

#[test]
fn a_stale_revision_writes_nothing() {
    let directory = with_document(&released("macos-v0.55.0"));
    let before = std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap();
    for revision in [0, 2, u64::MAX] {
        let (status, message) =
            patch(directory.path(), r#"{"learning": false}"#, revision).unwrap_err();
        assert_eq!(status, MSIME_ENGINE_STALE, "{revision}");
        assert!(!message.is_empty());
    }
    assert_eq!(
        std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap(),
        before
    );
    // A successful call clears the message.
    read(directory.path());
    assert_eq!(last_error(), "");
}

#[cfg(unix)]
#[test]
fn a_read_only_directory_reads_without_the_lock_and_refuses_a_patch() {
    use std::os::unix::fs::PermissionsExt;

    let bytes = released("ios-v0.52.0");
    let stored: Value = serde_json::from_slice(&bytes).unwrap();
    let directory = with_document(&bytes);
    let set_mode = |mode| {
        std::fs::set_permissions(directory.path(), std::fs::Permissions::from_mode(mode)).unwrap()
    };
    set_mode(0o555);
    assert!(
        std::fs::File::create(directory.path().join("probe")).is_err(),
        "the test needs a user that the directory mode applies to"
    );
    let document = read(directory.path());
    assert_eq!(document["preferences"], stored["preferences"]);
    assert_eq!(document["revision"], stored["revision"]);
    let (status, _) = patch(directory.path(), r#"{"learning": false}"#, 1).unwrap_err();
    assert_eq!(status, MSIME_ENGINE_STORAGE);
    set_mode(0o700);
    assert!(!directory.path().join(LOCK_FILE).exists());
    assert_eq!(
        std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap(),
        bytes
    );
}

#[test]
fn a_missing_document_reads_as_the_factory_envelope_and_cannot_be_patched() {
    let directory = tempfile::tempdir().unwrap();
    let document = read(directory.path());
    assert_eq!(document["format_version"], json!(1));
    assert_eq!(document["revision"], json!(0));
    assert_eq!(document["preferences"], json!({}));
    assert!(document["typing"].is_object());
    let (status, _) = patch(directory.path(), r#"{"learning": false}"#, 0).unwrap_err();
    assert_eq!(status, MSIME_ENGINE_FAILED);
    assert!(!directory.path().join(DOCUMENT_FILE).exists());
}

#[test]
fn invalid_patches_are_invalid_arguments() {
    let directory = with_document(&released("macos-v0.55.0"));
    let before = std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap();
    for change in [
        "not json",
        "[1]",
        r#"{"revision": 3}"#,
        r#"{"usage_reporting_consent": null}"#,
        r#"{"candidate_font_size": "large"}"#,
        r#"{"a_key_nobody_stored": 1}"#,
        r#"{"scheme": "no_such_scheme"}"#,
    ] {
        let (status, message) = patch(directory.path(), change, 1).unwrap_err();
        assert_eq!(status, MSIME_ENGINE_INVALID_ARGUMENT, "{change}: {message}");
    }
    assert_eq!(
        std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap(),
        before
    );
}

#[test]
fn a_corrupt_document_fails_to_read_and_to_patch() {
    let directory = with_document(b"{\"format_version\": 1, \"revision\": 1, \"preferences\": ");
    let (status, _) = try_read(path_bytes(directory.path())).unwrap_err();
    assert_eq!(status, MSIME_ENGINE_FAILED);
    let (status, _) = patch(directory.path(), "{}", 1).unwrap_err();
    assert_eq!(status, MSIME_ENGINE_FAILED);
}

#[test]
fn null_pointers_and_relative_directories_are_rejected() {
    let directory = with_document(&released("macos-v0.55.0"));
    let path = path_bytes(directory.path());
    let mut out: *mut c_char = std::ptr::null_mut();
    let mut revision = 0u64;
    let mut state = 0i32;
    // SAFETY: every non-NULL pointer is a live buffer of its length or a writable output.
    unsafe {
        assert_eq!(
            msime_engine_preferences_read(std::ptr::null(), 0, &mut out),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_preferences_read(path.as_ptr().cast(), path.len(), std::ptr::null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_preferences_patch(
                std::ptr::null(),
                0,
                "{}".as_ptr().cast(),
                2,
                1,
                &mut revision
            ),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_preferences_patch(
                path.as_ptr().cast(),
                path.len(),
                std::ptr::null(),
                0,
                1,
                &mut revision
            ),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_preferences_patch(
                path.as_ptr().cast(),
                path.len(),
                "{}".as_ptr().cast(),
                2,
                1,
                std::ptr::null_mut()
            ),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_quiesce_state(std::ptr::null(), 0, &mut state),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_quiesce_state(path.as_ptr().cast(), path.len(), std::ptr::null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_typing_fields(std::ptr::null_mut()),
            MSIME_ENGINE_NULL
        );
    }
    assert!(out.is_null());
    for relative in ["", "relative/dir"] {
        assert_eq!(
            try_read(relative).unwrap_err().0,
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(
            patch(Path::new(relative), "{}", 1).unwrap_err().0,
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(quiesced(relative), Err(MSIME_ENGINE_INVALID_ARGUMENT));
    }
    let invalid_utf8 = [0xff_u8, 0xfe];
    // SAFETY: a live two-byte buffer; `out` is writable.
    let status = unsafe {
        msime_engine_preferences_read(invalid_utf8.as_ptr().cast(), invalid_utf8.len(), &mut out)
    };
    assert_eq!(status, MSIME_ENGINE_INVALID_ARGUMENT);
}

#[test]
fn the_quiesce_state_follows_the_lease() {
    let directory = tempfile::tempdir().unwrap();
    let path = path_bytes(directory.path());
    let lease = directory.path().join(".msime-dictionary-quiesce");
    assert_eq!(quiesced(path), Ok(0));
    std::fs::write(&lease, format!("{}\nsettings\n", now_ms() + 10_000)).unwrap();
    assert_eq!(quiesced(path), Ok(1));
    std::fs::write(&lease, format!("{}\n", now_ms() - 1)).unwrap();
    assert_eq!(quiesced(path), Ok(0));
    // Too far ahead to be a real lease.
    std::fs::write(&lease, format!("{}\n", now_ms() + 3_600_000)).unwrap();
    assert_eq!(quiesced(path), Ok(0));
    std::fs::write(&lease, "soon\n").unwrap();
    assert_eq!(quiesced(path), Ok(0));
}

#[test]
fn typing_fields_are_the_contract_file() {
    let mut out: *mut c_char = std::ptr::null_mut();
    // SAFETY: `out` is writable.
    assert_eq!(
        unsafe { msime_engine_typing_fields(&mut out) },
        MSIME_ENGINE_OK
    );
    let fields = take_string(out);
    let contract = std::fs::read_to_string(
        repository().join("shared/contracts/preferences/typing-fields.json"),
    )
    .unwrap();
    assert_eq!(fields, contract);
    let document: Value = serde_json::from_str(&fields).unwrap();
    let mut keys: Vec<&str> = document
        .as_object()
        .unwrap()
        .keys()
        .map(String::as_str)
        .collect();
    keys.sort_unstable();
    assert_eq!(keys, ["fields", "version"]);
    assert!(document["version"].as_u64().unwrap() >= 1);
    assert!(!document["fields"].as_array().unwrap().is_empty());
}
