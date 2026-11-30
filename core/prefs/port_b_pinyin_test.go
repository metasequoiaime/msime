package prefs

import (
	"fmt"
	"strings"
	"testing"
)

func TestPortBHelpcodeLegacy(t *testing.T) {
	// rust: preferences/tests.rs::helpcode_legacy_defaults_and_independent_schemes_roundtrip
	s := portStore(t)
	data := portBLegacyWithout(t, s, "quanpin_helpcode", "shuangpin_helpcode")
	portExpectEqual(t, portLoad(t, s), DefaultPreferencesSnapshot(), "旧辅助码")
	portBUnchanged(t, s, data)
	for revision, schema := range []HelpcodeSchema{HelpcodeBuiltin(HelpcodeLantian), HelpcodeBuiltin(HelpcodeZiranma), HelpcodeBuiltin(HelpcodeShouyou2), HelpcodeBuiltin(HelpcodeShouyouplus), HelpcodeBuiltin(HelpcodeWubi86), HelpcodeBuiltin(HelpcodeXiaohe)} {
		p := DefaultPreferences()
		p.QuanpinHelpcode = HelpcodePreferences{TriggerKey: "", Enabled: false, Schema: schema, ShowInCandidateWindow: true, StrictFilter: false, Grid: false, Modes: DefaultShuangpinHelpcodeModes()}
		saved := portSave(t, s, uint64(revision), p)
		portExpectEqual(t, portLoad(t, s), saved, "辅助码往返")
		portExpectEqual(t, saved.Preferences.ShuangpinHelpcode, DefaultShuangpinHelpcode(), "双拼保持默认")
	}
	unknown := strings.ReplaceAll(string(portRead(t, s.Path())), "xiaohe", "unknown")
	portWrite(t, s.Path(), []byte(unknown))
	if _, err := s.Save(6, DefaultPreferences()); err == nil {
		t.Error("未知方案被覆盖")
	}
	portBUnchanged(t, s, []byte(unknown))
}

func TestPortBCustomHelpcode(t *testing.T) {
	// rust: preferences/tests.rs::custom_helpcode_schema_roundtrips_and_rejects_unsafe_ids
	s := portStore(t)
	p := DefaultPreferences()
	p.QuanpinHelpcode = DefaultQuanpinHelpcode()
	p.QuanpinHelpcode.Schema = HelpcodeSchema{kind: HelpcodeCustom, custom: "custom/synthetic"}
	saved := portSave(t, s, 0, p)
	if saved.Preferences.QuanpinHelpcode.Schema.String() != "custom/synthetic" {
		t.Error("自定义方案保存")
	}
	document := string(portRead(t, s.Path()))
	for _, id := range []string{"custom/../escape", "custom/a\\b", "custom/"} {
		portWrite(t, s.Path(), []byte(strings.ReplaceAll(document, "custom/synthetic", id)))
		if _, err := s.Load(); err == nil {
			t.Errorf("危险ID被接受:%s", id)
		}
	}
}

func TestPortBHelpcodeModeDefaults(t *testing.T) {
	// rust: preferences/tests.rs::shuangpin_helpcode_modes_follow_windows_v0_11_1_defaults
	m := DefaultShuangpinHelpcodeModes()
	if !m.Direct || m.TriggerBacktick || !m.TriggerSemicolon || m.TriggerUppercase || m.MidSentence || !m.MidSentenceBacktick || m.MidSentenceSemicolon || m.MidSentenceUppercase || m.DirectHelpcode || !m.DirectHelpcodeSlash || m.DirectHelpcodeUppercase {
		t.Errorf("默认辅助码模式:%+v", m)
	}
	v := portObject(t, DefaultPreferences())
	if portHas(v, "shuangpin_helpcode", "modes") || portHas(v, "quanpin_helpcode", "modes") {
		t.Error("默认modes写出")
	}
	delete(portSection(t, v, "shuangpin_helpcode"), "modes")
	portExpectEqual(t, portMust[Preferences](t, v).ShuangpinHelpcode.Modes, DefaultShuangpinHelpcodeModes(), "缺段落默认")
}

func TestPortBHelpcodeModeRoundtrip(t *testing.T) {
	// rust: preferences/tests.rs::shuangpin_helpcode_modes_roundtrip_and_stay_off_quanpin
	s := portStore(t)
	m := DefaultShuangpinHelpcodeModes()
	m.Direct = false
	m.TriggerBacktick = true
	p := DefaultPreferences()
	p.ShuangpinHelpcode = DefaultShuangpinHelpcode()
	p.ShuangpinHelpcode.Modes = m
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, saved.Preferences.ShuangpinHelpcode.Modes, m, "保存")
	portExpectEqual(t, portLoad(t, s).Preferences.ShuangpinHelpcode.Modes, m, "重读")
	v := portDisk(t, s)
	if portHas(v, "preferences", "quanpin_helpcode", "modes") || portAt(v, "preferences", "shuangpin_helpcode", "modes", "trigger_backtick") != true {
		t.Error("双拼模式线值或污染全拼")
	}
}

func TestPortBGridHelpcode(t *testing.T) {
	// rust: preferences/tests.rs::grid_helpcode_is_off_by_default_and_kept_per_scheme
	d := DefaultPreferences()
	if d.QuanpinHelpcode.Grid || d.ShuangpinHelpcode.Grid {
		t.Error("网格辅助码默认开")
	}
	v := portObject(t, d)
	if portHas(v, "quanpin_helpcode", "grid") || portHas(v, "shuangpin_helpcode", "grid") {
		t.Error("关闭的grid写出")
	}
	s := portStore(t)
	p := DefaultPreferences()
	p.ShuangpinHelpcode = DefaultShuangpinHelpcode()
	p.ShuangpinHelpcode.Grid = true
	portSave(t, s, 0, p)
	loaded := portLoad(t, s).Preferences
	if !loaded.ShuangpinHelpcode.Grid || loaded.QuanpinHelpcode.Grid {
		t.Error("grid未按方案独立")
	}
	v = portDisk(t, s)
	if portAt(v, "preferences", "shuangpin_helpcode", "grid") != true || portHas(v, "preferences", "quanpin_helpcode", "grid") {
		t.Error("grid线值")
	}
}

func TestPortBNormalizeHelpcodeConflict(t *testing.T) {
	// rust: preferences/tests.rs::save_normalizes_conflicting_shuangpin_helpcode_modes
	s := portStore(t)
	m := DefaultShuangpinHelpcodeModes()
	m.MidSentence = true
	m.MidSentenceSemicolon = true
	m.TriggerSemicolon = true
	m.TriggerUppercase = true
	p := DefaultPreferences()
	p.ShuangpinHelpcode = DefaultShuangpinHelpcode()
	p.ShuangpinHelpcode.Modes = m
	saved := portSave(t, s, 0, p)
	normalized := saved.Preferences.ShuangpinHelpcode.Modes
	if normalized.TriggerSemicolon || !normalized.MidSentenceSemicolon || !normalized.TriggerUppercase {
		t.Errorf("归一化模式:%+v", normalized)
	}
	portExpectEqual(t, portLoad(t, s), saved, "归一化重读")
	conflict := normalized
	conflict.DirectHelpcode = true
	p = DefaultPreferences()
	p.ShuangpinHelpcode = DefaultShuangpinHelpcode()
	p.ShuangpinHelpcode.Modes = conflict
	saved = portSave(t, s, saved.Revision, p)
	normalized = saved.Preferences.ShuangpinHelpcode.Modes
	if !normalized.DirectHelpcode || normalized.MidSentence {
		t.Error("直接辅助码未优先")
	}
}

func TestPortBQuanpinAutocorrect(t *testing.T) {
	// rust: preferences/tests.rs::quanpin_autocorrect_defaults_on_and_roundtrips
	s := portStore(t)
	d := DefaultPreferences()
	if !d.Quanpin.AutocorrectTransposition || !d.Quanpin.AutocorrectNeighbor {
		t.Error("全拼纠错默认关")
	}
	d.Quanpin = QuanpinPreferences{AutocorrectTransposition: true, AutocorrectNeighbor: false}
	saved := portSave(t, s, 0, d)
	loaded := portLoad(t, s)
	portExpectEqual(t, loaded, saved, "纠错往返")
	if !loaded.Preferences.Quanpin.AutocorrectTransposition || loaded.Preferences.Quanpin.AutocorrectNeighbor {
		t.Error("纠错未独立")
	}
}

func TestPortBTraditionalOutput(t *testing.T) {
	// rust: preferences/tests.rs::traditional_chinese_output_legacy_default_and_enabled_roundtrip
	s := portStore(t)
	data := portBLegacyWithout(t, s, "traditional_chinese_output")
	if portLoad(t, s).Preferences.TraditionalChineseOutput {
		t.Error("旧文档繁体默认开")
	}
	portBUnchanged(t, s, data)
	p := DefaultPreferences()
	p.TraditionalChineseOutput = true
	portSave(t, s, 0, p)
	if !portLoad(t, s).Preferences.TraditionalChineseOutput {
		t.Error("繁体未保存")
	}
}

func TestPortBChineseEnglishSpacing(t *testing.T) {
	// rust: preferences/tests.rs::chinese_english_spacing_defaults_off_is_omitted_and_roundtrips
	d := DefaultPreferences()
	if d.ChineseEnglishSpacing {
		t.Error("中英空格默认开")
	}
	v := portObject(t, d)
	if portHas(v, "chinese_english_spacing") || portMust[Preferences](t, v).ChineseEnglishSpacing {
		t.Error("关闭未省略或旧文档读开")
	}
	s := portStore(t)
	p := DefaultPreferences()
	p.ChineseEnglishSpacing = true
	saved := portSave(t, s, 0, p)
	if !saved.Preferences.ChineseEnglishSpacing || portAt(portDisk(t, s), "preferences", "chinese_english_spacing") != true {
		t.Error("开启未保存")
	}
	portExpectEqual(t, portLoad(t, s), saved, "空格往返")
}

func TestPortBTraditionalVariants(t *testing.T) {
	// rust: preferences/tests.rs::traditional_variant_defaults_to_s2t_is_omitted_and_roundtrips
	d := DefaultPreferences()
	if d.TraditionalChineseVariant != TraditionalStandard || portHas(portObject(t, d), "traditional_chinese_variant") {
		t.Error("繁体方案默认或省略")
	}
	for _, c := range []struct {
		variant TraditionalVariant
		name    string
	}{{TraditionalTaiwan, "s2tw"}, {TraditionalTaiwanPhrases, "s2twp"}} {
		p := DefaultPreferences()
		p.TraditionalChineseOutput = true
		p.TraditionalChineseVariant = c.variant
		v := portObject(t, p)
		if v["traditional_chinese_variant"] != c.name {
			t.Error("繁体线值")
		}
		portExpectEqual(t, portMust[Preferences](t, v), p, "繁体方案往返")
	}
	v := portObject(t, d)
	v["traditional_chinese_variant"] = "s2hk"
	portBRejectRead(t, v)
}

func TestPortBShuangpinProfiles(t *testing.T) {
	// rust: preferences/tests.rs::shuangpin_profiles_preserve_legacy_files_and_reject_unknown_values
	s := portStore(t)
	legacy := `{"format_version":1,"revision":7,"preferences":{"scheme":"shuangpin","candidate_page_size":5,"learning":false,"chinese_punctuation":true}}`
	portWrite(t, s.Path(), []byte(legacy))
	portExpectEqual(t, portLoad(t, s).Preferences.ShuangpinProfile, ShuangpinXiaohe, "旧方案枚举默认")
	if portTree(t, portLoad(t, s).Preferences.ShuangpinProfile) != "xiaohe" {
		t.Error("旧方案默认")
	}
	portBUnchanged(t, s, []byte(legacy))
	revision := uint64(7)
	for _, profile := range []ShuangpinProfile{ShuangpinXiaohe, ShuangpinZiranma, ShuangpinShoudao, ShuangpinSmartAbc, ShuangpinMicrosoft} {
		p := DefaultPreferences()
		p.Scheme = InputSchemeShuangpin
		p.ShuangpinProfile = profile
		saved := portSave(t, s, revision, p)
		portExpectEqual(t, portLoad(t, s), saved, profile.String())
		revision = saved.Revision
	}
	unknown := strings.ReplaceAll(string(portRead(t, s.Path())), "microsoft", "future_profile")
	portWrite(t, s.Path(), []byte(unknown))
	if _, err := s.Load(); err == nil {
		t.Error("未知双拼方案被接受")
	}
	if _, err := s.Save(revision, DefaultPreferences()); err == nil {
		t.Error("未知双拼方案被覆盖")
	}
	portBUnchanged(t, s, []byte(unknown))
}

func TestPortBCustomShuangpin(t *testing.T) {
	// rust: preferences/tests.rs::custom_shuangpin_profile_round_trips_and_stays_out_of_documents_without_one
	s := portStore(t)
	saved := portSave(t, s, 0, DefaultPreferences())
	if strings.Contains(string(portRead(t, s.Path())), "shuangpin_custom_profile") {
		t.Error("空自定义表写出")
	}
	p := DefaultPreferences()
	p.Scheme = InputSchemeShuangpin
	p.ShuangpinProfile = ShuangpinCustom
	p.ShuangpinCustomProfile = ShuangpinCustomProfile{Initials: map[string]string{"zh": "a"}, Finals: map[string]string{"ing": ";"}, ZeroInitials: map[string]string{"a": "oa"}}
	saved = portSave(t, s, saved.Revision, p)
	v := portDisk(t, s)
	if portAt(v, "preferences", "shuangpin_profile") != "custom" || !portSameJSON(t, portAt(v, "preferences", "shuangpin_custom_profile"), map[string]any{"initials": map[string]string{"zh": "a"}, "finals": map[string]string{"ing": ";"}, "zero_initials": map[string]string{"a": "oa"}}) {
		t.Error("自定义双拼线值")
	}
	portExpectEqual(t, portLoad(t, s), saved, "自定义双拼往返")
	for _, c := range [][2]string{{"Zh", "a"}, {"zh", "é"}, {"zh", "a b"}, {"zhzhzhzhz", "a"}} {
		q := p
		q.ShuangpinCustomProfile.Initials = map[string]string{c[0]: c[1]}
		portKind(t, q.Validate(), PreferencesInvalidShuangpinCustomProfile, fmt.Sprint(c))
	}
	q := p
	q.ShuangpinCustomProfile.Finals = map[string]string{}
	for i := 0; i < 65; i++ {
		q.ShuangpinCustomProfile.Finals[string([]byte{byte('a' + i/26), byte('a' + i%26)})] = "q"
	}
	portKind(t, q.Validate(), PreferencesInvalidShuangpinCustomProfile, "表数量上限")
}

func TestPortBNineKeyShuangpin(t *testing.T) {
	// rust: preferences/tests.rs::nine_key_shuangpin_preferences_round_trip_and_stay_out_of_documents_without_them
	s := portStore(t)
	saved := portSave(t, s, 0, DefaultPreferences())
	portExpectEqual(t, DefaultPreferences().NineKeyShuangpinProfile, NineKeyShuangpinMigala3, "九键双拼默认枚举")
	if strings.Contains(string(portRead(t, s.Path())), "nine_key_shuangpin") || portTree(t, DefaultPreferences().NineKeyShuangpinProfile) != "migala3" {
		t.Error("九键双拼默认值或省略")
	}
	p := DefaultPreferences()
	p.TouchKeyboardLayout = TouchLayoutNineKeyShuangpin
	p.NineKeyShuangpinProfile = NineKeyShuangpinCustom
	p.NineKeyShuangpinCustomProfile = ShuangpinCustomProfile{Initials: map[string]string{"zh": "8"}, Finals: map[string]string{"ong": "1"}, ZeroInitials: map[string]string{"a": "22"}}
	saved = portSave(t, s, saved.Revision, p)
	v := portDisk(t, s)
	if portAt(v, "preferences", "touch_keyboard_layout") != "nine_key_shuangpin" || portAt(v, "preferences", "nine_key_shuangpin_profile") != "custom" || !portSameJSON(t, portAt(v, "preferences", "nine_key_shuangpin_custom_profile"), map[string]any{"initials": map[string]string{"zh": "8"}, "finals": map[string]string{"ong": "1"}, "zero_initials": map[string]string{"a": "22"}}) {
		t.Error("九键双拼线值")
	}
	portExpectEqual(t, portLoad(t, s), saved, "九键双拼往返")
	for _, row := range []struct {
		profile NineKeyShuangpinProfile
		name    string
	}{{NineKeyShuangpinMigala2, "migala2"}, {NineKeyShuangpinMigala3, "migala3"}, {NineKeyShuangpinGushi2Low, "gushi2_low"}, {NineKeyShuangpinCustom, "custom"}} {
		if portTree(t, row.profile) != row.name {
			t.Errorf("九键枚举线值:%s", row.name)
		}
		if portTree(t, portMust[NineKeyShuangpinProfile](t, row.name)) != row.name {
			t.Error("九键方案线值")
		}
	}
	q := p
	q.NineKeyShuangpinCustomProfile.Initials = map[string]string{"ZH": "8"}
	portKind(t, q.Validate(), PreferencesInvalidNineKeyShuangpinCustomProfile, "独立校验")
	if !p.ShuangpinCustomProfile.IsEmpty() {
		t.Error("九键污染普通双拼表")
	}
}

func TestPortBWubiProfiles(t *testing.T) {
	// rust: preferences/tests.rs::wubi_profile_defaults_to_86_and_reads_unknown_values_as_86
	s := portStore(t)
	legacy := `{"format_version":1,"revision":3,"preferences":{"scheme":"wubi","candidate_page_size":5,"learning":false,"chinese_punctuation":true}}`
	portWrite(t, s.Path(), []byte(legacy))
	if portLoad(t, s).Preferences.WubiProfile != Wubi86 {
		t.Error("旧五笔默认86")
	}
	p := DefaultPreferences()
	p.Scheme = InputSchemeWubi
	p.WubiProfile = Wubi98
	saved := portSave(t, s, 3, p)
	text := string(portRead(t, s.Path()))
	if !strings.Contains(text, `"wubi_profile": "wubi98"`) {
		t.Error("五笔98线值")
	}
	portExpectEqual(t, portLoad(t, s), saved, "98往返")
	p = saved.Preferences
	p.WubiProfile = WubiXsj
	xsj := portSave(t, s, saved.Revision, p)
	if !strings.Contains(string(portRead(t, s.Path())), `"wubi_profile": "wubixsj"`) {
		t.Error("新世纪线值")
	}
	portExpectEqual(t, portLoad(t, s), xsj, "新世纪往返")
	submitted, err := PreferencesFromSubmission(portObject(t, xsj.Preferences))
	if err != nil {
		t.Fatal(err)
	}
	if submitted.WubiProfile != WubiXsj {
		t.Error("新世纪提交")
	}
	portWrite(t, s.Path(), []byte(text))
	for _, unknown := range []string{"wubi2030", "wubi06"} {
		portWrite(t, s.Path(), []byte(strings.ReplaceAll(text, "wubi98", unknown)))
		loaded := portLoad(t, s)
		if loaded.Preferences.WubiProfile != Wubi86 || loaded.Preferences.Scheme != InputSchemeWubi || loaded.Revision != saved.Revision {
			t.Error("未知码表回退改变其余字段")
		}
	}
	changed := portLoad(t, s)
	changed.Preferences.CandidatePageSize = 7
	portSave(t, s, changed.Revision, changed.Preferences)
	text = string(portRead(t, s.Path()))
	if !strings.Contains(text, `"wubi_profile": "wubi86"`) {
		t.Error("回退未保存86")
	}
	portWrite(t, s.Path(), []byte(strings.ReplaceAll(text, `"wubi_profile": "wubi86"`, `"wubi_profile": 2`)))
	if _, err := s.Load(); err == nil {
		t.Error("非字符串被接受")
	}
	for _, c := range []struct {
		name string
		want WubiProfile
		ok   bool
	}{{"wubi98", Wubi98, true}, {"wubixsj", WubiXsj, true}, {"wubi2030", 0, false}} {
		got, ok := ParseWubiProfile(c.name)
		if ok != c.ok || ok && got != c.want {
			t.Error("码表解析")
		}
	}
	v := portObject(t, DefaultPreferences())
	v["wubi_profile"] = "wubi2030"
	portBRejectRead(t, v)
	if _, err := PreferencesFromSubmission(v); err == nil {
		t.Error("未知码表提交未拒绝")
	}
}

func TestPortBTraditionalReadFallback(t *testing.T) {
	// rust: preferences/tests.rs::traditional_variant_falls_back_on_read_only_on_android
	base := `{"format_version":1,"revision":3,"preferences":{"scheme":"quanpin","candidate_page_size":5,"learning":false,"chinese_punctuation":true,"traditional_chinese_output":true`
	for _, row := range []struct {
		name     string
		expected TraditionalVariant
	}{{"s2t", TraditionalStandard}, {"s2tw", TraditionalTaiwan}, {"s2twp", TraditionalTaiwanPhrases}} {
		document, err := preferencesExactTree([]byte(base + "}}"))
		if err != nil {
			t.Fatal(err)
		}
		portSection(t, document, "preferences")["traditional_chinese_variant"] = row.name
		migrateTraditionalVariantRead(document, true)
		loaded := portMust[PreferencesSnapshot](t, document)
		portExpectEqual(t, loaded.Preferences.TraditionalChineseVariant, row.expected, "合法繁体方案枚举")
		if portTree(t, loaded.Preferences.TraditionalChineseVariant) != row.name {
			t.Error("合法繁体方案改变")
		}
	}
	for _, malformed := range []string{base + "}}", base + `,"traditional_chinese_variant":"s2hk"}}`, base + `,"traditional_chinese_variant":1}}`} {
		document, err := preferencesExactTree([]byte(malformed))
		if err != nil {
			t.Fatal(err)
		}
		migrateTraditionalVariantRead(document, true)
		loaded := portMust[PreferencesSnapshot](t, document)
		if loaded.Preferences.TraditionalChineseVariant != TraditionalStandard || !loaded.Preferences.TraditionalChineseOutput || loaded.Revision != 3 {
			t.Error("宽松读取改变其余字段")
		}
		strict, err := preferencesExactTree([]byte(malformed))
		if err != nil {
			t.Fatal(err)
		}
		migrateTraditionalVariantRead(strict, false)
		q, err := portFrom[PreferencesSnapshot](strict)
		if strings.Contains(malformed, "traditional_chinese_variant") {
			if err == nil {
				t.Error("非Android未严格拒绝")
			}
		} else if err != nil || q.Preferences.TraditionalChineseVariant != TraditionalStandard {
			t.Error("缺键默认值")
		}
	}
	// Rust 的原始字符串重复写 candidate_page_size，serde_json::Value 取末值；sjson 拒绝重复键，所以直接构造其相同的有效树。
	other, err := preferencesExactTree([]byte(base + "}}"))
	if err != nil {
		t.Fatal(err)
	}
	portSection(t, other, "preferences")["candidate_page_size"] = "five"
	migrateTraditionalVariantRead(other, true)
	if _, err := portFrom[PreferencesSnapshot](other); err == nil {
		t.Error("其他字段损坏被掩盖")
	}
}
