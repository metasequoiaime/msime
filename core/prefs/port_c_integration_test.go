package prefs

import (
	"strings"
	"testing"
)

func TestPortCEnglishFontDefaultsAndRoundtrip(t *testing.T) {
	// rust: ../tests/candidate_english_font.rs::old_documents_and_roundtrip_preserve_host_neutral_defaults
	original := DefaultPreferences()
	document := portObject(t, original)
	if portHas(document, "candidate_english_font") {
		t.Error("默认英文字体应省略")
	}
	loaded := portMust[Preferences](t, document)
	if loaded.CandidateEnglishFont != nil {
		t.Error("旧文档英文字体应为空")
	}
	store := portStore(t)
	original.CandidateEnglishFont = portPointer("示例 Latin W03")
	portSave(t, store, 0, original)
	portExpectEqual(t, portLoad(t, store).Preferences.CandidateEnglishFont, portPointer("示例 Latin W03"), "保存英文字体")
}

func TestPortCEnglishFontInvalidNames(t *testing.T) {
	// rust: ../tests/candidate_english_font.rs::english_font_rejects_invalid_names
	for _, name := range []string{"", strings.Repeat("x", 129), "bad\x00name", "bad\nname", "bad\u0085name"} {
		p := DefaultPreferences()
		p.CandidateEnglishFont = &name
		if p.Validate() == nil {
			t.Errorf("无效字体 %q 被接受", name)
		}
	}
	p := DefaultPreferences()
	p.CandidateEnglishFont = portPointer(strings.Repeat("x", 128))
	if err := p.Validate(); err != nil {
		t.Error(err)
	}
}

func TestPortCFontWeightDefault(t *testing.T) {
	// rust: ../tests/candidate_font_weight.rs::absent_weight_reads_regular_and_regular_is_not_written
	original := DefaultPreferences()
	portExpectEqual(t, original.CandidateFontWeight, CandidateFontRegular, "默认字重")
	document := portObject(t, original)
	if portHas(document, "candidate_font_weight") {
		t.Error("默认字重应省略")
	}
	portExpectEqual(t, portMust[Preferences](t, document).CandidateFontWeight, CandidateFontRegular, "旧文档字重")
}

func TestPortCFontWeightStoreRoundtrip(t *testing.T) {
	// rust: ../tests/candidate_font_weight.rs::chosen_weight_round_trips_through_the_store
	store := portStore(t)
	for _, weight := range []CandidateFontWeight{CandidateFontMedium, CandidateFontSemibold, CandidateFontBold, CandidateFontRegular} {
		revision := portLoad(t, store).Revision
		p := DefaultPreferences()
		p.CandidateFontWeight = weight
		portSave(t, store, revision, p)
		portExpectEqual(t, portLoad(t, store).Preferences.CandidateFontWeight, weight, "重载字重")
	}
	p := DefaultPreferences()
	p.CandidateFontWeight = CandidateFontSemibold
	portExpectEqual(t, portAt(portObject(t, p), "candidate_font_weight"), "semibold", "字重编码")
}

func TestPortCFontWeightSubmission(t *testing.T) {
	// rust: ../tests/candidate_font_weight.rs::unknown_weight_is_refused_on_submission
	submission := portObject(t, DefaultPreferences())
	for _, value := range []any{"heavy", 700} {
		submission["candidate_font_weight"] = value
		if _, err := PreferencesFromSubmission(submission); err == nil {
			t.Errorf("未知字重 %v 被接受", value)
		}
	}
}

func TestPortCFontWeightOpenType(t *testing.T) {
	// rust: ../tests/candidate_font_weight.rs::weights_map_to_opentype_values_and_preedit_stays_at_least_semibold
	for _, row := range []struct {
		weight        CandidateFontWeight
		body, preedit uint16
	}{{CandidateFontRegular, 400, 600}, {CandidateFontMedium, 500, 600}, {CandidateFontSemibold, 600, 600}, {CandidateFontBold, 700, 700}} {
		portExpectEqual(t, row.weight.Value(), row.body, "候选字重")
		portExpectEqual(t, row.weight.PreeditValue(), row.preedit, "预编辑字重")
	}
}

func TestPortCPageNumberLegacyAndToggle(t *testing.T) {
	// rust: ../tests/candidate_page_number.rs::legacy_preferences_show_page_numbers_and_the_toggle_roundtrips
	legacy := portObject(t, DefaultPreferences())
	delete(legacy, "show_candidate_page_number")
	p := portMust[Preferences](t, legacy)
	if !p.ShowCandidatePageNumber {
		t.Error("旧文档页码应开启")
	}
	store := portStore(t)
	p.ShowCandidatePageNumber = false
	portSave(t, store, 0, p)
	snapshot := portLoad(t, store)
	if snapshot.Preferences.ShowCandidatePageNumber {
		t.Error("关闭页码未保存")
	}
	restored := snapshot.Preferences
	restored.ShowCandidatePageNumber = true
	portSave(t, store, snapshot.Revision, restored)
	if !portLoad(t, store).Preferences.ShowCandidatePageNumber {
		t.Error("重新开启页码未保存")
	}
}

func TestPortCEditableShiftFocus(t *testing.T) {
	// rust: ../tests/editable_shift_focus.rs::editable_shift_focus_defaults_off_and_round_trips
	missing := portMust[KeybindingPreferences](t, map[string]any{})
	if missing.SwitchLanguageShiftRequiresEditable || DefaultKeybindingPreferences().SwitchLanguageShiftRequiresEditable {
		t.Error("可编辑焦点限制默认应关闭")
	}
	for _, enabled := range []bool{true, false} {
		p := portMust[KeybindingPreferences](t, map[string]any{"switch_language_shift_requires_editable": enabled})
		saved := portObject(t, p)
		portExpectEqual(t, saved["switch_language_shift_requires_editable"], enabled, "编码焦点限制")
		reopened := portMust[KeybindingPreferences](t, saved)
		portExpectEqual(t, reopened.SwitchLanguageShiftRequiresEditable, enabled, "重载焦点限制")
		store := portStore(t)
		full := DefaultPreferences()
		full.Keybindings = reopened
		portSave(t, store, 0, full)
		portExpectEqual(t, portLoad(t, store).Preferences.Keybindings.SwitchLanguageShiftRequiresEditable, enabled, "保存焦点限制")
	}
}

func TestPortCNextWordPredictionDefault(t *testing.T) {
	// rust: ../tests/next_word_prediction.rs::next_word_prediction_defaults_off_and_round_trips_independently_of_sentence_candidates
	defaults := DefaultPreferences()
	if defaults.NextWordPrediction {
		t.Error("联想默认应关闭")
	}
	document := portObject(t, defaults)
	if portHas(document, "next_word_prediction") {
		t.Error("默认联想开关应省略")
	}
	document["next_word_prediction"] = true
	enabled := portMust[Preferences](t, document)
	if !enabled.NextWordPrediction {
		t.Error("联想开启未读回")
	}
	portExpectEqual(t, enabled.SentenceAssociation, defaults.SentenceAssociation, "句子候选独立")
	store := portStore(t)
	snapshot := portLoad(t, store)
	snapshot.Preferences.NextWordPrediction = true
	portSave(t, store, snapshot.Revision, snapshot.Preferences)
	if !portLoad(t, store).Preferences.NextWordPrediction {
		t.Error("联想开启未保存")
	}
}

func TestPortCNextWordButtonsDefault(t *testing.T) {
	// rust: ../tests/next_word_prediction.rs::next_word_prediction_buttons_default_to_expand_only_and_stay_out_of_the_document
	defaults := DefaultPreferences()
	portExpectEqual(t, defaults.NextWordPredictionButtons, NextWordPredictionExpandOnly, "默认按钮")
	document := portObject(t, defaults)
	if portHas(document, "next_word_prediction_buttons") {
		t.Error("默认按钮应省略")
	}
	portExpectEqual(t, portMust[Preferences](t, document).NextWordPredictionButtons, NextWordPredictionExpandOnly, "旧文档按钮")
}

func TestPortCNextWordButtonsRoundtrip(t *testing.T) {
	// rust: ../tests/next_word_prediction.rs::next_word_prediction_buttons_round_trip_every_style
	for _, row := range []struct {
		style NextWordPredictionButtons
		wire  string
	}{{NextWordPredictionExpandOnly, "expand_only"}, {NextWordPredictionCloseAndExpand, "close_and_expand"}, {NextWordPredictionCloseOnly, "close_only"}} {
		portExpectEqual(t, row.style.String(), row.wire, "按钮名称")
		parsed, ok := ParseNextWordPredictionButtons(row.wire)
		if !ok {
			t.Error("按钮名称无法解析")
		}
		portExpectEqual(t, parsed, row.style, "按钮解析")
		portExpectEqual(t, portMust[NextWordPredictionButtons](t, row.wire), row.style, "按钮解码")
		store := portStore(t)
		snapshot := portLoad(t, store)
		snapshot.Preferences.NextWordPredictionButtons = row.style
		portSave(t, store, snapshot.Revision, snapshot.Preferences)
		portExpectEqual(t, portLoad(t, store).Preferences.NextWordPredictionButtons, row.style, "保存按钮")
	}
	document := portObject(t, DefaultPreferences())
	document["next_word_prediction_buttons"] = "close_only"
	written := portObject(t, portMust[Preferences](t, document))
	portExpectEqual(t, written["next_word_prediction_buttons"], "close_only", "关闭按钮编码")
}

func TestPortCNextWordButtonsUnknown(t *testing.T) {
	// rust: ../tests/next_word_prediction.rs::next_word_prediction_buttons_read_unknown_styles_as_default_but_reject_other_types
	document := portObject(t, DefaultPreferences())
	document["next_word_prediction_buttons"] = "swipe_to_close"
	portExpectEqual(t, portMust[Preferences](t, document).NextWordPredictionButtons, NextWordPredictionExpandOnly, "未知按钮回退")
	if _, ok := ParseNextWordPredictionButtons("swipe_to_close"); ok {
		t.Error("未知按钮解析应失败")
	}
	document["next_word_prediction_buttons"] = true
	if _, err := portFrom[Preferences](document); err == nil {
		t.Error("按钮布尔类型应拒绝")
	}
}

func TestPortCVoiceToggleDefaultAndSave(t *testing.T) {
	// rust: ../tests/voice_toggle_hotkey.rs::voice_toggle_hotkey_defaults_unbound_and_persists_normalized_changes
	defaults := DefaultPreferences()
	if _, ok := defaults.Keybindings.VoiceInputChord(); ok {
		t.Error("语音快捷键默认应未绑定")
	}
	legacy := portObject(t, defaults)
	if portHas(legacy, "keybindings", "toggle_voice_input") {
		t.Error("未绑定的语音快捷键应省略")
	}
	portExpectEqual(t, portMust[Preferences](t, legacy), defaults, "旧文档")
	store := portStore(t)
	snapshot := portLoad(t, store)
	p := snapshot.Preferences
	p.Keybindings.ToggleVoiceInput = " option + control + f8 "
	portSave(t, store, snapshot.Revision, p)
	saved := portLoad(t, store)
	portExpectEqual(t, saved.Preferences.Keybindings.ToggleVoiceInput, "Ctrl+Alt+F8", "规范化快捷键")
	portExpectEqual(t, saved.Preferences.VoiceInput, defaults.VoiceInput, "语音设置不变")
	portExpectEqual(t, saved.Preferences.Keybindings.TogglePunctuation, defaults.Keybindings.TogglePunctuation, "标点快捷键不变")
	p = saved.Preferences
	p.Keybindings.ToggleVoiceInput = ""
	portSave(t, store, saved.Revision, p)
	if _, ok := portLoad(t, store).Preferences.Keybindings.VoiceInputChord(); ok {
		t.Error("清空快捷键后应未绑定")
	}
}

func TestPortCVoiceToggleConflicts(t *testing.T) {
	// rust: ../tests/voice_toggle_hotkey.rs::voice_toggle_hotkey_checks_conflicts_in_both_directions
	p := DefaultPreferences()
	for _, chord := range []string{"Ctrl+Period", "Ctrl+F9", "Ctrl+Shift+F9", "Ctrl+Alt+Shift+KeyR"} {
		p.Keybindings.ToggleVoiceInput = chord
		if _, err := p.Keybindings.CheckToggleHotkey(ToggleSlotVoiceInput, chord, true); err == nil {
			t.Errorf("冲突快捷键 %s 被接受", chord)
		}
		portKind(t, p.Validate(), PreferencesConflictingToggleHotkeys, chord)
	}
	p.Keybindings.ToggleVoiceInput = "Ctrl+Alt+F8"
	_, err := p.Keybindings.CheckToggleHotkey(ToggleSlotPunctuation, "control+option+f8", true)
	if err == nil || err.Invalid != nil || err.Owner != ToggleOwnerVoiceInput || err.Chord.String() != "Ctrl+Alt+F8" {
		t.Errorf("反向冲突: %v", err)
	}
	p.Keybindings.TogglePunctuation = "Ctrl+Alt+F8"
	portKind(t, p.Validate(), PreferencesConflictingToggleHotkeys, "反向保存冲突")
	p.Keybindings.TogglePunctuation = TogglePunctuationDefault
	p.Keybindings.ToggleVoiceInput = "Ctrl+Banana"
	portKind(t, p.Validate(), PreferencesInvalidToggleHotkey, "无效按键")
	p.Keybindings.ToggleVoiceInput = "Ctrl+F9"
	p.VoiceInput.HotkeyCtrlF9 = false
	if err := p.Validate(); err != nil {
		t.Error(err)
	}
}

func TestPortCSpellingEditorLegacyAndChoice(t *testing.T) {
	// rust: preferences/spelling_editor_tests.rs::spelling_editor_preserves_legacy_default_and_explicit_choice
	if !DefaultPreferences().TouchSpellingEditor {
		t.Error("拼写编辑默认应开启")
	}
	legacy := portObject(t, DefaultPreferencesSnapshot())
	delete(portSection(t, legacy, "preferences"), "touch_spelling_editor")
	if !portMust[PreferencesSnapshot](t, legacy).Preferences.TouchSpellingEditor {
		t.Error("旧文档拼写编辑应开启")
	}
	store := portStore(t)
	p := DefaultPreferences()
	p.TouchSpellingEditor = false
	saved := portSave(t, store, 0, p)
	if portLoad(t, store).Preferences.TouchSpellingEditor {
		t.Error("关闭拼写编辑未保存")
	}
	portExpectEqual(t, saved.Preferences.TouchSpellingPosition, TouchSpellingEditor, "拼写位置")
	portSection(t, legacy, "preferences")["touch_spelling_editor"] = "false"
	if _, err := portFrom[PreferencesSnapshot](legacy); err == nil {
		t.Error("字符串开关应拒绝")
	}
}

func TestPortCTouchSymbolsValidatedAndPersisted(t *testing.T) {
	// rust: preferences.rs::touch_symbols_are_validated_and_persisted
	symbols := []string{"☆", "☆", "ab", "\n", "\x00", "👩‍💻"}
	normalized := NormalizeTouchQuickSymbols(symbols)
	portExpectEqual(t, normalized, []string{"☆", "👩‍💻"}, "规范化快捷符号")
	portExpectEqual(t, NormalizeTouchQuickSymbols(nil), DefaultTouchQuickSymbols(), "空列表回默认")
	store := portStore(t)
	snapshot := portLoad(t, store)
	snapshot.Preferences.TouchQuickPunctuationSymbols = normalized
	portSave(t, store, snapshot.Revision, snapshot.Preferences)
	portExpectEqual(t, portLoad(t, store).Preferences.TouchQuickPunctuationSymbols, normalized, "保存快捷符号")
	invalid := DefaultPreferences()
	invalid.TouchQuickPunctuationSymbols = symbols
	if invalid.Validate() == nil {
		t.Error("无效快捷符号应拒绝")
	}
	many := []string{}
	for _, r := range "①②③④⑤⑥⑦⑧⑨⑩⑪⑫⑬" {
		many = append(many, string(r))
	}
	portExpectEqual(t, len(NormalizeTouchQuickSymbols(many)), 12, "快捷符号上限")
}
