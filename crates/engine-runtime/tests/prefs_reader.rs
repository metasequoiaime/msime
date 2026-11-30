//! `prefs::reader` against the file system: the shared lock on `preferences.lock`, the lock-less read of a read-only directory, the size and symlink limits and how the edition is chosen. The comparison with client-core's own load is `crates/client-core/tests/prefs_reader_parity.rs`; this crate may not depend on client-base, so the writer's lock is taken here with `support::lock`, which flocks the same file the same way.

use msime_engine_runtime::platform::compiled_platform;
use msime_engine_runtime::prefs::edition::EditionTyping;
use msime_engine_runtime::prefs::reader::{self, ReadError, LOCK_FILE, MAX_DOCUMENT_BYTES};
use msime_engine_runtime::prefs::types::{InputScheme, TouchKeyboardSchemePreferences};
use msime_engine_runtime::prefs::typing::TypingPreferences;
use msime_engine_runtime::support::lock::{self, FileLock};
use serde_json::{json, Value};
use std::path::Path;
use std::sync::mpsc;
use std::time::Duration;

fn document(revision: u64) -> Value {
    json!({
        "format_version": 1,
        "revision": revision,
        "preferences": {
            "scheme": "wubi",
            "candidate_page_size": 7,
            "learning": true,
            "chinese_punctuation": false,
            "smart_punctuation_migrated": true,
            "translation_ai_migrated": true,
            "keyboard_reranker_migrated": true,
        }
    })
}

fn write_document(directory: &Path, value: &Value) {
    std::fs::write(
        directory.join(reader::DOCUMENT_FILE),
        serde_json::to_vec(value).unwrap(),
    )
    .unwrap();
}

fn entries(directory: &Path) -> Vec<String> {
    let mut names: Vec<String> = std::fs::read_dir(directory)
        .unwrap()
        .map(|entry| entry.unwrap().file_name().into_string().unwrap())
        .collect();
    names.sort();
    names
}

#[test]
fn a_document_is_read_with_its_envelope() {
    let directory = tempfile::tempdir().unwrap();
    write_document(directory.path(), &document(3));
    let read = reader::read(directory.path(), None).unwrap();
    assert_eq!(read.typing.scheme, InputScheme::Wubi);
    assert_eq!(read.typing.candidate_page_size, 7);
    assert!(!read.typing.chinese_punctuation);
    assert_eq!(read.document.format_version, 1);
    assert_eq!(read.document.revision, 3);
    assert_eq!(
        Value::Object(read.document.preferences),
        document(3)["preferences"]
    );
    assert_eq!(
        entries(directory.path()),
        [reader::DOCUMENT_FILE, LOCK_FILE]
    );
}

#[test]
fn a_writer_holding_the_lock_blocks_the_read_until_it_lets_go() {
    let directory = tempfile::tempdir().unwrap();
    write_document(directory.path(), &document(1));
    let writer =
        FileLock::exclusive(lock::open_lock_file(&directory.path().join(LOCK_FILE)).unwrap())
            .unwrap();
    let (sender, receiver) = mpsc::channel();
    let path = directory.path().to_path_buf();
    let reading = std::thread::spawn(move || {
        sender
            .send(reader::read(&path, None).map(|read| read.document.revision))
            .unwrap();
    });
    assert!(
        receiver.recv_timeout(Duration::from_millis(300)).is_err(),
        "the read finished while a writer held the lock"
    );
    write_document(directory.path(), &document(2));
    drop(writer);
    let revision = receiver
        .recv_timeout(Duration::from_secs(10))
        .expect("the read finishes once the writer lets go")
        .unwrap();
    assert_eq!(revision, 2);
    reading.join().unwrap();
}

#[test]
fn readers_share_the_lock_and_keep_a_writer_out() {
    let directory = tempfile::tempdir().unwrap();
    write_document(directory.path(), &document(1));
    let path = directory.path().join(LOCK_FILE);
    let other_reader = FileLock::try_shared(lock::open_lock_file(&path).unwrap())
        .unwrap()
        .unwrap();
    assert_eq!(
        reader::read(directory.path(), None)
            .unwrap()
            .document
            .revision,
        1
    );
    assert!(
        FileLock::try_exclusive(lock::open_lock_file(&path).unwrap())
            .unwrap()
            .is_none()
    );
    drop(other_reader);
    assert!(
        FileLock::try_exclusive(lock::open_lock_file(&path).unwrap())
            .unwrap()
            .is_some()
    );
}

#[cfg(unix)]
#[test]
fn a_read_only_directory_is_read_without_creating_or_locking_anything() {
    use std::os::unix::fs::PermissionsExt;

    let root = tempfile::tempdir().unwrap();
    let with_document = root.path().join("with-document");
    let empty = root.path().join("empty");
    std::fs::create_dir(&with_document).unwrap();
    std::fs::create_dir(&empty).unwrap();
    write_document(&with_document, &document(4));
    for directory in [&with_document, &empty] {
        std::fs::set_permissions(directory, std::fs::Permissions::from_mode(0o555)).unwrap();
    }

    let read = reader::read(&with_document, None).unwrap();
    assert_eq!(read.document.revision, 4);
    assert_eq!(read.typing.scheme, InputScheme::Wubi);
    let missing = reader::read(&empty, None).unwrap();
    assert_eq!(missing.document.revision, 0);
    assert_eq!(
        missing.typing,
        TypingPreferences::defaults(EditionTyping::full(), compiled_platform())
    );
    assert_eq!(entries(&with_document), [reader::DOCUMENT_FILE]);
    assert!(entries(&empty).is_empty());

    // The directory is remembered as lock-less for the rest of the process: once it is writable again, reading it still creates nothing.
    std::fs::set_permissions(&with_document, std::fs::Permissions::from_mode(0o755)).unwrap();
    assert_eq!(
        reader::read(&with_document, None)
            .unwrap()
            .document
            .revision,
        4
    );
    assert_eq!(entries(&with_document), [reader::DOCUMENT_FILE]);
    std::fs::set_permissions(&empty, std::fs::Permissions::from_mode(0o755)).unwrap();
}

#[test]
fn a_missing_directory_is_not_created() {
    let root = tempfile::tempdir().unwrap();
    let directory = root.path().join("not-yet");
    let read = reader::read(&directory, Some("pinyin")).unwrap();
    assert_eq!(
        read.typing,
        TypingPreferences::defaults(EditionTyping::by_id("pinyin").unwrap(), compiled_platform())
    );
    assert!(!directory.exists());
}

#[test]
fn the_document_is_bounded() {
    let directory = tempfile::tempdir().unwrap();
    let mut bytes = serde_json::to_vec(&document(5)).unwrap();
    bytes.resize(usize::try_from(MAX_DOCUMENT_BYTES).unwrap(), b' ');
    std::fs::write(directory.path().join(reader::DOCUMENT_FILE), &bytes).unwrap();
    assert_eq!(
        reader::read(directory.path(), None)
            .unwrap()
            .document
            .revision,
        5
    );
    bytes.push(b' ');
    std::fs::write(directory.path().join(reader::DOCUMENT_FILE), &bytes).unwrap();
    assert!(matches!(
        reader::read(directory.path(), None),
        Err(ReadError::DocumentTooLarge)
    ));
}

#[cfg(unix)]
#[test]
fn symlinks_are_refused() {
    use std::os::unix::fs::symlink;

    let outside = tempfile::tempdir().unwrap();
    write_document(outside.path(), &document(6));
    std::fs::write(outside.path().join("edition"), b"wubi\n").unwrap();

    let linked_document = tempfile::tempdir().unwrap();
    symlink(
        outside.path().join(reader::DOCUMENT_FILE),
        linked_document.path().join(reader::DOCUMENT_FILE),
    )
    .unwrap();
    assert!(matches!(
        reader::read(linked_document.path(), None),
        Err(ReadError::Io(_))
    ));

    let root = tempfile::tempdir().unwrap();
    let linked_directory = root.path().join("state");
    symlink(outside.path(), &linked_directory).unwrap();
    assert!(matches!(
        reader::read(&linked_directory, None),
        Err(ReadError::Io(_))
    ));

    // A symlinked edition record is ignored, as client-core ignores it: the directory reads as full.
    let linked_edition = tempfile::tempdir().unwrap();
    symlink(
        outside.path().join("edition"),
        linked_edition.path().join("edition"),
    )
    .unwrap();
    assert_eq!(
        reader::read(linked_edition.path(), None).unwrap().typing,
        TypingPreferences::defaults(EditionTyping::full(), compiled_platform())
    );
    assert!(!outside.path().join(LOCK_FILE).exists());
}

#[test]
fn the_edition_comes_from_the_caller_then_the_record_then_full() {
    let directory = tempfile::tempdir().unwrap();
    let wubi = EditionTyping::by_id("wubi").unwrap();
    let japanese = EditionTyping::by_id("japanese").unwrap();
    assert_eq!(
        reader::read(directory.path(), None).unwrap().typing,
        TypingPreferences::defaults(EditionTyping::full(), compiled_platform())
    );
    std::fs::write(
        directory.path().join(reader::EDITION_RECORD_FILE),
        b"wubi\n",
    )
    .unwrap();
    assert_eq!(
        reader::read(directory.path(), None).unwrap().typing,
        TypingPreferences::defaults(wubi, compiled_platform())
    );
    assert_eq!(
        reader::read(directory.path(), Some("japanese"))
            .unwrap()
            .typing,
        TypingPreferences::defaults(japanese, compiled_platform())
    );
    assert!(matches!(
        reader::read(directory.path(), Some("no-such-edition")),
        Err(ReadError::UnknownEdition(id)) if id == "no-such-edition"
    ));
    std::fs::write(
        directory.path().join(reader::EDITION_RECORD_FILE),
        b"no-such-edition\n",
    )
    .unwrap();
    assert_eq!(
        reader::read(directory.path(), None).unwrap().typing,
        TypingPreferences::defaults(EditionTyping::full(), compiled_platform())
    );
}

#[test]
fn a_prepared_directory_without_a_document_keeps_the_legacy_touch_schemes() {
    for edition in EditionTyping::all() {
        let directory = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(directory.path().join("user").join("dictionaries")).unwrap();
        let read = reader::read(directory.path(), Some(&edition.id)).unwrap();
        let mut expected = TypingPreferences::defaults(edition, compiled_platform());
        expected.touch_keyboard_schemes =
            TouchKeyboardSchemePreferences::legacy_for_edition(edition);
        assert_eq!(read.typing, expected, "{}", edition.id);
    }
}
