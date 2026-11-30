package prefs

import (
	"errors"
	"io/fs"

	"msime/core/base/sjson"
)

// MigrateAndroidKeyLayout is PreferencesStore::migrate_android_key_layout (crates/client-core/src/preferences.rs:4825-4934): the Android host's old local switches moved into the shared preferences. It is a locked write, not a read migration: under the exclusive lock the revision is checked against expectedRevision (Conflict otherwise, nothing written) and the decision is made on the document's raw members, so a style a newer version wrote is not overwritten with the default the lenient read gave, and a newer value is written back as it was.
//
//   - longSpace turns the 26-key bottom row into long_space only while the document has no touch_twenty_six_key_style or has "standard".
//   - numberRow turns touch_number_row on only while the document has no such member or has false.
//   - nineKeySymbols and nineKeyDigitSymbols are the user's own tables from the old local keys platform.android.nine_key_symbols and platform.android.nine_key_digit_symbols: the host passes a table only when the old value parses and differs from Android's factory table, and an empty one otherwise (nothing to move). A table is written, normalized (NormalizeNineKeySidebarSymbols), only while the document has no member for it or an empty array; a non-empty array there (another device's or a newer version's, even one this version reads as empty) is not replaced with the local value.
//   - nineKeySwipeDigits is the strictly parsed old local setting platform.android.nine_key_swipe, TouchNineKeySwipeOff when there is none or it is not known: up or down is written only while the shared member is missing or "off"; another device's direction and a newer version's value stay.
//
// Only this migration puts back a style or swipe value the lenient read did not know (as an unknown member restored on the save); a settings page choosing a new style follows the normal save rules. Otherwise the result is saved as Save saves it, so an unchanged result keeps the revision and the file.
//
// Persisted state: inventory entry preferences, <state_root>/preferences.json read and written through saveLocked under the exclusive lock of <state_root>/preferences.lock.
func (s *PreferencesStore) MigrateAndroidKeyLayout(expectedRevision uint64, longSpace, numberRow bool, nineKeySymbols, nineKeyDigitSymbols []string, nineKeySwipeDigits TouchNineKeySwipeDigits) (PreferencesSnapshot, error) {
	guard, err := s.lock()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	defer guard.Release()
	current, unknown, err := s.readLockedKeepingUnknown()
	if err != nil {
		return PreferencesSnapshot{}, err
	}
	if current.Revision != expectedRevision {
		return PreferencesSnapshot{}, &PreferencesError{Kind: PreferencesConflict}
	}
	var document any = map[string]any{}
	data, err := s.file.ReadExisting()
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return PreferencesSnapshot{}, storeIOError(err)
	default:
		if err := sjson.Unmarshal(data, &document); err != nil {
			return PreferencesSnapshot{}, storeJSONError(err)
		}
	}
	member := func(key string) (any, bool) { return unknownLookup(document, "preferences", key) }
	// isString is value.as_str() == Some(want) on a member; a missing member passes the absent check of each rule separately.
	isString := func(value any, want string) bool {
		text, ok := value.(string)
		return ok && text == want
	}
	preferences := current.Preferences
	style, stylePresent := member("touch_twenty_six_key_style")
	if longSpace && (!stylePresent || isString(style, "standard")) {
		preferences.TouchTwentySixKeyStyle = TouchTwentySixKeyLongSpace
	}
	if row, present := member("touch_number_row"); numberRow && (!present || row == false) {
		preferences.TouchNumberRow = true
	}
	for _, table := range []struct {
		key    string
		legacy []string
		field  *[]string
	}{
		{"touch_nine_key_sidebar_symbols", nineKeySymbols, &preferences.TouchNineKeySidebarSymbols},
		{"touch_nine_key_digit_sidebar_symbols", nineKeyDigitSymbols, &preferences.TouchNineKeyDigitSidebarSymbols},
	} {
		value, present := member(table.key)
		elements, isArray := value.([]any)
		if !present || (isArray && len(elements) == 0) {
			*table.field = NormalizeNineKeySidebarSymbols(table.legacy)
		}
	}
	swipe, swipePresent := member("touch_nine_key_swipe_digits")
	if nineKeySwipeDigits != TouchNineKeySwipeOff && (!swipePresent || isString(swipe, "off")) {
		preferences.TouchNineKeySwipeDigits = nineKeySwipeDigits
	}
	// A string a member holds that its enum does not parse; a missing member or another type reads as known (the twenty-six-key style through its "standard" fallback).
	unknownString := func(key string, parses func(string) bool) bool {
		value, _ := member(key)
		text, ok := value.(string)
		return ok && !parses(text)
	}
	for _, check := range []struct {
		key     string
		unknown bool
	}{
		{"touch_twenty_six_key_style", unknownString("touch_twenty_six_key_style", func(text string) bool { _, ok := ParseTouchTwentySixKeyStyle(text); return ok })},
		{"touch_fourteen_key_style", unknownString("touch_fourteen_key_style", func(text string) bool { _, ok := ParseTouchFourteenKeyStyle(text); return ok })},
		{"touch_nine_key_style", unknownString("touch_nine_key_style", func(text string) bool { _, ok := ParseTouchNineKeyStyle(text); return ok })},
		{"touch_nine_key_swipe_digits", unknownString("touch_nine_key_swipe_digits", func(text string) bool { _, ok := ParseTouchNineKeySwipeDigits(text); return ok })},
	} {
		if check.unknown {
			value, _ := member(check.key)
			unknown = append(unknown, preferencesUnknownField{path: []string{check.key}, value: value})
		}
	}
	return s.saveLocked(current, unknown, expectedRevision, preferences, false, false)
}
