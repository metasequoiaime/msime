// Package toolbarpreview draws msime's floating toolbar as the 悬浮工具栏 page and the theme cards preview it: the drag handle, a divider and the buttons the preferences show, in the theme's colours or a skin package's toolbar colours, at the toolbar size the preferences set.
package toolbarpreview

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// Item keys, the floating_toolbar members that show or hide a button of the sample. The sample has the buttons of the upstream toolbar sample: the scheme, handwriting and voice buttons are not part of it.
const (
	Language     = "english_mode"
	Fullwidth    = "fullwidth"
	Punctuation  = "punctuation"
	CharacterSet = "character_set"
	Emoji        = "emoji"
	Keyboard     = "screen_keyboard"
	Settings     = "settings"
)

// Items are the sample's buttons in order.
var Items = []string{Language, Fullwidth, Punctuation, CharacterSet, Emoji, Keyboard, Settings}

// Look is what one preview draws.
type Look struct {
	// Shown says which buttons show; nil shows every button but the screen keyboard, as the upstream sample does.
	Shown map[string]bool
	// ScalePercent zooms the toolbar (75-150) and IconSize is the glyphs' size before the zoom (16-28).
	ScalePercent float32
	IconSize     float32
	// Colors are the theme's candidate colours, which the toolbar takes; Package, when not nil, is a skin package's toolbar colours for the mode, each over the theme's.
	Colors  candidatepreview.Colors
	Package *candidatepreview.ToolbarColors
	// Radius is the package's toolbar corner radius, nil for the host's.
	Radius *float32
}

// Preview draws the sample toolbar. It is a picture: assistive technology reads its label.
type Preview struct {
	Look   func() Look
	Label  string
	TestID string
}

// Render implements core.Node.
func (p Preview) Render(*core.Scope) core.Node {
	return core.View{TestID: p.TestID, Label: p.Label, Role: core.RoleImage, Accessible: true, Style: core.Style{AlignItems: core.AlignStart},
		Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node { return bar(p.Look(), p.TestID) })}}
}

func pick(override *string, def core.Color) core.Color {
	if override != nil {
		if c, ok := candidatepreview.ParseColor(*override); ok {
			return c
		}
	}
	return def
}

func sub(id, part string) string {
	if id == "" {
		return ""
	}
	return id + "-" + part
}

func bar(l Look, id string) core.Node {
	k := l.ScalePercent / 100
	if k <= 0 {
		k = 1
	}
	icon := l.IconSize
	if icon <= 0 {
		icon = 24
	}
	c := l.Colors
	p := l.Package
	if p == nil {
		p = &candidatepreview.ToolbarColors{}
	}
	background := pick(p.Background, c.Surface)
	border := pick(p.Border, c.Border)
	handle := pick(p.Handle, c.Number)
	divider := pick(p.Divider, c.Border)
	ink := pick(p.Icon, c.Text)
	radius := float32(8)
	if l.Radius != nil {
		radius = *l.Radius
	}
	size := core.Points(icon * k)
	shown := func(key string) bool {
		if l.Shown == nil {
			return key != Keyboard
		}
		return l.Shown[key]
	}
	children := []core.Node{
		core.View{Style: core.Style{Width: core.Pt(core.Points(4 * k)), Height: core.Pt(size * 0.8), CornerRadius: core.Points(2 * k), Background: handle}},
		core.View{Style: core.Style{Width: core.Pt(1), Height: core.Pt(size), Background: divider}},
	}
	for _, key := range Items {
		if !shown(key) {
			continue
		}
		children = append(children, button(key, size, ink, sub(id, key)))
	}
	return core.View{TestID: sub(id, "bar"), Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: core.Points(6 * k),
		Padding: core.Symmetric(core.Points(4*k), core.Points(8*k)), Background: background, BorderWidth: 1, BorderColor: border,
		CornerRadius: core.Points(radius * k)}, Children: children}
}

// button is one sample button: the language and character set buttons are letters, the others icons.
func button(key string, size core.Points, ink core.Color, id string) core.Node {
	box := core.Style{Width: core.Pt(size), Height: core.Pt(size), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	var glyph core.Node
	switch key {
	case Language:
		glyph = core.Text{Content: "中", Style: core.Style{FontSize: size * 0.7, Color: ink}}
	case CharacterSet:
		glyph = core.Text{Content: "简", Style: core.Style{FontSize: size * 0.7, Color: ink}}
	default:
		svg := map[string]func() *core.SVG{
			Fullwidth:   lucide.Moon,
			Punctuation: lucide.Quote,
			Emoji:       lucide.FaceSlightlySmiling,
			Keyboard:    lucide.Keyboard,
			Settings:    lucide.Settings,
		}[key]
		glyph = core.Icon{SVG: svg(), Style: core.Style{FontSize: size * 0.8, Color: ink}}
	}
	return core.View{TestID: id, Style: box, Children: []core.Node{glyph}}
}
