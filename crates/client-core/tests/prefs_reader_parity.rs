//! engine-runtime's `prefs::reader` reads the same typing values as `PreferencesStore::load`: for the six released documents, a missing document under every edition with and without a prepared state directory, and a generated mutation corpus (each typing key removed, set to its factory value, set to a value of the wrong type, plus the read migrations' triggers and the typing range checks). Where client-core refuses a document the reader refuses it too.
//!
//! Opaque typing keys are the document's JSON in the reader and client-core's re-serialization in `typing_preferences_from!`; they are compared after client-core deserializes the reader's value, which is what any consumer that interprets them does (see the reader's module documentation).

use msime_client_base::file_lock::{open_lock_file, ScopedFileLock};
use msime_client_core::edition::Edition;
use msime_client_core::preferences::{Preferences, PreferencesStore};
use msime_engine_runtime::platform::compiled_platform;
use msime_engine_runtime::prefs::edition::EditionTyping;
use msime_engine_runtime::prefs::reader::{self, LOCK_FILE};
use msime_engine_runtime::prefs::typing::{
    TypingPreferences, TYPING_FIELDS_JSON, TYPING_FIELD_KEYS,
};
use msime_engine_runtime::support::lock::{self, FileLock};
use serde_json::{json, Map, Value};
use std::path::{Path, PathBuf};
use std::sync::mpsc;
use std::time::Duration;

fn repository() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../..")
}

/// The released preference documents, by file stem.
fn released_documents() -> Vec<(String, Value)> {
    let directory = repository().join("crates/client-core/tests/fixtures/released-preferences");
    let mut documents: Vec<(String, Value)> = std::fs::read_dir(&directory)
        .unwrap_or_else(|error| panic!("{}: {error}", directory.display()))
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

fn as_object(typing: &TypingPreferences) -> Map<String, Value> {
    match serde_json::to_value(typing).unwrap() {
        Value::Object(object) => object,
        other => panic!("TypingPreferences serialized as {other}"),
    }
}

/// What client-core reads: the typing subset of `PreferencesStore::load`, or its error.
fn client_core(store: &PreferencesStore) -> Result<Map<String, Value>, String> {
    store
        .load()
        .map(|snapshot| {
            as_object(&msime_engine_runtime::typing_preferences_from!(
                snapshot.preferences
            ))
        })
        .map_err(|error| error.to_string())
}

/// What the reader reads, with every opaque value put through client-core's own field type.
fn engine_runtime(
    directory: &Path,
    edition: Option<&str>,
    opaque: &[String],
) -> Result<Map<String, Value>, String> {
    let read = reader::read(directory, edition).map_err(|error| error.to_string())?;
    let mut typing = as_object(&read.typing);
    let factory = serde_json::to_value(Preferences::default()).unwrap();
    for key in opaque {
        let mut preferences = factory.clone();
        preferences[key.as_str()] = typing[key.as_str()].clone();
        let preferences: Preferences = serde_json::from_value(preferences)
            .map_err(|error| format!("client-core cannot read the reader's {key}: {error}"))?;
        let normalized = as_object(&msime_engine_runtime::typing_preferences_from!(preferences));
        typing.insert(key.clone(), normalized[key.as_str()].clone());
    }
    Ok(typing)
}

fn assert_same(
    case: &str,
    expected: Result<Map<String, Value>, String>,
    actual: Result<Map<String, Value>, String>,
) {
    match (expected, actual) {
        (Ok(expected), Ok(actual)) => {
            assert_eq!(expected.len(), TYPING_FIELD_KEYS.len(), "{case}");
            for key in TYPING_FIELD_KEYS {
                assert_eq!(actual.get(key), expected.get(key), "{case}: {key}");
            }
        }
        (Err(_), Err(_)) => {}
        (Ok(_), Err(error)) => panic!("{case}: client-core reads it, the reader refuses: {error}"),
        (Err(error), Ok(_)) => {
            panic!("{case}: client-core refuses it ({error}), the reader reads it")
        }
    }
}

/// Writes `document` into `directory` and compares both readers under `edition`.
fn compare_document(
    case: &str,
    directory: &Path,
    document: &Value,
    edition: &'static Edition,
    opaque: &[String],
) {
    std::fs::write(
        directory.join(reader::DOCUMENT_FILE),
        serde_json::to_vec(document).unwrap(),
    )
    .unwrap();
    assert_same(
        case,
        client_core(&PreferencesStore::for_edition(directory, edition)),
        engine_runtime(directory, Some(&edition.id), opaque),
    );
}

fn edition(id: &str) -> &'static Edition {
    Edition::all()
        .iter()
        .find(|edition| edition.id == id)
        .unwrap_or_else(|| panic!("no edition {id}"))
}

#[test]
fn the_shared_constants_are_client_cores() {
    assert_eq!(
        reader::AI_PROVIDERS,
        msime_client_core::preferences::AI_PROVIDERS
    );
    assert_eq!(
        msime_engine_runtime::prefs::migrations::RETIRED_VOLCENGINE_MODELS,
        msime_client_core::preferences::RETIRED_VOLCENGINE_MODELS
    );
    for endpoint in [
        "",
        " ",
        "https://ark.cn-beijing.volces.com/api/v3",
        "https://volces.com",
        "https://example.com/v1",
        "not a url",
    ] {
        for model in [
            "doubao-seed-1.6",
            " doubao-seed-1.6-flash ",
            "doubao-pro",
            "",
        ] {
            assert_eq!(
                msime_engine_runtime::prefs::migrations::volcengine_successor_model(
                    endpoint, model
                ),
                msime_client_core::preferences::volcengine_successor_model(endpoint, model),
                "{endpoint:?} {model:?}"
            );
        }
    }
    for credential in [
        "",
        " \t\r\n",
        "AKID",
        " AKID ",
        "<secret>",
        "<",
        "FAKESECRET_1",
        "x>",
    ] {
        assert_eq!(
            msime_engine_runtime::prefs::migrations::usable_credential(credential),
            msime_client_core::translation::usable_credential(credential),
            "{credential:?}"
        );
    }
    assert_eq!(EditionTyping::all().len(), Edition::all().len());
}

#[test]
fn released_documents_read_the_same_under_every_edition() {
    let opaque = opaque_keys();
    for (release, document) in released_documents() {
        for edition in Edition::all() {
            let directory = tempfile::tempdir().unwrap();
            let case = format!("{release} under {}", edition.id);
            std::fs::write(
                directory.path().join(reader::DOCUMENT_FILE),
                serde_json::to_vec(&document).unwrap(),
            )
            .unwrap();
            let expected = client_core(&PreferencesStore::for_edition(directory.path(), edition));
            assert!(expected.is_ok(), "{case}: {expected:?}");
            assert_same(
                &case,
                expected,
                engine_runtime(directory.path(), Some(&edition.id), &opaque),
            );
        }
    }
}

#[test]
fn a_missing_document_reads_the_same_under_every_edition() {
    let opaque = opaque_keys();
    for edition in Edition::all() {
        for prepared in [false, true] {
            let directory = tempfile::tempdir().unwrap();
            if prepared {
                std::fs::create_dir_all(directory.path().join("user").join("dictionaries"))
                    .unwrap();
            }
            let case = format!("missing under {} (prepared: {prepared})", edition.id);
            assert_same(
                &case,
                client_core(&PreferencesStore::for_edition(directory.path(), edition)),
                engine_runtime(directory.path(), Some(&edition.id), &opaque),
            );
            // The same edition found through the directory's record instead of the caller.
            edition.record_in(directory.path()).unwrap();
            assert_same(
                &format!("{case}, recorded"),
                client_core(&PreferencesStore::new(directory.path())),
                engine_runtime(directory.path(), None, &opaque),
            );
        }
    }
}

/// A value of the wrong JSON type for a key whose factory value is `value`.
fn wrong_type(value: &Value) -> Value {
    match value {
        Value::Bool(_) | Value::Number(_) => json!("invalid"),
        Value::String(_) | Value::Object(_) | Value::Array(_) | Value::Null => json!(42),
    }
}

fn preferences_mut(document: &mut Value) -> &mut Map<String, Value> {
    document["preferences"].as_object_mut().unwrap()
}

/// Sets `path` under `preferences`, creating the objects on the way.
fn set(document: &mut Value, path: &[&str], value: Value) {
    let (leaf, parents) = path.split_last().unwrap();
    let mut node = &mut document["preferences"];
    for key in parents {
        if !node.get(*key).is_some_and(Value::is_object) {
            node[*key] = json!({});
        }
        node = &mut node[*key];
    }
    node[*leaf] = value;
}

/// The triggers of each read migration and the typing range checks, as edits of a document.
type Mutation = (&'static str, Box<dyn Fn(&mut Value)>);

fn mutation(name: &'static str, edit: impl Fn(&mut Value) + 'static) -> Mutation {
    (name, Box::new(edit))
}

fn targeted_mutations() -> Vec<Mutation> {
    let remove = |key: &'static str| {
        move |document: &mut Value| {
            preferences_mut(document).remove(key);
        }
    };
    vec![
        mutation("page size 0", |d: &mut Value| {
            set(d, &["candidate_page_size"], json!(0))
        }),
        mutation("page size 11", |d: &mut Value| {
            set(d, &["candidate_page_size"], json!(11))
        }),
        mutation("ai candidate limit 0", |d: &mut Value| {
            set(d, &["ai_assistant", "candidate_limit"], json!(0))
        }),
        mutation("ai provider unknown", |d: &mut Value| {
            set(d, &["ai_assistant", "provider"], json!("nobody"))
        }),
        mutation("mixed minimum prefix 0", |d: &mut Value| {
            set(d, &["mixed_input", "minimum_prefix"], json!(0))
        }),
        mutation("mixed first page count 4", |d: &mut Value| {
            set(d, &["mixed_input", "first_page_count"], json!(4))
        }),
        mutation("frequency trigger 11", |d: &mut Value| {
            set(d, &["frequency", "trigger_count"], json!(11))
        }),
        mutation("frequency step 0", |d: &mut Value| {
            set(d, &["frequency", "linear_step"], json!(0))
        }),
        mutation("helpcode trigger letter", |d: &mut Value| {
            set(d, &["shuangpin_helpcode", "trigger_key"], json!("a"))
        }),
        mutation("no touch schemes", |d: &mut Value| {
            set(d, &["touch_keyboard_schemes"], json!({"enabled": []}))
        }),
        mutation("selected touch scheme not enabled", |d: &mut Value| {
            set(
                d,
                &["touch_keyboard_schemes"],
                json!({"enabled": ["quanpin"], "selected": "wubi"}),
            )
        }),
        mutation("wubi selection on paging keys", |d: &mut Value| {
            set(
                d,
                &["wubi_candidate_selection"],
                json!({"enabled": true, "second_key": ",", "third_key": "."}),
            );
            set(d, &["navigation", "comma_period"], json!(true));
        }),
        mutation("wubi selection malformed", |d: &mut Value| {
            set(
                d,
                &["wubi_candidate_selection"],
                json!({"enabled": true, "second_key": "ab", "third_key": "."}),
            )
        }),
        mutation("newer wubi profile", |d: &mut Value| {
            set(d, &["wubi_profile"], json!("wubi2099"))
        }),
        mutation("newer korean layout", |d: &mut Value| {
            set(d, &["korean", "layout"], json!("sebeolsik"))
        }),
        mutation("newer cantonese method", |d: &mut Value| {
            set(d, &["cantonese", "input_method"], json!("yale"))
        }),
        mutation("newer traditional variant", |d: &mut Value| {
            set(d, &["traditional_chinese_variant"], json!("s2hk"))
        }),
        mutation(
            "smart punctuation before its migration",
            move |d: &mut Value| {
                for key in [
                    "smart_punctuation",
                    "smart_punctuation_repeat",
                    "smart_punctuation_direct_digit",
                    "smart_punctuation_direct_letter",
                    "smart_punctuation_space_convert",
                ] {
                    set(d, &[key], json!(false));
                }
                remove("smart_punctuation_migrated")(d);
            },
        ),
        mutation("smart punctuation after its migration", |d: &mut Value| {
            set(d, &["smart_punctuation"], json!(false));
            set(d, &["smart_punctuation_migrated"], json!(true));
        }),
        mutation(
            "keyboard reranker before its migration",
            move |d: &mut Value| {
                set(d, &["sentence_association", "word_lattice"], json!(true));
                set(
                    d,
                    &["sentence_association", "neural_keyboard"],
                    json!(false),
                );
                remove("keyboard_reranker_migrated")(d);
            },
        ),
        mutation(
            "keyboard reranker with the lattice off",
            move |d: &mut Value| {
                set(d, &["sentence_association", "word_lattice"], json!(false));
                set(
                    d,
                    &["sentence_association", "neural_keyboard"],
                    json!(false),
                );
                remove("keyboard_reranker_migrated")(d);
            },
        ),
        mutation("implicit AI translation", move |d: &mut Value| {
            set(
                d,
                &["ai_assistant"],
                json!({"enabled": true, "provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-v4-flash"}),
            );
            set(d, &["translation_ai"], json!(false));
            set(d, &["translation_account"], json!(false));
            set(
                d,
                &["tencent_tmt"],
                json!({"enabled": true, "secret_id": "", "secret_key": ""}),
            );
            set(d, &["niutrans"], json!({"enabled": false}));
            set(d, &["custom_translation"], json!({}));
            remove("translation_ai_migrated")(d);
        }),
        mutation(
            "implicit AI translation with tencent configured",
            move |d: &mut Value| {
                set(
                    d,
                    &["ai_assistant"],
                    json!({"enabled": true, "provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-v4-flash"}),
                );
                set(
                    d,
                    &["tencent_tmt"],
                    json!({"secret_id": "AKID", "secret_key": "real"}),
                );
                remove("translation_ai_migrated")(d);
            },
        ),
        mutation("tencent switch of the wrong type", |d: &mut Value| {
            set(d, &["tencent_tmt"], json!({"enabled": "yes"}))
        }),
        mutation("niutrans switch of the wrong type", |d: &mut Value| {
            set(d, &["niutrans"], json!({"enabled": 1}))
        }),
        mutation("migration flag of the wrong type", |d: &mut Value| {
            set(d, &["keyboard_reranker_migrated"], json!("yes"))
        }),
        mutation("retired volcengine models", |d: &mut Value| {
            set(
                d,
                &["ai_assistant"],
                json!({"provider": "volcengine", "endpoint": "", "model": "doubao-seed-1.6", "endpoints": {"volcengine": "https://ark.cn-beijing.volces.com/api/v3"}, "models": {"volcengine": "doubao-seed-1.6-flash"}}),
            )
        }),
        mutation("volcengine models on another gateway", |d: &mut Value| {
            set(
                d,
                &["ai_assistant"],
                json!({"provider": "volcengine", "endpoint": "https://example.com/v1", "model": "doubao-seed-1.6"}),
            )
        }),
        mutation("unknown envelope key", |d: &mut Value| {
            d["extra"] = json!(1)
        }),
        mutation("newer format version", |d: &mut Value| {
            d["format_version"] = json!(2)
        }),
    ]
}

#[test]
fn the_mutation_corpus_reads_the_same() {
    let opaque = opaque_keys();
    let factory = as_object(&TypingPreferences::defaults(
        EditionTyping::full(),
        compiled_platform(),
    ));
    let targeted = targeted_mutations();
    let mut compared = 0;
    for (release, original) in released_documents() {
        for edition in [edition("full"), edition("wubi")] {
            let directory = tempfile::tempdir().unwrap();
            let mut compare = |case: String, document: &Value| {
                compare_document(&case, directory.path(), document, edition, &opaque);
                compared += 1;
            };
            for key in TYPING_FIELD_KEYS {
                let mut removed = original.clone();
                preferences_mut(&mut removed).remove(key);
                compare(
                    format!("{release} under {}: {key} removed", edition.id),
                    &removed,
                );

                let mut factory_value = original.clone();
                preferences_mut(&mut factory_value).insert(key.to_owned(), factory[key].clone());
                compare(
                    format!("{release} under {}: {key} at its factory value", edition.id),
                    &factory_value,
                );

                let mut invalid = original.clone();
                preferences_mut(&mut invalid).insert(key.to_owned(), wrong_type(&factory[key]));
                compare(
                    format!("{release} under {}: {key} of the wrong type", edition.id),
                    &invalid,
                );
            }
            for (name, mutate) in &targeted {
                let mut document = original.clone();
                mutate(&mut document);
                compare(format!("{release} under {}: {name}", edition.id), &document);
            }
        }
    }
    assert_eq!(
        compared,
        6 * 2 * (3 * TYPING_FIELD_KEYS.len() + targeted.len())
    );
}

#[test]
fn a_held_client_base_lock_blocks_the_reader() {
    let directory = tempfile::tempdir().unwrap();
    let store = PreferencesStore::new(directory.path());
    let snapshot = store.load().unwrap();
    store.save(snapshot.revision, snapshot.preferences).unwrap();
    let writer =
        ScopedFileLock::exclusive(open_lock_file(directory.path().join(LOCK_FILE)).unwrap())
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
        "the reader finished while client-base held the preferences lock"
    );
    drop(writer);
    assert_eq!(
        receiver
            .recv_timeout(Duration::from_secs(10))
            .expect("the reader finishes once the lock is released")
            .unwrap(),
        1
    );
    reading.join().unwrap();
}

#[test]
fn the_reader_lock_keeps_client_base_writers_out() {
    let directory = tempfile::tempdir().unwrap();
    let path = directory.path().join(LOCK_FILE);
    let shared = FileLock::try_shared(lock::open_lock_file(&path).unwrap())
        .unwrap()
        .unwrap();
    assert!(
        ScopedFileLock::try_exclusive(open_lock_file(&path).unwrap())
            .unwrap()
            .is_none()
    );
    assert!(ScopedFileLock::try_shared(open_lock_file(&path).unwrap())
        .unwrap()
        .is_some());
    drop(shared);
    let exclusive = FileLock::exclusive(lock::open_private_lock_file(&path).unwrap()).unwrap();
    assert!(ScopedFileLock::try_shared(open_lock_file(&path).unwrap())
        .unwrap()
        .is_none());
    drop(exclusive);
    assert!(
        ScopedFileLock::try_exclusive(open_lock_file(&path).unwrap())
            .unwrap()
            .is_some()
    );
}
