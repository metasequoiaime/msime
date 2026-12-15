//! 内置剪贴板 `/` 指令（`/jtb`、`/clip`）经 `host-api` C ABI 的端到端测试：
//! - 开启 `clipboard_history` 时，`/jtb` 与 `/clip` 按置顶优先、最新优先列出单行截断预览，注释为 `"剪贴板"`；
//! - `/jtb<kw>` 对完整条目文本（含超过 48 UTF-16 截断处之后的文本）做 ASCII 大小写不敏感子串筛选；
//! - 选中条目提交完整的多行/超长原文，且在全角输出与繁体中文输出开启时仍保留原文；
//! - 隐私门控（未确认字段、`TRAIT_SECURE`、`TRAIT_PRIVATE`、`TRAIT_ELEVATED`、`private_session`、
//!   `SessionUse::Preview`）及偏好开关关闭、历史为空、无命中时仅保留兜底行 `/jtb...`；
//! - 关闭脚本插件开关时内置剪贴板 `/` 指令仍可用；
//! - 展示剪贴板行时 `msime_client_translation_query` 返回 `null`；
//! - 显式 `clipboard_history_path` 优先于 `preferences_directory/clipboard_history.json`。

use super::*;
use crate::lifecycle::{TRAIT_ELEVATED, TRAIT_KNOWN, TRAIT_PRIVATE, TRAIT_SECURE};
#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
use crate::scripts::TEST_SWITCH;
use msime_client_core::clipboard::ClipboardHistoryStore;
use msime_client_core::preferences::PreferencesSnapshot;

fn clipboard_preferences() -> Preferences {
    let mut preferences = chinese_preferences();
    preferences.local_modes.command = true;
    preferences.clipboard_history = true;
    preferences.clipboard_history_limit = 50;
    preferences
}

fn seed_history(path: &std::path::Path) -> (String, String, String) {
    let mut store = ClipboardHistoryStore::open(path);
    let long_mixed = format!(
        "{} MixedCaseTailMarker",
        "p".repeat(msime_engine::CLIPBOARD_PREVIEW_MAX_UTF16 + 4)
    );
    let multiline = "简体中文第一行\n  ASCII second-line\ttext".to_owned();
    let pinned = "synthetic-pinned-oldest".to_owned();

    // 先推入将要置顶的最老一条，再推多行、最后推超长混合大小写；置顶条仍排第一，其余按最新优先。
    assert!(store.push(pinned.clone()).unwrap());
    assert!(store.push(multiline.clone()).unwrap());
    assert!(store.push(long_mixed.clone()).unwrap());
    assert!(store.set_pinned(&pinned, true).unwrap());
    (pinned, long_mixed, multiline)
}

fn texts_of(view: &Value) -> Vec<&str> {
    view["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .map(|row| row["text"].as_str().unwrap())
        .collect()
}

fn sources_of(view: &Value) -> Vec<u64> {
    view["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .map(|row| row["source"].as_u64().unwrap())
        .collect()
}

/// 置顶与最新排序、ASCII 大小写不敏感筛选（包括 48 UTF-16 截断之后的部分）、
/// 全角/繁体下保留完整原文、以及关闭脚本总开关仍正常提供候选。
#[test]
fn host_clipboard_commands_order_filter_and_preserve_original_text() {
    #[cfg(any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    ))]
    TEST_SWITCH.with(|switch| switch.set(Some(false)));
    let root = tempfile::tempdir().unwrap();
    let (pinned, long_mixed, multiline) = seed_history(&root.path().join("clipboard_history.json"));

    let mut preferences = clipboard_preferences();
    preferences.traditional_chinese_output = true;
    preferences.candidate_translations = true;
    preferences.candidate_english_gloss = true;
    let handle = pinyin_fixture_host(
        root.path(),
        preferences.clone(),
        json!({ "preferences_directory": root.path() }),
    );
    assert_eq!(read(msime_client_focus(handle, true))["ok"], true);
    read(msime_client_set_character_width(handle, true));

    // `/jtb` 列出：置顶最前，其后最新优先；列表显示单行截断预览，注释为 `"剪贴板"`，来源为 14。
    let view = type_letters(handle, b"/jtb");
    let expected_long_preview = msime_engine::format_clipboard_preview(&long_mixed).unwrap();
    let expected_multiline_preview = msime_engine::format_clipboard_preview(&multiline).unwrap();
    assert_eq!(
        texts_of(&view),
        [
            pinned.as_str(),
            expected_long_preview.as_str(),
            expected_multiline_preview.as_str(),
        ]
    );
    assert_eq!(sources_of(&view), [14, 14, 14]);
    for row in view["candidates"].as_array().unwrap() {
        assert_eq!(row["annotation"], "剪贴板");
    }
    // 展示剪贴板行时整页不请求翻译和释义。
    assert!(read(msime_client_translation_query(handle))["value"].is_null());

    // 在 `/jtb` 后打小写关键字，匹配到超过 48 UTF-16 截断位置之后的 `MixedCaseTailMarker`。
    let filtered = type_letters(handle, b"tailmarker");
    assert_eq!(texts_of(&filtered), [expected_long_preview.as_str()]);

    // 上屏提交的是完整未截断原文。
    let committed = read(msime_client_command(handle, 1));
    assert_eq!(committed["value"]["commit"], long_mixed);
    assert_eq!(
        committed["value"]["commit_context"]["local_mode"],
        "command"
    );
    assert_eq!(
        committed["value"]["commit_context"]["typing_statistics"],
        false
    );
    assert_eq!(
        committed["value"]["commit_context"]["script_conversion"],
        false
    );

    // `/clip` 同样生效；选多行简体+英文条目时，即便全角与繁体同时开启也原样上屏。
    let clip_view = type_letters(handle, b"/clipascii");
    assert_eq!(texts_of(&clip_view), [expected_multiline_preview.as_str()]);
    let multiline_committed = read(msime_client_command(handle, 1));
    assert_eq!(multiline_committed["value"]["commit"], multiline);

    // 运行时通过 `msime_client_update_preferences` 关掉 `clipboard_history` 后，立刻只留兜底行。
    let mut disabled = preferences;
    disabled.clipboard_history = false;
    let snapshot = PreferencesSnapshot {
        format_version: 1,
        revision: 1,
        preferences: disabled,
    };
    let bytes = serde_json::to_vec(&snapshot).unwrap();
    let updated =
        read(unsafe { msime_client_update_preferences(handle, bytes.as_ptr(), bytes.len()) });
    assert_eq!(updated["ok"], true, "{updated}");
    let after_disable = type_letters(handle, b"/jtb");
    assert_eq!(texts_of(&after_disable), ["/jtb"]);

    read(msime_client_destroy(handle));
}

/// 隐私门控与边界：未确认字段、`TRAIT_SECURE`、`TRAIT_PRIVATE`、`TRAIT_ELEVATED`、`private_session`、
/// `SessionUse::Preview`、偏好关闭、历史为空及无命中关键字，一律不放出剪贴板历史，只留兜底行。
#[test]
fn host_clipboard_commands_respect_all_privacy_gates_and_empty_states() {
    let root = tempfile::tempdir().unwrap();
    let (pinned, _, _) = seed_history(&root.path().join("clipboard_history.json"));
    let preferences = clipboard_preferences();
    let handle = pinyin_fixture_host(
        root.path(),
        preferences.clone(),
        json!({ "preferences_directory": root.path() }),
    );

    // 挂上 lifecycle：未收到 `TRAIT_KNOWN` 普通字段确认前，聚焦即查询 `/jtb` 只得兜底行。
    msime_client_set_lifecycle(handle, 0);
    assert_eq!(read(msime_client_focus(handle, true))["ok"], true);
    let unconfirmed = type_letters(handle, b"/jtb");
    assert_eq!(texts_of(&unconfirmed), ["/jtb"]);
    read(msime_client_command(handle, 3));

    // 只按了一个键但还没报过普通字段属性（`ordinary_field == false`）同样不放行。
    msime_client_key(handle, 0);
    let still_unconfirmed = type_letters(handle, b"/jtb");
    assert_eq!(texts_of(&still_unconfirmed), ["/jtb"]);
    read(msime_client_command(handle, 3));

    // 报了密码 / 隐私 / 提权字段，一律拦截。
    for restricted in [
        TRAIT_KNOWN | TRAIT_SECURE,
        TRAIT_KNOWN | TRAIT_PRIVATE,
        TRAIT_KNOWN | TRAIT_ELEVATED,
    ] {
        msime_client_set_field_traits(handle, restricted);
        let view = type_letters(handle, b"/jtb");
        assert_eq!(texts_of(&view), ["/jtb"], "traits={restricted:#x}");
        read(msime_client_command(handle, 3));
    }

    // 报普通字段属性 `TRAIT_KNOWN` 后放行。
    msime_client_set_field_traits(handle, TRAIT_KNOWN);
    let ordinary = type_letters(handle, b"/jtb");
    assert_eq!(ordinary["candidates"][0]["text"], pinned);
    read(msime_client_command(handle, 3));

    // 无命中筛选关键字时退回兜底行。
    let unmatched = type_letters(handle, b"/jtbnosuchkeyword");
    assert_eq!(texts_of(&unmatched), ["/jtbnosuchkeyword"]);
    read(msime_client_command(handle, 3));

    // `msime_client_set_private_session(true)` 打开隐私会话时拦截，关闭后恢复。
    assert_eq!(
        read(msime_client_set_private_session(handle, true))["ok"],
        true
    );
    let private_view = type_letters(handle, b"/jtb");
    assert_eq!(texts_of(&private_view), ["/jtb"]);
    read(msime_client_command(handle, 3));
    assert_eq!(
        read(msime_client_set_private_session(handle, false))["ok"],
        true
    );
    let restored = type_letters(handle, b"/jtb");
    assert_eq!(restored["candidates"][0]["text"], pinned);
    read(msime_client_command(handle, 3));

    // 失焦再聚焦、不重新报告 traits 时回到未确认状态，重新拦住。
    assert_eq!(read(msime_client_focus(handle, false))["ok"], true);
    assert_eq!(read(msime_client_focus(handle, true))["ok"], true);
    let refocused = type_letters(handle, b"/jtb");
    assert_eq!(texts_of(&refocused), ["/jtb"]);
    read(msime_client_destroy(handle));

    // `SessionUse::Preview` 只读预览会话一律不露出剪贴板历史。
    let preview_root = tempfile::tempdir().unwrap();
    seed_history(&preview_root.path().join("clipboard_history.json"));
    let path = |name: &str| {
        let directory = preview_root.path().join(name);
        std::fs::create_dir_all(&directory).unwrap();
        directory
    };
    let resources = path("resources");
    bundle_wubi_table(&resources);
    let preview_doc = serde_json::to_vec(&json!({
        "api_version": 1,
        "resources": resources,
        "user_data": path("user"),
        "cache": path("cache"),
        "dictionaries": path("dictionaries"),
        "preferences_directory": preview_root.path(),
        "preferences": preferences,
    }))
    .unwrap();
    let preview_handle =
        ffi::session::create_session(&preview_doc, ffi::session::SessionUse::Preview).unwrap()
            ["session"]
            .as_u64()
            .unwrap();
    assert_eq!(read(msime_client_focus(preview_handle, true))["ok"], true);
    let preview_view = type_letters(preview_handle, b"/jtb");
    assert_eq!(texts_of(&preview_view), ["/jtb"]);
    read(msime_client_destroy(preview_handle));

    // 关闭开关建会话以及历史为空时，都只留兜底行。
    let disabled_root = tempfile::tempdir().unwrap();
    seed_history(&disabled_root.path().join("clipboard_history.json"));
    let mut disabled = clipboard_preferences();
    disabled.clipboard_history = false;
    let disabled_handle = pinyin_fixture_host(
        disabled_root.path(),
        disabled,
        json!({ "preferences_directory": disabled_root.path() }),
    );
    assert_eq!(read(msime_client_focus(disabled_handle, true))["ok"], true);
    assert_eq!(texts_of(&type_letters(disabled_handle, b"/jtb")), ["/jtb"]);
    read(msime_client_destroy(disabled_handle));

    let empty_root = tempfile::tempdir().unwrap();
    let empty_handle = pinyin_fixture_host(
        empty_root.path(),
        clipboard_preferences(),
        json!({ "preferences_directory": empty_root.path() }),
    );
    assert_eq!(read(msime_client_focus(empty_handle, true))["ok"], true);
    assert_eq!(texts_of(&type_letters(empty_handle, b"/jtb")), ["/jtb"]);
    read(msime_client_destroy(empty_handle));
}

/// 显式配置了 `clipboard_history_path` 时优先读取该路径，而不读 `preferences_directory/clipboard_history.json`。
#[test]
fn host_clipboard_commands_prefer_explicit_clipboard_history_path() {
    let root = tempfile::tempdir().unwrap();
    let default_path = root.path().join("clipboard_history.json");
    let explicit_path = root.path().join("custom_clipboard.json");

    let mut default_store = ClipboardHistoryStore::open(&default_path);
    assert!(default_store
        .push("from-default-state-root".to_owned())
        .unwrap());
    let mut explicit_store = ClipboardHistoryStore::open(&explicit_path);
    assert!(explicit_store
        .push("from-explicit-path".to_owned())
        .unwrap());

    let handle = pinyin_fixture_host(
        root.path(),
        clipboard_preferences(),
        json!({
            "preferences_directory": root.path(),
            "clipboard_history_path": explicit_path,
        }),
    );
    assert_eq!(read(msime_client_focus(handle, true))["ok"], true);
    let view = type_letters(handle, b"/jtb");
    assert_eq!(texts_of(&view), ["from-explicit-path"]);
    read(msime_client_destroy(handle));
}
