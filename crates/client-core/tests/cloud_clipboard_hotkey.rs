// 打开云剪贴板面板的快捷键（#11677）：缺省不绑定、能改、与已有快捷键冲突时拒绝保存。只用合成偏好。
use msime_client_core::preferences::{
    Preferences, PreferencesStore, ToggleChordOwner, ToggleHotkeyRejection, ToggleHotkeySlot,
};

#[test]
fn cloud_clipboard_hotkey_is_unbound_by_default_and_round_trips_normalized() {
    let defaults = Preferences::default();
    assert!(defaults.keybindings.open_cloud_clipboard.is_empty());
    assert!(defaults.keybindings.cloud_clipboard_chord().is_none());
    let value = serde_json::to_value(&defaults).unwrap();
    assert!(value["keybindings"].get("open_cloud_clipboard").is_none());
    assert_eq!(
        serde_json::from_value::<Preferences>(value).unwrap(),
        defaults
    );

    let root = tempfile::tempdir().unwrap();
    let store = PreferencesStore::new(root.path());
    let snapshot = store.load().unwrap();
    let mut prefs = snapshot.preferences;
    prefs.keybindings.open_cloud_clipboard = " option + control + keyv ".into();
    store.save(snapshot.revision, prefs).unwrap();
    let saved = store.load().unwrap();
    assert_eq!(
        saved.preferences.keybindings.open_cloud_clipboard,
        "Ctrl+Alt+KeyV"
    );
    // 其余快捷键保持出厂值。
    assert_eq!(
        saved.preferences.keybindings.toggle_punctuation,
        defaults.keybindings.toggle_punctuation
    );
    assert!(saved.preferences.keybindings.enter_quick_phrase.is_empty());

    let mut prefs = saved.preferences;
    prefs.keybindings.open_cloud_clipboard.clear();
    store.save(saved.revision, prefs).unwrap();
    assert!(store
        .load()
        .unwrap()
        .preferences
        .keybindings
        .open_cloud_clipboard
        .is_empty());
}

#[test]
fn cloud_clipboard_hotkey_rejects_typing_keys() {
    let mut prefs = Preferences::default();
    for invalid in ["KeyV", "Shift+KeyV", "Ctrl+Unknown"] {
        assert!(matches!(
            prefs
                .keybindings
                .check_toggle_hotkey(ToggleHotkeySlot::CloudClipboard, invalid, true),
            Err(ToggleHotkeyRejection::Invalid(_))
        ));
        prefs.keybindings.open_cloud_clipboard = invalid.into();
        assert!(prefs.validate().is_err(), "{invalid}");
    }
    for valid in ["Ctrl+Alt+KeyV", "Meta+Shift+KeyV", "Alt+F7"] {
        assert!(prefs
            .keybindings
            .check_toggle_hotkey(ToggleHotkeySlot::CloudClipboard, valid, true)
            .is_ok());
        prefs.keybindings.open_cloud_clipboard = valid.into();
        assert!(prefs.validate().is_ok(), "{valid}");
    }
}

#[test]
fn cloud_clipboard_hotkey_conflicts_are_refused_in_both_directions() {
    let mut prefs = Preferences::default();
    // 已有的切换热键和随开关占用的组合键都不能绑。
    for (taken, owner) in [
        ("Ctrl+Period", ToggleChordOwner::Punctuation),
        (
            "Ctrl+Shift+KeyF",
            ToggleChordOwner::ToggleCharacterSetCtrlShiftF,
        ),
        ("Ctrl+Alt+Shift+KeyC", ToggleChordOwner::MacosMaintenance),
    ] {
        assert!(matches!(
            prefs.keybindings.check_toggle_hotkey(
                ToggleHotkeySlot::CloudClipboard,
                taken,
                true
            ),
            Err(ToggleHotkeyRejection::Conflict { owner: found, .. }) if found == owner
        ));
        prefs.keybindings.open_cloud_clipboard = taken.into();
        assert!(prefs.validate().is_err(), "{taken}");
    }
    // 开关关掉后组合键还给了应用，可以绑。
    prefs.keybindings.toggle_character_set_ctrl_shift_f = false;
    prefs.keybindings.open_cloud_clipboard = "Ctrl+Shift+KeyF".into();
    assert!(prefs.validate().is_ok());

    // 绑好以后，别的快捷键不能再用同一个组合键。
    prefs.keybindings.open_cloud_clipboard = "Ctrl+Alt+KeyV".into();
    for slot in [
        ToggleHotkeySlot::VoiceInput,
        ToggleHotkeySlot::QuickPhrase,
        ToggleHotkeySlot::Punctuation,
        ToggleHotkeySlot::AddSelectedWord,
    ] {
        assert!(matches!(
            prefs
                .keybindings
                .check_toggle_hotkey(slot, "Ctrl+Alt+KeyV", true),
            Err(ToggleHotkeyRejection::Conflict {
                owner: ToggleChordOwner::CloudClipboard,
                ..
            })
        ));
    }
    prefs.keybindings.enter_quick_phrase = "Ctrl+Alt+KeyV".into();
    assert!(prefs.validate().is_err());
    // 自己换成同一个值不算冲突。
    prefs.keybindings.enter_quick_phrase.clear();
    assert_eq!(
        prefs.keybindings.check_toggle_hotkey(
            ToggleHotkeySlot::CloudClipboard,
            "control+option+keyv",
            true
        ),
        Ok("Ctrl+Alt+KeyV".to_string())
    );
    assert_eq!(
        ToggleChordOwner::CloudClipboard.id(),
        "open_cloud_clipboard"
    );
}

#[test]
fn recording_refuses_candidate_deletion_and_editing_chords_for_every_slot() {
    let prefs = Preferences::default();
    let slots = [
        ToggleHotkeySlot::EnglishCandidates,
        ToggleHotkeySlot::FullWidth,
        ToggleHotkeySlot::Punctuation,
        ToggleHotkeySlot::VoiceInput,
        ToggleHotkeySlot::QuickPhrase,
        ToggleHotkeySlot::AddSelectedWord,
        ToggleHotkeySlot::CloudClipboard,
    ];
    let mut reserved = Vec::new();
    // macOS 候选窗口的 Control+Option+Shift+1…8 删除候选。
    for digit in 1..=8 {
        reserved.push((
            format!("ctrl+option+shift+digit{digit}"),
            ToggleChordOwner::MacosCandidateDeletion,
        ));
    }
    // 复制、粘贴、剪切、撤销、全选：Windows / Linux 的 Ctrl 和 macOS 的 Command 两种写法。
    for modifier in ["Ctrl", "Cmd"] {
        for letter in ["C", "V", "X", "Z", "A"] {
            reserved.push((
                format!("{modifier}+Key{letter}"),
                ToggleChordOwner::EditingShortcut,
            ));
        }
    }
    for slot in slots {
        for (text, owner) in &reserved {
            assert!(
                matches!(
                    prefs.keybindings.check_toggle_hotkey(slot, text, true),
                    Err(ToggleHotkeyRejection::Conflict { owner: found, .. }) if found == *owner
                ),
                "{slot:?} {text}"
            );
        }
        // 只拒绝这几个确切的组合：多一个修饰键或换一个数字照常可绑。
        for allowed in ["Ctrl+Shift+KeyV", "Ctrl+Alt+Shift+Digit9", "Meta+Alt+KeyC"] {
            assert!(
                prefs
                    .keybindings
                    .check_toggle_hotkey(slot, allowed, true)
                    .is_ok(),
                "{slot:?} {allowed}"
            );
        }
    }
    assert_eq!(
        ToggleChordOwner::MacosCandidateDeletion.id(),
        "macos_candidate_deletion"
    );
    assert_eq!(ToggleChordOwner::EditingShortcut.id(), "editing_shortcut");
}

#[test]
fn reading_a_document_refuses_reserved_chords_only_for_the_unreleased_fields() {
    // 选中文字造词和云剪贴板两个新字段没有旧文档，读文档时同样拒绝；手改文件是 Linux 上唯一的设置方式。
    for text in ["Ctrl+KeyV", "Meta+KeyZ", "Ctrl+Alt+Shift+Digit1"] {
        let mut prefs = Preferences::default();
        prefs.keybindings.open_cloud_clipboard = text.into();
        assert!(prefs.validate().is_err(), "{text}");
        let mut prefs = Preferences::default();
        prefs.keybindings.add_selected_word = text.into();
        assert!(prefs.validate().is_err(), "{text}");
    }
    // 已发布的字段里存过这类绑定的旧文档仍能读出来，只在录新键时拦。
    let mut prefs = Preferences::default();
    prefs.keybindings.enter_quick_phrase = "Ctrl+Alt+Shift+Digit1".into();
    prefs.keybindings.toggle_punctuation = "Ctrl+KeyZ".into();
    assert!(prefs.validate().is_ok());
}
