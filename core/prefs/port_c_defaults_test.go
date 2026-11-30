package prefs

import (
	"runtime"
	"strings"
	"syscall"
	"testing"

	"msime/core/base/sjson"
)

func TestPortCKeyboardRerankerAbsent(t *testing.T) {
	// rust: preferences/tests.rs::keyboard_reranker_defaults_on_when_the_key_is_absent
	defaults := DefaultPreferences()
	if !defaults.SentenceAssociation.NeuralKeyboard || !defaults.SentenceAssociation.WordLattice || !defaults.KeyboardRerankerMigrated {
		t.Error("增强候选出厂设置不符")
	}
	for _, document := range []map[string]any{{"word_lattice": true}, {}} {
		if !portMust[SentenceAssociationPreferences](t, document).NeuralKeyboard {
			t.Error("缺键时增强候选应开启")
		}
	}
	document := portObject(t, defaults)
	delete(document, "sentence_association")
	if !portMust[Preferences](t, document).SentenceAssociation.NeuralKeyboard {
		t.Error("缺节时增强候选应开启")
	}
}

func TestPortCVoiceFirstRunPlatform(t *testing.T) {
	// rust: preferences/tests.rs::voice_first_run_follows_the_source_on_desktop_ports
	expected := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	voice := DefaultPreferences().VoiceInput
	portExpectEqual(t, voice.MuteSystemAudio, expected, "默认静音")
	portExpectEqual(t, voice.DoubaoEnableDDC, expected, "默认 DDC")
	portExpectEqual(t, voice.PolishText, expected, "默认润色")
	if voice.PolishEnabled {
		t.Error("独立润色默认应关闭")
	}
	keys := []string{"mute_system_audio", "doubao_enable_ddc", "polish_text"}
	store := portStore(t)
	legacy := portObject(t, DefaultPreferencesSnapshot())
	section := portSection(t, legacy, "preferences", "voice_input")
	for _, key := range keys {
		if _, present := section[key]; !present {
			t.Fatalf("删除前缺少语音字段 %s", key)
		}
		delete(section, key)
	}
	portWrite(t, store.Path(), portMarshal(t, legacy))
	loaded := portLoad(t, store).Preferences.VoiceInput
	portExpectEqual(t, loaded.MuteSystemAudio, expected, "旧文档静音")
	portExpectEqual(t, loaded.DoubaoEnableDDC, expected, "旧文档 DDC")
	portExpectEqual(t, loaded.PolishText, expected, "旧文档润色")
	stored := portObject(t, DefaultPreferencesSnapshot())
	for _, key := range keys {
		portSection(t, stored, "preferences", "voice_input")[key] = !expected
	}
	portWrite(t, store.Path(), portMarshal(t, stored))
	loaded = portLoad(t, store).Preferences.VoiceInput
	portExpectEqual(t, loaded.MuteSystemAudio, !expected, "显式静音")
	portExpectEqual(t, loaded.DoubaoEnableDDC, !expected, "显式 DDC")
	portExpectEqual(t, loaded.PolishText, !expected, "显式润色")
}

func TestPortCPolishAndAIFirstRunPlatform(t *testing.T) {
	// rust: preferences/tests.rs::polish_and_ai_first_run_follow_the_source_on_desktop_ports
	desktop := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	defaults := DefaultPreferences()
	if err := defaults.Validate(); err != nil {
		t.Fatal(err)
	}
	voice, ai := defaults.VoiceInput, defaults.AiAssistant
	if desktop {
		portExpectEqual(t, voice.PolishProvider, "deepseek", "默认润色服务")
		portExpectEqual(t, voice.PolishEndpoint, "https://api.deepseek.com/chat/completions", "默认润色端点")
		portExpectEqual(t, voice.PolishModel, "deepseek-v4-flash", "默认润色模型")
		if !ai.Enabled {
			t.Error("桌面 AI 默认应开启")
		}
		portExpectEqual(t, ai.Endpoint, "https://api.deepseek.com/chat/completions", "默认 AI 端点")
		portExpectEqual(t, ai.Model, "deepseek-v4-flash", "默认 AI 模型")
	} else {
		portExpectEqual(t, voice.PolishProvider, "siliconflow", "默认润色服务")
		portExpectEqual(t, voice.PolishEndpoint, "https://api.siliconflow.cn/v1/chat/completions", "默认润色端点")
		portExpectEqual(t, voice.PolishModel, "Qwen/Qwen3-8B", "默认润色模型")
		if ai.Enabled || ai.Endpoint != "" || ai.Model != "" {
			t.Error("非桌面 AI 默认不符")
		}
	}
	portExpectEqual(t, ai.Provider, "deepseek", "AI 服务")
	if ai.Token != "" || len(ai.Tokens) != 0 || voice.PolishToken != "" || len(voice.PolishTokens) != 0 {
		t.Error("出厂值不得含凭据")
	}
	store := portStore(t)
	legacy := portObject(t, DefaultPreferencesSnapshot())
	aiSection := portSection(t, legacy, "preferences", "ai_assistant")
	if _, present := aiSection["enabled"]; !present {
		t.Fatal("删除前缺少 AI 字段 enabled")
	}
	delete(aiSection, "enabled")
	portWrite(t, store.Path(), portMarshal(t, legacy))
	portExpectEqual(t, portLoad(t, store).Preferences.AiAssistant.Enabled, desktop, "旧文档 AI 开关")
	stored := portObject(t, DefaultPreferencesSnapshot())
	portSection(t, stored, "preferences", "ai_assistant")["enabled"] = false
	section := portSection(t, stored, "preferences", "voice_input")
	section["polish_provider"] = "siliconflow"
	section["polish_endpoint"] = "https://api.siliconflow.cn/v1/chat/completions"
	section["polish_model"] = "Qwen/Qwen3-8B"
	portWrite(t, store.Path(), portMarshal(t, stored))
	loaded := portLoad(t, store).Preferences
	if loaded.AiAssistant.Enabled {
		t.Error("显式 AI 关闭应保留")
	}
	portExpectEqual(t, loaded.VoiceInput.PolishProvider, "siliconflow", "显式润色服务")
	portExpectEqual(t, loaded.VoiceInput.PolishEndpoint, "https://api.siliconflow.cn/v1/chat/completions", "显式润色端点")
	portExpectEqual(t, loaded.VoiceInput.PolishModel, "Qwen/Qwen3-8B", "显式润色模型")
}

func TestPortCMixedEmojiFirstRunPlatform(t *testing.T) {
	// rust: preferences/tests.rs::mixed_emoji_first_run_follows_the_source_on_desktop_ports
	expected := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	mixed := DefaultPreferences().MixedInput
	portExpectEqual(t, mixed.Emoji, expected, "默认混输表情")
	if mixed.Kaomoji {
		t.Error("混输颜文字默认应关闭")
	}
	store := portStore(t)
	stored := portObject(t, DefaultPreferencesSnapshot())
	portSection(t, stored, "preferences", "mixed_input")["emoji"] = !expected
	portWrite(t, store.Path(), portMarshal(t, stored))
	loaded := portLoad(t, store).Preferences.MixedInput
	portExpectEqual(t, loaded.Emoji, !expected, "显式混输表情")
	if loaded.Kaomoji {
		t.Error("混输颜文字不应改变")
	}
}

func TestPortCErrorWordings(t *testing.T) {
	// rust: preferences/tests.rs::error_wordings_the_harmony_host_matches_on
	for _, row := range []struct {
		kind PreferencesErrorKind
		text string
	}{
		{PreferencesConflict, "preferences changed; reload before saving"},
		{PreferencesInvalidPageSize, "candidate page size must be between 1 and 10"},
		{PreferencesInvalidFrequency, "frequency trigger count and linear step must be between 1 and 10"},
		{PreferencesInvalidMixedInput, "mixed English minimum prefix must be between 1 and 8"},
		{PreferencesInvalidFloatingToolbar, "floating toolbar settings are invalid"},
		{PreferencesConflictingKeyBindings, "word-to-character and paging cannot use the same keys"},
		{PreferencesUnsupportedFormat, "unsupported preferences format"},
	} {
		portExpectEqual(t, (&PreferencesError{Kind: row.kind}).Error(), row.text, "错误文字")
	}
	var invalid uint8
	jsonError := sjson.Unmarshal([]byte("x"), &invalid)
	if !strings.HasPrefix((&PreferencesError{Kind: PreferencesJSON, Err: jsonError}).Error(), "invalid preferences document:") {
		t.Error("JSON 错误前缀不符")
	}
	if !strings.HasPrefix((&PreferencesError{Kind: PreferencesIo, Err: syscall.Errno(5)}).Error(), "preferences storage failed:") {
		t.Error("存储错误前缀不符")
	}
}

func TestPortCTouchToolbarPartial(t *testing.T) {
	// rust: preferences/tests.rs::touch_toolbar_keeps_the_original_buttons_by_default_and_round_trips_partial_documents
	store := portStore(t)
	legacy := portObject(t, DefaultPreferencesSnapshot())
	delete(portSection(t, legacy, "preferences"), "touch_toolbar")
	portWrite(t, store.Path(), portMarshal(t, legacy))
	loaded := portLoad(t, store)
	portExpectEqual(t, loaded.Preferences.TouchToolbar, DefaultTouchToolbarPreferences(), "旧文档工具栏")
	d := loaded.Preferences.TouchToolbar
	if !d.Layout || !d.Emoji || !d.Skin || d.Undo || d.Redo || d.Clipboard || d.AI || d.CharacterSet {
		t.Error("默认工具栏开关不符")
	}
	partial := portMust[TouchToolbarPreferences](t, map[string]any{"emoji": false, "clipboard": true})
	if partial.Emoji || !partial.Clipboard || !partial.Layout || partial.AI || partial.Undo || partial.Redo {
		t.Error("部分工具栏默认值不符")
	}
	p := DefaultPreferences()
	p.TouchToolbar.Skin = false
	p.TouchToolbar.Punctuation = true
	p.TouchToolbar.Undo = true
	p.TouchToolbar.Redo = true
	saved := portSave(t, store, 0, p)
	if saved.Preferences.TouchToolbar.Skin || !saved.Preferences.TouchToolbar.Punctuation {
		t.Error("工具栏开关未保存")
	}
	reloaded := portLoad(t, store).Preferences.TouchToolbar
	if reloaded.Skin || !reloaded.Undo || !reloaded.Redo {
		t.Error("工具栏开关未读回")
	}
	if _, err := portFrom[TouchToolbarPreferences](map[string]any{"undo": "true", "redo": false}); err == nil {
		t.Error("字符串工具栏开关应拒绝")
	}
}

func TestPortCHarmonyToolbarDefaultsAndStore(t *testing.T) {
	// rust: preferences/tests.rs::harmony_toolbar_defaults_to_every_tool_shown_and_stays_out_of_default_documents
	store := portStore(t)
	defaults := DefaultHarmonyToolbarPreferences()
	if !defaults.Emoji || !defaults.Phrase || !defaults.Clipboard || !defaults.Skin || !defaults.Scheme || defaults.Hidden {
		t.Error("鸿蒙默认工具栏不符")
	}
	if portHas(portObject(t, DefaultPreferences()), "harmony_toolbar") {
		t.Error("默认鸿蒙工具栏应省略")
	}
	partial := portMust[HarmonyToolbarPreferences](t, map[string]any{"clipboard": false, "hidden": true})
	if partial.Clipboard || !partial.Hidden || !partial.Emoji || !partial.Phrase || !partial.Skin || !partial.Scheme {
		t.Error("鸿蒙部分工具栏默认值不符")
	}
	edited := DefaultPreferences()
	edited.HarmonyToolbar.Phrase = false
	edited.HarmonyToolbar.Hidden = true
	if !portSameJSON(t, portAt(portObject(t, edited), "harmony_toolbar"), map[string]any{"emoji": true, "phrase": false, "clipboard": true, "skin": true, "scheme": true, "hidden": true}) {
		t.Error("鸿蒙工具栏编码不符")
	}
	saved := portSave(t, store, 0, edited)
	portExpectEqual(t, portLoad(t, store), saved, "鸿蒙工具栏重载")
	if saved.Preferences.HarmonyToolbar.Phrase || !saved.Preferences.HarmonyToolbar.Hidden {
		t.Error("鸿蒙工具栏未保存")
	}
}

func TestPortCGlobalVoiceHotkeyOptIn(t *testing.T) {
	// rust: preferences/tests.rs::global_voice_hotkey_is_opt_in_and_round_trips_without_changing_gestures
	old := portMust[VoiceInputPreferences](t, map[string]any{})
	if old.HotkeyGlobal || !old.HotkeyRAlt || !old.HotkeyCtrlF9 {
		t.Error("默认语音手势不符")
	}
	enabled := old
	enabled.HotkeyGlobal = true
	restored := portRoundTrip(t, enabled)
	if !restored.HotkeyGlobal {
		t.Error("全局语音快捷键未读回")
	}
	portExpectEqual(t, restored.HotkeyRAlt, old.HotkeyRAlt, "右 Alt 手势")
	portExpectEqual(t, restored.HotkeyCtrlF9, old.HotkeyCtrlF9, "Ctrl F9 手势")
	portExpectEqual(t, restored.HotkeyCtrlWin, old.HotkeyCtrlWin, "Ctrl Win 手势")
}
