package keyboardpreview

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/rust"
)

// Palette is how a keyboard is painted: its board, character keys, function keys and their ink, the accent of highlights and of the return key, and the keys' corner radius and border in canvas units.
type Palette struct {
	Background, Key, Text, Accent, Action, ActionText, OnAccent core.Color
	// Radius is the keys' corner radius and Border their outline width, in canvas units.
	Radius, Border float64
	// BorderColor is the outline's color while Border is not 0.
	BorderColor core.Color
	// KeyOpacity is the character keys' opacity, 1 when opaque.
	KeyOpacity float64
}

// Theme ids the catalog always has, as client-core's theme catalog names them.
const (
	ThemeSystem = "system"
	ThemeNative = "native"
	ThemeCustom = "custom"
)

// ThemeKeyboard is one global theme's keyboard colours in theme_catalog, #RRGGBB.
type ThemeKeyboard struct {
	Background  string `json:"background"`
	Key         string `json:"key"`
	Text        string `json:"text"`
	Accent      string `json:"accent"`
	FunctionKey string `json:"function_key"`
	OnAccent    string `json:"on_accent"`
}

// Theme is one entry of theme_catalog as far as keyboards care: its id, the platforms that offer it (all when empty) and its keyboard palette, nil for system, native and custom.
type Theme struct {
	ID        string         `json:"id"`
	Platforms []string       `json:"platforms"`
	Keyboard  *ThemeKeyboard `json:"keyboard"`
}

// Themes is theme_catalog's list of global themes.
type Themes []Theme

// UnmarshalJSON reads both shapes the catalog comes in: the bare list, and the {themes, default} object the export answers with.
func (t *Themes) UnmarshalJSON(b []byte) error {
	var list []Theme
	if err := json.Unmarshal(b, &list); err == nil {
		*t = list
		return nil
	}
	var obj struct {
		Themes []Theme `json:"themes"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	*t = obj.Themes
	return nil
}

// LoadThemes calls theme_catalog. It blocks: call it off the graph goroutine.
func LoadThemes(ctx context.Context, c *rust.Client) (Themes, error) {
	var t Themes
	if err := c.Call(ctx, "theme_catalog", nil, &t); err != nil {
		return nil, err
	}
	if len(t) == 0 {
		return nil, errors.New("keyboardpreview: theme_catalog listed no theme")
	}
	return t, nil
}

// offered reports whether platform offers theme id, as offeredGlobalTheme decides: an id the catalog does not list, or lists for other platforms only, is not offered.
func (t Themes) offered(id, platform string) bool {
	for _, e := range t {
		if e.ID == id {
			return len(e.Platforms) == 0 || slices.Contains(e.Platforms, platform)
		}
	}
	return false
}

func (t Themes) entry(id string) (Theme, bool) {
	for _, e := range t {
		if e.ID == id {
			return e, true
		}
	}
	return Theme{}, false
}

// systemPalettes are the platform keyboard the page cannot read, drawn as the design's iOS system keyboard tokens (keyboard-skin-look.ts systemKeyboard).
var systemPalettes = map[bool]Palette{
	false: {Background: core.RGB(0xD1D4DB), Key: core.RGB(0xFFFFFF), Text: core.RGB(0x000000), Accent: core.RGB(0x2C7A4B),
		Action: core.RGB(0xABB0BB), ActionText: core.RGB(0x000000), OnAccent: core.RGB(0xFFFFFF), Radius: 8, KeyOpacity: 1},
	true: {Background: core.RGB(0x2B2B2D), Key: core.RGB(0x6B6B6E), Text: core.RGB(0xFFFFFF), Accent: core.RGB(0x5FBF84),
		Action: core.RGB(0x464648), ActionText: core.RGB(0xFFFFFF), OnAccent: core.RGB(0x000000), Radius: 8, KeyOpacity: 1},
}

// nativePalettes are iOS's 原生 theme, the SystemKeyboardTokens values (keyboard-skin-look.ts nativeKeyboard).
var nativePalettes = map[bool]Palette{
	false: {Background: core.RGB(0xE2E3E8), Key: core.RGB(0xFFFFFF), Text: core.RGB(0x000000), Accent: core.RGB(0x32664B),
		Action: core.RGB(0x32664B), ActionText: core.RGB(0xFFFFFF), OnAccent: core.RGB(0xFFFFFF), Radius: 6, KeyOpacity: 1},
	true: {Background: core.RGB(0x222223), Key: core.RGB(0x464646), Text: core.RGB(0xFFFFFF), Accent: core.RGB(0x8AC4A2),
		Action: core.RGB(0x8AC4A2), ActionText: core.RGB(0x000000), OnAccent: core.RGB(0x000000), Radius: 6, KeyOpacity: 1},
}

// KeyboardThemeID is the theme whose keyboard is drawn (keyboardThemeId): the selected one, or for a custom theme without a keyboard design its base. A theme platform does not offer draws as system, as the host draws it.
func (t Themes) KeyboardThemeID(globalTheme string, custom map[string]any, platform string) string {
	id := globalTheme
	if id == "" || !t.offered(id, platform) {
		id = ThemeSystem
	}
	if id == ThemeCustom {
		if _, ok := custom["keyboard"].(map[string]any); !ok {
			base, _ := custom["base"].(string)
			if base == "" || base == ThemeCustom || base == ThemeNative || !t.offered(base, platform) {
				base = ThemeSystem
			}
			return base
		}
	}
	return id
}

// Palette resolves how the keyboard of globalTheme draws in dark or light (resolveKeyboardSkinLook): the custom theme's keyboard design, a built-in theme's catalog palette, native's tokens, and the system keyboard for system and any id without a palette.
func (t Themes) Palette(globalTheme string, custom map[string]any, platform string, dark bool) Palette {
	id := t.KeyboardThemeID(globalTheme, custom, platform)
	if id == ThemeCustom {
		if design, ok := custom["keyboard"].(map[string]any); ok {
			return designPalette(design, systemPalettes[dark])
		}
	}
	if id == ThemeNative {
		return nativePalettes[dark]
	}
	if e, ok := t.entry(id); ok && e.Keyboard != nil {
		if p, ok := catalogPalette(*e.Keyboard); ok {
			return p
		}
	}
	return systemPalettes[dark]
}

// catalogPalette paints a built-in theme: its function keys carry function_key and the theme's text; the return key carries the accent and on_accent.
func catalogPalette(k ThemeKeyboard) (Palette, bool) {
	bg, ok1 := parseHex(k.Background)
	key, ok2 := parseHex(k.Key)
	text, ok3 := parseHex(k.Text)
	accent, ok4 := parseHex(k.Accent)
	action, ok5 := parseHex(k.FunctionKey)
	if !(ok1 && ok2 && ok3 && ok4 && ok5) {
		return Palette{}, false
	}
	onAccent, ok := parseHex(k.OnAccent)
	if !ok {
		onAccent = readable(accent)
	}
	return Palette{Background: bg, Key: key, Text: text, Accent: accent, Action: action, ActionText: text, OnAccent: onAccent,
		Radius: 8, KeyOpacity: 1}, true
}

// designPalette paints a custom keyboard design (TouchKeyboardSkinDesign): its colours are integers 0xRRGGBB, its action keys' ink is black or white by contrast (readableSkinText). Members it lacks keep fallback's.
func designPalette(d map[string]any, fallback Palette) Palette {
	p := fallback
	color := func(name string, into *core.Color) {
		if v, ok := designNumber(d[name]); ok {
			*into = core.RGB(uint32(math.Max(0, math.Min(0xFFFFFF, math.Round(v)))))
		}
	}
	color("background", &p.Background)
	color("keyBackground", &p.Key)
	color("keyForeground", &p.Text)
	color("accent", &p.Accent)
	color("actionBackground", &p.Action)
	if v, ok := designNumber(d["actionBackground"]); ok {
		p.ActionText = readable(core.RGB(uint32(math.Max(0, math.Min(0xFFFFFF, math.Round(v))))))
	}
	p.OnAccent = readable(p.Accent)
	if v, ok := designNumber(d["cornerRadius"]); ok {
		p.Radius = math.Max(0, v)
	}
	if v, ok := designNumber(d["borderWidth"]); ok {
		p.Border = math.Max(0, v)
		p.BorderColor = p.Accent
		if c, ok := designNumber(d["customBorderColor"]); ok {
			p.BorderColor = core.RGB(uint32(math.Max(0, math.Min(0xFFFFFF, math.Round(c)))))
		}
	}
	p.KeyOpacity = 1
	if v, ok := designNumber(d["keyOpacity"]); ok {
		p.KeyOpacity = math.Max(0, math.Min(1, v))
	}
	return p
}

func designNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case int:
		return float64(n), true
	}
	return 0, false
}

// readable is black on a light colour and white on a dark one, by the relative luminance threshold readableSkinText uses.
func readable(c core.Color) core.Color {
	if luminance(c) > 0.179 {
		return core.RGB(0x000000)
	}
	return core.RGB(0xFFFFFF)
}

func luminance(c core.Color) float64 {
	r, g, b, _ := c.Components()
	channel := func(x float64) float64 {
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
}

// parseHex reads #RRGGBB or #RRGGBBAA.
func parseHex(s string) (core.Color, bool) {
	hex := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(hex) != 6 && len(hex) != 8 {
		return 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	if len(hex) == 6 {
		return core.RGB(uint32(v)), true
	}
	return core.RGBA(uint32(v>>8), float32(v&0xff)/255), true
}
