//! Host-level golden replay: every scenario under `tests/golden/scenarios/` is typed through the same `msime_client_*` calls a native host makes, and the normalised record of each step must equal the one `tools/host-golden/recorder.cpp` wrote into `tests/golden/expected/` through the C ABI. The scenario format, the ops and the normalisation are specified in `tools/host-golden/README.md`; this file and the recorder implement the same specification and must change together.
//!
//! Each scenario runs twice in this process and both runs must be identical, so a step that depends on wall-clock time, process-global state or iteration order fails here rather than flaking later. Set `MSIME_HOST_GOLDEN_ACTUAL=<dir>` to also write every actual record there (to diff two runs, or to inspect a mismatch).
#![allow(unsafe_code)]

use msime_host_api as host;
use serde_json::{json, Value};
use std::collections::{BTreeMap, BTreeSet, HashMap};
use std::ffi::{c_char, CStr};
use std::path::{Path, PathBuf};

/// The suite may only grow: a scenario that stops replaying must be fixed or recorded again, never dropped.
const SCENARIO_FLOOR: usize = 150;

/// Differences printed per failing scenario before the rest are only counted.
const MAX_REPORTED_DIFFERENCES: usize = 8;

/// `MSIME_HOST_TEST_REPO=<repository root>` reads the goldens from another checkout: the Android run pushes one to the device (`platforms/android/tests/device/host-api-goldens.sh`), where the build machine's `CARGO_MANIFEST_DIR` does not exist.
fn golden_dir() -> PathBuf {
    match std::env::var_os("MSIME_HOST_TEST_REPO") {
        Some(repository) => PathBuf::from(repository).join("crates/host-api/tests/golden"),
        None => Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/golden"),
    }
}

/// Parses and frees one owned response string.
fn take(raw: *mut c_char) -> Value {
    assert!(!raw.is_null(), "the C ABI returned NULL");
    // SAFETY: `raw` is an owned NUL-terminated string from this library, read once and freed exactly once.
    unsafe {
        let parsed = serde_json::from_slice(CStr::from_ptr(raw).to_bytes());
        host::msime_client_string_free(raw);
        parsed.expect("the C ABI returned malformed JSON")
    }
}

/// Deep merge: objects merge key by key, every other value replaces.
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

/// Replaces the scenario root in every string and zeroes the per-process session counters (README, "Normalisation").
fn normalize(value: &mut Value, roots: &[String]) {
    match value {
        Value::String(text) => {
            for root in roots {
                if text.contains(root.as_str()) {
                    *text = text.replace(root.as_str(), "$ROOT");
                }
            }
        }
        Value::Array(items) => items.iter_mut().for_each(|item| normalize(item, roots)),
        Value::Object(fields) => {
            for (key, field) in fields.iter_mut() {
                if (key == "session" || key == "session_id") && field.is_u64() {
                    *field = json!(0);
                } else {
                    normalize(field, roots);
                }
            }
        }
        _ => {}
    }
}

/// Drops a response's copy of the view when it equals the view recorded after the step (README, "Records").
fn strip_view(response: &mut Value, view: &Value) {
    let Some(value) = response.get_mut("value") else {
        return;
    };
    if *value == *view {
        *value = json!("$VIEW");
    } else if let Some(fields) = value.as_object_mut() {
        if fields.get("view") == Some(view) {
            fields.remove("view");
        }
    }
}

/// A multi-call op keeps every inner response, without the intermediate views; the last follows [`strip_view`].
fn strip_inner_view(response: &mut Value) {
    if let Some(fields) = response.get_mut("value").and_then(Value::as_object_mut) {
        fields.remove("view");
    }
}

fn byte_of(text: &str) -> u8 {
    assert_eq!(text.len(), 1, "expected one ASCII character, got {text:?}");
    text.as_bytes()[0]
}

fn character_arg(arg: &Value) -> (u8, bool) {
    match arg {
        Value::String(text) => {
            let byte = byte_of(text);
            (byte, byte.is_ascii_uppercase())
        }
        Value::Object(fields) => (
            byte_of(fields["char"].as_str().expect("char")),
            fields
                .get("shift")
                .and_then(Value::as_bool)
                .unwrap_or(false),
        ),
        other => panic!("bad character argument {other}"),
    }
}

fn number(arg: &Value) -> u64 {
    arg.as_u64()
        .unwrap_or_else(|| panic!("expected a number, got {arg}"))
}

fn flag(arg: &Value) -> bool {
    arg.as_bool()
        .unwrap_or_else(|| panic!("expected a boolean, got {arg}"))
}

fn float(arg: &Value) -> f32 {
    match arg {
        Value::String(text) => match text.as_str() {
            "nan" => f32::NAN,
            "inf" => f32::INFINITY,
            "-inf" => f32::NEG_INFINITY,
            other => panic!("bad float {other}"),
        },
        other => other.as_f64().expect("float") as f32,
    }
}

fn source(arg: &Value) -> u8 {
    match arg {
        Value::String(name) if name == "cloud" => 0,
        Value::String(name) if name == "ai" => 1,
        other => u8::try_from(number(other)).expect("source"),
    }
}

const COMMANDS: [(&str, u32); 33] = [
    ("backspace", 0),
    ("commit_candidate", 1),
    ("commit_raw", 2),
    ("cancel", 3),
    ("move_left", 4),
    ("move_right", 5),
    ("move_home", 6),
    ("move_end", 7),
    ("delete_forward", 8),
    ("finish_composition", 9),
    ("cycle_kana_variant", 10),
    ("commit_reading", 11),
    ("backspace_segment", 12),
    ("move_left_segment", 13),
    ("move_right_segment", 14),
    ("commit_raw_without_learning", 15),
    ("convert_hanja", 16),
    ("open_candidate_list", 16),
    ("conversion_left", 17),
    ("conversion_right", 18),
    ("cancel_after_host_commit", 19),
    ("finish_on_focus_loss", 20),
    ("next_page", 100),
    ("previous_page", 101),
    ("next_candidate", 102),
    ("previous_candidate", 103),
    ("first_candidate", 104),
    ("last_candidate", 105),
    ("first_candidate_or_home", 106),
    ("page_down", 100),
    ("page_up", 101),
    ("down", 102),
    ("up", 103),
];

fn command(arg: &Value) -> u32 {
    match arg {
        Value::String(name) => {
            COMMANDS
                .iter()
                .find(|(known, _)| known == name)
                .unwrap_or_else(|| panic!("unknown command {name}"))
                .1
        }
        other => u32::try_from(number(other)).expect("command"),
    }
}

/// One scenario's live state: the session, its staged root and what earlier steps left for later ones.
struct Replay {
    _root: tempfile::TempDir,
    roots: Vec<String>,
    handle: u64,
    preferences: Value,
    queries: HashMap<String, String>,
}

impl Replay {
    fn view(&self) -> Value {
        let mut view = take(host::msime_client_view(self.handle));
        normalize(&mut view, &self.roots);
        match view.get("ok") {
            Some(Value::Bool(true)) => view["value"].take(),
            _ => view,
        }
    }

    fn raw_view(&self) -> Value {
        take(host::msime_client_view(self.handle))["value"].take()
    }

    /// The generation and global candidate index a select-like argument names, from the current view (README, "Candidate arguments").
    fn candidate(&self, arg: &Value, all: bool) -> (u64, usize) {
        let list = if all {
            take(host::msime_client_all_candidates(self.handle))["value"].take()
        } else {
            self.raw_view()
        };
        let candidates = list["candidates"].as_array().cloned().unwrap_or_default();
        let index = if let Some(text) = arg.get("text").and_then(Value::as_str) {
            let row = candidates
                .iter()
                .find(|row| row["text"] == text)
                .unwrap_or_else(|| panic!("no candidate {text:?} in {list}"));
            usize::try_from(number(&row["id"]["index"])).unwrap()
        } else if let Some(global) = arg.get("global") {
            usize::try_from(number(global)).unwrap()
        } else {
            let position = usize::try_from(number(&arg["index"])).unwrap();
            if all {
                position
            } else {
                candidates.get(position).map_or(position, |row| {
                    usize::try_from(number(&row["id"]["index"])).unwrap()
                })
            }
        };
        (self.generation(&list["generation"], arg), index)
    }

    fn generation(&self, current: &Value, arg: &Value) -> u64 {
        let current = current.as_u64().unwrap_or(0);
        if arg.get("stale").and_then(Value::as_bool).unwrap_or(false) {
            if current == 0 {
                current + 1
            } else {
                current - 1
            }
        } else {
            current
        }
    }

    fn query(&self, arg: &Value) -> String {
        let name = arg
            .get("query")
            .and_then(Value::as_str)
            .unwrap_or("current");
        self.queries
            .get(name)
            .cloned()
            .unwrap_or_else(|| name.to_owned())
    }

    fn snapshot(&mut self, arg: &Value) -> String {
        if let Some(patch) = arg.get("patch") {
            merge(&mut self.preferences, patch);
        }
        json!({"format_version": 1, "revision": number(&arg["revision"]), "preferences": self.preferences})
            .to_string()
    }

    /// Runs one step and returns its response, before normalisation.
    fn run(&mut self, op: &str, arg: &Value) -> Value {
        let handle = self.handle;
        let ret = |value: Value| json!({ "return": value });
        match op {
            "type" | "grid_key" => {
                let text = arg.as_str().expect("type takes a string");
                let mut responses: Vec<Value> = text
                    .bytes()
                    .map(|byte| {
                        take(if op == "type" {
                            host::msime_client_character(handle, byte, byte.is_ascii_uppercase())
                        } else {
                            host::msime_client_grid_key(handle, byte)
                        })
                    })
                    .collect();
                let last = responses.len().saturating_sub(1);
                for response in &mut responses[..last] {
                    strip_inner_view(response);
                }
                Value::Array(responses)
            }
            "char" => {
                let (byte, shift) = character_arg(arg);
                take(host::msime_client_character(handle, byte, shift))
            }
            "touch" => {
                let (byte, shift) = character_arg(arg);
                take(host::msime_client_touch_character(
                    handle,
                    byte,
                    shift,
                    u32::try_from(number(&arg["geometry"])).unwrap(),
                    float(&arg["x"]),
                    float(&arg["y"]),
                ))
            }
            "set_key_geometry" => {
                let text = if arg.is_null() {
                    String::new()
                } else {
                    arg.to_string()
                };
                // SAFETY: the buffer outlives the synchronous call.
                take(unsafe {
                    host::msime_client_set_key_geometry(handle, text.as_ptr(), text.len())
                })
            }
            "glide" => {
                let text = arg.to_string();
                // SAFETY: the buffer outlives the synchronous call.
                take(unsafe { host::msime_client_glide(handle, text.as_ptr(), text.len()) })
            }
            "punctuation" => take(host::msime_client_punctuation(
                handle,
                byte_of(arg.as_str().expect("punctuation")),
            )),
            "punctuation_ascii" => take(host::msime_client_punctuation_ascii(
                handle,
                byte_of(arg.as_str().expect("punctuation_ascii")),
            )),
            "punctuation_with_context" => take(host::msime_client_punctuation_with_context(
                handle,
                byte_of(arg["char"].as_str().expect("char")),
                u32::try_from(number(&arg["preceding"])).unwrap(),
            )),
            "balance_paired_punctuation" => take(
                host::msime_client_balance_paired_punctuation_after_auto_close(
                    handle,
                    byte_of(arg.as_str().expect("balance_paired_punctuation")),
                ),
            ),
            "command" => take(host::msime_client_command(handle, command(arg))),
            "select" => {
                let (generation, index) = self.candidate(arg, false);
                take(host::msime_client_select(handle, generation, index))
            }
            "select_any" => {
                let (generation, index) = self.candidate(arg, true);
                take(host::msime_client_select_any_candidate(
                    handle, generation, index,
                ))
            }
            "pin" => {
                let (generation, index) = self.candidate(arg, false);
                take(host::msime_client_pin_candidate(handle, generation, index))
            }
            "remove" => {
                let (generation, index) = self.candidate(arg, false);
                take(host::msime_client_remove_candidate(
                    handle, generation, index,
                ))
            }
            "fix_position" => {
                let (generation, index) = self.candidate(arg, false);
                take(host::msime_client_fix_candidate_position(
                    handle,
                    generation,
                    index,
                    u8::try_from(number(&arg["position"])).unwrap(),
                ))
            }
            "clear_position" => {
                let (generation, index) = self.candidate(arg, false);
                take(host::msime_client_clear_candidate_position(
                    handle, generation, index,
                ))
            }
            "select_edge" => {
                let (generation, index) = self.candidate(arg, false);
                let edge = match arg["edge"].as_str() {
                    Some("first") => 0,
                    Some("last") => 1,
                    _ => u8::try_from(number(&arg["edge"])).unwrap(),
                };
                take(host::msime_client_select_edge(
                    handle, generation, index, edge,
                ))
            }
            "choose_nine_key_spelling" => {
                let view = self.raw_view();
                let spellings = view["nine_key_spellings"]
                    .as_array()
                    .cloned()
                    .unwrap_or_default();
                let index = match arg.get("spelling").and_then(Value::as_str) {
                    Some(spelling) => spellings
                        .iter()
                        .position(|item| item == spelling)
                        .unwrap_or_else(|| panic!("no spelling {spelling:?} in {view}")),
                    None => usize::try_from(number(&arg["index"])).unwrap(),
                };
                let generation = self.generation(&view["generation"], arg);
                take(host::msime_client_choose_nine_key_spelling(
                    handle, generation, index,
                ))
            }
            "set_nine_key_filter" => {
                let strokes = arg["strokes"].as_str().unwrap_or("");
                // SAFETY: the buffer outlives the synchronous call.
                take(unsafe {
                    host::msime_client_set_nine_key_filter(
                        handle,
                        arg["single_character"].as_bool().unwrap_or(false),
                        strokes.as_ptr(),
                        strokes.len(),
                    )
                })
            }
            "grid_helpcode" => take(host::msime_client_grid_helpcode(
                handle,
                u8::try_from(number(&arg["op"])).unwrap(),
                arg.get("letter").and_then(Value::as_str).map_or(0, byte_of),
            )),
            "online_query" => {
                let response = take(host::msime_client_online_query(handle));
                if response["ok"] == true && !response["value"].is_null() {
                    let name = arg.as_str().unwrap_or("current").to_owned();
                    self.queries.insert(name, response["value"].to_string());
                }
                response
            }
            "apply_online_candidates" => {
                let query = self.query(arg);
                let candidates = arg["candidates"].to_string();
                // SAFETY: both buffers outlive the synchronous call.
                take(unsafe {
                    host::msime_client_apply_online_candidates(
                        handle,
                        query.as_ptr(),
                        query.len(),
                        candidates.as_ptr(),
                        candidates.len(),
                        source(&arg["source"]),
                    )
                })
            }
            "apply_online_candidate" => {
                let query = self.query(arg);
                let candidate = arg["candidate"].as_str().expect("candidate");
                let candidates = json!([candidate]).to_string();
                // SAFETY: both buffers outlive the synchronous call.
                take(unsafe {
                    host::msime_client_apply_online_candidates(
                        handle,
                        query.as_ptr(),
                        query.len(),
                        candidates.as_ptr(),
                        candidates.len(),
                        source(&arg["source"]),
                    )
                })
            }
            "apply_cloud_response" => {
                let query = self.query(arg);
                let body = arg["body"].as_str().expect("body");
                // SAFETY: both buffers outlive the synchronous call.
                take(unsafe {
                    host::msime_client_apply_cloud_response(
                        handle,
                        query.as_ptr(),
                        query.len(),
                        body.as_ptr(),
                        body.len(),
                    )
                })
            }
            "clear_online_candidates" => take(host::msime_client_clear_online_candidates(
                handle,
                source(&arg["source"]),
            )),
            "resolve_online_candidates" => {
                let query = self.query(arg);
                // SAFETY: the buffer outlives the synchronous call.
                take(unsafe {
                    host::msime_client_resolve_online_candidates(
                        handle,
                        query.as_ptr(),
                        query.len(),
                        source(&arg["source"]),
                    )
                })
            }
            "set_ai_credential" => {
                let token = arg.as_str().expect("set_ai_credential");
                // SAFETY: the buffer outlives the synchronous call.
                take(unsafe {
                    host::msime_client_set_ai_credential(handle, token.as_ptr(), token.len())
                })
            }
            "update_preferences" => {
                let snapshot = self.snapshot(arg);
                // SAFETY: the buffer outlives the synchronous call.
                take(unsafe {
                    host::msime_client_update_preferences(handle, snapshot.as_ptr(), snapshot.len())
                })
            }
            "focus" => take(host::msime_client_focus(handle, flag(arg))),
            "set_chinese_punctuation" => take(host::msime_client_set_chinese_punctuation(
                handle,
                flag(arg),
            )),
            "set_multilingual_output" => take(host::msime_client_set_multilingual_output(
                handle,
                flag(arg),
            )),
            "set_character_width" => {
                take(host::msime_client_set_character_width(handle, flag(arg)))
            }
            "set_english_mode" => take(host::msime_client_set_english_mode(handle, flag(arg))),
            "set_nine_key_mode" => take(host::msime_client_set_nine_key_mode(handle, flag(arg))),
            "set_private_session" => {
                take(host::msime_client_set_private_session(handle, flag(arg)))
            }
            "set_caps_lock" => take(host::msime_client_set_caps_lock(handle, flag(arg))),
            "set_paired_punctuation" => {
                take(host::msime_client_set_paired_punctuation(handle, flag(arg)))
            }
            "set_key_grid" => take(host::msime_client_set_key_grid(
                handle,
                u8::try_from(number(arg)).unwrap(),
            )),
            "set_punctuation_lock" => take(host::msime_client_set_punctuation_lock(
                handle,
                u8::try_from(number(arg)).unwrap(),
            )),
            "set_candidate_page_size" => take(host::msime_client_set_candidate_page_size(
                handle,
                u8::try_from(number(arg)).unwrap(),
            )),
            "set_lifecycle" => ret(json!(host::msime_client_set_lifecycle(
                handle,
                u32::try_from(number(arg)).unwrap()
            ))),
            "key" => ret(json!(host::msime_client_key(
                handle,
                u32::try_from(number(arg)).unwrap()
            ))),
            "set_field_traits" => ret(json!(host::msime_client_set_field_traits(
                handle,
                u32::try_from(number(arg)).unwrap()
            ))),
            "set_active" => ret(json!(host::msime_client_set_active(handle, flag(arg)))),
            "view" => take(host::msime_client_view(handle)),
            "all_candidates" => take(host::msime_client_all_candidates(handle)),
            "candidate_range" => take(host::msime_client_candidate_range(
                handle,
                usize::try_from(number(&arg["start"])).unwrap(),
                usize::try_from(number(&arg["count"])).unwrap(),
            )),
            "set_display_page" => {
                let view = self.raw_view();
                let generation = self.generation(&view["generation"], arg);
                let indices: Vec<usize> = arg["indices"]
                    .as_array()
                    .expect("indices")
                    .iter()
                    .map(|index| usize::try_from(number(index)).unwrap())
                    .collect();
                // SAFETY: the index array outlives the synchronous call.
                take(unsafe {
                    host::msime_client_set_display_page(
                        handle,
                        generation,
                        indices.as_ptr(),
                        indices.len(),
                    )
                })
            }
            "english_completions" => {
                let prefix = arg["prefix"].as_str().expect("prefix");
                // SAFETY: the buffer outlives the synchronous call.
                take(unsafe {
                    host::msime_client_english_completions(
                        handle,
                        prefix.as_ptr(),
                        prefix.len(),
                        usize::try_from(number(&arg["limit"])).unwrap(),
                    )
                })
            }
            "reset_cache" => take(host::msime_client_reset_cache(handle)),
            other => panic!("unknown op {other}"),
        }
    }
}

fn path_text(path: &Path) -> String {
    path.to_str().expect("UTF-8 temporary path").to_owned()
}

/// Expands `$ROOT` at the start of every string in the scenario's extra host options.
fn expand_root(value: &Value, root: &str) -> Value {
    match value {
        Value::String(text) => Value::String(text.replace("$ROOT", root)),
        Value::Array(items) => {
            Value::Array(items.iter().map(|item| expand_root(item, root)).collect())
        }
        Value::Object(fields) => Value::Object(
            fields
                .iter()
                .map(|(key, field)| (key.clone(), expand_root(field, root)))
                .collect(),
        ),
        other => other.clone(),
    }
}

/// Stages the fixture, opens the session and records step 0 (README, "Fixture" and "Records").
fn open(scenario: &Value) -> (Replay, Value) {
    let root = tempfile::tempdir().unwrap();
    let base = path_text(root.path());
    let canonical = path_text(&std::fs::canonicalize(root.path()).unwrap());
    let roots = if canonical == base {
        vec![base.clone()]
    } else {
        vec![canonical, base.clone()]
    };
    for name in ["resources", "dictionaries", "user", "cache"] {
        std::fs::create_dir_all(root.path().join(name)).unwrap();
    }
    let fixture = &scenario["fixture"];
    if let Some(databases) = fixture["databases"].as_object() {
        for (name, sql) in databases {
            for directory in ["resources", "dictionaries"] {
                rusqlite::Connection::open(root.path().join(directory).join(name))
                    .unwrap()
                    .execute_batch(sql.as_str().expect("database SQL"))
                    .unwrap_or_else(|error| panic!("{name}: {error}"));
            }
        }
    }
    if let Some(files) = fixture["files"].as_object() {
        for (relative, text) in files {
            let path = root.path().join(relative);
            std::fs::create_dir_all(path.parent().unwrap()).unwrap();
            std::fs::write(&path, text.as_str().expect("file text")).unwrap();
        }
    }
    let mut preferences = take(host::msime_client_default_preferences())["value"].take();
    if let Some(patch) = scenario["options"].get("preferences") {
        merge(&mut preferences, patch);
    }
    let mut options = json!({
        "api_version": 1,
        "resources": path_text(&root.path().join("resources")),
        "user_data": path_text(&root.path().join("user")),
        "cache": path_text(&root.path().join("cache")),
        "dictionaries": path_text(&root.path().join("dictionaries")),
        "preferences": preferences,
    });
    if let Some(extra) = scenario["options"]["host"].as_object() {
        for (key, value) in extra {
            options[key] = expand_root(value, &base);
        }
    }
    let document = options.to_string();
    // SAFETY: the buffer outlives the synchronous call.
    let created = take(unsafe { host::msime_client_create(document.as_ptr(), document.len()) });
    assert_eq!(
        created["ok"], true,
        "{}: create failed: {created}",
        scenario["name"]
    );
    let handle = created["value"]["session"].as_u64().unwrap();
    let replay = Replay {
        _root: root,
        roots,
        handle,
        preferences,
        queries: HashMap::new(),
    };
    let mut response = created;
    normalize(&mut response, &replay.roots);
    let view = replay.view();
    strip_view(&mut response, &view);
    (
        replay,
        json!({"op": "create", "response": response, "view": view}),
    )
}

/// Replays one scenario and returns its record.
fn replay(scenario: &Value) -> Value {
    let (mut replay, first) = open(scenario);
    let mut steps = vec![first];
    for step in scenario["steps"].as_array().expect("steps") {
        let op = step["op"].as_str().expect("op");
        let mut response = replay.run(op, &step["arg"]);
        normalize(&mut response, &replay.roots);
        let view = replay.view();
        match &mut response {
            Value::Array(responses) => {
                if let Some(last) = responses.last_mut() {
                    strip_view(last, &view);
                }
            }
            response => strip_view(response, &view),
        }
        steps.push(json!({"op": op, "response": response, "view": view}));
    }
    let mut destroyed = take(host::msime_client_destroy(replay.handle));
    normalize(&mut destroyed, &replay.roots);
    steps.push(json!({"op": "destroy", "response": destroyed, "view": Value::Null}));
    json!({"name": scenario["name"], "steps": steps})
}

/// JSON-pointer paths where `expected` and `actual` differ, at most `limit` of them.
fn differences(expected: &Value, actual: &Value, path: &str, out: &mut Vec<String>, limit: usize) {
    if out.len() >= limit || expected == actual {
        return;
    }
    match (expected, actual) {
        (Value::Object(left), Value::Object(right)) => {
            let keys: BTreeSet<&String> = left.keys().chain(right.keys()).collect();
            for key in keys {
                let child = format!("{path}/{key}");
                match (left.get(key), right.get(key)) {
                    (Some(a), Some(b)) => differences(a, b, &child, out, limit),
                    (a, b) => out.push(format!(
                        "{child}: expected {} got {}",
                        a.map_or("<absent>".into(), Value::to_string),
                        b.map_or("<absent>".into(), Value::to_string)
                    )),
                }
                if out.len() >= limit {
                    return;
                }
            }
        }
        (Value::Array(left), Value::Array(right)) if left.len() == right.len() => {
            for (index, (a, b)) in left.iter().zip(right).enumerate() {
                differences(a, b, &format!("{path}/{index}"), out, limit);
            }
        }
        _ => out.push(format!("{path}: expected {expected} got {actual}")),
    }
}

fn read_json(path: &Path) -> Value {
    let bytes = std::fs::read(path).unwrap_or_else(|error| panic!("{}: {error}", path.display()));
    serde_json::from_slice(&bytes).unwrap_or_else(|error| panic!("{}: {error}", path.display()))
}

fn json_files(directory: &Path) -> BTreeMap<String, PathBuf> {
    std::fs::read_dir(directory)
        .unwrap_or_else(|error| panic!("{}: {error}", directory.display()))
        .map(|entry| entry.unwrap().path())
        .filter(|path| {
            path.extension()
                .is_some_and(|extension| extension == "json")
        })
        .map(|path| (path.file_stem().unwrap().to_str().unwrap().to_owned(), path))
        .collect()
}

#[test]
fn host_scenarios_replay_their_recorded_golden() {
    let golden = golden_dir();
    let scenarios = json_files(&golden.join("scenarios"));
    let expected = json_files(&golden.join("expected"));
    assert!(
        scenarios.len() >= SCENARIO_FLOOR,
        "{} scenarios, below the floor of {SCENARIO_FLOOR}",
        scenarios.len()
    );
    let unrecorded: Vec<&String> = scenarios
        .keys()
        .filter(|name| !expected.contains_key(*name))
        .collect();
    let orphaned: Vec<&String> = expected
        .keys()
        .filter(|name| !scenarios.contains_key(*name))
        .collect();
    assert!(
        unrecorded.is_empty() && orphaned.is_empty(),
        "scenarios without expected/: {unrecorded:?}; expected/ without a scenario: {orphaned:?}"
    );
    let actual_dir = std::env::var_os("MSIME_HOST_GOLDEN_ACTUAL").map(PathBuf::from);
    if let Some(directory) = &actual_dir {
        std::fs::create_dir_all(directory).unwrap();
    }
    let mut failures = Vec::new();
    for (name, path) in &scenarios {
        let scenario = read_json(path);
        assert_eq!(scenario["name"], name.as_str(), "{}", path.display());
        let first = replay(&scenario);
        let second = replay(&scenario);
        if let Some(directory) = &actual_dir {
            let mut text = serde_json::to_string_pretty(&first).unwrap();
            text.push('\n');
            std::fs::write(directory.join(format!("{name}.json")), text).unwrap();
        }
        let mut found = Vec::new();
        differences(&first, &second, "", &mut found, MAX_REPORTED_DIFFERENCES);
        if !found.is_empty() {
            failures.push(format!(
                "{name}: two replays in one process differ\n  {}",
                found.join("\n  ")
            ));
            continue;
        }
        let recorded = read_json(&expected[name]);
        differences(&recorded, &first, "", &mut found, MAX_REPORTED_DIFFERENCES);
        if !found.is_empty() {
            failures.push(format!("{name}\n  {}", found.join("\n  ")));
        }
    }
    assert!(
        failures.is_empty(),
        "{} of {} host scenarios differ from their golden:\n{}",
        failures.len(),
        scenarios.len(),
        failures.join("\n")
    );
}
