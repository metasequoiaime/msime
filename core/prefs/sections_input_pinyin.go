package prefs

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"msime/core/base/sjson"
)

// ---- FuzzyPinyinRule ----

// FuzzyPinyinRule is a fuzzy-pinyin rule (engine-runtime prefs/types.rs:1044-1087), with the stable identifiers and bit assignments the Engine and the Apple host share. It has no default; the zero value is the first variant. The Go value is the bit number of Mask.
type FuzzyPinyinRule uint8

const (
	FuzzyZZh FuzzyPinyinRule = iota
	FuzzyCCh
	FuzzySSh
	FuzzyNL
	FuzzyFH
	FuzzyRL
	FuzzyAnAng
	FuzzyEnEng
	FuzzyInIng
	FuzzyIanIang
	FuzzyUanUang
)

var sectionsInputFuzzyPinyinRuleCodec = enumsCodec{rust: "FuzzyPinyinRule", names: []string{"z-zh", "c-ch", "s-sh", "n-l", "f-h", "r-l", "an-ang", "en-eng", "in-ing", "ian-iang", "uan-uang"}}

func (r FuzzyPinyinRule) String() string { return sectionsInputFuzzyPinyinRuleCodec.name(uint8(r)) }

func ParseFuzzyPinyinRule(s string) (FuzzyPinyinRule, bool) {
	v, ok := sectionsInputFuzzyPinyinRuleCodec.parse(s)
	return FuzzyPinyinRule(v), ok
}

// Mask is FuzzyPinyinRule::mask, the rule's bit in the Engine's fuzzy mask.
func (r FuzzyPinyinRule) Mask() uint32 { return 1 << r }

func (r FuzzyPinyinRule) MarshalText() ([]byte, error) {
	return sectionsInputFuzzyPinyinRuleCodec.marshalText(uint8(r))
}

func (r *FuzzyPinyinRule) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputFuzzyPinyinRuleCodec, data, r)
}

// FuzzyPinyinRuleSet is the BTreeSet<FuzzyPinyinRule> of fuzzy_pinyin.rules as the union of the rules' masks. It is written as an array in declaration order, and read through deserialize_known_elements (types.rs:1317-1337): the names this version knows are kept, any other string (a rule a newer version added) is dropped, an element that is not a string is an error.
type FuzzyPinyinRuleSet uint32

// FuzzyPinyinRulesOf returns the set of rules.
func FuzzyPinyinRulesOf(rules ...FuzzyPinyinRule) FuzzyPinyinRuleSet {
	var set FuzzyPinyinRuleSet
	for _, rule := range rules {
		set |= FuzzyPinyinRuleSet(rule.Mask())
	}
	return set
}

// Has reports whether rule is in the set.
func (s FuzzyPinyinRuleSet) Has(rule FuzzyPinyinRule) bool { return uint32(s)&rule.Mask() != 0 }

// Rules lists the set in the BTreeSet's order, which is the declaration order.
func (s FuzzyPinyinRuleSet) Rules() []FuzzyPinyinRule {
	var rules []FuzzyPinyinRule
	for rule := FuzzyZZh; rule <= FuzzyUanUang; rule++ {
		if s.Has(rule) {
			rules = append(rules, rule)
		}
	}
	return rules
}

func (s FuzzyPinyinRuleSet) MarshalJSON() ([]byte, error) {
	rules := s.Rules()
	if rules == nil {
		rules = []FuzzyPinyinRule{}
	}
	return sjson.Marshal(rules)
}

func (s *FuzzyPinyinRuleSet) UnmarshalJSON(data []byte) error {
	var elements []any
	if err := sjson.Unmarshal(data, &elements); err != nil {
		return err
	}
	var set FuzzyPinyinRuleSet
	for _, element := range elements {
		rule, err := sectionsInputFuzzyPinyinRuleCodec.fromValue(element)
		if err == nil {
			set |= FuzzyPinyinRuleSet(FuzzyPinyinRule(rule).Mask())
			continue
		}
		if _, newer := element.(string); !newer {
			return errors.New("data did not match any variant of untagged enum KnownOrNewer")
		}
	}
	*s = set
	return nil
}

// ---- FuzzyPinyinPreferences ----

// FuzzyPinyinPreferences is fuzzy_pinyin (types.rs:1104-1125). Every member has a default, so the zero value is the default. Rules dropped on reading are recorded and restored by the store (newer_list_values).
type FuzzyPinyinPreferences struct {
	Enabled bool               `json:"enabled"`
	Rules   FuzzyPinyinRuleSet `json:"rules"`
	// Seeded tells the first enable apart from an intentionally empty selection; persisted, never shown, written only when set.
	Seeded bool `json:"seeded,omitzero"`
}

// ActiveRules is FuzzyPinyinPreferences::active_rules: the Engine mask of the rules, 0 while disabled (the selection is kept).
func (p FuzzyPinyinPreferences) ActiveRules() uint32 {
	if !p.Enabled {
		return 0
	}
	return uint32(p.Rules)
}

func (p *FuzzyPinyinPreferences) UnmarshalJSON(data []byte) error {
	type plain FuzzyPinyinPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = FuzzyPinyinPreferences(v)
	return nil
}

// ---- QuanpinPreferences ----

// QuanpinPreferences is quanpin, the quanpin autocorrection (types.rs:1127-1142). Both members default to on.
type QuanpinPreferences struct {
	AutocorrectTransposition bool `json:"autocorrect_transposition"`
	AutocorrectNeighbor      bool `json:"autocorrect_neighbor"`
}

// DefaultQuanpinPreferences is QuanpinPreferences::default.
func DefaultQuanpinPreferences() QuanpinPreferences {
	return QuanpinPreferences{AutocorrectTransposition: true, AutocorrectNeighbor: true}
}

func (p *QuanpinPreferences) UnmarshalJSON(data []byte) error {
	type plain QuanpinPreferences
	v := plain(DefaultQuanpinPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = QuanpinPreferences(v)
	return nil
}

// ---- ShuangpinProfile ----

// ShuangpinProfile is the shuangpin layout (types.rs:1144-1156). The Go value is the declaration order.
type ShuangpinProfile uint8

const (
	ShuangpinXiaohe ShuangpinProfile = iota
	ShuangpinZiranma
	ShuangpinShoudao
	ShuangpinMicrosoft
	ShuangpinSmartAbc
	// ShuangpinCustom is the user's own table, Preferences::shuangpin_custom_profile.
	ShuangpinCustom
)

var sectionsInputShuangpinProfileCodec = enumsCodec{rust: "ShuangpinProfile", names: []string{"xiaohe", "ziranma", "shoudao", "microsoft", "smart_abc", "custom"}}

func (p ShuangpinProfile) String() string { return sectionsInputShuangpinProfileCodec.name(uint8(p)) }

func ParseShuangpinProfile(s string) (ShuangpinProfile, bool) {
	v, ok := sectionsInputShuangpinProfileCodec.parse(s)
	return ShuangpinProfile(v), ok
}

func (p ShuangpinProfile) MarshalText() ([]byte, error) {
	return sectionsInputShuangpinProfileCodec.marshalText(uint8(p))
}

func (p *ShuangpinProfile) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputShuangpinProfileCodec, data, p)
}

// ---- NineKeyShuangpinProfile ----

// NineKeyShuangpinProfile is the nine-key shuangpin scheme (#6572, types.rs:1158-1177). The default Migala3 is the zero value; the Engine's code is the declaration order, EngineCode.
type NineKeyShuangpinProfile uint8

const (
	NineKeyShuangpinMigala3 NineKeyShuangpinProfile = iota
	NineKeyShuangpinMigala2
	// NineKeyShuangpinGushi2Low is Gushi 2 with low duplicates.
	NineKeyShuangpinGushi2Low
	// NineKeyShuangpinCustom is the user's own table, Preferences::nine_key_shuangpin_custom_profile.
	NineKeyShuangpinCustom
)

var sectionsInputNineKeyShuangpinProfileCodec = enumsCodec{rust: "NineKeyShuangpinProfile", names: []string{"migala3", "migala2", "gushi2_low", "custom"}, declared: []string{"migala2", "migala3", "gushi2_low", "custom"}}

func (p NineKeyShuangpinProfile) String() string {
	return sectionsInputNineKeyShuangpinProfileCodec.name(uint8(p))
}

func ParseNineKeyShuangpinProfile(s string) (NineKeyShuangpinProfile, bool) {
	v, ok := sectionsInputNineKeyShuangpinProfileCodec.parse(s)
	return NineKeyShuangpinProfile(v), ok
}

// EngineCode is the declaration order, the Engine's NineKeyShuangpinKind code: migala2 0, migala3 1, gushi2_low 2, custom 3.
func (p NineKeyShuangpinProfile) EngineCode() uint32 {
	switch p {
	case NineKeyShuangpinMigala2:
		return 0
	case NineKeyShuangpinMigala3:
		return 1
	case NineKeyShuangpinGushi2Low:
		return 2
	}
	return 3
}

func (p NineKeyShuangpinProfile) MarshalText() ([]byte, error) {
	return sectionsInputNineKeyShuangpinProfileCodec.marshalText(uint8(p))
}

func (p *NineKeyShuangpinProfile) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputNineKeyShuangpinProfileCodec, data, p)
}

// ---- ShuangpinCustomProfile ----

const (
	// ShuangpinCustomMaxUnitsPerPart is ShuangpinCustomProfile::MAX_UNITS_PER_PART: a valid table has at most 3 + 33 + 12 units, the margin only stops what is plainly not a table.
	ShuangpinCustomMaxUnitsPerPart = 64
	// ShuangpinCustomMaxUnitBytes is ShuangpinCustomProfile::MAX_UNIT_BYTES.
	ShuangpinCustomMaxUnitBytes = 8
	// ShuangpinCustomMaxKeyBytes is ShuangpinCustomProfile::MAX_KEY_BYTES.
	ShuangpinCustomMaxKeyBytes = 4
)

// ShuangpinCustomProfile is a custom shuangpin key table (types.rs:1179-1219), one to one with the Engine's ShuangpinCustomTable: initials holds zh, ch and sh, finals the 33 finals, zero_initials the two-key codes of the 12 zero-initial syllables; keys are lowercase letters or ;, ü is v. Import and export use the same shape. The nine-key custom table has the same shape (all 23 initials, digit keys). Every member defaults to empty, so the zero value is the default; the document leaves an empty profile out (IsZero).
type ShuangpinCustomProfile struct {
	Initials     map[string]string `json:"initials"`
	Finals       map[string]string `json:"finals"`
	ZeroInitials map[string]string `json:"zero_initials"`
}

// IsEmpty is ShuangpinCustomProfile::is_empty.
func (p ShuangpinCustomProfile) IsEmpty() bool {
	return len(p.Initials) == 0 && len(p.Finals) == 0 && len(p.ZeroInitials) == 0
}

// IsZero is IsEmpty, the skip_serializing_if of the preferences document.
func (p ShuangpinCustomProfile) IsZero() bool { return p.IsEmpty() }

// Equal is the derived PartialEq; a nil and an empty map are the same table.
func (p ShuangpinCustomProfile) Equal(other ShuangpinCustomProfile) bool {
	same := func(a, b map[string]string) bool {
		if len(a) != len(b) {
			return false
		}
		for unit, key := range a {
			if otherKey, ok := b[unit]; !ok || otherKey != key {
				return false
			}
		}
		return true
	}
	return same(p.Initials, other.Initials) && same(p.Finals, other.Finals) && same(p.ZeroInitials, other.ZeroInitials)
}

// Validate is ShuangpinCustomProfile::validate: sizes and characters only, not whether the layout is usable. Each part at most 64 units, each unit at most 8 lowercase ASCII bytes, each key at most 4 graphic ASCII bytes.
func (p ShuangpinCustomProfile) Validate() bool {
	for _, part := range []map[string]string{p.Initials, p.Finals, p.ZeroInitials} {
		if len(part) > ShuangpinCustomMaxUnitsPerPart {
			return false
		}
		for unit, key := range part {
			if len(unit) > ShuangpinCustomMaxUnitBytes || len(key) > ShuangpinCustomMaxKeyBytes {
				return false
			}
			for i := 0; i < len(unit); i++ {
				if unit[i] < 'a' || unit[i] > 'z' {
					return false
				}
			}
			for i := 0; i < len(key); i++ {
				if key[i] < '!' || key[i] > '~' {
					return false
				}
			}
		}
	}
	return true
}

func (p *ShuangpinCustomProfile) UnmarshalJSON(data []byte) error {
	type plain ShuangpinCustomProfile
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = ShuangpinCustomProfile(v)
	return nil
}

// ---- WubiProfile ----

// WubiProfile is the wubi code table version (types.rs:1221-1245); the Go value is the declaration order, the Engine's wubi_profile code. Deserialisation is strict, as for a settings commit; the store reads an unknown value on disk (a version a newer release added) as wubi86 before deserialising (settle_newer_values_on_read, preferences.rs:5363-5370), through ParseWubiProfile.
type WubiProfile uint8

const (
	Wubi86 WubiProfile = iota
	Wubi98
	// WubiXsj is Xinshiji wubi, table wubixsj; appended last so its code is 2.
	WubiXsj
)

var sectionsInputWubiProfileCodec = enumsCodec{rust: "WubiProfile", names: []string{"wubi86", "wubi98", "wubixsj"}}

func (p WubiProfile) String() string { return sectionsInputWubiProfileCodec.name(uint8(p)) }

// ParseWubiProfile is WubiProfile::parse: wubi86, wubi98 or wubixsj, ok false for anything else.
func ParseWubiProfile(s string) (WubiProfile, bool) {
	v, ok := sectionsInputWubiProfileCodec.parse(s)
	return WubiProfile(v), ok
}

func (p WubiProfile) MarshalText() ([]byte, error) {
	return sectionsInputWubiProfileCodec.marshalText(uint8(p))
}

func (p *WubiProfile) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputWubiProfileCodec, data, p)
}

// ---- ShuangpinHelpcodeModes ----

// ShuangpinHelpcodeModes is how shuangpin helpcodes are triggered (types.rs:1247-1315), #[serde(default)], the [helpcode] group of Windows v0.11.1 installer/default_config/config.default.toml. The default (IsZero) is left out of the helpcode section.
type ShuangpinHelpcodeModes struct {
	// ManualTab takes helpcodes only after Tab; the other triggers keep their settings.
	ManualTab bool `json:"manual_tab"`
	// Direct is the trailing direct helpcode (shuangpin_helpcode_direct).
	Direct bool `json:"direct"`
	// TriggerBacktick, TriggerSemicolon and TriggerUppercase are the trailing indirect triggers.
	TriggerBacktick  bool `json:"trigger_backtick"`
	TriggerSemicolon bool `json:"trigger_semicolon"`
	TriggerUppercase bool `json:"trigger_uppercase"`
	// MidSentence is the mid-sentence indirect helpcode switch, with its three triggers.
	MidSentence          bool `json:"mid_sentence"`
	MidSentenceBacktick  bool `json:"mid_sentence_backtick"`
	MidSentenceSemicolon bool `json:"mid_sentence_semicolon"`
	MidSentenceUppercase bool `json:"mid_sentence_uppercase"`
	// DirectHelpcode is the Wanxiang-style direct switch (shuangpin_direct_helpcode), with its two four-code end marks.
	DirectHelpcode          bool `json:"direct_helpcode"`
	DirectHelpcodeSlash     bool `json:"direct_helpcode_slash"`
	DirectHelpcodeUppercase bool `json:"direct_helpcode_uppercase"`
}

// DefaultShuangpinHelpcodeModes is ShuangpinHelpcodeModes::default, the Windows v0.11.1 factory values: trailing direct on, trailing semicolon on, mid-sentence and Wanxiang direct off.
func DefaultShuangpinHelpcodeModes() ShuangpinHelpcodeModes {
	return ShuangpinHelpcodeModes{Direct: true, TriggerSemicolon: true, MidSentenceBacktick: true, DirectHelpcodeSlash: true}
}

// IsZero is ShuangpinHelpcodeModes::is_default.
func (m ShuangpinHelpcodeModes) IsZero() bool { return m == DefaultShuangpinHelpcodeModes() }

// Normalized is ShuangpinHelpcodeModes::normalized, which every save applies (preferences.rs:5017-5018): with mid-sentence on, a trigger key belongs to mid-sentence and not to trailing indirect; mid_sentence and direct_helpcode cannot both be on, and direct wins.
func (m ShuangpinHelpcodeModes) Normalized() ShuangpinHelpcodeModes {
	if m.DirectHelpcode {
		m.MidSentence = false
	}
	if m.MidSentence {
		m.TriggerBacktick = m.TriggerBacktick && !m.MidSentenceBacktick
		m.TriggerSemicolon = m.TriggerSemicolon && !m.MidSentenceSemicolon
		m.TriggerUppercase = m.TriggerUppercase && !m.MidSentenceUppercase
	}
	return m
}

func (m *ShuangpinHelpcodeModes) UnmarshalJSON(data []byte) error {
	type plain ShuangpinHelpcodeModes
	v := plain(DefaultShuangpinHelpcodeModes())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*m = ShuangpinHelpcodeModes(v)
	return nil
}

// ---- HelpcodeSchema ----

// CustomSchemaStem is custom_schema_stem (types.rs:1501-1515, re-exported by client-core helpcode.rs): the file stem of a custom/<stem> schema, ok false unless it stays one file name below helpcodes/custom (not empty, no leading dot, no control character and none of / \ : * ? " < > |), as the Engine's boundary checks.
func CustomSchemaStem(schema string) (string, bool) {
	stem, ok := strings.CutPrefix(schema, "custom/")
	if !ok || stem == "" || strings.HasPrefix(stem, ".") {
		return "", false
	}
	for _, r := range stem {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return "", false
		}
	}
	return stem, true
}

// IsCustomSchema is is_custom_schema: schema names a syntactically valid custom table.
func IsCustomSchema(schema string) bool {
	_, ok := CustomSchemaStem(schema)
	return ok
}

// HelpcodeSchemaKind is the variant of a HelpcodeSchema; the default Ziranma is the zero value.
type HelpcodeSchemaKind uint8

const (
	HelpcodeZiranma HelpcodeSchemaKind = iota
	HelpcodeLantian
	HelpcodeShouyou2
	HelpcodeShouyouplus
	HelpcodeXiaohe
	HelpcodeJiajia
	// HelpcodeWubi86 takes the first two codes of each character's full wubi 86 code (resources/helpcodes/wubi86_helpcode.txt).
	HelpcodeWubi86
	// HelpcodeCustom is a user table under the resource set's helpcodes/custom directory.
	HelpcodeCustom
)

var sectionsInputHelpcodeSchemaNames = [...]string{"ziranma", "lantian", "shouyou2_0", "shouyouplus", "xiaohe", "jiajia", "wubi86"}

// HelpcodeSchema is the helpcode table (types.rs:1522-1579), written as its name: a built-in table or custom/<stem>. Reading accepts exactly those, anything else fails with "unknown helpcode schema". The zero value is the default, ziranma; values are comparable.
type HelpcodeSchema struct {
	kind   HelpcodeSchemaKind
	custom string
}

// HelpcodeBuiltin returns a built-in schema; kind must not be HelpcodeCustom.
func HelpcodeBuiltin(kind HelpcodeSchemaKind) HelpcodeSchema {
	if kind == HelpcodeCustom {
		panic("prefs: HelpcodeBuiltin(HelpcodeCustom)")
	}
	return HelpcodeSchema{kind: kind}
}

// HelpcodeCustomSchema returns the custom schema of name (custom/<stem>), ok false unless IsCustomSchema(name).
func HelpcodeCustomSchema(name string) (HelpcodeSchema, bool) {
	if !IsCustomSchema(name) {
		return HelpcodeSchema{}, false
	}
	return HelpcodeSchema{kind: HelpcodeCustom, custom: name}, true
}

// ParseHelpcodeSchema reads a schema name as the Deserialize impl does.
func ParseHelpcodeSchema(name string) (HelpcodeSchema, bool) {
	for i, builtin := range sectionsInputHelpcodeSchemaNames {
		if name == builtin {
			return HelpcodeSchema{kind: HelpcodeSchemaKind(i)}, true
		}
	}
	return HelpcodeCustomSchema(name)
}

// Kind is the variant.
func (s HelpcodeSchema) Kind() HelpcodeSchemaKind { return s.kind }

// String is HelpcodeSchema::as_str.
func (s HelpcodeSchema) String() string {
	if s.kind == HelpcodeCustom {
		return s.custom
	}
	if int(s.kind) < len(sectionsInputHelpcodeSchemaNames) {
		return sectionsInputHelpcodeSchemaNames[s.kind]
	}
	return ""
}

func (s HelpcodeSchema) MarshalText() ([]byte, error) {
	name := s.String()
	if name == "" {
		return nil, fmt.Errorf("prefs: invalid HelpcodeSchema %d", s.kind)
	}
	return []byte(name), nil
}

// UnmarshalJSON reads String::deserialize, then the name.
func (s *HelpcodeSchema) UnmarshalJSON(data []byte) error {
	var name string
	if err := sjson.Unmarshal(data, &name); err != nil {
		return err
	}
	schema, ok := ParseHelpcodeSchema(name)
	if !ok {
		return errors.New("unknown helpcode schema")
	}
	*s = schema
	return nil
}

// ---- HelpcodePreferences ----

// HelpcodePreferences is quanpin_helpcode and shuangpin_helpcode (types.rs:1581-1615). It has no #[serde(default)]: schema is required; trigger_key reads as empty, enabled and show_in_candidate_window as on, strict_filter and grid as off (written only when on), modes as the default (written only when it differs).
type HelpcodePreferences struct {
	// TriggerKey is the Linux helpcode lead key; empty keeps Shift and a letter.
	TriggerKey string `json:"trigger_key"`
	// Enabled reads as on for an existing section without the key.
	Enabled               bool           `json:"enabled"`
	Schema                HelpcodeSchema `json:"schema"`
	ShowInCandidateWindow bool           `json:"show_in_candidate_window"`
	// StrictFilter makes a one-code helpcode exclude mismatching candidates instead of reranking them.
	StrictFilter bool `json:"strict_filter,omitzero"`
	// Grid lets fourteen- and eighteen-key layouts take a helpcode after a separator (SessionOptions::grid_helpcode).
	Grid bool `json:"grid,omitzero"`
	// Modes are the shuangpin-only triggers; quanpin_helpcode does not read them.
	Modes ShuangpinHelpcodeModes `json:"modes,omitzero"`
}

// DefaultHelpcodePreferences is HelpcodePreferences::default.
func DefaultHelpcodePreferences() HelpcodePreferences {
	return HelpcodePreferences{Enabled: true, ShowInCandidateWindow: true, Modes: DefaultShuangpinHelpcodeModes()}
}

// DefaultQuanpinHelpcode is default_quanpin_helpcode (types.rs:1617-1628), the quanpin_helpcode of a new document: on, ziranma, not shown in the candidate window.
func DefaultQuanpinHelpcode() HelpcodePreferences {
	return HelpcodePreferences{Enabled: true, Schema: HelpcodeBuiltin(HelpcodeZiranma), Modes: DefaultShuangpinHelpcodeModes()}
}

// DefaultShuangpinHelpcode is default_shuangpin_helpcode (types.rs:1630-1641): off, lantian, shown in the candidate window.
func DefaultShuangpinHelpcode() HelpcodePreferences {
	return HelpcodePreferences{Schema: HelpcodeBuiltin(HelpcodeLantian), ShowInCandidateWindow: true, Modes: DefaultShuangpinHelpcodeModes()}
}

// ActiveHelpcode is active_helpcode (types.rs:1643-1658): the shuangpin or quanpin section for those schemes, and for every other scheme the default with helpcode off.
func ActiveHelpcode(scheme InputScheme, quanpin, shuangpin HelpcodePreferences) HelpcodePreferences {
	switch scheme {
	case InputSchemeShuangpin:
		return shuangpin
	case InputSchemeQuanpin:
		return quanpin
	}
	off := DefaultHelpcodePreferences()
	off.Enabled = false
	return off
}

// UnmarshalJSON starts from the field defaults and fails when schema is missing.
func (p *HelpcodePreferences) UnmarshalJSON(data []byte) error {
	type plain HelpcodePreferences
	v := plain{Enabled: true, ShowInCandidateWindow: true, Modes: DefaultShuangpinHelpcodeModes()}
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	if err := sectionsInputRequire(data, "schema"); err != nil {
		return err
	}
	*p = HelpcodePreferences(v)
	return nil
}
