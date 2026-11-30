use super::statistics::{SpoolStatistics, SELECTION_BATCH};
use super::writer::Gate;
use super::*;
use crate::platform::compiled_platform;
use crate::prefs::edition::EditionTyping;
use crate::prefs::typing::TypingPreferences;
use crate::session::options::{engine_options, EnginePaths, LanguageDictionaries, OptionInputs};
use serde_json::{json, Value};
use std::fs;
use std::path::Path;

const CASES: &str = include_str!("../../../../shared/contracts/event-spool/v1/cases.json");
const SCHEMA: &str = include_str!("../../../../shared/contracts/event-spool/v1/schema.json");
/// A committed pinyin fixture with `拟好` under `ni'hao`, so the full-pinyin reading of a commit can be looked up.
const PINYIN_FIXTURE: &str = concat!(
    env!("CARGO_MANIFEST_DIR"),
    "/../../platforms/windows/tests/input/fixtures/msime-pinyin-online.db"
);
const EPOCH: &str = "6f1c2d3e-4b5a-4c6d-8e7f-90a1b2c3d4e5";

fn cases() -> Value {
    serde_json::from_str(CASES).unwrap()
}

/// Engine options over the pinyin fixture, scheme full pinyin.
fn pinyin_options(root: &Path) -> EngineOptions {
    let directory = |name: &str| {
        let path = root.join(name);
        fs::create_dir_all(&path).unwrap();
        path.to_str().unwrap().to_owned()
    };
    let dictionaries = directory("dictionaries");
    fs::copy(
        PINYIN_FIXTURE,
        Path::new(&dictionaries).join(msime_engine::assets::MAIN_DICTIONARY),
    )
    .unwrap();
    let edition = EditionTyping::full();
    let preferences = TypingPreferences::defaults(edition, compiled_platform());
    let mut options = engine_options(
        EnginePaths {
            resources: directory("resources"),
            user_data: directory("user"),
            cache: directory("cache"),
            dictionaries,
            helpcode_fallback_resources: None,
            custom_helpcode_root: None,
            cantonese_dictionary: String::new(),
            zhuyin_dictionary: String::new(),
            stroke_dictionary: String::new(),
            japanese_dictionary: String::new(),
            wubi_dictionary: String::new(),
            has_japanese_model: false,
        },
        &OptionInputs {
            preferences: &preferences,
            edition,
            dictionaries: &LanguageDictionaries::default(),
            collocation_model: std::path::PathBuf::new(),
            quick_phrase_candidates: false,
            korean_romaja: false,
        },
    );
    options.scheme = msime_engine::SchemeType::Quanpin as u8;
    options
}

fn write_preferences(directory: &Path, usage_reporting: bool, consent: Value) {
    fs::create_dir_all(directory).unwrap();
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
    fs::write(
        directory.join(crate::prefs::reader::DOCUMENT_FILE),
        serde_json::to_vec(&document).unwrap(),
    )
    .unwrap();
}

/// Every line of every finished segment, oldest first, each one checked against the contract.
fn ready_lines(spool: &Spool) -> Vec<(Kind, Line)> {
    ready_segments(&spool.ready_directory())
        .unwrap()
        .into_iter()
        .flat_map(|(_, path)| read_segment(&path, MAX_SPOOL_BYTES).unwrap())
        .map(|line| line.expect("the spool wrote a line the contract rejects"))
        .collect()
}

fn ready_bytes(spool: &Spool) -> u64 {
    ready_segments(&spool.ready_directory())
        .unwrap()
        .iter()
        .map(|(_, path)| fs::metadata(path).unwrap().len())
        .sum()
}

fn selections(first: u64) -> Value {
    json!({ "ranks": [first, 0, 0, 0, 0, 0, 0, 0, 0, 0] })
}

fn active() -> Value {
    json!({ "platform": "windows", "version": "0.3.0" })
}

#[test]
fn spool_contract_lines_match_the_cases() {
    for case in cases()["lines"].as_array().unwrap() {
        let parsed = parse_line(case["line"].as_str().unwrap());
        assert_eq!(
            parsed.is_ok(),
            case["valid"].as_bool().unwrap(),
            "{}: {parsed:?}",
            case["name"]
        );
    }
}

#[test]
fn spool_contract_segment_names_match_the_cases() {
    for case in cases()["segment_names"].as_array().unwrap() {
        let parsed = parse_segment_name(case["name"].as_str().unwrap());
        if case["valid"].as_bool().unwrap() {
            let parsed = parsed.unwrap_or_else(|| panic!("{} was refused", case["name"]));
            assert_eq!(parsed.unix_ms, case["unix_ms"].as_u64().unwrap());
            assert_eq!(u64::from(parsed.pid), case["pid"].as_u64().unwrap());
            assert_eq!(parsed.seq, case["seq"].as_u64().unwrap());
            assert_eq!(parsed.to_string(), case["name"].as_str().unwrap());
        } else {
            assert_eq!(parsed, None, "{} was accepted", case["name"]);
        }
    }
}

#[test]
fn spool_contract_kinds_match_the_cases_and_the_schema() {
    let cases = cases();
    let listed: Vec<(String, Option<u32>, bool)> = cases["kinds"]
        .as_array()
        .unwrap()
        .iter()
        .map(|kind| {
            (
                kind["name"].as_str().unwrap().to_owned(),
                kind["code"]
                    .as_u64()
                    .map(|code| u32::try_from(code).unwrap()),
                kind["telemetry"].as_bool().unwrap(),
            )
        })
        .collect();
    let ours: Vec<(String, Option<u32>, bool)> = Kind::ALL
        .iter()
        .map(|kind| (kind.name().to_owned(), kind.code(), kind.is_telemetry()))
        .collect();
    assert_eq!(listed, ours);
    for kind in Kind::ALL {
        assert_eq!(Kind::from_name(kind.name()), Some(kind));
        if let Some(code) = kind.code() {
            assert_eq!(Kind::from_code(code), Some(kind));
        }
    }
    let schema: Value = serde_json::from_str(SCHEMA).unwrap();
    let alternatives: Vec<&str> = schema["oneOf"]
        .as_array()
        .unwrap()
        .iter()
        .map(|alternative| alternative["$ref"].as_str().unwrap())
        .collect();
    let expected: Vec<String> = Kind::ALL
        .iter()
        .map(|kind| format!("#/$defs/{}", kind.name()))
        .collect();
    assert_eq!(alternatives, expected);
    for kind in Kind::ALL {
        let definition = &schema["$defs"][kind.name()];
        assert_eq!(definition["properties"]["kind"]["const"], kind.name());
        let required: Vec<&str> = definition["required"]
            .as_array()
            .unwrap()
            .iter()
            .map(|member| member.as_str().unwrap())
            .collect();
        assert_eq!(required.contains(&"consent_epoch"), kind.is_telemetry());
    }
    assert_eq!(line::PLATFORMS.len(), 6);
    assert_eq!(
        schema["$defs"]["platform"]["enum"],
        json!(line::PLATFORMS.to_vec())
    );
}

#[test]
fn spool_consent_follows_the_client_core_rules_in_the_cases() {
    for case in cases()["consent"].as_array().unwrap() {
        let directory = tempfile::tempdir().unwrap();
        write_preferences(
            directory.path(),
            case["usage_reporting"].as_bool().unwrap(),
            case["usage_reporting_consent"].clone(),
        );
        assert_eq!(
            consent_epoch(directory.path()).as_deref(),
            case["epoch"].as_str(),
            "{}",
            case["name"]
        );
    }
    // No preferences document at all: reporting defaults to on, but there is no consent to bind to.
    let directory = tempfile::tempdir().unwrap();
    assert_eq!(consent_epoch(directory.path()), None);
}

#[test]
fn spool_segments_reach_ready_whole_and_tmp_stays_empty() {
    let directory = tempfile::tempdir().unwrap();
    let spool = Spool::open(SpoolConfig::new(directory.path(), None)).unwrap();
    spool.record(Kind::TypingSelections, selections(3)).unwrap();
    spool
        .record_code(1, json!({ "ranks": [0, 1, 0, 0, 0, 0, 0, 0, 0, 2] }))
        .unwrap();
    spool.flush().unwrap();
    let segments = ready_segments(&spool.ready_directory()).unwrap();
    assert_eq!(segments.len(), 1);
    assert_eq!(segments[0].0.pid, std::process::id());
    let lines = ready_lines(&spool);
    assert_eq!(lines.len(), 2);
    assert!(lines
        .iter()
        .all(|(kind, _)| *kind == Kind::TypingSelections));
    let payload: SelectionsPayload = serde_json::from_value(lines[1].1.payload.clone()).unwrap();
    assert_eq!(payload.batch(), vec![(2, 1), (10, 2)]);
    let tmp = directory.path().join(VERSION_DIRECTORY).join(TMP_DIRECTORY);
    assert_eq!(fs::read_dir(tmp).unwrap().count(), 0);
    // A flush with nothing queued writes no empty segment.
    spool.flush().unwrap();
    assert_eq!(ready_segments(&spool.ready_directory()).unwrap().len(), 1);
    // Later segments sort after earlier ones, also from a second spool in the same process.
    let second = Spool::open(SpoolConfig::new(directory.path(), None)).unwrap();
    second
        .record(Kind::TypingSelections, selections(1))
        .unwrap();
    second.flush().unwrap();
    let segments = ready_segments(&spool.ready_directory()).unwrap();
    assert_eq!(segments.len(), 2);
    assert!(segments[0].0 < segments[1].0);
}

#[test]
fn spool_refuses_what_the_contract_refuses() {
    let directory = tempfile::tempdir().unwrap();
    let spool = Spool::open(SpoolConfig::new(directory.path(), None)).unwrap();
    assert_eq!(
        spool.record(
            Kind::SpoolDropped,
            json!({ "records": 1, "segments": 0, "bytes": 0 })
        ),
        Err(RecordError::Kind)
    );
    assert_eq!(spool.record_code(0, selections(1)), Err(RecordError::Kind));
    assert_eq!(spool.record_code(99, selections(1)), Err(RecordError::Kind));
    assert!(matches!(
        spool.record(Kind::TypingSelections, selections(0)),
        Err(RecordError::Payload(_))
    ));
    assert!(matches!(
        spool.record(
            Kind::TypingEfficiency,
            json!({ "commits": [{ "typed_keys": 1, "spelled_keys": 1, "sentence": false, "prediction": false, "text": "x" }] })
        ),
        Err(RecordError::Payload(_))
    ));
    let long = "x".repeat(line::MAX_STACK_BYTES + 1);
    assert!(matches!(
        spool.record(
            Kind::TelemetryCrash,
            json!({ "platform": "windows", "version": "1", "component": "tip", "message": "boom", "stack": long })
        ),
        Err(RecordError::Payload(_))
    ));
    assert!(Spool::open(SpoolConfig::new("relative/spool", None)).is_err());
}

#[cfg(unix)]
#[test]
fn spool_refuses_a_symlinked_directory() {
    let directory = tempfile::tempdir().unwrap();
    let real = directory.path().join("real");
    fs::create_dir(&real).unwrap();
    let link = directory.path().join("link");
    std::os::unix::fs::symlink(&real, &link).unwrap();
    assert!(Spool::open(SpoolConfig::new(&link, None)).is_err());
}

#[test]
fn spool_writes_no_telemetry_without_consent() {
    let root = tempfile::tempdir().unwrap();
    let preferences = root.path().join("preferences");
    let consent = |since: u64| json!({ "epoch": EPOCH, "since_unix_ms": since });
    let telemetry_lines = |preferences_directory: Option<&Path>| {
        let directory = tempfile::tempdir_in(root.path()).unwrap();
        let spool = Spool::open(SpoolConfig::new(
            directory.path(),
            preferences_directory.map(Path::to_path_buf),
        ))
        .unwrap();
        spool.record(Kind::TelemetryActive, active()).unwrap();
        spool
            .record(
                Kind::TelemetryCrash,
                json!({ "platform": "windows", "version": "0.3.0", "component": "tip", "message": "boom", "stack": "" }),
            )
            .unwrap();
        // A statistics line next to them is written whatever the consent says.
        spool.record(Kind::TypingSelections, selections(1)).unwrap();
        spool.flush().unwrap();
        let lines = ready_lines(&spool);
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

    // No preferences directory was given.
    assert!(telemetry_lines(None).is_empty());
    // The directory has no document: reporting defaults to on, with no consent yet.
    assert!(telemetry_lines(Some(&preferences)).is_empty());
    write_preferences(&preferences, false, consent(1));
    assert!(telemetry_lines(Some(&preferences)).is_empty());
    write_preferences(&preferences, true, Value::Null);
    assert!(telemetry_lines(Some(&preferences)).is_empty());
    write_preferences(
        &preferences,
        true,
        json!({ "epoch": "6f1c2d3e-4b5a-1c6d-8e7f-90a1b2c3d4e5", "since_unix_ms": 1 }),
    );
    assert!(telemetry_lines(Some(&preferences)).is_empty());
    // Consent that began after the records were made does not cover them.
    write_preferences(&preferences, true, consent(now_ms() + 3_600_000));
    assert!(telemetry_lines(Some(&preferences)).is_empty());

    write_preferences(&preferences, true, consent(1));
    let lines = telemetry_lines(Some(&preferences));
    assert_eq!(lines.len(), 2);
    for (_, line) in &lines {
        assert_eq!(line.consent_epoch.as_deref(), Some(EPOCH));
    }
    // An uppercase or braced epoch on disk is written in the form the consumer compares with.
    write_preferences(
        &preferences,
        true,
        json!({ "epoch": format!("{{{}}}", EPOCH.to_uppercase()), "since_unix_ms": 1 }),
    );
    let lines = telemetry_lines(Some(&preferences));
    assert_eq!(lines.len(), 2);
    assert!(lines
        .iter()
        .all(|(_, line)| line.consent_epoch.as_deref() == Some(EPOCH)));
}

#[test]
fn spool_consent_is_read_when_the_segment_is_written() {
    let root = tempfile::tempdir().unwrap();
    let preferences = root.path().join("preferences");
    write_preferences(
        &preferences,
        true,
        json!({ "epoch": EPOCH, "since_unix_ms": 1 }),
    );
    let directory = root.path().join("spool");
    let spool = Spool::open(SpoolConfig::new(&directory, Some(preferences.clone()))).unwrap();
    spool.record(Kind::TelemetryActive, active()).unwrap();
    // Revoked before the writer got to it: nothing goes out under the old consent.
    write_preferences(
        &preferences,
        false,
        json!({ "epoch": EPOCH, "since_unix_ms": 1 }),
    );
    spool.flush().unwrap();
    assert!(ready_lines(&spool).is_empty());
}

/// The sentinel is the committed text: no byte of it may reach the spool directory, in a finished segment or a temporary one.
#[test]
fn spool_never_writes_the_committed_text() {
    let root = tempfile::tempdir().unwrap();
    let options = pinyin_options(&root.path().join("engine"));
    let directory = root.path().join("spool");
    let spool = Spool::open(SpoolConfig::new(&directory, None)).unwrap();
    let sentinel = "拟好SPOOLSENTINEL";
    let mut statistics = SpoolStatistics::new(Some(spool.clone()), true, false);
    statistics.count_efficiency_commit(EfficiencyCommit {
        text: "拟好".to_owned(),
        typed_keys: 2,
        sentence: false,
        prediction: false,
    });
    statistics.count_efficiency_commit(EfficiencyCommit {
        text: sentinel.to_owned(),
        typed_keys: 7,
        sentence: true,
        prediction: false,
    });
    statistics.count_selection_at(false, 1, &options);
    statistics.finish(&options);
    spool
        .record_efficiency(
            &options,
            vec![EfficiencyCommit {
                text: sentinel.to_owned(),
                typed_keys: 3,
                sentence: false,
                prediction: true,
            }],
        )
        .unwrap();
    spool.flush().unwrap();

    let lines = ready_lines(&spool);
    let efficiency: Vec<EfficiencyLine> = lines
        .iter()
        .filter(|(kind, _)| *kind == Kind::TypingEfficiency)
        .flat_map(|(_, line)| {
            serde_json::from_value::<EfficiencyPayload>(line.payload.clone())
                .unwrap()
                .commits
        })
        .collect();
    assert_eq!(
        efficiency,
        vec![
            // 拟好 is ni'hao: five keys in full pinyin, two typed.
            EfficiencyLine {
                typed_keys: 2,
                spelled_keys: 5,
                sentence: false,
                prediction: false
            },
            // No reading: counted as typed, as host-api does.
            EfficiencyLine {
                typed_keys: 7,
                spelled_keys: 7,
                sentence: true,
                prediction: false
            },
            EfficiencyLine {
                typed_keys: 3,
                spelled_keys: 3,
                sentence: false,
                prediction: true
            },
        ]
    );
    let mut files = vec![directory.clone()];
    let mut scanned = 0;
    while let Some(path) = files.pop() {
        if path.is_dir() {
            files.extend(
                fs::read_dir(&path)
                    .unwrap()
                    .map(|entry| entry.unwrap().path()),
            );
            continue;
        }
        let bytes = fs::read(&path).unwrap();
        scanned += 1;
        for needle in [
            sentinel.as_bytes(),
            "拟好".as_bytes(),
            b"SPOOLSENTINEL".as_slice(),
        ] {
            assert!(
                !bytes.windows(needle.len()).any(|window| window == needle),
                "{} holds committed text",
                path.display()
            );
        }
    }
    assert!(scanned >= 1);
}

#[test]
fn spool_statistics_batch_like_host_api_and_follow_the_session_flag() {
    let root = tempfile::tempdir().unwrap();
    let options = pinyin_options(&root.path().join("engine"));
    let directory = root.path().join("spool");
    let spool = Spool::open(SpoolConfig::new(&directory, None)).unwrap();

    let mut statistics = SpoolStatistics::new(Some(spool.clone()), true, false);
    for round in 0..SELECTION_BATCH - 1 {
        statistics.count_selection_at(false, usize::try_from(round % 2).unwrap() + 1, &options);
    }
    // A private session's selection is not counted and does not complete the batch.
    statistics.count_selection_at(true, 1, &options);
    // Position zero is not a position.
    statistics.count_selection_at(false, 0, &options);
    spool.flush().unwrap();
    assert!(ready_lines(&spool).is_empty());
    // The selection that fills the batch hands it over without a blur.
    statistics.count_selection_at(false, 12, &options);
    spool.flush().unwrap();
    let lines = ready_lines(&spool);
    assert_eq!(lines.len(), 1);
    let payload: SelectionsPayload = serde_json::from_value(lines[0].1.payload.clone()).unwrap();
    assert_eq!(payload.ranks, [16, 15, 0, 0, 0, 0, 0, 0, 0, 1]);

    // Statistics off for the session, or no spool: nothing is held and nothing is written.
    let mut off = SpoolStatistics::new(Some(spool.clone()), false, false);
    let mut elsewhere = SpoolStatistics::new(Some(spool.clone()), true, true);
    let mut unspooled = SpoolStatistics::new(None, true, false);
    for statistics in [&mut off, &mut elsewhere, &mut unspooled] {
        statistics.count_selection_at(false, 1, &options);
        statistics.finish(&options);
    }
    assert_eq!(ready_lines(&spool).len(), 1);

    // Blur hands over a partial batch and waits for it.
    statistics.count_selection_at(false, 3, &options);
    statistics.finish(&options);
    let lines = ready_lines(&spool);
    assert_eq!(lines.len(), 2);
    let payload: SelectionsPayload = serde_json::from_value(lines[1].1.payload.clone()).unwrap();
    assert_eq!(payload.batch(), vec![(3, 1)]);
}

/// A flood far larger than the cap: the finished segments stay under it, the oldest go first, and every loss is reported.
#[test]
fn spool_cap_holds_under_a_flood() {
    let directory = tempfile::tempdir().unwrap();
    let mut config = SpoolConfig::new(directory.path(), None);
    config.max_bytes = MIN_SPOOL_BYTES;
    let spool = Spool::open(config).unwrap();
    let mut first_seen = None;
    for round in 0..40_000u64 {
        // Each line is about 80 bytes, so this is about 3 MB through a 128 KiB cap.
        let _ = spool.record(Kind::TypingSelections, selections(round + 1));
        if round % 500 == 499 {
            spool.flush().unwrap();
            first_seen
                .get_or_insert_with(|| ready_segments(&spool.ready_directory()).unwrap()[0].0);
            assert!(
                ready_bytes(&spool) <= MIN_SPOOL_BYTES,
                "{}",
                ready_bytes(&spool)
            );
        }
    }
    spool.flush().unwrap();
    assert!(ready_bytes(&spool) <= MIN_SPOOL_BYTES);
    let segments = ready_segments(&spool.ready_directory()).unwrap();
    assert!(
        segments[0].0 > first_seen.unwrap(),
        "the oldest segment was kept"
    );
    let dropped: Vec<DroppedPayload> = ready_lines(&spool)
        .into_iter()
        .filter(|(kind, _)| *kind == Kind::SpoolDropped)
        .map(|(_, line)| serde_json::from_value(line.payload).unwrap())
        .collect();
    assert!(!dropped.is_empty());
    assert!(dropped.iter().all(|dropped| !dropped.is_empty()));
    assert!(dropped
        .iter()
        .any(|dropped| dropped.segments > 0 && dropped.bytes > 0));
    // A spool_dropped line always opens its segment.
    for (_, path) in &segments {
        let lines = read_segment(path, MAX_SPOOL_BYTES).unwrap();
        for line in lines.iter().skip(1) {
            assert_ne!(line.as_ref().unwrap().0, Kind::SpoolDropped);
        }
    }
}

/// With the writer held, the bounded queue fills: records past it are refused without blocking and counted in the next segment.
#[test]
fn spool_drops_and_counts_records_past_a_full_queue() {
    let directory = tempfile::tempdir().unwrap();
    let (release, gate) = mpsc::channel();
    let spool =
        Spool::open_with(SpoolConfig::new(directory.path(), None), Gate(Some(gate))).unwrap();
    for round in 0..QUEUE_CAPACITY as u64 {
        spool
            .record(Kind::TypingSelections, selections(round + 1))
            .unwrap();
    }
    for round in 0..7 {
        assert_eq!(
            spool.record(Kind::TypingSelections, selections(round + 1)),
            Err(RecordError::QueueFull)
        );
    }
    release.send(()).unwrap();
    spool.flush().unwrap();
    let lines = ready_lines(&spool);
    let dropped: Vec<DroppedPayload> = lines
        .iter()
        .filter(|(kind, _)| *kind == Kind::SpoolDropped)
        .map(|(_, line)| serde_json::from_value(line.payload.clone()).unwrap())
        .collect();
    assert_eq!(
        dropped.iter().map(|dropped| dropped.records).sum::<u64>(),
        7
    );
    assert_eq!(
        lines
            .iter()
            .filter(|(kind, _)| *kind == Kind::TypingSelections)
            .count(),
        QUEUE_CAPACITY
    );
}

#[test]
fn spool_writes_what_is_queued_when_the_last_handle_goes() {
    let directory = tempfile::tempdir().unwrap();
    let ready = ready_directory(directory.path());
    let spool = Spool::open(SpoolConfig::new(directory.path(), None)).unwrap();
    spool.record(Kind::TypingSelections, selections(1)).unwrap();
    drop(spool);
    let deadline = std::time::Instant::now() + FLUSH_TIMEOUT;
    while ready_segments(&ready).unwrap().is_empty() && std::time::Instant::now() < deadline {
        std::thread::sleep(Duration::from_millis(10));
    }
    assert_eq!(ready_segments(&ready).unwrap().len(), 1);
}

#[test]
fn spool_process_handle_is_opened_once_per_configuration() {
    let directory = tempfile::tempdir().unwrap();
    let config = SpoolConfig::new(directory.path(), None);
    let first = open(config.clone()).unwrap();
    let again = open(config).unwrap();
    assert!(Arc::ptr_eq(&first.inner, &again.inner));
    record(1, selections(2)).unwrap();
    flush().unwrap();
    assert_eq!(ready_lines(&first).len(), 1);
    // Tests share this process slot; leave nothing in it.
    *process_slot() = None;
    assert_eq!(record(1, selections(2)), Err(RecordError::NotOpen));
    flush().unwrap();
}
