package prefs

import (
	"fmt"
	"msime/core/theme"
	"strings"
	"testing"
)

func TestPortBCandidateFontBounds(t *testing.T) {
	// rust: preferences/tests.rs::candidate_font_size_bounds_are_strict
	s := portStore(t)
	initial := portSave(t, s, 0, DefaultPreferences())
	for _, size := range []uint8{11, 33, 255} {
		p := DefaultPreferences()
		p.CandidateFontSize = size
		_, err := s.Save(1, p)
		portKind(t, err, PreferencesInvalidCandidateFontSize, "字号边界")
	}
	p := DefaultPreferences()
	p.CandidateFontSize = 12
	saved := portSave(t, s, 1, p)
	if saved.Preferences.CandidateFontSize != 12 {
		t.Error("字号下限未接受")
	}
	other := portStore(t)
	portSave(t, other, 0, DefaultPreferences())
	p = DefaultPreferences()
	p.CandidateFontSize = 32
	saved = portSave(t, other, 1, p)
	if saved.Preferences.CandidateFontSize != 32 {
		t.Error("字号上限未接受")
	}
	d := initial.Preferences
	if d.CandidateFontSize != 18 || d.CandidatePreeditFontSize != 15 || d.CandidatePageSize != 6 || d.GlobalTheme != theme.System || d.Theme != ThemeModeSystem || d.CandidateFontFamily != "Noto Sans SC" {
		t.Error("外观默认值")
	}
	portExpectEqual(t, d.CustomTheme, CustomTheme{}, "默认自定义主题")
	portExpectEqual(t, d.CandidateFallbackFonts, []string{"Noto Sans SC", "Microsoft YaHei"}, "默认回退字体")
}

func TestPortBUnicodeFontFamilies(t *testing.T) {
	// rust: preferences/tests.rs::unicode_font_families_and_ordered_fallbacks_round_trip
	s := portStore(t)
	fonts := []string{}
	for i := 0; i < 32; i++ {
		fonts = append(fonts, fmt.Sprintf("示例字体%d", i))
	}
	p := DefaultPreferences()
	p.CandidateFontFamily = "示例主字体"
	p.CandidateFallbackFonts = fonts
	saved := portSave(t, s, 0, p)
	loaded := portLoad(t, s)
	if loaded.Preferences.CandidateFontFamily != "示例主字体" || loaded.Revision != saved.Revision {
		t.Error("Unicode字体或版本未保持")
	}
	portExpectEqual(t, loaded.Preferences.CandidateFallbackFonts, fonts, "有序回退字体")
}

func TestPortBFallbackFontLists(t *testing.T) {
	// rust: preferences/tests.rs::candidate_fallback_fonts_reject_invalid_lists
	s := portStore(t)
	initial := portSave(t, s, 0, DefaultPreferences())
	many := []string{}
	for i := 0; i < 33; i++ {
		many = append(many, fmt.Sprintf("Font%d", i))
	}
	for _, fonts := range [][]string{{""}, {strings.Repeat("a", 129)}, {strings.Repeat("字", 43)}, many} {
		p := DefaultPreferences()
		p.CandidateFallbackFonts = fonts
		_, err := s.Save(1, p)
		portKind(t, err, PreferencesInvalidCandidateFontFamily, "非法回退列表")
	}
	valid := []string{}
	for i := 0; i < 32; i++ {
		valid = append(valid, "Noto Sans CJK SC")
	}
	p := DefaultPreferences()
	p.CandidateFallbackFonts = valid
	saved := portSave(t, s, 1, p)
	portExpectEqual(t, saved.Preferences.CandidateFallbackFonts, valid, "重复合法字体")
	if portLoad(t, s).Revision != 2 || initial.Revision != 1 {
		t.Error("版本号")
	}
}

func TestPortBToolbarDefaults(t *testing.T) {
	// rust: preferences/tests.rs::floating_toolbar_component_defaults_and_roundtrip
	d := DefaultPreferences().FloatingToolbar
	if !d.Enabled || !d.EnglishMode || !d.Fullwidth || !d.Punctuation || !d.CharacterSet || !d.Settings || !d.InputScheme || d.Emoji || d.Handwriting || d.Voice || d.ScreenKeyboard || d.AutoHide || d.AutoHideDelay != 5 || !d.Shadow {
		t.Errorf("工具栏默认值:%+v", d)
	}
	portExpectEqual(t, portRoundTrip(t, DefaultPreferences()).FloatingToolbar, d, "工具栏往返")
}

func TestPortBToolbarLegacy(t *testing.T) {
	// rust: preferences/tests.rs::legacy_preferences_without_toolbar_use_component_defaults
	v := portObject(t, DefaultPreferencesSnapshot())
	delete(portSection(t, v, "preferences"), "floating_toolbar")
	d := portMust[PreferencesSnapshot](t, v).Preferences.FloatingToolbar
	if !d.Enabled || !d.EnglishMode || !d.Fullwidth || !d.InputScheme || d.ScreenKeyboard || d.AutoHide || d.AutoHideDelay != 5 || !d.Shadow {
		t.Errorf("旧文档工具栏默认值:%+v", d)
	}
}

func TestPortBTencentTranslation(t *testing.T) {
	// rust: preferences/tests.rs::tencent_translation_defaults_migrate_and_round_trip
	d := DefaultPreferences()
	if !d.TencentTmt.Enabled || d.TencentTmt.SecretID != "" || d.TencentTmt.SecretKey != "" || d.TencentTmt.Region != "ap-guangzhou" {
		t.Error("腾讯翻译默认值")
	}
	v := portObject(t, d)
	delete(v, "tencent_tmt")
	portExpectEqual(t, portMust[Preferences](t, v).TencentTmt, d.TencentTmt, "旧文档腾讯默认")
	s := portStore(t)
	p := d
	p.TencentTmt.SecretID = "AKIDsynthetic"
	p.TencentTmt.SecretKey = "synthetic"
	p.TencentTmt.Region = "ap-shanghai"
	p.CandidatePageSize = 7
	portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s).Preferences, p, "腾讯配置往返")
}

func TestPortBNiuTransTranslation(t *testing.T) {
	// rust: preferences/tests.rs::niutrans_translation_defaults_migrate_and_validate
	d := DefaultPreferences()
	if d.Niutrans.Enabled {
		t.Error("小牛默认启用")
	}
	v := portObject(t, d)
	delete(v, "niutrans")
	portExpectEqual(t, portMust[Preferences](t, v).Niutrans, d.Niutrans, "旧文档小牛默认")
	p := d
	p.Niutrans.Enabled = true
	p.Niutrans.AppID = "synthetic-app"
	p.Niutrans.APIKey = "synthetic-key"
	portKind(t, p.Validate(), 0, "合成凭据")
	for _, c := range [][2]string{{strings.Repeat("x", 4097), ""}, {"", strings.Repeat("x", 4097)}, {"bad\napp", ""}, {"", "bad\rkey"}, {"<YOUR_APP_ID>", ""}, {"", "FAKESECRET_key"}} {
		p := d
		p.Niutrans.AppID = c[0]
		p.Niutrans.APIKey = c[1]
		portKind(t, p.Validate(), PreferencesInvalidNiuTrans, "非法小牛凭据")
	}
}

func TestPortBCustomTranslation(t *testing.T) {
	// rust: preferences/tests.rs::custom_translation_defaults_and_validation_are_stable
	d := DefaultPreferences()
	if d.CustomTranslation.Enabled || d.CustomTranslation.Endpoint != "" {
		t.Error("自定义翻译默认值")
	}
	portExpectEqual(t, portRoundTrip(t, d).CustomTranslation, d.CustomTranslation, "自定义翻译往返")
	p := d
	p.CustomTranslation.APIKey = "masked-test-key"
	for _, endpoint := range []string{"https://translate.example/api", "http://127.0.0.1:1188/translate", "http://[::1]:1188/translate"} {
		p.CustomTranslation.Endpoint = endpoint
		portKind(t, p.Validate(), 0, endpoint)
	}
	for _, endpoint := range []string{"http://translate.example/api", "ftp://translate.example/api", "https://translate.example/\napi"} {
		p := d
		p.CustomTranslation.Endpoint = endpoint
		portKind(t, p.Validate(), PreferencesInvalidCustomTranslation, endpoint)
	}
	p = d
	p.CustomTranslation.APIKey = strings.Repeat("x", 4097)
	portKind(t, p.Validate(), PreferencesInvalidCustomTranslation, "凭据上限")
}

func TestPortBSmartPunctuationSubSwitches(t *testing.T) {
	// rust: preferences/tests.rs::smart_punctuation_sub_switches_survive_a_save
	s := portStore(t)
	keys := []string{"smart_punctuation_space_convert", "smart_punctuation_direct_digit", "smart_punctuation_direct_letter"}
	parent := DefaultPreferences().SmartPunctuation
	if !parent {
		t.Error("智能标点默认关")
	}
	defaults := portObject(t, DefaultPreferences())
	if defaults[keys[0]] != false || defaults[keys[1]] != parent || defaults[keys[2]] != parent {
		t.Error("子开关默认值")
	}
	legacy := portObject(t, DefaultPreferencesSnapshot())
	legacyPreferences := portSection(t, legacy, "preferences")
	for _, key := range keys {
		if !portHas(legacyPreferences, key) {
			t.Fatalf("旧文档删除前缺少必有字段 %s", key)
		}
		delete(legacyPreferences, key)
	}
	portWrite(t, s.Path(), portMarshal(t, legacy))
	loaded := portLoad(t, s).Preferences
	if loaded.SmartPunctuationSpaceConvert || loaded.SmartPunctuationDirectDigit != parent || loaded.SmartPunctuationDirectLetter != parent {
		t.Error("旧文档子开关默认值")
	}
	for revision, key := range keys {
		v := portObject(t, DefaultPreferences())
		for _, other := range keys {
			v[other] = false
		}
		v[key] = true
		saved := portSave(t, s, uint64(revision), portMust[Preferences](t, v))
		p := saved.Preferences
		if p.SmartPunctuationSpaceConvert != (key == keys[0]) || p.SmartPunctuationDirectDigit != (key == keys[1]) || p.SmartPunctuationDirectLetter != (key == keys[2]) {
			t.Error("开关写入相邻字段")
		}
		portExpectEqual(t, portLoad(t, s), saved, "子开关往返")
	}
}

func TestPortBCapsLockPunctuation(t *testing.T) {
	// rust: preferences/tests.rs::caps_lock_ascii_punctuation_defaults_off_and_survives_a_save
	s := portStore(t)
	if DefaultPreferences().CapsLockASCIIPunctuation {
		t.Error("大写锁定标点默认开")
	}
	legacy := portObject(t, DefaultPreferencesSnapshot())
	legacyPreferences := portSection(t, legacy, "preferences")
	if !portHas(legacyPreferences, "caps_lock_ascii_punctuation") {
		t.Fatal("旧文档删除前缺少 caps_lock_ascii_punctuation")
	}
	delete(legacyPreferences, "caps_lock_ascii_punctuation")
	portWrite(t, s.Path(), portMarshal(t, legacy))
	if portLoad(t, s).Preferences.CapsLockASCIIPunctuation {
		t.Error("旧文档大写锁定标点默认开")
	}
	p := DefaultPreferences()
	p.CapsLockASCIIPunctuation = true
	saved := portSave(t, s, 0, p)
	if !saved.Preferences.CapsLockASCIIPunctuation {
		t.Error("开启未保持")
	}
	portExpectEqual(t, portLoad(t, s), saved, "大写锁定标点往返")
}
