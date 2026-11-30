// Package theme is the Go port of crates/client-core/src/theme.rs: the global theme ids, the five built-in palettes and the small functions that derive a readable text colour from a colour. The preferences port uses GlobalTheme for global_theme and the custom theme's base and IsSelectableID for its validation; the skin theme port builds the picker catalog and resolves colours from these types.
package theme

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

// GlobalTheme is the global theme id stored in Preferences::global_theme. The picker lists them in declaration order. The zero value is System, the Rust #[default].
type GlobalTheme uint8

const (
	// System follows the system: no palette, drawn by the host's current light or dark appearance. Desktop hosts draw their platform tokens; touch keyboards (Android, iOS, Harmony) take the app theme's current season, so the keyboard matches the app.
	System GlobalTheme = iota
	// Native has no palette either and draws only the host's own system keyboard tokens, without seasons. Only the hosts Platforms lists offer it; other hosts draw it as System.
	Native
	Shuishan
	Light
	Paper
	Night
	Ink
	// Custom is the user's own theme, assembled from Preferences::custom_theme.
	Custom
)

// All is every theme in picker order, GlobalTheme::ALL.
var All = [8]GlobalTheme{System, Native, Shuishan, Light, Paper, Night, Ink, Custom}

// ID is the serde snake_case name. It is empty for a value outside All.
func (t GlobalTheme) ID() string {
	switch t {
	case System:
		return "system"
	case Native:
		return "native"
	case Shuishan:
		return "shuishan"
	case Light:
		return "light"
	case Paper:
		return "paper"
	case Night:
		return "night"
	case Ink:
		return "ink"
	case Custom:
		return "custom"
	}
	return ""
}

// String is ID.
func (t GlobalTheme) String() string { return t.ID() }

// FromID returns the theme with exactly this id; ok is false for anything else. It is for string boundaries (a synced value, an App Group key, a manifest base) that must refuse a bad id. There is deliberately no lenient form: a retired or misspelt id is an error at every boundary.
func FromID(id string) (theme GlobalTheme, ok bool) {
	for _, theme := range All {
		if theme.ID() == id {
			return theme, true
		}
	}
	return 0, false
}

// IsBase reports whether a custom theme or a skin package may be based on this theme: System or a built-in theme. Custom cannot, and neither can Native, which only some hosts offer while a custom theme's base and a skin manifest's base must be drawable on every host.
func (t GlobalTheme) IsBase() bool {
	return t != Custom && t != Native
}

// Platforms returns the hosts that offer this theme, or nil when every host does (Rust None). Other hosts' pickers do not list it and draw it as System. The slice is new on every call.
func (t GlobalTheme) Platforms() []hostplatform.Platform {
	if t == Native {
		return []hostplatform.Platform{hostplatform.IOS}
	}
	return nil
}

// IsOfferedOn reports whether the picker of platform lists this theme.
func (t GlobalTheme) IsOfferedOn(platform hostplatform.Platform) bool {
	platforms := t.Platforms()
	return platforms == nil || slices.Contains(platforms, platform)
}

// Title is the picker title, in the product's language. It is empty for a value outside All.
func (t GlobalTheme) Title() string {
	switch t {
	case System:
		return "跟随系统"
	case Native:
		return "原生"
	case Shuishan:
		return "水杉"
	case Light:
		return "浅色"
	case Paper:
		return "纸白"
	case Night:
		return "夜青"
	case Ink:
		return "墨"
	case Custom:
		return "自定义"
	}
	return ""
}

// Builtin returns the built-in palette of the five themes that have one; ok is false for the others.
func (t GlobalTheme) Builtin() (theme BuiltinTheme, ok bool) {
	for _, theme := range builtinThemes {
		if theme.ID == t {
			return theme, true
		}
	}
	return BuiltinTheme{}, false
}

// MarshalText writes the serde name; a value outside All is an error, since Rust cannot hold one.
func (t GlobalTheme) MarshalText() ([]byte, error) {
	id := t.ID()
	if id == "" {
		return nil, fmt.Errorf("theme: invalid global theme %d", uint8(t))
	}
	return []byte(id), nil
}

// UnmarshalText reads exactly a serde name and fails with serde's unknown variant message otherwise.
func (t *GlobalTheme) UnmarshalText(data []byte) error {
	theme, ok := FromID(string(data))
	if !ok {
		names := make([]string, len(All))
		for i, theme := range All {
			names[i] = theme.ID()
		}
		return unknownVariant(string(data), names)
	}
	*t = theme
	return nil
}

// UnmarshalJSON reads a JSON string as UnmarshalText does. It exists because the json package hands a text unmarshaler nothing for null and leaves the zero value, while serde rejects null for a unit enum; this method sees null and refuses it.
func (t *GlobalTheme) UnmarshalJSON(data []byte) error {
	var id string
	if err := sjson.Unmarshal(data, &id); err != nil {
		return err
	}
	return t.UnmarshalText([]byte(id))
}

// Appearance is whether a palette is drawn on a light or a dark surface, ThemeAppearance. Hosts use it for chrome they cannot colour directly (the iOS keyboard appearance, scrollbars, system menus). The zero value is no appearance and is not valid.
type Appearance uint8

const (
	AppearanceLight Appearance = iota + 1
	AppearanceDark
)

// ID is the serde snake_case name. It is empty for the zero value.
func (a Appearance) ID() string {
	switch a {
	case AppearanceLight:
		return "light"
	case AppearanceDark:
		return "dark"
	}
	return ""
}

// String is ID.
func (a Appearance) String() string { return a.ID() }

// MarshalText writes the serde name; the zero value is an error.
func (a Appearance) MarshalText() ([]byte, error) {
	id := a.ID()
	if id == "" {
		return nil, fmt.Errorf("theme: invalid appearance %d", uint8(a))
	}
	return []byte(id), nil
}

// UnmarshalText reads exactly a serde name and fails with serde's unknown variant message otherwise.
func (a *Appearance) UnmarshalText(data []byte) error {
	switch string(data) {
	case "light":
		*a = AppearanceLight
	case "dark":
		*a = AppearanceDark
	default:
		return unknownVariant(string(data), []string{"light", "dark"})
	}
	return nil
}

// UnmarshalJSON reads a JSON string as UnmarshalText does and refuses null, as GlobalTheme.UnmarshalJSON does.
func (a *Appearance) UnmarshalJSON(data []byte) error {
	var id string
	if err := sjson.Unmarshal(data, &id); err != nil {
		return err
	}
	return a.UnmarshalText([]byte(id))
}

// unknownVariant is serde's error for a unit enum read from a string it does not name.
func unknownVariant(value string, names []string) error {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = "`" + name + "`"
	}
	return fmt.Errorf("unknown variant `%s`, expected one of %s", value, strings.Join(quoted, ", "))
}

// BuiltinTheme is one built-in theme, exactly as the design's THEMES table lists it (dc.html L1484-1491).
type BuiltinTheme struct {
	ID         GlobalTheme
	Appearance Appearance
	// Background is bg: the theme card and settings preview background.
	Background string
	// Panel is panel: the candidate window, toolbar and menu surface.
	Panel  string
	Accent string
	// Text is text: candidate and menu text.
	Text string
	// KeyboardBackground is kb.bg.
	KeyboardBackground string
	// KeyboardKey is kb.key.
	KeyboardKey string
	// KeyboardFunctionKey is kb.spec: function keys (shift, delete, symbols, space row modifiers).
	KeyboardFunctionKey string
	// KeyboardText is kb.fg.
	KeyboardText string
	// KeyboardSecondary is kb.sub: key hints, candidate numbers and secondary candidate text.
	KeyboardSecondary string
}

// builtinThemes is BUILTIN_THEMES: the five built-in palettes, in picker order. It is unexported so no caller can change it; BuiltinThemes returns a copy.
var builtinThemes = [5]BuiltinTheme{
	{
		ID:                  Shuishan,
		Appearance:          AppearanceDark,
		Background:          "#1E1F1C",
		Panel:               "#2A2B27",
		Accent:              "#7FE08E",
		Text:                "#FFFFFF",
		KeyboardBackground:  "#1E1F1C",
		KeyboardKey:         "#2F302C",
		KeyboardFunctionKey: "#23241F",
		KeyboardText:        "#FFFFFF",
		KeyboardSecondary:   "#9FB5A3",
	},
	{
		ID:                  Light,
		Appearance:          AppearanceLight,
		Background:          "#E9E9E9",
		Panel:               "#FFFFFF",
		Accent:              "#005FB8",
		Text:                "#1A1A1A",
		KeyboardBackground:  "#E4E6EA",
		KeyboardKey:         "#FFFFFF",
		KeyboardFunctionKey: "#C8CCD3",
		KeyboardText:        "#1A1A1A",
		KeyboardSecondary:   "#6A6F76",
	},
	{
		ID:                  Paper,
		Appearance:          AppearanceLight,
		Background:          "#E8E4DA",
		Panel:               "#F7F5F0",
		Accent:              "#2C7A4B",
		Text:                "#1A1E1B",
		KeyboardBackground:  "#E6E1D5",
		KeyboardKey:         "#FBF9F4",
		KeyboardFunctionKey: "#D3CCBC",
		KeyboardText:        "#1A1E1B",
		KeyboardSecondary:   "#6E6A5E",
	},
	{
		ID:                  Night,
		Appearance:          AppearanceDark,
		Background:          "#0F1B22",
		Panel:               "#16262F",
		Accent:              "#4FD1C5",
		Text:                "#E6F1F4",
		KeyboardBackground:  "#0F1B22",
		KeyboardKey:         "#1D3340",
		KeyboardFunctionKey: "#15252E",
		KeyboardText:        "#E6F1F4",
		KeyboardSecondary:   "#86A6B0",
	},
	{
		ID:                  Ink,
		Appearance:          AppearanceDark,
		Background:          "#0B0B0B",
		Panel:               "#1A1A1A",
		Accent:              "#FFFFFF",
		Text:                "#9A9A9A",
		KeyboardBackground:  "#111111",
		KeyboardKey:         "#2A2A2A",
		KeyboardFunctionKey: "#1C1C1C",
		KeyboardText:        "#F2F2F2",
		KeyboardSecondary:   "#9A9A9A",
	},
}

// BuiltinThemes returns BUILTIN_THEMES, the five built-in palettes in picker order, as a copy.
func BuiltinThemes() [5]BuiltinTheme { return builtinThemes }

const (
	// BuiltinCandidateBorder is the candidate window border every built-in theme draws: the design's rgba(0,0,0,.12).
	BuiltinCandidateBorder = "#0000001F"
	// SelectedAlpha is appended to the accent for the selected candidate row: the design's accent + '24' (about 14%).
	SelectedAlpha = "24"
	// HoverAlpha is appended to the text colour for a hovered candidate row. The design draws no hover state; 6% of the text colour keeps hover visibly weaker than selection on both light and dark panels.
	HoverAlpha = "0F"
	// CustomKeyboardSecondaryAlpha is appended to a custom keyboard's key text for its secondary text (key hints). The keyboard editor has no secondary colour; 60% matches how far kb.sub sits from kb.fg in the built-in themes.
	CustomKeyboardSecondaryAlpha = "99"
	// PickedNumberAlpha is appended to a custom text picker colour for the index numbers (and so the secondary text) when the number picker is unset: an explicit text colour also sets the numbers, about 62% opaque, as every host drew it before the global theme.
	PickedNumberAlpha = "9D"
)

// CandidateThemePalette is the colours of the candidate window, and by derivation of the floating toolbar and the menus (surface = Surface, item text = Text, hovered item = Hover, checked or highlighted item = Selected fill with SelectedText, separators and outline = Border).
//
// A nil slot is the host's native token for that slot. ShowSelectedBar is nil unless an external package says otherwise, leaving the selection indicator to the platform. The zero value is the Rust Default. Every member is written, nil as null, and unknown members are rejected (deny_unknown_fields).
type CandidateThemePalette struct {
	_       sjson.DenyUnknownFields
	Surface *string `json:"surface"`
	Border  *string `json:"border"`
	// Text is the candidate text.
	Text *string `json:"text"`
	// Number is the candidate index labels.
	Number *string `json:"number"`
	// Secondary is the secondary candidate text: comments, translations, pinyin hints.
	Secondary *string `json:"secondary"`
	Accent    *string `json:"accent"`
	// Selected is the selected row fill.
	Selected *string `json:"selected"`
	// SelectedText is the text of the selected candidate.
	SelectedText *string `json:"selected_text"`
	// SelectedNumber is the index label of the selected candidate.
	SelectedNumber *string `json:"selected_number"`
	// Hover is the hovered row fill.
	Hover           *string `json:"hover"`
	ShowSelectedBar *bool   `json:"show_selected_bar"`
}

// KeyboardThemePalette is the colours of a touch keyboard, and on touch hosts of the candidate strip above it (strip background = Background, candidates = Text, hints = Secondary, the selected candidate = Accent text with no fill, as the design draws it: dc.html mobCands mFg).
//
// The return key while composing is not a theme colour: the design fills it with the platform accent and white text in every theme (dc.html L2211), so hosts keep their own token there. Unknown members are rejected (deny_unknown_fields); like every sjson struct, a missing member leaves the field as it was, so a caller that reads one validates that every colour is set.
type KeyboardThemePalette struct {
	_           sjson.DenyUnknownFields
	Background  string `json:"background"`
	Key         string `json:"key"`
	FunctionKey string `json:"function_key"`
	Text        string `json:"text"`
	Secondary   string `json:"secondary"`
	// Accent is the selected candidate in the strip (text, no fill), and the accent marks a host draws on its keys (hints, toggled keys, focus).
	Accent string `json:"accent"`
	// OnAccent is text readable on an Accent fill, for hosts that fill a key or chip with the accent: black or white by the accent's luminance.
	OnAccent string `json:"on_accent"`
}

// Preview is the theme card preview, ThemePreview: the design's bg, panel, accent and text.
type Preview struct {
	Background string `json:"background"`
	Panel      string `json:"panel"`
	Accent     string `json:"accent"`
	Text       string `json:"text"`
}

// CatalogEntry is one entry of the skin theme catalog, ThemeCatalogEntry. It is written, never read.
type CatalogEntry struct {
	ID    GlobalTheme
	Title string
	// Platforms is the hosts that offer this theme (see GlobalTheme.Platforms), nil when every host does.
	Platforms []hostplatform.Platform
	// Appearance is nil for system, native and custom, whose appearance depends on the platform or on what the user assembled.
	Appearance *Appearance
	Preview    *Preview
	Candidate  *CandidateThemePalette
	Keyboard   *KeyboardThemePalette
}

// CatalogFor 构造指定宿主可用的主题目录。主题顺序、标题、平台限制和内置调色板来自共享主题表。
func CatalogFor(platform hostplatform.Platform) []CatalogEntry {
	entries := make([]CatalogEntry, 0, len(All))
	for _, id := range All {
		if !id.IsOfferedOn(platform) {
			continue
		}
		entry := CatalogEntry{ID: id, Title: id.Title(), Platforms: id.Platforms()}
		if builtin, ok := id.Builtin(); ok {
			appearance := builtin.Appearance
			preview := builtin.Preview()
			candidate := builtin.Candidate()
			keyboard := builtin.Keyboard()
			entry.Appearance = &appearance
			entry.Preview = &preview
			entry.Candidate = &candidate
			entry.Keyboard = &keyboard
		}
		entries = append(entries, entry)
	}
	return entries
}

// catalogEntryJSON is CatalogEntry in the member order and spelling of the Rust Serialize derive. Platforms are written by their kebab-case serde names because hostplatform.Platform has no JSON form of its own.
type catalogEntryJSON struct {
	ID         GlobalTheme            `json:"id"`
	Title      string                 `json:"title"`
	Platforms  *[]string              `json:"platforms"`
	Appearance *Appearance            `json:"appearance"`
	Preview    *Preview               `json:"preview"`
	Candidate  *CandidateThemePalette `json:"candidate"`
	Keyboard   *KeyboardThemePalette  `json:"keyboard"`
}

// MarshalJSON writes the entry as serde_json writes ThemeCatalogEntry.
func (e CatalogEntry) MarshalJSON() ([]byte, error) {
	out := catalogEntryJSON{
		ID:         e.ID,
		Title:      e.Title,
		Appearance: e.Appearance,
		Preview:    e.Preview,
		Candidate:  e.Candidate,
		Keyboard:   e.Keyboard,
	}
	if e.Platforms != nil {
		names := make([]string, len(e.Platforms))
		for i, platform := range e.Platforms {
			names[i] = platform.AsStr()
			if names[i] == "" {
				return nil, fmt.Errorf("theme: invalid platform %d", uint8(platform))
			}
		}
		out.Platforms = &names
	}
	return sjson.Marshal(out)
}

// Preview is the theme card preview of this palette.
func (b BuiltinTheme) Preview() Preview {
	return Preview{Background: b.Background, Panel: b.Panel, Accent: b.Accent, Text: b.Text}
}

// Candidate is the design's non-system candidate override: candBg = panel, candBorder = rgba(0,0,0,.12), candSelBg = accent + '24', candSelFg = accent, secondary text in kb.sub.
func (b BuiltinTheme) Candidate() CandidateThemePalette {
	return CandidateThemePalette{
		Surface:        new(b.Panel),
		Border:         new(BuiltinCandidateBorder),
		Text:           new(b.Text),
		Number:         new(b.KeyboardSecondary),
		Secondary:      new(b.KeyboardSecondary),
		Accent:         new(b.Accent),
		Selected:       new(b.Accent + SelectedAlpha),
		SelectedText:   new(b.Accent),
		SelectedNumber: new(b.KeyboardSecondary),
		Hover:          new(b.Text + HoverAlpha),
	}
}

// Keyboard is the touch keyboard palette of this theme. It panics when Accent does not start with #RRGGBB, as the Rust expect does; the built-in table always does.
func (b BuiltinTheme) Keyboard() KeyboardThemePalette {
	if len(b.Accent) < 7 || b.Accent[0] != '#' {
		panic("built-in theme colours are #RRGGBB")
	}
	accent, err := strconv.ParseUint(b.Accent[1:7], 16, 32)
	if err != nil {
		panic("built-in theme colours are #RRGGBB")
	}
	return KeyboardThemePalette{
		Background:  b.KeyboardBackground,
		Key:         b.KeyboardKey,
		FunctionKey: b.KeyboardFunctionKey,
		Text:        b.KeyboardText,
		Secondary:   b.KeyboardSecondary,
		Accent:      b.Accent,
		OnAccent:    RGB(ReadableText(uint32(accent))),
	}
}

// RGB writes the low 24 bits of color as #RRGGBB, uppercase.
func RGB(color uint32) string {
	return fmt.Sprintf("#%06X", color&0xFFFFFF)
}

// Luminance is the relative luminance of the sRGB colour rgb (0xRRGGBB), by the WCAG formula.
func Luminance(rgb uint32) float64 {
	channel := func(shift uint32) float64 {
		value := float64((rgb>>shift)&0xFF) / 255.0
		if value <= 0.04045 {
			return value / 12.92
		}
		return math.Pow((value+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0)
}

// ReadableText is the text colour readable on background (0xRRGGBB): black (0) or white (0xFFFFFF) by its luminance.
func ReadableText(background uint32) uint32 {
	if Luminance(background) > 0.179 {
		return 0
	}
	return 0xFFFFFF
}

// IsSelectableID is the rule a skin choice saved in the preferences (custom_theme.candidate_skin) must meet: the shape of a folder name, and not a global theme id. It is wider than the skin catalog's is_external_id: names that msime-windows' built-in looks or default took could once be skin folders, and old settings or settings synced from another device may still name them; they remain valid values whose package the catalog will not have, and the custom theme draws its base. Validating with is_external_id would reject the whole preferences document. The later global theme id native is accepted for the same reason: before it was added, native was a valid skin folder name.
func IsSelectableID(id string) bool {
	if !text.SafeID(id) {
		return false
	}
	theme, ok := FromID(id)
	return !ok || theme == Native
}
