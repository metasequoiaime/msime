package prefs

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"msime/core/base/sjson"
	"msime/core/edition"
)

// The store-free tests of crates/client-core/src/preferences/tests.rs whose subject is the document itself: defaults, field defaults, validation, restoring defaults, credentials and the diagnostic snapshot.

// preferencesPortKind fails unless err is a PreferencesError of kind want (0 for nil).
func preferencesPortKind(t *testing.T, err error, want PreferencesErrorKind, context string) {
	t.Helper()
	if got := PreferencesErrorKindOf(err); got != want || (want == 0) != (err == nil) {
		t.Errorf("%s: got %v (%v), want %v", context, got, err, want)
	}
}

// preferencesPortValue is serde_json::to_value of a document: its members as a tree.
func preferencesPortValue(t *testing.T, p Preferences) map[string]any {
	t.Helper()
	tree, err := preferencesExactTree([]byte(sectionsInputTestJSON(t, p)))
	if err != nil {
		t.Fatal(err)
	}
	return tree.(map[string]any)
}

// preferencesPortRead is serde_json::from_value::<Preferences> of a tree.
func preferencesPortRead(value map[string]any) (Preferences, error) {
	encoded, err := sjson.Marshal(value)
	if err != nil {
		return Preferences{}, err
	}
	var p Preferences
	err = sjson.Unmarshal(encoded, &p)
	return p, err
}

func TestPreferencesPortQuanpinShiftDefault(t *testing.T) {
	// rust: preferences/tests.rs::quanpin_touch_shift_defaults_on_and_legacy_false_remains_off
	defaults := DefaultPreferences()
	if !defaults.TouchQuanpinShift {
		t.Fatal("touch_quanpin_shift defaults on")
	}
	document := preferencesPortValue(t, defaults)
	if _, ok := document["touch_quanpin_shift"]; ok {
		t.Fatal("touch_quanpin_shift is left out while on")
	}
	restored, err := preferencesPortRead(document)
	if err != nil || !restored.TouchQuanpinShift {
		t.Fatalf("a document without it reads as on: %v", err)
	}
	document["touch_quanpin_shift"] = false
	off, err := preferencesPortRead(document)
	if err != nil || off.TouchQuanpinShift {
		t.Fatalf("an explicit false stays off: %v", err)
	}
}

func TestPreferencesPortAdaptiveCandidateSettings(t *testing.T) {
	// rust: preferences/tests.rs::adaptive_candidate_settings_defaults_round_trip_and_validate
	value := preferencesPortValue(t, DefaultPreferences())
	for _, key := range []string{"candidate_count_mode", "candidate_max_width", "candidate_columns"} {
		delete(value, key)
	}
	p, err := preferencesPortRead(value)
	if err != nil {
		t.Fatal(err)
	}
	if p.CandidateCountMode != CandidateCountFixed || p.CandidateMaxWidth != 420 || p.CandidateColumns != 6 {
		t.Fatalf("missing adaptive settings read as fixed, 420, 6: %v %d %d", p.CandidateCountMode, p.CandidateMaxWidth, p.CandidateColumns)
	}
	p.CandidateCountMode = CandidateCountAdaptive
	p.CandidateMaxWidth = 600
	p.CandidateColumns = 8
	written := sectionsInputTestJSON(t, p)
	if again := sectionsInputTestJSON(t, preferencesTestDecode(t, written)); again != written {
		t.Fatal("adaptive settings do not round-trip")
	}
	for _, width := range []uint16{159, 1201} {
		p.CandidateMaxWidth = width
		preferencesPortKind(t, p.Validate(), PreferencesInvalidAdaptiveCandidateLayout, strconv.Itoa(int(width)))
	}
	p.CandidateMaxWidth = 400
	for _, columns := range []uint8{0, 11} {
		p.CandidateColumns = columns
		preferencesPortKind(t, p.Validate(), PreferencesInvalidAdaptiveCandidateLayout, strconv.Itoa(int(columns)))
	}
	for _, width := range []uint16{160, 1200} {
		for _, columns := range []uint8{1, 10} {
			p.CandidateMaxWidth, p.CandidateColumns = width, columns
			preferencesPortKind(t, p.Validate(), 0, "bounds")
		}
	}
}

func TestPreferencesPortNineKeySidebarNormalize(t *testing.T) {
	// rust: preferences/tests.rs::nine_key_sidebar_symbols_normalize_item_by_item
	got := NormalizeNineKeySidebarSymbols([]string{" ， ", "", "  ", "a b", "　", "\u0007", "。\u0000", "12345", "……", "，", ":-)", "👍🏽", "👨‍👩‍👧"})
	if want := []string{"，", "……", ":-)", "👍🏽"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := NormalizeNineKeySidebarSymbols([]string{"abcd", "abcde"}); !slices.Equal(got, []string{"abcd"}) {
		t.Errorf("four code points stay: %q", got)
	}
	if got := NormalizeNineKeySidebarSymbols([]string{"", "toolong"}); len(got) != 0 {
		t.Errorf("got %q", got)
	}
	var many []string
	for i := range 40 {
		many = append(many, strconv.Itoa(i))
	}
	if got := NormalizeNineKeySidebarSymbols(many); !slices.Equal(got, many[:NineKeySidebarMaxSymbols]) {
		t.Errorf("at most thirty: %q", got)
	}
	var wide []string
	for i := range 25 {
		wide = append(wide, strings.Repeat(string(rune(0x1F600+i)), 4))
	}
	normalized := NormalizeNineKeySidebarSymbols(wide)
	if !slices.Equal(normalized, wide[:22]) {
		t.Errorf("200 UTF-16 units: %d items", len(normalized))
	}
	text := FormatNineKeySidebarSymbols(normalized)
	if units := len(utf16.Encode([]rune(text))); units != 22*8+21 || units > NineKeySidebarMaxTextUTF16 {
		t.Errorf("%d units", units)
	}
	if got := ParseNineKeySidebarSymbols(" ，　。\t？  ， toolong "); !slices.Equal(got, []string{"，", "。", "？"}) {
		t.Errorf("parse: %q", got)
	}
	if got := ParseNineKeySidebarSymbols(""); len(got) != 0 {
		t.Errorf("parse empty: %q", got)
	}
	if got := FormatNineKeySidebarSymbols([]string{"，", "……", ":-)"}); got != "， …… :-)" {
		t.Errorf("format: %q", got)
	}
	if got := FormatNineKeySidebarSymbols(nil); got != "" {
		t.Errorf("format empty: %q", got)
	}
}

func TestPreferencesPortNineKeySidebarReadAndValidate(t *testing.T) {
	// rust: preferences/tests.rs::nine_key_sidebar_symbols_read_tolerantly_and_validate_strictly
	legacy := preferencesPortValue(t, DefaultPreferences())
	document := preferencesPortValue(t, DefaultPreferences())
	document["touch_nine_key_sidebar_symbols"] = []any{"？", uint64(1), nil, "toolong", "？", []any{"！"}, "！"}
	document["touch_nine_key_digit_sidebar_symbols"] = []any{true, "toolong"}
	read, err := preferencesPortRead(document)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(read.TouchNineKeySidebarSymbols, []string{"？", "！"}) || len(read.TouchNineKeyDigitSidebarSymbols) != 0 {
		t.Errorf("read %q %q", read.TouchNineKeySidebarSymbols, read.TouchNineKeyDigitSidebarSymbols)
	}
	preferencesPortKind(t, read.Validate(), 0, "tolerantly read")
	for _, wrong := range []any{"， 。", uint64(1), map[string]any{}} {
		for _, key := range []string{"touch_nine_key_sidebar_symbols", "touch_nine_key_digit_sidebar_symbols"} {
			document := preferencesPortCopy(legacy)
			document[key] = wrong
			if _, err := preferencesPortRead(document); err == nil {
				t.Errorf("%s: %v reads", key, wrong)
			}
		}
	}
	var thirtyOne []string
	for i := range 31 {
		thirtyOne = append(thirtyOne, strconv.Itoa(i))
	}
	for _, symbols := range [][]string{{"，", "，"}, {" ，"}, {""}, {"toolong"}, thirtyOne} {
		for _, digits := range []bool{false, true} {
			p := DefaultPreferences()
			if digits {
				p.TouchNineKeyDigitSidebarSymbols = symbols
			} else {
				p.TouchNineKeySidebarSymbols = symbols
			}
			preferencesPortKind(t, p.Validate(), PreferencesInvalidTouchNineKeySidebarSymbols, strings.Join(symbols, "|"))
		}
	}
}

// preferencesPortCopy is a shallow copy of a document tree.
func preferencesPortCopy(value map[string]any) map[string]any {
	copied := make(map[string]any, len(value))
	for key, member := range value {
		copied[key] = member
	}
	return copied
}

func TestPreferencesPortCandidateTranslationFontSize(t *testing.T) {
	// rust: preferences/tests.rs::candidate_translation_font_size_is_optional_bounded_and_round_trips
	document := preferencesPortValue(t, DefaultPreferences())
	if _, ok := document["candidate_translation_font_size"]; ok {
		t.Fatal("left out while unset")
	}
	for _, size := range []uint64{12, 21, 32} {
		document["candidate_translation_font_size"] = size
		p, err := preferencesPortRead(document)
		if err != nil {
			t.Fatal(err)
		}
		preferencesPortKind(t, p.Validate(), 0, strconv.Itoa(int(size)))
		if written := preferencesPortValue(t, p)["candidate_translation_font_size"]; written != size {
			t.Errorf("%d written as %v", size, written)
		}
	}
	for _, size := range []uint64{0, 11, 33, 255} {
		document["candidate_translation_font_size"] = size
		p, err := preferencesPortRead(document)
		if err != nil {
			t.Fatal(err)
		}
		preferencesPortKind(t, p.Validate(), PreferencesInvalidCandidateFontSize, strconv.Itoa(int(size)))
	}
	document["candidate_translation_font_size"] = nil
	p, err := preferencesPortRead(document)
	if err != nil {
		t.Fatal(err)
	}
	preferencesPortKind(t, p.Validate(), 0, "null")
	if _, ok := preferencesPortValue(t, p)["candidate_translation_font_size"]; ok {
		t.Error("null reads as unset and is left out")
	}
}

func TestPreferencesPortToggleHotkeysUnparseable(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkeys_reject_unparseable_values
	for _, bad := range []string{"Ctrl+", "Ctrl+Alt+Shift", "Ctrl+Banana", "Period+Ctrl"} {
		p := DefaultPreferences()
		p.Keybindings.TogglePunctuation = bad
		preferencesPortKind(t, p.Validate(), PreferencesInvalidToggleHotkey, bad)
	}
}

func TestPreferencesPortToggleHotkeysSameChord(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkeys_reject_two_bindings_for_the_same_chord
	p := DefaultPreferences()
	p.Keybindings.TogglePunctuation = "control+shift+keye"
	preferencesPortKind(t, p.Validate(), PreferencesConflictingToggleHotkeys, "english candidates")
	p.Keybindings.TogglePunctuation = "Shift+Ctrl+Space"
	preferencesPortKind(t, p.Validate(), PreferencesConflictingToggleHotkeys, "full width")
}

func TestPreferencesPortToggleHotkeysOwnedChords(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkeys_reject_chords_owned_by_enabled_switches
	for _, text := range []string{"Ctrl+Shift+KeyF", "Ctrl+Space", "Ctrl+Alt+Space", "Ctrl+F9", "Ctrl+Shift+F9", "Ctrl+Alt+Shift+KeyC"} {
		p := DefaultPreferences()
		p.Keybindings.TogglePunctuation = text
		preferencesPortKind(t, p.Validate(), PreferencesConflictingToggleHotkeys, text)
	}
	p := DefaultPreferences()
	p.Keybindings.TogglePunctuation = "Ctrl+Shift+KeyF"
	p.Keybindings.ToggleCharacterSetCtrlShiftF = false
	preferencesPortKind(t, p.Validate(), 0, "switch off")
}

func TestPreferencesPortToggleHotkeysAllEmpty(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkeys_all_empty_disables_every_toggle
	p := DefaultPreferences()
	p.Keybindings.ToggleEnglishCandidates = ""
	p.Keybindings.ToggleFullWidth = ""
	p.Keybindings.TogglePunctuation = ""
	preferencesPortKind(t, p.Validate(), 0, "all empty")
	if _, ok := p.Keybindings.EnglishCandidatesChord(); ok {
		t.Error("an empty binding has no chord")
	}
}

func TestPreferencesPortToggleShiftSpace(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkey_shift_space_follows_language_switch
	keybindings := DefaultKeybindingPreferences()
	for _, slot := range []ToggleHotkeySlot{ToggleSlotEnglishCandidates, ToggleSlotFullWidth, ToggleSlotPunctuation} {
		if _, rejection := keybindings.CheckToggleHotkey(slot, "Shift+Space", false); rejection == nil || rejection.Invalid != nil {
			t.Errorf("%v: Shift+Space conflicts, got %v", slot, rejection)
		}
	}
	p := DefaultPreferences()
	p.Keybindings.TogglePunctuation = "Shift+Space"
	if p.Validate() == nil {
		t.Error("Shift+Space is taken while the language switch is on")
	}
	keybindings.SwitchLanguageShift = false
	if spelling, rejection := keybindings.CheckToggleHotkey(ToggleSlotPunctuation, "Shift+Space", false); rejection != nil || spelling != "Shift+Space" {
		t.Errorf("got %q %v", spelling, rejection)
	}
	p.Keybindings.SwitchLanguageShift = false
	preferencesPortKind(t, p.Validate(), 0, "switch off")
}

func TestPreferencesPortToggleMacosReserved(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkey_reserves_macos_width_and_screen_keyboard
	keys := DefaultKeybindingPreferences()
	for _, text := range []string{"Alt+Shift+KeyH", "Ctrl+Shift+Meta+KeyK"} {
		if _, rejection := keys.CheckToggleHotkey(ToggleSlotPunctuation, text, false); rejection == nil || rejection.Invalid != nil {
			t.Errorf("%s conflicts, got %v", text, rejection)
		}
		p := DefaultPreferences()
		p.Keybindings.TogglePunctuation = text
		if p.Validate() == nil {
			t.Errorf("%s does not validate", text)
		}
	}
	keys.ToggleFullwidthOptionShiftH = false
	if spelling, rejection := keys.CheckToggleHotkey(ToggleSlotPunctuation, "Alt+Shift+KeyH", false); rejection != nil || spelling != "Alt+Shift+KeyH" {
		t.Errorf("got %q %v", spelling, rejection)
	}
}

func TestPreferencesPortShippedDefaultsReachable(t *testing.T) {
	// rust: preferences/tests.rs::the_shipped_defaults_are_themselves_reachable
	defaults := DefaultPreferences()
	if !slices.Contains(ASRProviders[:], defaults.VoiceInput.ASRProvider) || !slices.Contains(PolishProviders[:], defaults.VoiceInput.PolishProvider) {
		t.Error("the default providers are listed")
	}
	preferencesPortKind(t, defaults.Validate(), 0, "defaults")
}

func TestPreferencesPortAIProviderAndLimit(t *testing.T) {
	// rust: preferences/tests.rs::ai_assistant_rejects_unknown_provider_and_invalid_candidate_limit
	p := DefaultPreferences()
	for _, provider := range AIProviders {
		p.AiAssistant.Provider = provider
		preferencesPortKind(t, p.Validate(), 0, provider)
	}
	p.AiAssistant.Provider = "unknown"
	preferencesPortKind(t, p.Validate(), PreferencesInvalidAiAssistant, "unknown")
	p.AiAssistant.Provider = "openai"
	p.AiAssistant.CandidateLimit = 11
	preferencesPortKind(t, p.Validate(), PreferencesInvalidAiAssistant, "limit 11")
}

func TestPreferencesPortCandidateColors(t *testing.T) {
	// rust: preferences/tests.rs::candidate_appearance_colors_accept_hex_and_reject_unsafe_values
	p := DefaultPreferences()
	colors := &p.CustomTheme.CandidateColors
	for _, check := range []struct {
		field **string
		kind  PreferencesErrorKind
	}{
		{&colors.Text, PreferencesInvalidCandidateTextColor},
		{&colors.Number, PreferencesInvalidCandidateNumberColor},
		{&colors.Accent, PreferencesInvalidCandidateAccentColor},
		{&colors.Selected, PreferencesInvalidCandidateSelectedColor},
		{&colors.SelectedText, PreferencesInvalidCandidateSelectedTextColor},
		{&colors.Hover, PreferencesInvalidCandidateHoverColor},
		{&colors.Surface, PreferencesInvalidCandidateSurfaceColor},
		{&colors.Border, PreferencesInvalidCandidateBorderColor},
	} {
		valid := "#12aBcD"
		*check.field = &valid
		preferencesPortKind(t, p.Validate(), 0, valid)
		for _, invalid := range []string{"#12345678", "#123", "red", "12aBcD"} {
			*check.field = &invalid
			preferencesPortKind(t, p.Validate(), check.kind, invalid)
		}
		*check.field = nil
	}
}

func TestPreferencesPortCandidateSkinIDs(t *testing.T) {
	// rust: preferences/tests.rs::custom_theme_candidate_skin_ids_are_safe_bounded_and_not_theme_ids
	p := DefaultPreferences()
	for _, skin := range []string{"fluent", "willow_green", "external.skin-1"} {
		p.CustomTheme.CandidateSkin = &skin
		preferencesPortKind(t, p.Validate(), 0, skin)
	}
	for _, skin := range []string{"", "-unsafe", "Upper", "../escape", strings.Repeat("a", 65), "system", "night", "custom"} {
		p.CustomTheme.CandidateSkin = &skin
		preferencesPortKind(t, p.Validate(), PreferencesInvalidCandidateSkin, skin)
	}
}

func TestPreferencesPortFontNameBudget(t *testing.T) {
	// rust: preferences/tests.rs::unicode_font_names_retain_utf8_byte_budget
	exact := strings.Repeat("字", 42) + "ab"
	if len(exact) != 128 {
		t.Fatalf("%d bytes", len(exact))
	}
	p := DefaultPreferences()
	p.CandidateFontFamily = exact
	p.CandidateFallbackFonts = []string{exact}
	preferencesPortKind(t, p.Validate(), 0, "128 bytes")
	for _, invalid := range []string{"", exact + "c", strings.Repeat("字", 43)} {
		p.CandidateFontFamily = invalid
		preferencesPortKind(t, p.Validate(), PreferencesInvalidCandidateFontFamily, invalid)
	}
}

func TestPreferencesPortFontNameControls(t *testing.T) {
	// rust: preferences/tests.rs::candidate_font_names_reject_control_characters
	for _, invalid := range []string{"Primary\nFont", "Primary\u007fFont", "Primary\u0085Font"} {
		p := DefaultPreferences()
		p.CandidateFontFamily = invalid
		preferencesPortKind(t, p.Validate(), PreferencesInvalidCandidateFontFamily, "family")
		p.CandidateFontFamily = preferencesDefaultCandidateFontFamily
		p.CandidateEnglishFont = &invalid
		preferencesPortKind(t, p.Validate(), PreferencesInvalidCandidateFontFamily, "english")
		p.CandidateEnglishFont = nil
		p.CandidateFallbackFonts = []string{invalid}
		preferencesPortKind(t, p.Validate(), PreferencesInvalidCandidateFontFamily, "fallback")
	}
}

func TestPreferencesPortTencentParameters(t *testing.T) {
	// rust: preferences/tests.rs::tencent_translation_rejects_unbounded_or_injected_parameters
	long := strings.Repeat("x", 4097)
	for _, c := range []struct{ id, key, region string }{
		{long, "", ""}, {"", long, ""}, {"bad id", "", ""}, {"", "bad\r\nkey", ""}, {"", "", strings.Repeat("x", 65)}, {"", "", "region\r\nheader"},
	} {
		p := DefaultPreferences()
		p.TencentTmt.SecretID, p.TencentTmt.SecretKey, p.TencentTmt.Region = c.id, c.key, c.region
		preferencesPortKind(t, p.Validate(), PreferencesInvalidTencentTmt, c.id+"|"+c.key+"|"+c.region)
	}
}

func TestPreferencesPortRestoringKeepsWhatCannotBeRetyped(t *testing.T) {
	// rust: preferences/tests.rs::restoring_defaults_keeps_what_cannot_be_retyped
	defaults := DefaultPreferences()
	edited := DefaultPreferences()
	edited.CandidatePageSize = 7
	edited.Learning = !defaults.Learning
	edited.Scheme = InputSchemeWubi
	edited.Keybindings.SwitchLanguageShift = false
	edited.FuzzyPinyin.Seeded = true
	edited.FuzzyPinyin.Enabled = true
	edited.VoiceInput.ASRProvider = "doubao"
	edited.VoiceInput.ASRToken = "fixture-asr-token"
	edited.VoiceInput.ASREndpoint = "https://asr.example.test/v1"
	edited.VoiceInput.ASRModelPath = "/Users/fixture/voice-models/sense-voice-small"
	edited.VoiceInput.ASRModelMirror = "https://mirror.example.test/"
	edited.VoiceInput.PolishToken = "fixture-polish-token"
	edited.VoiceInput.PolishEnabled = true
	edited.AiAssistant.Token = "fixture-ai-token"
	edited.AiAssistant.Enabled = !defaults.AiAssistant.Enabled
	edited.CustomTranslation.APIKey = "fixture-custom-key"
	edited.TencentTmt.SecretID = "fixture-tencent-id"
	edited.TencentTmt.SecretKey = "fixture-tencent-key"
	edited.Niutrans.AppID = "fixture-niutrans-app"
	edited.Niutrans.APIKey = "fixture-niutrans-key"
	edited.CloudClipboardRelay.URL = "https://relay.example.test/msime"
	edited.CloudClipboardRelay.Token = "fixture-relay-token"

	restored := edited.RestoredToDefaults()
	if restored.CandidatePageSize != defaults.CandidatePageSize || restored.Learning != defaults.Learning || restored.Scheme != defaults.Scheme ||
		restored.Keybindings.SwitchLanguageShift != defaults.Keybindings.SwitchLanguageShift || restored.FuzzyPinyin.Enabled != defaults.FuzzyPinyin.Enabled ||
		restored.VoiceInput.PolishEnabled || restored.AiAssistant.Enabled != defaults.AiAssistant.Enabled {
		t.Error("the settings are back")
	}
	preferencesPortKind(t, edited.Validate(), 0, "edited fixture")
	document := sectionsInputTestJSON(t, restored)
	for _, fixture := range []string{"fixture-asr-token", "fixture-polish-token", "fixture-ai-token", "fixture-custom-key", "fixture-tencent-id", "fixture-tencent-key", "fixture-niutrans-key", "fixture-relay-token"} {
		if !strings.Contains(document, fixture) {
			t.Errorf("%s did not survive a restore", fixture)
		}
	}
	if restored.VoiceInput.ASRProvider != "doubao" || restored.VoiceInput.ASREndpoint != "https://asr.example.test/v1" ||
		restored.VoiceInput.ASRModelPath != "/Users/fixture/voice-models/sense-voice-small" || restored.VoiceInput.ASRModelMirror != "https://mirror.example.test/" ||
		restored.CloudClipboardRelay.URL != "https://relay.example.test/msime" {
		t.Error("what addresses the same service travels with it")
	}
	if !restored.FuzzyPinyin.Seeded {
		t.Error("the seeding marker stays")
	}
	preferencesPortKind(t, restored.Validate(), 0, "restored")
	if again := sectionsInputTestJSON(t, restored.RestoredToDefaults()); again != document {
		t.Error("a restore is idempotent")
	}
}

func TestPreferencesPortPinyinEdition(t *testing.T) {
	// rust: preferences/tests.rs::pinyin_edition_narrows_the_touch_keyboard
	defaults := PreferencesForEdition(edition.ByID("pinyin"))
	if defaults.Scheme != InputSchemeQuanpin || defaults.LastChineseScheme != nil || defaults.WubiMixedPinyin {
		t.Errorf("pinyin defaults: %v %v %v", defaults.Scheme, defaults.LastChineseScheme, defaults.WubiMixedPinyin)
	}
	want := NewTouchKeyboardSchemeSet(TouchSchemeQuanpin, TouchSchemeNineKey, TouchSchemeXiaohe, TouchSchemeZiranma, TouchSchemeMicrosoft, TouchSchemeShoudao, TouchSchemeHandwriting)
	if defaults.TouchKeyboardSchemes.Enabled != want {
		t.Errorf("enabled %v, want %v", defaults.TouchKeyboardSchemes.Enabled, want)
	}
}

func TestPreferencesPortSplitKeyboardBounds(t *testing.T) {
	// rust: preferences/tests.rs::harmony_split_keyboard_threshold_and_gap_follow_the_android_bounds
	for _, threshold := range []uint16{480, 600, 620, 1000} {
		p := DefaultPreferences()
		p.TouchKeyboardSplitThreshold = threshold
		preferencesPortKind(t, p.Validate(), 0, strconv.Itoa(int(threshold)))
	}
	for _, gap := range []uint8{10, 25, 40} {
		p := DefaultPreferences()
		p.TouchKeyboardSplitGap = gap
		preferencesPortKind(t, p.Validate(), 0, strconv.Itoa(int(gap)))
	}
	for _, threshold := range []uint16{0, 460, 490, 1020} {
		p := DefaultPreferences()
		p.TouchKeyboardSplitThreshold = threshold
		preferencesPortKind(t, p.Validate(), PreferencesInvalidTouchKeyboardSplit, strconv.Itoa(int(threshold)))
	}
	for _, gap := range []uint8{0, 5, 12, 45} {
		p := DefaultPreferences()
		p.TouchKeyboardSplitGap = gap
		preferencesPortKind(t, p.Validate(), PreferencesInvalidTouchKeyboardSplit, strconv.Itoa(int(gap)))
	}
}

// preferencesPortNotCredentials is NOT_CREDENTIALS (preferences/tests.rs:9361-9398): members whose names look like credentials and are not.
var preferencesPortNotCredentials = []string{
	"custom_theme.keyboard", "custom_theme.keyboard.keyBackground", "custom_theme.keyboard.keyForeground", "custom_theme.keyboard.keyMaterial", "custom_theme.keyboard.keyOpacity", "custom_theme.keyboard.keyShape",
	"floating_toolbar.screen_keyboard", "keybindings", "keyboard_reranker_migrated", "quanpin_helpcode.trigger_key", "shuangpin_helpcode.trigger_key", "screen_keyboard_theme",
	"second_third_candidate.keys", "sentence_association.neural_keyboard", "touch_key_spacing_tenths", "touch_keyboard_height_adjustment", "touch_keyboard_layout", "touch_keyboard_schemes",
	"touch_keyboard_split", "touch_keyboard_split_gap", "touch_keyboard_split_portrait", "touch_keyboard_split_threshold", "touch_number_keypad_order", "touch_shuangpin_key_hints",
	"touch_twenty_six_key_number_layout", "voice_input.hotkey_ctrl_f9", "voice_input.hotkey_ctrl_win", "voice_input.hotkey_global", "voice_input.hotkey_hold_space_lock", "voice_input.hotkey_ralt",
	"voice_input.hotkey_rctrl_ralt", "word_character.keys",
}

// preferencesPortCredentialLikePaths is credential_like_paths (preferences/tests.rs:9400-9420): the paths of every member whose name contains token, key, secret or password.
func preferencesPortCredentialLikePaths(value any, prefix string, into *[]string) {
	object, ok := value.(map[string]any)
	if !ok {
		return
	}
	for key, child := range object {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		lower := preferencesASCIILower(key)
		if strings.Contains(lower, "token") || strings.Contains(lower, "key") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") {
			*into = append(*into, path)
		}
		preferencesPortCredentialLikePaths(child, path, into)
	}
}

// preferencesPortWithEveryCredential is with_every_credential (preferences/tests.rs:9422-9433).
func preferencesPortWithEveryCredential(p Preferences) Preferences {
	for _, slot := range p.CredentialSlots() {
		if slot.Text != nil {
			*slot.Text = "secret-value"
			continue
		}
		copied := map[string]string{"provider": "secret-value"}
		for key, value := range *slot.Map {
			copied[key] = value
		}
		*slot.Map = copied
	}
	return p
}

// preferencesPortAt follows a dotted path through a tree, nil when it is not there.
func preferencesPortAt(value any, path string) any {
	for _, segment := range strings.Split(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[segment]
	}
	return value
}

func TestPreferencesPortEveryCredentialListed(t *testing.T) {
	// rust: preferences/tests.rs::every_credential_like_preference_field_is_listed
	p := DefaultPreferences()
	var credentials []string
	for _, slot := range p.CredentialSlots() {
		credentials = append(credentials, slot.Path)
	}
	scanned := DefaultPreferences()
	mint := MintMorningTouchKeyboardSkinDesign()
	scanned.CustomTheme.Keyboard = &mint
	scanned.SecondThirdCandidate.Enabled = true
	document := preferencesPortValue(t, preferencesPortWithEveryCredential(scanned))
	var paths []string
	preferencesPortCredentialLikePaths(document, "", &paths)
	for _, path := range paths {
		listed := slices.Contains(credentials, path) || slices.Contains(preferencesPortNotCredentials, path) || slices.ContainsFunc(credentials, func(credential string) bool { return strings.HasPrefix(path, credential+".") })
		if !listed {
			t.Errorf("credential-like preference field neither in CredentialSlots nor preferencesPortNotCredentials: %s", path)
		}
	}
	for _, path := range credentials {
		if preferencesPortAt(document, path) == nil {
			t.Errorf("%s is not a preference field", path)
		}
	}
}

func TestPreferencesPortDiagnosticOmitsConsent(t *testing.T) {
	// rust: preferences/tests.rs::diagnostic_snapshot_omits_local_reporting_consent
	epoch, err := ParseUsageReportingEpoch("3f2504e0-4f89-41d3-9a0c-0305e82c3301")
	if err != nil {
		t.Fatal(err)
	}
	consent := UsageReportingConsent{Epoch: epoch, SinceUnixMS: 1_763_337_600_000}
	if !consent.Valid() {
		t.Fatal("fixture consent is valid")
	}
	p := DefaultPreferences()
	p.UsageReportingConsent = &consent
	snapshot := p.RedactedForDiagnostics().(map[string]any)
	if _, ok := snapshot["usage_reporting_consent"]; ok {
		t.Error("the consent is left out")
	}
	if strings.Contains(sectionsInputTestJSON(t, snapshot), epoch.String()) {
		t.Error("the epoch does not appear")
	}
	if snapshot["usage_reporting"] != true {
		t.Error("the switch itself stays")
	}
	if p.UsageReportingConsent == nil || *p.UsageReportingConsent != consent {
		t.Error("the document keeps its consent")
	}
}

func TestPreferencesPortDiagnosticRedactsCredentials(t *testing.T) {
	// rust: preferences/tests.rs::diagnostic_snapshot_redacts_every_credential
	p := preferencesPortWithEveryCredential(DefaultPreferences())
	redacted := p.RedactedForDiagnostics().(map[string]any)
	text := sectionsInputTestJSON(t, redacted)
	if strings.Contains(text, "secret-value") {
		t.Fatalf("a credential is left: %s", text)
	}
	for _, slot := range p.CredentialSlots() {
		if got := preferencesPortAt(redacted, slot.Path); got != Redacted {
			t.Errorf("%s is %v", slot.Path, got)
		}
	}
	var check func(any)
	check = func(value any) {
		object, ok := value.(map[string]any)
		if !ok {
			return
		}
		for key, child := range object {
			if IsSensitiveKey(key) {
				if child != Redacted {
					t.Errorf("%s is %v", key, child)
				}
			} else {
				check(child)
			}
		}
	}
	check(redacted)
	if redacted["candidate_page_size"] != uint64(p.CandidatePageSize) {
		t.Error("settings that are not credentials stay")
	}
}

func TestPreferencesPortDiagnosticStripsEndpoints(t *testing.T) {
	// rust: preferences/tests.rs::diagnostic_snapshot_strips_secrets_from_endpoints
	p := DefaultPreferences()
	p.VoiceInput.ASREndpoint = "wss://user:pass@asr.example.com:8443/v1/stream?token=secret-value#frag"
	p.VoiceInput.PolishEndpoint = "https://polish.example.com/chat?key=secret-value"
	p.AiAssistant.Endpoint = "https://secret-value@ai.example.com/v1"
	p.CustomTranslation.Endpoint = "not a url secret-value"
	p.CloudClipboardRelay.URL = "https://relay.example.com/msime?token=secret-value"
	redacted := p.RedactedForDiagnostics()
	if text := sectionsInputTestJSON(t, redacted); strings.Contains(text, "secret-value") {
		t.Fatalf("a secret is left: %s", text)
	}
	for path, want := range map[string]string{
		"voice_input.asr_endpoint":    "wss://asr.example.com:8443/v1/stream",
		"voice_input.polish_endpoint": "https://polish.example.com/chat",
		"ai_assistant.endpoint":       "https://ai.example.com/v1",
		"custom_translation.endpoint": Redacted,
		"cloud_clipboard_relay.url":   "https://relay.example.com/msime",
	} {
		if got := preferencesPortAt(redacted, path); got != want {
			t.Errorf("%s is %v, want %s", path, got, want)
		}
	}
	p.CustomTranslation.Endpoint = ""
	if got := preferencesPortAt(p.RedactedForDiagnostics(), "custom_translation.endpoint"); got != "" {
		t.Errorf("an empty address stays empty, got %v", got)
	}
}

func TestPreferencesPortRestoringKeepsListedCredentials(t *testing.T) {
	// rust: preferences/tests.rs::restoring_defaults_keeps_exactly_the_listed_credentials
	p := preferencesPortWithEveryCredential(DefaultPreferences())
	restored := p.RestoredToDefaults()
	before, after := p.CredentialSlots(), restored.CredentialSlots()
	for i := range before {
		switch {
		case before[i].Text != nil && after[i].Text != nil:
			if *before[i].Text != *after[i].Text {
				t.Errorf("%s: %q, restored %q", before[i].Path, *before[i].Text, *after[i].Text)
			}
		case before[i].Map != nil && after[i].Map != nil:
			if sectionsInputTestJSON(t, *before[i].Map) != sectionsInputTestJSON(t, *after[i].Map) {
				t.Errorf("%s changed", before[i].Path)
			}
		default:
			t.Errorf("%s changed type", before[i].Path)
		}
	}
}
