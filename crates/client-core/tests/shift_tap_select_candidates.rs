use msime_client_core::preferences::{KeybindingPreferences, Preferences};
use serde_json::json;

#[test]
fn shift_candidate_selection_uses_an_independent_opt_in() {
    let missing: Preferences = serde_json::from_value(json!({})).unwrap();
    assert!(!missing.keybindings.shift_tap_select_candidates);
    assert!(missing.keybindings.switch_language_shift);
    assert!(!KeybindingPreferences::default().shift_tap_select_candidates);

    let enabled: Preferences = serde_json::from_value(json!({
        "keybindings": {"shift_tap_select_candidates": true, "switch_language_shift": false},
        "second_third_candidate": {"enabled": true, "keys": "semicolon_quote"}
    }))
    .unwrap();
    let written = serde_json::to_value(&enabled).unwrap();
    assert_eq!(written["keybindings"]["shift_tap_select_candidates"], true);
    let read: Preferences = serde_json::from_value(written).unwrap();
    assert!(read.keybindings.shift_tap_select_candidates);
    assert!(!read.keybindings.switch_language_shift);
    assert_eq!(read.second_third_candidate.slot(b'\'';'\''), Some(1));
}
