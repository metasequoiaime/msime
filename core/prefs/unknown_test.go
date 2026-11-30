package prefs

import (
	"slices"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// The tests of crates/client-core/src/preferences/tests.rs about the members a newer build wrote: unknown keys anywhere in the document, unknown list elements, and where restore_unknown_fields puts them back.

// unknownTestObjectPaths is object_paths: the key path of every object in value, the root included, depth first in key order.
func unknownTestObjectPaths(value any, path []string, found *[][]string) {
	object, ok := value.(map[string]any)
	if !ok {
		return
	}
	*found = append(*found, slices.Clone(path))
	for _, key := range unknownSortedKeys(object) {
		unknownTestObjectPaths(object[key], append(slices.Clone(path), key), found)
	}
}

// unknownTestAt is at: the member at path, nil when missing.
func unknownTestAt(value any, path []string) any {
	return storeTestMember(value, path...)
}

// unknownTestObjectAt is at_mut used for indexing: the object at path, which the test knows is there.
func unknownTestObjectAt(t *testing.T, value any, path []string) map[string]any {
	t.Helper()
	return storeTestObject(t, value, path...)
}

func TestUnknownSettingsFromANewerBuildAreReadAndKeptThroughASave(t *testing.T) {
	// rust: preferences/tests.rs::settings_from_a_newer_build_are_read_and_kept_through_a_save
	store := NewPreferencesStore(t.TempDir())
	saved := storeTestSave(t, store, 0, DefaultPreferences())
	document := storeTestTree(t, saved)

	// Every object of the default document in turn: a struct takes a new key as unknown; a map keyed by user data (credentials, app exceptions, key tables) takes it as an entry or rejects the value's type, and is skipped. No struct may say unknown field, or it still rejects a newer version's document.
	var objects [][]string
	unknownTestObjectPaths(document["preferences"], nil, &objects)
	var planted [][]string
	for _, object := range objects {
		trial := storeTestParse(t, storeTestCompact(t, document["preferences"]))
		key := append(slices.Clone(object), "from_a_newer_build")
		unknownTestObjectAt(t, trial, object)["from_a_newer_build"] = "kept"
		_, unknown, err := unknownDeserializeKeeping[Preferences](trial, nil)
		if err != nil {
			if strings.Contains(err.Error(), "unknown field") || strings.Contains(err.Error(), "unknown object member") || strings.Contains(err.Error(), "unknown name") {
				t.Errorf("%v: %v", object, err)
			}
			continue
		}
		if slices.ContainsFunc(unknown, func(field preferencesUnknownField) bool { return slices.Equal(field.path, key) }) {
			planted = append(planted, key)
		}
	}
	if len(planted) <= 20 {
		t.Fatalf("only %d planted: %v", len(planted), planted)
	}
	preferences := storeTestObject(t, document, "preferences")
	for index, key := range planted {
		unknownTestObjectAt(t, preferences, key[:len(key)-1])[key[len(key)-1]] = map[string]any{"kept": uint64(index)}
	}
	storeTestWrite(t, store.Path(), storeTestCompact(t, document))

	loaded := storeTestLoad(t, store)
	storeTestSamePreferences(t, loaded.Preferences, saved.Preferences, "loaded")
	changed := loaded.Preferences
	changed.CandidatePageSize = 9
	written := storeTestSave(t, store, loaded.Revision, changed)
	if written.Preferences.CandidatePageSize != 9 {
		t.Errorf("page size %d", written.Preferences.CandidatePageSize)
	}
	onDisk := storeTestParse(t, storeTestRead(t, store.Path()))
	if storeTestMember(onDisk, "preferences", "candidate_page_size") != uint64(9) {
		t.Errorf("page size on disk %v", storeTestMember(onDisk, "preferences", "candidate_page_size"))
	}
	for _, key := range planted {
		storeTestSameTree(t, unknownTestAt(storeTestMember(onDisk, "preferences"), key), unknownTestAt(preferences, key), strings.Join(key, "."))
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), written, "reload")

	// Restoring the defaults puts the whole document back to the defaults, a newer build's keys included.
	restored := storeTestRestoreDefaults(t, store, written.Revision)
	onDisk = storeTestParse(t, storeTestRead(t, store.Path()))
	expected := storeTestTree(t, restored.Preferences)
	// The default text edit order is not written to the file.
	delete(expected, "touch_text_edit_button_order")
	storeTestSameTree(t, storeTestMember(onDisk, "preferences"), expected, "restored")
}

func TestUnknownAnUnknownKeyGoesBackOnlyIntoAWrittenSection(t *testing.T) {
	// rust: preferences/tests.rs::an_unknown_key_goes_back_only_into_a_written_section
	unknown := []preferencesUnknownField{{path: []string{"section", "from_a_newer_build"}, value: true}}
	preferences := map[string]any{}
	unknownRestore(preferences, unknown)
	storeTestSameTree(t, preferences, map[string]any{}, "no section")
	preferences = map[string]any{"section": map[string]any{"from_a_newer_build": false}}
	unknownRestore(preferences, unknown)
	if storeTestMember(preferences, "section", "from_a_newer_build") != false {
		t.Error("this version's key was overwritten")
	}
	preferences = map[string]any{"section": map[string]any{}}
	unknownRestore(preferences, unknown)
	if storeTestMember(preferences, "section", "from_a_newer_build") != true {
		t.Error("the key was not put back")
	}
}

// unknownTestWriteDocument is write_document: the preferences in a pretty revision 5 document.
func unknownTestWriteDocument(t *testing.T, store *PreferencesStore, preferences any) []byte {
	t.Helper()
	data, err := sjson.MarshalPretty(map[string]any{"format_version": uint64(1), "revision": uint64(5), "preferences": preferences})
	if err != nil {
		t.Fatal(err)
	}
	storeTestWrite(t, store.Path(), data)
	return data
}

func TestUnknownNewerListValuesSurviveASave(t *testing.T) {
	// rust: preferences/tests.rs::newer_list_values_survive_a_save
	store := NewPreferencesStore(t.TempDir())
	document := storeTestTree(t, DefaultPreferences())
	document["touch_keyboard_schemes"] = storeTestParse(t, []byte(`{"enabled": ["nine_key", "future_scheme", "thoughtful_reply"], "selected": "future_scheme"}`))
	document["fuzzy_pinyin"] = storeTestParse(t, []byte(`{"enabled": true, "rules": ["z-zh", "future-rule"], "seeded": true}`))
	order := slices.Clone(document["touch_text_edit_button_order"].([]any))
	document["touch_text_edit_button_order"] = slices.Insert(order, 1, any("select_word"))
	data := unknownTestWriteDocument(t, store, document)

	loaded := storeTestLoad(t, store)
	if string(storeTestRead(t, store.Path())) != string(data) {
		t.Error("the file changed on reading")
	}
	schemes := loaded.Preferences.TouchKeyboardSchemes
	if schemes.Enabled != NewTouchKeyboardSchemeSet(TouchSchemeNineKey) {
		t.Errorf("enabled %v", schemes.Enabled.Schemes())
	}
	// A scheme a newer version selected cannot be drawn here and reads as none.
	if schemes.Selected != nil {
		t.Errorf("selected %v", *schemes.Selected)
	}
	if loaded.Preferences.FuzzyPinyin.Rules != FuzzyPinyinRulesOf(FuzzyZZh) {
		t.Errorf("rules %v", loaded.Preferences.FuzzyPinyin.Rules.Rules())
	}
	if !slices.Equal(loaded.Preferences.TouchTextEditButtonOrder, DefaultTextEditButtonOrder()) {
		t.Errorf("order %v", loaded.Preferences.TouchTextEditButtonOrder)
	}

	// Another setting changed and saved: the newer schemes, selection and rules come back, the retired scheme and the unknown action do not.
	changed := loaded.Preferences
	changed.CandidatePageSize = 7
	changed.FuzzyPinyin.Rules |= FuzzyPinyinRulesOf(FuzzyNL)
	saved := storeTestSave(t, store, loaded.Revision, changed)
	written := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "touch_keyboard_schemes"), storeTestParse(t, []byte(`{"enabled": ["nine_key", "future_scheme"], "selected": "future_scheme"}`)), "schemes")
	storeTestSameTree(t, storeTestMember(written, "preferences", "fuzzy_pinyin", "rules"), storeTestParse(t, []byte(`["z-zh", "n-l", "future-rule"]`)), "rules")
	// Without the unknown action the order is the default, which is not written, let alone with select_word.
	if _, present := storeTestObject(t, written, "preferences")["touch_text_edit_button_order"]; present {
		t.Error("the order was written")
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), saved, "reload")

	// This version selecting one of its own schemes wins; the newer scheme stays enabled.
	selected := saved.Preferences
	nineKey := TouchSchemeNineKey
	selected.TouchKeyboardSchemes.Selected = &nineKey
	saved = storeTestSave(t, store, saved.Revision, selected)
	written = storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "touch_keyboard_schemes"), storeTestParse(t, []byte(`{"enabled": ["nine_key", "future_scheme"], "selected": "nine_key"}`)), "own selection")

	// Restoring the defaults clears the newer values with everything else.
	storeTestRestoreDefaults(t, store, saved.Revision)
	if text := string(storeTestRead(t, store.Path())); strings.Contains(text, "future_scheme") || strings.Contains(text, "future-rule") {
		t.Errorf("restored document still holds newer values: %s", text)
	}

	// Only a newer scheme enabled: this version falls back to quanpin 26 keys, and after a save both are there.
	document = storeTestTree(t, DefaultPreferences())
	document["touch_keyboard_schemes"] = storeTestParse(t, []byte(`{"enabled": ["future_scheme"]}`))
	unknownTestWriteDocument(t, store, document)
	loaded = storeTestLoad(t, store)
	if loaded.Preferences.TouchKeyboardSchemes.Enabled != NewTouchKeyboardSchemeSet(TouchSchemeQuanpin) {
		t.Errorf("enabled %v", loaded.Preferences.TouchKeyboardSchemes.Enabled.Schemes())
	}
	changed = loaded.Preferences
	changed.CandidatePageSize = 7
	storeTestSave(t, store, loaded.Revision, changed)
	written = storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "touch_keyboard_schemes", "enabled"), storeTestParse(t, []byte(`["quanpin", "future_scheme"]`)), "fallback")

	// An element that is not a string still makes the document unreadable.
	document = storeTestTree(t, DefaultPreferences())
	storeTestObject(t, document, "fuzzy_pinyin")["rules"] = []any{uint64(7)}
	unknownTestWriteDocument(t, store, document)
	if _, err := store.Load(); err == nil {
		t.Error("a non-string rule loaded")
	}
}

func TestUnknownDevelopDocumentsRoundTripThroughTheTolerantReader(t *testing.T) {
	// rust: preferences/tests.rs::develop_documents_round_trip_through_the_tolerant_reader
	store := NewPreferencesStore(t.TempDir())
	preferences := DefaultPreferences()
	preferences.TouchTextEditButtonOrder = TextEditButtonOrder{TextEditSelectLine, TextEditDelete, TextEditNumberPad, TextEditSpace, TextEditCut, TextEditSelectAll, TextEditPaste, TextEditCopy}
	handwriting := TouchSchemeHandwriting
	preferences.TouchKeyboardSchemes = TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeWubi, TouchSchemeHandwriting), Selected: &handwriting}
	preferences.FuzzyPinyin = FuzzyPinyinPreferences{Enabled: true, Rules: FuzzyPinyinRulesOf(FuzzyNL, FuzzyAnAng), Seeded: true}
	saved := storeTestSave(t, store, 0, preferences)
	data := storeTestRead(t, store.Path())
	loaded := storeTestLoad(t, store)
	storeTestSameSnapshot(t, loaded, saved, "loaded")
	storeTestSamePreferences(t, loaded.Preferences, preferences, "as saved")
	// An unchanged save neither advances the revision nor rewrites the file.
	storeTestSameSnapshot(t, storeTestSave(t, store, saved.Revision, loaded.Preferences), saved, "unchanged save")
	if string(storeTestRead(t, store.Path())) != string(data) {
		t.Error("the file was rewritten")
	}
	// The document's spelling matches the struct member by member: the tolerant reading changed nothing this version wrote.
	var reread PreferencesSnapshot
	if err := sjson.Unmarshal(data, &reread); err != nil {
		t.Fatal(err)
	}
	storeTestSameTree(t, storeTestTree(t, reread), storeTestParse(t, data), "reread")
}

func TestUnknownCollectFollowsSerdeIgnoredPaths(t *testing.T) {
	// What serde_ignored reports through deserialize_keeping_unknown: struct members by key path, values under map keys walked, arrays and Value-read members not, the read forms' own members known.
	document := storeTestTree(t, DefaultPreferences())
	document["from_a_newer_build"] = true
	storeTestObject(t, document, "korean")["future_option"] = []any{uint64(1)}
	document["app_input_mode_rules"] = map[string]any{"com.example.app": "english"}
	storeTestObject(t, document, "touch_keyboard_schemes")["future_member"] = "x"
	storeTestObject(t, document, "navigation")["candidate_arrow_navigation"] = true
	delete(storeTestObject(t, document, "navigation"), "arrows")
	document["usage_reporting_consent"] = map[string]any{"epoch": "x", "future_member": true}
	_, unknown, err := unknownDeserializeKeeping[Preferences](document, nil)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, field := range unknown {
		paths = append(paths, strings.Join(field.path, "."))
	}
	want := []string{"from_a_newer_build", "korean.future_option", "touch_keyboard_schemes.future_member"}
	if !slices.Equal(paths, want) {
		t.Errorf("paths %q, want %q", paths, want)
	}
	// With a prefix, only the paths below it, relative to it.
	snapshot := map[string]any{"format_version": uint64(1), "revision": uint64(1), "preferences": document}
	_, unknown, err = unknownDeserializeKeeping[PreferencesSnapshot](snapshot, []string{"preferences"})
	if err != nil {
		t.Fatal(err)
	}
	if len(unknown) != 3 || !slices.Equal(unknown[1].path, []string{"korean", "future_option"}) {
		t.Errorf("prefixed %v", unknown)
	}
}
