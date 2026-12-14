use msime_client_core::preferences::{Preferences, PreferencesStore};

#[test]
fn alternate_pinyin_layout_is_opt_in_and_independent_from_the_action_row() {
    let directory = tempfile::tempdir().unwrap();
    let store = PreferencesStore::new(directory.path());
    let mut old = store.load().unwrap();
    let document = serde_json::to_value(&old.preferences).unwrap();
    assert!(document.get("touch_pinyin_alternate_hints").is_none());
    let decoded: Preferences = serde_json::from_value(document).unwrap();
    assert!(!decoded.touch_pinyin_alternate_hints);
    old.preferences.touch_pinyin_alternate_hints = true;
    store.save(old.revision, old.preferences).unwrap();
    let mut saved = store.load().unwrap();
    assert!(saved.preferences.touch_pinyin_alternate_hints);
    assert_eq!(
        saved.preferences.touch_twenty_six_key_style,
        decoded.touch_twenty_six_key_style
    );
    assert_eq!(
        saved.preferences.touch_twenty_six_symbol_first,
        decoded.touch_twenty_six_symbol_first
    );
    saved.preferences.touch_pinyin_alternate_hints = false;
    store.save(saved.revision, saved.preferences).unwrap();
    assert!(
        !store
            .load()
            .unwrap()
            .preferences
            .touch_pinyin_alternate_hints
    );
}
