package candidatepreview

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// Samples are the fixed display candidates of the preview, from MSIME-Windows' settings candidate partials, with the helper code each shows; they are no user input and no candidates of the engine.
var Samples = [][2]string{
	{"你们", "rR"}, {"你", "rX"}, {"尼", "uV"}, {"妮", "nV"}, {"泥", "dV"},
	{"逆", "zQ"}, {"拟", "fR"}, {"腻", "oD"}, {"拧", "nG"},
}

// SamplePreedit is the spelling the preview's preedit row shows.
const SamplePreedit = "ni'mf"

// Window is the candidate window style the preferences set, already bounded.
type Window struct {
	// FontFamily is a CSS family list, "" for the system font.
	FontFamily      string
	FontSize        float32
	PreeditFontSize float32
	// ScalePercent zooms the font and the geometry together (50-200); OpacityPercent fades the card's fill, border and skin background (50-100).
	ScalePercent   float32
	OpacityPercent float32
	// The overrides below are nil while the card follows the skin and the host.
	CornerRadius *float32
	PaddingX     *float32
	PaddingY     *float32
	ItemPaddingX *float32
	ItemPaddingY *float32
	ItemRadius   *float32
	ItemSpacing  *float32
}

// Look is what one preview draws.
type Look struct {
	Colors     Colors
	Horizontal bool
	// Count is how many sample candidates show, 1-9.
	Count    int
	Preedit  bool
	Helpcode bool
	// Brand draws the msime mark at the start of the first row.
	Brand  bool
	Window Window
	// Art is the drawn skin package's images and geometry, nil for none.
	Art *Art
}

// Preview draws a sample candidate window. It is a picture: assistive technology reads its label, not the samples.
type Preview struct {
	Look   func() Look
	Label  string
	TestID string
}

// Render implements core.Node.
func (p Preview) Render(*core.Scope) core.Node {
	return core.View{TestID: p.TestID, Label: p.Label, Role: core.RoleImage, Accessible: true,
		Style:    core.Style{AlignItems: core.AlignStart},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node { return window(p.Look(), p.TestID) })}}
}

func sub(id, part string) string {
	if id == "" {
		return ""
	}
	return id + "-" + part
}

func or(v *float32, def float32) float32 {
	if v != nil {
		return *v
	}
	return def
}

// window lays out one candidate window for l.
func window(l Look, id string) core.Node {
	w := l.Window
	k := w.ScalePercent / 100
	if k <= 0 {
		k = 1
	}
	opacity := w.OpacityPercent / 100
	if opacity <= 0 || opacity > 1 {
		opacity = 1
	}
	c := l.Colors
	art := l.Art
	radius := float32(6)
	if art != nil && art.CornerRadius != nil {
		radius = *art.CornerRadius
	}
	radius = or(w.CornerRadius, radius)
	padX, padY := or(w.PaddingX, 4), or(w.PaddingY, 4)
	if art != nil && art.ContentInsets != nil {
		padX, padY = art.ContentInsets.Left, art.ContentInsets.Top
	}
	font := core.Points(w.FontSize * k)
	preeditFont := core.Points(w.PreeditFontSize * k)

	card := core.Style{
		Background:   c.Surface.Faded(opacity),
		BorderWidth:  1,
		BorderColor:  c.Border.Faded(opacity),
		CornerRadius: core.Points(radius * k),
		Padding:      core.Symmetric(core.Points(padY*k), core.Points(padX*k)),
		Overflow:     core.Hidden,
		Gap:          core.Points(4 * k),
		FontFamily:   w.FontFamily,
		Color:        c.Text,
	}
	if art != nil && art.MinWidth > 0 {
		card.MinWidth = core.Pt(core.Points(art.MinWidth * k))
	}
	var layers []core.Node
	if art != nil {
		for _, o := range art.Ornaments {
			if !o.Above {
				layers = append(layers, ornament(o, k))
			}
		}
		if art.Panel != nil {
			// The panel stands in for the card's fill and border, and the package's background is not layered over it.
			card.Background, card.BorderWidth = 0, 0
			panel := *art.Panel
			layers = append(layers, core.Canvas{TestID: sub(id, "panel"), Style: fill(),
				Draw: func(d *core.Drawing, size core.Size) { drawNineSlice(d, panel, size) }})
		} else if art.Background != nil {
			layers = append(layers, core.Image{Source: *art.Background, ResizeMode: resize(art.BackgroundFit), TestID: sub(id, "background"),
				Style: fill().Merge(core.Style{Opacity: core.Alpha(art.BackgroundOpacity * opacity)})})
		}
	}
	var rows []core.Node
	if l.Preedit {
		row := []core.Node{}
		if l.Brand {
			row = append(row, brand(c, preeditFont))
		}
		row = append(row,
			core.Text{Content: SamplePreedit, TestID: sub(id, "preedit"), Style: core.Style{FontSize: preeditFont, Color: c.Text}},
			core.View{Style: core.Style{Width: core.Pt(core.Points(1.5 * k)), Height: core.Pt(preeditFont), Background: c.Accent}})
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: core.Points(4 * k)}, Children: row})
	} else if l.Brand {
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{brand(c, preeditFont)}})
	}
	count := min(max(l.Count, 1), len(Samples))
	itemPadX, itemPadY := or(w.ItemPaddingX, 8)*k, or(w.ItemPaddingY, 4)*k
	itemRadius := or(w.ItemRadius, min(radius, 6)) * k
	spacing := or(w.ItemSpacing, 0) * k
	items := make([]core.Node, 0, count)
	for i := range count {
		items = append(items, item(l, i, font, itemPadX, itemPadY, itemRadius, id))
	}
	list := core.Style{Gap: core.Points(spacing)}
	if l.Horizontal {
		list.Direction = core.Row
		list.Wrap = core.Wrap
	}
	rows = append(rows, core.View{TestID: sub(id, "candidates"), Style: list, Children: items})
	children := append(layers, rows...)
	if art != nil {
		for _, o := range art.Ornaments {
			if o.Above {
				children = append(children, ornament(o, k))
			}
		}
	}
	cardNode := core.View{TestID: sub(id, "card"), Style: card, Children: children}

	outer := core.Style{AlignItems: core.AlignStart}
	var frame []core.Node
	if art != nil && art.OuterInsets != nil {
		o := art.OuterInsets
		outer.Padding = core.Edges{Top: core.Points(o.Top * k), Right: core.Points(o.Right * k), Bottom: core.Points(o.Bottom * k), Left: core.Points(o.Left * k)}
	}
	if art != nil && art.Decoration != nil && art.DecorationTop > 0 && art.DecorationWidth > 0 {
		band := core.Points(art.DecorationTop * k)
		outer.Padding.Top += band
		deco := core.Style{Position: core.Absolute, Top: core.Pt(0), Width: core.Pt(core.Points(art.DecorationWidth * k)), Height: core.Pt(band)}
		switch art.DecorationAlign {
		case "left":
			deco.Left = core.Pt(0)
		case "center":
			deco.Left = core.Pct(50)
			deco.Transform.TranslateX = -core.Points(art.DecorationWidth * k / 2)
		default:
			deco.Right = core.Pt(0)
		}
		frame = append(frame, core.Image{Source: *art.Decoration, ResizeMode: core.Contain, Style: deco, TestID: sub(id, "decoration")})
	}
	frame = append(frame, cardNode)
	return core.View{Style: outer, Children: frame}
}

func fill() core.Style {
	return core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
}

func resize(fit string) core.ResizeMode {
	switch fit {
	case "contain":
		return core.Contain
	case "stretch":
		return core.Stretch
	}
	return core.Cover
}

// brand is the msime mark the first row starts with.
func brand(c Colors, size core.Points) core.Node {
	return core.Icon{SVG: lucide.TreePine(), Style: core.Style{FontSize: size, Color: c.Accent}}
}

// item is sample candidate i; the first is the selected one.
func item(l Look, i int, font core.Points, padX, padY, radius float32, id string) core.Node {
	c := l.Colors
	selected := i == 0
	text, number, secondary := c.Text, c.Number, c.Secondary
	style := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: font / 4,
		Padding: core.Symmetric(core.Points(padY), core.Points(padX)), CornerRadius: core.Points(radius)}
	var parts []core.Node
	if selected {
		style.Background = c.Selected
		text, number = c.SelectedText, c.SelectedNumber
		if c.SelectedBar {
			parts = append(parts, core.View{TestID: sub(id, "selected-bar"),
				Style: core.Style{Width: core.Pt(3), Height: core.Pt(font * 0.9), CornerRadius: 1.5, Background: c.Accent}})
		}
	}
	sample := Samples[i]
	parts = append(parts,
		core.Text{Content: strconv.Itoa(i + 1), Style: core.Style{FontSize: font * 0.8, Color: number}},
		core.Text{Content: sample[0], Style: core.Style{FontSize: font, Color: text}})
	if l.Helpcode {
		parts = append(parts, core.Text{Content: "(" + sample[1] + ")", Style: core.Style{FontSize: font * 0.75, Color: secondary}})
	}
	tid := ""
	if selected {
		tid = sub(id, "selected")
	}
	return core.View{TestID: tid, Style: style, Children: parts}
}

// ornament places a canvas package's free decoration on the card by its anchor, then moves it by its offset (canvasDecorationStyle).
func ornament(o Ornament, k float32) core.Node {
	w, h := core.Points(o.Width*k), core.Points(o.Height*k)
	s := core.Style{Position: core.Absolute, Width: core.Pt(w), Height: core.Pt(h)}
	dx, dy := core.Points(o.OffsetX*k), core.Points(o.OffsetY*k)
	switch {
	case strings.Contains(o.Anchor, "left"):
		s.Left = core.Pt(dx)
	case strings.Contains(o.Anchor, "right"):
		s.Right = core.Pt(-dx)
	default:
		s.Left = core.Pct(50)
		s.Transform.TranslateX = dx - w/2
	}
	switch {
	case strings.Contains(o.Anchor, "top"):
		s.Top = core.Pt(dy)
	case strings.Contains(o.Anchor, "bottom"):
		s.Bottom = core.Pt(-dy)
	default:
		s.Top = core.Pct(50)
		s.Transform.TranslateY = dy - h/2
	}
	return core.Image{Source: o.Image, ResizeMode: core.Contain, Style: s}
}

// FontList writes families as a CSS font-family list, each quoted.
func FontList(families ...string) string {
	var out []string
	seen := map[string]bool{}
	for _, f := range families {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, strconv.Quote(f))
	}
	return strings.Join(out, ", ")
}
