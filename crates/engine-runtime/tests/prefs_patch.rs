//! `prefs::patch::apply_patch` against the file system: the compare-and-swap on the revision, client-core's recursive merge, the rules for keys outside the typing schema, the monotonic markers, newer list values, the unchanged no-op, the written file and its staging, and the exclusive lock. Interleaving with client-core's own writers is `crates/client-core/tests/preferences_patch_interop.rs`; this crate may not depend on client-base, so a writer's lock is taken here with `support::lock`, which flocks the same file the same way.

use msime_engine_runtime::prefs::patch::{apply_patch, PatchError, Patched};
use msime_engine_runtime::prefs::reader::{self, ReadError, DOCUMENT_FILE, LOCK_FILE};
use msime_engine_runtime::prefs::types::InputScheme;
use msime_engine_runtime::support::lock::{self, FileLock};
use serde_json::{json, Value};
use std::path::{Path, PathBuf};
use std::sync::mpsc;
use std::time::Duration;

fn fixture() -> Value {
    let path = Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("../client-core/tests/fixtures/released-preferences/macos-v0.55.0.json");
    serde_json::from_slice(&std::fs::read(&path).unwrap()).unwrap()
}

fn with_document(document: &Value) -> tempfile::TempDir {
    let directory = tempfile::tempdir().unwrap();
    std::fs::write(
        directory.path().join(DOCUMENT_FILE),
        serde_json::to_vec_pretty(document).unwrap(),
    )
    .unwrap();
    directory
}

fn stored(directory: &Path) -> Value {
    serde_json::from_slice(&std::fs::read(directory.join(DOCUMENT_FILE)).unwrap()).unwrap()
}

fn entries(directory: &Path) -> Vec<String> {
    let mut names: Vec<String> = std::fs::read_dir(directory)
        .unwrap()
        .map(|entry| entry.unwrap().file_name().into_string().unwrap())
        .collect();
    names.sort();
    names
}

fn rejected(directory: &Path, revision: u64, patch: Value) -> String {
    let before = std::fs::read(directory.join(DOCUMENT_FILE)).unwrap();
    let error = apply_patch(directory, revision, &patch).unwrap_err();
    assert_eq!(
        std::fs::read(directory.join(DOCUMENT_FILE)).unwrap(),
        before,
        "{patch}"
    );
    match error {
        PatchError::InvalidPatch(reason) => reason,
        other => panic!("{patch}: {other:?}"),
    }
}

#[test]
fn a_typing_change_writes_the_next_revision_and_keeps_everything_else() {
    let mut document = fixture();
    document["preferences"]["a_newer_versions_key"] = json!({"nested": [1, 2]});
    let directory = with_document(&document);
    let patched = apply_patch(
        directory.path(),
        1,
        &json!({"scheme": "wubi", "mixed_input": {"minimum_prefix": 3}}),
    )
    .unwrap();
    assert_eq!(
        patched,
        Patched {
            revision: 2,
            written: true
        }
    );
    let mut expected = document.clone();
    expected["revision"] = json!(2);
    expected["preferences"]["scheme"] = json!("wubi");
    expected["preferences"]["mixed_input"]["minimum_prefix"] = json!(3);
    assert_eq!(stored(directory.path()), expected);
    let bytes = std::fs::read_to_string(directory.path().join(DOCUMENT_FILE)).unwrap();
    assert!(bytes.starts_with("{\n  \"format_version\": 1,\n  \"revision\": 2,\n"));
    let read = reader::read(directory.path(), None).unwrap();
    assert_eq!(read.typing.scheme, InputScheme::Wubi);
    assert_eq!(read.typing.mixed_input.minimum_prefix, 3);
    assert_eq!(read.document.revision, 2);
    // Nothing of the staging is left behind.
    assert_eq!(entries(directory.path()), [DOCUMENT_FILE, LOCK_FILE]);
}

#[cfg(unix)]
#[test]
fn the_written_document_is_owner_only() {
    use std::os::unix::fs::PermissionsExt;

    let directory = with_document(&fixture());
    apply_patch(directory.path(), 1, &json!({"learning": false})).unwrap();
    let mode = std::fs::metadata(directory.path().join(DOCUMENT_FILE))
        .unwrap()
        .permissions()
        .mode();
    assert_eq!(mode & 0o777, 0o600);
}

#[test]
fn a_stale_revision_writes_nothing() {
    let directory = with_document(&fixture());
    let before = std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap();
    assert!(matches!(
        apply_patch(directory.path(), 0, &json!({"learning": false})),
        Err(PatchError::Stale)
    ));
    assert!(matches!(
        apply_patch(directory.path(), 2, &json!({"learning": false})),
        Err(PatchError::Stale)
    ));
    assert_eq!(
        std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap(),
        before
    );
}

#[test]
fn an_unchanged_result_keeps_the_revision_and_the_bytes() {
    let directory = with_document(&fixture());
    let before = std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap();
    for patch in [
        json!({}),
        json!({"learning": true}),
        json!({"mixed_input": {"minimum_prefix": 5}}),
        json!({"not_stored": null}),
    ] {
        assert_eq!(
            apply_patch(directory.path(), 1, &patch).unwrap(),
            Patched {
                revision: 1,
                written: false
            },
            "{patch}"
        );
    }
    assert_eq!(
        std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap(),
        before
    );
}

#[test]
fn a_missing_document_is_not_created() {
    let directory = tempfile::tempdir().unwrap();
    assert!(matches!(
        apply_patch(directory.path(), 0, &json!({"learning": false})),
        Err(PatchError::Missing)
    ));
    assert!(!directory.path().join(DOCUMENT_FILE).exists());
    let absent = directory.path().join("absent");
    assert!(matches!(
        apply_patch(&absent, 0, &json!({"learning": false})),
        Err(PatchError::Missing)
    ));
    assert!(!absent.exists());
}

#[test]
fn the_envelope_is_not_patchable_and_must_be_strict() {
    let directory = with_document(&fixture());
    for patch in [
        json!({"format_version": 2}),
        json!({"revision": 9}),
        json!({"usage_reporting_consent": {"epoch": 1}}),
        json!([1]),
        json!("scheme"),
    ] {
        rejected(directory.path(), 1, patch);
    }
    let mut unknown = fixture();
    unknown["extra"] = json!(1);
    let directory = with_document(&unknown);
    assert!(matches!(
        apply_patch(directory.path(), 1, &json!({"learning": false})),
        Err(PatchError::Unreadable(ReadError::Json(_)))
    ));
    let mut newer = fixture();
    newer["format_version"] = json!(2);
    let directory = with_document(&newer);
    assert!(matches!(
        apply_patch(directory.path(), 1, &json!({"learning": false})),
        Err(PatchError::Unreadable(ReadError::UnsupportedFormat))
    ));
}

#[test]
fn typing_keys_are_checked_by_the_reader() {
    let directory = with_document(&fixture());
    for (patch, field) in [
        (
            json!({"candidate_page_size": 0}),
            Some("candidate_page_size"),
        ),
        (json!({"candidate_page_size": "6"}), None),
        (json!({"scheme": null}), None),
        (json!({"scheme": "no-such-scheme"}), None),
        (
            json!({"mixed_input": {"minimum_prefix": 9}}),
            Some("mixed_input"),
        ),
        (
            json!({"touch_keyboard_schemes": {"enabled": []}}),
            Some("touch_keyboard_schemes"),
        ),
    ] {
        let before = std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap();
        match apply_patch(directory.path(), 1, &patch) {
            Err(PatchError::Invalid(ReadError::InvalidField(found))) => {
                assert_eq!(Some(found), field, "{patch}")
            }
            Err(PatchError::Invalid(ReadError::Json(_))) => assert_eq!(field, None, "{patch}"),
            other => panic!("{patch}: {other:?}"),
        }
        assert_eq!(
            std::fs::read(directory.path().join(DOCUMENT_FILE)).unwrap(),
            before
        );
        assert_eq!(entries(directory.path()), [DOCUMENT_FILE, LOCK_FILE]);
    }
    // A typing key with a serde default may be removed, and one missing from the document may be added.
    apply_patch(
        directory.path(),
        1,
        &json!({"wubi_code_hint": null, "chinese_english_spacing": true}),
    )
    .unwrap();
    let preferences = &stored(directory.path())["preferences"];
    assert!(preferences.get("wubi_code_hint").is_none());
    assert_eq!(preferences["chinese_english_spacing"], json!(true));
}

#[test]
fn other_keys_keep_the_shape_they_have_on_disk() {
    let directory = with_document(&fixture());
    for patch in [
        // Not on disk: no shape to keep.
        json!({"touch_number_row": true}),
        json!({"preferences": {"scheme": "wubi"}}),
        // Removed.
        json!({"candidate_font_size": null}),
        json!({"voice_input": {"asr_provider": null}}),
        // A different JSON type.
        json!({"candidate_font_size": "18"}),
        json!({"candidate_font_size": 18.5}),
        json!({"candidate_font_size": -1}),
        json!({"keybindings": []}),
        json!({"candidate_fallback_fonts": [1]}),
        json!({"word_character": {"enabled": "yes"}}),
        json!({"word_character": {"surplus": true}}),
        // Opaque typing keys follow the same rule.
        json!({"floating_toolbar": {"auto_hide": 1}}),
        json!({"plugins": {"enabled": true}}),
    ] {
        rejected(directory.path(), 1, patch);
    }
    let patched = apply_patch(
        directory.path(),
        1,
        &json!({
            "candidate_font_size": 20,
            "candidate_fallback_fonts": ["PingFang SC"],
            "word_character": {"enabled": true},
            "floating_toolbar": {"auto_hide": true},
        }),
    )
    .unwrap();
    assert_eq!(patched.revision, 2);
    let preferences = &stored(directory.path())["preferences"];
    assert_eq!(preferences["candidate_font_size"], json!(20));
    assert_eq!(
        preferences["candidate_fallback_fonts"],
        json!(["PingFang SC"])
    );
    assert_eq!(preferences["word_character"]["enabled"], json!(true));
    assert_eq!(preferences["floating_toolbar"]["auto_hide"], json!(true));
}

#[test]
fn monotonic_markers_cannot_be_cleared() {
    let mut document = fixture();
    document["preferences"]["fuzzy_pinyin"]["seeded"] = json!(true);
    let directory = with_document(&document);
    for patch in [
        json!({"smart_punctuation_migrated": false}),
        json!({"smart_punctuation_migrated": null}),
        json!({"fuzzy_pinyin": {"seeded": false}}),
        json!({"fuzzy_pinyin": {"seeded": null}}),
    ] {
        rejected(directory.path(), 1, patch);
    }
    // Turning fuzzy pinyin on for the first time must say the rules are chosen.
    let directory = with_document(&fixture());
    rejected(
        directory.path(),
        1,
        json!({"fuzzy_pinyin": {"enabled": true, "rules": ["z-zh"]}}),
    );
    apply_patch(
        directory.path(),
        1,
        &json!({"fuzzy_pinyin": {"enabled": true, "rules": ["z-zh"], "seeded": true}}),
    )
    .unwrap();
    // Once seeded, turning it off and on again is free.
    apply_patch(
        directory.path(),
        2,
        &json!({"fuzzy_pinyin": {"enabled": false}}),
    )
    .unwrap();
    apply_patch(
        directory.path(),
        3,
        &json!({"fuzzy_pinyin": {"enabled": true}}),
    )
    .unwrap();
}

#[test]
fn keys_of_a_pending_read_migration_wait_for_it() {
    // The released macOS document predates the translation and keyboard reranker markers.
    let directory = with_document(&fixture());
    for patch in [
        json!({"sentence_association": {"neural_keyboard": false}}),
        json!({"translation_ai": true}),
        json!({"tencent_tmt": {"enabled": false}}),
        json!({"ai_assistant": {"enabled": false}}),
    ] {
        rejected(directory.path(), 1, patch);
    }
    let mut document = fixture();
    document["preferences"]["translation_ai_migrated"] = json!(true);
    document["preferences"]["keyboard_reranker_migrated"] = json!(true);
    let directory = with_document(&document);
    rejected(
        directory.path(),
        1,
        json!({"keyboard_reranker_migrated": false}),
    );
    apply_patch(
        directory.path(),
        1,
        &json!({"sentence_association": {"neural_keyboard": false}, "translation_ai": true}),
    )
    .unwrap();
    let read = reader::read(directory.path(), None).unwrap();
    assert!(!read.typing.sentence_association.neural_keyboard);
    assert!(read.typing.translation_ai);
}

#[test]
fn newer_list_values_follow_client_core() {
    let directory = with_document(&fixture());
    for patch in [
        json!({"touch_keyboard_schemes": {"enabled": ["quanpin", "a_future_scheme"]}}),
        json!({"touch_keyboard_schemes": {"selected": "a_future_scheme"}}),
        json!({"fuzzy_pinyin": {"rules": ["z-zh", "a-future-rule"]}}),
    ] {
        rejected(directory.path(), 1, patch);
    }
    // Values a newer version wrote stay while the patch leaves the list alone, and go when it replaces the list.
    let mut document = fixture();
    document["preferences"]["touch_keyboard_schemes"]["enabled"] =
        json!(["quanpin", "a_future_scheme"]);
    let directory = with_document(&document);
    apply_patch(directory.path(), 1, &json!({"learning": false})).unwrap();
    assert_eq!(
        stored(directory.path())["preferences"]["touch_keyboard_schemes"]["enabled"],
        json!(["quanpin", "a_future_scheme"])
    );
    apply_patch(
        directory.path(),
        2,
        &json!({"touch_keyboard_schemes": {"enabled": ["quanpin", "wubi"]}}),
    )
    .unwrap();
    assert_eq!(
        stored(directory.path())["preferences"]["touch_keyboard_schemes"]["enabled"],
        json!(["quanpin", "wubi"])
    );
}

#[test]
fn changing_usage_reporting_drops_the_stored_consent() {
    let mut document = fixture();
    document["preferences"]["usage_reporting_consent"] = json!({"synthetic": "consent"});
    let directory = with_document(&document);
    apply_patch(directory.path(), 1, &json!({"learning": false})).unwrap();
    assert_eq!(
        stored(directory.path())["preferences"]["usage_reporting_consent"],
        json!({"synthetic": "consent"})
    );
    apply_patch(directory.path(), 2, &json!({"usage_reporting": false})).unwrap();
    assert!(stored(directory.path())["preferences"]
        .get("usage_reporting_consent")
        .is_none());
}

#[test]
fn abandoned_staging_directories_are_swept() {
    let directory = with_document(&fixture());
    let fresh = directory.path().join(".tmp-msime-preferences-patch-1-0");
    let old = directory.path().join(".tmp-msime-preferences-patch-1-1");
    for staging in [&fresh, &old] {
        std::fs::create_dir(staging).unwrap();
        std::fs::write(staging.join(DOCUMENT_FILE), b"{}").unwrap();
    }
    let day_ago = std::time::SystemTime::now() - Duration::from_secs(2 * 24 * 60 * 60);
    std::fs::File::open(&old)
        .unwrap()
        .set_modified(day_ago)
        .unwrap();
    apply_patch(directory.path(), 1, &json!({"learning": false})).unwrap();
    assert!(fresh.exists());
    assert!(!old.exists());
}

#[cfg(unix)]
#[test]
fn symlinks_are_refused() {
    use std::os::unix::fs::symlink;

    let outside = with_document(&fixture());
    let links = tempfile::tempdir().unwrap();
    let linked: PathBuf = links.path().join("linked");
    symlink(outside.path(), &linked).unwrap();
    assert!(matches!(
        apply_patch(&linked, 1, &json!({"learning": false})),
        Err(PatchError::Io(_))
    ));
    let root = tempfile::tempdir().unwrap();
    symlink(
        outside.path().join(DOCUMENT_FILE),
        root.path().join(DOCUMENT_FILE),
    )
    .unwrap();
    assert!(apply_patch(root.path(), 1, &json!({"learning": false})).is_err());
    assert_eq!(stored(outside.path())["revision"], json!(1));
}

#[test]
fn a_held_writer_lock_blocks_the_patch() {
    let directory = with_document(&fixture());
    let held =
        FileLock::exclusive(lock::open_lock_file(&directory.path().join(LOCK_FILE)).unwrap())
            .unwrap();
    let (sender, receiver) = mpsc::channel();
    let path = directory.path().to_path_buf();
    let patcher = std::thread::spawn(move || {
        sender
            .send(
                apply_patch(&path, 1, &json!({"learning": false})).map(|patched| patched.revision),
            )
            .unwrap();
    });
    assert!(receiver.recv_timeout(Duration::from_millis(300)).is_err());
    drop(held);
    assert_eq!(
        receiver
            .recv_timeout(Duration::from_secs(10))
            .unwrap()
            .unwrap(),
        2
    );
    patcher.join().unwrap();
}
