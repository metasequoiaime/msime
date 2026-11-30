// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

//! ABI 1.2 G6 through the C entry points: `msime_engine_spool_open`, `_record` and `_flush`. Telemetry is dropped without consent and written with it, the statistics kinds follow the configuration's `statistics`, the size cap holds, a flush makes the segments ready, and concurrent writers never share a segment. The segment, cap and consent rules themselves are tested in `crates/engine-runtime/src/spool/tests.rs`; this file checks the boundary (pointers, configuration, kind codes, status codes) and that the wrapper keeps those rules.

// The test drives the library through its `extern "C"` functions, whose pointer arguments are the contract under test; the exemption is scoped to this test crate, like the crate's own `#![allow(unsafe_code)]`.
#![allow(unsafe_code)]

use msime_engine_capi::{
    msime_engine_last_error, msime_engine_spool_flush, msime_engine_spool_open,
    msime_engine_spool_record, MSIME_ENGINE_INVALID_ARGUMENT, MSIME_ENGINE_NULL, MSIME_ENGINE_OK,
    MSIME_ENGINE_SPOOL_TELEMETRY_ACTIVE, MSIME_ENGINE_SPOOL_TELEMETRY_CRASH,
    MSIME_ENGINE_SPOOL_TYPING_EFFICIENCY, MSIME_ENGINE_SPOOL_TYPING_SELECTIONS,
    MSIME_ENGINE_UNSUPPORTED,
};
use msime_engine_runtime::spool::{
    read_segment, ready_directory, ready_segments, DroppedPayload, Kind, Line, SegmentName,
    SelectionsPayload, Spool, SpoolConfig, MAX_LINE_BYTES, MAX_SPOOL_BYTES, READY_DIRECTORY,
    TMP_DIRECTORY, VERSION_DIRECTORY,
};
use serde_json::{json, Value};
use std::collections::BTreeSet;
use std::ffi::{c_char, CStr};
use std::path::Path;
use std::sync::{Mutex, MutexGuard};

const EPOCH: &str = "6f1c2d3e-4b5a-4c6d-8e7f-90a1b2c3d4e5";

/// The spool is one per process and every test here opens it on its own directory, so the tests take turns.
static PROCESS_SPOOL: Mutex<()> = Mutex::new(());

fn exclusive() -> MutexGuard<'static, ()> {
    PROCESS_SPOOL
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner)
}

fn last_error() -> String {
    // SAFETY: the library returns a NUL-terminated string valid until this thread's next call.
    unsafe { CStr::from_ptr(msime_engine_last_error()) }
        .to_str()
        .unwrap()
        .to_owned()
}

fn open(config: &Value) -> i32 {
    let text = config.to_string();
    // SAFETY: a live buffer of `text.len()` bytes.
    unsafe { msime_engine_spool_open(text.as_ptr().cast::<c_char>(), text.len()) }
}

fn open_text(text: &str) -> i32 {
    // SAFETY: a live buffer of `text.len()` bytes.
    unsafe { msime_engine_spool_open(text.as_ptr().cast::<c_char>(), text.len()) }
}

fn record_text(kind: u32, text: &str) -> i32 {
    // SAFETY: a live buffer of `text.len()` bytes.
    unsafe { msime_engine_spool_record(kind, text.as_ptr().cast::<c_char>(), text.len()) }
}

fn record(kind: u32, payload: &Value) -> i32 {
    record_text(kind, &payload.to_string())
}

fn code(kind: Kind) -> u32 {
    kind.code().unwrap()
}

fn flush() {
    assert_eq!(
        msime_engine_spool_flush(),
        MSIME_ENGINE_OK,
        "{}",
        last_error()
    );
}

fn selections(first: u64) -> Value {
    json!({ "ranks": [first, 0, 0, 0, 0, 0, 0, 0, 0, 0] })
}

fn efficiency() -> Value {
    json!({ "commits": [{ "typed_keys": 5, "spelled_keys": 5, "sentence": true, "prediction": false }] })
}

fn active() -> Value {
    json!({ "platform": "windows", "version": "0.3.0" })
}

fn crash() -> Value {
    json!({ "platform": "windows", "version": "0.3.0", "component": "tip", "message": "boom", "stack": "" })
}

fn write_preferences(directory: &Path, usage_reporting: bool, consent: Value) {
    std::fs::create_dir_all(directory).unwrap();
    let document = json!({
        "format_version": 1,
        "revision": 1,
        "preferences": {
            // The four members client-core's Preferences has no serde default for.
            "scheme": "wubi",
            "candidate_page_size": 7,
            "learning": true,
            "chinese_punctuation": true,
            "usage_reporting": usage_reporting,
            "usage_reporting_consent": consent,
        },
    });
    std::fs::write(
        directory.join("preferences.json"),
        serde_json::to_vec(&document).unwrap(),
    )
    .unwrap();
}

fn segments(directory: &Path) -> Vec<(SegmentName, std::path::PathBuf)> {
    ready_segments(&ready_directory(directory)).unwrap()
}

/// Every line of one finished segment, each one checked against the contract.
fn segment_lines(path: &Path) -> Vec<(Kind, Line)> {
    read_segment(path, MAX_SPOOL_BYTES)
        .unwrap()
        .into_iter()
        .map(|line| line.expect("the spool wrote a line the contract rejects"))
        .collect()
}

/// Every line of every finished segment, oldest first.
fn ready_lines(directory: &Path) -> Vec<(Kind, Line)> {
    segments(directory)
        .iter()
        .flat_map(|(_, path)| segment_lines(path))
        .collect()
}

fn ready_bytes(directory: &Path) -> u64 {
    segments(directory)
        .iter()
        .map(|(_, path)| std::fs::metadata(path).unwrap().len())
        .sum()
}

fn tmp_entries(directory: &Path) -> usize {
    std::fs::read_dir(directory.join(VERSION_DIRECTORY).join(TMP_DIRECTORY))
        .unwrap()
        .count()
}

fn kinds(lines: &[(Kind, Line)]) -> Vec<Kind> {
    lines.iter().map(|(kind, _)| *kind).collect()
}

#[test]
fn spool_abi_refuses_null_pointers_unknown_kinds_and_bad_configuration() {
    let _turn = exclusive();
    // SAFETY: NULL is the case under test; the library checks it before reading.
    assert_eq!(
        unsafe { msime_engine_spool_open(std::ptr::null(), 0) },
        MSIME_ENGINE_NULL
    );
    assert!(last_error().contains("config_json"), "{}", last_error());
    // SAFETY: as above.
    assert_eq!(
        unsafe { msime_engine_spool_record(code(Kind::TypingSelections), std::ptr::null(), 0) },
        MSIME_ENGINE_NULL
    );
    assert!(last_error().contains("json"), "{}", last_error());

    let directory = tempfile::tempdir().unwrap();
    let dir = directory.path().to_str().unwrap();
    for bad in [
        String::new(),
        "not json".to_owned(),
        "[]".to_owned(),
        json!({ "dir": "relative/spool" }).to_string(),
        json!({ "dir": dir, "preferences_dir": "relative/preferences" }).to_string(),
        json!({ "dir": dir, "statistics": "yes" }).to_string(),
        json!({ "dir": dir, "max_bytes": 1 }).to_string(),
        json!({ "preferences_dir": dir }).to_string(),
    ] {
        assert_eq!(open_text(&bad), MSIME_ENGINE_INVALID_ARGUMENT, "{bad}");
        assert!(!last_error().is_empty());
    }
    #[cfg(unix)]
    {
        let real = directory.path().join("real");
        std::fs::create_dir(&real).unwrap();
        let link = directory.path().join("link");
        std::os::unix::fs::symlink(&real, &link).unwrap();
        assert_eq!(
            open(&json!({ "dir": link.to_str().unwrap() })),
            MSIME_ENGINE_INVALID_ARGUMENT
        );
    }

    assert_eq!(
        open(&json!({ "dir": dir })),
        MSIME_ENGINE_OK,
        "{}",
        last_error()
    );
    // The kind codes are the contract's (shared/contracts/event-spool/v1); spool_dropped has none and is written by the spool only.
    assert_eq!(
        MSIME_ENGINE_SPOOL_TYPING_SELECTIONS,
        code(Kind::TypingSelections)
    );
    assert_eq!(
        MSIME_ENGINE_SPOOL_TYPING_EFFICIENCY,
        code(Kind::TypingEfficiency)
    );
    let known: BTreeSet<u32> = Kind::ALL.iter().filter_map(|kind| kind.code()).collect();
    assert_eq!(known, BTreeSet::from([1, 2, 3, 4]));
    for unknown in [0, 5, 16, 17, 18, 255, u32::MAX] {
        assert_eq!(
            record(unknown, &selections(1)),
            MSIME_ENGINE_UNSUPPORTED,
            "kind {unknown}"
        );
        assert!(last_error().contains("kind"), "{}", last_error());
    }
    // A payload the contract refuses, text that is not JSON, and a line past the cap.
    assert_eq!(
        record(code(Kind::TypingSelections), &json!({ "ranks": [1] })),
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        record(
            code(Kind::TelemetryActive),
            &json!({ "platform": "beos", "version": "1" })
        ),
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        record_text(code(Kind::TypingSelections), "{"),
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    let huge = json!({ "platform": "windows", "version": "1", "component": "tip", "message": "x".repeat(MAX_LINE_BYTES), "stack": "" });
    assert_eq!(
        record(code(Kind::TelemetryCrash), &huge),
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    // SAFETY: two bytes that are not UTF-8.
    assert_eq!(
        unsafe {
            msime_engine_spool_record(
                code(Kind::TypingSelections),
                b"\xff\xfe".as_ptr().cast::<c_char>(),
                2,
            )
        },
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    flush();
    // Nothing refused reached the directory, and a failed open kept the spool that was open.
    assert!(ready_lines(directory.path()).is_empty());
    assert_eq!(
        open(&json!({ "dir": "relative" })),
        MSIME_ENGINE_INVALID_ARGUMENT
    );
    assert_eq!(
        record(code(Kind::TypingSelections), &selections(1)),
        MSIME_ENGINE_OK
    );
    flush();
    assert_eq!(
        kinds(&ready_lines(directory.path())),
        vec![Kind::TypingSelections]
    );
    assert_eq!(last_error(), "");
}

#[test]
fn spool_abi_drops_telemetry_without_consent_and_writes_it_with_consent() {
    let _turn = exclusive();
    let root = tempfile::tempdir().unwrap();
    let preferences = root.path().join("preferences");
    let telemetry_lines = |preferences_dir: Option<&Path>| {
        let directory = tempfile::tempdir_in(root.path()).unwrap();
        let mut config = json!({ "dir": directory.path().to_str().unwrap() });
        if let Some(preferences_dir) = preferences_dir {
            config["preferences_dir"] = json!(preferences_dir.to_str().unwrap());
        }
        assert_eq!(open(&config), MSIME_ENGINE_OK, "{}", last_error());
        // Dropped telemetry is not an error to the caller: the writer decides when it writes the segment.
        assert_eq!(
            record(code(Kind::TelemetryActive), &active()),
            MSIME_ENGINE_OK
        );
        assert_eq!(
            record(code(Kind::TelemetryCrash), &crash()),
            MSIME_ENGINE_OK
        );
        // A statistics line next to them is written whatever the consent says.
        assert_eq!(
            record(code(Kind::TypingSelections), &selections(1)),
            MSIME_ENGINE_OK
        );
        flush();
        let lines = ready_lines(directory.path());
        assert_eq!(
            lines
                .iter()
                .filter(|(kind, _)| *kind == Kind::TypingSelections)
                .count(),
            1
        );
        lines
            .into_iter()
            .filter(|(kind, _)| kind.is_telemetry())
            .collect::<Vec<_>>()
    };

    // No preferences directory in the configuration.
    assert!(telemetry_lines(None).is_empty());
    // The directory has no document yet: no consent to bind to.
    assert!(telemetry_lines(Some(&preferences)).is_empty());
    write_preferences(
        &preferences,
        false,
        json!({ "epoch": EPOCH, "since_unix_ms": 1 }),
    );
    assert!(telemetry_lines(Some(&preferences)).is_empty());
    write_preferences(&preferences, true, Value::Null);
    assert!(telemetry_lines(Some(&preferences)).is_empty());

    write_preferences(
        &preferences,
        true,
        json!({ "epoch": EPOCH, "since_unix_ms": 1 }),
    );
    let lines = telemetry_lines(Some(&preferences));
    assert_eq!(
        kinds(&lines),
        vec![Kind::TelemetryActive, Kind::TelemetryCrash]
    );
    for (_, line) in &lines {
        assert_eq!(line.consent_epoch.as_deref(), Some(EPOCH));
    }
    assert_eq!(lines[0].1.payload, active());
    assert_eq!(lines[1].1.payload, crash());

    // Revoked after the records were queued but before the segment was written: nothing goes out.
    let directory = tempfile::tempdir_in(root.path()).unwrap();
    assert_eq!(
        open(
            &json!({ "dir": directory.path().to_str().unwrap(), "preferences_dir": preferences.to_str().unwrap() })
        ),
        MSIME_ENGINE_OK
    );
    assert_eq!(
        record(code(Kind::TelemetryActive), &active()),
        MSIME_ENGINE_OK
    );
    write_preferences(
        &preferences,
        false,
        json!({ "epoch": EPOCH, "since_unix_ms": 1 }),
    );
    flush();
    assert!(ready_lines(directory.path()).is_empty());
}

#[test]
fn spool_abi_writes_the_statistics_kinds_as_configured() {
    let _turn = exclusive();
    let directory = tempfile::tempdir().unwrap();
    let dir = directory.path().to_str().unwrap();

    // `statistics` defaults to on, and no consent is needed for these kinds.
    assert_eq!(open(&json!({ "dir": dir })), MSIME_ENGINE_OK);
    assert_eq!(
        record(MSIME_ENGINE_SPOOL_TYPING_SELECTIONS, &selections(3)),
        MSIME_ENGINE_OK
    );
    assert_eq!(
        record(MSIME_ENGINE_SPOOL_TYPING_EFFICIENCY, &efficiency()),
        MSIME_ENGINE_OK
    );
    flush();
    let lines = ready_lines(directory.path());
    assert_eq!(
        kinds(&lines),
        vec![Kind::TypingSelections, Kind::TypingEfficiency]
    );
    assert_eq!(lines[0].1.payload, selections(3));
    let batch: SelectionsPayload = serde_json::from_value(lines[0].1.payload.clone()).unwrap();
    assert_eq!(batch.batch(), vec![(1, 3)]);
    assert_eq!(lines[1].1.payload, efficiency());
    assert!(lines.iter().all(|(_, line)| line.consent_epoch.is_none()));

    // Off: accepted and dropped, telemetry unaffected by the switch (here dropped for want of consent).
    assert_eq!(
        open(&json!({ "dir": dir, "statistics": false })),
        MSIME_ENGINE_OK
    );
    assert_eq!(
        record(MSIME_ENGINE_SPOOL_TYPING_SELECTIONS, &selections(4)),
        MSIME_ENGINE_OK
    );
    assert_eq!(
        record(MSIME_ENGINE_SPOOL_TYPING_EFFICIENCY, &efficiency()),
        MSIME_ENGINE_OK
    );
    // The kind is still checked while the statistics are off.
    assert_eq!(record(99, &selections(4)), MSIME_ENGINE_UNSUPPORTED);
    flush();
    assert_eq!(ready_lines(directory.path()).len(), 2);

    // On again over the same directory: written again, into the same spool.
    assert_eq!(
        open(&json!({ "dir": dir, "statistics": true, "preferences_dir": null })),
        MSIME_ENGINE_OK
    );
    assert_eq!(
        record(MSIME_ENGINE_SPOOL_TYPING_SELECTIONS, &selections(5)),
        MSIME_ENGINE_OK
    );
    flush();
    let lines = ready_lines(directory.path());
    assert_eq!(lines.len(), 3);
    assert_eq!(lines[2].1.payload, selections(5));
}

#[test]
fn spool_abi_flush_makes_the_segments_ready() {
    let _turn = exclusive();
    let directory = tempfile::tempdir().unwrap();
    assert_eq!(
        open(&json!({ "dir": directory.path().to_str().unwrap() })),
        MSIME_ENGINE_OK
    );
    assert!(directory
        .path()
        .join(VERSION_DIRECTORY)
        .join(READY_DIRECTORY)
        .is_dir());
    assert!(directory
        .path()
        .join(VERSION_DIRECTORY)
        .join(TMP_DIRECTORY)
        .is_dir());
    for first in 1..=3 {
        assert_eq!(
            record(code(Kind::TypingSelections), &selections(first)),
            MSIME_ENGINE_OK
        );
    }
    // Recording never touches the disk; the writer waits up to two seconds before writing on its own.
    assert!(segments(directory.path()).is_empty());
    flush();
    let ready = segments(directory.path());
    assert_eq!(ready.len(), 1);
    assert_eq!(ready[0].0.pid, std::process::id());
    assert_eq!(
        segment_lines(&ready[0].1)
            .into_iter()
            .map(|(_, line)| line.payload)
            .collect::<Vec<_>>(),
        vec![selections(1), selections(2), selections(3)]
    );
    assert_eq!(tmp_entries(directory.path()), 0);
    // A flush with nothing queued writes no empty segment.
    flush();
    assert_eq!(segments(directory.path()).len(), 1);
}

/// A flood several times the default 1 MiB cap: the finished segments stay under it and the loss is reported in a `spool_dropped` line that opens its segment.
#[test]
fn spool_abi_holds_the_size_cap() {
    let _turn = exclusive();
    let directory = tempfile::tempdir().unwrap();
    assert_eq!(
        open(&json!({ "dir": directory.path().to_str().unwrap() })),
        MSIME_ENGINE_OK
    );
    let mut first_seen = None;
    // Each line is about 80 bytes, so this is about 3 MB through the 1 MiB cap; a flush every 500 keeps the queue (1024) from filling.
    for round in 0..40_000u64 {
        assert_eq!(
            record(code(Kind::TypingSelections), &selections(round + 1)),
            MSIME_ENGINE_OK,
            "{}",
            last_error()
        );
        if round % 500 == 499 {
            flush();
            first_seen.get_or_insert_with(|| segments(directory.path())[0].0);
            assert!(
                ready_bytes(directory.path()) <= MAX_SPOOL_BYTES,
                "{}",
                ready_bytes(directory.path())
            );
        }
    }
    flush();
    assert!(ready_bytes(directory.path()) <= MAX_SPOOL_BYTES);
    let ready = segments(directory.path());
    assert!(
        ready[0].0 > first_seen.unwrap(),
        "the oldest segment was kept"
    );
    let mut dropped = Vec::new();
    for (_, path) in &ready {
        let lines = segment_lines(path);
        for (index, (kind, line)) in lines.iter().enumerate() {
            if *kind == Kind::SpoolDropped {
                assert_eq!(index, 0, "spool_dropped opens its segment");
                dropped
                    .push(serde_json::from_value::<DroppedPayload>(line.payload.clone()).unwrap());
            }
        }
    }
    assert!(dropped
        .iter()
        .any(|dropped| dropped.segments > 0 && dropped.bytes > 0));
    assert_eq!(tmp_entries(directory.path()), 0);
}

/// Threads record and flush through the process spool while a second spool over the same directory (another TIP instance) writes too: every record lands exactly once, every segment is whole and written by one writer, and no two segments share a name.
#[test]
fn spool_abi_concurrent_writers_never_share_a_segment() {
    const THREADS: u64 = 8;
    const PER_THREAD: u64 = 100;
    const OTHER: u64 = 300;
    let _turn = exclusive();
    let directory = tempfile::tempdir().unwrap();
    assert_eq!(
        open(&json!({ "dir": directory.path().to_str().unwrap() })),
        MSIME_ENGINE_OK
    );
    let other = Spool::open(SpoolConfig::new(directory.path(), None)).unwrap();

    std::thread::scope(|scope| {
        for thread in 0..THREADS {
            scope.spawn(move || {
                for index in 0..PER_THREAD {
                    // ranks[0] marks the process spool, unique per record.
                    let marker = thread * PER_THREAD + index + 1;
                    assert_eq!(
                        record(code(Kind::TypingSelections), &selections(marker)),
                        MSIME_ENGINE_OK,
                        "{}",
                        last_error()
                    );
                    if index % 25 == 24 {
                        flush();
                    }
                }
                flush();
            });
        }
        let other = &other;
        scope.spawn(move || {
            for index in 0..OTHER {
                // ranks[1] marks the other writer.
                let mut ranks = [0u64; 10];
                ranks[1] = index + 1;
                other
                    .record(Kind::TypingSelections, json!({ "ranks": ranks }))
                    .unwrap();
                if index % 50 == 49 {
                    other.flush().unwrap();
                }
            }
            other.flush().unwrap();
        });
    });
    flush();

    let ready = segments(directory.path());
    let names: BTreeSet<SegmentName> = ready.iter().map(|(name, _)| *name).collect();
    assert_eq!(names.len(), ready.len());
    let mut ours = BTreeSet::new();
    let mut theirs = BTreeSet::new();
    for (name, path) in &ready {
        let lines = segment_lines(path);
        assert!(!lines.is_empty(), "{name} is empty");
        let mut writers = BTreeSet::new();
        for (kind, line) in lines {
            assert_eq!(kind, Kind::TypingSelections, "{name}");
            let payload: SelectionsPayload = serde_json::from_value(line.payload).unwrap();
            match (payload.ranks[0], payload.ranks[1]) {
                (marker, 0) if marker > 0 => {
                    writers.insert("process");
                    assert!(ours.insert(marker), "{marker} written twice");
                }
                (0, marker) if marker > 0 => {
                    writers.insert("other");
                    assert!(theirs.insert(marker), "{marker} written twice");
                }
                ranks => panic!("unexpected ranks {ranks:?} in {name}"),
            }
        }
        assert_eq!(writers.len(), 1, "{name} mixes writers");
    }
    assert_eq!(ours, (1..=THREADS * PER_THREAD).collect::<BTreeSet<_>>());
    assert_eq!(theirs, (1..=OTHER).collect::<BTreeSet<_>>());
    assert_eq!(tmp_entries(directory.path()), 0);
}

/// The header's kind constants are the codes engine-runtime's `Kind` reads, the ones `shared/contracts/event-spool/v1/README.md` lists; every recordable kind has one.
#[test]
fn header_kind_constants_are_the_contract_codes() {
    let header = [
        (Kind::TypingSelections, MSIME_ENGINE_SPOOL_TYPING_SELECTIONS),
        (Kind::TypingEfficiency, MSIME_ENGINE_SPOOL_TYPING_EFFICIENCY),
        (Kind::TelemetryActive, MSIME_ENGINE_SPOOL_TELEMETRY_ACTIVE),
        (Kind::TelemetryCrash, MSIME_ENGINE_SPOOL_TELEMETRY_CRASH),
    ];
    for (kind, constant) in header {
        assert_eq!(kind.code(), Some(constant), "{kind:?}");
        assert_eq!(Kind::from_code(constant), Some(kind));
    }
    let recordable = Kind::ALL
        .into_iter()
        .filter(|kind| kind.code().is_some())
        .count();
    assert_eq!(recordable, header.len());
}
