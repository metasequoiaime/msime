package prefs

import "testing"

func TestPortBRememberChineseScheme(t *testing.T) {
	// rust: preferences/tests.rs::remembered_chinese_scheme_roundtrips_without_changing_legacy_files
	s := portStore(t)
	data := portWriteLegacy(t, s)
	if portLoad(t, s).Preferences.LastChineseScheme != nil {
		t.Error("旧文档不应记住方案")
	}
	portBUnchanged(t, s, data)
	for revision, scheme := range []ChineseScheme{ChineseSchemeQuanpin, ChineseSchemeShuangpin, ChineseSchemeWubi} {
		p := DefaultPreferences()
		p.Scheme = InputSchemeJapanese
		p.LastChineseScheme = portPointer(scheme)
		saved := portSave(t, s, uint64(revision), p)
		portExpectEqual(t, portLoad(t, s), saved, "日文返回方案")
	}
	p := DefaultPreferences()
	p.Scheme = InputSchemeKorean
	p.LastChineseScheme = portPointer(ChineseSchemeWubi)
	saved := portSave(t, s, 3, p)
	portExpectEqual(t, portLoad(t, s), saved, "韩文返回方案")
	if portAt(portObject(t, saved.Preferences), "scheme") != "korean" {
		t.Error("韩文线值")
	}
	if _, err := portFrom[ChineseScheme]("korean"); err == nil {
		t.Error("韩文被当中文方案")
	}
	invalid := portObject(t, portLoad(t, s))
	portSection(t, invalid, "preferences")["last_chinese_scheme"] = "japanese"
	data = portMarshal(t, invalid)
	portWrite(t, s.Path(), data)
	if _, err := s.Save(3, DefaultPreferences()); err == nil {
		t.Error("损坏返回方案被覆盖")
	}
	portBUnchanged(t, s, data)
}

func TestPortBLanguageSchemeWireNames(t *testing.T) {
	// rust: preferences/tests.rs::cantonese_zhuyin_and_vietnamese_schemes_round_trip_under_their_wire_names
	s := portStore(t)
	for revision, c := range []struct {
		scheme InputScheme
		name   string
	}{{InputSchemeCantonese, "cantonese"}, {InputSchemeZhuyin, "zhuyin"}, {InputSchemeVietnamese, "vietnamese"}, {InputSchemeStroke, "stroke"}} {
		p := DefaultPreferences()
		p.Scheme = c.scheme
		saved := portSave(t, s, uint64(revision), p)
		portExpectEqual(t, portLoad(t, s), saved, c.name)
		if portAt(portObject(t, saved.Preferences), "scheme") != c.name {
			t.Error("方案线值")
		}
	}
	for revision, c := range []struct {
		scheme ChineseScheme
		name   string
	}{{ChineseSchemeCantonese, "cantonese"}, {ChineseSchemeZhuyin, "zhuyin"}, {ChineseSchemeStroke, "stroke"}} {
		p := DefaultPreferences()
		p.Scheme = InputSchemeVietnamese
		p.LastChineseScheme = portPointer(c.scheme)
		saved := portSave(t, s, uint64(revision+4), p)
		portExpectEqual(t, portLoad(t, s), saved, c.name)
		if portAt(portObject(t, saved.Preferences), "last_chinese_scheme") != c.name {
			t.Error("返回方案线值")
		}
	}
	if _, err := portFrom[ChineseScheme]("vietnamese"); err == nil {
		t.Error("越南语被当中文方案")
	}
	for _, c := range []struct {
		ch    ChineseScheme
		input InputScheme
	}{{ChineseSchemeCantonese, InputSchemeCantonese}, {ChineseSchemeZhuyin, InputSchemeZhuyin}, {ChineseSchemeStroke, InputSchemeStroke}} {
		if c.ch.InputScheme() != c.input {
			t.Error("中文方案转换")
		}
	}
}

func TestPortBTibetanScheme(t *testing.T) {
	// rust: preferences/tests.rs::tibetan_scheme_round_trips_and_keeps_the_last_chinese_scheme
	s := portStore(t)
	p := DefaultPreferences()
	p.Scheme = InputSchemeTibetan
	p.LastChineseScheme = portPointer(ChineseSchemeWubi)
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s), saved, "藏文往返")
	v := portObject(t, saved.Preferences)
	if v["scheme"] != "tibetan" || v["last_chinese_scheme"] != "wubi" {
		t.Error("藏文线值")
	}
	if portMust[InputScheme](t, "tibetan") != InputSchemeTibetan {
		t.Error("藏文读取")
	}
	if _, err := portFrom[ChineseScheme]("tibetan"); err == nil {
		t.Error("藏文被当中文方案")
	}
}

func TestPortBVietnameseDefaults(t *testing.T) {
	// rust: preferences/tests.rs::vietnamese_preferences_default_when_absent_and_round_trip
	s := portStore(t)
	document := portObject(t, DefaultPreferencesSnapshot())
	if !portSameJSON(t, portAt(document, "preferences", "vietnamese"), map[string]string{"input_method": "telex", "tone_style": "modern"}) {
		t.Error("越南语默认线值")
	}
	delete(portSection(t, document, "preferences"), "vietnamese")
	data := portMarshal(t, document)
	portWrite(t, s.Path(), data)
	loaded := portLoad(t, s)
	portExpectEqual(t, loaded.Preferences.Vietnamese, VietnamesePreferences{InputMethod: VietnameseTelex, ToneStyle: VietnameseToneModern}, "越南语旧文档枚举默认")
	if !portSameJSON(t, loaded.Preferences.Vietnamese, map[string]string{"input_method": "telex", "tone_style": "modern"}) {
		t.Error("越南语旧文档默认")
	}
	portBUnchanged(t, s, data)
	saved := portSave(t, s, 0, loaded.Preferences)
	v := portObject(t, DefaultPreferences())
	v["vietnamese"] = map[string]string{"input_method": "vni", "tone_style": "classic"}
	p := DefaultPreferences()
	p.Vietnamese = VietnamesePreferences{InputMethod: VietnameseVni, ToneStyle: VietnameseToneClassic}
	portExpectEqual(t, portMust[Preferences](t, v), p, "越南语JSON输入等价")
	saved = portSave(t, s, saved.Revision, p)
	portExpectEqual(t, portLoad(t, s), saved, "越南语往返")
	if !portSameJSON(t, portAt(portObject(t, saved.Preferences), "vietnamese"), v["vietnamese"]) {
		t.Error("越南语显式线值")
	}
	partial := portMust[VietnamesePreferences](t, map[string]string{"tone_style": "classic"})
	portExpectEqual(t, partial.InputMethod, VietnameseTelex, "越南语部分对象默认输入法")
	portExpectEqual(t, partial.ToneStyle, VietnameseToneClassic, "越南语部分对象声调")
	if !portSameJSON(t, partial, map[string]string{"input_method": "telex", "tone_style": "classic"}) {
		t.Error("越南语部分默认")
	}
}

func TestPortBKoreanLayout(t *testing.T) {
	// rust: preferences/tests.rs::korean_layout_loads_legacy_files_and_roundtrips_romaja
	s := portStore(t)
	data := portBLegacyWithout(t, s, "korean")
	loaded := portLoad(t, s)
	portExpectEqual(t, loaded.Preferences.Korean.Layout, KoreanDubeolsik, "韩文旧文档布局枚举")
	if portAt(portObject(t, loaded.Preferences.Korean), "layout") != "dubeolsik" {
		t.Error("韩文旧文档默认")
	}
	portBUnchanged(t, s, data)
	v := portObject(t, loaded.Preferences)
	v["korean"] = map[string]string{"layout": "romaja"}
	p := loaded.Preferences
	p.Korean.Layout = KoreanRomaja
	portExpectEqual(t, portMust[Preferences](t, v), p, "韩文JSON输入等价")
	saved := portSave(t, s, loaded.Revision, p)
	portExpectEqual(t, portLoad(t, s), saved, "韩文往返")
	if portAt(portObject(t, saved.Preferences), "korean", "layout") != "romaja" {
		t.Error("韩文线值")
	}
}

func TestPortBCantoneseInputMethod(t *testing.T) {
	// rust: preferences/tests.rs::cantonese_input_method_is_omitted_at_default_and_roundtrips_shuangpin
	s := portStore(t)
	document := portObject(t, DefaultPreferencesSnapshot())
	if portHas(document, "preferences", "cantonese") {
		t.Error("默认粤语段落写出")
	}
	data := portMarshal(t, document)
	portWrite(t, s.Path(), data)
	loaded := portLoad(t, s)
	portExpectEqual(t, loaded.Preferences.Cantonese.InputMethod, CantoneseJyutping, "粤语旧文档输入法枚举")
	if portAt(portObject(t, loaded.Preferences.Cantonese), "input_method") != "jyutping" {
		t.Error("默认粤拼")
	}
	portBUnchanged(t, s, data)
	v := portObject(t, loaded.Preferences)
	v["cantonese"] = map[string]string{"input_method": "shuangpin"}
	p := loaded.Preferences
	p.Cantonese.InputMethod = CantoneseShuangpin
	portExpectEqual(t, portMust[Preferences](t, v), p, "粤语JSON输入等价")
	saved := portSave(t, s, loaded.Revision, p)
	portExpectEqual(t, portLoad(t, s), saved, "粤语双拼")
	if portAt(portObject(t, saved.Preferences), "cantonese", "input_method") != "shuangpin" {
		t.Error("粤语线值")
	}
	p = saved.Preferences
	p.Cantonese.InputMethod = CantoneseJyutping
	reverted := portSave(t, s, saved.Revision, p)
	if portHas(portObject(t, reverted.Preferences), "cantonese") {
		t.Error("恢复默认仍写段落")
	}
}

func TestPortBVietnameseInvalid(t *testing.T) {
	// rust: preferences/tests.rs::vietnamese_preferences_reject_unknown_members_and_values
	v := portObject(t, DefaultPreferences())
	v["vietnamese"] = map[string]any{"input_method": "telex", "layout": "us"}
	portExpectEqual(t, portUnknownPaths(t, v), [][]string{{"vietnamese", "layout"}}, "未知成员")
	for _, invalid := range []map[string]string{{"input_method": "viqr"}, {"tone_style": "old"}} {
		if _, err := portFrom[VietnamesePreferences](invalid); err == nil {
			t.Error("非法越南语段落被接受")
		}
		v := portObject(t, DefaultPreferences())
		v["vietnamese"] = invalid
		portBRejectRead(t, v)
	}
}
