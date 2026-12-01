// 打开云剪贴板面板的快捷键（#11677）经 C ABI 解码与试写；缓冲区与返回值的所有权在调用处逐一说明。
#![allow(unsafe_code)]

use std::ffi::CStr;

use msime_host_api::{
    msime_client_check_toggle_hotkey, msime_client_string_free, msime_client_toggle_hotkey_chords,
};
use serde_json::{json, Value};

fn decode(request: Value) -> Value {
    let bytes = serde_json::to_vec(&request).unwrap();
    // SAFETY: 缓冲区在调用期间有效；返回字符串只读取一次，随后交回同一接口释放。
    unsafe {
        let raw = msime_client_toggle_hotkey_chords(bytes.as_ptr(), bytes.len());
        assert!(!raw.is_null());
        let response = serde_json::from_slice(CStr::from_ptr(raw).to_bytes());
        msime_client_string_free(raw);
        response.unwrap()
    }
}

fn check(chord: &str, keybindings: Value) -> Value {
    let bytes = serde_json::to_vec(&json!({
        "field": "open_cloud_clipboard", "chord": chord,
        "keybindings": keybindings, "voice_ctrl_f9": true
    }))
    .unwrap();
    // SAFETY: 请求在调用期间有效，返回结果由同一 ABI 释放。
    unsafe {
        let raw = msime_client_check_toggle_hotkey(bytes.as_ptr(), bytes.len());
        assert!(!raw.is_null());
        let result: Value = serde_json::from_slice(CStr::from_ptr(raw).to_bytes()).unwrap();
        msime_client_string_free(raw);
        assert_eq!(result["ok"], true, "{result}");
        result["value"].clone()
    }
}

#[test]
fn cloud_clipboard_chord_is_unbound_by_default_and_decodes_without_touching_others() {
    let default = decode(json!({}));
    assert_eq!(default["ok"], true);
    assert_eq!(default["value"]["cloud_clipboard"], Value::Null);
    let configured = decode(json!({"keybindings": {
        "open_cloud_clipboard": " control + option + keyv "
    }}));
    assert_eq!(
        configured["value"]["cloud_clipboard"],
        json!({"key": "KeyV", "ctrl": true, "alt": true, "shift": false, "meta": false})
    );
    for key in [
        "english_candidates",
        "full_width",
        "punctuation",
        "voice_input",
        "quick_phrase",
        "add_selected_word",
    ] {
        assert_eq!(configured["value"][key], default["value"][key], "{key}");
    }
    for unbound in ["", "  ", "Ctrl+Banana"] {
        let value = decode(json!({"keybindings": {"open_cloud_clipboard": unbound}}));
        assert_eq!(value["value"]["cloud_clipboard"], Value::Null, "{unbound}");
    }
}

#[test]
fn cloud_clipboard_check_normalizes_and_names_the_owner_of_a_conflict() {
    assert_eq!(
        check(" control + option + keyv ", json!({})),
        json!({"ok": true, "chord": "Ctrl+Alt+KeyV"})
    );
    assert_eq!(check("", json!({})), json!({"ok": true, "chord": ""}));
    assert_eq!(
        check("KeyV", json!({})),
        json!({"ok": false, "kind": "invalid"})
    );
    assert_eq!(
        check("Ctrl+Period", json!({})),
        json!({"ok": false, "kind": "conflict", "owner": "toggle_punctuation"})
    );
    assert_eq!(
        check(
            "Ctrl+Alt+KeyV",
            json!({"enter_quick_phrase": "Ctrl+Alt+KeyV"})
        ),
        json!({"ok": false, "kind": "conflict", "owner": "enter_quick_phrase"})
    );
}
