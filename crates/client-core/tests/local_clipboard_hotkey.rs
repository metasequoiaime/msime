use msime_client_core::preferences::{
    Preferences, ToggleChordOwner, ToggleHotkeyRejection, ToggleHotkeySlot,
};

#[test]
fn local_clipboard_defaults_to_unbound_and_keeps_its_own_slot() {
    let old_document = serde_json::to_value(Preferences::default()).unwrap();
    assert!(old_document["keybindings"]
        .get("open_local_clipboard")
        .is_none());
    let mut preferences: Preferences = serde_json::from_value(old_document).unwrap();
    assert!(preferences.keybindings.local_clipboard_chord().is_none());

    preferences.keybindings.open_cloud_clipboard = "Ctrl+Alt+KeyV".into();
    let local = ToggleHotkeySlot::LocalClipboard;
    assert_eq!(
        preferences
            .keybindings
            .check_toggle_hotkey(local, " alt + ctrl + keyb ", true)
            .unwrap(),
        "Ctrl+Alt+KeyB"
    );
    assert!(matches!(
        preferences
            .keybindings
            .check_toggle_hotkey(local, "Ctrl+Alt+KeyV", true),
        Err(ToggleHotkeyRejection::Conflict {
            owner: ToggleChordOwner::CloudClipboard,
            ..
        })
    ));
    assert!(preferences
        .keybindings
        .check_toggle_hotkey(local, "Shift+KeyB", true)
        .is_err());

    preferences.keybindings.open_local_clipboard = "Ctrl+Alt+KeyB".into();
    preferences.validate().unwrap();
    assert!(matches!(
        preferences.keybindings.check_toggle_hotkey(
            ToggleHotkeySlot::CloudClipboard,
            "Ctrl+Alt+KeyB",
            true
        ),
        Err(ToggleHotkeyRejection::Conflict {
            owner: ToggleChordOwner::LocalClipboard,
            ..
        })
    ));
    let saved = serde_json::to_value(&preferences).unwrap();
    assert_eq!(
        saved["keybindings"]["open_local_clipboard"],
        "Ctrl+Alt+KeyB"
    );

    preferences.keybindings.open_local_clipboard.clear();
    assert!(serde_json::to_value(preferences).unwrap()["keybindings"]
        .get("open_local_clipboard")
        .is_none());
}
