use msime_client_core::preferences::{Preferences, PreferencesError, PreferencesStore};

#[test]
fn english_swipe_symbols_preserve_missing_empty_and_custom_hints() {
    let document = serde_json::to_value(Preferences::default()).unwrap();
    assert!(document.get("touch_english_swipe_symbols").is_none());
    let old: Preferences = serde_json::from_value(document).unwrap();
    assert!(old.touch_english_swipe_symbols.is_empty());

    let directory = tempfile::tempdir().unwrap();
    let store = PreferencesStore::new(directory.path());
    let mut snapshot = store.load().unwrap();
    let symbols = &mut snapshot.preferences.touch_english_swipe_symbols;
    symbols.insert("a".into(), "'".into());
    symbols.insert("q".into(), String::new());
    symbols.insert("x".into(), "💡".into());
    store.save(snapshot.revision, snapshot.preferences).unwrap();
    let mut loaded = store.load().unwrap();
    let symbols = &mut loaded.preferences.touch_english_swipe_symbols;
    assert_eq!(symbols["a"], "'");
    assert_eq!(symbols["q"], "");
    assert_eq!(symbols["x"], "💡");
    assert!(!symbols.contains_key("c"));
    symbols.clear();
    store.save(loaded.revision, loaded.preferences).unwrap();
    let reset = serde_json::to_value(store.load().unwrap().preferences).unwrap();
    assert!(reset.get("touch_english_swipe_symbols").is_none());
}

#[test]
fn english_swipe_symbols_reject_invalid_keys_and_ambiguous_values() {
    for (key, value) in [
        ("", "-"),
        ("A", "-"),
        ("ab", "-"),
        ("1", "-"),
        ("é", "-"),
        ("o", "⮕"),
        ("a", " "),
        ("a", "\n"),
        ("a", "ab"),
    ] {
        let mut preferences = Preferences::default();
        preferences
            .touch_english_swipe_symbols
            .insert(key.into(), value.into());
        assert!(matches!(
            preferences.validate(),
            Err(PreferencesError::InvalidEnglishSwipeSymbols)
        ));
    }
}
