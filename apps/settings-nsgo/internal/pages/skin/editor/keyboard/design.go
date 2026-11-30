// Package keyboard holds what the touch keyboard skin pages share: the custom design (client-core's TouchKeyboardSkinDesign) with its bounds and contrast rules, the fixed catalog keyboard_skin_design answers, the named library custom_skin_library keeps, the preview that draws a design, and the photo rules, as packages/ui's keyboard/touch-keyboard-skin-design.ts, touch-skin-images.ts and screen-keyboard-preview.tsx have them.
package keyboard

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
)

// Key shapes and materials, client-core's TouchSkinKeyShape and TouchSkinKeyMaterial.
const (
	ShapeRounded = "rounded"
	ShapeCapsule = "capsule"
	ShapeTicket  = "ticket"
	ShapePebble  = "pebble"

	MaterialFlat   = "flat"
	MaterialRaised = "raised"
	MaterialGlass  = "glass"
	MaterialPaper  = "paper"
)

// Shapes and Materials are the choices in the editor's order.
var (
	Shapes    = []string{ShapeRounded, ShapeCapsule, ShapeTicket, ShapePebble}
	Materials = []string{MaterialFlat, MaterialRaised, MaterialGlass, MaterialPaper}
)

// Design is one custom touch keyboard design, the keyboard half of the custom theme (custom_theme.keyboard) and of every library and community entry. Colours are 0xRRGGBB; a nil optional member is absent, as the TypeScript design leaves it undefined.
type Design struct {
	Background         uint32   `json:"background"`
	KeyBackground      uint32   `json:"keyBackground"`
	KeyForeground      uint32   `json:"keyForeground"`
	Accent             uint32   `json:"accent"`
	ActionBackground   uint32   `json:"actionBackground"`
	CornerRadius       float64  `json:"cornerRadius"`
	BorderWidth        float64  `json:"borderWidth"`
	Shadow             float64  `json:"shadow"`
	Pattern            int      `json:"pattern"`
	Monospaced         bool     `json:"monospaced"`
	KeyShape           string   `json:"keyShape,omitempty"`
	KeyMaterial        string   `json:"keyMaterial,omitempty"`
	KeyOpacity         *float64 `json:"keyOpacity,omitempty"`
	GradientEnd        *uint32  `json:"gradientEnd,omitempty"`
	GradientHorizontal *bool    `json:"gradientHorizontal,omitempty"`
	PatternOpacity     *float64 `json:"patternOpacity,omitempty"`
	CustomBorderColor  *uint32  `json:"customBorderColor,omitempty"`
	// Photo is the base64 bytes of a bounded JPEG, PNG, GIF or WebP, as Swift's JSONEncoder writes Data.
	Photo         string   `json:"photo,omitempty"`
	PhotoShade    *float64 `json:"photoShade,omitempty"`
	PhotoPosition *float64 `json:"photoPosition,omitempty"`
}

// Default is client-core's TouchKeyboardSkinDesign::default(), what a custom theme without a design shows in the editor; the catalog's own default is the same document.
func Default() Design {
	return Design{Background: 0xE8F0EB, KeyBackground: 0xFFFFFF, KeyForeground: 0x17251D, Accent: 0x185C47,
		ActionBackground: 0x185C47, CornerRadius: 8}
}

// Float, Color and Flag make the optional members.
func Float(v float64) *float64 { return &v }
func Color(v uint32) *uint32   { return &v }
func Flag(v bool) *bool        { return &v }

// Or returns *p, def when p is nil.
func Or[T any](p *T, def T) T {
	if p == nil {
		return def
	}
	return *p
}

func clampFinite(v, lo, hi, fallback float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	return math.Min(hi, math.Max(lo, v))
}

func clampPtr(p *float64, lo, hi, fallback float64) *float64 {
	if p == nil {
		return nil
	}
	return Float(clampFinite(*p, lo, hi, fallback))
}

// Normalize bounds d to what client-core accepts (normalizeTouchKeyboardSkinDesign): colours to 24 bits, numbers into their ranges, an unknown pattern to plain.
func Normalize(d Design) Design {
	mask := func(c uint32) uint32 { return c & 0xFFFFFF }
	d.Background, d.KeyBackground, d.KeyForeground = mask(d.Background), mask(d.KeyBackground), mask(d.KeyForeground)
	d.Accent, d.ActionBackground = mask(d.Accent), mask(d.ActionBackground)
	d.CornerRadius = clampFinite(d.CornerRadius, 0, 20, 8)
	d.BorderWidth = clampFinite(d.BorderWidth, 0, 2, 0)
	d.Shadow = clampFinite(d.Shadow, 0, 0.4, 0)
	if d.Pattern < 0 || d.Pattern > 3 {
		d.Pattern = 0
	}
	d.KeyOpacity = clampPtr(d.KeyOpacity, 0.25, 1, 1)
	if d.GradientEnd != nil {
		d.GradientEnd = Color(mask(*d.GradientEnd))
	}
	d.PatternOpacity = clampPtr(d.PatternOpacity, 0, 0.5, 0.15)
	if d.CustomBorderColor != nil {
		d.CustomBorderColor = Color(mask(*d.CustomBorderColor))
	}
	d.PhotoShade = clampPtr(d.PhotoShade, 0, 0.8, 0.25)
	d.PhotoPosition = clampPtr(d.PhotoPosition, 0, 1, 0.5)
	return d
}

// Equal reports whether two designs are the same document.
func Equal(a, b Design) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// FromValue reads a design from a preferences value (custom_theme.keyboard as the store decoded it); ok is false for nil or anything that is not a design object.
func FromValue(v any) (Design, bool) {
	if v == nil {
		return Design{}, false
	}
	if _, isMap := v.(map[string]any); !isMap {
		return Design{}, false
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return Design{}, false
	}
	var d Design
	if json.Unmarshal(raw, &d) != nil {
		return Design{}, false
	}
	return d, true
}

// Value is d as a preferences value, the plain object the store saves.
func (d Design) Value() map[string]any {
	raw, _ := json.Marshal(d)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

// Hex writes a colour as #rrggbb, as skinColor does.
func Hex(c uint32) string { return fmt.Sprintf("#%06x", c&0xFFFFFF) }

// Luminance is the sRGB relative luminance of 0xRRGGBB (relativeLuminance).
func Luminance(rgb uint32) float64 {
	channel := func(shift uint) float64 {
		v := float64((rgb>>shift)&0xFF) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0)
}

// Contrast is the WCAG contrast of two opaque colours (skinContrast).
func Contrast(a, b uint32) float64 {
	x, y := Luminance(a), Luminance(b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

// ReadableText is black or white, whichever reads on background (readableSkinText).
func ReadableText(background uint32) uint32 {
	if Luminance(background) > 0.179 {
		return 0
	}
	return 0xFFFFFF
}

// Readable reports whether every text of d reaches 4.5:1 (hasReadableSkinText).
func Readable(d Design) bool {
	ok := Contrast(d.KeyForeground, d.KeyBackground) >= 4.5 && Contrast(d.Accent, d.Background) >= 4.5 &&
		Contrast(d.Accent, d.KeyBackground) >= 4.5
	if d.GradientEnd != nil {
		ok = ok && Contrast(d.Accent, *d.GradientEnd) >= 4.5
	}
	return ok
}

// Template is one design template of the catalog.
type Template struct {
	Title  string `json:"title"`
	Design Design `json:"design"`
}

// Backdrop is one background preset of the catalog: a background (a gradient when End is set) with key and text colours that read on it.
type Backdrop struct {
	Title            string  `json:"title"`
	Start            uint32  `json:"start"`
	End              *uint32 `json:"end"`
	KeyBackground    uint32  `json:"keyBackground"`
	KeyForeground    uint32  `json:"keyForeground"`
	Accent           uint32  `json:"accent"`
	ActionBackground uint32  `json:"actionBackground"`
}

// Catalog is keyboard_skin_design's fixed catalog, resources/keyboard-skin-presets.json as client-core packs it.
type Catalog struct {
	Default     Design     `json:"default"`
	Templates   []Template `json:"templates"`
	Backgrounds []Backdrop `json:"backgrounds"`
}

// LoadCatalog asks keyboard_skin_design for the catalog. It blocks: call it off the graph goroutine.
func LoadCatalog(ctx context.Context, c *rust.Client) (Catalog, error) {
	var cat Catalog
	err := c.Call(ctx, "keyboard_skin_design", map[string]string{"operation": "catalog"}, &cat)
	return cat, err
}

// Chosen reports whether d wears backdrop b as its background preset did: no photo, the same start and end and the same key colour.
func (b Backdrop) Chosen(d Design) bool {
	if d.Photo != "" || d.Background != b.Start || d.KeyBackground != b.KeyBackground {
		return false
	}
	if (d.GradientEnd == nil) != (b.End == nil) {
		return false
	}
	return d.GradientEnd == nil || *d.GradientEnd == *b.End
}

// Apply is d with backdrop b, as the editor's background presets set it: no photo, b's background as a vertical gradient when it has an end, and b's key and text colours.
func (b Backdrop) Apply(d Design) Design {
	d.Photo = ""
	d.Background, d.GradientEnd = b.Start, nil
	if b.End != nil {
		d.GradientEnd = Color(*b.End)
	}
	d.GradientHorizontal = Flag(false)
	d.KeyBackground, d.KeyForeground, d.Accent, d.ActionBackground = b.KeyBackground, b.KeyForeground, b.Accent, b.ActionBackground
	return d
}

// OptimizeContrast is d with black or white key text and the accent that reads best on both the background and the keys (optimizeContrast; client-core's OptimizeContrast is the same rule).
func OptimizeContrast(d Design) Design {
	black := math.Min(Contrast(0, d.Background), Contrast(0, d.KeyBackground))
	white := math.Min(Contrast(0xFFFFFF, d.Background), Contrast(0xFFFFFF, d.KeyBackground))
	d.KeyForeground = ReadableText(d.KeyBackground)
	if black >= white {
		d.Accent = 0
	} else {
		d.Accent = 0xFFFFFF
	}
	return d
}

// StateRoot is the state root the library, trials and community installs live under: the state directory, else the preferences directory, which the hosts share as one root.
func StateRoot(p hostenv.Paths) string {
	if p.StateDirectory != "" {
		return p.StateDirectory
	}
	return p.PreferencesDirectory
}
