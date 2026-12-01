use msime_client_core::preferences::{
    Preferences, PreferencesStore, ToggleChordOwner, ToggleHotkeyRejection, ToggleHotkeySlot,
};

#[test]
fn add_selected_word_hotkey_is_unbound_by_default_and_saved_normalized() {
    let defaults = Preferences::default();
    assert!(defaults.keybindings.add_selected_word.is_empty());
    assert!(defaults.keybindings.add_selected_word_chord().is_none());
    let value = serde_json::to_value(&defaults).unwrap();
    assert!(value["keybindings"].get("add_selected_word").is_none());
    assert_eq!(
        serde_json::from_value::<Preferences>(value).unwrap(),
        defaults
    );

    let root = tempfile::tempdir().unwrap();
    let store = PreferencesStore::new(root.path());
    let snapshot = store.load().unwrap();
    let mut prefs = snapshot.preferences;
    prefs.keybindings.add_selected_word = " control + alt + keyw ".into();
    store.save(snapshot.revision, prefs).unwrap();
    let saved = store.load().unwrap();
    assert_eq!(
        saved.preferences.keybindings.add_selected_word,
        "Ctrl+Alt+KeyW"
    );
    assert!(saved
        .preferences
        .keybindings
        .add_selected_word_chord()
        .is_some());
    let mut prefs = saved.preferences;
    prefs.keybindings.add_selected_word.clear();
    store.save(saved.revision, prefs).unwrap();
    assert!(store
        .load()
        .unwrap()
        .preferences
        .keybindings
        .add_selected_word
        .is_empty());
}

#[test]
fn add_selected_word_hotkey_needs_a_shortcut_modifier_and_no_conflict() {
    let mut prefs = Preferences::default();
    // 没有组字时也会按下它，不带 Ctrl、Alt 或 Meta 的写法会吃掉普通打字。
    for invalid in ["KeyW", "Shift+KeyW", "Ctrl+Unknown"] {
        assert!(matches!(
            prefs
                .keybindings
                .check_toggle_hotkey(ToggleHotkeySlot::AddSelectedWord, invalid, true),
            Err(ToggleHotkeyRejection::Invalid(_))
        ));
        prefs.keybindings.add_selected_word = invalid.into();
        assert!(prefs.validate().is_err());
    }
    // 出厂的切换键和随开关占用的组合键都不能绑。
    for (taken, owner) in [
        ("Ctrl+Period", ToggleChordOwner::Punctuation),
        ("Ctrl+Shift+KeyE", ToggleChordOwner::EnglishCandidates),
        (
            "Ctrl+Shift+KeyF",
            ToggleChordOwner::ToggleCharacterSetCtrlShiftF,
        ),
    ] {
        assert_eq!(
            Preferences::default()
                .keybindings
                .check_toggle_hotkey(ToggleHotkeySlot::AddSelectedWord, taken, true)
                .map_err(|rejection| match rejection {
                    ToggleHotkeyRejection::Conflict { owner, .. } => Some(owner),
                    ToggleHotkeyRejection::Invalid(_) => None,
                }),
            Err(Some(owner)),
            "{taken}"
        );
    }
    prefs.keybindings.add_selected_word = "Ctrl+Alt+KeyW".into();
    assert!(prefs.validate().is_ok());
    assert!(matches!(
        prefs
            .keybindings
            .check_toggle_hotkey(ToggleHotkeySlot::VoiceInput, "Ctrl+Alt+KeyW", true),
        Err(ToggleHotkeyRejection::Conflict {
            owner: ToggleChordOwner::AddSelectedWord,
            ..
        })
    ));
    prefs.keybindings.enter_quick_phrase = "Ctrl+Alt+KeyW".into();
    assert!(prefs.validate().is_err());
    assert_eq!(ToggleChordOwner::AddSelectedWord.id(), "add_selected_word");
}
