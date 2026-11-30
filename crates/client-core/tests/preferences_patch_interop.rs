//! engine-runtime's `prefs::patch::apply_patch` next to client-core's own writers on one preferences directory: client-core's `PreferencesStore::apply_patch` and `save` and the engine patch take turns from two threads without losing an update and with strictly increasing revisions, and every document the engine patch accepts still loads with `PreferencesStore::load`. The property test generates patches over the six released documents from a fixed seed: typing keys set to values other documents hold, to their default, to a value of the wrong type or removed, nested typing members out of range, keys outside the typing schema reshaped, removed or added, and keys a newer version wrote.

use msime_client_core::preferences::{Preferences, PreferencesError, PreferencesStore};
use msime_engine_runtime::prefs::patch::{apply_patch, PatchError};
use msime_engine_runtime::prefs::reader::DOCUMENT_FILE;
use msime_engine_runtime::prefs::typing::{TYPING_FIELDS_JSON, TYPING_FIELD_KEYS};
use serde_json::{json, Map, Value};
use std::path::{Path, PathBuf};
use std::sync::{Arc, Barrier};

fn repository() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../..")
}

/// The released preference documents, by file stem.
fn released_documents() -> Vec<(String, Value)> {
    let directory = repository().join("crates/client-core/tests/fixtures/released-preferences");
    let mut documents: Vec<(String, Value)> = std::fs::read_dir(&directory)
        .unwrap()
        .map(|entry| entry.unwrap().path())
        .filter(|path| {
            path.extension()
                .is_some_and(|extension| extension == "json")
        })
        .map(|path| {
            (
                path.file_stem().unwrap().to_str().unwrap().to_owned(),
                serde_json::from_slice(&std::fs::read(&path).unwrap()).unwrap(),
            )
        })
        .collect();
    documents.sort_by(|left, right| left.0.cmp(&right.0));
    assert_eq!(documents.len(), 6, "{}", directory.display());
    documents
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

#[test]
fn interleaved_writers_never_lose_an_update() {
    const ROUNDS: usize = 40;
    let (_, document) = released_documents().remove(0);
    let directory = with_document(&document);
    let start = PreferencesStore::new(directory.path())
        .load()
        .unwrap()
        .revision;
    let barrier = Arc::new(Barrier::new(2));

    let path = directory.path().to_path_buf();
    let gate = Arc::clone(&barrier);
    // client-core alternates its own patch and a full save; only it writes `candidate_page_size`.
    let rust = std::thread::spawn(move || {
        let store = PreferencesStore::new(&path);
        gate.wait();
        let mut written = Vec::new();
        for round in 0..ROUNDS {
            let value = if round.is_multiple_of(2) { 7 } else { 8 };
            loop {
                let snapshot = store.load().unwrap();
                let result = if round.is_multiple_of(2) {
                    store.apply_patch(snapshot.revision, &json!({"candidate_page_size": value}))
                } else {
                    let mut preferences = snapshot.preferences.clone();
                    preferences.candidate_page_size = value;
                    store.save(snapshot.revision, preferences)
                };
                match result {
                    Ok(saved) => {
                        assert_eq!(saved.preferences.candidate_page_size, value);
                        written.push(saved.revision);
                        break;
                    }
                    Err(PreferencesError::Conflict) => continue,
                    Err(error) => panic!("client-core round {round}: {error}"),
                }
            }
        }
        written
    });

    let path = directory.path().to_path_buf();
    let gate = Arc::clone(&barrier);
    // The engine patch toggles `chinese_english_spacing`, which only it writes, and leaves a document client-core loads every time.
    let engine = std::thread::spawn(move || {
        let store = PreferencesStore::new(&path);
        gate.wait();
        let mut written = Vec::new();
        for round in 0..ROUNDS {
            let value = round.is_multiple_of(2);
            loop {
                let revision = store.load().unwrap().revision;
                match apply_patch(&path, revision, &json!({"chinese_english_spacing": value})) {
                    Ok(patched) => {
                        assert!(patched.written, "round {round}");
                        written.push(patched.revision);
                        let loaded = store
                            .load()
                            .unwrap_or_else(|error| panic!("engine round {round}: {error}"));
                        assert!(loaded.revision >= patched.revision);
                        break;
                    }
                    Err(PatchError::Stale) => continue,
                    Err(error) => panic!("engine round {round}: {error}"),
                }
            }
        }
        written
    });

    let rust = rust.join().unwrap();
    let engine = engine.join().unwrap();
    for written in [&rust, &engine] {
        assert!(
            written.windows(2).all(|pair| pair[0] < pair[1]),
            "{written:?}"
        );
    }
    let mut all: Vec<u64> = rust.iter().chain(&engine).copied().collect();
    all.sort_unstable();
    let expected: Vec<u64> = (start + 1..=start + 2 * ROUNDS as u64).collect();
    assert_eq!(
        all, expected,
        "every write took the next revision exactly once"
    );
    let last = PreferencesStore::new(directory.path()).load().unwrap();
    assert_eq!(last.revision, start + 2 * ROUNDS as u64);
    assert_eq!(
        last.preferences.candidate_page_size,
        if (ROUNDS - 1).is_multiple_of(2) { 7 } else { 8 }
    );
    assert_eq!(
        last.preferences.chinese_english_spacing,
        (ROUNDS - 1).is_multiple_of(2)
    );
}

/// A small deterministic generator, so a failure names the seed and the case reproduces.
struct Generator(u64);

impl Generator {
    fn next(&mut self) -> u64 {
        // xorshift64*
        self.0 ^= self.0 >> 12;
        self.0 ^= self.0 << 25;
        self.0 ^= self.0 >> 27;
        self.0.wrapping_mul(0x2545_f491_4f6c_dd1d)
    }

    fn below(&mut self, bound: usize) -> usize {
        (self.next() % bound as u64) as usize
    }

    fn pick<'a, T>(&mut self, items: &'a [T]) -> &'a T {
        &items[self.below(items.len())]
    }
}

fn opaque_keys() -> Vec<String> {
    let document: Value = serde_json::from_str(TYPING_FIELDS_JSON).unwrap();
    document["fields"]
        .as_array()
        .unwrap()
        .iter()
        .filter(|field| field["opaque"] == true)
        .map(|field| field["key"].as_str().unwrap().to_owned())
        .collect()
}

/// A value of a different JSON type than `value`.
fn wrong_type(value: &Value) -> Value {
    match value {
        Value::Bool(_) => json!(3),
        Value::Number(_) => json!("3"),
        Value::String(_) => json!(7),
        Value::Array(_) => json!({"x": 1}),
        Value::Object(_) => json!(false),
        Value::Null => json!("x"),
    }
}

/// Every value some document (or client-core's default) holds for a key.
fn known_values(documents: &[(String, Value)]) -> Map<String, Value> {
    let defaults = serde_json::to_value(Preferences::default()).unwrap();
    let mut values: Map<String, Value> = Map::new();
    for preferences in documents
        .iter()
        .map(|(_, document)| &document["preferences"])
        .chain([&defaults])
    {
        for (key, value) in preferences.as_object().unwrap() {
            let entry = values.entry(key.clone()).or_insert_with(|| json!([]));
            let list = entry.as_array_mut().unwrap();
            if !list.contains(value) {
                list.push(value.clone());
            }
        }
    }
    values
}

/// One generated change to `preferences`, the patch member that makes it.
fn generate_member(
    generator: &mut Generator,
    preferences: &Map<String, Value>,
    values: &Map<String, Value>,
    opaque: &[String],
) -> (String, Value) {
    let typed: Vec<&str> = TYPING_FIELD_KEYS
        .iter()
        .copied()
        .filter(|key| !opaque.iter().any(|opaque| opaque == key))
        // The store owns these; their rules have their own tests.
        .filter(|key| !matches!(*key, "usage_reporting" | "fuzzy_pinyin"))
        .collect();
    let other: Vec<&String> = preferences
        .keys()
        .filter(|key| !TYPING_FIELD_KEYS.contains(&key.as_str()) || opaque.contains(key))
        .filter(|key| key.as_str() != "usage_reporting_consent")
        .collect();
    let candidates = |key: &str| -> Vec<Value> {
        values
            .get(key)
            .and_then(Value::as_array)
            .cloned()
            .unwrap_or_default()
    };
    match generator.below(9) {
        // A typing key set to a value some document holds.
        0 | 1 => {
            let key = *generator.pick(&typed);
            let candidates = candidates(key);
            if candidates.is_empty() {
                return (key.to_owned(), Value::Null);
            }
            (key.to_owned(), generator.pick(&candidates).clone())
        }
        // A typing key with the wrong JSON type, or removed.
        2 => {
            let key = *generator.pick(&typed);
            let stored = preferences.get(key).cloned().unwrap_or(json!(true));
            if generator.below(2) == 0 {
                (key.to_owned(), wrong_type(&stored))
            } else {
                (key.to_owned(), Value::Null)
            }
        }
        // A nested typing member, sometimes out of range.
        3 => {
            let (key, member, highest) = *generator.pick(&[
                ("mixed_input", "minimum_prefix", 9),
                ("mixed_input", "first_page_count", 4),
                ("frequency", "trigger_count", 11),
                ("ai_assistant", "candidate_limit", 11),
            ]);
            let value = generator.below(highest + 1);
            (key.to_owned(), json!({ member: value }))
        }
        // A key outside the typing schema set to a value some document holds.
        4 | 5 => {
            let key = generator.pick(&other).as_str();
            let mut candidates = candidates(key);
            candidates.extend(preferences.get(key).cloned());
            (key.to_owned(), generator.pick(&candidates).clone())
        }
        // A key outside the typing schema reshaped or removed.
        6 => {
            let key = generator.pick(&other).as_str();
            if generator.below(2) == 0 {
                (key.to_owned(), wrong_type(&preferences[key]))
            } else {
                (key.to_owned(), Value::Null)
            }
        }
        // A key outside the typing schema that the document does not hold.
        7 => {
            let absent: Vec<&String> = values
                .keys()
                .filter(|key| !preferences.contains_key(*key))
                .filter(|key| !TYPING_FIELD_KEYS.contains(&key.as_str()))
                .collect();
            if absent.is_empty() {
                return ("a_key_nobody_wrote".to_owned(), json!(1));
            }
            let key = generator.pick(&absent).as_str();
            let candidates = candidates(key);
            (key.to_owned(), generator.pick(&candidates).clone())
        }
        // The key a newer version wrote.
        _ => {
            let value = if generator.below(2) == 0 {
                json!({"nested": [generator.below(5)]})
            } else {
                json!({"nested": "reshaped"})
            };
            ("a_newer_versions_key".to_owned(), value)
        }
    }
}

#[test]
fn every_document_the_engine_patch_accepts_still_loads() {
    const SEED: u64 = 0x5eed_2026_1117;
    const CASES_PER_DOCUMENT: usize = 120;
    let documents = released_documents();
    let values = known_values(&documents);
    let opaque = opaque_keys();
    let mut generator = Generator(SEED);
    let (mut accepted, mut refused, mut compared) = (0usize, 0usize, 0usize);
    for (name, original) in &documents {
        let mut document = original.clone();
        document["preferences"]["a_newer_versions_key"] = json!({"nested": [1]});
        let preferences = document["preferences"].as_object().unwrap().clone();
        let revision = document["revision"].as_u64().unwrap();
        for case in 0..CASES_PER_DOCUMENT {
            let mut patch = Map::new();
            for _ in 0..1 + generator.below(3) {
                let (key, value) = generate_member(&mut generator, &preferences, &values, &opaque);
                patch.insert(key, value);
            }
            let patch = Value::Object(patch);
            let label = format!("{name} case {case} (seed {SEED:#x}): {patch}");
            let engine = with_document(&document);
            let before = std::fs::read(engine.path().join(DOCUMENT_FILE)).unwrap();
            match apply_patch(engine.path(), revision, &patch) {
                Ok(patched) => {
                    accepted += 1;
                    let loaded = PreferencesStore::new(engine.path())
                        .load()
                        .unwrap_or_else(|error| panic!("{label}: client-core refuses: {error}"));
                    assert_eq!(loaded.revision, patched.revision, "{label}");
                    // Where client-core accepts the same patch, both writers leave the same typing values.
                    let rust = with_document(&document);
                    if let Ok(saved) =
                        PreferencesStore::new(rust.path()).apply_patch(revision, &patch)
                    {
                        compared += 1;
                        let reloaded = PreferencesStore::new(rust.path()).load().unwrap();
                        assert_eq!(reloaded.revision, saved.revision, "{label}");
                        assert_eq!(
                            msime_engine_runtime::typing_preferences_from!(loaded.preferences),
                            msime_engine_runtime::typing_preferences_from!(reloaded.preferences),
                            "{label}"
                        );
                    }
                }
                Err(_) => {
                    refused += 1;
                    assert_eq!(
                        std::fs::read(engine.path().join(DOCUMENT_FILE)).unwrap(),
                        before,
                        "{label}: a refused patch wrote"
                    );
                }
            }
        }
    }
    // The generator has to reach both sides for the property to mean anything.
    assert!(accepted > 100, "accepted {accepted}, refused {refused}");
    assert!(refused > 100, "accepted {accepted}, refused {refused}");
    assert!(compared > 50, "compared {compared}");
}
