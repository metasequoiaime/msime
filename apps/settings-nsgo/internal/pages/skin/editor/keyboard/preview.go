package keyboard

import (
	"encoding/base64"
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Geometry of the phone preview (screen-keyboard-preview.tsx's phone look): a 390-unit wide touch keyboard, a 50-unit toolbar, then four rows of 44-unit keys 11 apart and 6 apart in a row, inset 3 at the sides.
const (
	canvasWidth  = 390
	toolbarTall  = 50
	rowsTop      = toolbarTall + 8
	keyTall      = 44
	keyGap       = 6
	rowGap       = 11
	sideInset    = 3
	cornerCanvas = 14
	canvasHeight = rowsTop + 4*keyTall + 3*rowGap + 8
)

// AspectRatio is the preview's width over its height.
const AspectRatio = float32(canvasWidth) / float32(canvasHeight)

type key struct {
	label  string
	weight float32
	action bool
}

func letters(s string) []key {
	var out []key
	for _, r := range s {
		out = append(out, key{label: string(r), weight: 1})
	}
	return out
}

// rows are the touch hosts' three letter rows over their control strip (touchKeyboardRows); an unlabelled key is the half-key inset that centres the home row.
var rows = [][]key{
	letters("qwertyuiop"),
	append(append([]key{{weight: 0.5}}, letters("asdfghjkl")...), key{weight: 0.5}),
	append(append([]key{{label: "⇧", weight: 1.5, action: true}}, letters("zxcvbnm")...), key{label: "⌫", weight: 1.5, action: true}),
	{{label: "符号", weight: 1.5}, {label: "中/英", weight: 1.5}, {label: "空格", weight: 4.5}, {label: "，", weight: 1}, {label: "↵", weight: 1.5, action: true}},
}

// Preview draws a design as a phone's touch keyboard: the background (a colour, a gradient or a photo under its shade) with its pattern, the brand over the toolbar, and the keys in their shape, material, opacity, border and shadow. It is a picture: assistive technology reads its label.
type Preview struct {
	Design func() Design
	Label  string
	// Width is the drawn width in points; the height follows the keyboard's proportions. 0 fills the container's width.
	Width  core.Points
	TestID string
}

// Render implements core.Node.
func (p Preview) Render(*core.Scope) core.Node {
	style := core.Style{AspectRatio: AspectRatio, CornerRadius: cornerCanvas * 0.5, Overflow: core.Hidden}
	if p.Width > 0 {
		style.Width = core.Pt(p.Width)
	} else {
		style.Width = core.Pct(100)
	}
	return core.View{TestID: p.TestID, Label: p.Label, Role: core.RoleImage, Accessible: true, Style: style,
		Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			d := Normalize(p.Design())
			photo := decodePhoto(d.Photo)
			return core.Canvas{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)},
				Draw: func(dr *core.Drawing, size core.Size) { draw(dr, size, d, photo) }}
		})}}
}

type photoSource struct {
	img  core.ImageSource
	w, h int
}

func decodePhoto(b64 string) *photoSource {
	if b64 == "" {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(data) == 0 {
		return nil
	}
	w, h, _ := PixelSize(data)
	return &photoSource{img: core.ImageSource{Data: data}, w: w, h: h}
}

func rgb(c uint32) core.Color { return core.RGB(c & 0xFFFFFF) }

func draw(d *core.Drawing, size core.Size, design Design, photo *photoSource) {
	k := float32(size.Width) / canvasWidth
	if k <= 0 {
		return
	}
	d.Save()
	d.Scale(k, k)
	w, h := float32(canvasWidth), float32(canvasHeight)
	d.BeginPath().RoundRect(0, 0, w, h, cornerCanvas).Clip()
	if design.GradientEnd != nil {
		x1, y1 := float32(0), h
		if Or(design.GradientHorizontal, false) {
			x1, y1 = w, 0
		}
		d.SetFillGradient(core.CanvasLinear(0, 0, x1, y1,
			core.GradientStop{Offset: 0, Color: rgb(design.Background)}, core.GradientStop{Offset: 1, Color: rgb(*design.GradientEnd)}))
	} else {
		d.SetFillColor(rgb(design.Background))
	}
	d.FillRect(0, 0, w, h)
	if photo != nil {
		drawPhoto(d, photo, Or(design.PhotoPosition, 0.5), w, h)
		d.SetFillColor(core.RGBA(0x000000, float32(Or(design.PhotoShade, 0.25))))
		d.FillRect(0, 0, w, h)
	}
	accent := rgb(design.Accent)
	if design.Pattern != 0 {
		drawPattern(d, design.Pattern, accent, float32(Or(design.PatternOpacity, 0.15)), w, h)
	}
	family := ""
	if design.Monospaced {
		family = core.FontMonospace
	}
	d.SetTextAlign(core.TextAlignStart)
	d.SetTextBaseline(core.BaselineMiddle)
	d.SetFillColor(accent)
	d.FillText("水杉 IME", 14, toolbarTall/2, core.Font{Family: family, Size: 15, Weight: core.FontWeightMedium})
	drawKeys(d, design, family)
	d.Restore()
}

// drawPhoto covers the canvas with the photo, aligned at the start, centre or end by position as preserveAspectRatio's xMin/xMid/xMax with slice does.
func drawPhoto(d *core.Drawing, p *photoSource, position float64, w, h float32) {
	if p.w <= 0 || p.h <= 0 {
		d.DrawImageIn(p.img, 0, 0, w, h)
		return
	}
	iw, ih := float32(p.w), float32(p.h)
	scale := max(w/iw, h/ih)
	dw, dh := iw*scale, ih*scale
	align := float32(0.5)
	switch {
	case position < 0.34:
		align = 0
	case position > 0.66:
		align = 1
	}
	d.DrawImageIn(p.img, (w-dw)*align, (h-dh)*align, dw, dh)
}

func drawPattern(d *core.Drawing, pattern int, accent core.Color, opacity, w, h float32) {
	c := accent.Faded(opacity)
	switch pattern {
	case 1:
		d.SetFillColor(c)
		for y := float32(0); y < h; y += 16 {
			for x := float32(0); x < w; x += 16 {
				d.BeginPath().Ellipse(x+8.75, y+8.75, 0.75, 0.75).Fill()
			}
		}
	case 2:
		d.SetStrokeColor(c).SetLineWidth(0.5)
		d.BeginPath()
		for y := float32(0); y < h; y += 20 {
			d.MoveTo(0, y).LineTo(w, y)
		}
		for x := float32(0); x < w; x += 20 {
			d.MoveTo(x, 0).LineTo(x, h)
		}
		d.Stroke()
	default:
		d.SetStrokeColor(c).SetLineWidth(2)
		d.BeginPath()
		for y := float32(0); y < h+48; y += 48 {
			for x := float32(0); x < w+48; x += 48 {
				d.MoveTo(x-12, y+42).CubicTo(x+4, y, x+27, y+65, x+60, y+1)
				d.MoveTo(x-12, y+66).CubicTo(x+4, y+24, x+27, y+89, x+60, y+25)
			}
		}
		d.Stroke()
	}
}

func drawKeys(d *core.Drawing, design Design, family string) {
	shape := design.KeyShape
	if shape == "" {
		shape = ShapeRounded
	}
	material := design.KeyMaterial
	if material == "" {
		material = MaterialFlat
	}
	keyOpacity := float32(Or(design.KeyOpacity, 1))
	keyColor, actionColor := rgb(design.KeyBackground), rgb(design.ActionBackground)
	foreground, actionForeground := rgb(design.KeyForeground), rgb(ReadableText(design.ActionBackground))
	border := rgb(Or(design.CustomBorderColor, design.Accent))
	radius := float32(design.CornerRadius)
	d.SetTextAlign(core.TextAlignCenter)
	for i, row := range rows {
		var total float32
		for _, k := range row {
			total += k.weight
		}
		available := float32(canvasWidth) - sideInset*2 - keyGap*float32(len(row)-1)
		x := float32(sideInset)
		y := float32(rowsTop) + float32(i)*(keyTall+rowGap)
		for _, k := range row {
			width := available * k.weight / total
			left := x
			x += width + keyGap
			if k.label == "" {
				continue
			}
			fill := keyColor
			if k.action {
				fill = actionColor
			}
			alpha := keyOpacity
			if k.action {
				alpha = 1
			}
			height := float32(keyTall)
			if material == MaterialRaised {
				height -= 3
				d.SetAlpha(0.72)
				keyPath(d, left, y+3, width, keyTall-3, shape, radius)
				d.SetFillColor(fill).Fill()
				d.SetAlpha(1)
			}
			if design.Shadow > 0 {
				d.Save()
				d.SetShadow(core.RGBA(0x000000, float32(design.Shadow)), 0, 1, 2)
			}
			keyPath(d, left, y, width, height, shape, radius)
			d.SetFillColor(fill.Faded(alpha)).Fill()
			if design.Shadow > 0 {
				d.Restore()
			}
			if material == MaterialGlass || material == MaterialRaised {
				top := float32(0.13)
				bottom := float32(0.1)
				if material == MaterialGlass {
					top, bottom = 0.24, 0.03
				}
				d.SetFillGradient(core.CanvasLinear(0, y, 0, y+height,
					core.GradientStop{Offset: 0, Color: core.RGBA(0xFFFFFF, top)},
					core.GradientStop{Offset: 0.48, Color: core.RGBA(0xFFFFFF, 0)},
					core.GradientStop{Offset: 1, Color: core.RGBA(0x000000, bottom)}))
				keyPath(d, left, y, width, height, shape, radius)
				d.Fill()
			}
			if design.BorderWidth > 0 {
				keyPath(d, left, y, width, height, shape, radius)
				d.SetStrokeColor(border).SetLineWidth(float32(design.BorderWidth)).Stroke()
			}
			if material == MaterialPaper {
				d.SetStrokeColor(core.RGBA(0x000000, 0.08)).SetLineWidth(0.5)
				d.BeginPath()
				for _, ly := range []float32{10, 18, 26} {
					d.MoveTo(left+3, y+ly).LineTo(left+width-3, y+ly)
				}
				d.Stroke()
			}
			text := foreground
			if k.action {
				text = actionForeground
			}
			fontSize := core.Points(15)
			if len([]rune(k.label)) == 1 {
				fontSize = 22
			}
			d.SetFillColor(text)
			d.FillText(k.label, left+width/2, y+height/2, core.Font{Family: family, Size: fontSize})
		}
	}
}

// keyPath traces one key in its shape (keyboardKeyPath): a pebble's four curves, a ticket's notched sides, a capsule's half-height radius, else the design's corner radius.
func keyPath(d *core.Drawing, x, y, w, h float32, shape string, radius float32) {
	d.BeginPath()
	switch shape {
	case ShapePebble:
		d.MoveTo(x+w*0.35, y)
		d.CubicTo(x+w*0.83, y, x+w, y+h*0.04, x+w, y+h*0.3)
		d.CubicTo(x+w, y+h*0.85, x+w*0.9, y+h, x+w*0.68, y+h)
		d.CubicTo(x+w*0.18, y+h, x, y+h*0.97, x, y+h*0.7)
		d.CubicTo(x, y+h*0.2, x+w*0.06, y, x+w*0.35, y)
		d.ClosePath()
		return
	case ShapeTicket:
		r := min(w, h) * 0.12
		mid := y + h/2
		d.MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, mid-r)
		d.Arc(x+w, mid, r, -math.Pi/2, math.Pi/2, true)
		d.LineTo(x+w, y+h).LineTo(x, y+h).LineTo(x, mid+r)
		d.Arc(x, mid, r, math.Pi/2, -math.Pi/2, true)
		d.ClosePath()
		return
	}
	r := min(radius, h/2, w/2)
	if shape == ShapeCapsule {
		r = h / 2
	}
	d.MoveTo(x+r, y).LineTo(x+w-r, y).QuadTo(x+w, y, x+w, y+r)
	d.LineTo(x+w, y+h-r).QuadTo(x+w, y+h, x+w-r, y+h)
	d.LineTo(x+r, y+h).QuadTo(x, y+h, x, y+h-r)
	d.LineTo(x, y+r).QuadTo(x, y, x+r, y)
	d.ClosePath()
}
