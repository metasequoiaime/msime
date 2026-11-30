package prefs

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
)

// The Android key layout migration tests of crates/client-core/src/preferences/tests.rs: migrate_android_key_layout over custom nine-key sidebars, newer styles and the nine-key swipe.

// androidTestSeed writes the default snapshot at revision 1 with the preferences members edit sets, and returns the store.
func androidTestSeed(t *testing.T, edit func(preferences map[string]any)) *PreferencesStore {
	t.Helper()
	store := NewPreferencesStore(t.TempDir())
	document := storeTestTree(t, DefaultPreferencesSnapshot())
	document["revision"] = uint64(1)
	if edit != nil {
		edit(document["preferences"].(map[string]any))
	}
	storeTestWrite(t, store.Path(), storeTestCompact(t, document))
	return store
}

func androidTestMigrate(t *testing.T, s *PreferencesStore, revision uint64, longSpace, numberRow bool, letters, digits []string, swipe TouchNineKeySwipeDigits) PreferencesSnapshot {
	t.Helper()
	saved, err := s.MigrateAndroidKeyLayout(revision, longSpace, numberRow, letters, digits, swipe)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// androidTestRaw is the preferences object of the document on disk.
func androidTestRaw(t *testing.T, s *PreferencesStore) map[string]any {
	t.Helper()
	return storeTestObject(t, storeTestParse(t, storeTestRead(t, s.Path())), "preferences")
}

func TestAndroidLayoutMigrationMovesCustomNineKeySidebarsOnlyIntoAbsentTables(t *testing.T) {
	// rust: preferences/tests.rs::android_layout_migration_moves_custom_nine_key_sidebars_only_into_absent_tables
	custom := []string{"、", "……", ":-)"}
	digits := []string{"=", "（）"}
	absent := func(value any, present bool) bool {
		elements, ok := value.([]any)
		return !present || (ok && len(elements) == 0)
	}
	for _, c := range []struct {
		letter, digit   any
		present         bool
		expectedLetters []string
	}{
		{nil, nil, false, custom},
		{[]any{}, []any{}, true, custom},
		{[]any{"！"}, []any{"toolong"}, true, []string{"！"}},
	} {
		context := fmt.Sprintf("%v %v", c.letter, c.digit)
		store := androidTestSeed(t, func(preferences map[string]any) {
			if c.present {
				preferences["touch_nine_key_sidebar_symbols"] = c.letter
				preferences["touch_nine_key_digit_sidebar_symbols"] = c.digit
			}
		})
		saved := androidTestMigrate(t, store, 1, false, false, custom, digits, TouchNineKeySwipeOff)
		// A missing member or an empty array takes the local table; a non-empty array (even one this version reads as empty) is not replaced.
		if !slices.Equal(saved.Preferences.TouchNineKeySidebarSymbols, c.expectedLetters) {
			t.Errorf("%s: letters %q", context, saved.Preferences.TouchNineKeySidebarSymbols)
		}
		var expectedDigits []string
		if absent(c.digit, c.present) {
			expectedDigits = digits
		}
		if !slices.Equal(saved.Preferences.TouchNineKeyDigitSidebarSymbols, expectedDigits) {
			t.Errorf("%s: digits %q", context, saved.Preferences.TouchNineKeyDigitSidebarSymbols)
		}
		storeTestSamePreferences(t, storeTestLoad(t, store).Preferences, saved.Preferences, context)

		// Once both tables are on disk (or stay as they were), a second migration keeps the revision.
		before := storeTestRead(t, store.Path())
		if absent(c.letter, c.present) && absent(c.digit, c.present) {
			again := androidTestMigrate(t, store, saved.Revision, false, false, custom, digits, TouchNineKeySwipeOff)
			if again.Revision != saved.Revision || !bytes.Equal(storeTestRead(t, store.Path()), before) {
				t.Errorf("%s: the second migration wrote revision %d", context, again.Revision)
			}
		}
	}

	// Nothing to move (the local table is the factory one or does not parse): empty tables, nothing written.
	store := androidTestSeed(t, nil)
	before := storeTestRead(t, store.Path())
	saved := androidTestMigrate(t, store, 1, false, false, nil, nil, TouchNineKeySwipeOff)
	if saved.Revision != 1 || !bytes.Equal(storeTestRead(t, store.Path()), before) {
		t.Errorf("nothing to move: revision %d", saved.Revision)
	}

	// The host's table is normalized as it is written.
	saved = androidTestMigrate(t, store, 1, false, false, []string{" ， ", "，", "toolong"}, nil, TouchNineKeySwipeOff)
	if !slices.Equal(saved.Preferences.TouchNineKeySidebarSymbols, []string{"，"}) {
		t.Errorf("normalized %q", saved.Preferences.TouchNineKeySidebarSymbols)
	}
}

func TestAndroidLayoutMigrationChecksOriginalStyleAndPreservesNewerStyles(t *testing.T) {
	// rust: preferences/tests.rs::android_layout_migration_checks_original_style_and_preserves_newer_styles
	for _, style := range []string{"", "standard", "emoji", "split_space"} {
		for _, numberRow := range []bool{false, true} {
			context := fmt.Sprintf("style %q number row %v", style, numberRow)
			store := androidTestSeed(t, func(preferences map[string]any) {
				if style != "" {
					preferences["touch_twenty_six_key_style"] = style
				}
				preferences["touch_fourteen_key_style"] = "future_fourteen"
				preferences["touch_nine_key_style"] = "future_nine"
			})
			saved := androidTestMigrate(t, store, 1, true, numberRow, nil, nil, TouchNineKeySwipeOff)
			raw := androidTestRaw(t, store)
			expected := style
			if style == "" || style == "standard" {
				expected = "long_space"
			}
			if raw["touch_twenty_six_key_style"] != expected || raw["touch_fourteen_key_style"] != "future_fourteen" || raw["touch_nine_key_style"] != "future_nine" {
				t.Errorf("%s: written %v %v %v", context, raw["touch_twenty_six_key_style"], raw["touch_fourteen_key_style"], raw["touch_nine_key_style"])
			}
			if saved.Preferences.TouchNumberRow != numberRow {
				t.Errorf("%s: number row %v", context, saved.Preferences.TouchNumberRow)
			}
			before := storeTestRead(t, store.Path())
			if again := androidTestMigrate(t, store, saved.Revision, true, numberRow, nil, nil, TouchNineKeySwipeOff); again.Revision != saved.Revision {
				t.Errorf("%s: the second migration wrote revision %d", context, again.Revision)
			}
			_, err := store.MigrateAndroidKeyLayout(0, true, true, nil, nil, TouchNineKeySwipeUp)
			storeTestKind(t, err, PreferencesConflict, context)
			if !bytes.Equal(storeTestRead(t, store.Path()), before) {
				t.Errorf("%s: the document changed", context)
			}
		}
	}
}

func TestAndroidLayoutMigrationMovesTheNineKeySwipeOnlyOverOffOrAMissingKey(t *testing.T) {
	// rust: preferences/tests.rs::android_layout_migration_moves_the_nine_key_swipe_only_over_off_or_a_missing_key
	// (the shared document's value, the local old value, the value written after the migration; "" for no member)
	for _, c := range []struct {
		shared   string
		local    TouchNineKeySwipeDigits
		expected string
	}{
		{"", TouchNineKeySwipeUp, "up"},
		{"", TouchNineKeySwipeDown, "down"},
		{"off", TouchNineKeySwipeUp, "up"},
		{"off", TouchNineKeySwipeDown, "down"},
		// A direction another device synced is not overwritten by the local value.
		{"down", TouchNineKeySwipeUp, "down"},
		{"up", TouchNineKeySwipeDown, "up"},
		// A newer version's direction stays, not overwritten by the off the lenient read gives.
		{"both_ways", TouchNineKeySwipeUp, "both_ways"},
		{"both_ways", TouchNineKeySwipeOff, "both_ways"},
		// A local off (or none, or one not known) writes nothing.
		{"", TouchNineKeySwipeOff, ""},
	} {
		context := fmt.Sprintf("%q %v", c.shared, c.local)
		store := androidTestSeed(t, func(preferences map[string]any) {
			if c.shared != "" {
				preferences["touch_nine_key_swipe_digits"] = c.shared
			}
		})
		saved := androidTestMigrate(t, store, 1, false, false, nil, nil, c.local)
		written, present := androidTestRaw(t, store)["touch_nine_key_swipe_digits"]
		if (c.expected == "") == present || (present && written != c.expected) {
			t.Errorf("%s: written %v (present %v)", context, written, present)
		}
		expected, _ := ParseTouchNineKeySwipeDigits(c.expected)
		if saved.Preferences.TouchNineKeySwipeDigits != expected {
			t.Errorf("%s: read %v", context, saved.Preferences.TouchNineKeySwipeDigits)
		}
		// Neither old switch is on, so moving the swipe touches neither the bottom row nor the number row.
		if saved.Preferences.TouchNumberRow || saved.Preferences.TouchTwentySixKeyStyle != TouchTwentySixKeyStandard {
			t.Errorf("%s: number row %v style %v", context, saved.Preferences.TouchNumberRow, saved.Preferences.TouchTwentySixKeyStyle)
		}
		// A second migration keeps the revision and the file.
		before := storeTestRead(t, store.Path())
		if again := androidTestMigrate(t, store, saved.Revision, false, false, nil, nil, c.local); again.Revision != saved.Revision || !bytes.Equal(storeTestRead(t, store.Path()), before) {
			t.Errorf("%s: the second migration wrote revision %d", context, again.Revision)
		}
	}
}
