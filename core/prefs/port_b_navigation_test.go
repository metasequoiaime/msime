package prefs

import (
	"runtime"
	"testing"
)

func TestPortBMixedInput(t *testing.T) {
	// rust: preferences/tests.rs::mixed_input_legacy_roundtrip_and_bounds
	s := portStore(t)
	data := portBLegacyWithout(t, s, "mixed_input")
	m := portLoad(t, s).Preferences.MixedInput
	portExpectEqual(t, m, DefaultMixedInputPreferences(), "旧文档")
	if m.MinimumPrefix != 5 || m.Emoji != (runtime.GOOS == "windows" || runtime.GOOS == "darwin") {
		t.Error("旧文档混输默认值")
	}
	portBUnchanged(t, s, data)
	legacy, _ := preferencesExactTree(data)
	four := portClone(legacy)
	portSection(t, four, "preferences")["mixed_input"] = map[string]any{"english": false, "minimum_prefix": 3, "emoji": true, "kaomoji": true}
	portWrite(t, s.Path(), portMarshal(t, four))
	portExpectEqual(t, portLoad(t, s).Preferences.MixedInput, MixedInputPreferences{Enabled: true, English: false, MinimumPrefix: 3, FirstPageCount: 1, Emoji: true, Kaomoji: true, Japanese: false, Symbols: true, QuickPhrase: true, QuickPhraseFrequency: true}, "四字段旧段落")
	portWrite(t, s.Path(), data)
	for mask := 0; mask < 32; mask++ {
		p := DefaultPreferences()
		p.MixedInput = MixedInputPreferences{Enabled: true, English: mask&1 != 0, Emoji: mask&2 != 0, Kaomoji: mask&4 != 0, Japanese: mask&8 != 0, Symbols: mask&16 == 0, QuickPhrase: true, QuickPhraseFrequency: true, MinimumPrefix: uint8(mask%8 + 1), FirstPageCount: 1}
		saved := portSave(t, s, uint64(mask), p)
		portExpectEqual(t, portLoad(t, s), saved, "掩码往返")
		written := portDisk(t, s)
		j := portAt(written, "preferences", "mixed_input", "japanese")
		if portHas(written, "preferences", "mixed_input", "japanese") != (mask&8 != 0) || mask&8 != 0 && j != true {
			t.Errorf("%d japanese=%v", mask, j)
		}
		symbols := portAt(written, "preferences", "mixed_input", "symbols")
		if portHas(written, "preferences", "mixed_input", "symbols") != (mask&16 != 0) || mask&16 != 0 && symbols != false {
			t.Errorf("%d symbols=%v", mask, symbols)
		}
	}
	saved := portLoad(t, s)
	for _, value := range []uint8{0, 9, 255} {
		p := saved.Preferences
		p.MixedInput.MinimumPrefix = value
		_, err := s.Save(saved.Revision, p)
		portKind(t, err, PreferencesInvalidMixedInput, "前缀边界")
		portExpectEqual(t, portLoad(t, s), saved, "拒绝后重读")
	}
}

func TestPortBMixedSymbols(t *testing.T) {
	// rust: preferences/tests.rs::mixed_input_symbols_default_on_and_are_written_only_when_off
	if !DefaultMixedInputPreferences().Symbols {
		t.Error("符号混输默认开")
	}
	s := portStore(t)
	document := portObject(t, DefaultPreferencesSnapshot())
	if portHas(document, "preferences", "mixed_input", "symbols") {
		t.Error("默认symbols写出")
	}
	portSection(t, document, "preferences")["mixed_input"] = map[string]any{"english": true, "minimum_prefix": 5, "emoji": false, "kaomoji": false}
	portWrite(t, s.Path(), portMarshal(t, document))
	loaded := portLoad(t, s)
	if !loaded.Preferences.MixedInput.Symbols {
		t.Error("旧文档未默认开")
	}
	saved := portSave(t, s, loaded.Revision, loaded.Preferences)
	if portHas(portDisk(t, s), "preferences", "mixed_input", "symbols") {
		t.Error("开启时写出")
	}
	p := saved.Preferences
	p.MixedInput.Symbols = false
	saved = portSave(t, s, saved.Revision, p)
	if portAt(portDisk(t, s), "preferences", "mixed_input", "symbols") != false || portLoad(t, s).Preferences.MixedInput.Symbols {
		t.Error("关闭未保存")
	}
	portExpectEqual(t, portLoad(t, s), saved, "关闭重读")
	portSection(t, document, "preferences", "mixed_input")["symbols"] = true
	portWrite(t, s.Path(), portMarshal(t, document))
	if !portLoad(t, s).Preferences.MixedInput.Symbols {
		t.Error("显式开启未读取")
	}
	missing := portCloneObject(document)
	delete(portSection(t, missing, "preferences", "mixed_input"), "kaomoji")
	portWrite(t, s.Path(), portMarshal(t, missing))
	if _, err := s.Load(); err == nil {
		t.Error("缺必填成员被接受")
	}
}

func TestPortBFrequency(t *testing.T) {
	// rust: preferences/tests.rs::frequency_legacy_defaults_modes_and_bounds
	s := portStore(t)
	data := portBLegacyWithout(t, s, "frequency")
	portExpectEqual(t, portLoad(t, s).Preferences.Frequency, DefaultFrequencyPreferences(), "旧文档")
	portBUnchanged(t, s, data)
	for revision, mode := range []FrequencyMode{FrequencyDisabled, FrequencyPin, FrequencyHalve, FrequencyLinear, FrequencyPromote} {
		p := DefaultPreferences()
		p.Frequency = FrequencyPreferences{Mode: mode, TriggerCount: 10, LinearStep: 10}
		saved := portSave(t, s, uint64(revision), p)
		portExpectEqual(t, portLoad(t, s), saved, "模式往返")
	}
	saved := portLoad(t, s)
	for _, value := range []uint8{0, 11, 255} {
		for _, trigger := range []bool{true, false} {
			p := DefaultPreferences()
			if trigger {
				p.Frequency.TriggerCount = value
			} else {
				p.Frequency.LinearStep = value
			}
			_, err := s.Save(saved.Revision, p)
			portKind(t, err, PreferencesInvalidFrequency, "频率边界")
			portExpectEqual(t, portLoad(t, s), saved, "拒绝后重读")
		}
	}
}

func TestPortBWordCharacter(t *testing.T) {
	// rust: preferences/tests.rs::word_character_legacy_roundtrip_and_conflict_protection
	s := portStore(t)
	data := portBLegacyWithout(t, s, "word_character")
	d := portLoad(t, s).Preferences.WordCharacter
	portExpectEqual(t, d, DefaultWordCharacterPreferences(), "默认值")
	if !d.Enabled || d.Keys != WordCharacterBrackets {
		t.Error("默认键位")
	}
	portBUnchanged(t, s, data)
	for revision, keys := range []WordCharacterKeys{WordCharacterBrackets, WordCharacterMinusEqual} {
		p := DefaultPreferences()
		p.WordCharacter = WordCharacterPreferences{Enabled: true, Keys: keys}
		p.Navigation.Brackets = false
		p.Navigation.MinusEqual = false
		saved := portSave(t, s, uint64(revision), p)
		portExpectEqual(t, portLoad(t, s), saved, "往返")
		if keys == WordCharacterBrackets {
			p.Navigation.Brackets = true
		} else {
			p.Navigation.MinusEqual = true
		}
		_, err := s.Save(saved.Revision, p)
		portKind(t, err, PreferencesConflictingKeyBindings, "冲突")
		portExpectEqual(t, portLoad(t, s), saved, "冲突后重读")
	}
}

func TestPortBSecondThirdCandidate(t *testing.T) {
	// rust: preferences/tests.rs::second_third_candidate_defaults_off_and_stays_out_of_default_documents
	s := portStore(t)
	d := DefaultPreferences()
	if d.SecondThirdCandidate.Enabled || d.SecondThirdCandidate.Keys != SecondThirdSemicolonQuote || portHas(portObject(t, d), "second_third_candidate") {
		t.Error("默认值或省略不符")
	}
	saved := portSave(t, s, 0, d)
	portExpectEqual(t, saved.Preferences.SecondThirdCandidate, d.SecondThirdCandidate, "默认保存")
	p := DefaultPreferences()
	p.SecondThirdCandidate = SecondThirdCandidatePreferences{Enabled: true, Keys: SecondThirdSemicolonQuote}
	if !portSameJSON(t, portAt(portObject(t, p), "second_third_candidate"), map[string]any{"enabled": true, "keys": "semicolon_quote"}) {
		t.Error("线值")
	}
	saved = portSave(t, s, saved.Revision, p)
	portExpectEqual(t, portLoad(t, s), saved, "开启重读")
	if !saved.Preferences.SecondThirdCandidate.Enabled {
		t.Error("未开启")
	}
	partial := portMust[SecondThirdCandidatePreferences](t, map[string]any{"enabled": true})
	if !partial.Enabled || partial.Keys != SecondThirdSemicolonQuote {
		t.Error("部分对象默认键位")
	}
	if _, err := portFrom[SecondThirdCandidatePreferences](map[string]any{"enabled": true, "keys": "shift"}); err == nil {
		t.Error("未知键位被接受")
	}
	extra, ignored, err := unknownDeserializeKeeping[SecondThirdCandidatePreferences](map[string]any{"enabled": true, "keys": "semicolon_quote", "extra": 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !extra.Enabled || len(ignored) != 1 {
		t.Error("未知字段未记录")
	}
}

func TestPortBWubiCandidateSelection(t *testing.T) {
	// rust: preferences/tests.rs::wubi_candidate_selection_defaults_roundtrip_and_rejects_invalid_keys
	s := portStore(t)
	d := DefaultPreferences()
	if portHas(portObject(t, d), "wubi_candidate_selection") {
		t.Error("默认段落写出")
	}
	settings := portMust[WubiCandidateSelectionPreferences](t, map[string]any{"enabled": true})
	for key, want := range map[byte]int{';': 1, '\'': 2} {
		got, ok := settings.Slot(key)
		if !ok || got != want {
			t.Errorf("%c: %v %v", key, got, ok)
		}
	}
	settings.SecondKey = "/"
	settings.ThirdKey = "?"
	p := d
	p.WubiCandidateSelection = settings
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s), saved, "保存")
	got, ok := saved.Preferences.WubiCandidateSelection.Slot('/')
	if !ok || got != 1 {
		t.Error("自定义第二键")
	}
	for _, invalid := range []string{"", "a", "2", " ", "\n", "；", ";'", "?"} {
		p.WubiCandidateSelection.SecondKey = invalid
		portKind(t, p.Validate(), PreferencesInvalidWubiCandidateSelection, invalid)
		if _, err := s.Save(saved.Revision, p); err == nil {
			t.Errorf("非法键保存:%q", invalid)
		}
		portExpectEqual(t, portLoad(t, s), saved, "拒绝后重读")
	}
}

func TestPortBNavigationLeftRight(t *testing.T) {
	// rust: preferences/tests.rs::navigation_left_right_explicit_false_survives_store_reload
	s := portStore(t)
	p := DefaultPreferences()
	p.Navigation.LeftRight = false
	saved := portSave(t, s, 0, p)
	if portAt(portDisk(t, s), "preferences", "navigation", "left_right") != false {
		t.Error("显式false未写出")
	}
	portExpectEqual(t, portLoad(t, NewPreferencesStore(s.Directory())), saved, "新实例重读")
}

func TestPortBNavigationFlags(t *testing.T) {
	// rust: preferences/tests.rs::navigation_defaults_and_independent_flags_roundtrip
	s := portStore(t)
	data := portBLegacyWithout(t, s, "navigation")
	portExpectEqual(t, portLoad(t, s).Preferences.Navigation, DefaultNavigationPreferences(), "旧文档")
	portBUnchanged(t, s, data)
	p := DefaultPreferences()
	p.WordCharacter = WordCharacterPreferences{Enabled: false, Keys: WordCharacterBrackets}
	p.Navigation = NavigationPreferences{MinusEqual: false, CommaPeriod: false, Brackets: true, Tab: false, PageUpDown: false, MouseWheel: false, Arrows: false, LeftRight: true}
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s), saved, "独立开关")
	invalid := portObject(t, saved)
	portSection(t, invalid, "preferences", "navigation")["tab"] = "invalid"
	data = portMarshal(t, invalid)
	portWrite(t, s.Path(), data)
	if _, err := s.Save(1, DefaultPreferences()); err == nil {
		t.Error("损坏导航仍被保存覆盖")
	}
	portBUnchanged(t, s, data)
}

func TestPortBNumberRow(t *testing.T) {
	// rust: preferences/tests.rs::number_row_selection_defaults_on_and_roundtrips
	s := portStore(t)
	data := portBLegacyWithout(t, s, "number_row_selection")
	if !portLoad(t, s).Preferences.NumberRowSelection {
		t.Error("旧文档默认不开")
	}
	portBUnchanged(t, s, data)
	p := DefaultPreferences()
	p.NumberRowSelection = false
	saved := portSave(t, s, 0, p)
	if saved.Preferences.NumberRowSelection {
		t.Error("关闭未保持")
	}
	portExpectEqual(t, portLoad(t, s), saved, "关闭重读")
}
