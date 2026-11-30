//! Snapshots of what the host goldens (`tests/golden_replay_host.rs`) cannot see: the `EngineOptions` a session holds after `msime_client_create` and after every branch of `HostSession::apply_pending`, the session state around them (page size, key grid, rerankers) and the diagnostic lines those paths report. The preference-to-`EngineOptions` mapping (`HostOptions::into_engine_options`, the options block of `apply_pending`) is about to move; these files are its guard.
//!
//! Every case is a list of steps on fresh temporary roots; each step records the call's outcome, the diagnostic lines it reported, the session state and `format!("{:#?}", options)`. The temporary root, in every spelling, becomes `$ROOT`, and the per-keystroke calibration time of a bundled sentence model (`page 0.2 ms`) becomes `page $MS ms`; nothing else is normalised. Each case runs twice in this process and both runs must be identical.
//!
//! The expected files are `crates/host-api/tests/golden/engine-options/<case>.txt`. A normal run compares and fails on any difference, missing or extra file. `MSIME_ENGINE_OPTIONS_RECORD=1` with `MSIME_ENGINE_OPTIONS_OUT=<dir>` writes the files there instead (a relative directory is taken from the repository root), and `MSIME_HOST_TEST_REPO=<repository root>` reads the expected files and the fixtures from another checkout (the Android run pushes one to the device, `platforms/android/tests/device/host-api-goldens.sh`).

use super::*;
use msime_client_core::preferences as prefs;
use std::collections::{BTreeMap, BTreeSet};
use std::ffi::CStr;
use std::fmt::Write as _;
use std::path::{Path, PathBuf};
use std::sync::PoisonError;
use std::thread::ThreadId;

const RECORD_VARIABLE: &str = "MSIME_ENGINE_OPTIONS_RECORD";
const OUT_VARIABLE: &str = "MSIME_ENGINE_OPTIONS_OUT";
const REPOSITORY_VARIABLE: &str = "MSIME_HOST_TEST_REPO";

/// Released preference documents crossed with an edition that do not validate as a HostOptions document, with the reason. The matrix asserts this list is exactly the set of combinations that fail, so a combination is never dropped silently.
const NOT_VALIDATING: &[(&str, &str, &str)] = &[];

/// Fields `apply_pending` assigns from the preferences (lib.rs, the options block of `apply_pending`). Across the `rebuild-*` cases each must change at least once, unless [`constant_on_this_host`] names it.
const APPLY_PENDING_FIELDS: &[&str] = &[
    "scheme",
    "vietnamese_input_method",
    "vietnamese_tone_style",
    "korean_layout",
    "shuangpin_profile",
    "shuangpin_custom_profile",
    "shuangpin_preedit_uses_raw",
    "shuangpin_preedit_separated",
    "force_cantonese_shuangpin",
    "cantonese_output_conversion",
    "single_character_only",
    "caret_edit_suffix",
    "learning",
    "next_word_prediction",
    "learn_english_on_enter",
    "autocorrect_transposition",
    "autocorrect_neighbor",
    "fuzzy_pinyin_rules",
    "wubi_mixed_pinyin",
    "wubi_z_wildcard",
    "wubi_profile",
    "wubi_reverse_code",
    "frequency_mode",
    "frequency_trigger_count",
    "frequency_linear_step",
    "mixed_candidates",
    "mixed_english",
    "english_minimum_prefix",
    "english_first_page_count",
    "mixed_emoji",
    "mixed_kaomoji",
    "mixed_symbols",
    "mixed_japanese",
    "multilingual_languages",
    "quick_phrase_candidates",
    "quick_phrase_frequency",
    "local_unicode",
    "local_date_time",
    "local_date_time_inline",
    "local_date_time_menu",
    "local_quick_phrase",
    "local_emoji",
    "local_kaomoji",
    "local_super_jianpin",
    "local_super_jianpin_slash",
    "local_temporary_english",
    "local_temporary_japanese",
    "local_expression",
    "local_command",
    "local_mention",
    "local_chaizi",
    "local_symbol",
    "local_shift_letter_entry",
    "chaizi_traditional_output",
    "helpcode",
    "strict_quanpin_helpcode",
    "grid_helpcode",
    "show_helpcode",
    "helpcode_schema",
    "helpcode_trigger_key",
    "shuangpin_helpcode_modes",
    "command_table",
    "mention_entries",
    "quick_phrase_table",
    "helpcode_table",
    "sentence_association",
    "first_page_rows",
    "sentence_alternatives",
    "paired_punctuation",
    "punctuation_lock",
    "chinese_punctuation",
    "corner_quotes",
    "hollow_brackets",
    "enumeration_comma_backslash",
    "enumeration_comma_slash",
];

/// Assigned fields no preference can change on the host this test is compiled for, with the reason.
fn constant_on_this_host() -> Vec<(&'static str, &'static str)> {
    let platform = ffi::host::compiled_platform();
    let mut constant = vec![(
        "sentence_alternatives",
        "apply_pending always sets it to true, as create does",
    )];
    if !CARET_EDIT_SUFFIX_HOST {
        constant.push((
            "caret_edit_suffix",
            "CARET_EDIT_SUFFIX_HOST is false: touch hosts never hand it to the Engine",
        ));
    }
    if !platform.shows_next_word_prediction() {
        constant.push((
            "next_word_prediction",
            "this host does not show next-word predictions (HostPlatform::shows_next_word_prediction)",
        ));
    }
    if !platform.reads_mixed_input_minimum_prefix() {
        constant.push((
            "english_minimum_prefix",
            "this host does not read mixed_input.minimum_prefix (HostPlatform::reads_mixed_input_minimum_prefix)",
        ));
    }
    constant
}

const PINYIN_FIXTURE: &str = "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
INSERT INTO tbl_2_n VALUES('ni''hao','nh','本地',100),('ni''hao','nh','拟好',80);
CREATE TABLE tbl_2_z(key TEXT,jp TEXT,value TEXT,weight INTEGER);
INSERT INTO tbl_2_z VALUES('zheng''fu','zf','政府',100),('zheng''fu','zf','正负',80);
CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);
CREATE INDEX idx_quick_parases_key_weight ON quick_parases(key,weight DESC);";

fn repository() -> PathBuf {
    std::env::var_os(REPOSITORY_VARIABLE).map_or_else(
        || Path::new(env!("CARGO_MANIFEST_DIR")).join("../.."),
        PathBuf::from,
    )
}

fn expected_directory() -> PathBuf {
    repository().join("crates/host-api/tests/golden/engine-options")
}

fn text_of(path: &Path) -> String {
    path.to_str().expect("UTF-8 temporary path").to_owned()
}

/// The released preference documents (`crates/client-core/tests/fixtures/released-preferences`), by file stem.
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
            let bytes = std::fs::read(&path).unwrap();
            (
                path.file_stem().unwrap().to_str().unwrap().to_owned(),
                serde_json::from_slice(&bytes)
                    .unwrap_or_else(|error| panic!("{}: {error}", path.display())),
            )
        })
        .collect();
    documents.sort_by(|left, right| left.0.cmp(&right.0));
    assert_eq!(documents.len(), 6, "{}", directory.display());
    documents
}

/// Deep merge as `tools/host-golden/README.md` "Session options" specifies: objects merge key by key, every other value replaces.
fn merge(base: &mut Value, patch: &Value) {
    match (base, patch) {
        (Value::Object(base), Value::Object(patch)) => {
            for (key, value) in patch {
                match base.get_mut(key) {
                    Some(slot) if slot.is_object() && value.is_object() => merge(slot, value),
                    _ => {
                        base.insert(key.clone(), value.clone());
                    }
                }
            }
        }
        (base, patch) => *base = patch.clone(),
    }
}

fn default_preferences() -> Value {
    read(msime_client_default_preferences())["value"].take()
}

/// One temporary root and the spellings of it that become `$ROOT`.
struct Root {
    directory: tempfile::TempDir,
    spellings: Vec<String>,
}

impl Root {
    fn new() -> Self {
        let directory = tempfile::tempdir().unwrap();
        let base = text_of(directory.path());
        let canonical = text_of(&std::fs::canonicalize(directory.path()).unwrap());
        let spellings = if canonical == base {
            vec![base]
        } else {
            vec![canonical, base]
        };
        Self {
            directory,
            spellings,
        }
    }

    fn path(&self) -> &Path {
        self.directory.path()
    }

    fn join(&self, relative: &str) -> PathBuf {
        self.path().join(relative)
    }

    fn mentions(&self, text: &str) -> bool {
        self.spellings
            .iter()
            .any(|spelling| text.contains(spelling.as_str()))
    }

    fn normalize(&self, text: &str) -> String {
        let mut text = text.to_owned();
        for spelling in &self.spellings {
            text = text.replace(spelling.as_str(), "$ROOT");
        }
        normalize_page_time(&text)
    }
}

/// `(page 0.2 ms, limit 15.0 ms)` in a keyboard reranker line is a wall-clock measurement; the limit stays.
fn normalize_page_time(text: &str) -> String {
    const MARK: &str = "(page ";
    let mut out = String::with_capacity(text.len());
    let mut rest = text;
    while let Some(start) = rest.find(MARK) {
        let after = &rest[start + MARK.len()..];
        match after.find(" ms") {
            Some(end)
                if !after[..end].is_empty()
                    && after[..end]
                        .bytes()
                        .all(|byte| byte.is_ascii_digit() || byte == b'.') =>
            {
                out.push_str(&rest[..start + MARK.len()]);
                out.push_str("$MS");
                rest = &after[end..];
            }
            _ => {
                out.push_str(&rest[..start + MARK.len()]);
                rest = after;
            }
        }
    }
    out.push_str(rest);
    out
}

/// What the fixture root holds besides `resources/`, `dictionaries/`, `user/` and `cache/` with the minimal pinyin table and an empty `resources/msime-wubi.db` (`tools/host-golden/README.md` "Fixture").
#[derive(Clone, Copy, Default)]
struct Fixture {
    /// `state/` passed as `preferences_directory`.
    state: bool,
    /// Empty `msime-others.db`, `msime-english.db` and a `msime-japanese.dat` in `resources/`, so the local-mode resource gates stay open.
    gated_resources: bool,
    /// `language-dictionaries/msime-cantonese.db` (one word, the shipped schema) passed as `language_dictionaries`, so Cantonese runs.
    cantonese: bool,
    /// The read-only layout: `dictionaries` is `resources` (`read_only_state` hosts without a prepared generation run on the bundled dictionaries).
    read_only_layout: bool,
}

fn stage(root: &Root, fixture: Fixture) -> Value {
    for name in ["resources", "dictionaries", "user", "cache"] {
        std::fs::create_dir_all(root.join(name)).unwrap();
    }
    let resources = root.join("resources");
    let dictionaries = if fixture.read_only_layout {
        resources.clone()
    } else {
        root.join("dictionaries")
    };
    for directory in BTreeSet::from([resources.clone(), dictionaries.clone()]) {
        rusqlite::Connection::open(directory.join("msime-pinyin.db"))
            .unwrap()
            .execute_batch(PINYIN_FIXTURE)
            .unwrap();
    }
    std::fs::write(resources.join("msime-wubi.db"), b"").unwrap();
    if fixture.gated_resources {
        std::fs::write(resources.join("msime-others.db"), b"").unwrap();
        std::fs::write(resources.join("msime-english.db"), b"").unwrap();
        std::fs::write(resources.join("msime-japanese.dat"), b"fixture").unwrap();
    }
    let mut options = json!({
        "api_version": 1,
        "resources": text_of(&resources),
        "user_data": text_of(&root.join("user")),
        "cache": text_of(&root.join("cache")),
        "dictionaries": text_of(&dictionaries),
    });
    if fixture.state {
        std::fs::create_dir_all(root.join("state")).unwrap();
        options["preferences_directory"] = json!(text_of(&root.join("state")));
    }
    if fixture.cantonese {
        let directory = root.join("language-dictionaries");
        std::fs::create_dir_all(&directory).unwrap();
        write_cantonese_dictionary(&directory.join("msime-cantonese.db"));
        options["language_dictionaries"] = json!(text_of(&directory));
    }
    options
}

/// A `msime-cantonese.db` with the shipped schema and one word: the Engine refuses to open the scheme on anything less.
fn write_cantonese_dictionary(path: &Path) {
    use msime_engine::language_dictionary::{FORMAT_VERSION, METADATA_FORMAT_VERSION, SCHEMA};
    let connection = rusqlite::Connection::open(path).unwrap();
    connection.execute_batch(SCHEMA).unwrap();
    connection
        .execute(
            "INSERT INTO metadata VALUES (?1, ?2)",
            (METADATA_FORMAT_VERSION, FORMAT_VERSION.to_string()),
        )
        .unwrap();
    connection
        .execute_batch(
            "INSERT INTO syllables VALUES ('nei'),('hou'); INSERT INTO entries VALUES ('nei hou','你好',900);",
        )
        .unwrap();
}

static LINES: Mutex<Vec<(ThreadId, String)>> = Mutex::new(Vec::new());

/// The sink this module registers: every line with the thread that reported it.
unsafe extern "C" fn capture_line(line: *const c_char) {
    // SAFETY: the library passes a NUL-terminated string valid for the call.
    let line = unsafe { CStr::from_ptr(line) }
        .to_string_lossy()
        .into_owned();
    LINES
        .lock()
        .unwrap_or_else(PoisonError::into_inner)
        .push((std::thread::current().id(), line));
}

fn discard_lines() {
    LINES.lock().unwrap_or_else(PoisonError::into_inner).clear();
}

/// Waits until the session's background reranker loads (`keyboard_reranker_loading`, `settled_model_loading`) have finished, so every line they report is in before the step is recorded. Waiting does not mount anything: that stays with the next `apply_pending`.
fn wait_for_loaders(handle: u64) {
    let deadline = std::time::Instant::now() + std::time::Duration::from_secs(30);
    loop {
        let done = SESSIONS.with(|sessions| {
            let sessions = sessions.borrow();
            let Some(session) = sessions.get(&handle) else {
                return true;
            };
            session
                .rerank
                .keyboard_reranker_loading
                .as_ref()
                .is_none_or(|slot| {
                    slot.lock()
                        .unwrap_or_else(PoisonError::into_inner)
                        .is_some()
                })
                && session
                    .rerank
                    .settled_model_loading
                    .as_ref()
                    .is_none_or(|slot| slot.get().is_some())
        });
        if done {
            return;
        }
        assert!(
            std::time::Instant::now() < deadline,
            "a background reranker load never finished"
        );
        std::thread::sleep(std::time::Duration::from_millis(2));
    }
}

/// The outcome of a call: its error, or the keys of its value that say what happened (the view is recorded separately).
fn outcome(response: &Value) -> String {
    if response["ok"] != true {
        return format!("error {}", response["error"]);
    }
    let value = &response["value"];
    let mut parts = Vec::new();
    for key in [
        "deferred",
        "diagnostic",
        "missing_resource_pack",
        "commit",
        "handled",
    ] {
        if let Some(field) = value.get(key) {
            if !field.is_null() {
                parts.push(format!("{key}={field}"));
            }
        }
    }
    if parts.is_empty() {
        "ok".into()
    } else {
        format!("ok {}", parts.join(" "))
    }
}

/// Leaf paths of a JSON value; arrays are leaves.
fn leaves(value: &Value, path: &str, out: &mut BTreeMap<String, Value>) {
    match value {
        Value::Object(fields) => {
            for (key, field) in fields {
                let child = if path.is_empty() {
                    key.clone()
                } else {
                    format!("{path}.{key}")
                };
                leaves(field, &child, out);
            }
        }
        other => {
            out.insert(path.to_owned(), other.clone());
        }
    }
}

fn preference_changes(before: &Preferences, after: &Preferences) -> Vec<String> {
    let (mut old, mut new) = (BTreeMap::new(), BTreeMap::new());
    leaves(&serde_json::to_value(before).unwrap(), "", &mut old);
    leaves(&serde_json::to_value(after).unwrap(), "", &mut new);
    let keys: BTreeSet<&String> = old.keys().chain(new.keys()).collect();
    keys.into_iter()
        .filter(|key| old.get(*key) != new.get(*key))
        .map(|key| {
            let show = |value: Option<&Value>| value.map_or("<absent>".into(), Value::to_string);
            format!("{key}: {} -> {}", show(old.get(key)), show(new.get(key)))
        })
        .collect()
}

/// Top-level fields of an `EngineOptions` `{:#?}` text, each with its full text.
fn option_fields(debug: &str) -> BTreeMap<String, String> {
    let mut fields = BTreeMap::new();
    let mut current: Option<String> = None;
    for line in debug.lines() {
        let field = line
            .strip_prefix("    ")
            .filter(|rest| rest.starts_with(|c: char| c.is_ascii_lowercase()))
            .and_then(|rest| rest.split_once(": "))
            .map(|(name, _)| name.to_owned());
        if let Some(name) = field {
            current = Some(name.clone());
            fields.insert(name, line.to_owned());
        } else if let Some(name) = &current {
            let text = fields.get_mut(name).unwrap();
            text.push('\n');
            text.push_str(line);
        }
    }
    fields
}

/// One case being recorded: its text and the options after each step.
struct Recorder {
    text: String,
    options: Vec<String>,
    thread: ThreadId,
}

impl Recorder {
    fn new(name: &str, about: &str) -> Self {
        Self {
            text: format!("# {name}\n# {about}\n"),
            options: Vec::new(),
            thread: std::thread::current().id(),
        }
    }

    fn section(&mut self, title: &str) {
        let _ = write!(self.text, "\n## {title}\n");
    }

    /// Runs `call` and records it: the outcome, the diagnostic lines it reported, then the session's state and options when the session exists.
    fn step(&mut self, root: &Root, label: &str, handle: u64, call: impl FnOnce() -> Value) {
        discard_lines();
        let response = call();
        wait_for_loaders(handle);
        self.record(root, label, handle, &outcome(&response));
    }

    /// Records a step whose call is not a C function (a direct `HostSession` method the step names).
    fn step_with(&mut self, root: &Root, label: &str, handle: u64, call: impl FnOnce()) {
        discard_lines();
        call();
        wait_for_loaders(handle);
        self.record(root, label, handle, "ok");
    }

    fn record(&mut self, root: &Root, label: &str, handle: u64, outcome: &str) {
        let lines = std::mem::take(&mut *LINES.lock().unwrap_or_else(PoisonError::into_inner));
        let _ = write!(
            self.text,
            "\n### {label}\noutcome: {}\n",
            root.normalize(outcome)
        );
        let own: Vec<String> = lines
            .iter()
            .filter(|(thread, _)| *thread == self.thread)
            .map(|(_, line)| root.normalize(line))
            .collect();
        let mut background: Vec<String> = lines
            .iter()
            .filter(|(thread, line)| *thread != self.thread && root.mentions(line))
            .map(|(_, line)| root.normalize(line))
            .collect();
        background.sort();
        for (title, lines) in [
            ("diagnostics on the calling thread", own),
            ("diagnostics on other threads (sorted)", background),
        ] {
            if lines.is_empty() {
                let _ = writeln!(self.text, "{title}: none");
            } else {
                let _ = writeln!(self.text, "{title}:");
                for line in lines {
                    let _ = writeln!(self.text, "  {line}");
                }
            }
        }
        let state = SESSIONS.with(|sessions| {
            let sessions = sessions.borrow();
            let session = sessions.get(&handle)?;
            let view = session.runtime.view();
            let loading = |pending: bool| if pending { "loaded" } else { "none" };
            let state = format!(
                "session:\n  view.page_size: {}\n  view.key_grid: {:?}\n  page_size_override: {:?}\n  key_grid_override: {:?}\n  preferences_pending: {}\n  resources_pending: {}\n  runtime.has_reranker: {}\n  keyboard_reranker_loading: {}\n  runtime.settled_rerank_enabled: {}\n  settled_model: {:?}\n  settled_model_attached: {}\n  settled_model_loading: {}\n",
                view.page_size,
                view.key_grid,
                session.page_size_override,
                session.key_grid_override,
                session.preferences_pending,
                session.resources_pending,
                session.runtime.has_reranker(),
                loading(session.rerank.keyboard_reranker_loading.is_some()),
                session.runtime.settled_rerank_enabled(),
                session.rerank.settled_model,
                session.rerank.settled_model_attached,
                loading(session.rerank.settled_model_loading.is_some()),
            );
            Some((state, format!("{:#?}", session.options)))
        });
        match state {
            Some((state, options)) => {
                let options = root.normalize(&options);
                let _ = write!(self.text, "{}options:\n{options}\n", root.normalize(&state));
                self.options.push(options);
            }
            None => {
                let _ = writeln!(self.text, "session: none");
            }
        }
    }

    fn finish(self) -> CaseOutput {
        CaseOutput {
            text: self.text,
            options: self.options,
        }
    }
}

struct CaseOutput {
    text: String,
    options: Vec<String>,
}

fn create(document: &Value) -> Value {
    let document = document.to_string();
    read(unsafe { msime_client_create(document.as_ptr(), document.len()) })
}

fn created_handle(response: &Value) -> u64 {
    response["value"]["session"]
        .as_u64()
        .unwrap_or_else(|| panic!("create failed: {response}"))
}

fn destroy(handle: u64) {
    discard_lines();
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
    discard_lines();
}

// ---- create matrix ----

/// The HostOptions variants every released document is created with.
fn host_variants() -> [(&'static str, Value); 6] {
    [
        ("plain", json!({})),
        ("read_only_state", json!({ "read_only_state": true })),
        (
            "quick_phrase_candidates",
            json!({ "quick_phrase_candidates": true }),
        ),
        ("korean_romaja", json!({ "korean_romaja": true })),
        ("phrase_preedit", json!({ "phrase_preedit": true })),
        (
            "selection_statistics_false",
            json!({ "selection_statistics": false }),
        ),
    ]
}

/// The HostOptions document for one released document under one edition: the fixture paths, `P` (the default preferences deep-merged with the document's `preferences`), the edition id when it is not full (full hosts do not write the key) and the variant's keys.
fn matrix_document(base: Value, released: &Value, edition: &Edition, variant: &Value) -> Value {
    let mut preferences = default_preferences();
    merge(&mut preferences, &released["preferences"]);
    let mut document = base;
    document["preferences"] = preferences;
    if !edition.is_full() {
        document[Edition::HOST_OPTIONS_KEY] = json!(edition.id);
    }
    for (key, value) in variant.as_object().unwrap() {
        document[key] = value.clone();
    }
    document
}

/// Whether the document is a HostOptions document whose preferences validate as they are, without the salvage `HostOptions::from_document` falls back to.
fn validates(document: &Value) -> Result<(), String> {
    let options = HostOptions::deserialize(document).map_err(|error| error.to_string())?;
    options
        .preferences
        .validate()
        .map_err(|error| error.to_string())
}

fn matrix_fixture(variant: &str) -> Fixture {
    Fixture {
        read_only_layout: variant == "read_only_state",
        ..Fixture::default()
    }
}

/// Every released document crossed with every edition it validates under; asserts the rest is exactly [`NOT_VALIDATING`].
fn matrix() -> Vec<(String, Value, &'static Edition)> {
    let mut valid = Vec::new();
    let mut invalid = Vec::new();
    for (release, document) in released_documents() {
        for edition in Edition::all() {
            let root = Root::new();
            let candidate = matrix_document(
                stage(&root, Fixture::default()),
                &document,
                edition,
                &json!({}),
            );
            match validates(&candidate) {
                Ok(()) => valid.push((release.clone(), document.clone(), edition)),
                Err(reason) => invalid.push((release.clone(), edition.id.clone(), reason)),
            }
        }
    }
    let listed: Vec<(String, String)> = NOT_VALIDATING
        .iter()
        .map(|(release, edition, _)| ((*release).to_owned(), (*edition).to_owned()))
        .collect();
    let found: Vec<(String, String)> = invalid
        .iter()
        .map(|(release, edition, _)| (release.clone(), edition.clone()))
        .collect();
    assert_eq!(
        found, listed,
        "released documents that do not validate: {invalid:?}"
    );
    valid
}

fn create_case(release: &str, released: &Value, edition: &Edition) -> CaseOutput {
    let name = format!("create-{release}-{}", edition.id);
    let mut recorder = Recorder::new(
        &name,
        "msime_client_create with the released document under this edition, once per HostOptions variant",
    );
    for (variant, keys) in host_variants() {
        let root = Root::new();
        let document = matrix_document(
            stage(&root, matrix_fixture(variant)),
            released,
            edition,
            &keys,
        );
        recorder.section(&format!("variant {variant} {keys}"));
        discard_lines();
        let response = create(&document);
        let handle = response["value"]["session"].as_u64().unwrap_or(0);
        wait_for_loaders(handle);
        recorder.record(&root, "create", handle, &outcome(&response));
        if handle != 0 {
            destroy(handle);
        }
    }
    recorder.finish()
}

// ---- rebuilds ----

type Patch = (&'static str, fn(&mut Preferences));

fn host_preferences() -> Preferences {
    let mut preferences: Preferences = serde_json::from_value(default_preferences()).unwrap();
    preferences.default_ime_mode = prefs::DefaultImeMode::Chinese;
    preferences
}

/// A session for the rebuild cases and its live preferences.
struct Rebuild<'a> {
    root: &'a Root,
    handle: u64,
    preferences: Preferences,
    revision: u64,
}

impl<'a> Rebuild<'a> {
    fn open(
        recorder: &mut Recorder,
        root: &'a Root,
        fixture: Fixture,
        extra: Value,
        preferences: Preferences,
    ) -> Self {
        let mut document = stage(root, fixture);
        document["preferences"] = serde_json::to_value(&preferences).unwrap();
        for (key, value) in extra.as_object().unwrap() {
            document[key] = expand_root(value, root);
        }
        discard_lines();
        let response = create(&document);
        let handle = created_handle(&response);
        wait_for_loaders(handle);
        recorder.record(
            root,
            &format!("create {}", root.normalize(&extra.to_string())),
            handle,
            &outcome(&response),
        );
        Self {
            root,
            handle,
            preferences,
            revision: 0,
        }
    }

    /// `msime_client_update_preferences` with the live preferences changed by `patch`; the label lists every changed leaf.
    fn patch(&mut self, recorder: &mut Recorder, name: &str, patch: fn(&mut Preferences)) {
        let before = self.preferences.clone();
        patch(&mut self.preferences);
        let changes = preference_changes(&before, &self.preferences);
        assert!(!changes.is_empty(), "patch {name} changes nothing");
        self.revision += 1;
        let snapshot = json!({ "format_version": 1, "revision": self.revision, "preferences": self.preferences }).to_string();
        let handle = self.handle;
        let label = format!(
            "update_preferences {name} (revision {})\n{}",
            self.revision,
            changes
                .iter()
                .map(|change| format!("patch: {change}"))
                .collect::<Vec<_>>()
                .join("\n")
        );
        let mut accepted = true;
        recorder.step(self.root, &label, handle, || {
            let response = read(unsafe {
                msime_client_update_preferences(handle, snapshot.as_ptr(), snapshot.len())
            });
            accepted = response["ok"] == true;
            response
        });
        // A refused document leaves the session on the preferences it had; later patches start from those.
        if !accepted {
            self.preferences = before;
        }
    }

    fn call(&self, recorder: &mut Recorder, label: &str, call: impl FnOnce(u64) -> Value) {
        let handle = self.handle;
        recorder.step(self.root, label, handle, || call(handle));
    }

    fn type_text(&self, recorder: &mut Recorder, text: &str) {
        let handle = self.handle;
        recorder.step(self.root, &format!("type {text:?}"), handle, || {
            let mut last = Value::Null;
            for byte in text.bytes() {
                last = read(msime_client_character(handle, byte, false));
                assert_eq!(last["ok"], true, "{last}");
            }
            last
        });
    }

    fn close(self) {
        destroy(self.handle);
    }
}

fn expand_root(value: &Value, root: &Root) -> Value {
    match value {
        Value::String(text) => Value::String(text.replace("$ROOT", &text_of(root.path()))),
        Value::Object(fields) => Value::Object(
            fields
                .iter()
                .map(|(key, field)| (key.clone(), expand_root(field, root)))
                .collect(),
        ),
        other => other.clone(),
    }
}

/// The plugin packs the rebuild fixture installs under `state/plugins`: a command table, a phrase table, a one-entry helpcode table (one entry, because `HelpcodeKeymap` prints a `HashMap`) and a mention list.
fn install_plugin_fixtures(root: &Root) {
    install_command_table(
        root.path(),
        "work",
        "[[commands]]\ntrigger = \"sig\"\ntitle = \"签名\"\ntemplate = \"张三敬上\"\n",
    );
    install_phrase_table(root.path(), "greetings", &[("hi", "你好呀")]);
    install_helpcode_pack(root.path(), "radicals", "你=ab\n");
    save_mentions(root.path(), &[("张三", "zs")]);
}

/// Idle patches that between them change every preference `apply_pending` reads on a plain session.
const IDLE_PATCHES: &[Patch] = &[
    ("scheme_shuangpin_ziranma", |p| {
        p.scheme = prefs::InputScheme::Shuangpin;
        p.shuangpin_profile = prefs::ShuangpinProfile::Ziranma;
    }),
    ("shuangpin_custom_profile", |p| {
        p.shuangpin_profile = prefs::ShuangpinProfile::Custom;
        p.shuangpin_custom_profile = custom_shuangpin_table();
    }),
    ("shuangpin_preedit", |p| {
        p.shuangpin_preedit_uses_raw = !p.shuangpin_preedit_uses_raw;
        p.shuangpin_preedit_separated = !p.shuangpin_preedit_separated;
    }),
    ("shuangpin_helpcode", |p| {
        let helpcode = &mut p.shuangpin_helpcode;
        helpcode.enabled = !helpcode.enabled;
        helpcode.schema = prefs::HelpcodeSchema::Xiaohe;
        helpcode.show_in_candidate_window = !helpcode.show_in_candidate_window;
        helpcode.trigger_key = ";".into();
        helpcode.modes.mid_sentence = !helpcode.modes.mid_sentence;
    }),
    ("scheme_quanpin_and_helpcode", |p| {
        p.scheme = prefs::InputScheme::Quanpin;
        let helpcode = &mut p.quanpin_helpcode;
        helpcode.enabled = true;
        helpcode.schema = prefs::HelpcodeSchema::Jiajia;
        helpcode.show_in_candidate_window = !helpcode.show_in_candidate_window;
        helpcode.strict_filter = !helpcode.strict_filter;
        helpcode.grid = !helpcode.grid;
        helpcode.trigger_key = "/".into();
    }),
    ("helpcode_pack", |p| {
        p.plugins.helpcode_pack_quanpin = "radicals".into();
    }),
    ("plugin_tables", |p| {
        p.local_modes.command = true;
        p.plugins.command_tables = vec!["work".into()];
        p.plugins.phrase_tables = vec!["greetings".into()];
        p.local_modes.mention = true;
    }),
    ("learning_and_composition_switches", |p| {
        p.learning = !p.learning;
        p.enter_learns_english_word = !p.enter_learns_english_word;
        p.next_word_prediction = !p.next_word_prediction;
        p.caret_edit_suffix = !p.caret_edit_suffix;
        p.single_character_only = !p.single_character_only;
    }),
    ("quanpin_autocorrect_and_fuzzy", |p| {
        p.quanpin.autocorrect_transposition = !p.quanpin.autocorrect_transposition;
        p.quanpin.autocorrect_neighbor = !p.quanpin.autocorrect_neighbor;
        p.fuzzy_pinyin.enabled = true;
        p.fuzzy_pinyin.rules =
            BTreeSet::from([prefs::FuzzyPinyinRule::ZZh, prefs::FuzzyPinyinRule::NL]);
    }),
    ("wubi", |p| {
        p.wubi_mixed_pinyin = !p.wubi_mixed_pinyin;
        p.wubi_z_wildcard = !p.wubi_z_wildcard;
        p.wubi_profile = prefs::WubiProfile::Wubi98;
        p.wubi_code_hint = !p.wubi_code_hint;
    }),
    ("frequency", |p| {
        p.frequency.mode = prefs::FrequencyMode::Linear;
        p.frequency.trigger_count = 3;
        p.frequency.linear_step = 2;
    }),
    ("mixed_input", |p| {
        let mixed = &mut p.mixed_input;
        mixed.enabled = !mixed.enabled;
        mixed.english = !mixed.english;
        mixed.minimum_prefix = 7;
        mixed.first_page_count = 2;
        mixed.emoji = !mixed.emoji;
        mixed.kaomoji = !mixed.kaomoji;
        mixed.japanese = !mixed.japanese;
        mixed.symbols = !mixed.symbols;
        mixed.quick_phrase = !mixed.quick_phrase;
        mixed.quick_phrase_frequency = !mixed.quick_phrase_frequency;
    }),
    ("multilingual_input", |p| {
        p.multilingual_input.enabled = true;
        p.multilingual_input.languages = vec![
            prefs::MultilingualLanguage::Chinese,
            prefs::MultilingualLanguage::English,
            prefs::MultilingualLanguage::Japanese,
        ];
    }),
    ("local_modes", |p| {
        let modes = &mut p.local_modes;
        modes.unicode = !modes.unicode;
        modes.date_time = !modes.date_time;
        modes.date_time_inline = !modes.date_time_inline;
        modes.date_time_menu = !modes.date_time_menu;
        modes.quick_phrase = !modes.quick_phrase;
        modes.emoji = !modes.emoji;
        modes.kaomoji = !modes.kaomoji;
        modes.super_jianpin = !modes.super_jianpin;
        modes.super_jianpin_slash = !modes.super_jianpin_slash;
        modes.temporary_english = !modes.temporary_english;
        modes.temporary_japanese = !modes.temporary_japanese;
        modes.expression = !modes.expression;
        modes.chaizi = Some(!modes.chaizi.unwrap_or(TOUCH_KEYBOARD_HOST));
        modes.symbol = !modes.symbol;
        modes.shift_letter_entry = !modes.shift_letter_entry;
    }),
    ("traditional_output", |p| {
        p.traditional_chinese_output = true;
        p.quote_style = prefs::QuoteStyle::CornerWhenTraditional;
    }),
    ("cantonese_simplified_output", |p| {
        p.cantonese_simplified_output = !p.cantonese_simplified_output;
    }),
    ("chinese_punctuation_off", |p| {
        p.chinese_punctuation = false;
    }),
    ("punctuation", |p| {
        p.paired_punctuation = !p.paired_punctuation;
        p.punctuation_lock = prefs::PunctuationLock::Chinese;
        p.quote_style = prefs::QuoteStyle::Corner;
        p.bracket_style = prefs::BracketStyle::Hollow;
        p.enumeration_comma_backslash = !p.enumeration_comma_backslash;
        p.enumeration_comma_slash = !p.enumeration_comma_slash;
    }),
    ("sentence_association", |p| {
        let association = &mut p.sentence_association;
        association.word_lattice = !association.word_lattice;
        association.show_next_on_duplicate = !association.show_next_on_duplicate;
        association.grammar_model = prefs::GrammarModel::Wanxiang;
        association.sentence_collocation_weight = 0.5;
    }),
    ("candidate_page_size", |p| {
        p.candidate_page_size = 7;
    }),
    ("vietnamese", |p| {
        p.vietnamese.input_method = prefs::VietnameseInputMethod::Vni;
        p.vietnamese.tone_style = prefs::VietnameseToneStyle::Classic;
    }),
    ("scheme_vietnamese", |p| {
        p.scheme = prefs::InputScheme::Vietnamese;
    }),
    ("scheme_cantonese_shuangpin", |p| {
        p.scheme = prefs::InputScheme::Cantonese;
        p.cantonese.input_method = prefs::CantoneseInputMethod::Shuangpin;
        let scheme = prefs::TouchKeyboardScheme::CantoneseShuangpin;
        p.touch_keyboard_schemes.enabled.insert(scheme);
        p.touch_keyboard_schemes.selected = Some(scheme);
    }),
    ("scheme_zhuyin_falls_back", |p| {
        p.scheme = prefs::InputScheme::Zhuyin;
    }),
    ("scheme_wubi", |p| {
        p.scheme = prefs::InputScheme::Wubi;
    }),
];

fn rebuild_idle() -> CaseOutput {
    let mut recorder = Recorder::new(
        "rebuild-idle",
        "preference patches applied with msime_client_update_preferences while the session is idle, each rebuilding the Engine at once",
    );
    let root = Root::new();
    install_plugin_fixtures(&root);
    let fixture = Fixture {
        state: true,
        gated_resources: true,
        cantonese: true,
        ..Fixture::default()
    };
    let mut session = Rebuild::open(&mut recorder, &root, fixture, json!({}), host_preferences());
    session.call(&mut recorder, "focus true", |handle| {
        read(msime_client_focus(handle, true))
    });
    for (name, patch) in IDLE_PATCHES {
        if *name == "plugin_tables" {
            // The mention list changes on disk after the session opened, so the rebuild reads it again (`PluginTables::fill`).
            save_mentions(root.path(), &[("李四", "ls")]);
        }
        session.patch(&mut recorder, name, *patch);
    }
    session.close();
    recorder.finish()
}

/// What only the session's recorded host capabilities change: `korean_romaja`, `quick_phrase_candidates` and `read_only_state` are read again on every rebuild.
fn rebuild_host_capabilities() -> CaseOutput {
    let mut recorder = Recorder::new(
        "rebuild-host-capabilities",
        "idle patches on sessions created with korean_romaja, quick_phrase_candidates and read_only_state",
    );
    let root = Root::new();
    let mut session = Rebuild::open(
        &mut recorder,
        &root,
        Fixture::default(),
        json!({ "korean_romaja": true, "quick_phrase_candidates": true }),
        host_preferences(),
    );
    session.patch(&mut recorder, "korean_romaja_layout", |p| {
        p.korean.layout = prefs::KoreanLayout::Romaja;
    });
    session.patch(&mut recorder, "scheme_korean", |p| {
        p.scheme = prefs::InputScheme::Korean;
    });
    session.patch(&mut recorder, "mixed_quick_phrase", |p| {
        p.mixed_input.quick_phrase = !p.mixed_input.quick_phrase;
    });
    session.patch(&mut recorder, "mixed_quick_phrase_again", |p| {
        p.mixed_input.quick_phrase = !p.mixed_input.quick_phrase;
    });
    session.close();

    let read_only = Root::new();
    let mut session = Rebuild::open(
        &mut recorder,
        &read_only,
        Fixture {
            read_only_layout: true,
            ..Fixture::default()
        },
        json!({ "read_only_state": true }),
        host_preferences(),
    );
    session.patch(&mut recorder, "learning_while_read_only", |p| {
        p.learning = !p.learning;
        p.enter_learns_english_word = !p.enter_learns_english_word;
    });
    session.patch(&mut recorder, "learning_while_read_only_again", |p| {
        p.learning = !p.learning;
        p.enter_learns_english_word = !p.enter_learns_english_word;
    });
    session.close();
    recorder.finish()
}

/// Patches sent mid-composition are deferred until the composition ends with a command (`complete_transition`), which reports a deferred fallback in the transition's diagnostic.
fn rebuild_deferred() -> CaseOutput {
    let mut recorder = Recorder::new(
        "rebuild-deferred",
        "patches applied mid-composition: deferred, then applied when a command ends the composition",
    );
    let root = Root::new();
    let mut session = Rebuild::open(
        &mut recorder,
        &root,
        Fixture {
            gated_resources: true,
            ..Fixture::default()
        },
        json!({}),
        host_preferences(),
    );
    session.call(&mut recorder, "focus true", |handle| {
        read(msime_client_focus(handle, true))
    });
    session.type_text(&mut recorder, "ni");
    session.patch(&mut recorder, "mixed_input_and_learning", |p| {
        p.mixed_input.emoji = !p.mixed_input.emoji;
        p.mixed_input.first_page_count = 1;
        p.learning = !p.learning;
        p.candidate_page_size = 8;
    });
    session.call(&mut recorder, "command cancel (3)", |handle| {
        read(msime_client_command(handle, 3))
    });
    session.type_text(&mut recorder, "ni");
    session.patch(&mut recorder, "scheme_zhuyin_falls_back", |p| {
        p.scheme = prefs::InputScheme::Zhuyin;
    });
    session.call(&mut recorder, "command commit_raw (2)", |handle| {
        read(msime_client_command(handle, 2))
    });
    session.close();
    recorder.finish()
}

/// Every branch of the key-grid override retention in `apply_pending`: kept when the scheme and layout stay, dropped when the layout, the shuangpin tables or the scheme change, and none on a scheme without grids.
fn rebuild_key_grid() -> CaseOutput {
    let mut recorder = Recorder::new(
        "rebuild-key-grid",
        "the host key-grid override (msime_client_set_key_grid, msime_client_set_nine_key_mode) across rebuilds",
    );
    let root = Root::new();
    let mut session = Rebuild::open(
        &mut recorder,
        &root,
        Fixture::default(),
        json!({}),
        host_preferences(),
    );
    let set_grid = |grid: u8| move |handle: u64| read(msime_client_set_key_grid(handle, grid));
    session.call(&mut recorder, "set_key_grid 1", set_grid(1));
    session.patch(&mut recorder, "unrelated_keeps_override", |p| {
        p.learning = !p.learning;
    });
    session.patch(&mut recorder, "touch_layout_drops_override", |p| {
        p.touch_keyboard_layout = prefs::TouchKeyboardLayout::FourteenKey;
    });
    session.call(&mut recorder, "set_key_grid 1", set_grid(1));
    session.patch(
        &mut recorder,
        "touch_shuangpin_layout_drops_override",
        |p| {
            p.touch_shuangpin_layout = prefs::TouchShuangpinLayout::FourteenKey;
        },
    );
    session.call(&mut recorder, "set_key_grid 4", set_grid(4));
    session.patch(&mut recorder, "touch_wubi_layout_drops_override", |p| {
        p.touch_wubi_layout = prefs::TouchWubiLayout::FourteenKey;
    });
    session.call(&mut recorder, "set_nine_key_mode true", |handle| {
        read(msime_client_set_nine_key_mode(handle, true))
    });
    session.patch(&mut recorder, "shuangpin_profile_drops_override", |p| {
        p.shuangpin_profile = prefs::ShuangpinProfile::Microsoft;
    });
    session.call(&mut recorder, "set_key_grid 1", set_grid(1));
    session.patch(
        &mut recorder,
        "nine_key_shuangpin_profile_drops_override",
        |p| {
            p.nine_key_shuangpin_profile = prefs::NineKeyShuangpinProfile::Gushi2Low;
        },
    );
    session.call(&mut recorder, "set_key_grid 0", set_grid(0));
    session.patch(&mut recorder, "unrelated_keeps_override_off", |p| {
        p.learning = !p.learning;
    });
    session.call(&mut recorder, "set_key_grid 1", set_grid(1));
    session.patch(&mut recorder, "scheme_shuangpin_drops_override", |p| {
        p.scheme = prefs::InputScheme::Shuangpin;
    });
    session.call(&mut recorder, "set_key_grid 2", set_grid(2));
    session.patch(&mut recorder, "scheme_korean_has_no_grid", |p| {
        p.scheme = prefs::InputScheme::Korean;
    });
    session.patch(&mut recorder, "scheme_quanpin_with_nine_key_layout", |p| {
        p.scheme = prefs::InputScheme::Quanpin;
        p.touch_keyboard_layout = prefs::TouchKeyboardLayout::NineKey;
    });
    session.close();
    recorder.finish()
}

/// The page-size override (`msime_client_set_candidate_page_size`): applied at once while idle, held until the composition ends otherwise (the start of `apply_pending`), and used instead of the preference by every rebuild.
fn rebuild_page_size() -> CaseOutput {
    let mut recorder = Recorder::new(
        "rebuild-page-size",
        "msime_client_set_candidate_page_size idle and mid-composition, and the rebuilds after it",
    );
    let root = Root::new();
    let mut session = Rebuild::open(
        &mut recorder,
        &root,
        Fixture::default(),
        json!({}),
        host_preferences(),
    );
    session.call(&mut recorder, "focus true", |handle| {
        read(msime_client_focus(handle, true))
    });
    session.call(&mut recorder, "set_candidate_page_size 8", |handle| {
        read(msime_client_set_candidate_page_size(handle, 8))
    });
    session.patch(&mut recorder, "preference_page_size_4", |p| {
        p.candidate_page_size = 4;
    });
    session.type_text(&mut recorder, "ni");
    session.call(&mut recorder, "set_candidate_page_size 3", |handle| {
        read(msime_client_set_candidate_page_size(handle, 3))
    });
    session.call(&mut recorder, "command cancel (3)", |handle| {
        read(msime_client_command(handle, 3))
    });
    session.patch(&mut recorder, "preference_page_size_6", |p| {
        p.candidate_page_size = 6;
    });
    session.close();
    recorder.finish()
}

// ---- diagnostics ----

fn neural_desktop(mut preferences: Preferences) -> Preferences {
    preferences.sentence_association.neural_desktop = true;
    preferences
}

fn keyboard_model(root: &Root) -> PathBuf {
    let path = root.join("models").join(ffi::SENTENCE_MODEL_FILE);
    std::fs::create_dir_all(path.parent().unwrap()).unwrap();
    write_context_free_sentence_model(&path);
    path
}

/// The lines `report_settled_model` writes when a session is created with 桌面神经联想 on: attached, missing, missing without a state directory, and a model that cannot be read.
fn diagnostics_create() -> CaseOutput {
    let mut recorder = Recorder::new(
        "diagnostics-create",
        "diagnostic lines of msime_client_create with neural_desktop on, for each settled-model state, and of the keyboard reranker loaded in the background",
    );
    let on = neural_desktop(host_preferences());

    recorder.section("settled model installed, keyboard model given");
    let root = Root::new();
    install_settled_model(&root.join("state"));
    let model = keyboard_model(&root);
    Rebuild::open(
        &mut recorder,
        &root,
        Fixture {
            state: true,
            ..Fixture::default()
        },
        json!({ "sentence_model": text_of(&model) }),
        on.clone(),
    )
    .close();

    recorder.section("no settled model under the state directory");
    let root = Root::new();
    Rebuild::open(
        &mut recorder,
        &root,
        Fixture {
            state: true,
            ..Fixture::default()
        },
        json!({}),
        on.clone(),
    )
    .close();

    recorder.section("no state directory");
    let root = Root::new();
    Rebuild::open(
        &mut recorder,
        &root,
        Fixture::default(),
        json!({}),
        on.clone(),
    )
    .close();

    recorder.section("settled model over the read limit");
    let root = Root::new();
    let state = root.join("state");
    let model = publish_resource_pack(
        &state,
        ResourcePack::SettledModel,
        &[ffi::SETTLED_MODEL_FILE],
    )
    .join(ffi::SETTLED_MODEL_FILE);
    std::fs::OpenOptions::new()
        .write(true)
        .open(&model)
        .unwrap()
        .set_len(ffi::MAX_SENTENCE_MODEL_BYTES + 1)
        .unwrap();
    Rebuild::open(
        &mut recorder,
        &root,
        Fixture {
            state: true,
            ..Fixture::default()
        },
        json!({}),
        on.clone(),
    )
    .close();

    recorder.section("neural_desktop off");
    let root = Root::new();
    install_settled_model(&root.join("state"));
    Rebuild::open(
        &mut recorder,
        &root,
        Fixture {
            state: true,
            ..Fixture::default()
        },
        json!({}),
        host_preferences(),
    )
    .close();
    recorder.finish()
}

/// Turning 桌面神经联想 on in an idle update reports the settled model once the rebuild is done (`desktop_turned_on`); turning 增强 on starts the keyboard reranker load, which the next idle `apply_pending` mounts.
fn diagnostics_rerank_switch_on() -> CaseOutput {
    let mut recorder = Recorder::new(
        "diagnostics-rerank-switch-on",
        "diagnostic lines and reranker state when neural_desktop and neural_keyboard are switched on by a rebuild",
    );
    let root = Root::new();
    install_settled_model(&root.join("state"));
    let model = keyboard_model(&root);
    let mut preferences = host_preferences();
    preferences.sentence_association.neural_desktop = false;
    preferences.sentence_association.neural_keyboard = false;
    let mut session = Rebuild::open(
        &mut recorder,
        &root,
        Fixture {
            state: true,
            ..Fixture::default()
        },
        json!({ "sentence_model": text_of(&model) }),
        preferences,
    );
    session.patch(&mut recorder, "neural_desktop_on", |p| {
        p.sentence_association.neural_desktop = true;
    });
    session.patch(&mut recorder, "page_size_with_neural_desktop_on", |p| {
        p.candidate_page_size = 7;
    });
    session.patch(&mut recorder, "neural_keyboard_on", |p| {
        p.sentence_association.neural_keyboard = true;
    });
    session.call(
        &mut recorder,
        "focus true (idle apply_pending mounts)",
        |handle| read(msime_client_focus(handle, true)),
    );
    session.patch(&mut recorder, "neural_keyboard_off", |p| {
        p.sentence_association.neural_keyboard = false;
    });
    session.patch(&mut recorder, "neural_desktop_off", |p| {
        p.sentence_association.neural_desktop = false;
    });
    session.close();
    recorder.finish()
}

/// The idle swap at the start of `apply_pending`: a keyboard reranker loaded in the background at create is mounted by the next idle call, and a settled model installed after the session opened is loaded by `refresh_resource_packs` (called directly here, so the load cannot race the `apply_pending` that `msime_client_focus` runs right after it) and swapped in by the next idle call, which reports it.
fn diagnostics_idle_swap() -> CaseOutput {
    let mut recorder = Recorder::new(
        "diagnostics-idle-swap",
        "diagnostic lines and reranker state of the idle swap in apply_pending",
    );
    let root = Root::new();
    let model = keyboard_model(&root);
    let session = Rebuild::open(
        &mut recorder,
        &root,
        Fixture {
            state: true,
            ..Fixture::default()
        },
        json!({ "sentence_model": text_of(&model) }),
        neural_desktop(host_preferences()),
    );
    session.call(
        &mut recorder,
        "focus true (mounts the keyboard reranker)",
        |handle| read(msime_client_focus(handle, true)),
    );
    install_settled_model(&root.join("state"));
    let handle = session.handle;
    recorder.step_with(
        &root,
        "HostSession::refresh_resource_packs (starts the settled-model load)",
        handle,
        || {
            SESSIONS.with(|sessions| {
                sessions
                    .borrow_mut()
                    .get_mut(&handle)
                    .unwrap()
                    .refresh_resource_packs();
            });
        },
    );
    session.call(
        &mut recorder,
        "focus true (swaps the settled model in)",
        |handle| read(msime_client_focus(handle, true)),
    );
    session.call(&mut recorder, "focus true (nothing changed)", |handle| {
        read(msime_client_focus(handle, true))
    });
    std::fs::remove_dir_all(
        resource_packs::root(&root.join("state")).join(ResourcePack::SettledModel.id()),
    )
    .unwrap();
    recorder.step_with(
        &root,
        "HostSession::refresh_resource_packs after the pack is removed",
        handle,
        || {
            SESSIONS.with(|sessions| {
                sessions
                    .borrow_mut()
                    .get_mut(&handle)
                    .unwrap()
                    .refresh_resource_packs();
            });
        },
    );
    session.call(
        &mut recorder,
        "focus true (swaps the settled model out)",
        |handle| read(msime_client_focus(handle, true)),
    );
    session.close();
    recorder.finish()
}

type FixedCase = fn() -> CaseOutput;

type Case = (String, Box<dyn Fn() -> CaseOutput>);

fn cases() -> Vec<Case> {
    let mut cases: Vec<Case> = Vec::new();
    for (release, document, edition) in matrix() {
        cases.push((
            format!("create-{release}-{}", edition.id),
            Box::new(move || create_case(&release, &document, edition)),
        ));
    }
    let fixed: [(&str, FixedCase); 8] = [
        ("rebuild-idle", rebuild_idle),
        ("rebuild-host-capabilities", rebuild_host_capabilities),
        ("rebuild-deferred", rebuild_deferred),
        ("rebuild-key-grid", rebuild_key_grid),
        ("rebuild-page-size", rebuild_page_size),
        ("diagnostics-create", diagnostics_create),
        ("diagnostics-rerank-switch-on", diagnostics_rerank_switch_on),
        ("diagnostics-idle-swap", diagnostics_idle_swap),
    ];
    for (name, run) in fixed {
        cases.push((name.to_owned(), Box::new(run)));
    }
    cases
}

/// The first line where two texts differ, for a readable failure.
fn first_difference(expected: &str, actual: &str) -> String {
    for (number, (left, right)) in expected.lines().zip(actual.lines()).enumerate() {
        if left != right {
            return format!("line {}: expected {left:?}, got {right:?}", number + 1);
        }
    }
    format!(
        "{} lines expected, {} lines got",
        expected.lines().count(),
        actual.lines().count()
    )
}

/// The registered sink for the test's duration, under the lock every test that registers one takes ([`DIAGNOSTIC_SINK_SERIAL`]): the sink is process-wide.
struct Sink {
    _serial: std::sync::MutexGuard<'static, ()>,
}

impl Sink {
    fn register() -> Self {
        let serial = DIAGNOSTIC_SINK_SERIAL
            .lock()
            .unwrap_or_else(PoisonError::into_inner);
        discard_lines();
        msime_client_set_diagnostic_sink(Some(capture_line));
        Self { _serial: serial }
    }
}

impl Drop for Sink {
    fn drop(&mut self) {
        msime_client_set_diagnostic_sink(None);
        discard_lines();
    }
}

#[test]
fn engine_options_snapshots_match_their_golden() {
    let _sink = Sink::register();
    let mut failures = Vec::new();
    let mut actual = BTreeMap::new();
    let mut changed_fields = BTreeSet::new();
    for (name, run) in cases() {
        let first = run();
        let second = run();
        if first.text != second.text {
            failures.push(format!(
                "{name}: two runs in one process differ, {}",
                first_difference(&first.text, &second.text)
            ));
        }
        if name.starts_with("rebuild-") {
            for pair in first.options.windows(2) {
                let (before, after) = (option_fields(&pair[0]), option_fields(&pair[1]));
                for (field, text) in &after {
                    if before.get(field) != Some(text) {
                        changed_fields.insert(field.clone());
                    }
                }
            }
        }
        actual.insert(name, first.text);
    }
    let constant = constant_on_this_host();
    for field in APPLY_PENDING_FIELDS {
        let exempt = constant.iter().any(|(name, _)| name == field);
        if exempt && changed_fields.contains(*field) {
            failures.push(format!(
                "{field} is listed as constant on this host but a rebuild changed it"
            ));
        }
        if !exempt && !changed_fields.contains(*field) {
            failures.push(format!(
                "no rebuild case changes {field}, which apply_pending assigns"
            ));
        }
    }
    if std::env::var_os(RECORD_VARIABLE).is_some_and(|value| value == "1") {
        let out = PathBuf::from(
            std::env::var_os(OUT_VARIABLE)
                .unwrap_or_else(|| panic!("{RECORD_VARIABLE}=1 needs {OUT_VARIABLE}")),
        );
        let out = if out.is_relative() {
            repository().join(out)
        } else {
            out
        };
        std::fs::create_dir_all(&out).unwrap();
        for (name, text) in &actual {
            std::fs::write(out.join(format!("{name}.txt")), text).unwrap();
        }
    } else {
        let directory = expected_directory();
        let expected: BTreeMap<String, PathBuf> = std::fs::read_dir(&directory)
            .unwrap_or_else(|error| panic!("{}: {error}", directory.display()))
            .map(|entry| entry.unwrap().path())
            .filter(|path| path.extension().is_some_and(|extension| extension == "txt"))
            .map(|path| (path.file_stem().unwrap().to_str().unwrap().to_owned(), path))
            .collect();
        for name in expected.keys().filter(|name| !actual.contains_key(*name)) {
            failures.push(format!("{name}.txt is expected but no case produces it"));
        }
        for (name, text) in &actual {
            match expected.get(name) {
                None => failures.push(format!("{name}.txt is not recorded")),
                Some(path) => {
                    let recorded = std::fs::read_to_string(path).unwrap();
                    if recorded != *text {
                        failures.push(format!("{name}: {}", first_difference(&recorded, text)));
                    }
                }
            }
        }
    }
    assert!(
        failures.is_empty(),
        "{} engine-options failures:\n{}",
        failures.len(),
        failures.join("\n")
    );
}

/// The statistics order and skips that `src/tests.rs` does not already pin: a `read_only_state` session counts no selection positions and no efficiency (`create_session` folds `read_only_state` into `statistics_recorded_elsewhere`, which `HostSession::private_session` reads).
#[test]
fn engine_options_read_only_sessions_count_no_selection_statistics() {
    let dir = tempfile::tempdir().unwrap();
    let store = TypingStatisticsStore::new(dir.path());
    store.set_enabled(true).unwrap();
    let resources = dir.path().join("resources");
    std::fs::create_dir_all(&resources).unwrap();
    rusqlite::Connection::open(resources.join("msime-pinyin.db"))
        .unwrap()
        .execute_batch(PINYIN_FIXTURE)
        .unwrap();
    let options = json!({ "api_version": 1, "resources": resources, "user_data": dir.path().join("user"), "cache": dir.path().join("cache"), "dictionaries": resources, "preferences_directory": dir.path(), "read_only_state": true, "preferences": chinese_preferences() });
    let handle = created_handle(&create(&options));
    SESSIONS.with(|sessions| {
        let sessions = sessions.borrow();
        let session = &sessions[&handle];
        assert!(session.statistics_recorded_elsewhere);
        assert!(session.private_session());
    });
    assert_eq!(read(msime_client_focus(handle, true))["ok"], true);
    for round in 0..SELECTION_BATCH as usize + 1 {
        commit_candidate_by_position(handle, round % 2);
    }
    assert_eq!(read(msime_client_focus(handle, false))["ok"], true);
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
    let statistics = store.load().unwrap();
    assert_eq!(statistics.selections.total(), 0);
    assert_eq!(statistics.efficiency.commits, 0);
}
