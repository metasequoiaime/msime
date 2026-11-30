package prefs

import (
	"strings"
	"testing"
)

func TestPortBTouchLayout(t *testing.T) {
	// rust: preferences/tests.rs::touch_keyboard_layout_defaults_and_roundtrips_without_rewriting_legacy_files
	s := portStore(t)
	data := portBLegacyWithout(t, s, "touch_keyboard_layout")
	if portLoad(t, s).Preferences.TouchKeyboardLayout != TouchLayoutTwentySixKey {
		t.Error("旧布局默认值")
	}
	portBUnchanged(t, s, data)
	var saved PreferencesSnapshot
	for revision, layout := range []TouchKeyboardLayout{TouchLayoutNineKey, TouchLayoutHandwriting, TouchLayoutFourteenKey} {
		p := DefaultPreferences()
		p.TouchKeyboardLayout = layout
		saved = portSave(t, s, uint64(revision), p)
		if portLoad(t, s).Preferences.TouchKeyboardLayout != layout {
			t.Error("布局未保持")
		}
	}
	if portAt(portObject(t, saved), "preferences", "touch_keyboard_layout") != "fourteen_key" {
		t.Error("14键线值")
	}
	v := portObject(t, saved)
	portSection(t, v, "preferences")["touch_keyboard_layout"] = "future_layout"
	data = portMarshal(t, v)
	portWrite(t, s.Path(), data)
	if _, err := s.Load(); err == nil {
		t.Error("未知布局被接受")
	}
	portBUnchanged(t, s, data)
}

func TestPortBTouchVisibility(t *testing.T) {
	// rust: preferences/tests.rs::touch_keyboard_scheme_visibility_matches_apple_order_and_fallback_contract
	s := portStore(t)
	data := portBLegacyWithout(t, s, "touch_keyboard_schemes")
	loaded := portLoad(t, s)
	portExpectEqual(t, loaded.Preferences.TouchKeyboardSchemes.Enabled, NewTouchKeyboardSchemeSet(LegacyDefaultEnabledTouchKeyboardSchemes[:]...), "旧名单")
	if loaded.Preferences.TouchKeyboardSchemes.Selected != nil {
		t.Error("旧文档应无选中")
	}
	portBUnchanged(t, s, data)
	p := DefaultPreferences()
	p.TouchKeyboardSchemes = TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeNineKey, TouchSchemeHandwriting), Selected: portPointer(TouchSchemeHandwriting)}
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s), saved, "可见方案往返")
	for _, v := range []map[string]any{{"enabled": []string{}, "selected": nil}, {"enabled": []string{"nine_key"}, "selected": "handwriting"}} {
		invalid := portObject(t, saved)
		portSection(t, invalid, "preferences")["touch_keyboard_schemes"] = v
		data = portMarshal(t, invalid)
		portWrite(t, s.Path(), data)
		_, err := s.Save(1, DefaultPreferences())
		portKind(t, err, PreferencesInvalidTouchKeyboardSchemes, "不合法方案")
		portBUnchanged(t, s, data)
	}
	unknown := portObject(t, saved)
	portSection(t, unknown, "preferences")["touch_keyboard_schemes"] = map[string]any{"enabled": []string{"nine_key", "future_scheme"}, "selected": "nine_key"}
	data = portMarshal(t, unknown)
	portWrite(t, s.Path(), data)
	loaded = portLoad(t, s)
	portExpectEqual(t, loaded.Preferences.TouchKeyboardSchemes.Enabled, NewTouchKeyboardSchemeSet(TouchSchemeNineKey), "未知方案丢弃")
	portExpectEqual(t, loaded.Preferences.TouchKeyboardSchemes.Selected, portPointer(TouchSchemeNineKey), "保留选中")
	portBUnchanged(t, s, data)
}

func TestPortBRetiredTouchScheme(t *testing.T) {
	// rust: preferences/tests.rs::retired_thoughtful_reply_touch_scheme_is_migrated_on_read
	for _, scheme := range AllTouchKeyboardSchemes {
		if portTree(t, scheme) == "thoughtful_reply" {
			t.Error("退役方案仍在枚举")
		}
	}
	if _, err := portFrom[TouchKeyboardScheme]("thoughtful_reply"); err == nil {
		t.Error("退役方案被读取")
	}
	s := portStore(t)
	saved := portSave(t, s, 0, DefaultPreferences())
	for _, c := range []struct {
		stored   map[string]any
		enabled  TouchKeyboardSchemeSet
		selected TouchKeyboardScheme
	}{
		{map[string]any{"enabled": []string{"wubi", "thoughtful_reply", "handwriting"}, "selected": "thoughtful_reply"}, NewTouchKeyboardSchemeSet(TouchSchemeWubi, TouchSchemeHandwriting), TouchSchemeWubi},
		{map[string]any{"enabled": []string{"nine_key", "thoughtful_reply"}, "selected": "nine_key"}, NewTouchKeyboardSchemeSet(TouchSchemeNineKey), TouchSchemeNineKey},
		{map[string]any{"enabled": []string{"thoughtful_reply"}, "selected": "thoughtful_reply"}, NewTouchKeyboardSchemeSet(TouchSchemeQuanpin), TouchSchemeQuanpin},
		{map[string]any{"selected": "thoughtful_reply"}, NewTouchKeyboardSchemeSet(LegacyDefaultEnabledTouchKeyboardSchemes[:]...), TouchSchemeQuanpin},
	} {
		legacy := portObject(t, saved)
		portSection(t, legacy, "preferences")["touch_keyboard_schemes"] = c.stored
		data := portMarshal(t, legacy)
		portWrite(t, s.Path(), data)
		loaded := portLoad(t, s)
		portExpectEqual(t, loaded.Preferences.TouchKeyboardSchemes.Enabled, c.enabled, "迁移启用表")
		portExpectEqual(t, loaded.Preferences.TouchKeyboardSchemes.Selected, portPointer(c.selected), "迁移选中")
		portKind(t, loaded.Preferences.Validate(), 0, "迁移后合法")
		portBUnchanged(t, s, data)
		unchanged := portSave(t, s, loaded.Revision, loaded.Preferences)
		portExpectEqual(t, unchanged, loaded, "无改动保存")
		portBUnchanged(t, s, data)
		changed := loaded.Preferences
		if changed.CandidatePageSize == 5 {
			changed.CandidatePageSize = 6
		} else {
			changed.CandidatePageSize = 5
		}
		resaved := portSave(t, s, loaded.Revision, changed)
		if strings.Contains(string(portMarshal(t, portAt(portDisk(t, s), "preferences", "touch_keyboard_schemes"))), "thoughtful_reply") {
			t.Error("真正保存仍写退役方案")
		}
		portExpectEqual(t, portLoad(t, s), resaved, "迁移后保存")
	}
}

func TestPortBTouchOptInSchemes(t *testing.T) {
	// rust: preferences/tests.rs::cantonese_zhuyin_and_vietnamese_touch_schemes_are_appended_and_opt_in
	want := []TouchKeyboardScheme{TouchSchemeQuanpin, TouchSchemeNineKey, TouchSchemeXiaohe, TouchSchemeZiranma, TouchSchemeMicrosoft, TouchSchemeShoudao, TouchSchemeWubi, TouchSchemeHandwriting}
	portExpectEqual(t, DefaultEnabledTouchKeyboardSchemes[:], want, "新装中文列表")
	for _, scheme := range []TouchKeyboardScheme{TouchSchemeJapaneseNineKey, TouchSchemeJapanese, TouchSchemeKorean} {
		if DefaultTouchKeyboardSchemePreferences().Enabled.Contains(scheme) {
			t.Error("日文韩文默认启用")
		}
	}
	portExpectEqual(t, AllTouchKeyboardSchemes[11:], []TouchKeyboardScheme{TouchSchemeCantonese, TouchSchemeZhuyin, TouchSchemeVietnamese, TouchSchemeTibetan, TouchSchemeStroke, TouchSchemeZhuyinNineKey, TouchSchemeFourteenKey, TouchSchemeNineKeyShuangpin, TouchSchemeEighteenKey, TouchSchemeCantoneseShuangpin}, "追加顺序")
	if len(AllTouchKeyboardSchemes) != 21 {
		t.Error("方案数量")
	}
	legacy := NewTouchKeyboardSchemeSet(LegacyDefaultEnabledTouchKeyboardSchemes[:]...)
	for _, scheme := range []TouchKeyboardScheme{TouchSchemeFourteenKey, TouchSchemeNineKeyShuangpin} {
		if legacy.Contains(scheme) {
			t.Error("旧名单包含新布局")
		}
	}
	for _, c := range []struct {
		scheme TouchKeyboardScheme
		id     string
	}{{TouchSchemeCantonese, "cantonese"}, {TouchSchemeCantoneseShuangpin, "cantonese_shuangpin"}, {TouchSchemeZhuyin, "zhuyin"}, {TouchSchemeVietnamese, "vietnamese"}, {TouchSchemeTibetan, "tibetan"}, {TouchSchemeStroke, "stroke"}, {TouchSchemeZhuyinNineKey, "zhuyin_nine_key"}, {TouchSchemeFourteenKey, "fourteen_key"}, {TouchSchemeNineKeyShuangpin, "nine_key_shuangpin"}} {
		if portTree(t, c.scheme) != c.id || portMust[TouchKeyboardScheme](t, c.id) != c.scheme {
			t.Errorf("方案ID:%s", c.id)
		}
		if DefaultTouchKeyboardSchemePreferences().Enabled.Contains(c.scheme) {
			t.Errorf("默认启用:%s", c.id)
		}
	}
	portExpectEqual(t, NewTouchKeyboardSchemeSet(AllTouchKeyboardSchemes[:]...).Schemes(), AllTouchKeyboardSchemes[:], "集合排序")
	s := portStore(t)
	p := DefaultPreferences()
	p.Scheme = InputSchemeZhuyin
	p.TouchKeyboardSchemes = TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeQuanpin, TouchSchemeZhuyin), Selected: portPointer(TouchSchemeZhuyin)}
	saved := portSave(t, s, 0, p)
	if !portSameJSON(t, portAt(portDisk(t, s), "preferences", "touch_keyboard_schemes"), map[string]any{"enabled": []string{"quanpin", "zhuyin"}, "selected": "zhuyin"}) {
		t.Error("注音名单线值")
	}
	portExpectEqual(t, portLoad(t, s), saved, "注音往返")
}

func TestPortBUpgradeTouchSchemeList(t *testing.T) {
	// rust: preferences/tests.rs::upgrade_without_a_stored_touch_scheme_list_keeps_the_previous_default
	legacy := NewTouchKeyboardSchemeSet(LegacyDefaultEnabledTouchKeyboardSchemes[:]...)
	current := NewTouchKeyboardSchemeSet(DefaultEnabledTouchKeyboardSchemes[:]...)
	for _, scheme := range []TouchKeyboardScheme{TouchSchemeJapaneseNineKey, TouchSchemeJapanese, TouchSchemeKorean} {
		if !legacy.Contains(scheme) || current.Contains(scheme) {
			t.Error("旧名单保留日文韩文")
		}
	}
	for _, scheme := range DefaultEnabledTouchKeyboardSchemes {
		if !legacy.Contains(scheme) {
			t.Error("当前方案不在旧名单")
		}
	}
	s := portStore(t)
	for _, stored := range []any{nil, map[string]any{"selected": "korean"}} {
		snapshot := DefaultPreferencesSnapshot()
		snapshot.Revision = 3
		snapshot.Preferences.CandidatePageSize = 7
		v := portObject(t, snapshot)
		preferences := portSection(t, v, "preferences")
		if stored == nil {
			delete(preferences, "touch_keyboard_schemes")
		} else {
			preferences["touch_keyboard_schemes"] = stored
		}
		portWrite(t, s.Path(), portMarshal(t, v))
		loaded := portLoad(t, s)
		portExpectEqual(t, loaded.Preferences.TouchKeyboardSchemes.Enabled, legacy, "升级名单")
		var selected *TouchKeyboardScheme
		if stored != nil {
			selected = portPointer(TouchSchemeKorean)
		}
		portExpectEqual(t, loaded.Preferences.TouchKeyboardSchemes.Selected, selected, "旧选中")
		first, err := s.WriteFirstDocument()
		if err != nil {
			t.Fatal(err)
		}
		portExpectEqual(t, first, loaded, "已有文档不重写")
		changed := loaded.Preferences
		changed.CandidatePageSize = 6
		portSave(t, s, loaded.Revision, changed)
		enabled := portMust[[]TouchKeyboardScheme](t, portAt(portDisk(t, s), "preferences", "touch_keyboard_schemes", "enabled"))
		portExpectEqual(t, enabled, LegacyDefaultEnabledTouchKeyboardSchemes[:], "显式写名单")
		portExpectEqual(t, portLoad(t, s).Preferences.TouchKeyboardSchemes.Enabled, legacy, "升级重读")
	}
	damaged := portObject(t, DefaultPreferencesSnapshot())
	p := portSection(t, damaged, "preferences")
	delete(p, "touch_keyboard_schemes")
	p["candidate_page_size"] = 7
	p["learning"] = "yes"
	portWrite(t, s.Path(), portMarshal(t, damaged))
	out, err := s.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if !out.Recovered {
		t.Fatal("类型损坏文档未恢复")
	}
	if out.Snapshot.Preferences.CandidatePageSize != 7 {
		t.Error("恢复丢失候选数")
	}
	portExpectEqual(t, out.Snapshot.Preferences.TouchKeyboardSchemes.Enabled, legacy, "恢复保留旧名单")
}

func TestPortBTouchSpellingPosition(t *testing.T) {
	// rust: preferences/tests.rs::touch_spelling_position_defaults_to_the_editor_independently_of_the_candidate_window
	d := DefaultPreferences()
	portExpectEqual(t, d.CandidatePreeditStyle, CandidatePreeditPinyin, "候选窗默认拼音枚举")
	portExpectEqual(t, d.TouchSpellingPosition, TouchSpellingEditor, "触屏默认编辑器枚举")
	if portTree(t, d.CandidatePreeditStyle) != "pinyin" || portTree(t, d.TouchSpellingPosition) != "editor" {
		t.Error("拼写位置默认值")
	}
	s := portStore(t)
	portBLegacyWithout(t, s, "touch_spelling_position")
	portExpectEqual(t, portLoad(t, s).Preferences.TouchSpellingPosition, TouchSpellingEditor, "旧文档拼写位置枚举")
	if portTree(t, portLoad(t, s).Preferences.TouchSpellingPosition) != "editor" {
		t.Error("旧文档位置")
	}
	v := portObject(t, DefaultPreferences())
	v["touch_spelling_position"] = "candidate_bar"
	p := DefaultPreferences()
	p.TouchSpellingPosition = TouchSpellingCandidateBar
	portExpectEqual(t, portMust[Preferences](t, v), p, "拼写位置JSON输入等价")
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s).Preferences.TouchSpellingPosition, TouchSpellingCandidateBar, "保存拼写位置枚举")
	portExpectEqual(t, saved.Preferences.CandidatePreeditStyle, CandidatePreeditPinyin, "保存候选窗拼音枚举")
	if portTree(t, portLoad(t, s).Preferences.TouchSpellingPosition) != "candidate_bar" || portTree(t, saved.Preferences.CandidatePreeditStyle) != "pinyin" {
		t.Error("候选窗与触屏拼写未独立")
	}
	for _, row := range []struct {
		position TouchSpellingPosition
		name     string
	}{{TouchSpellingCandidateBar, "candidate_bar"}, {TouchSpellingEditor, "editor"}} {
		if portTree(t, row.position) != row.name {
			t.Errorf("位置枚举线值:%s", row.name)
		}
		if portTree(t, portMust[TouchSpellingPosition](t, row.name)) != row.name {
			t.Errorf("位置线值:%s", row.name)
		}
	}
}

func TestPortBTouchSpacing(t *testing.T) {
	// rust: preferences/tests.rs::touch_keyboard_spacing_uses_apple_defaults_bounds_and_legacy_roundtrip
	s := portStore(t)
	data := portBLegacyWithout(t, s, "touch_key_spacing_tenths", "touch_row_spacing_tenths", "touch_keyboard_height_adjustment", "touch_voice_shortcut", "touch_number_keypad_order", "touch_twenty_six_key_number_layout", "touch_shuangpin_key_hints")
	loaded := portLoad(t, s)
	portExpectEqual(t, loaded.Preferences.TouchKeySpacingTenths, uint8(60), "旧文档键间距")
	portExpectEqual(t, loaded.Preferences.TouchRowSpacingTenths, uint8(70), "旧文档行间距")
	portExpectEqual(t, loaded.Preferences.TouchKeyboardHeightAdjustment, int8(0), "旧文档高度")
	portExpectEqual(t, loaded.Preferences.TouchVoiceShortcut, false, "旧文档语音快捷键")
	portExpectEqual(t, loaded.Preferences.TouchNumberKeypadOrder, NumberKeypadPhone, "旧文档电话键盘枚举")
	portExpectEqual(t, loaded.Preferences.TouchTwentySixKeyNumberLayout, TwentySixKeyNumberRow, "旧文档数字行枚举")
	portExpectEqual(t, loaded.Preferences.TouchShuangpinKeyHints, false, "旧文档双拼提示")
	v := portObject(t, loaded.Preferences)
	for key, want := range map[string]any{"touch_key_spacing_tenths": 60, "touch_row_spacing_tenths": 70, "touch_keyboard_height_adjustment": 0, "touch_voice_shortcut": false, "touch_number_keypad_order": "phone", "touch_twenty_six_key_number_layout": "row", "touch_shuangpin_key_hints": false} {
		if !portSameJSON(t, v[key], want) {
			t.Errorf("%s默认值", key)
		}
	}
	if DefaultPreferences().TouchShuangpinKeyHints {
		t.Error("提示默认开")
	}
	portBUnchanged(t, s, data)
	changes := map[string]any{"touch_key_spacing_tenths": 35, "touch_row_spacing_tenths": 95, "touch_keyboard_height_adjustment": 24, "touch_voice_shortcut": true, "touch_number_keypad_order": "calculator", "touch_twenty_six_key_number_layout": "nine_key", "touch_shuangpin_key_hints": false}
	v = portObject(t, DefaultPreferences())
	for key, value := range changes {
		v[key] = value
	}
	p := DefaultPreferences()
	p.TouchKeySpacingTenths = 35
	p.TouchRowSpacingTenths = 95
	p.TouchKeyboardHeightAdjustment = 24
	p.TouchVoiceShortcut = true
	p.TouchNumberKeypadOrder = NumberKeypadCalculator
	p.TouchTwentySixKeyNumberLayout = TwentySixKeyNumberNineKey
	p.TouchShuangpinKeyHints = false
	portExpectEqual(t, portMust[Preferences](t, v), p, "触屏间距JSON输入等价")
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, saved.Preferences.TouchNumberKeypadOrder, NumberKeypadCalculator, "保存计算器键盘枚举")
	portExpectEqual(t, portTree(t, NumberKeypadCalculator), "calculator", "计算器枚举线值")
	portExpectEqual(t, saved.Preferences.TouchTwentySixKeyNumberLayout, TwentySixKeyNumberNineKey, "保存九键数字层枚举")
	portExpectEqual(t, portTree(t, TwentySixKeyNumberNineKey), "nine_key", "九键数字层枚举线值")
	portExpectEqual(t, saved.Preferences.TouchKeySpacingTenths, uint8(35), "保存键间距")
	portExpectEqual(t, saved.Preferences.TouchRowSpacingTenths, uint8(95), "保存行间距")
	portExpectEqual(t, saved.Preferences.TouchKeyboardHeightAdjustment, int8(24), "保存高度")
	portExpectEqual(t, saved.Preferences.TouchVoiceShortcut, true, "保存语音快捷键")
	if saved.Preferences.TouchShuangpinKeyHints || portLoad(t, s).Preferences.TouchShuangpinKeyHints {
		t.Error("提示false未保持")
	}
	for key, want := range changes {
		if !portSameJSON(t, portAt(portObject(t, saved.Preferences), key), want) {
			t.Errorf("%s未保存", key)
		}
	}
	for _, c := range []struct {
		key   string
		value int
	}{{"touch_key_spacing_tenths", 29}, {"touch_key_spacing_tenths", 61}, {"touch_row_spacing_tenths", 39}, {"touch_row_spacing_tenths", 101}, {"touch_keyboard_height_adjustment", -13}, {"touch_keyboard_height_adjustment", 49}} {
		v := portObject(t, saved.Preferences)
		v[c.key] = c.value
		p := saved.Preferences
		switch c.key {
		case "touch_key_spacing_tenths":
			p.TouchKeySpacingTenths = uint8(c.value)
		case "touch_row_spacing_tenths":
			p.TouchRowSpacingTenths = uint8(c.value)
		case "touch_keyboard_height_adjustment":
			p.TouchKeyboardHeightAdjustment = int8(c.value)
		}
		portExpectEqual(t, portMust[Preferences](t, v), p, "非法间距JSON输入等价")
		portKind(t, p.Validate(), PreferencesInvalidTouchKeyboardSpacing, c.key)
	}
}
