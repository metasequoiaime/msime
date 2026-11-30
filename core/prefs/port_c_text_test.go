package prefs

import (
	"testing"

	"msime/core/base/sjson"
)

func TestPortCPunctuationStyles(t *testing.T) {
	// rust: preferences/tests.rs::punctuation_styles_default_omitted_roundtrip_and_reject_unknown_values
	defaults := DefaultPreferences()
	portExpectEqual(t, defaults.QuoteStyle, QuoteStyleCurly, "默认引号")
	portExpectEqual(t, defaults.BracketStyle, BracketStyleSolid, "默认括号")
	written := portObject(t, defaults)
	if portHas(written, "quote_style") || portHas(written, "bracket_style") {
		t.Error("默认标点样式应省略")
	}
	read := portMust[Preferences](t, written)
	portExpectEqual(t, read.QuoteStyle, QuoteStyleCurly, "旧文档引号")
	portExpectEqual(t, read.BracketStyle, BracketStyleSolid, "旧文档括号")
	store := portStore(t)
	revision := uint64(0)
	for _, row := range []struct {
		style QuoteStyle
		wire  string
	}{{QuoteStyleCorner, "corner"}, {QuoteStyleCornerWhenTraditional, "corner_when_traditional"}} {
		p := DefaultPreferences()
		p.QuoteStyle = row.style
		p.BracketStyle = BracketStyleHollow
		saved := portSave(t, store, revision, p)
		revision = saved.Revision
		disk := portDisk(t, store)
		portExpectEqual(t, portAt(disk, "preferences", "quote_style"), row.wire, "保存引号编码")
		portExpectEqual(t, portAt(disk, "preferences", "bracket_style"), "hollow", "保存括号编码")
		portExpectEqual(t, portLoad(t, store), saved, "标点样式重载")
	}
	for key, value := range map[string]string{"quote_style": "semantic", "bracket_style": "round"} {
		document := portCloneObject(written)
		document[key] = value
		if _, err := portFrom[Preferences](document); err == nil {
			t.Errorf("未知标点样式 %s 被接受", key)
		}
	}
}

func TestPortCEnumerationCommaKeys(t *testing.T) {
	// rust: preferences/tests.rs::enumeration_comma_keys_default_omitted_and_roundtrip
	defaults := DefaultPreferences()
	if !defaults.EnumerationCommaBackslash || defaults.EnumerationCommaSlash {
		t.Error("默认顿号按键不符")
	}
	written := portObject(t, defaults)
	if portHas(written, "enumeration_comma_backslash") || portHas(written, "enumeration_comma_slash") {
		t.Error("默认顿号按键应省略")
	}
	read := portMust[Preferences](t, written)
	if !read.EnumerationCommaBackslash || read.EnumerationCommaSlash {
		t.Error("旧文档顿号按键不符")
	}
	document := portObject(t, defaults)
	document["enumeration_comma_backslash"] = false
	document["enumeration_comma_slash"] = false
	parsed := portMust[Preferences](t, document)
	if parsed.EnumerationCommaBackslash || parsed.EnumerationCommaSlash {
		t.Error("显式全部关闭应保留")
	}
	store := portStore(t)
	p := DefaultPreferences()
	p.EnumerationCommaBackslash = false
	p.EnumerationCommaSlash = true
	saved := portSave(t, store, 0, p)
	disk := portDisk(t, store)
	portExpectEqual(t, portAt(disk, "preferences", "enumeration_comma_backslash"), false, "保存反斜杠顿号")
	portExpectEqual(t, portAt(disk, "preferences", "enumeration_comma_slash"), true, "保存斜杠顿号")
	portExpectEqual(t, portLoad(t, store), saved, "顿号设置重载")
}

func TestPortCCollocationFactory(t *testing.T) {
	// rust: preferences/tests.rs::sentence_collocation_tuning_defaults_match_windows_factory
	a := DefaultPreferences().SentenceAssociation
	portExpectEqual(t, a.CollocationWeight, 1.0, "搭配权重")
	portExpectEqual(t, a.CollocationMaxLength, int32(6), "搭配最长")
	portExpectEqual(t, a.CollocationMinLength, int32(2), "搭配最短")
	portExpectEqual(t, a.CollocationPenalty, -14.0, "搭配惩罚")
	portExpectEqual(t, a.CollocationNonPenalty, -6.0, "非搭配惩罚")
	portExpectEqual(t, a.CollocationWeakPenalty, -100.0, "弱搭配惩罚")
	portExpectEqual(t, a.CollocationRearPenalty, -18.0, "后搭配惩罚")
}

func TestPortCCollocationSerialization(t *testing.T) {
	// rust: preferences/tests.rs::sentence_collocation_tuning_serializes_only_when_not_factory
	defaults := portObject(t, DefaultPreferences())
	association := portSection(t, defaults, "sentence_association")
	for _, key := range []string{"sentence_collocation_weight", "sentence_collocation_max_length", "sentence_collocation_min_length", "sentence_collocation_penalty", "sentence_collocation_non_penalty", "sentence_collocation_weak_penalty", "sentence_collocation_rear_penalty"} {
		if portHas(association, key) {
			t.Errorf("默认搭配参数 %s 应省略", key)
		}
	}
	tuned := DefaultPreferences()
	tuned.SentenceAssociation.CollocationWeight = 0
	tuned.SentenceAssociation.CollocationPenalty = -30
	tuned.SentenceAssociation.CollocationMaxLength = 4
	value := portObject(t, tuned)
	association = portSection(t, value, "sentence_association")
	for key, want := range map[string]any{"sentence_collocation_weight": 0.0, "sentence_collocation_penalty": -30.0, "sentence_collocation_max_length": 4} {
		if !portSameJSON(t, association[key], want) {
			t.Errorf("搭配参数 %s 编码不符", key)
		}
	}
	if portHas(association, "sentence_collocation_min_length") {
		t.Error("未修改的搭配最短长度应省略")
	}
	portExpectEqual(t, portMust[Preferences](t, value).SentenceAssociation, tuned.SentenceAssociation, "搭配参数往返")
}

func TestPortCCollocationBadValues(t *testing.T) {
	// rust: preferences/tests.rs::sentence_collocation_tuning_falls_back_per_key_on_bad_values
	document := portObject(t, DefaultPreferences())
	document["sentence_association"] = map[string]any{"word_lattice": false, "sentence_collocation_weight": "high", "sentence_collocation_max_length": int64(5000000000), "sentence_collocation_min_length": true, "sentence_collocation_penalty": -20.0, "sentence_collocation_non_penalty": map[string]any{"bad": "object"}, "sentence_collocation_weak_penalty": []int{1, 2}, "sentence_collocation_rear_penalty": nil}
	parsed := portMust[Preferences](t, document)
	a := parsed.SentenceAssociation
	if a.WordLattice {
		t.Error("相邻合法键应保持关闭")
	}
	portExpectEqual(t, a.CollocationWeight, 1.0, "无效搭配权重回退")
	portExpectEqual(t, a.CollocationMaxLength, int32(6), "无效最长回退")
	portExpectEqual(t, a.CollocationMinLength, int32(2), "无效最短回退")
	portExpectEqual(t, a.CollocationPenalty, -20.0, "相邻合法惩罚")
	portExpectEqual(t, a.CollocationNonPenalty, -6.0, "无效非搭配惩罚回退")
	portExpectEqual(t, a.CollocationWeakPenalty, -100.0, "无效弱惩罚回退")
	portExpectEqual(t, a.CollocationRearPenalty, -18.0, "无效后惩罚回退")
	if err := parsed.Validate(); err != nil {
		t.Error(err)
	}
}

func TestPortCCollocationNonFinite(t *testing.T) {
	// rust: preferences/tests.rs::sentence_collocation_tuning_rejects_non_finite_values
	for _, row := range []struct{ key, raw string }{{"sentence_collocation_weight", "1e400"}, {"sentence_collocation_penalty", "-1e400"}} {
		document := portObject(t, DefaultPreferences())
		// 与 Rust 的 from_str(raw).unwrap_or(Value::Null) 相同：解析失败时写 null。
		var number any
		if err := sjson.Unmarshal([]byte(row.raw), &number); err != nil {
			number = nil
		}
		portSection(t, document, "sentence_association")[row.key] = number
		parsed := portMust[Preferences](t, document)
		portExpectEqual(t, parsed.SentenceAssociation.CollocationWeight, 1.0, row.key+" 权重回退")
		portExpectEqual(t, parsed.SentenceAssociation.CollocationPenalty, -14.0, row.key+" 惩罚回退")
	}
}
