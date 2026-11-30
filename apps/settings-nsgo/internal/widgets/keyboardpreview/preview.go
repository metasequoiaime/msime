package keyboardpreview

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/keyboardpreview/locales"
)

// Board is a keyboard picture: Rows laid out on Geometry and painted in Palette, at the full width it is given (up to MaxWidth) and the canvas's proportions. It reads to assistive technology as one image named Label.
type Board struct {
	Rows     func() [][]Key
	Geometry func() Geometry
	Palette  func() Palette
	// Highlights are the ids of the keys ringed in the accent, nil for none.
	Highlights func() map[string]bool
	// Title is drawn in the accent at the top left, "" for none; Close draws the desktop panel's close glyph at the top right.
	Title string
	Close bool
	// KeyRadius is the keys' corner radius in canvas units, the palette's when 0; FrameRadius is the board's.
	KeyRadius   float64
	FrameRadius float64
	// OnPan receives drags across the board, nil when it cannot be dragged.
	OnPan    func(core.PanEvent)
	Label    string
	MaxWidth core.Points
	TestID   string
}

func pct(v, of float64) core.Length { return core.Pct(float32(100 * v / of)) }

func sub(id, part string) string {
	if id == "" {
		return ""
	}
	return id + "-" + part
}

// Render implements core.Node.
func (b Board) Render(cx *core.Scope) core.Node {
	// width is the board's laid-out width, which scales the canvas's text and corner radii into points.
	width := core.NewSignal[core.Points](cx, 0)
	scale := func() float64 {
		w := float64(width.Get())
		if w <= 0 {
			w = 400
		}
		return w / b.Geometry().Width
	}
	label := b.Label
	if label == "" {
		label = locales.PreviewLabel(cx)
	}
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		g := b.Geometry()
		var nodes []core.Node
		if b.Title != "" {
			nodes = append(nodes, core.Text{Content: b.Title, MaxLines: 1, StyleFunc: func() core.Style {
				return core.Style{Position: core.Absolute, Left: pct(10, g.Width), Top: pct(6, g.Height),
					FontSize: core.Points(12 * scale()), Color: b.Palette().Accent}
			}})
		}
		if b.Close {
			nodes = append(nodes, core.View{Style: core.Style{Position: core.Absolute, Right: pct(15, g.Width), Top: pct(7, g.Height),
				Width: pct(12, g.Width), Height: pct(12, g.Height)},
				Children: []core.Node{ui.Icon(lucide.X, 12, func() core.Color { return b.Palette().Text })}})
		}
		counts := map[string]int{}
		for _, p := range Place(b.Rows(), g) {
			nodes = append(nodes, b.key(p, g, scale, keyTestID(b.TestID, p, counts)))
		}
		return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)},
			Children: nodes}
	})
	return core.View{TestID: b.TestID, Role: core.RoleImage, Label: label,
		AccessibilityElementsHidden: func() bool { return true },
		OnLayout:                    func(bounds core.Bounds) { width.Set(bounds.Size.Width) },
		OnPan:                       b.OnPan,
		StyleFunc: func() core.Style {
			g := b.Geometry()
			s := core.Style{Position: core.Relative, Width: core.Pct(100), AspectRatio: float32(g.Width / g.Height),
				Background: b.Palette().Background, CornerRadius: core.Points(b.FrameRadius * scale()), Overflow: core.Hidden}
			if b.MaxWidth > 0 {
				s.MaxWidth = core.Pt(b.MaxWidth)
				s.AlignSelf = core.AlignCenter
			}
			return s
		},
		Children: []core.Node{content}}
}

// keyTestID names a drawn key "<board>-key-<id>", "-<n>" after the first of the same id (both Shift keys, a stacked column's faces).
func keyTestID(board string, p Placed, counts map[string]int) string {
	if board == "" {
		return ""
	}
	name := p.Key.ID
	if name == "" {
		name = p.Face
	}
	n := counts[name]
	counts[name] = n + 1
	if n > 0 {
		name += "-" + strconv.Itoa(n)
	}
	return board + "-key-" + name
}

func (b Board) key(p Placed, g Geometry, scale func() float64, id string) core.Node {
	fill := func(pal Palette) (core.Color, core.Color) {
		switch p.Key.Tone {
		case ToneReturn:
			return pal.Accent, pal.OnAccent
		case ToneFunction:
			return pal.Action, pal.ActionText
		}
		return pal.Key, pal.Text
	}
	size := FontSize(p.Face, p.W, p.H)
	return core.View{TestID: id, Label: p.Face,
		StyleFunc: func() core.Style {
			pal := b.Palette()
			bg, _ := fill(pal)
			radius := b.KeyRadius
			if radius == 0 {
				radius = pal.Radius
			}
			s := core.Style{Position: core.Absolute, Left: pct(p.X, g.Width), Top: pct(p.Y, g.Height), Width: pct(p.W, g.Width), Height: pct(p.H, g.Height),
				Background: bg, CornerRadius: core.Points(math.Min(radius, p.H/2) * scale()), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
			if p.Key.Tone == ToneCharacter && pal.KeyOpacity < 1 {
				s.Background = bg.Faded(float32(pal.KeyOpacity))
			}
			if pal.Border > 0 {
				s.BorderWidth = core.Points(pal.Border * scale())
				s.BorderColor = pal.BorderColor
			}
			if b.Highlights != nil && b.Highlights()[p.Key.ID] {
				s.OutlineWidth = 1.5
				s.OutlineOffset = 1.5
				s.OutlineColor = pal.Accent
			}
			return s
		},
		Children: []core.Node{core.Text{Content: p.Face, MaxLines: 1, StyleFunc: func() core.Style {
			_, ink := fill(b.Palette())
			return core.Style{FontSize: core.Points(size * scale()), Color: ink, TextAlign: core.TextAlignCenter}
		}}}}
}

// Drag is how dragging across the screen keyboard picture changes its spacing (use-touch-keyboard-geometry-drag.ts): after 4 points of travel the drag picks an axis, across for the key spacing and down for the row spacing, and every 1.8 points moves the spacing a tenth of a dp, within the sliders' range.
type Drag struct {
	// Key and Row are the committed spacing in tenths of a dp.
	Key, Row func() int
	// OnCommit receives the spacing the drag ended on, once, when it differs from where it began.
	OnCommit func(key, row int)
	Disabled func() bool
}

// axis is what a drag adjusts.
type axis uint8

const (
	axisNone axis = iota
	axisKey
	axisRow
)

// dragged is the spacing a drag of dx, dy from key and row reaches, and the axis it picked ("none" until 4 points of travel).
func dragged(key, row int, dx, dy float64, picked axis) (int, int, axis) {
	if picked == axisNone {
		if math.Abs(dx)+math.Abs(dy) < 4 {
			return key, row, axisNone
		}
		picked = axisKey
		if math.Abs(dy) >= math.Abs(dx) {
			picked = axisRow
		}
	}
	if picked == axisRow {
		return key, int(clamp(math.Round(float64(row)+dy*10/18), RowSpacingMin, RowSpacingMax)), picked
	}
	return int(clamp(math.Round(float64(key)+dx*10/18), KeySpacingMin, KeySpacingMax)), row, picked
}

// Skin is the screen keyboard picture of the settings page: the desktop keyboard or the touch one, in Palette, spaced and sized as the preferences say, and, with Drag, dragged to change the spacing it shows while the drag lasts.
type Skin struct {
	Rows  func() [][]Key
	Touch bool
	// KeyTenths, RowTenths and Height are the spacing in tenths of a dp and the height adjustment in dp the picture draws.
	KeyTenths, RowTenths, Height func() int
	Palette                      func() Palette
	Drag                         *Drag
	MaxWidth                     core.Points
	TestID                       string
}

// Render implements core.Node.
func (s Skin) Render(cx *core.Scope) core.Node {
	// live holds the spacing while a drag lasts; picked is its axis and active whether one is under way.
	liveKey := core.NewSignal(cx, 0)
	liveRow := core.NewSignal(cx, 0)
	active := core.NewSignal(cx, false)
	var picked axis
	var startKey, startRow int
	spacing := func() (int, int) {
		if active.Get() {
			return liveKey.Get(), liveRow.Get()
		}
		return s.KeyTenths(), s.RowTenths()
	}
	title := locales.DesktopTitle(cx)
	if s.Touch {
		title = locales.TouchTitle(cx)
	}
	board := Board{Rows: s.Rows, Palette: s.Palette, Title: title, Close: !s.Touch, FrameRadius: 8, MaxWidth: s.MaxWidth, TestID: s.TestID,
		Geometry: func() Geometry {
			key, row := spacing()
			return SkinGeometry(s.Touch, key, row, s.Height())
		}}
	if d := s.Drag; d != nil {
		board.Label = locales.DragLabel(cx)
		board.OnPan = func(e core.PanEvent) {
			switch e.Phase {
			case core.GestureBegan:
				if d.Disabled != nil && d.Disabled() {
					return
				}
				picked = axisNone
				startKey, startRow = core.Untracked(cx, d.Key), core.Untracked(cx, d.Row)
				liveKey.Set(startKey)
				liveRow.Set(startRow)
				active.Set(true)
			case core.GestureChanged:
				if !active.GetUntracked() {
					return
				}
				var key, row int
				key, row, picked = dragged(startKey, startRow, float64(e.Translation.X), float64(e.Translation.Y), picked)
				liveKey.Set(key)
				liveRow.Set(row)
			case core.GestureEnded, core.GestureCancelled:
				if !active.GetUntracked() {
					return
				}
				key, row := liveKey.GetUntracked(), liveRow.GetUntracked()
				active.Set(false)
				if e.Phase == core.GestureEnded && (key != startKey || row != startRow) && d.OnCommit != nil {
					d.OnCommit(key, row)
				}
			}
		}
	}
	return board
}
