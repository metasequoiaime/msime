//! The event spool loses nothing the statistics file would have held: the same commits through today's direct path (host-api's `Statistics`, which hands batches to `TypingStatisticsStore::queue_selections` and `record_efficiency`) and through engine-runtime's `SpoolStatistics`, the spool and an ingester calling the same store APIs, end in byte-identical `typing-statistics.json` files. Also checks that the spool's constants and its reading of the reporting consent agree with client-services and client-core.

use msime_client_core::preferences::PreferencesStore;
use msime_client_services::telemetry;
use msime_client_services::typing_statistics::{CommitEfficiency, TypingStatisticsStore, RANKS};
use msime_engine::host::EngineOptions;
use msime_engine_runtime::platform::compiled_platform;
use msime_engine_runtime::prefs::edition::EditionTyping;
use msime_engine_runtime::prefs::typing::TypingPreferences;
use msime_engine_runtime::session::options::{
    engine_options, EnginePaths, LanguageDictionaries, OptionInputs,
};
use msime_engine_runtime::session::statistics::spelling_keys;
use msime_engine_runtime::spool::statistics::{
    SpoolStatistics, EFFICIENCY_BATCH_LIMIT, SELECTION_BATCH,
};
use msime_engine_runtime::spool::{
    self, EfficiencyCommit, EfficiencyPayload, Kind, SelectionsPayload, Spool, SpoolConfig,
};
use serde_json::{json, Value};
use std::fs;
use std::path::Path;

const STATISTICS_FILE: &str = "typing-statistics.json";
const CASES: &str = include_str!("../../../shared/contracts/event-spool/v1/cases.json");
/// A committed pinyin fixture with `拟好`, `霓好` and their neighbours under `ni'hao`, so efficiency has real readings to look up.
const PINYIN_FIXTURE: &str = concat!(
    env!("CARGO_MANIFEST_DIR"),
    "/../../platforms/windows/tests/input/fixtures/msime-pinyin-online.db"
);

/// Engine options over the pinyin fixture, scheme full pinyin, the way a session builds them.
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

/// host-api's `Statistics` (crates/host-api/src/lib.rs, `count_selection`, `count_efficiency`, `flush_selections` and `record_efficiency`), step for step, with the efficiency written on this thread as host-api's tests do.
struct Direct {
    store: TypingStatisticsStore,
    pending_selections: [u64; RANKS + 1],
    pending_efficiency: Vec<EfficiencyCommit>,
}

impl Direct {
    fn count_selection(&mut self, position: usize, options: &EngineOptions) {
        let Some(slot) = position.checked_sub(1) else {
            return;
        };
        let slot = &mut self.pending_selections[slot.min(RANKS)];
        *slot = slot.saturating_add(1);
        if self.pending_selections.iter().sum::<u64>() >= SELECTION_BATCH {
            self.flush_selections(options);
        }
    }

    fn count_efficiency(&mut self, commit: EfficiencyCommit) {
        if self.pending_efficiency.len() < EFFICIENCY_BATCH_LIMIT {
            self.pending_efficiency.push(commit);
        }
    }

    fn flush_selections(&mut self, options: &EngineOptions) {
        let pending = std::mem::take(&mut self.pending_selections);
        let batch: Vec<(usize, u64)> = pending
            .iter()
            .enumerate()
            .filter(|(_, count)| **count > 0)
            .map(|(slot, count)| (slot + 1, *count))
            .collect();
        let _ = self.store.queue_selections(&batch);
        let commits = std::mem::take(&mut self.pending_efficiency);
        if !commits.is_empty() {
            let mut efficiency = CommitEfficiency::default();
            for commit in &commits {
                let spelled_keys =
                    spelling_keys(options, &commit.text).unwrap_or(commit.typed_keys);
                efficiency.count_commit(
                    commit.typed_keys,
                    spelled_keys,
                    commit.sentence,
                    commit.prediction,
                );
            }
            let _ = self.store.record_efficiency(&efficiency);
        }
    }
}

/// The test-only consumer: every finished segment oldest first, each statistics line through the store API the direct path uses, the segment deleted once ingested. Returns how many lines of each statistics kind it ingested.
fn ingest(spool: &Spool, store: &TypingStatisticsStore) -> (usize, usize) {
    let mut ingested = (0, 0);
    for (_, path) in spool::ready_segments(&spool.ready_directory()).unwrap() {
        for line in spool::read_segment(&path, spool::MAX_SPOOL_BYTES).unwrap() {
            let (kind, line) = line.expect("the spool wrote a line the contract rejects");
            match kind {
                Kind::TypingSelections => {
                    let payload: SelectionsPayload = serde_json::from_value(line.payload).unwrap();
                    store.queue_selections(&payload.batch()).unwrap();
                    ingested.0 += 1;
                }
                Kind::TypingEfficiency => {
                    let payload: EfficiencyPayload = serde_json::from_value(line.payload).unwrap();
                    let mut efficiency = CommitEfficiency::default();
                    for commit in payload.commits {
                        efficiency.count_commit(
                            commit.typed_keys,
                            commit.spelled_keys,
                            commit.sentence,
                            commit.prediction,
                        );
                    }
                    store.record_efficiency(&efficiency).unwrap();
                    ingested.1 += 1;
                }
                other => panic!("unexpected {other:?} line"),
            }
        }
        fs::remove_file(&path).unwrap();
    }
    ingested
}

/// One commit of the sequence: the one-based position it was selected from, and the efficiency the dispatch counted for it (only selections whose candidate was found).
struct Commit {
    position: usize,
    efficiency: Option<EfficiencyCommit>,
}

/// A fixed pseudo-random sequence: positions across and past the first page, commits with and without a reading in the fixture, sentence and prediction commits, and some selections without efficiency.
fn commits() -> Vec<Commit> {
    let texts = ["拟好", "霓好", "倪好", "泥好", "妮好", "hello", "🙂", "拟"];
    let mut state: u64 = 0x5eed_2026_1117;
    let mut next = move || {
        state = state
            .wrapping_mul(6_364_136_223_846_793_005)
            .wrapping_add(1_442_695_040_888_963_407);
        state >> 33
    };
    (0..300)
        .map(|_| {
            let roll = next();
            let position = match roll % 10 {
                0..=4 => 1,
                5 | 6 => 2,
                7 => 3 + usize::try_from(next() % 7).unwrap(),
                _ => 10 + usize::try_from(next() % 5).unwrap(),
            };
            let efficiency = (next() % 4 != 0).then(|| EfficiencyCommit {
                text: texts[usize::try_from(next() % texts.len() as u64).unwrap()].to_owned(),
                typed_keys: next() % 9,
                sentence: next() % 5 == 0,
                prediction: next() % 7 == 0,
            });
            Commit {
                position,
                efficiency,
            }
        })
        .collect()
}

#[test]
fn spooled_statistics_replay_to_the_same_typing_statistics_file() {
    let root = tempfile::tempdir().unwrap();
    let options = pinyin_options(&root.path().join("engine"));
    let direct_directory = root.path().join("direct");
    let spooled_directory = root.path().join("spooled");
    for directory in [&direct_directory, &spooled_directory] {
        fs::create_dir_all(directory).unwrap();
        TypingStatisticsStore::new(directory)
            .set_enabled(true)
            .unwrap();
    }
    let mut direct = Direct {
        store: TypingStatisticsStore::new(&direct_directory),
        pending_selections: [0; RANKS + 1],
        pending_efficiency: Vec::new(),
    };
    let spool = Spool::open(SpoolConfig::new(root.path().join("spool"), None)).unwrap();
    let mut spooled = SpoolStatistics::new(Some(spool.clone()), true, false);

    let commits = commits();
    let mut efficiency_counted = 0u64;
    for (index, commit) in commits.into_iter().enumerate() {
        // The dispatch order: efficiency first, then the position, so a batch the position fills carries this commit's efficiency too.
        if let Some(efficiency) = commit.efficiency {
            efficiency_counted += 1;
            direct.count_efficiency(efficiency.clone());
            spooled.count_efficiency_commit(efficiency);
        }
        direct.count_selection(commit.position, &options);
        spooled.count_selection_at(false, commit.position, &options);
        // A blur now and then hands over a partial batch, as focus-out does.
        if index % 47 == 46 {
            direct.flush_selections(&options);
            spooled.finish(&options);
        }
    }
    // Destroy.
    direct.flush_selections(&options);
    spooled.finish(&options);
    direct.store.flush().unwrap();

    let spooled_store = TypingStatisticsStore::new(&spooled_directory);
    let (selection_lines, efficiency_lines) = ingest(&spool, &spooled_store);
    spooled_store.flush().unwrap();
    assert!(selection_lines > 9, "{selection_lines}");
    assert!(efficiency_lines > 9, "{efficiency_lines}");

    let direct_bytes = fs::read(direct_directory.join(STATISTICS_FILE)).unwrap();
    let spooled_bytes = fs::read(spooled_directory.join(STATISTICS_FILE)).unwrap();
    assert_eq!(
        String::from_utf8_lossy(&spooled_bytes),
        String::from_utf8_lossy(&direct_bytes)
    );
    // Something was counted, readings included, so the equality above is about real numbers.
    let written = direct.store.load().unwrap();
    assert_eq!(written.selections.total(), 300);
    assert_eq!(written.efficiency.commits, efficiency_counted);
    assert_eq!(spelling_keys(&options, "拟好"), Some(5));
    assert_ne!(
        written.efficiency.spelled_keys,
        written.efficiency.typed_keys
    );
    assert!(spool::ready_segments(&spool.ready_directory())
        .unwrap()
        .is_empty());
}

/// Statistics turned off in the file: both paths drop the counts the same way, with nothing written.
#[test]
fn spooled_statistics_replay_to_the_same_file_when_statistics_are_off() {
    let root = tempfile::tempdir().unwrap();
    let options = pinyin_options(&root.path().join("engine"));
    let direct_directory = root.path().join("direct");
    let spooled_directory = root.path().join("spooled");
    for directory in [&direct_directory, &spooled_directory] {
        fs::create_dir_all(directory).unwrap();
        TypingStatisticsStore::new(directory)
            .set_enabled(false)
            .unwrap();
    }
    let mut direct = Direct {
        store: TypingStatisticsStore::new(&direct_directory),
        pending_selections: [0; RANKS + 1],
        pending_efficiency: Vec::new(),
    };
    let spool = Spool::open(SpoolConfig::new(root.path().join("spool"), None)).unwrap();
    let mut spooled = SpoolStatistics::new(Some(spool.clone()), true, false);
    for commit in commits().into_iter().take(80) {
        if let Some(efficiency) = commit.efficiency {
            direct.count_efficiency(efficiency.clone());
            spooled.count_efficiency_commit(efficiency);
        }
        direct.count_selection(commit.position, &options);
        spooled.count_selection_at(false, commit.position, &options);
    }
    direct.flush_selections(&options);
    spooled.finish(&options);
    direct.store.flush().unwrap();
    let spooled_store = TypingStatisticsStore::new(&spooled_directory);
    // The writer cannot know the file's switch; the store drops the lines when they are ingested.
    let (selection_lines, _) = ingest(&spool, &spooled_store);
    assert!(selection_lines > 0);
    spooled_store.flush().unwrap();
    assert_eq!(
        fs::read(spooled_directory.join(STATISTICS_FILE)).unwrap(),
        fs::read(direct_directory.join(STATISTICS_FILE)).unwrap()
    );
    assert_eq!(direct.store.load().unwrap().selections.total(), 0);
}

#[test]
fn spool_constants_match_client_services() {
    assert_eq!(spool::RANKS, RANKS);
    assert_eq!(spool::PLATFORMS, telemetry::PLATFORMS);
    assert_eq!(spool::MAX_LINE_BYTES, telemetry::MAX_EVENT_BYTES);
    assert_eq!(spool::MAX_MESSAGE_CHARS, telemetry::MAX_MESSAGE_CHARS);
    assert_eq!(spool::MAX_STACK_BYTES, telemetry::MAX_STACK_BYTES);
    // host-api's SELECTION_BATCH and EFFICIENCY_BATCH_LIMIT (crates/host-api/src/lib.rs) are private; these are their values.
    assert_eq!(SELECTION_BATCH, 32);
    assert_eq!(EFFICIENCY_BATCH_LIMIT, 256);
    for platform in spool::PLATFORMS {
        assert_eq!(telemetry::canonical_platform(platform), Some(platform));
    }
}

/// The spool reads `usage_reporting_consent` without client-core; for every contract case it finds the epoch client-core's store reports, in the form `with_consent_epoch` compares with.
#[test]
fn spool_reads_the_reporting_consent_as_client_core_does() {
    let cases: Value = serde_json::from_str(CASES).unwrap();
    for case in cases["consent"].as_array().unwrap() {
        let directory = tempfile::tempdir().unwrap();
        let document = json!({
            "format_version": 1,
            "revision": 1,
            "preferences": {
                "scheme": "wubi",
                "candidate_page_size": 7,
                "learning": true,
                "chinese_punctuation": true,
                "usage_reporting": case["usage_reporting"],
                "usage_reporting_consent": case["usage_reporting_consent"],
            },
        });
        fs::write(
            directory.path().join("preferences.json"),
            serde_json::to_vec(&document).unwrap(),
        )
        .unwrap();
        let client_core = PreferencesStore::new(directory.path())
            .with_usage_reporting_consent(|enabled, consent| {
                consent
                    .filter(|_| enabled)
                    .map(|consent| consent.epoch.to_string())
            })
            .unwrap_or_else(|error| panic!("{}: {error}", case["name"]));
        assert_eq!(
            spool::consent_epoch(directory.path()),
            client_core,
            "{}",
            case["name"]
        );
        assert_eq!(
            client_core.as_deref(),
            case["epoch"].as_str(),
            "{}",
            case["name"]
        );
    }
}
