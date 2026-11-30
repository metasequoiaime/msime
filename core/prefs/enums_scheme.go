package prefs

import (
	"fmt"
	"math/bits"
	"strings"

	"msime/core/base/sjson"
)

// ---- InputScheme ----

// InputScheme is the engine input scheme (engine-runtime prefs/types.rs:9-31). The Go value is the Engine ordinal, the declaration order.
type InputScheme uint8

const (
	InputSchemeQuanpin InputScheme = iota
	InputSchemeShuangpin
	InputSchemeWubi
	InputSchemeJapanese
	// InputSchemeKorean is Korean Hangul on the Dubeolsik layout.
	InputSchemeKorean
	// InputSchemeCantonese is toneless Jyutping, a Chinese scheme.
	InputSchemeCantonese
	// InputSchemeZhuyin is Bopomofo on the Dachen layout, a Chinese scheme.
	InputSchemeZhuyin
	// InputSchemeVietnamese is Vietnamese through Telex or VNI.
	InputSchemeVietnamese
	// InputSchemeTibetan is EWTS on a Latin keyboard, not a Chinese scheme.
	InputSchemeTibetan
	// InputSchemeStroke is single characters by stroke order, a Chinese scheme.
	InputSchemeStroke
)

var enumsInputSchemeCodec = enumsCodec{rust: "InputScheme", names: []string{"quanpin", "shuangpin", "wubi", "japanese", "korean", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke"}}

func (s InputScheme) String() string { return enumsInputSchemeCodec.name(uint8(s)) }

func ParseInputScheme(s string) (InputScheme, bool) {
	v, ok := enumsInputSchemeCodec.parse(s)
	return InputScheme(v), ok
}

func (s InputScheme) MarshalText() ([]byte, error) {
	return enumsInputSchemeCodec.marshalText(uint8(s))
}

func (s *InputScheme) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsInputSchemeCodec, data, s)
}

// ---- ChineseScheme ----

// ChineseScheme is one of the Chinese input schemes (types.rs:215-255). It has no Rust Default; the zero value is Quanpin.
type ChineseScheme uint8

const (
	ChineseSchemeQuanpin ChineseScheme = iota
	ChineseSchemeShuangpin
	ChineseSchemeWubi
	ChineseSchemeCantonese
	ChineseSchemeZhuyin
	ChineseSchemeStroke
)

var enumsChineseSchemeCodec = enumsCodec{rust: "ChineseScheme", names: []string{"quanpin", "shuangpin", "wubi", "cantonese", "zhuyin", "stroke"}}

func (s ChineseScheme) String() string { return enumsChineseSchemeCodec.name(uint8(s)) }

func ParseChineseScheme(s string) (ChineseScheme, bool) {
	v, ok := enumsChineseSchemeCodec.parse(s)
	return ChineseScheme(v), ok
}

func (s ChineseScheme) MarshalText() ([]byte, error) {
	return enumsChineseSchemeCodec.marshalText(uint8(s))
}

func (s *ChineseScheme) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsChineseSchemeCodec, data, s)
}

// ChineseSchemeOf is ChineseScheme::of: the Chinese scheme scheme is, ok false for Japanese, Korean, Vietnamese and Tibetan.
func ChineseSchemeOf(scheme InputScheme) (ChineseScheme, bool) {
	switch scheme {
	case InputSchemeQuanpin:
		return ChineseSchemeQuanpin, true
	case InputSchemeShuangpin:
		return ChineseSchemeShuangpin, true
	case InputSchemeWubi:
		return ChineseSchemeWubi, true
	case InputSchemeCantonese:
		return ChineseSchemeCantonese, true
	case InputSchemeZhuyin:
		return ChineseSchemeZhuyin, true
	case InputSchemeStroke:
		return ChineseSchemeStroke, true
	}
	return 0, false
}

// InputScheme is From<ChineseScheme> for InputScheme.
func (s ChineseScheme) InputScheme() InputScheme {
	switch s {
	case ChineseSchemeShuangpin:
		return InputSchemeShuangpin
	case ChineseSchemeWubi:
		return InputSchemeWubi
	case ChineseSchemeCantonese:
		return InputSchemeCantonese
	case ChineseSchemeZhuyin:
		return InputSchemeZhuyin
	case ChineseSchemeStroke:
		return InputSchemeStroke
	}
	return InputSchemeQuanpin
}

// ---- Korean, Cantonese and Vietnamese sections ----

// KoreanLayout is the physical Korean keyboard layout (types.rs:257-264).
type KoreanLayout uint8

const (
	KoreanDubeolsik KoreanLayout = iota
	KoreanRomaja
)

var enumsKoreanLayoutCodec = enumsCodec{rust: "KoreanLayout", names: []string{"dubeolsik", "romaja"}}

func (l KoreanLayout) String() string { return enumsKoreanLayoutCodec.name(uint8(l)) }

func ParseKoreanLayout(s string) (KoreanLayout, bool) {
	v, ok := enumsKoreanLayoutCodec.parse(s)
	return KoreanLayout(v), ok
}

func (l KoreanLayout) MarshalText() ([]byte, error) {
	return enumsKoreanLayoutCodec.marshalText(uint8(l))
}

func (l *KoreanLayout) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsKoreanLayoutCodec, data, l)
}

// KoreanPreferences is the korean section (types.rs:266-270), #[serde(default)]. The zero value is the default.
type KoreanPreferences struct {
	Layout KoreanLayout `json:"layout"`
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *KoreanPreferences) UnmarshalJSON(data []byte) error {
	type plain KoreanPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = KoreanPreferences(v)
	return nil
}

// CantoneseInputMethod is how desktop hosts read Cantonese input (types.rs:272-279).
type CantoneseInputMethod uint8

const (
	CantoneseJyutping CantoneseInputMethod = iota
	CantoneseShuangpin
)

var enumsCantoneseInputMethodCodec = enumsCodec{rust: "CantoneseInputMethod", names: []string{"jyutping", "shuangpin"}}

func (m CantoneseInputMethod) String() string { return enumsCantoneseInputMethodCodec.name(uint8(m)) }

func ParseCantoneseInputMethod(s string) (CantoneseInputMethod, bool) {
	v, ok := enumsCantoneseInputMethodCodec.parse(s)
	return CantoneseInputMethod(v), ok
}

func (m CantoneseInputMethod) MarshalText() ([]byte, error) {
	return enumsCantoneseInputMethodCodec.marshalText(uint8(m))
}

func (m *CantoneseInputMethod) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsCantoneseInputMethodCodec, data, m)
}

// CantonesePreferences is the cantonese section (types.rs:281-292), #[serde(default)]. The zero value is the default, so omitzero is its is_default.
type CantonesePreferences struct {
	InputMethod CantoneseInputMethod `json:"input_method"`
}

// IsDefault is CantonesePreferences::is_default.
func (p CantonesePreferences) IsDefault() bool { return p == CantonesePreferences{} }

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *CantonesePreferences) UnmarshalJSON(data []byte) error {
	type plain CantonesePreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = CantonesePreferences(v)
	return nil
}

// VietnameseInputMethod is how Vietnamese letters and tones are typed (types.rs:294-301); the Go value is the Engine code.
type VietnameseInputMethod uint8

const (
	VietnameseTelex VietnameseInputMethod = iota
	VietnameseVni
)

var enumsVietnameseInputMethodCodec = enumsCodec{rust: "VietnameseInputMethod", names: []string{"telex", "vni"}}

func (m VietnameseInputMethod) String() string { return enumsVietnameseInputMethodCodec.name(uint8(m)) }

func ParseVietnameseInputMethod(s string) (VietnameseInputMethod, bool) {
	v, ok := enumsVietnameseInputMethodCodec.parse(s)
	return VietnameseInputMethod(v), ok
}

func (m VietnameseInputMethod) MarshalText() ([]byte, error) {
	return enumsVietnameseInputMethodCodec.marshalText(uint8(m))
}

func (m *VietnameseInputMethod) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsVietnameseInputMethodCodec, data, m)
}

// VietnameseToneStyle is where the tone mark goes in oa, oe and uy (types.rs:303-310); the Go value is the Engine code.
type VietnameseToneStyle uint8

const (
	// VietnameseToneModern puts it on the second vowel (hoà).
	VietnameseToneModern VietnameseToneStyle = iota
	// VietnameseToneClassic puts it on the first (hòa).
	VietnameseToneClassic
)

var enumsVietnameseToneStyleCodec = enumsCodec{rust: "VietnameseToneStyle", names: []string{"modern", "classic"}}

func (s VietnameseToneStyle) String() string { return enumsVietnameseToneStyleCodec.name(uint8(s)) }

func ParseVietnameseToneStyle(s string) (VietnameseToneStyle, bool) {
	v, ok := enumsVietnameseToneStyleCodec.parse(s)
	return VietnameseToneStyle(v), ok
}

func (s VietnameseToneStyle) MarshalText() ([]byte, error) {
	return enumsVietnameseToneStyleCodec.marshalText(uint8(s))
}

func (s *VietnameseToneStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsVietnameseToneStyleCodec, data, s)
}

// VietnamesePreferences is the vietnamese section (types.rs:312-317), #[serde(default)]. The zero value is the default.
type VietnamesePreferences struct {
	InputMethod VietnameseInputMethod `json:"input_method"`
	ToneStyle   VietnameseToneStyle   `json:"tone_style"`
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *VietnamesePreferences) UnmarshalJSON(data []byte) error {
	type plain VietnamesePreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = VietnamesePreferences(v)
	return nil
}

// ---- TouchKeyboardScheme ----

// TouchKeyboardScheme is an entry of the touch keyboard scheme pickers (types.rs:121-213). The Go value is the declaration order, which is also Rust's Ord; schemes are appended, never reordered. It has no Rust Default; the zero value is Quanpin.
type TouchKeyboardScheme uint8

const (
	TouchSchemeQuanpin TouchKeyboardScheme = iota
	TouchSchemeNineKey
	TouchSchemeXiaohe
	TouchSchemeZiranma
	TouchSchemeMicrosoft
	TouchSchemeShoudao
	TouchSchemeWubi
	TouchSchemeJapaneseNineKey
	TouchSchemeJapanese
	TouchSchemeHandwriting
	TouchSchemeKorean
	TouchSchemeCantonese
	TouchSchemeZhuyin
	TouchSchemeVietnamese
	TouchSchemeTibetan
	TouchSchemeStroke
	TouchSchemeZhuyinNineKey
	TouchSchemeFourteenKey
	TouchSchemeNineKeyShuangpin
	TouchSchemeEighteenKey
	TouchSchemeCantoneseShuangpin
)

var enumsTouchKeyboardSchemeCodec = enumsCodec{rust: "TouchKeyboardScheme", names: []string{
	"quanpin", "nine_key", "xiaohe", "ziranma", "microsoft", "shoudao", "wubi", "japanese_nine_key", "japanese", "handwriting", "korean",
	"cantonese", "zhuyin", "vietnamese", "tibetan", "stroke", "zhuyin_nine_key", "fourteen_key", "nine_key_shuangpin", "eighteen_key", "cantonese_shuangpin",
}}

// AllTouchKeyboardSchemes is TouchKeyboardScheme::ALL, every scheme in picker order.
var AllTouchKeyboardSchemes = [21]TouchKeyboardScheme{
	TouchSchemeQuanpin, TouchSchemeNineKey, TouchSchemeXiaohe, TouchSchemeZiranma, TouchSchemeMicrosoft, TouchSchemeShoudao, TouchSchemeWubi,
	TouchSchemeJapaneseNineKey, TouchSchemeJapanese, TouchSchemeHandwriting, TouchSchemeKorean, TouchSchemeCantonese, TouchSchemeZhuyin,
	TouchSchemeVietnamese, TouchSchemeTibetan, TouchSchemeStroke, TouchSchemeZhuyinNineKey, TouchSchemeFourteenKey, TouchSchemeNineKeyShuangpin,
	TouchSchemeEighteenKey, TouchSchemeCantoneseShuangpin,
}

// DefaultEnabledTouchKeyboardSchemes is TouchKeyboardScheme::DEFAULT_ENABLED, what a new install shows: only the Chinese schemes.
var DefaultEnabledTouchKeyboardSchemes = [8]TouchKeyboardScheme{
	TouchSchemeQuanpin, TouchSchemeNineKey, TouchSchemeXiaohe, TouchSchemeZiranma, TouchSchemeMicrosoft, TouchSchemeShoudao, TouchSchemeWubi, TouchSchemeHandwriting,
}

// LegacyDefaultEnabledTouchKeyboardSchemes is TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED, the default list before it became Chinese only; a document without a stored list means this list.
var LegacyDefaultEnabledTouchKeyboardSchemes = [11]TouchKeyboardScheme{
	TouchSchemeQuanpin, TouchSchemeNineKey, TouchSchemeXiaohe, TouchSchemeZiranma, TouchSchemeMicrosoft, TouchSchemeShoudao, TouchSchemeWubi,
	TouchSchemeJapaneseNineKey, TouchSchemeJapanese, TouchSchemeHandwriting, TouchSchemeKorean,
}

func (s TouchKeyboardScheme) String() string { return enumsTouchKeyboardSchemeCodec.name(uint8(s)) }

func ParseTouchKeyboardScheme(s string) (TouchKeyboardScheme, bool) {
	v, ok := enumsTouchKeyboardSchemeCodec.parse(s)
	return TouchKeyboardScheme(v), ok
}

func (s TouchKeyboardScheme) MarshalText() ([]byte, error) {
	return enumsTouchKeyboardSchemeCodec.marshalText(uint8(s))
}

func (s *TouchKeyboardScheme) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTouchKeyboardSchemeCodec, data, s)
}

// TouchKeyboardSchemeSet is a BTreeSet<TouchKeyboardScheme>: bit n is the scheme with Go value n, so iteration is Rust's Ord. The zero value is the empty set.
type TouchKeyboardSchemeSet uint32

// NewTouchKeyboardSchemeSet collects schemes, as .collect::<BTreeSet<_>>() does.
func NewTouchKeyboardSchemeSet(schemes ...TouchKeyboardScheme) TouchKeyboardSchemeSet {
	var set TouchKeyboardSchemeSet
	for _, scheme := range schemes {
		set = set.With(scheme)
	}
	return set
}

// Contains reports whether scheme is in the set.
func (s TouchKeyboardSchemeSet) Contains(scheme TouchKeyboardScheme) bool {
	return scheme < 32 && s&(1<<scheme) != 0
}

// With returns the set with scheme inserted.
func (s TouchKeyboardSchemeSet) With(scheme TouchKeyboardScheme) TouchKeyboardSchemeSet {
	return s | 1<<scheme
}

// Without returns the set with scheme removed.
func (s TouchKeyboardSchemeSet) Without(scheme TouchKeyboardScheme) TouchKeyboardSchemeSet {
	return s &^ (1 << scheme)
}

// Len is the number of schemes.
func (s TouchKeyboardSchemeSet) Len() int { return bits.OnesCount32(uint32(s)) }

// Schemes lists the set in order.
func (s TouchKeyboardSchemeSet) Schemes() []TouchKeyboardScheme {
	schemes := make([]TouchKeyboardScheme, 0, s.Len())
	for _, scheme := range AllTouchKeyboardSchemes {
		if s.Contains(scheme) {
			schemes = append(schemes, scheme)
		}
	}
	return schemes
}

// MarshalJSON writes the schemes in order, as a BTreeSet is written; a bit that names no scheme is an error.
func (s TouchKeyboardSchemeSet) MarshalJSON() ([]byte, error) {
	schemes := s.Schemes()
	if NewTouchKeyboardSchemeSet(schemes...) != s {
		return nil, fmt.Errorf("prefs: invalid TouchKeyboardSchemeSet %#x", uint32(s))
	}
	return sjson.Marshal(schemes)
}

// UnmarshalJSON reads an array of schemes strictly, as BTreeSet<TouchKeyboardScheme> does; repeats collapse.
func (s *TouchKeyboardSchemeSet) UnmarshalJSON(data []byte) error {
	var schemes []TouchKeyboardScheme
	if err := sjson.Unmarshal(data, &schemes); err != nil {
		return err
	}
	*s = NewTouchKeyboardSchemeSet(schemes...)
	return nil
}

// ---- StoredTouchKeyboardScheme ----

// StoredTouchKeyboardSchemeKind classifies a scheme value found in a document (types.rs:1356-1385): the retired thoughtful_reply, a current scheme, or a name a newer version wrote.
type StoredTouchKeyboardSchemeKind uint8

const (
	StoredTouchSchemeRetiredThoughtfulReply StoredTouchKeyboardSchemeKind = iota + 1
	StoredTouchSchemeCurrent
	StoredTouchSchemeNewer
)

// enumsRetiredThoughtfulReply is the scheme that became a keyboard toolbar tool.
const enumsRetiredThoughtfulReply = "thoughtful_reply"

// ClassifyStoredTouchKeyboardScheme reads a decoded JSON value (as sjson decodes into any) the way StoredTouchKeyboardScheme deserializes: thoughtful_reply is retired, a scheme name (or its {"name": null} form) is current, any other string is newer, and anything else is an error.
func ClassifyStoredTouchKeyboardScheme(value any) (StoredTouchKeyboardSchemeKind, TouchKeyboardScheme, error) {
	if name, ok := value.(string); ok {
		if name == enumsRetiredThoughtfulReply {
			return StoredTouchSchemeRetiredThoughtfulReply, 0, nil
		}
		if scheme, known := ParseTouchKeyboardScheme(name); known {
			return StoredTouchSchemeCurrent, scheme, nil
		}
		return StoredTouchSchemeNewer, 0, nil
	}
	if name, err := enumsVariantName(value, "StoredTouchKeyboardScheme"); err == nil {
		if name == enumsRetiredThoughtfulReply {
			return StoredTouchSchemeRetiredThoughtfulReply, 0, nil
		}
		if scheme, known := ParseTouchKeyboardScheme(name); known {
			return StoredTouchSchemeCurrent, scheme, nil
		}
	}
	return 0, 0, fmt.Errorf("data did not match any variant of untagged enum StoredTouchKeyboardScheme")
}

// IsNewerStoredTouchKeyboardScheme is StoredTouchKeyboardScheme::is_newer: the value is a scheme name a newer version wrote, which a read records and a save puts back.
func IsNewerStoredTouchKeyboardScheme(value any) bool {
	kind, _, err := ClassifyStoredTouchKeyboardScheme(value)
	return err == nil && kind == StoredTouchSchemeNewer
}

// ---- TouchKeyboardSchemePreferences ----

// TouchSchemeOffers is what the touch scheme defaults ask of an edition (types.rs:1344-1350): whether its touch keyboard offers a scheme entry, and how many input schemes it offers.
type TouchSchemeOffers interface {
	OffersTouchScheme(scheme TouchKeyboardScheme) bool
	InputSchemeCount() int
}

// TouchKeyboardSchemePreferences is touch_keyboard_schemes (types.rs:1352-1502): the enabled scheme entries and the selected one. It is read through StoredTouchKeyboardSchemePreferences (#[serde(from = ...)]): no enabled list (missing or null) means the legacy default list; retired and newer names are dropped, and a list that held only such names becomes [quanpin], while a stored empty list stays empty for validation to reject; a retired selection becomes the first enabled scheme and a newer one no selection.
type TouchKeyboardSchemePreferences struct {
	Enabled  TouchKeyboardSchemeSet `json:"enabled"`
	Selected *TouchKeyboardScheme   `json:"selected,omitzero"`
}

// DefaultTouchKeyboardSchemePreferences is TouchKeyboardSchemePreferences::default: DEFAULT_ENABLED, nothing selected.
func DefaultTouchKeyboardSchemePreferences() TouchKeyboardSchemePreferences {
	return TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(DefaultEnabledTouchKeyboardSchemes[:]...)}
}

// TouchKeyboardSchemePreferencesWithoutStoredList is TouchKeyboardSchemePreferences::without_stored_list, what a document without touch_keyboard_schemes reads as: LEGACY_DEFAULT_ENABLED.
func TouchKeyboardSchemePreferencesWithoutStoredList() TouchKeyboardSchemePreferences {
	return TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(LegacyDefaultEnabledTouchKeyboardSchemes[:]...)}
}

// TouchKeyboardSchemePreferencesForEdition is TouchKeyboardSchemePreferences::for_edition: the DEFAULT_ENABLED entries the edition offers, every offered entry for a single-scheme edition, and, when handwriting would be the first enabled entry, the first other entry selected.
func TouchKeyboardSchemePreferencesForEdition(edition TouchSchemeOffers) TouchKeyboardSchemePreferences {
	return enumsTouchSchemesForEditionFrom(edition, DefaultEnabledTouchKeyboardSchemes[:])
}

// TouchKeyboardSchemePreferencesLegacyForEdition is TouchKeyboardSchemePreferences::legacy_for_edition: for_edition over LEGACY_DEFAULT_ENABLED, for a state directory an older version prepared without ever saving preferences.
func TouchKeyboardSchemePreferencesLegacyForEdition(edition TouchSchemeOffers) TouchKeyboardSchemePreferences {
	return enumsTouchSchemesForEditionFrom(edition, LegacyDefaultEnabledTouchKeyboardSchemes[:])
}

func enumsTouchSchemesForEditionFrom(edition TouchSchemeOffers, defaults []TouchKeyboardScheme) TouchKeyboardSchemePreferences {
	single := edition.InputSchemeCount() == 1
	defaultSet := NewTouchKeyboardSchemeSet(defaults...)
	var preferences TouchKeyboardSchemePreferences
	for _, scheme := range AllTouchKeyboardSchemes {
		if edition.OffersTouchScheme(scheme) && (single || defaultSet.Contains(scheme)) {
			preferences.Enabled = preferences.Enabled.With(scheme)
		}
	}
	if preferences.FirstEnabled() == TouchSchemeHandwriting {
		for _, scheme := range preferences.Enabled.Schemes() {
			if scheme != TouchSchemeHandwriting {
				selected := scheme
				preferences.Selected = &selected
				break
			}
		}
	}
	return preferences
}

// FirstEnabled is TouchKeyboardSchemePreferences::first_enabled: the first enabled scheme in ALL order, Quanpin when none is.
func (p TouchKeyboardSchemePreferences) FirstEnabled() TouchKeyboardScheme {
	for _, scheme := range AllTouchKeyboardSchemes {
		if p.Enabled.Contains(scheme) {
			return scheme
		}
	}
	return TouchSchemeQuanpin
}

// Equal compares by value, Selected included.
func (p TouchKeyboardSchemePreferences) Equal(other TouchKeyboardSchemePreferences) bool {
	if p.Enabled != other.Enabled || (p.Selected == nil) != (other.Selected == nil) {
		return false
	}
	return p.Selected == nil || *p.Selected == *other.Selected
}

// enumsStoredTouchSchemes is StoredTouchKeyboardSchemePreferences: both members optional, unknown members skipped. *any reads null as nil, which serde's Option reads as None, the same as a missing member.
type enumsStoredTouchSchemes struct {
	Enabled  *[]any `json:"enabled"`
	Selected *any   `json:"selected"`
}

// UnmarshalJSON reads the stored form and converts it as From<StoredTouchKeyboardSchemePreferences> does.
func (p *TouchKeyboardSchemePreferences) UnmarshalJSON(data []byte) error {
	var stored enumsStoredTouchSchemes
	if err := sjson.Unmarshal(data, &stored); err != nil {
		return err
	}
	var preferences TouchKeyboardSchemePreferences
	if stored.Enabled == nil {
		preferences.Enabled = NewTouchKeyboardSchemeSet(LegacyDefaultEnabledTouchKeyboardSchemes[:]...)
	} else {
		for _, value := range *stored.Enabled {
			kind, scheme, err := ClassifyStoredTouchKeyboardScheme(value)
			if err != nil {
				return err
			}
			if kind == StoredTouchSchemeCurrent {
				preferences.Enabled = preferences.Enabled.With(scheme)
			}
		}
		if preferences.Enabled == 0 && len(*stored.Enabled) > 0 {
			preferences.Enabled = preferences.Enabled.With(TouchSchemeQuanpin)
		}
	}
	if stored.Selected != nil && *stored.Selected != nil {
		kind, scheme, err := ClassifyStoredTouchKeyboardScheme(*stored.Selected)
		if err != nil {
			return err
		}
		switch kind {
		case StoredTouchSchemeCurrent:
			preferences.Selected = &scheme
		case StoredTouchSchemeRetiredThoughtfulReply:
			first := preferences.FirstEnabled()
			preferences.Selected = &first
		}
	}
	*p = preferences
	return nil
}

// String is a debugging form.
func (s TouchKeyboardSchemeSet) String() string {
	names := make([]string, 0, s.Len())
	for _, scheme := range s.Schemes() {
		names = append(names, scheme.String())
	}
	return "{" + strings.Join(names, ", ") + "}"
}
