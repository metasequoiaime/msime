package prefs

// The display enums of preferences.rs:2201-2289 and engine-runtime prefs/types.rs:673-679.

// ---- ThemeMode ----

// ThemeMode is the desktop light or dark mode. Rust declares Dark, Light, System with System the default; here the default is the zero value, so the Go order is System, Dark, Light.
type ThemeMode uint8

const (
	ThemeModeSystem ThemeMode = iota
	ThemeModeDark
	ThemeModeLight
)

var enumsThemeModeCodec = enumsCodec{rust: "ThemeMode", names: []string{"system", "dark", "light"}, declared: []string{"dark", "light", "system"}}

func (m ThemeMode) String() string { return enumsThemeModeCodec.name(uint8(m)) }

func ParseThemeMode(s string) (ThemeMode, bool) {
	v, ok := enumsThemeModeCodec.parse(s)
	return ThemeMode(v), ok
}

func (m ThemeMode) MarshalText() ([]byte, error) { return enumsThemeModeCodec.marshalText(uint8(m)) }

func (m *ThemeMode) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsThemeModeCodec, data, m)
}

// ---- SettingsTheme ----

// SettingsTheme is the settings app's own appearance.
type SettingsTheme uint8

const (
	SettingsThemeFollow SettingsTheme = iota
	SettingsThemeDark
	SettingsThemeLight
)

var enumsSettingsThemeCodec = enumsCodec{rust: "SettingsTheme", names: []string{"follow", "dark", "light"}}

func (t SettingsTheme) String() string { return enumsSettingsThemeCodec.name(uint8(t)) }

func ParseSettingsTheme(s string) (SettingsTheme, bool) {
	v, ok := enumsSettingsThemeCodec.parse(s)
	return SettingsTheme(v), ok
}

func (t SettingsTheme) MarshalText() ([]byte, error) {
	return enumsSettingsThemeCodec.marshalText(uint8(t))
}

func (t *SettingsTheme) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsSettingsThemeCodec, data, t)
}

// ---- CandidateLayout ----

// CandidateLayout is the candidate window's orientation. Rust declares Horizontal, Vertical with Vertical the default; the Go order is Vertical, Horizontal.
type CandidateLayout uint8

const (
	CandidateLayoutVertical CandidateLayout = iota
	CandidateLayoutHorizontal
)

var enumsCandidateLayoutCodec = enumsCodec{rust: "CandidateLayout", names: []string{"vertical", "horizontal"}, declared: []string{"horizontal", "vertical"}}

func (l CandidateLayout) String() string { return enumsCandidateLayoutCodec.name(uint8(l)) }

func ParseCandidateLayout(s string) (CandidateLayout, bool) {
	v, ok := enumsCandidateLayoutCodec.parse(s)
	return CandidateLayout(v), ok
}

func (l CandidateLayout) MarshalText() ([]byte, error) {
	return enumsCandidateLayoutCodec.marshalText(uint8(l))
}

func (l *CandidateLayout) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsCandidateLayoutCodec, data, l)
}

// ---- CandidateCountMode ----

// CandidateCountMode is whether a candidate page holds a fixed count or adapts to the width.
type CandidateCountMode uint8

const (
	CandidateCountFixed CandidateCountMode = iota
	CandidateCountAdaptive
)

var enumsCandidateCountModeCodec = enumsCodec{rust: "CandidateCountMode", names: []string{"fixed", "adaptive"}}

func (m CandidateCountMode) String() string { return enumsCandidateCountModeCodec.name(uint8(m)) }

func ParseCandidateCountMode(s string) (CandidateCountMode, bool) {
	v, ok := enumsCandidateCountModeCodec.parse(s)
	return CandidateCountMode(v), ok
}

func (m CandidateCountMode) MarshalText() ([]byte, error) {
	return enumsCandidateCountModeCodec.marshalText(uint8(m))
}

func (m *CandidateCountMode) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsCandidateCountModeCodec, data, m)
}

// ---- CandidateFontWeight ----

// CandidateFontWeight is the candidate text weight (preferences.rs:2235-2270): only these four, since most Chinese faces have nothing between them and no italic. The hosts' weight tables are checked against these values by scripts/test-candidate-font-weight-parity.py. The zero value is the default, so omitzero is is_default_candidate_font_weight.
type CandidateFontWeight uint8

const (
	CandidateFontRegular CandidateFontWeight = iota
	CandidateFontMedium
	CandidateFontSemibold
	CandidateFontBold
)

var enumsCandidateFontWeightCodec = enumsCodec{rust: "CandidateFontWeight", names: []string{"regular", "medium", "semibold", "bold"}}

func (w CandidateFontWeight) String() string { return enumsCandidateFontWeightCodec.name(uint8(w)) }

func ParseCandidateFontWeight(s string) (CandidateFontWeight, bool) {
	v, ok := enumsCandidateFontWeightCodec.parse(s)
	return CandidateFontWeight(v), ok
}

// Value is CandidateFontWeight::value, the OpenType and CSS numeric weight: 400, 500, 600, 700.
func (w CandidateFontWeight) Value() uint16 {
	switch w {
	case CandidateFontMedium:
		return 500
	case CandidateFontSemibold:
		return 600
	case CandidateFontBold:
		return 700
	}
	return 400
}

// PreeditValue is CandidateFontWeight::preedit_value: the preedit row is semibold, or the candidate weight when that is heavier.
func (w CandidateFontWeight) PreeditValue() uint16 {
	return max(w.Value(), 600)
}

func (w CandidateFontWeight) MarshalText() ([]byte, error) {
	return enumsCandidateFontWeightCodec.marshalText(uint8(w))
}

func (w *CandidateFontWeight) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsCandidateFontWeightCodec, data, w)
}

// ---- CandidatePreeditStyle ----

// CandidatePreeditStyle is whether the desktop candidate window draws the spelling row.
type CandidatePreeditStyle uint8

const (
	CandidatePreeditPinyin CandidatePreeditStyle = iota
	CandidatePreeditEmpty
)

var enumsCandidatePreeditStyleCodec = enumsCodec{rust: "CandidatePreeditStyle", names: []string{"pinyin", "empty"}}

func (s CandidatePreeditStyle) String() string { return enumsCandidatePreeditStyleCodec.name(uint8(s)) }

func ParseCandidatePreeditStyle(s string) (CandidatePreeditStyle, bool) {
	v, ok := enumsCandidatePreeditStyleCodec.parse(s)
	return CandidatePreeditStyle(v), ok
}

func (s CandidatePreeditStyle) MarshalText() ([]byte, error) {
	return enumsCandidatePreeditStyleCodec.marshalText(uint8(s))
}

func (s *CandidatePreeditStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsCandidatePreeditStyleCodec, data, s)
}

// ---- PreeditStyle ----

// PreeditStyle is what the inline composition shows: the raw keys, the pinyin, or nothing.
type PreeditStyle uint8

const (
	PreeditRaw PreeditStyle = iota
	PreeditPinyin
	PreeditEmpty
)

var enumsPreeditStyleCodec = enumsCodec{rust: "PreeditStyle", names: []string{"raw", "pinyin", "empty"}}

func (s PreeditStyle) String() string { return enumsPreeditStyleCodec.name(uint8(s)) }

func ParsePreeditStyle(s string) (PreeditStyle, bool) {
	v, ok := enumsPreeditStyleCodec.parse(s)
	return PreeditStyle(v), ok
}

func (s PreeditStyle) MarshalText() ([]byte, error) {
	return enumsPreeditStyleCodec.marshalText(uint8(s))
}

func (s *PreeditStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsPreeditStyleCodec, data, s)
}
