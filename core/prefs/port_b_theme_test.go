package prefs

import (
	"msime/core/theme"
	"testing"
)

func TestPortBAppearanceLegacy(t *testing.T) {
	// rust: preferences/tests.rs::appearance_preferences_absent_defaults_and_roundtrip
	s := portStore(t)
	data := portBLegacyWithout(t, s, "theme", "settings_theme", "toolbar_theme", "screen_keyboard_theme", "global_theme", "custom_theme", "candidate_follow_cursor", "input_mode_hud", "input_mode_focus_hud", "input_mode_status_item", "expand_candidates", "show_candidate_expand_button")
	loaded := portLoad(t, s)
	defaults := DefaultPreferences()
	if defaults.InputModeFocusHud || loaded.Preferences.InputModeFocusHud || defaults.InputModeStatusItem || loaded.Preferences.InputModeStatusItem || defaults.ExpandCandidates || loaded.Preferences.ExpandCandidates || !loaded.Preferences.ShowCandidateExpandButton {
		t.Error("外观默认开关不符")
	}
	want := DefaultPreferencesSnapshot()
	want.Preferences.GlobalTheme = theme.System
	want.Preferences.CustomTheme = CustomTheme{}
	portExpectEqual(t, loaded, want, "旧文档")
	portExpectEqual(t, loaded.Preferences.QuanpinHelpcode, DefaultQuanpinHelpcode(), "全拼辅助码")
	portExpectEqual(t, loaded.Preferences.ShuangpinHelpcode, DefaultShuangpinHelpcode(), "双拼辅助码")
	portBUnchanged(t, s, data)
	p := DefaultPreferences()
	p.Theme = ThemeModeLight
	p.SettingsTheme = SettingsThemeDark
	p.ToolbarTheme = SettingsThemeLight
	p.CandidateFollowCursor = false
	p.InputModeHud = false
	p.InputModeFocusHud = true
	p.InputModeStatusItem = true
	p.ExpandCandidates = true
	p.ShowCandidateExpandButton = false
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s), saved, "保存")
	q := portLoad(t, s).Preferences
	if !q.InputModeFocusHud || q.RestoredToDefaults().InputModeFocusHud || !q.InputModeStatusItem || !q.ExpandCandidates || q.ShowCandidateExpandButton {
		t.Error("显式开关未保持")
	}
}

func TestPortBCharacterWidth(t *testing.T) {
	// rust: preferences/tests.rs::character_width_defaults_for_legacy_files_and_roundtrips
	s := portStore(t)
	portBLegacyWithout(t, s, "character_width")
	if portLoad(t, s).Preferences.CharacterWidth != CharacterWidthHalfwidth {
		t.Error("旧文档非半角")
	}
	p := DefaultPreferences()
	p.CharacterWidth = CharacterWidthFullwidth
	saved := portSave(t, s, 0, p)
	if portLoad(t, s).Preferences.CharacterWidth != CharacterWidthFullwidth {
		t.Error("全角未保存")
	}
	document := portObject(t, saved)
	if portAt(document, "preferences", "character_width") != "fullwidth" {
		t.Error("全角线值")
	}
	invalid := portSection(t, document, "preferences")
	invalid["character_width"] = "invalid"
	portBRejectRead(t, invalid)
}

func TestPortBToolbarTheme(t *testing.T) {
	// rust: preferences/tests.rs::toolbar_theme_roundtrips_independently_and_rejects_unknown_values
	s := portStore(t)
	for revision, value := range []SettingsTheme{SettingsThemeDark, SettingsThemeLight, SettingsThemeFollow} {
		p := DefaultPreferences()
		p.Theme = ThemeModeSystem
		p.SettingsTheme = SettingsThemeLight
		p.CandidateTheme = SettingsThemeDark
		p.ToolbarTheme = value
		saved := portSave(t, s, uint64(revision), p)
		portExpectEqual(t, portLoad(t, s), saved, "主题独立往返")
	}
	v := portObject(t, DefaultPreferences())
	v["toolbar_theme"] = "system"
	portBRejectRead(t, v)
}

func TestPortBScreenKeyboardTheme(t *testing.T) {
	// rust: preferences/tests.rs::screen_keyboard_theme_roundtrips_independently
	s := portStore(t)
	for revision, value := range []SettingsTheme{SettingsThemeDark, SettingsThemeLight, SettingsThemeFollow} {
		p := DefaultPreferences()
		p.Theme = ThemeModeSystem
		p.ToolbarTheme = SettingsThemeDark
		p.ScreenKeyboardTheme = value
		saved := portSave(t, s, uint64(revision), p)
		portExpectEqual(t, portLoad(t, s), saved, "键盘主题独立往返")
	}
	v := portObject(t, DefaultPreferences())
	v["screen_keyboard_theme"] = "system"
	portBRejectRead(t, v)
}

func TestPortBGlobalThemeIDs(t *testing.T) {
	// rust: preferences/tests.rs::global_theme_ids_round_trip_and_reject_unknown_ids
	s := portStore(t)
	if DefaultPreferences().GlobalTheme != theme.System {
		t.Error("新装未跟随系统")
	}
	for revision, value := range theme.All {
		p := DefaultPreferences()
		p.GlobalTheme = value
		saved := portSave(t, s, uint64(revision), p)
		if saved.Preferences.GlobalTheme != value {
			t.Error("主题保存")
		}
		portExpectEqual(t, portLoad(t, s), saved, "主题重读")
		if portAt(portObject(t, saved.Preferences), "global_theme") != value.ID() {
			t.Error("主题ID")
		}
	}
	for _, retired := range []string{"willow_green", "fluent", "forest", "ocean", "Night", ""} {
		v := portObject(t, DefaultPreferences())
		v["global_theme"] = retired
		portBRejectRead(t, v)
	}
	for _, removed := range []string{"candidate_skin", "touch_keyboard_skin", "custom_touch_keyboard_skin", "candidate_text_color", "candidate_number_color", "candidate_accent_color", "candidate_selected_color", "candidate_hover_color", "candidate_surface_color", "candidate_border_color"} {
		v := portObject(t, DefaultPreferences())
		v[removed] = nil
		portExpectEqual(t, portUnknownPaths(t, v), [][]string{{removed}}, removed)
	}
}

const portBPhoto = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestPortBCustomTheme(t *testing.T) {
	// rust: preferences/tests.rs::custom_theme_round_trips_every_part
	s := portStore(t)
	if len(portObject(t, CustomTheme{})) != 0 {
		t.Error("默认自定义主题应空")
	}
	keyboard := DefaultTouchKeyboardSkinDesign()
	keyboard.Background = 0x123456
	keyboard.Photo = portPointer(portBPhoto)
	custom := CustomTheme{Base: theme.Paper, CandidateSkin: portPointer("sakura.v2"), CandidateSkinDark: portPointer("night-sakura"), CandidateColors: CustomCandidateColors{Text: portPointer("#101010"), Number: portPointer("#202020"), Accent: portPointer("#303030"), Selected: portPointer("#404040"), SelectedText: portPointer("#454545"), Hover: portPointer("#505050"), Surface: portPointer("#606060"), Border: portPointer("#707070")}, Keyboard: &keyboard}
	p := DefaultPreferences()
	p.GlobalTheme = theme.Custom
	p.CustomTheme = custom
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, saved.Preferences.CustomTheme, custom, "保存")
	portExpectEqual(t, portLoad(t, s), saved, "重读")
	v := portObject(t, saved.Preferences.CustomTheme)
	if portAt(v, "base") != "paper" || portAt(v, "candidate_skin") != "sakura.v2" || portAt(v, "candidate_colors", "border") != "#707070" || !portSameJSON(t, portAt(v, "keyboard", "background"), 0x123456) {
		t.Error("自定义主题线值")
	}
	portExpectEqual(t, portMust[CustomTheme](t, v), custom, "JSON往返")
	picked := portObject(t, custom)
	portSection(t, picked, "candidate_colors")["selected_text"] = "#7B3FBF"
	read := portMust[CustomTheme](t, picked)
	portExpectEqual(t, read.CandidateColors.SelectedText, portPointer("#7B3FBF"), "选中文字")
	if !portSameJSON(t, read, picked) {
		t.Error("选中文字未原样往返")
	}
	unknown := portObject(t, custom)
	portSection(t, unknown, "candidate_colors")["selected_number"] = "#000000"
	read, ignored, err := unknownDeserializeKeeping[CustomTheme](unknown, nil)
	if err != nil {
		t.Fatal(err)
	}
	portExpectEqual(t, read, custom, "未知颜色不改变主题")
	if len(ignored) != 1 {
		t.Errorf("未知字段=%d", len(ignored))
	}
	for _, base := range []string{"fluent", "wechat", "dark"} {
		v := portObject(t, custom)
		v["base"] = base
		if _, err := portFrom[CustomTheme](v); err == nil {
			t.Errorf("非法底色被读入:%s", base)
		}
	}
	for _, base := range []theme.GlobalTheme{theme.Custom, theme.Native} {
		q := saved.Preferences
		q.CustomTheme.Base = base
		_, err := s.Save(saved.Revision, q)
		portKind(t, err, PreferencesInvalidCustomThemeBase, "非法基底")
	}
	portExpectEqual(t, portLoad(t, s), saved, "拒绝不改文档")
}

func TestPortBCustomKeyboardBounds(t *testing.T) {
	// rust: preferences/tests.rs::custom_theme_keyboard_matches_apple_fields_and_bounds
	s := portStore(t)
	data := portBLegacyWithout(t, s, "custom_theme")
	if portLoad(t, s).Preferences.CustomTheme.Keyboard != nil {
		t.Error("旧文档应无键盘设计")
	}
	portBUnchanged(t, s, data)
	d := TouchKeyboardSkinDesign{Background: 0x151022, KeyBackground: 0x291E40, KeyForeground: 0xFFFFFF, Accent: 0xD4BBFF, ActionBackground: 0x69469B, CornerRadius: 12, BorderWidth: 1.5, Shadow: 0.25, Pattern: 3, Monospaced: true, KeyShape: portPointer(TouchSkinKeyPebble), KeyMaterial: portPointer(TouchSkinKeyGlass), KeyOpacity: portPointer(0.45), GradientEnd: portPointer(uint32(0x30224A)), GradientHorizontal: portPointer(true), PatternOpacity: portPointer(0.2), CustomBorderColor: portPointer(uint32(0xA987E8)), Photo: portPointer(portBPhoto), PhotoShade: portPointer(0.8), PhotoPosition: portPointer(1.0)}
	p := DefaultPreferences()
	p.GlobalTheme = theme.Custom
	p.CustomTheme = CustomTheme{}
	p.CustomTheme.Keyboard = &d
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, saved.Preferences.CustomTheme.Keyboard, &d, "保存设计")
	v := portObject(t, saved.Preferences.CustomTheme.Keyboard)
	if !portSameJSON(t, v["keyBackground"], 0x291E40) || v["keyShape"] != "pebble" || portHas(v, "key_background") {
		t.Error("Apple字段名")
	}
	for _, change := range []func(*TouchKeyboardSkinDesign){func(d *TouchKeyboardSkinDesign) { d.Background = 0x1000000 }, func(d *TouchKeyboardSkinDesign) { d.CornerRadius = 21 }, func(d *TouchKeyboardSkinDesign) { d.KeyOpacity = portPointer(0.24) }, func(d *TouchKeyboardSkinDesign) { d.Photo = portPointer("not-base64") }} {
		invalid := DefaultTouchKeyboardSkinDesign()
		change(&invalid)
		q := saved.Preferences
		q.CustomTheme.Keyboard = &invalid
		_, err := s.Save(saved.Revision, q)
		portKind(t, err, PreferencesInvalidTouchKeyboardSkinDesign, "非法设计")
		portExpectEqual(t, portLoad(t, s), saved, "拒绝不改文档")
	}
}
