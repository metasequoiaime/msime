//! Android 本地备份（#12584）：账号设置文档只有服务端收的那些键，备份另带设置文件全文，导出再恢复后共享偏好一项不少。

use super::*;
use msime_client_core::preferences::default_text_edit_button_order;
use msime_client_core::settings_document::{export_document, VERSION};
use std::ffi::CStr;
use std::path::Path;

fn call(function: unsafe extern "C" fn(*const u8, usize) -> *mut c_char, request: Value) -> Value {
    let bytes = request.to_string();
    // SAFETY: 缓冲区在本次调用期间有效，返回的字符串在下面释放。
    unsafe {
        let raw = function(bytes.as_ptr(), bytes.len());
        let text = CStr::from_ptr(raw).to_str().unwrap().to_owned();
        msime_client_string_free(raw);
        serde_json::from_str(&text).unwrap()
    }
}

/// 报告者改过的几类设置，加上几项账号文档不带的偏好，都取与出厂值不同的值。
fn customized() -> Preferences {
    let mut preferences = Preferences::default();
    preferences.touch_text_edit_button_order.reverse();
    preferences.sentence_association.word_lattice = !preferences.sentence_association.word_lattice;
    preferences.sentence_association.neural_keyboard =
        !preferences.sentence_association.neural_keyboard;
    preferences.english_suggestions = !preferences.english_suggestions;
    preferences.caret_edit_suffix = !preferences.caret_edit_suffix;
    preferences.touch_keyboard_height_adjustment = 12;
    preferences.voice_input.asr_token = "SENTINEL-asr".into();
    preferences
}

fn export(directory: &Path) -> Value {
    let exported = call(
        msime_client_account_settings_export,
        json!({ "preferences_directory": directory, "include_document": true }),
    );
    assert_eq!(exported["ok"], true, "{exported}");
    assert!(!exported.to_string().contains("SENTINEL"));
    exported["value"].clone()
}

/// 与 Android 恢复时一样，字段表按备份里每个值自己的类型声明。
fn apply(directory: &Path, settings: &Value, document: Option<&str>) -> Value {
    let fields: serde_json::Map<String, Value> = settings
        .as_object()
        .unwrap()
        .iter()
        .map(|(key, value)| {
            let kind = match value {
                Value::Bool(_) => "boolean",
                Value::Number(number) if number.is_f64() => "number",
                Value::Number(_) => "integer",
                _ => "string",
            };
            (key.clone(), json!({ "type": kind }))
        })
        .collect();
    let mut request = json!({
        "preferences_directory": directory,
        "cloud": { "revision": 0, "settings": settings },
        "schema": {
            "fields": fields,
            "maximum_bytes": 1_048_576,
            "update_mode": "replace",
            "revision_required": true,
        },
        "feedback": { "soundEnabled": true, "hapticsEnabled": true, "hapticStrength": "medium" },
    });
    if let Some(document) = document {
        request["document"] = document.into();
    }
    let applied = call(msime_client_account_settings_apply, request);
    assert_eq!(applied["ok"], true, "{applied}");
    applied["value"].clone()
}

#[test]
fn a_backup_restores_every_shared_preference() {
    let source = tempfile::tempdir().unwrap();
    let saved = PreferencesStore::new(source.path())
        .save(0, customized())
        .unwrap()
        .preferences;
    let backup = export(source.path());

    let target = tempfile::tempdir().unwrap();
    let store = PreferencesStore::new(target.path());
    let mut local = Preferences::default();
    local.voice_input.asr_token = "synthetic-local-token".into();
    let before = store.save(0, local).unwrap().revision;
    let applied = apply(
        target.path(),
        &backup["settings"],
        Some(backup["document"].as_str().unwrap()),
    );
    assert!(applied["document_error"].is_null(), "{applied}");

    let restored = store.load().unwrap();
    // 账号文档和设置文件在同一次保存里写回，键盘不会读到只恢复了一半的设置。
    assert_eq!(restored.revision, before + 1);
    assert_eq!(
        export_document(&restored.preferences).unwrap(),
        export_document(&saved).unwrap()
    );
    assert_eq!(
        restored.preferences.touch_text_edit_button_order.first(),
        saved.touch_text_edit_button_order.first()
    );
    assert_ne!(
        restored.preferences.touch_text_edit_button_order,
        Preferences::default().touch_text_edit_button_order
    );
    // 本机的凭据不受备份影响。
    assert_eq!(
        restored.preferences.voice_input.asr_token,
        "synthetic-local-token"
    );
}

/// 旧版本导出的包没有设置文件全文：账号文档照旧应用，它不带的偏好保留本机的。
#[test]
fn an_old_backup_without_the_document_still_applies() {
    let source = tempfile::tempdir().unwrap();
    let mut preferences = customized();
    preferences.touch_toolbar.ai = !preferences.touch_toolbar.ai;
    PreferencesStore::new(source.path())
        .save(0, preferences.clone())
        .unwrap();
    let backup = export(source.path());
    let target = tempfile::tempdir().unwrap();
    let applied = apply(target.path(), &backup["settings"], None);
    assert!(applied["document_error"].is_null(), "{applied}");
    let restored = PreferencesStore::new(target.path())
        .load()
        .unwrap()
        .preferences;
    assert_eq!(restored.touch_toolbar.ai, preferences.touch_toolbar.ai);
    assert_eq!(
        restored.touch_text_edit_button_order,
        default_text_edit_button_order()
    );
}

/// 更新的版本写的设置文件读不懂时只跳过它，并把原因告诉宿主。
#[test]
fn a_document_from_a_newer_version_is_skipped_and_reported() {
    let source = tempfile::tempdir().unwrap();
    let mut preferences = customized();
    preferences.touch_toolbar.ai = !preferences.touch_toolbar.ai;
    PreferencesStore::new(source.path())
        .save(0, preferences.clone())
        .unwrap();
    let backup = export(source.path());
    let mut document: Value = serde_json::from_str(backup["document"].as_str().unwrap()).unwrap();
    document["version"] = (VERSION + 1).into();
    let target = tempfile::tempdir().unwrap();
    let applied = apply(
        target.path(),
        &backup["settings"],
        Some(&document.to_string()),
    );
    assert_eq!(applied["document_error"], "settings_document_unsupported");
    let restored = PreferencesStore::new(target.path())
        .load()
        .unwrap()
        .preferences;
    assert_eq!(restored.touch_toolbar.ai, preferences.touch_toolbar.ai);
}
