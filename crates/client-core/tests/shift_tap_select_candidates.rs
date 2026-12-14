use msime_client_core::preferences::{KeybindingPreferences, Preferences};
use serde_json::json;

#[test]
fn shift_candidate_selection_uses_an_independent_opt_in() {
    let missing: KeybindingPreferences = serde_json::from_value(json!({})).unwrap();
    assert!(!missing.shift_tap_select_candidates);
    assert!(missing.switch_language_shift);
    assert!(!KeybindingPreferences::default().shift_tap_select_candidates);

    let mut document = serde_json::to_value(Preferences::default()).unwrap();
    document["keybindings"] =
        json!({"shift_tap_select_candidates": true, "switch_language_shift": false});
    document["second_third_candidate"] = json!({"enabled": true, "keys": "semicolon_quote"});
    let enabled: Preferences = serde_json::from_value(document).unwrap();
    let written = serde_json::to_value(&enabled).unwrap();
    assert_eq!(written["keybindings"]["shift_tap_select_candidates"], true);
    let read: Preferences = serde_json::from_value(written).unwrap();
    assert!(read.keybindings.shift_tap_select_candidates);
    assert!(!read.keybindings.switch_language_shift);
    assert_eq!(read.second_third_candidate.slot(b'\'';'\''), Some(1));
}
