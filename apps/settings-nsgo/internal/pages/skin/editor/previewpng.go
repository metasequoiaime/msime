package editor

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// The package preview (renderSkinPreview): the candidate window in the skin's own colours, background and decoration holding the settings preview's sample candidates, drawn in the light mode when the skin has it since most gallery cards sit on a light page. The settings app has no off-screen renderer and ships no font, so the preview is rasterized here: shapes and images as the web canvas draws them, the preedit and candidate numbers in a small built-in bitmap face and the sample characters as glyph marks in their colours.

const (
	previewScale   = 2
	previewPadding = 16
	previewCard    = 68
)

// ErrPreview is why no preview image could be drawn within the community's 256 KB.
var ErrPreview = errors.New("editor: the preview does not fit 256 KB")

// SkinImages are the package's images by path, as RenderPreview reads them.
type SkinImages func(path string) []byte

// PreviewInput is what a preview draws: a skin's look in one mode.
type PreviewInput struct {
	Palette      map[string]string
	MinWidth     float64
	CornerRadius *float64
	// Decoration is drawn above the card when its band and width are set.
	Decoration                []byte
	DecorationTop, DecorWidth float64
	DecorationAlign           string
	Background                []byte
	BackgroundFit             string
	BackgroundOpacity         float64
	Dark                      bool
}

// DraftPreview is a draft's preview input: its light palette when it has the light mode, else its dark one.
func DraftPreview(d Draft) PreviewInput {
	mode := ModeLight
	if !contains(d.Modes, ModeLight) && contains(d.Modes, ModeDark) {
		mode = ModeDark
	}
	in := PreviewInput{Palette: d.Palettes[mode].Colors, MinWidth: d.MinWidth, CornerRadius: d.CornerRadius, Dark: mode == ModeDark}
	if dec := d.Decoration; dec != nil {
		in.Decoration, _ = base64.StdEncoding.DecodeString(dec.Image.Data)
		in.DecorationTop, in.DecorWidth, in.DecorationAlign = dec.TopInset, dec.Width, dec.Align
	}
	if bg := d.Background; bg != nil {
		in.Background, _ = base64.StdEncoding.DecodeString(bg.Image.Data)
		in.BackgroundFit, in.BackgroundOpacity = bg.Fit, bg.Opacity
	}
	return in
}

// PackagePreview is an installed package's preview input, its palette completed by resolve_theme's colours for its base in that mode (customCandidatePalette) and its images read with read.
func PackagePreview(p candidatepreview.Package, colors candidatepreview.Colors, dark bool, read SkinImages) PreviewInput {
	hex := func(c core.Color) string {
		r, g, b, a := c.Components()
		ch := func(v float64) string { return hex2(int(math.Round(v * 255))) }
		return "#" + ch(r) + ch(g) + ch(b) + ch(a)
	}
	in := PreviewInput{Palette: map[string]string{
		"surface": hex(colors.Surface), "text": hex(colors.Text), "number": hex(colors.Number), "translation": hex(colors.Secondary),
		"accent": hex(colors.Accent), "selected": hex(colors.Selected), "border": hex(colors.Border),
		"selected_text": hex(colors.SelectedText), "selected_number": hex(colors.SelectedNumber),
	}, MinWidth: p.MinWidthDip, CornerRadius: p.CornerRadiusDip, Dark: dark}
	if path := p.DecorationPath(); path != "" {
		in.Decoration = read(path)
		in.DecorationTop, in.DecorWidth, in.DecorationAlign = p.DecorationTopDip, p.DecorationWidthDip, p.DecorationAlign
	}
	if bg := p.Background; bg != nil && bg.Image != "" {
		in.Background, in.BackgroundFit, in.BackgroundOpacity = read(bg.Image), bg.Fit, bg.Opacity
	}
	return in
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// canvas is a premultiplied RGBA raster with coverage-based drawing.
type canvas struct {
	img   *image.RGBA
	scale float64
}

func (c *canvas) blend(x, y int, col color.NRGBA, coverage float64) {
	if coverage <= 0 || !(image.Point{x, y}.In(c.img.Rect)) {
		return
	}
	a := float64(col.A) / 255 * math.Min(coverage, 1)
	o := c.img.PixOffset(x, y)
	p := c.img.Pix[o : o+4 : o+4]
	for i, v := range []uint8{col.R, col.G, col.B} {
		p[i] = uint8(math.Round(float64(v)*a + float64(p[i])*(1-a)))
	}
	p[3] = uint8(math.Round(255*a + float64(p[3])*(1-a)))
}

// inRoundRect reports whether point (px, py) in dips lies in the rounded rectangle.
func inRoundRect(px, py, x, y, w, h, r float64) bool {
	if px < x || py < y || px > x+w || py > y+h {
		return false
	}
	r = math.Min(r, math.Min(w, h)/2)
	cx := math.Max(x+r, math.Min(px, x+w-r))
	cy := math.Max(y+r, math.Min(py, y+h-r))
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= r*r
}

// coverage samples a shape at 4×4 points of pixel (x, y).
func (c *canvas) coverage(x, y int, inside func(px, py float64) bool) float64 {
	n := 0
	for i := range 4 {
		for j := range 4 {
			if inside((float64(x)+(float64(i)+0.5)/4)/c.scale, (float64(y)+(float64(j)+0.5)/4)/c.scale) {
				n++
			}
		}
	}
	return float64(n) / 16
}

func (c *canvas) fill(x, y, w, h float64, col color.NRGBA, inside func(px, py float64) bool) {
	x0, y0 := int(math.Floor(x*c.scale)), int(math.Floor(y*c.scale))
	x1, y1 := int(math.Ceil((x+w)*c.scale)), int(math.Ceil((y+h)*c.scale))
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			c.blend(px, py, col, c.coverage(px, py, inside))
		}
	}
}

func (c *canvas) roundRect(x, y, w, h, r float64, col color.NRGBA) {
	c.fill(x, y, w, h, col, func(px, py float64) bool { return inRoundRect(px, py, x, y, w, h, r) })
}

func (c *canvas) strokeRoundRect(x, y, w, h, r float64, col color.NRGBA) {
	c.fill(x-1, y-1, w+2, h+2, col, func(px, py float64) bool {
		return inRoundRect(px, py, x-0.5, y-0.5, w+1, h+1, r+0.5) && !inRoundRect(px, py, x+0.5, y+0.5, w-1, h-1, math.Max(r-0.5, 0))
	})
}

// drawImage draws src into the dip box, its pixels scaled to the box, with opacity and an optional clip.
func (c *canvas) drawImage(src image.Image, x, y, w, h, opacity float64, clip func(px, py float64) bool) {
	pw, ph := int(math.Round(w*c.scale)), int(math.Round(h*c.scale))
	if pw <= 0 || ph <= 0 {
		return
	}
	scaled := keyboard.Scale(src, pw, ph)
	ox, oy := int(math.Round(x*c.scale)), int(math.Round(y*c.scale))
	for j := range ph {
		for i := range pw {
			px, py := ox+i, oy+j
			if clip != nil && !clip((float64(px)+0.5)/c.scale, (float64(py)+0.5)/c.scale) {
				continue
			}
			col := scaled.NRGBAAt(i, j)
			col.A = uint8(float64(col.A) * opacity)
			c.blend(px, py, col, 1)
		}
	}
}

// fitted places an image of iw×ih in a w×h box as fit asks.
func fitted(iw, ih int, fit string, w, h float64) (x, y, dw, dh float64) {
	if fit == "stretch" || iw <= 0 || ih <= 0 {
		return 0, 0, w, h
	}
	ratio := math.Min(w/float64(iw), h/float64(ih))
	if fit != "contain" {
		ratio = math.Max(w/float64(iw), h/float64(ih))
	}
	dw, dh = float64(iw)*ratio, float64(ih)*ratio
	return (w - dw) / 2, (h - dh) / 2, dw, dh
}

func decodeImage(data []byte) image.Image {
	if len(data) == 0 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}

func nrgba(s, fallback string) color.NRGBA {
	c := parseRGBA(colorOr(s, fallback))
	return color.NRGBA{uint8(c.r), uint8(c.g), uint8(c.b), uint8(math.Round(c.a * 255))}
}

// RenderPreview draws in as a PNG, or a JPEG when the PNG would pass the community's 256 KB.
func RenderPreview(in PreviewInput) ([]byte, error) {
	light := !in.Dark
	surface := nrgba(in.Palette["surface"], map[bool]string{true: "#FFFFFF", false: "#202020"}[light])
	text := nrgba(in.Palette["text"], map[bool]string{true: "#1F1F1F", false: "#F2F2F2"}[light])
	number := nrgba(in.Palette["number"], hexColor(text))
	accent := nrgba(in.Palette["accent"], "#0067C0")
	secondary := nrgba(in.Palette["translation"], hexColor(number))
	selected := nrgba(in.Palette["selected"], hexColor(accent)[:7]+"24")
	selectedText := nrgba(in.Palette["selected_text"], hexColor(text))
	selectedNumber := nrgba(in.Palette["selected_number"], hexColor(number))

	decoration := decodeImage(in.Decoration)
	if in.DecorationTop <= 0 || in.DecorWidth <= 0 {
		decoration = nil
	}
	background := decodeImage(in.Background)
	band := 0.0
	if decoration != nil {
		band = in.DecorationTop
	}
	cardWidth := math.Max(in.MinWidth, 340)
	radius := 8.0
	if in.CornerRadius != nil {
		radius = *in.CornerRadius
	}
	width := cardWidth + previewPadding*2
	height := band + previewCard + previewPadding*2
	c := &canvas{img: image.NewRGBA(image.Rect(0, 0, int(width*previewScale), int(height*previewScale))), scale: previewScale}
	page := nrgba(map[bool]string{true: "#E9EDF3", false: "#16181D"}[light], "#E9EDF3")
	c.fill(0, 0, width, height, page, func(float64, float64) bool { return true })

	if decoration != nil {
		x := previewPadding + cardWidth - radius - in.DecorWidth
		switch in.DecorationAlign {
		case "left":
			x = previewPadding + radius
		case "center":
			x = previewPadding + (cardWidth-in.DecorWidth)/2
		}
		c.drawImage(decoration, x, previewPadding, in.DecorWidth, band, 1, nil)
	}
	top := previewPadding + band
	card := func(px, py float64) bool {
		return inRoundRect(px, py, previewPadding, top, cardWidth, previewCard, radius)
	}
	c.roundRect(previewPadding, top, cardWidth, previewCard, radius, surface)
	if background != nil {
		b := background.Bounds()
		x, y, w, h := fitted(b.Dx(), b.Dy(), in.BackgroundFit, cardWidth, previewCard)
		c.drawImage(background, previewPadding+x, top+y, w, h, math.Min(math.Max(in.BackgroundOpacity, 0), 1), card)
	}
	if border, ok := in.Palette["border"]; ok && border != "" {
		c.strokeRoundRect(previewPadding+0.5, top+0.5, cardWidth-1, previewCard-1, radius, nrgba(border, "#00000000"))
	}
	c.text("ni'mf", previewPadding+12, top+18, 13, secondary)

	// One horizontal row of candidates, the first selected, as one sees it while typing.
	x := previewPadding + 8.0
	rowTop, rowHeight := top+32, 28.0
	for i, sample := range candidatepreview.Samples[:5] {
		label := string(rune('1' + i))
		labelWidth := c.textWidth(label, 12)
		glyphs := []rune(sample[0])
		w := labelWidth + 4 + float64(len(glyphs))*16 + 16
		if x+w > previewPadding+cardWidth-8 {
			break
		}
		numberColor, textColor := number, text
		if i == 0 {
			c.roundRect(x, rowTop, w, rowHeight, math.Min(6, radius), selected)
			numberColor, textColor = selectedNumber, selectedText
		}
		c.text(label, x+8, rowTop+rowHeight/2, 12, numberColor)
		for g, r := range glyphs {
			c.glyph(r, x+8+labelWidth+4+float64(g)*16, rowTop+rowHeight/2, 16, textColor)
		}
		x += w + 4
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, c.img); err != nil {
		return nil, err
	}
	if buf.Len() <= previewBytes {
		return buf.Bytes(), nil
	}
	jpeg, err := keyboard.EncodeJPEG(c.img, 85)
	if err != nil {
		return nil, err
	}
	if len(jpeg) <= previewBytes {
		return jpeg, nil
	}
	return nil, ErrPreview
}

func hexColor(c color.NRGBA) string {
	return "#" + hex2(int(c.R)) + hex2(int(c.G)) + hex2(int(c.B)) + hex2(int(c.A))
}

// face is a 5×7 bitmap face for the characters the preview spells: the preedit's letters and apostrophe and the candidate numbers.
var face = map[rune][7]string{
	'n':  {".....", ".....", "####.", "#...#", "#...#", "#...#", "#...#"},
	'i':  {"..#..", ".....", ".##..", "..#..", "..#..", "..#..", ".###."},
	'm':  {".....", ".....", "##.#.", "#.#.#", "#.#.#", "#.#.#", "#.#.#"},
	'f':  {"..##.", ".#...", "####.", ".#...", ".#...", ".#...", ".#..."},
	'\'': {"..#..", "..#..", ".....", ".....", ".....", ".....", "....."},
	'1':  {"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'2':  {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	'3':  {"####.", "....#", "....#", ".###.", "....#", "....#", "####."},
	'4':  {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	'5':  {"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
}

func (c *canvas) textWidth(s string, size float64) float64 {
	return float64(len([]rune(s))) * size * 0.6
}

// text draws s with its vertical middle at y.
func (c *canvas) text(s string, x, y, size float64, col color.NRGBA) {
	cell := size / 10
	for _, r := range s {
		rows, ok := face[r]
		if ok {
			top := y - 3.5*cell
			for j, row := range rows {
				for i, on := range row {
					if on == '#' {
						cx, cy := x+float64(i)*cell, top+float64(j)*cell
						c.fill(cx, cy, cell, cell, col, func(px, py float64) bool {
							return px >= cx && px <= cx+cell && py >= cy && py <= cy+cell
						})
					}
				}
			}
		}
		x += size * 0.6
	}
}

// glyph draws a mark standing for one sample character: strokes in a size square, varied by the character so neighbours differ.
func (c *canvas) glyph(r rune, x, y, size float64, col color.NRGBA) {
	s := size * 0.8
	left, top := x+(size-s)/2, y-s/2
	stroke := math.Max(s/9, 1.2)
	seed := int(r)
	bar := func(bx, by, bw, bh float64) {
		c.fill(bx, by, bw, bh, col, func(px, py float64) bool { return px >= bx && px <= bx+bw && py >= by && py <= by+bh })
	}
	split := s * (0.3 + float64(seed%3)*0.1)
	bar(left, top+s*0.12, s, stroke)
	bar(left+split, top, stroke, s)
	bar(left+split, top+s*0.5, s-split, stroke)
	bar(left, top+s-stroke, s, stroke)
	if seed%2 == 0 {
		bar(left, top+s*0.12, stroke, s*0.88)
	}
}
