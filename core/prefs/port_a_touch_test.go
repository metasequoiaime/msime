package prefs

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Ports of crates/client-core/src/preferences/tests.rs:67-1293: multilingual input, the touch keyboard layouts, key styles, side panels and the switches beside them.

func TestPortAMultilingualInputDefaultsOff(t *testing.T) {
	// rust: preferences/tests.rs::multilingual_input_defaults_off_and_legacy_documents_remain_compatible
	defaults := DefaultPreferences()
	if defaults.MultilingualInput.Enabled {
		t.Error("multilingual input defaults off")
	}
	if got := defaults.MultilingualInput.ActiveLanguages(); len(got) != 0 {
		t.Errorf("no active languages while off: %v", got)
	}
	document := portObject(t, defaults)
	if portHas(document, "multilingual_input") {
		t.Error("multilingual_input is left out at its default")
	}
	restored := portMust[Preferences](t, document)
	portExpectEqual(t, restored.MultilingualInput, defaults.MultilingualInput, "restored")
}

func TestPortAMultilingualInputNeedsTwoLanguages(t *testing.T) {
	// rust: preferences/tests.rs::multilingual_input_requires_two_distinct_languages_when_enabled
	preferences := DefaultPreferences()
	preferences.MultilingualInput.Enabled = true
	for _, languages := range [][]MultilingualLanguage{
		{},
		{MultilingualChinese},
		{MultilingualChinese, MultilingualChinese},
	} {
		preferences.MultilingualInput.Languages = languages
		if got := preferences.MultilingualInput.ActiveLanguages(); len(got) != 0 {
			t.Errorf("%v: got %v, want none", languages, got)
		}
	}
	preferences.MultilingualInput.Languages = []MultilingualLanguage{MultilingualChinese, MultilingualJapanese, MultilingualChinese}
	if got := preferences.MultilingualInput.ActiveLanguages(); !slices.Equal(got, []MultilingualLanguage{MultilingualChinese, MultilingualJapanese}) {
		t.Errorf("got %v, want chinese, japanese", got)
	}
}

func TestPortAMultilingualInputRoundTrips(t *testing.T) {
	// rust: preferences/tests.rs::multilingual_input_round_trips_language_selection_and_rejects_unknown_languages
	document := portObject(t, DefaultPreferences())
	document["multilingual_input"] = map[string]any{"enabled": true, "languages": []any{"chinese", "japanese"}}
	preferences := portMust[Preferences](t, portClone(document))
	portKind(t, preferences.Validate(), 0, "validate")
	store := portStore(t)
	saved := portSave(t, store, 0, preferences)
	if !portSameJSON(t, saved.Preferences, document) {
		t.Error("the saved preferences encode as the document")
	}
	portExpectEqual(t, portLoad(t, store).Preferences, saved.Preferences, "load")
	disabled := saved.Preferences
	disabled.MultilingualInput.Enabled = false
	if got := disabled.MultilingualInput.ActiveLanguages(); len(got) != 0 {
		t.Errorf("disabled: %v", got)
	}
	portSave(t, store, saved.Revision, disabled)
	portExpectEqual(t, portLoad(t, store).Preferences, disabled, "load disabled")
	for _, invalid := range []map[string]any{
		{"enabled": true, "languages": []any{"chinese", "unknown"}},
		{"enabled": "true", "languages": []any{"chinese", "english"}},
		{"enabled": true, "languages": "chinese"},
	} {
		document["multilingual_input"] = invalid
		if _, err := portFrom[Preferences](document); err == nil {
			t.Errorf("%v reads", invalid)
		}
	}
}

func TestPortAMultilingualInputKeepsFutureFields(t *testing.T) {
	// rust: preferences/tests.rs::multilingual_input_preserves_future_fields_when_other_settings_change
	store := portStore(t)
	document := map[string]any{"format_version": 1, "revision": 4, "preferences": portObject(t, DefaultPreferences())}
	section := map[string]any{
		"enabled": true, "languages": []any{"chinese", "japanese"},
		"future_policy": map[string]any{"synthetic": true},
	}
	document["preferences"].(map[string]any)["multilingual_input"] = section
	portWrite(t, store.Path(), portMarshal(t, document))
	snapshot := portLoad(t, store)
	snapshot.Preferences.CandidatePageSize = 7
	portSave(t, store, snapshot.Revision, snapshot.Preferences)
	written := portDisk(t, store)
	if !portSameJSON(t, written["revision"], 5) {
		t.Errorf("revision %v", written["revision"])
	}
	if !portSameJSON(t, portAt(written, "preferences", "candidate_page_size"), 7) {
		t.Errorf("candidate_page_size %v", portAt(written, "preferences", "candidate_page_size"))
	}
	if !portSameJSON(t, portAt(written, "preferences", "multilingual_input"), section) {
		t.Errorf("multilingual_input %v", portAt(written, "preferences", "multilingual_input"))
	}
}

func TestPortAEighteenKeyQuanpinRoundTrips(t *testing.T) {
	// rust: preferences/tests.rs::eighteen_key_quanpin_preferences_round_trip_without_changing_defaults
	defaults := DefaultPreferences()
	document := portObject(t, defaults)
	document["touch_keyboard_layout"] = "eighteen_key"
	document["touch_keyboard_schemes"] = map[string]any{"enabled": []any{"eighteen_key"}, "selected": "eighteen_key"}
	saved := portMust[Preferences](t, document)
	value := portObject(t, saved)
	if value["touch_keyboard_layout"] != "eighteen_key" {
		t.Errorf("touch_keyboard_layout %v", value["touch_keyboard_layout"])
	}
	if got := portAt(value, "touch_keyboard_schemes", "selected"); got != "eighteen_key" {
		t.Errorf("selected %v", got)
	}
	if defaults.TouchKeyboardLayout != TouchLayoutTwentySixKey {
		t.Errorf("default layout %v", defaults.TouchKeyboardLayout)
	}
	if strings.Contains(string(portMarshal(t, defaults.TouchKeyboardSchemes)), "eighteen_key") {
		t.Error("the default schemes do not offer eighteen_key")
	}
}

func TestPortATouchShuangpinLayout(t *testing.T) {
	// rust: preferences/tests.rs::touch_shuangpin_layout_defaults_persists_and_rejects_unsupported_layouts
	defaults := DefaultPreferences()
	legacy := portObject(t, defaults)
	if portHas(legacy, "touch_shuangpin_layout") {
		t.Error("touch_shuangpin_layout is left out at its default")
	}
	if got := portMust[Preferences](t, legacy).TouchShuangpinLayout; got != TouchShuangpinTwentySixKey {
		t.Errorf("missing reads %v", got)
	}
	store := portStore(t)
	configured := DefaultPreferences()
	configured.TouchShuangpinLayout = TouchShuangpinFourteenKey
	configured.ShuangpinProfile = ShuangpinMicrosoft
	configured.TouchKeyboardLayout = TouchLayoutNineKey
	portSave(t, store, 0, configured)
	portExpectEqual(t, portLoad(t, store).Preferences, configured, "load")
	invalid := portCloneObject(legacy)
	invalid["touch_shuangpin_layout"] = "nine_key"
	if _, err := portFrom[Preferences](invalid); err == nil {
		t.Error("nine_key is not a shuangpin layout")
	}
	malformed := portCloneObject(legacy)
	malformed["touch_japanese_toggle_input"] = "false"
	if _, err := portFrom[Preferences](malformed); err == nil {
		t.Error("a string touch_japanese_toggle_input reads")
	}
}

func TestPortATouchWubiLayout(t *testing.T) {
	// rust: preferences/tests.rs::touch_wubi_layout_defaults_persists_and_rejects_unsupported_layouts
	defaults := DefaultPreferences()
	legacy := portObject(t, defaults)
	if portHas(legacy, "touch_wubi_layout") {
		t.Error("touch_wubi_layout is left out at its default")
	}
	if got := portMust[Preferences](t, legacy).TouchWubiLayout; got != TouchWubiTwentySixKey {
		t.Errorf("missing reads %v", got)
	}
	store := portStore(t)
	// The wubi layout and the quanpin and shuangpin layouts do not overwrite each other, and the 98 table keeps it.
	configured := DefaultPreferences()
	configured.Scheme = InputSchemeWubi
	configured.WubiProfile = Wubi98
	configured.TouchWubiLayout = TouchWubiFourteenKey
	configured.TouchShuangpinLayout = TouchShuangpinEighteenKey
	configured.TouchKeyboardLayout = TouchLayoutNineKey
	portSave(t, store, 0, configured)
	loaded := portLoad(t, store).Preferences
	portExpectEqual(t, loaded, configured, "load")
	if got := portObject(t, loaded)["touch_wubi_layout"]; got != "fourteen_key" {
		t.Errorf("touch_wubi_layout %v", got)
	}
	for _, unsupported := range []string{"nine_key", "eighteen_key"} {
		invalid := portCloneObject(legacy)
		invalid["touch_wubi_layout"] = unsupported
		if _, err := portFrom[Preferences](invalid); err == nil {
			t.Errorf("%s is not a wubi layout", unsupported)
		}
	}
}

func TestPortATouchKeyStylesDefaultsNotWritten(t *testing.T) {
	// rust: preferences/tests.rs::touch_key_styles_and_number_row_default_to_todays_keyboards_and_are_not_written
	defaults := DefaultPreferences()
	if defaults.TouchTwentySixKeyStyle != TouchTwentySixKeyStandard || defaults.TouchFourteenKeyStyle != TouchFourteenKeyStandard || defaults.TouchNineKeyStyle != TouchNineKeyStandard || defaults.TouchNumberRow {
		t.Error("the key styles default to standard and the number row off")
	}
	written := portObject(t, defaults)
	for _, key := range []string{"touch_twenty_six_key_style", "touch_fourteen_key_style", "touch_nine_key_style", "touch_number_row"} {
		if portHas(written, key) {
			t.Errorf("%s is written", key)
		}
	}
	// An old document without the four keys reads their defaults and is not rewritten.
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	loaded := portLoad(t, store).Preferences
	if loaded.TouchTwentySixKeyStyle != TouchTwentySixKeyStandard || loaded.TouchFourteenKeyStyle != TouchFourteenKeyStandard || loaded.TouchNineKeyStyle != TouchNineKeyStandard || loaded.TouchNumberRow {
		t.Error("the legacy document reads the defaults")
	}
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}
}

func TestPortATouchKeyStylesRoundTrip(t *testing.T) {
	// rust: preferences/tests.rs::touch_key_styles_and_number_row_round_trip_through_the_store
	store := portStore(t)
	revision := portLoad(t, store).Revision
	for _, styles := range []struct {
		twentySix TouchTwentySixKeyStyle
		fourteen  TouchFourteenKeyStyle
		nine      TouchNineKeyStyle
	}{
		{TouchTwentySixKeyCommaPeriod, TouchFourteenKeyLongSpace, TouchNineKeyCommaPeriod},
		{TouchTwentySixKeyLongSpace, TouchFourteenKeyEmoji, TouchNineKeyEmoji},
		{TouchTwentySixKeyEmoji, TouchFourteenKeyStandard, TouchNineKeyStandard},
		{TouchTwentySixKeyStandard, TouchFourteenKeyStandard, TouchNineKeyTallReturn},
	} {
		configured := DefaultPreferences()
		configured.TouchTwentySixKeyStyle = styles.twentySix
		configured.TouchFourteenKeyStyle = styles.fourteen
		configured.TouchNineKeyStyle = styles.nine
		configured.TouchNumberRow = true
		revision = portSave(t, store, revision, configured).Revision
		loaded := portLoad(t, store).Preferences
		portExpectEqual(t, loaded, configured, fmt.Sprint(styles))
		written := portObject(t, loaded)
		twentySix, ok := written["touch_twenty_six_key_style"]
		if want := styles.twentySix != TouchTwentySixKeyStandard; ok != want || (ok && twentySix != styles.twentySix.String()) {
			t.Errorf("%v: touch_twenty_six_key_style %v", styles, twentySix)
		}
		nine, ok := written["touch_nine_key_style"]
		if want := styles.nine != TouchNineKeyStandard; ok != want || (ok && nine != styles.nine.String()) {
			t.Errorf("%v: touch_nine_key_style %v", styles, nine)
		}
		if written["touch_number_row"] != true {
			t.Errorf("%v: touch_number_row %v", styles, written["touch_number_row"])
		}
	}
}

// portAWireString checks one variant's pinned wire string the way the Rust tests do: serde_json::to_value, as_str, parse and from_value.
func portAWireString[T comparable](t *testing.T, value T, wire string, parse func(string) (T, bool)) {
	t.Helper()
	if !portSameJSON(t, value, wire) {
		t.Errorf("%v encodes as %v, want %q", value, portTree(t, value), wire)
	}
	if got := fmt.Sprint(value); got != wire {
		t.Errorf("as_str %q, want %q", got, wire)
	}
	if parse != nil {
		if got, ok := parse(wire); !ok || got != value {
			t.Errorf("parse(%q) = %v, %v", wire, got, ok)
		}
	}
	if got, err := portFrom[T](wire); err != nil || got != value {
		t.Errorf("from_value(%q) = %v, %v", wire, got, err)
	}
}

func TestPortATouchKeyStyleWireStrings(t *testing.T) {
	// rust: preferences/tests.rs::touch_key_style_wire_strings_are_pinned_and_unknown_strings_read_as_standard
	for style, wire := range map[TouchTwentySixKeyStyle]string{
		TouchTwentySixKeyStandard: "standard", TouchTwentySixKeyCommaPeriod: "comma_period", TouchTwentySixKeyLongSpace: "long_space", TouchTwentySixKeyEmoji: "emoji",
	} {
		portAWireString(t, style, wire, ParseTouchTwentySixKeyStyle)
	}
	for style, wire := range map[TouchFourteenKeyStyle]string{
		TouchFourteenKeyStandard: "standard", TouchFourteenKeyLongSpace: "long_space", TouchFourteenKeyEmoji: "emoji",
	} {
		portAWireString(t, style, wire, ParseTouchFourteenKeyStyle)
	}
	for style, wire := range map[TouchNineKeyStyle]string{
		TouchNineKeyStandard: "standard", TouchNineKeyCommaPeriod: "comma_period", TouchNineKeyEmoji: "emoji", TouchNineKeyTallReturn: "tall_return",
	} {
		portAWireString(t, style, wire, ParseTouchNineKeyStyle)
	}

	// An unknown string (including a style only another key face has) reads as today's bottom row and the whole document still reads; a value that is not a string is still an error.
	legacy := portObject(t, DefaultPreferences())
	for _, entry := range [][2]string{
		{"touch_twenty_six_key_style", "split_space"},
		{"touch_fourteen_key_style", "comma_period"},
		{"touch_nine_key_style", "long_space"},
	} {
		document := portCloneObject(legacy)
		document[entry[0]] = entry[1]
		parsed, err := portFrom[Preferences](document)
		if err != nil {
			t.Errorf("%s = %s: %v", entry[0], entry[1], err)
		} else {
			portExpectEqual(t, parsed, DefaultPreferences(), entry[0]+" = "+entry[1])
		}
		wrong := portCloneObject(legacy)
		wrong[entry[0]] = 1
		if _, err := portFrom[Preferences](wrong); err == nil {
			t.Errorf("%s = 1 reads", entry[0])
		}
	}
	if _, ok := ParseTouchFourteenKeyStyle("comma_period"); ok {
		t.Error("comma_period is not a fourteen-key style")
	}
	if _, ok := ParseTouchNineKeyStyle("long_space"); ok {
		t.Error("long_space is not a nine-key style")
	}
	wrong := portCloneObject(legacy)
	wrong["touch_number_row"] = "true"
	if _, err := portFrom[Preferences](wrong); err == nil {
		t.Error("a string touch_number_row reads")
	}
}

func TestPortASymbolFirstAndNumberPadSpace(t *testing.T) {
	// rust: preferences/tests.rs::symbol_first_and_number_pad_space_default_to_each_hosts_keyboard_and_are_not_written
	defaults := DefaultPreferences()
	if defaults.TouchTwentySixSymbolFirst || defaults.TouchNumberPadSpace != TouchNumberPadSpacePlatformDefault {
		t.Error("symbol first defaults off and the number pad space to the platform default")
	}
	written := portObject(t, defaults)
	for _, key := range []string{"touch_twenty_six_symbol_first", "touch_number_pad_space"} {
		if portHas(written, key) {
			t.Errorf("%s is written", key)
		}
	}

	// An old document without the two keys reads their defaults and is not rewritten.
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	loaded := portLoad(t, store).Preferences
	if loaded.TouchTwentySixSymbolFirst || loaded.TouchNumberPadSpace != TouchNumberPadSpacePlatformDefault {
		t.Error("the legacy document reads the defaults")
	}
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}
	// A chosen value is stored and read back in its wire form.
	revision := portLoad(t, store).Revision
	for _, space := range []TouchNumberPadSpace{TouchNumberPadSpaceRightColumn, TouchNumberPadSpaceAfterZero, TouchNumberPadSpaceBeforeZero} {
		configured := DefaultPreferences()
		configured.TouchTwentySixSymbolFirst = true
		configured.TouchNumberPadSpace = space
		revision = portSave(t, store, revision, configured).Revision
		loaded := portLoad(t, store).Preferences
		portExpectEqual(t, loaded, configured, space.String())
		written := portObject(t, loaded)
		if written["touch_twenty_six_symbol_first"] != true || written["touch_number_pad_space"] != space.String() {
			t.Errorf("%v: written %v %v", space, written["touch_twenty_six_symbol_first"], written["touch_number_pad_space"])
		}
	}
}

func TestPortANumberPadSpaceWireStrings(t *testing.T) {
	// rust: preferences/tests.rs::number_pad_space_wire_strings_are_pinned_and_unknown_strings_read_as_the_platform_default
	for space, wire := range map[TouchNumberPadSpace]string{
		TouchNumberPadSpacePlatformDefault: "platform_default", TouchNumberPadSpaceRightColumn: "right_column", TouchNumberPadSpaceAfterZero: "after_zero", TouchNumberPadSpaceBeforeZero: "before_zero",
	} {
		portAWireString(t, space, wire, ParseTouchNumberPadSpace)
	}
	if _, ok := ParseTouchNumberPadSpace("space_in_grid"); ok {
		t.Error("space_in_grid parses")
	}

	legacy := portObject(t, DefaultPreferences())
	document := portCloneObject(legacy)
	document["touch_number_pad_space"] = "space_in_grid"
	portExpectEqual(t, portMust[Preferences](t, document), DefaultPreferences(), "an unknown space")
	wrong := portCloneObject(legacy)
	wrong["touch_number_pad_space"] = 1
	if _, err := portFrom[Preferences](wrong); err == nil {
		t.Error("a number touch_number_pad_space reads")
	}
	wrong = portCloneObject(legacy)
	wrong["touch_twenty_six_symbol_first"] = "true"
	if _, err := portFrom[Preferences](wrong); err == nil {
		t.Error("a string touch_twenty_six_symbol_first reads")
	}
}

func TestPortANineKeySidebarDefaults(t *testing.T) {
	// rust: preferences/tests.rs::nine_key_sidebar_symbols_default_to_each_hosts_table_and_are_not_written
	defaults := DefaultPreferences()
	if len(defaults.TouchNineKeySidebarSymbols) != 0 || len(defaults.TouchNineKeyDigitSidebarSymbols) != 0 {
		t.Error("the sidebars default to empty")
	}
	written := portObject(t, defaults)
	for _, key := range []string{"touch_nine_key_sidebar_symbols", "touch_nine_key_digit_sidebar_symbols"} {
		if portHas(written, key) {
			t.Errorf("%s is written", key)
		}
	}

	// An old document without the two keys reads empty tables and is not rewritten.
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	loaded := portLoad(t, store).Preferences
	if len(loaded.TouchNineKeySidebarSymbols) != 0 || len(loaded.TouchNineKeyDigitSidebarSymbols) != 0 {
		t.Error("the legacy document reads empty tables")
	}
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}

	// Custom tables are stored in order; writing the empty table back (restoring the default) removes the keys again.
	revision := portLoad(t, store).Revision
	configured := DefaultPreferences()
	configured.TouchNineKeySidebarSymbols = portStrings("，", "……", ":-)", "😀")
	configured.TouchNineKeyDigitSidebarSymbols = portStrings("=", "（）", "+")
	revision = portSave(t, store, revision, configured).Revision
	loaded = portLoad(t, store).Preferences
	portExpectEqual(t, loaded, configured, "load")
	written = portObject(t, loaded)
	if !portSameJSON(t, written["touch_nine_key_sidebar_symbols"], []string{"，", "……", ":-)", "😀"}) {
		t.Errorf("sidebar %v", written["touch_nine_key_sidebar_symbols"])
	}
	if !portSameJSON(t, written["touch_nine_key_digit_sidebar_symbols"], []string{"=", "（）", "+"}) {
		t.Errorf("digit sidebar %v", written["touch_nine_key_digit_sidebar_symbols"])
	}
	portSave(t, store, revision, DefaultPreferences())
	raw := portDisk(t, store)
	if portHas(raw, "preferences", "touch_nine_key_sidebar_symbols") || portHas(raw, "preferences", "touch_nine_key_digit_sidebar_symbols") {
		t.Error("the default tables are left out of the file")
	}
}

func TestPortAOneHandedSidePanelDefaults(t *testing.T) {
	// rust: preferences/tests.rs::one_handed_side_panel_defaults_off_and_is_not_written
	defaults := DefaultPreferences()
	if defaults.TouchOneHandedSidePanel != TouchOneHandedSidePanelOff {
		t.Errorf("default %v", defaults.TouchOneHandedSidePanel)
	}
	if portHas(portObject(t, defaults), "touch_one_handed_side_panel") {
		t.Error("touch_one_handed_side_panel is written")
	}

	// An old document without the key reads off and is not rewritten.
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	if got := portLoad(t, store).Preferences.TouchOneHandedSidePanel; got != TouchOneHandedSidePanelOff {
		t.Errorf("legacy reads %v", got)
	}
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}

	// The number pad is stored in its wire form; back to off removes the key.
	revision := portLoad(t, store).Revision
	configured := DefaultPreferences()
	configured.TouchOneHandedSidePanel = TouchOneHandedSidePanelNumberPad
	revision = portSave(t, store, revision, configured).Revision
	loaded := portLoad(t, store).Preferences
	portExpectEqual(t, loaded, configured, "load")
	if got := portObject(t, loaded)["touch_one_handed_side_panel"]; got != "number_pad" {
		t.Errorf("written %v", got)
	}
	portSave(t, store, revision, DefaultPreferences())
	if portHas(portObject(t, portLoad(t, store).Preferences), "touch_one_handed_side_panel") {
		t.Error("off is left out again")
	}
}

func TestPortAOneHandedSidePanelWireStrings(t *testing.T) {
	// rust: preferences/tests.rs::one_handed_side_panel_wire_strings_are_pinned_and_unknown_strings_are_kept
	for _, entry := range []struct {
		panel TouchOneHandedSidePanel
		wire  string
	}{{TouchOneHandedSidePanelOff, "off"}, {TouchOneHandedSidePanelNumberPad, "number_pad"}} {
		portAWireString(t, entry.panel, entry.wire, nil)
		if got := TouchOneHandedSidePanelFromWire(entry.wire); got != entry.panel {
			t.Errorf("from_wire(%q) = %v", entry.wire, got)
		}
	}
	// A text editing panel added later is unknown to today's version: its wire form is kept and hosts draw it as off.
	newer := TouchOneHandedSidePanelFromWire("text_edit")
	if !newer.IsUnknown() || newer.String() != "text_edit" {
		t.Errorf("newer %v unknown %v", newer, newer.IsUnknown())
	}

	legacy := portObject(t, DefaultPreferences())
	document := portCloneObject(legacy)
	document["touch_one_handed_side_panel"] = "text_edit"
	read := portMust[Preferences](t, document)
	if read.TouchOneHandedSidePanel != newer {
		t.Errorf("read %v", read.TouchOneHandedSidePanel)
	}
	wrong := portCloneObject(legacy)
	wrong["touch_one_handed_side_panel"] = true
	if _, err := portFrom[Preferences](wrong); err == nil {
		t.Error("a boolean side panel reads")
	}

	// Read by an older version and saved again, the newer version's value is not lost.
	store := portStore(t)
	revision := portLoad(t, store).Revision
	portSave(t, store, revision, read)
	if got := portObject(t, portLoad(t, store).Preferences)["touch_one_handed_side_panel"]; got != "text_edit" {
		t.Errorf("after a save %v", got)
	}
}

func TestPortALanguageKeySideDefaults(t *testing.T) {
	// rust: preferences/tests.rs::language_key_side_defaults_to_the_right_and_is_not_written
	defaults := DefaultPreferences()
	if defaults.TouchLanguageKeySide != TouchLanguageKeyRight {
		t.Errorf("default %v", defaults.TouchLanguageKeySide)
	}
	if portHas(portObject(t, defaults), "touch_language_key_side") {
		t.Error("touch_language_key_side is written")
	}

	// An old document without the key reads the right and is not rewritten.
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	if got := portLoad(t, store).Preferences.TouchLanguageKeySide; got != TouchLanguageKeyRight {
		t.Errorf("legacy reads %v", got)
	}
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}

	// The left is stored in its wire form; back to the right removes the key.
	revision := portLoad(t, store).Revision
	left := DefaultPreferences()
	left.TouchLanguageKeySide = TouchLanguageKeyLeft
	revision = portSave(t, store, revision, left).Revision
	loaded := portLoad(t, store).Preferences
	portExpectEqual(t, loaded, left, "load")
	if got := portObject(t, loaded)["touch_language_key_side"]; got != "left" {
		t.Errorf("written %v", got)
	}
	portSave(t, store, revision, DefaultPreferences())
	portExpectEqual(t, portLoad(t, store).Preferences, DefaultPreferences(), "back to the right")
	if onDisk := portRead(t, store.Path()); bytes.Contains(onDisk, []byte("touch_language_key_side")) {
		t.Errorf("%s", onDisk)
	}
}

func TestPortALanguageKeySideWireStrings(t *testing.T) {
	// rust: preferences/tests.rs::language_key_side_wire_strings_are_pinned_and_unknown_strings_read_as_the_right
	portAWireString(t, TouchLanguageKeyRight, "right", ParseTouchLanguageKeySide)
	portAWireString(t, TouchLanguageKeyLeft, "left", ParseTouchLanguageKeySide)
	for _, unknown := range []string{"before_space", "Left", ""} {
		if _, ok := ParseTouchLanguageKeySide(unknown); ok {
			t.Errorf("%q parses", unknown)
		}
	}

	// A document writing right is the default; an unknown side reads as the right rather than failing the whole document.
	legacy := portObject(t, DefaultPreferences())
	for _, stored := range []string{"right", "before_space"} {
		document := portCloneObject(legacy)
		document["touch_language_key_side"] = stored
		portExpectEqual(t, portMust[Preferences](t, document), DefaultPreferences(), stored)
	}
	document := portCloneObject(legacy)
	document["touch_language_key_side"] = "left"
	if got := portMust[Preferences](t, document).TouchLanguageKeySide; got != TouchLanguageKeyLeft {
		t.Errorf("left reads %v", got)
	}
	for _, wrongType := range []any{true, 1} {
		wrong := portCloneObject(legacy)
		wrong["touch_language_key_side"] = wrongType
		if _, err := portFrom[Preferences](wrong); err == nil {
			t.Errorf("%v reads", wrongType)
		}
	}
}

func TestPortANineKeySwipeDigitsDefaults(t *testing.T) {
	// rust: preferences/tests.rs::nine_key_swipe_digits_defaults_to_off_is_not_written_and_round_trips
	defaults := DefaultPreferences()
	if defaults.TouchNineKeySwipeDigits != TouchNineKeySwipeOff {
		t.Errorf("default %v", defaults.TouchNineKeySwipeDigits)
	}
	if portHas(portObject(t, defaults), "touch_nine_key_swipe_digits") {
		t.Error("touch_nine_key_swipe_digits is written")
	}

	// An old document without the key reads off and is not rewritten.
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	if got := portLoad(t, store).Preferences.TouchNineKeySwipeDigits; got != TouchNineKeySwipeOff {
		t.Errorf("legacy reads %v", got)
	}
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}

	// A chosen direction is stored in its wire form; back to off it is no longer written.
	revision := portLoad(t, store).Revision
	for _, swipe := range []TouchNineKeySwipeDigits{TouchNineKeySwipeUp, TouchNineKeySwipeDown} {
		configured := DefaultPreferences()
		configured.TouchNineKeySwipeDigits = swipe
		revision = portSave(t, store, revision, configured).Revision
		portExpectEqual(t, portLoad(t, store).Preferences, configured, swipe.String())
		if got := portAt(portDisk(t, store), "preferences", "touch_nine_key_swipe_digits"); got != swipe.String() {
			t.Errorf("%v: on disk %v", swipe, got)
		}
	}
	portSave(t, store, revision, DefaultPreferences())
	if portHas(portDisk(t, store), "preferences", "touch_nine_key_swipe_digits") {
		t.Error("off is left out of the file")
	}
}

func TestPortANineKeySwipeDigitsWireStrings(t *testing.T) {
	// rust: preferences/tests.rs::nine_key_swipe_digits_wire_strings_are_pinned_and_unknown_strings_read_as_off
	for swipe, wire := range map[TouchNineKeySwipeDigits]string{TouchNineKeySwipeOff: "off", TouchNineKeySwipeUp: "up", TouchNineKeySwipeDown: "down"} {
		portAWireString(t, swipe, wire, ParseTouchNineKeySwipeDigits)
	}
	for _, unknown := range []string{"left", "Up"} {
		if _, ok := ParseTouchNineKeySwipeDigits(unknown); ok {
			t.Errorf("%q parses", unknown)
		}
	}

	legacy := portObject(t, DefaultPreferences())
	document := portCloneObject(legacy)
	document["touch_nine_key_swipe_digits"] = "both_ways"
	portExpectEqual(t, portMust[Preferences](t, document), DefaultPreferences(), "an unknown direction")
	wrong := portCloneObject(legacy)
	wrong["touch_nine_key_swipe_digits"] = true
	if _, err := portFrom[Preferences](wrong); err == nil {
		t.Error("a boolean reads")
	}
}

func TestPortAFourteenKeyLetterWidthsDefaults(t *testing.T) {
	// rust: preferences/tests.rs::fourteen_key_letter_widths_default_to_equal_and_are_not_written
	defaults := DefaultPreferences()
	if defaults.TouchFourteenKeyLetterWidths != TouchFourteenKeyWidthsEqual {
		t.Errorf("default %v", defaults.TouchFourteenKeyLetterWidths)
	}
	if portHas(portObject(t, defaults), "touch_fourteen_key_letter_widths") {
		t.Error("touch_fourteen_key_letter_widths is written")
	}

	// An old document without the key reads equal widths and is not rewritten.
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	if got := portLoad(t, store).Preferences.TouchFourteenKeyLetterWidths; got != TouchFourteenKeyWidthsEqual {
		t.Errorf("legacy reads %v", got)
	}
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}

	// Varied widths are stored in their wire form; back to equal removes the key.
	revision := portLoad(t, store).Revision
	varied := DefaultPreferences()
	varied.TouchFourteenKeyLetterWidths = TouchFourteenKeyWidthsVaried
	revision = portSave(t, store, revision, varied).Revision
	loaded := portLoad(t, store).Preferences
	portExpectEqual(t, loaded, varied, "load")
	if got := portObject(t, loaded)["touch_fourteen_key_letter_widths"]; got != "varied" {
		t.Errorf("written %v", got)
	}
	portSave(t, store, revision, DefaultPreferences())
	portExpectEqual(t, portLoad(t, store).Preferences, DefaultPreferences(), "back to equal")
	if onDisk := portRead(t, store.Path()); bytes.Contains(onDisk, []byte("touch_fourteen_key_letter_widths")) {
		t.Errorf("%s", onDisk)
	}
}

func TestPortAFourteenKeyLetterWidthsWireStrings(t *testing.T) {
	// rust: preferences/tests.rs::fourteen_key_letter_widths_wire_strings_are_pinned_and_unknown_strings_read_as_equal
	portAWireString(t, TouchFourteenKeyWidthsEqual, "equal", ParseTouchFourteenKeyLetterWidths)
	portAWireString(t, TouchFourteenKeyWidthsVaried, "varied", ParseTouchFourteenKeyLetterWidths)
	for _, unknown := range []string{"equal_indented", "Varied", ""} {
		if _, ok := ParseTouchFourteenKeyLetterWidths(unknown); ok {
			t.Errorf("%q parses", unknown)
		}
	}

	// A document writing equal is the default; unknown widths read as equal rather than failing the whole document.
	legacy := portObject(t, DefaultPreferences())
	for _, stored := range []string{"equal", "equal_indented"} {
		document := portCloneObject(legacy)
		document["touch_fourteen_key_letter_widths"] = stored
		portExpectEqual(t, portMust[Preferences](t, document), DefaultPreferences(), stored)
	}
	document := portCloneObject(legacy)
	document["touch_fourteen_key_letter_widths"] = "varied"
	if got := portMust[Preferences](t, document).TouchFourteenKeyLetterWidths; got != TouchFourteenKeyWidthsVaried {
		t.Errorf("varied reads %v", got)
	}
	for _, wrongType := range []any{true, 0.75} {
		wrong := portCloneObject(legacy)
		wrong["touch_fourteen_key_letter_widths"] = wrongType
		if _, err := portFrom[Preferences](wrong); err == nil {
			t.Errorf("%v reads", wrongType)
		}
	}
}

func TestPortAJapaneseToggleInputPersistsDisabled(t *testing.T) {
	// rust: preferences/tests.rs::japanese_toggle_input_persists_disabled
	value := portObject(t, DefaultPreferences())
	value["touch_japanese_toggle_input"] = false
	disabled := portMust[Preferences](t, value)
	store := portStore(t)
	saved := portSave(t, store, 0, disabled)
	if got := portObject(t, saved.Preferences)["touch_japanese_toggle_input"]; got != false {
		t.Errorf("saved %v", got)
	}
	if got := portObject(t, portLoad(t, store).Preferences)["touch_japanese_toggle_input"]; got != false {
		t.Errorf("loaded %v", got)
	}
}

func TestPortAAndroidTextTrackpadDefaults(t *testing.T) {
	// rust: preferences/tests.rs::android_text_trackpad_defaults_and_legacy_documents_agree
	defaults := portObject(t, DefaultPreferences())
	want := map[string]any{
		"enabled": false, "hold_to_open": false, "horizontal_dp": 12,
		"vertical_dp": 28, "tap_selection": true, "haptics": true,
		"trail": true, "magnifier": true,
	}
	if !portSameJSON(t, defaults["android_text_trackpad"], want) {
		t.Errorf("default %v", defaults["android_text_trackpad"])
	}
	legacy := portCloneObject(defaults)
	delete(legacy, "android_text_trackpad")
	restored := portMust[Preferences](t, legacy)
	if !portSameJSON(t, restored, defaults) {
		t.Error("a document without the section reads the defaults")
	}
}

func TestPortAAndroidTextTrackpadValidates(t *testing.T) {
	// rust: preferences/tests.rs::android_text_trackpad_validates_ranges_and_persists_all_options
	document := portObject(t, DefaultPreferences())
	document["android_text_trackpad"] = map[string]any{
		"enabled": true, "hold_to_open": true, "horizontal_dp": 4,
		"vertical_dp": 96, "tap_selection": false, "haptics": false,
		"trail": false, "magnifier": false,
	}
	store := portStore(t)
	preferences := portMust[Preferences](t, document)
	saved := portSave(t, store, 0, preferences)
	if !portSameJSON(t, portLoad(t, store).Preferences, document) {
		t.Error("every option round-trips")
	}
	for _, entry := range []struct {
		key     string
		invalid int
	}{{"horizontal_dp", 3}, {"horizontal_dp", 49}, {"vertical_dp", 7}, {"vertical_dp", 97}} {
		invalidDocument := portCloneObject(document)
		invalidDocument["android_text_trackpad"].(map[string]any)[entry.key] = entry.invalid
		invalidPreferences := portMust[Preferences](t, invalidDocument)
		if invalidPreferences.Validate() == nil {
			t.Errorf("%s: %d validates", entry.key, entry.invalid)
		}
	}
	for _, invalid := range []any{"true", 0, nil} {
		document["android_text_trackpad"].(map[string]any)["enabled"] = invalid
		if _, err := portFrom[Preferences](document); err == nil {
			t.Errorf("enabled = %v reads", invalid)
		}
	}
	if _, err := store.RestoreDefaults(saved.Revision); err != nil {
		t.Fatal(err)
	}
	portExpectEqual(t, portLoad(t, store).Preferences, DefaultPreferences(), "restored")
}

func TestPortABackspaceRevertsSelection(t *testing.T) {
	// rust: preferences/tests.rs::backspace_selection_preference_keeps_legacy_default_and_persists_disabled
	defaults := DefaultPreferences()
	if !defaults.BackspaceRevertsSelection {
		t.Error("defaults on")
	}
	legacy := portObject(t, defaults)
	if portHas(legacy, "backspace_reverts_selection") {
		t.Error("left out while on")
	}
	if !portMust[Preferences](t, legacy).BackspaceRevertsSelection {
		t.Error("missing reads on")
	}
	malformed := portCloneObject(legacy)
	malformed["backspace_reverts_selection"] = "false"
	if _, err := portFrom[Preferences](malformed); err == nil {
		t.Error("a string reads")
	}

	store := portStore(t)
	disabled := defaults
	disabled.BackspaceRevertsSelection = false
	saved := portSave(t, store, 0, disabled)
	if saved.Preferences.BackspaceRevertsSelection || portLoad(t, store).Preferences.BackspaceRevertsSelection {
		t.Error("off is kept")
	}
	if got := portObject(t, saved.Preferences)["backspace_reverts_selection"]; got != false {
		t.Errorf("written %v", got)
	}
}

func TestPortACaretEditSuffix(t *testing.T) {
	// rust: preferences/tests.rs::caret_edit_suffix_defaults_off_and_persists_when_enabled
	defaults := DefaultPreferences()
	if defaults.CaretEditSuffix {
		t.Error("defaults off")
	}
	legacy := portObject(t, defaults)
	if portHas(legacy, "caret_edit_suffix") {
		t.Error("left out while off")
	}
	if portMust[Preferences](t, legacy).CaretEditSuffix {
		t.Error("missing reads off")
	}
	malformed := portCloneObject(legacy)
	malformed["caret_edit_suffix"] = "true"
	if _, err := portFrom[Preferences](malformed); err == nil {
		t.Error("a string reads")
	}

	store := portStore(t)
	enabled := defaults
	enabled.CaretEditSuffix = true
	saved := portSave(t, store, 0, enabled)
	if !saved.Preferences.CaretEditSuffix || !portLoad(t, store).Preferences.CaretEditSuffix {
		t.Error("on is kept")
	}
	if got := portObject(t, saved.Preferences)["caret_edit_suffix"]; got != true {
		t.Errorf("written %v", got)
	}
	off := saved.Preferences
	off.CaretEditSuffix = false
	restored := portSave(t, store, saved.Revision, off)
	if portHas(portObject(t, restored.Preferences), "caret_edit_suffix") {
		t.Error("off is left out again")
	}
}
