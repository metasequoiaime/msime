//! 原生设置页的三个 JSON 入口：读偏好、字段级补丁写偏好、控件规则。请求和响应都是 JSON，形状适合放进 `msime_rust_client` 函数表的 `msime_rust_client_json_entry`。
use super::with_bounded_bytes;
use crate::*;
use msime_client_core::host_surface::HostPlatform;
use msime_client_core::preferences::controls::{settings_controls, SettingsHost};
use msime_client_core::preferences::{InputScheme, PreferencesError};

/// 只带目录的请求最多这么大，与其他偏好入口对目录的上限相同，多出的是 JSON 外壳和模式列表。
const DIRECTORY_REQUEST_LIMIT: usize = 32 * 1024;

fn preferences_directory(value: &str) -> Result<&str, String> {
    if super::absolute_path(value) {
        Ok(value)
    } else {
        Err("preferences directory must be absolute".into())
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct LoadRequest {
    preferences_directory: String,
}

fn load_json(bytes: &[u8]) -> Result<Value, String> {
    let request: LoadRequest =
        serde_json::from_slice(bytes).map_err(|_| "invalid preferences load request")?;
    super::host::load_preferences_document(preferences_directory(&request.preferences_directory)?)
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct PatchRequest {
    preferences_directory: String,
    expected_revision: u64,
    patch: Value,
}

fn patch(bytes: &[u8]) -> Result<Value, String> {
    let request: PatchRequest =
        serde_json::from_slice(bytes).map_err(|_| "invalid preferences patch request")?;
    let store = PreferencesStore::new(preferences_directory(&request.preferences_directory)?);
    let saved = store
        .apply_patch(request.expected_revision, &request.patch)
        .map_err(|error| match error {
            PreferencesError::Conflict => "conflict".to_owned(),
            other => other.to_string(),
        })?;
    // 与 msime_client_save_preferences 相同：关掉剪贴板历史的那次写入同时清空已存的历史。
    if !saved.preferences.clipboard_history {
        store
            .clear_disabled_clipboard_history()
            .map_err(|e| e.to_string())?;
    }
    serde_json::to_value(saved).map_err(|e| e.to_string())
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ControlsRequest {
    preferences_directory: String,
    platform: HostPlatform,
    enabled_input_modes: Vec<InputScheme>,
}

fn controls(bytes: &[u8]) -> Result<Value, String> {
    let request: ControlsRequest =
        serde_json::from_slice(bytes).map_err(|_| "invalid settings controls request")?;
    let store = PreferencesStore::new(preferences_directory(&request.preferences_directory)?);
    let snapshot = store.load().map_err(|e| e.to_string())?;
    let view = settings_controls(
        &snapshot.preferences,
        &SettingsHost {
            platform: request.platform,
            edition: store.edition(),
            enabled_input_modes: &request.enabled_input_modes,
        },
    );
    let mut value = serde_json::to_value(view).map_err(|e| e.to_string())?;
    value["revision"] = snapshot.revision.into();
    Ok(value)
}

/// 读偏好目录里的当前快照，JSON 请求 `{preferences_directory}`；与 `msime_client_load_preferences` 读法相同。
/// # Safety
/// `request` 指向 `length` 个可读字节，空指针被拒绝；响应用 `msime_client_string_free` 释放。
#[no_mangle]
pub unsafe extern "C" fn msime_client_preferences_load_json(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            DIRECTORY_REQUEST_LIMIT,
            "invalid preferences load request",
            load_json,
        )
    })
}

/// 在偏好锁内按修订号应用一个字段级补丁，见 `PreferencesStore::apply_patch`。
/// # Safety
/// `request` 指向 `length` 个可读字节，空指针被拒绝；响应用 `msime_client_string_free` 释放。
#[no_mangle]
pub unsafe extern "C" fn msime_client_preferences_patch(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            PREFERENCES_DOCUMENT_LIMIT,
            "invalid preferences patch request",
            patch,
        )
    })
}

/// 原生设置页各行的显示与可用状态，见 `msime_client_core::preferences::controls`。
/// # Safety
/// `request` 指向 `length` 个可读字节，空指针被拒绝；响应用 `msime_client_string_free` 释放。
#[no_mangle]
pub unsafe extern "C" fn msime_client_settings_controls(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            DIRECTORY_REQUEST_LIMIT,
            "invalid settings controls request",
            controls,
        )
    })
}

#[cfg(test)]
mod tests {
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
        assert_eq!(full["controls"].as_array().unwrap().len(), 6);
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
}
