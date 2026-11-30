package prefs

import (
	"testing"

	"msime/core/theme"
)

func TestPortCMintMorningDesign(t *testing.T) {
	// rust: preferences/tests.rs::mint_morning_is_the_community_design_and_a_valid_custom_theme
	design := MintMorningTouchKeyboardSkinDesign()
	if !design.Validate() {
		t.Error("薄荷晨光设计无效")
	}
	expected := map[string]any{"accent": 0x245A43, "shadow": 0.08, "pattern": 0, "background": 0xD8F0E4, "monospaced": false, "borderWidth": 0.5, "gradientEnd": 0xEEF6DD, "cornerRadius": 14.0, "keyBackground": 0xFAFFF9, "keyForeground": 0x173D30, "actionBackground": 0x245A43, "customBorderColor": 0xB6D8C5}
	written := portObject(t, design)
	for key, value := range expected {
		if !portSameJSON(t, written[key], value) {
			t.Errorf("设计字段 %s: %v，期望 %v", key, written[key], value)
		}
	}
	p := DefaultPreferences()
	p.GlobalTheme = theme.Custom
	p.CustomTheme = CustomTheme{Keyboard: &design}
	if err := p.Validate(); err != nil {
		t.Error(err)
	}
	portExpectEqual(t, DefaultPreferences().GlobalTheme, theme.System, "默认全局主题")
	portExpectEqual(t, DefaultPreferences().CustomTheme, CustomTheme{}, "默认自定义主题")
}

func TestPortCCandidateWindowDefaults(t *testing.T) {
	// rust: preferences/tests.rs::candidate_window_style_defaults_round_trip
	p := DefaultPreferences()
	portExpectEqual(t, p.CandidateScalePercent, uint16(100), "默认缩放")
	portExpectEqual(t, p.CandidateOpacityPercent, uint8(100), "默认不透明度")
	if p.CandidateCornerRadius != nil {
		t.Error("默认圆角应为空")
	}
	value := portObject(t, p)
	if !portSameJSON(t, value["candidate_scale_percent"], 100) || !portSameJSON(t, value["candidate_opacity_percent"], 100) || portHas(value, "candidate_corner_radius") {
		t.Error("默认窗口编码不符")
	}
	portExpectEqual(t, portMust[Preferences](t, value), p, "默认窗口往返")
}

func TestPortCCandidateWindowStore(t *testing.T) {
	// rust: preferences/tests.rs::candidate_window_style_round_trips_through_the_store
	store := portStore(t)
	styled := DefaultPreferences()
	styled.CandidateScalePercent = 125
	styled.CandidateOpacityPercent = 80
	styled.CandidateCornerRadius = portPointer(uint8(0))
	value := portObject(t, styled)
	for key, want := range map[string]int{"candidate_scale_percent": 125, "candidate_opacity_percent": 80, "candidate_corner_radius": 0} {
		if !portSameJSON(t, value[key], want) {
			t.Errorf("%s 编码不符: %v", key, value[key])
		}
	}
	portSave(t, store, 0, styled)
	portExpectEqual(t, portLoad(t, store).Preferences, styled, "窗口样式保存")
}

func TestPortCCandidateWindowBounds(t *testing.T) {
	// rust: preferences/tests.rs::candidate_window_style_rejects_out_of_range_values
	for _, row := range []struct {
		scale   uint16
		opacity uint8
		radius  *uint8
	}{{49, 100, nil}, {201, 100, nil}, {100, 49, nil}, {100, 101, nil}, {100, 100, portPointer(uint8(33))}} {
		p := DefaultPreferences()
		p.CandidateScalePercent = row.scale
		p.CandidateOpacityPercent = row.opacity
		p.CandidateCornerRadius = row.radius
		portKind(t, p.Validate(), PreferencesInvalidCandidateWindowStyle, "无效窗口样式")
	}
	for _, row := range []struct {
		scale   uint16
		opacity uint8
		radius  *uint8
	}{{50, 50, portPointer(uint8(0))}, {200, 100, portPointer(uint8(32))}, {75, 95, nil}} {
		p := DefaultPreferences()
		p.CandidateScalePercent = row.scale
		p.CandidateOpacityPercent = row.opacity
		p.CandidateCornerRadius = row.radius
		if err := p.Validate(); err != nil {
			t.Errorf("有效窗口样式: %v", err)
		}
	}
	store := portStore(t)
	p := DefaultPreferences()
	p.CandidateOpacityPercent = 20
	_, err := store.Save(0, p)
	portKind(t, err, PreferencesInvalidCandidateWindowStyle, "无效窗口不保存")
	portExpectEqual(t, (&PreferencesError{Kind: PreferencesInvalidCandidateWindowStyle}).Error(), "candidate window scale must be 50-200%, opacity 50-100%, corner radius 0-32 and padding 0-16", "窗口错误文字")
}

func TestPortCCandidatePadding(t *testing.T) {
	// rust: preferences/tests.rs::candidate_padding_is_absent_by_default_and_bounded
	p := DefaultPreferences()
	if p.CandidatePadding != nil {
		t.Error("默认内边距应为空")
	}
	if portHas(portObject(t, p), "candidate_padding") {
		t.Error("默认内边距应省略")
	}
	for _, padding := range []uint8{0, 2, 16} {
		padded := DefaultPreferences()
		padded.CandidatePadding = &padding
		if err := padded.Validate(); err != nil {
			t.Error(err)
		}
		value := portObject(t, padded)
		if !portSameJSON(t, value["candidate_padding"], padding) {
			t.Error("内边距编码不符")
		}
		portExpectEqual(t, portMust[Preferences](t, value), padded, "内边距往返")
	}
	store := portStore(t)
	padded := DefaultPreferences()
	padded.CandidatePadding = portPointer(uint8(3))
	portSave(t, store, 0, padded)
	portExpectEqual(t, portLoad(t, store).Preferences, padded, "保存内边距")
	padded = DefaultPreferences()
	padded.CandidatePadding = portPointer(uint8(17))
	_, err := store.Save(1, padded)
	portKind(t, err, PreferencesInvalidCandidateWindowStyle, "超范围内边距")
}

func TestPortCCandidateItemGeometry(t *testing.T) {
	// rust: preferences/tests.rs::candidate_item_geometry_preserves_absence_zero_bounds_and_store_roundtrip
	base := portObject(t, DefaultPreferences())
	store := portStore(t)
	generation := uint64(0)
	for _, row := range []struct {
		key     string
		maximum int
	}{{"candidate_padding_horizontal", 16}, {"candidate_padding_vertical", 16}, {"candidate_item_padding_horizontal", 16}, {"candidate_item_padding_vertical", 16}, {"candidate_item_corner_radius", 32}, {"candidate_item_spacing", 16}} {
		if portHas(base, row.key) {
			t.Errorf("默认 %s 应省略", row.key)
		}
		for _, number := range []int{0, row.maximum} {
			value := portCloneObject(base)
			value[row.key] = number
			value["candidate_padding"] = 7
			p := portMust[Preferences](t, value)
			if err := p.Validate(); err != nil {
				t.Error(err)
			}
			if !portSameJSON(t, portAt(portObject(t, p), row.key), number) {
				t.Errorf("%s 编码不符", row.key)
			}
			portSave(t, store, generation, p)
			generation++
			portExpectEqual(t, portLoad(t, store).Preferences, p, "几何设置保存")
		}
		for _, invalid := range []any{-1, 1.5, true} {
			value := portCloneObject(base)
			value[row.key] = invalid
			if _, err := portFrom[Preferences](value); err == nil {
				t.Errorf("%s 接受无效类型 %v", row.key, invalid)
			}
		}
		value := portCloneObject(base)
		value[row.key] = row.maximum + 1
		invalid := portMust[Preferences](t, value)
		portKind(t, invalid.Validate(), PreferencesInvalidCandidateWindowStyle, "超范围几何")
		value = portCloneObject(base)
		value[row.key] = nil
		cleared := portMust[Preferences](t, value)
		if portHas(portObject(t, cleared), row.key) {
			t.Errorf("%s 清空后应省略", row.key)
		}
	}
}

func TestPortCCandidateStatus(t *testing.T) {
	// rust: preferences/tests.rs::candidate_status_defaults_on_and_can_be_disabled_without_changing_preedit
	if !DefaultPreferences().ShowCandidateStatus {
		t.Error("候选状态默认应开启")
	}
	value := portObject(t, DefaultPreferences())
	delete(value, "show_candidate_status")
	p := portMust[Preferences](t, value)
	if !p.ShowCandidateStatus {
		t.Error("旧文档候选状态应开启")
	}
	p.ShowCandidateStatus = false
	restored := portRoundTrip(t, p)
	if restored.ShowCandidateStatus {
		t.Error("关闭候选状态未读回")
	}
	portExpectEqual(t, restored.CandidatePreeditStyle, DefaultPreferences().CandidatePreeditStyle, "预编辑样式不变")
}
