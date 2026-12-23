use super::*;
use msime_client_core::edition::Edition;

type Entry = unsafe extern "C" fn(*const u8, usize) -> *mut c_char;

fn call(entry: Entry, request: &Value) -> Value {
    let bytes = request.to_string();
    let raw = unsafe { entry(bytes.as_ptr(), bytes.len()) };
    let text = unsafe { std::ffi::CStr::from_ptr(raw) }
        .to_str()
        .unwrap()
        .to_owned();
    unsafe { msime_client_string_free(raw) };
    serde_json::from_str(&text).unwrap()
}

fn ok(response: Value) -> Value {
    assert_eq!(response["ok"], json!(true), "{response}");
    response["value"].clone()
}

fn error(response: Value) -> String {
    assert_eq!(response["ok"], json!(false), "{response}");
    response["error"].as_str().unwrap().to_owned()
}

fn directory_of(root: &tempfile::TempDir) -> String {
    root.path().to_str().unwrap().to_owned()
}

fn load(directory: &str) -> Value {
    ok(call(
        msime_client_preferences_load_json,
        &json!({"preferences_directory": directory}),
    ))
}

fn apply(directory: &str, revision: u64, patch: Value) -> Value {
    call(
        msime_client_preferences_patch,
        &json!({"preferences_directory": directory, "expected_revision": revision, "patch": patch}),
    )
}

fn on_disk(directory: &str) -> Vec<u8> {
    std::fs::read(std::path::Path::new(directory).join("preferences.json")).unwrap()
}

#[test]
fn load_json_matches_load_preferences_and_rejects_bad_requests() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let loaded = load(&directory);
    assert_eq!(loaded["revision"], json!(0));
    let raw = unsafe { msime_client_load_preferences(directory.as_ptr(), directory.len()) };
    let text = unsafe { std::ffi::CStr::from_ptr(raw) }
        .to_str()
        .unwrap()
        .to_owned();
    unsafe { msime_client_string_free(raw) };
    assert_eq!(
        serde_json::from_str::<Value>(&text).unwrap()["value"],
        loaded
    );
    for request in [
        json!({"preferences_directory": "relative/path"}),
        json!({"preferences_directory": directory, "extra": true}),
        json!({}),
    ] {
        assert!(!error(call(msime_client_preferences_load_json, &request)).is_empty());
    }
    let raw = unsafe { msime_client_preferences_load_json(std::ptr::null(), 0) };
    let text = unsafe { std::ffi::CStr::from_ptr(raw) }
        .to_str()
        .unwrap()
        .to_owned();
    unsafe { msime_client_string_free(raw) };
    assert_eq!(
        serde_json::from_str::<Value>(&text).unwrap()["ok"],
        json!(false)
    );
}

#[test]
fn patch_reports_conflict_without_writing() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let first = ok(apply(&directory, 0, json!({"candidate_page_size": 7})));
    assert_eq!(first["preferences"]["candidate_page_size"], json!(7));
    let revision = first["revision"].as_u64().unwrap();
    assert!(revision > 0);
    let before = on_disk(&directory);
    assert_eq!(
        error(apply(&directory, 0, json!({"candidate_page_size": 8}))),
        "conflict"
    );
    assert_eq!(on_disk(&directory), before);
    let second = ok(apply(
        &directory,
        revision,
        json!({"candidate_page_size": 8}),
    ));
    assert_eq!(second["preferences"]["candidate_page_size"], json!(8));
    assert_eq!(load(&directory), second);
}

#[test]
fn patch_null_deletes_a_key_back_to_its_default() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let set = ok(apply(
        &directory,
        0,
        json!({"update_auto_download": true, "preserve_english_punctuation": [",", "`"]}),
    ));
    assert_eq!(set["preferences"]["update_auto_download"], json!(true));
    let document: Value = serde_json::from_slice(&on_disk(&directory)).unwrap();
    assert_eq!(
        document["preferences"]["preserve_english_punctuation"],
        json!([",", "`"])
    );
    let cleared = ok(apply(
        &directory,
        set["revision"].as_u64().unwrap(),
        json!({"update_auto_download": null, "preserve_english_punctuation": null}),
    ));
    assert!(cleared["preferences"].get("update_auto_download").is_none());
    assert!(cleared["preferences"]
        .get("preserve_english_punctuation")
        .is_none());
    let document: Value = serde_json::from_slice(&on_disk(&directory)).unwrap();
    assert!(document["preferences"]
        .get("update_auto_download")
        .is_none());
    assert!(document["preferences"]
        .get("preserve_english_punctuation")
        .is_none());
}

#[test]
fn nested_patch_keeps_the_sibling_fields() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let first = ok(apply(
        &directory,
        0,
        json!({"quanpin_helpcode": {"enabled": false, "schema": "xiaohe"}, "keybindings": {"switch_language_shift": false}}),
    ));
    let second = ok(apply(
        &directory,
        first["revision"].as_u64().unwrap(),
        json!({"quanpin_helpcode": {"component_filter_backtick": true}, "keybindings": {"shift_tap_uppercase_english": true}}),
    ));
    let helpcode = &second["preferences"]["quanpin_helpcode"];
    assert_eq!(helpcode["component_filter_backtick"], json!(true));
    assert_eq!(helpcode["enabled"], json!(false));
    assert_eq!(helpcode["schema"], json!("xiaohe"));
    let keybindings = &second["preferences"]["keybindings"];
    assert_eq!(keybindings["shift_tap_uppercase_english"], json!(true));
    assert_eq!(keybindings["switch_language_shift"], json!(false));
    assert_eq!(
        keybindings["symbol_panel_left_option_hold"],
        first["preferences"]["keybindings"]["symbol_panel_left_option_hold"]
    );
}

#[test]
fn array_patch_replaces_the_whole_list() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let first = ok(apply(
        &directory,
        0,
        json!({"preserve_english_punctuation": [",", ".", "?"]}),
    ));
    let second = ok(apply(
        &directory,
        first["revision"].as_u64().unwrap(),
        json!({"preserve_english_punctuation": ["<"]}),
    ));
    assert_eq!(
        second["preferences"]["preserve_english_punctuation"],
        json!(["<"])
    );
}

#[test]
fn invalid_patches_are_rejected_without_writing() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let first = ok(apply(&directory, 0, json!({"candidate_page_size": 6})));
    let revision = first["revision"].as_u64().unwrap();
    let before = on_disk(&directory);
    for patch in [
        json!({"preserve_english_punctuation": ["/"]}),
        json!({"preserve_english_punctuation": ["，"]}),
        json!({"preserve_english_punctuation": [",", ","]}),
        json!({"wubi_phrase_placement": "middle"}),
        json!({"synthetic_unknown_key": true}),
        json!({"quanpin_helpcode": {"synthetic_unknown_key": true}}),
        json!([]),
    ] {
        let message = error(apply(&directory, revision, patch.clone()));
        assert_ne!(message, "conflict", "{patch}");
        assert_eq!(on_disk(&directory), before, "{patch}");
    }
    for request in [
        json!({"preferences_directory": "relative", "expected_revision": revision, "patch": {}}),
        json!({"preferences_directory": directory, "patch": {}}),
        json!({"preferences_directory": directory, "expected_revision": revision, "patch": {}, "extra": 1}),
    ] {
        assert!(!error(call(msime_client_preferences_patch, &request)).is_empty());
    }
    assert_eq!(on_disk(&directory), before);
}

#[test]
fn patch_disabling_clipboard_history_clears_the_saved_history() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let first = ok(apply(&directory, 0, json!({"clipboard_history": true})));
    let history = std::path::Path::new(&directory).join("clipboard_history.json");
    let mut store = msime_client_core::clipboard::ClipboardHistoryStore::open(&history);
    assert!(store.push("synthetic clipboard text".into()).unwrap());
    let mut saved = msime_client_core::clipboard::ClipboardHistoryStore::open(&history);
    saved.load().unwrap();
    assert_eq!(saved.entries().len(), 1);
    ok(apply(
        &directory,
        first["revision"].as_u64().unwrap(),
        json!({"clipboard_history": false}),
    ));
    let mut reopened = msime_client_core::clipboard::ClipboardHistoryStore::open(&history);
    reopened.load().unwrap();
    assert!(reopened.entries().is_empty());
}

fn controls_for(directory: &str, platform: &str, modes: Value) -> Value {
    ok(call(
        msime_client_settings_controls,
        &json!({"preferences_directory": directory, "platform": platform, "enabled_input_modes": modes}),
    ))
}

fn row<'a>(view: &'a Value, key: &str) -> &'a Value {
    view["controls"]
        .as_array()
        .unwrap()
        .iter()
        .find(|row| row["key"] == key)
        .unwrap()
}

#[test]
fn controls_read_the_edition_recorded_in_the_directory() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let full = controls_for(&directory, "macos", json!(["quanpin", "wubi"]));
    assert_eq!(full["revision"], json!(0));
    assert_eq!(full["controls"].as_array().unwrap().len(), 15);
    assert_eq!(full["preserve_english_keys"].as_array().unwrap().len(), 21);
    assert_eq!(
        row(&full, "quanpin_helpcode.component_filter_backtick")["offered"],
        json!(true)
    );
    assert_eq!(row(&full, "wubi_phrase_placement")["offered"], json!(true));

    let wubi_root = tempfile::tempdir().unwrap();
    Edition::by_id("wubi")
        .unwrap()
        .record_in(wubi_root.path())
        .unwrap();
    let wubi_directory = directory_of(&wubi_root);
    let wubi = controls_for(&wubi_directory, "macos", json!(["wubi"]));
    assert_eq!(
        row(&wubi, "quanpin_helpcode.component_filter_backtick")["offered"],
        json!(false)
    );
    assert_eq!(row(&wubi, "wubi_phrase_placement")["offered"], json!(true));
    let not_listed = controls_for(&wubi_directory, "macos", json!([]));
    assert_eq!(
        row(&not_listed, "wubi_phrase_placement")["offered"],
        json!(false)
    );
}

#[test]
fn controls_follow_the_stored_preferences() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let saved = ok(apply(
        &directory,
        0,
        json!({"keybindings": {"switch_language_shift": false}, "learning": false}),
    ));
    let view = controls_for(&directory, "macos", json!(["quanpin", "wubi"]));
    assert_eq!(view["revision"], saved["revision"]);
    let shift = row(&view, "keybindings.shift_tap_uppercase_english");
    assert_eq!(shift["offered"], json!(true));
    assert_eq!(shift["enabled"], json!(false));
    let select = row(&view, "keybindings.shift_tap_select_candidates");
    assert_eq!(select["offered"], json!(true));
    assert_eq!(select["enabled"], json!(true));
    assert_eq!(row(&view, "wubi_phrase_placement")["offered"], json!(false));
    let windows = controls_for(&directory, "windows", json!(["quanpin", "wubi"]));
    assert_eq!(
        row(&windows, "keybindings.shift_tap_uppercase_english")["offered"],
        json!(false)
    );
    assert_eq!(
        row(&windows, "update_auto_download")["offered"],
        json!(false)
    );
    for key in [
        "keybindings.open_cloud_clipboard",
        "keybindings.open_local_clipboard",
    ] {
        assert_eq!(row(&view, key)["offered"], json!(true));
        assert_eq!(row(&windows, key)["offered"], json!(false));
    }
}

fn independent_patch(directory: &str, revision: u64, patch: Value) -> Value {
    call(
        msime_client_preferences_patch,
        &json!({
            "preferences_directory": directory, "expected_revision": revision,
            "patch": patch, "preserve_quanpin_autocorrect": true
        }),
    )
}

#[test]
fn quanpin_toggle_replays_against_the_latest_legacy_and_explicit_values() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    let original = ok(apply(
        &directory,
        0,
        json!({"quanpin": {
            "autocorrect_neighbor": false, "autocorrect_transposition": false
        }}),
    ));
    let revision = original["revision"].as_u64().unwrap();
    let legacy = &original["preferences"]["quanpin"];
    assert!(legacy.get("autocorrect_missing").is_none());
    assert!(legacy.get("autocorrect_extra").is_none());
    let view = controls_for(&directory, "macos", json!([]));
    assert_eq!(
        row(&view, "quanpin.autocorrect_missing")["effective_value"],
        json!(false)
    );
    assert_eq!(
        row(&view, "quanpin.autocorrect_extra")["effective_value"],
        json!(false)
    );

    // 另一个进程显式设了漏打，多打仍继承。重试只补多打，保留它写下的漏打。
    let concurrent = ok(apply(
        &directory,
        revision,
        json!({"quanpin": {"autocorrect_missing": true}, "learning": false}),
    ));
    let before_retry = on_disk(&directory);
    let change = json!({"quanpin": {"autocorrect_neighbor": true}});
    assert_eq!(
        error(independent_patch(&directory, revision, change.clone())),
        "conflict"
    );
    assert_eq!(on_disk(&directory), before_retry);
    let rebased = ok(independent_patch(
        &directory,
        concurrent["revision"].as_u64().unwrap(),
        change,
    ));
    assert_eq!(rebased["preferences"]["learning"], json!(false));
    let quanpin = &rebased["preferences"]["quanpin"];
    assert_eq!(quanpin["autocorrect_neighbor"], json!(true));
    assert_eq!(quanpin["autocorrect_transposition"], json!(false));
    assert_eq!(quanpin["autocorrect_missing"], json!(true));
    assert_eq!(quanpin["autocorrect_extra"], json!(false));

    let only_extra = ok(independent_patch(
        &directory,
        rebased["revision"].as_u64().unwrap(),
        json!({"quanpin": {"autocorrect_extra": true}}),
    ));
    assert_eq!(load(&directory), only_extra);
    assert_eq!(
        only_extra["preferences"]["quanpin"]["autocorrect_missing"],
        json!(true)
    );
    assert_eq!(
        only_extra["preferences"]["quanpin"]["autocorrect_extra"],
        json!(true)
    );
    let latest = controls_for(&directory, "macos", json!([]));
    assert_eq!(
        row(&latest, "quanpin.autocorrect_extra")["effective_value"],
        json!(true)
    );

    let latest_revision = only_extra["revision"].as_u64().unwrap();
    let stored = on_disk(&directory);
    for invalid in [
        json!({"learning": false}),
        json!({"quanpin": {"autocorrect_missing": null}}),
        json!({"quanpin": {"autocorrect_neighbor": false, "autocorrect_extra": false}}),
    ] {
        assert!(!error(independent_patch(&directory, latest_revision, invalid)).is_empty());
        assert_eq!(on_disk(&directory), stored);
    }
}

#[test]
fn controls_reject_malformed_requests() {
    let root = tempfile::tempdir().unwrap();
    let directory = directory_of(&root);
    for request in [
        json!({"preferences_directory": directory, "platform": "macos"}),
        json!({"preferences_directory": directory, "platform": "beos", "enabled_input_modes": []}),
        json!({"preferences_directory": directory, "platform": "macos", "enabled_input_modes": ["future_scheme"]}),
        json!({"preferences_directory": "relative", "platform": "macos", "enabled_input_modes": []}),
        json!({"preferences_directory": directory, "platform": "macos", "enabled_input_modes": [], "edition": "full"}),
    ] {
        assert!(!error(call(msime_client_settings_controls, &request)).is_empty());
    }
}

#[test]
fn quanpin_autocorrect_preview_keeps_inherited_and_explicit_values() {
    let legacy = json!({
        "autocorrect_neighbor": false,
        "autocorrect_transposition": false,
    });
    let preview = ok(call(
        msime_client_quanpin_autocorrect,
        &json!({"quanpin": legacy}),
    ));
    assert_eq!(
        preview["effective"],
        json!({
            "autocorrect_neighbor": false, "autocorrect_transposition": false,
            "autocorrect_missing": false, "autocorrect_extra": false,
        })
    );
    assert_eq!(preview["patch"], json!({}));
    let edited = ok(call(
        msime_client_quanpin_autocorrect,
        &json!({"quanpin": legacy, "edit": {"key": "autocorrect_neighbor", "enabled": true}}),
    ));
    assert_eq!(
        edited["patch"],
        json!({
            "autocorrect_neighbor": true, "autocorrect_missing": false, "autocorrect_extra": false,
        })
    );

    let mixed = json!({
        "autocorrect_neighbor": false,
        "autocorrect_transposition": true,
        "autocorrect_missing": false,
    });
    let edited = ok(call(
        msime_client_quanpin_autocorrect,
        &json!({"quanpin": mixed, "edit": {"key": "autocorrect_transposition", "enabled": false}}),
    ));
    assert_eq!(edited["effective"]["autocorrect_missing"], false);
    assert_eq!(edited["effective"]["autocorrect_extra"], true);
    assert_eq!(
        edited["patch"],
        json!({"autocorrect_transposition": false, "autocorrect_extra": true})
    );
    let edited = ok(call(
        msime_client_quanpin_autocorrect,
        &json!({"quanpin": mixed, "edit": {"key": "autocorrect_missing", "enabled": true}}),
    ));
    assert_eq!(edited["patch"], json!({"autocorrect_missing": true}));
    assert!(!error(call(
        msime_client_quanpin_autocorrect,
        &json!({"quanpin": mixed, "edit": {"key": "autocorrect_unknown", "enabled": true}}),
    ))
    .is_empty());
}
