package prefs

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/keychord"
)

// The unit tests of the input-side sections that need neither the whole Preferences document nor the store. Those from preferences/tests.rs carry a rust marker; the others name the Rust test they port.

func sectionsInputTestMap(t *testing.T, value any) map[string]any {
	t.Helper()
	var members map[string]any
	if err := sjson.Unmarshal([]byte(sectionsInputTestJSON(t, value)), &members); err != nil {
		t.Fatal(err)
	}
	return members
}

func sectionsInputTestFromMap[T any](t *testing.T, members map[string]any) T {
	t.Helper()
	return sectionsInputTestDecode[T](t, sectionsInputTestJSON(t, members))
}

// sectionsInputTestModesWithout is modes_without: the default local modes written, one key removed, read back.
func sectionsInputTestModesWithout(t *testing.T, key string) LocalModePreferences {
	t.Helper()
	members := sectionsInputTestMap(t, DefaultLocalModePreferences())
	delete(members, key)
	return sectionsInputTestFromMap[LocalModePreferences](t, members)
}

func TestSectionsInputToggleHotkeyCanonicalSpelling(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkey_check_returns_the_canonical_spelling
	keybindings := DefaultKeybindingPreferences()
	for _, row := range []struct {
		slot           ToggleHotkeySlot
		text, expected string
	}{
		{ToggleSlotEnglishCandidates, "Ctrl+Alt+KeyR", "Ctrl+Alt+KeyR"},
		// Parsing is wider than the document: aliases, case and modifier order all normalise to the canonical form.
		{ToggleSlotPunctuation, "control+alt+slash", "Ctrl+Alt+Slash"},
		{ToggleSlotFullWidth, "shift+ctrl+period", "Ctrl+Shift+Period"},
	} {
		if got, rejection := keybindings.CheckToggleHotkey(row.slot, row.text, true); rejection != nil || got != row.expected {
			t.Fatalf("%s: %q %v", row.text, got, rejection)
		}
	}
	// The empty string is a valid "unbound" and passes as empty.
	if got, rejection := keybindings.CheckToggleHotkey(ToggleSlotPunctuation, "  ", true); rejection != nil || got != "" {
		t.Fatalf("blank: %q %v", got, rejection)
	}
	// Rewriting a slot's own binding is no conflict, whatever the spelling.
	if got, rejection := keybindings.CheckToggleHotkey(ToggleSlotPunctuation, "control+period", true); rejection != nil || got != "Ctrl+Period" {
		t.Fatalf("own binding: %q %v", got, rejection)
	}
}

func TestSectionsInputToggleHotkeyRejectsUnparseableText(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkey_check_rejects_unparseable_text
	keybindings := DefaultKeybindingPreferences()
	for _, bad := range []string{"Ctrl+", "Ctrl+Alt+Shift", "Ctrl+Banana", "Period+Ctrl"} {
		if _, rejection := keybindings.CheckToggleHotkey(ToggleSlotPunctuation, bad, true); rejection == nil || rejection.Invalid == nil {
			t.Fatalf("%s must fail as invalid: %v", bad, rejection)
		}
	}
}

func TestSectionsInputToggleHotkeyNamesTheConflictingOwner(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkey_check_names_the_conflicting_owner
	keybindings := DefaultKeybindingPreferences()
	keybindings.ToggleJapaneseCtrlShiftJ = true
	for _, row := range []struct {
		slot  ToggleHotkeySlot
		text  string
		owner ToggleChordOwner
	}{
		// Against another toggle hotkey the owner is that slot.
		{ToggleSlotPunctuation, "ctrl+shift+keye", ToggleOwnerEnglishCandidates},
		{ToggleSlotEnglishCandidates, "Ctrl+Period", ToggleOwnerPunctuation},
		// Against a chord an enabled switch occupies the owner is that switch.
		{ToggleSlotPunctuation, "Ctrl+Shift+KeyF", ToggleOwnerToggleCharacterSetCtrlShiftF},
		{ToggleSlotFullWidth, "Ctrl+Space", ToggleOwnerSwitchLanguageCtrlSpace},
		{ToggleSlotFullWidth, "Ctrl+Shift+KeyJ", ToggleOwnerToggleJapaneseCtrlShiftJ},
		{ToggleSlotFullWidth, "Ctrl+F9", ToggleOwnerVoiceHotkey},
		{ToggleSlotFullWidth, "Ctrl+Shift+F9", ToggleOwnerVoiceHotkey},
		// The macOS maintenance keys have no switch and are still named.
		{ToggleSlotFullWidth, "Ctrl+Alt+Shift+KeyT", ToggleOwnerMacosMaintenance},
	} {
		_, rejection := keybindings.CheckToggleHotkey(row.slot, row.text, true)
		if rejection == nil || rejection.Invalid != nil {
			t.Fatalf("%s must conflict: %v", row.text, rejection)
		}
		if rejection.Owner != row.owner {
			t.Fatalf("%s: owner %v, want %v", row.text, rejection.Owner, row.owner)
		}
		if expected, err := keychord.Parse(row.text); err != nil || rejection.Chord != expected {
			t.Fatalf("%s: chord %v", row.text, rejection.Chord)
		}
	}
	// The owner has a stable cross-process identifier.
	if ToggleOwnerEnglishCandidates.ID() != "toggle_english_candidates" || ToggleOwnerVoiceHotkey.ID() != "voice_hotkey" || ToggleOwnerMacosMaintenance.ID() != "macos_maintenance" {
		t.Fatal("owner identifiers changed")
	}
	// Occupation follows the switches: with character set, Japanese and the voice hotkey off those chords can be bound.
	keybindings = DefaultKeybindingPreferences()
	keybindings.ToggleCharacterSetCtrlShiftF = false
	keybindings.ToggleJapaneseCtrlShiftJ = false
	for _, text := range []string{"Ctrl+Shift+KeyF", "Ctrl+F9"} {
		if got, rejection := keybindings.CheckToggleHotkey(ToggleSlotFullWidth, text, false); rejection != nil || got != text {
			t.Fatalf("%s: %q %v", text, got, rejection)
		}
	}
	// Once another toggle is unbound (empty), its chord can be bound too.
	keybindings.TogglePunctuation = ""
	if got, rejection := keybindings.CheckToggleHotkey(ToggleSlotFullWidth, "Ctrl+Period", false); rejection != nil || got != "Ctrl+Period" {
		t.Fatalf("unbound punctuation: %q %v", got, rejection)
	}
}

func TestSectionsInputEmojiAndKaomojiModes(t *testing.T) {
	// rust: preferences/tests.rs::emoji_and_kaomoji_modes_default_on_and_keep_written_values
	defaults := DefaultLocalModePreferences()
	if !defaults.Emoji || !defaults.Kaomoji {
		t.Fatal("emoji and kaomoji default on")
	}
	for _, flag := range []bool{true, false} {
		document := sectionsInputTestJSON(t, map[string]any{
			"unicode": true, "date_time": true, "quick_phrase": true,
			"emoji": flag, "kaomoji": flag, "super_jianpin": true,
			"temporary_english": true, "temporary_japanese": true,
		})
		modes := sectionsInputTestDecode[LocalModePreferences](t, document)
		if modes.Emoji != flag || modes.Kaomoji != flag {
			t.Fatalf("%v reads as %+v", flag, modes)
		}
	}
}

func TestSectionsInputExpressionModeDefaultsOff(t *testing.T) {
	// rust: preferences/tests.rs::expression_mode_defaults_off
	if DefaultLocalModePreferences().Expression || sectionsInputTestModesWithout(t, "expression").Expression {
		t.Fatal("expression defaults off")
	}
	members := sectionsInputTestMap(t, DefaultLocalModePreferences())
	members["expression"] = true
	if !sectionsInputTestFromMap[LocalModePreferences](t, members).Expression {
		t.Fatal("a written expression mode is kept")
	}
}

func TestSectionsInputDateTimeInlineDefaultsOn(t *testing.T) {
	// rust: preferences/tests.rs::date_time_inline_defaults_on_and_is_written_only_when_off
	if !DefaultLocalModePreferences().DateTimeInline {
		t.Fatal("date_time_inline defaults on")
	}
	if _, written := sectionsInputTestMap(t, DefaultLocalModePreferences())["date_time_inline"]; written {
		t.Fatal("date_time_inline is written while on")
	}
	if !sectionsInputTestModesWithout(t, "date_time_inline").DateTimeInline || !sectionsInputTestModesWithout(t, "date_time_inline").DateTimeMenu {
		t.Fatal("a missing date_time_inline reads as on")
	}
	members := sectionsInputTestMap(t, DefaultLocalModePreferences())
	members["date_time_inline"] = false
	if sectionsInputTestFromMap[LocalModePreferences](t, members).DateTimeInline {
		t.Fatal("a written off is kept")
	}
}

func TestSectionsInputLeftRightNavigationDefaultsOn(t *testing.T) {
	// rust: preferences/tests.rs::left_right_navigation_defaults_on
	if !DefaultNavigationPreferences().LeftRight {
		t.Fatal("left_right defaults on")
	}
	members := sectionsInputTestMap(t, DefaultNavigationPreferences())
	delete(members, "left_right")
	navigation := sectionsInputTestFromMap[NavigationPreferences](t, members)
	if !navigation.LeftRight || !navigation.Arrows {
		t.Fatalf("missing left_right reads as %+v", navigation)
	}
	members = sectionsInputTestMap(t, DefaultNavigationPreferences())
	members["left_right"] = false
	if sectionsInputTestFromMap[NavigationPreferences](t, members).LeftRight {
		t.Fatal("a written off is kept")
	}
}

func TestSectionsInputMixedSymbolsDefaultOn(t *testing.T) {
	// rust: preferences/tests.rs::mixed_symbols_defaults_on
	if !DefaultMixedInputPreferences().Symbols {
		t.Fatal("symbols defaults on")
	}
	members := sectionsInputTestMap(t, DefaultMixedInputPreferences())
	delete(members, "symbols")
	if !sectionsInputTestFromMap[MixedInputPreferences](t, members).Symbols {
		t.Fatal("a missing symbols reads as on")
	}
	members = sectionsInputTestMap(t, DefaultMixedInputPreferences())
	members["symbols"] = false
	if sectionsInputTestFromMap[MixedInputPreferences](t, members).Symbols {
		t.Fatal("a written off is kept")
	}
}

func TestSectionsInputNavigationArrowAlias(t *testing.T) {
	// rust: preferences/tests.rs::navigation_accepts_windows_candidate_arrow_alias
	parsed := sectionsInputTestDecode[NavigationPreferences](t, `{"minus_equal": true, "comma_period": true, "brackets": false, "tab": true, "page_up_down": true, "mouse_wheel": true, "candidate_arrow_navigation": false}`)
	if parsed.Arrows || !parsed.MouseWheel {
		t.Fatalf("%+v", parsed)
	}
	// An old document without left_right reads it as on.
	if !parsed.LeftRight {
		t.Fatal("left_right reads as on")
	}
}

// ---- jianpin_slash.rs ----

// Port of jianpin_slash.rs::the_switch_defaults_on_and_is_written_only_when_off; its check that Preferences::default() leaves the key out of local_modes moves with the Preferences document.
func TestSectionsInputSuperJianpinSlashSwitch(t *testing.T) {
	if !DefaultLocalModePreferences().SuperJianpinSlash {
		t.Fatal("super_jianpin_slash defaults on")
	}
	if _, written := sectionsInputTestMap(t, DefaultLocalModePreferences())["super_jianpin_slash"]; written {
		t.Fatal("written while on")
	}
	// A document from before the switch has no key: it reads as on, the other modes as written.
	older := sectionsInputTestMap(t, DefaultLocalModePreferences())
	older["emoji"] = false
	loaded := sectionsInputTestFromMap[LocalModePreferences](t, older)
	if !loaded.SuperJianpinSlash || loaded.Emoji || !loaded.SuperJianpin {
		t.Fatalf("%+v", loaded)
	}
	// Off is written as false and reads back as off.
	off := DefaultLocalModePreferences()
	off.SuperJianpinSlash = false
	written := sectionsInputTestMap(t, off)
	if written["super_jianpin_slash"] != false {
		t.Fatalf("%v", written)
	}
	if back := sectionsInputTestFromMap[LocalModePreferences](t, written); !back.Equal(off) {
		t.Fatalf("%+v", back)
	}
}

// Port of jianpin_slash.rs::factory_preferences_leave_the_slash_free, over the two preferences the rule reads.
func TestSectionsInputFactorySlashIsFree(t *testing.T) {
	if conflict, ok := SuperJianpinSlashConflict(DefaultShuangpinHelpcode(), false); ok {
		t.Fatalf("factory preferences hold / for %v", conflict)
	}
}

// Port of jianpin_slash.rs::each_owner_of_the_slash_is_reported.
func TestSectionsInputEachSlashOwner(t *testing.T) {
	direct := DefaultShuangpinHelpcode()
	direct.Modes.DirectHelpcode = true
	if conflict, ok := SuperJianpinSlashConflict(direct, false); !ok || conflict != SlashConflictDirectHelpcodeSlash {
		t.Fatalf("%v %v", conflict, ok)
	}
	// Wanxiang on with the four codes ending on uppercase leaves / free.
	direct.Modes.DirectHelpcodeSlash = false
	if _, ok := SuperJianpinSlashConflict(direct, false); ok {
		t.Fatal("/ is free")
	}
	trigger := DefaultShuangpinHelpcode()
	trigger.TriggerKey = "/"
	if conflict, ok := SuperJianpinSlashConflict(trigger, false); !ok || conflict != SlashConflictHelpcodeTriggerKey {
		t.Fatalf("%v %v", conflict, ok)
	}
	// The quanpin helpcode lead key does not concern shuangpin: the rule never reads it.
	if conflict, ok := SuperJianpinSlashConflict(DefaultShuangpinHelpcode(), true); !ok || conflict != SlashConflictEnumerationComma {
		t.Fatalf("%v %v", conflict, ok)
	}
	if written := sectionsInputTestJSON(t, []SlashConflict{SlashConflictDirectHelpcodeSlash, SlashConflictHelpcodeTriggerKey, SlashConflictEnumerationComma}); written != `["direct_helpcode_slash","helpcode_trigger_key","enumeration_comma"]` {
		t.Fatal(written)
	}
}

// ---- helpcode.rs ----

func sectionsInputTestWrite(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sectionsInputTestMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

// Port of helpcode.rs::discovers_sorted_tables_and_bom_crlf_display_headers.
func TestSectionsInputHelpcodeDiscoversSortedTables(t *testing.T) {
	resources := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, directory)
	sectionsInputTestWrite(t, pathtrust.Join(directory, "我的码.txt"), "\ufeff# name： 我的辅助码\r\n# name_en: Mine\r\n你=cb\r\n")
	sectionsInputTestWrite(t, pathtrust.Join(directory, "plain.TXT"), "# comment\n你=ab\n")
	sectionsInputTestWrite(t, pathtrust.Join(directory, "README.md"), "# name: not a schema\n")
	expected := []CustomHelpcodeSchema{
		{Schema: "custom/plain", FileStem: "plain"},
		{Schema: "custom/我的码", FileStem: "我的码", Name: "我的辅助码", NameEn: "Mine"},
	}
	if got := ListCustomHelpcodeSchemas(resources); !reflect.DeepEqual(got, expected) {
		t.Fatalf("%+v", got)
	}
}

// Port of helpcode.rs::discovered_extension_variants_resolve_to_readable_tables.
func TestSectionsInputHelpcodeExtensionVariantsResolve(t *testing.T) {
	resources := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, directory)
	for index, extension := range []string{"txt", "txT", "tXt", "tXT", "Txt", "TxT", "TXt", "TXT"} {
		stem := "synthetic" + string(rune('0'+index))
		contents := "# name: " + stem + "\n你=ab\n"
		sectionsInputTestWrite(t, pathtrust.Join(directory, stem+"."+extension), contents)
		path, ok := CustomHelpcodePath(resources, "custom/"+stem)
		if !ok {
			t.Fatalf("%s was listed but could not be resolved", extension)
		}
		if read, err := os.ReadFile(path); err != nil || string(read) != contents {
			t.Fatalf("%s: %q %v", extension, read, err)
		}
	}
	if got := ListCustomHelpcodeSchemas(resources); len(got) != 8 {
		t.Fatalf("%d tables", len(got))
	}
}

// Port of helpcode.rs::extension_variants_have_one_deterministic_catalog_entry.
func TestSectionsInputHelpcodeOneEntryPerStem(t *testing.T) {
	resources := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, directory)
	canonical := pathtrust.Join(directory, "synthetic.txt")
	upper := pathtrust.Join(directory, "synthetic.TXT")
	sectionsInputTestWrite(t, canonical, "# name: canonical\n你=ab\n")
	sectionsInputTestWrite(t, upper, "# name: uppercase\n你=cd\n")
	first, _ := os.ReadFile(canonical)
	second, _ := os.ReadFile(upper)
	if bytes.Equal(first, second) {
		// A case-insensitive file system: both names are one file.
		return
	}
	names := func() [][2]string {
		var listed [][2]string
		for _, schema := range ListCustomHelpcodeSchemas(resources) {
			listed = append(listed, [2]string{schema.Schema, schema.Name})
		}
		return listed
	}
	if got := names(); !reflect.DeepEqual(got, [][2]string{{"custom/synthetic", "canonical"}}) {
		t.Fatalf("%v", got)
	}
	if err := os.Remove(canonical); err != nil {
		t.Fatal(err)
	}
	sectionsInputTestWrite(t, pathtrust.Join(directory, "synthetic.TxT"), "# name: mixed\n你=ef\n")
	if got := names(); !reflect.DeepEqual(got, [][2]string{{"custom/synthetic", "uppercase"}}) {
		t.Fatalf("%v", got)
	}
	if path, ok := CustomHelpcodePath(resources, "custom/synthetic"); !ok || path != upper {
		t.Fatalf("%q %v", path, ok)
	}
}

// Port of helpcode.rs::rejects_custom_schema_path_escape.
func TestSectionsInputHelpcodeRejectsPathEscape(t *testing.T) {
	for _, schema := range []string{"custom/", "custom/../helpcode", `custom/a\b`, "custom/.hidden", "custom/a:b"} {
		if IsCustomSchema(schema) {
			t.Fatalf("accepted %s", schema)
		}
	}
	if stem, ok := CustomSchemaStem("custom/我的码"); !ok || stem != "我的码" {
		t.Fatalf("%q %v", stem, ok)
	}
}

// Port of helpcode.rs::reports_only_existing_custom_tables_as_available.
func TestSectionsInputHelpcodeOnlyExistingTables(t *testing.T) {
	resources := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, directory)
	sectionsInputTestWrite(t, pathtrust.Join(directory, "mine.txt"), "你=ab\n")
	if path, ok := CustomHelpcodePath(resources, "custom/mine"); !ok || path != pathtrust.Join(directory, "mine.txt") {
		t.Fatalf("%q %v", path, ok)
	}
	for _, schema := range []string{"custom/missing", "custom/../mine"} {
		if path, ok := CustomHelpcodePath(resources, schema); ok {
			t.Fatalf("%s resolves to %s", schema, path)
		}
	}
}

// Port of helpcode.rs::oversized_table_has_no_display_metadata.
func TestSectionsInputHelpcodeOversizedTable(t *testing.T) {
	resources := t.TempDir()
	directory := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, directory)
	sectionsInputTestWrite(t, pathtrust.Join(directory, "oversized.txt"), "# name: hidden\n"+strings.Repeat("x", 1024*1024+1))
	schemas := ListCustomHelpcodeSchemas(resources)
	if len(schemas) != 1 || schemas[0].Name != "" || schemas[0].NameEn != "" {
		t.Fatalf("%+v", schemas)
	}
}

// Port of helpcode.rs::lists_user_tables_before_resource_tables_of_the_same_stem.
func TestSectionsInputHelpcodeUserTablesFirst(t *testing.T) {
	resources := t.TempDir()
	state := t.TempDir()
	legacy := CustomHelpcodeDirectory(resources)
	user := CustomHelpcodeDirectory(state)
	sectionsInputTestMkdir(t, legacy)
	sectionsInputTestMkdir(t, user)
	sectionsInputTestWrite(t, pathtrust.Join(legacy, "both.txt"), "# name: 旧\n你=ab\n")
	sectionsInputTestWrite(t, pathtrust.Join(legacy, "legacy.txt"), "你=ab\n")
	sectionsInputTestWrite(t, pathtrust.Join(user, "both.txt"), "# name: 新\n你=ab\n")
	sectionsInputTestWrite(t, pathtrust.Join(user, "mine.txt"), "你=ab\n")
	var listed [][2]string
	for _, schema := range ListCustomHelpcodeSchemasIn(resources, state) {
		listed = append(listed, [2]string{schema.Schema, schema.Name})
	}
	if expected := [][2]string{{"custom/both", "新"}, {"custom/legacy", ""}, {"custom/mine", ""}}; !reflect.DeepEqual(listed, expected) {
		t.Fatalf("%v", listed)
	}
	if got, want := ListCustomHelpcodeSchemasIn(resources, "relative"), ListCustomHelpcodeSchemas(resources); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v != %v", got, want)
	}
}

// Port of helpcode.rs::adopts_resource_tables_into_the_user_root_once.
func TestSectionsInputHelpcodeAdoptsOnce(t *testing.T) {
	resources := t.TempDir()
	state := t.TempDir()
	legacy := CustomHelpcodeDirectory(resources)
	sectionsInputTestMkdir(t, legacy)
	sectionsInputTestWrite(t, pathtrust.Join(legacy, "mine.TXT"), "# name: 我的\n你=ab\n")
	sectionsInputTestWrite(t, pathtrust.Join(legacy, "kept.txt"), "你=cd\n")
	sectionsInputTestWrite(t, pathtrust.Join(legacy, "huge.txt"), strings.Repeat("x", 1024*1024+1))
	user := CustomHelpcodeDirectory(state)
	sectionsInputTestMkdir(t, user)
	sectionsInputTestWrite(t, pathtrust.Join(user, "kept.txt"), "你=ef\n")

	if adopted := AdoptCustomHelpcodes(state, []string{resources, state}); adopted != 1 {
		t.Fatalf("adopted %d", adopted)
	}
	if read, err := os.ReadFile(pathtrust.Join(user, "mine.txt")); err != nil || string(read) != "# name: 我的\n你=ab\n" {
		t.Fatalf("%q %v", read, err)
	}
	if read, err := os.ReadFile(pathtrust.Join(user, "kept.txt")); err != nil || string(read) != "你=ef\n" {
		t.Fatalf("%q %v", read, err)
	}
	if _, err := os.Stat(pathtrust.Join(user, "huge.txt")); !os.IsNotExist(err) {
		t.Fatalf("huge.txt was adopted: %v", err)
	}
	if info, err := os.Stat(pathtrust.Join(legacy, "mine.TXT")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the source was touched: %v", err)
	}
	if adopted := AdoptCustomHelpcodes(state, []string{resources}); adopted != 0 {
		t.Fatalf("second adoption copied %d", adopted)
	}
	if adopted := AdoptCustomHelpcodes("relative", []string{resources}); adopted != 0 {
		t.Fatalf("relative root adopted %d", adopted)
	}
	entries, err := os.ReadDir(user)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Fatalf("leftover %s", entry.Name())
		}
	}
}
