package candidatepreview

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"  // GIF decorations: their size, for a nine-slice panel
	_ "image/jpeg" // JPEG backgrounds and panels
	_ "image/png"  // PNG and APNG images
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/rust"
)

// Edges are four sides in points.
type Edges struct{ Top, Right, Bottom, Left float32 }

// edges reads a CSS-like shorthand of 1, 2 or 4 values within [0, max] (canvasEdges); anything else is nil.
func edges(values []float64, max float64) *Edges {
	for _, v := range values {
		if math.IsNaN(v) || v < 0 || v > max {
			return nil
		}
	}
	f := func(i int) float32 { return float32(values[i]) }
	switch len(values) {
	case 1:
		return &Edges{f(0), f(0), f(0), f(0)}
	case 2:
		return &Edges{f(0), f(1), f(0), f(1)}
	case 4:
		return &Edges{f(0), f(1), f(2), f(3)}
	}
	return nil
}

func insets(in *Insets, max float64) *Edges {
	if in == nil {
		return nil
	}
	return edges([]float64{in.Top, in.Right, in.Bottom, in.Left}, max)
}

// dimension is v when it lies in [0, max], else 0, as skin-preview-geometry's dimension.
func dimension(v, max float64) float32 {
	if math.IsNaN(v) || v < 0 || v > max {
		return 0
	}
	return float32(v)
}

// Panel is a canvas package's nine-slice panel: the image, its size in pixels, the slices of it in pixels, the widths of the drawn edges in points, and whether the centre is filled.
type Panel struct {
	Image  core.ImageSource
	Pixels core.Size
	Slice  Edges
	Width  Edges
	Fill   bool
}

// Ornament is one of a canvas package's free decorations, placed by its anchor on the card.
type Ornament struct {
	Image                           core.ImageSource
	Anchor                          string
	OffsetX, OffsetY, Width, Height float32
	// Above draws it over the panel and the candidates (z-index 1 or more); below draws it under the panel.
	Above bool
}

// Art is what a skin package draws beside its colours: the decoration band, the background image, a canvas package's panel and ornaments, and its geometry.
type Art struct {
	Decoration      *core.ImageSource
	DecorationTop   float32
	DecorationWidth float32
	// DecorationAlign is left, center or right.
	DecorationAlign string

	Background        *core.ImageSource
	BackgroundFit     string
	BackgroundOpacity float32

	Panel         *Panel
	Ornaments     []Ornament
	ContentInsets *Edges
	OuterInsets   *Edges

	MinWidth     float32
	CornerRadius *float32
	// Failed is set when an image the package names could not be read or decoded; the preview then draws without it.
	Failed bool
}

var anchors = []string{"top-left", "top-right", "bottom-left", "bottom-right", "left", "right", "top", "bottom", "center"}

// LoadArt reads the images package p draws in the dark or light mode from the skin root directory, through skin_resource. It reads the disk: call it off the graph goroutine.
func LoadArt(ctx context.Context, c *rust.Client, directory string, p Package, dark bool) Art {
	a := Art{MinWidth: dimension(p.MinWidthDip, 1000), DecorationAlign: p.DecorationAlign}
	if a.DecorationAlign == "" {
		a.DecorationAlign = "right"
	}
	if p.CornerRadiusDip != nil {
		r := dimension(*p.CornerRadiusDip, 32)
		a.CornerRadius = &r
	}
	read := func(relative string) *core.ImageSource {
		data, err := ReadResource(ctx, c, directory, p.ID, relative)
		if err != nil || len(data) == 0 {
			a.Failed = true
			return nil
		}
		return &core.ImageSource{Data: data}
	}
	if path := p.DecorationPath(); path != "" {
		a.DecorationTop, a.DecorationWidth = float32(p.DecorationTopDip), float32(p.DecorationWidthDip)
		a.Decoration = read(path)
	}
	if bg := p.Background; bg != nil && bg.Image != "" {
		a.BackgroundFit = bg.Fit
		a.BackgroundOpacity = float32(math.Min(math.Max(bg.Opacity, 0), 1))
		a.Background = read(bg.Image)
	}
	if !p.Canvas {
		return a
	}
	a.ContentInsets = insets(p.ContentInsetsDip, 500)
	a.OuterInsets = insets(p.OuterInsetsDip, 500)
	if b := p.BorderImage; b != nil {
		slice := edges(b.StretchDip, 500)
		if slice == nil {
			slice = edges(b.SliceDip, 500)
		}
		source := b.Source
		if !dark && b.LightSource != nil && *b.LightSource != "" {
			source = *b.LightSource
		}
		if slice != nil && source != "" {
			width := edges(b.WidthDip, 500)
			if width == nil {
				width = slice
			}
			if img := read(source); img != nil {
				if px, ok := pixelSize(img.Data); ok {
					a.Panel = &Panel{Image: *img, Pixels: px, Slice: *slice, Width: *width, Fill: b.Fill == nil || *b.Fill}
				} else {
					a.Failed = true
				}
			}
		}
	}
	decorations := p.Decorations
	if len(decorations) > 32 {
		decorations = decorations[:32]
	}
	type ranked struct {
		o Ornament
		z float64
	}
	var ornaments []ranked
	for _, d := range decorations {
		w, h := dimension(d.WidthDip, 2000), dimension(d.HeightDip, 2000)
		if d.Image == "" || w <= 0 || h <= 0 {
			continue
		}
		anchor := d.Anchor
		if !slices.Contains(anchors, anchor) {
			anchor = "right"
		}
		z := signed(d.ZIndex, 1000, 2)
		if z != math.Trunc(z) {
			z = 2
		}
		img := read(d.Image)
		if img == nil {
			continue
		}
		ornaments = append(ornaments, ranked{Ornament{Image: *img, Anchor: anchor, OffsetX: float32(signed(d.OffsetXDip, 2000, 0)),
			OffsetY: float32(signed(d.OffsetYDip, 2000, 0)), Width: w, Height: h, Above: z >= 1}, z})
	}
	sort.SliceStable(ornaments, func(i, j int) bool { return ornaments[i].z < ornaments[j].z })
	for _, o := range ornaments {
		a.Ornaments = append(a.Ornaments, o.o)
	}
	return a
}

func signed(v *float64, max, def float64) float64 {
	if v == nil || math.IsNaN(*v) || math.Abs(*v) > max {
		return def
	}
	return *v
}

// pixelSize is the size of a PNG (APNG's default image), JPEG or GIF; WebP and other formats report false, and a canvas panel in them is not drawn.
func pixelSize(data []byte) (core.Size, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return core.Size{}, false
	}
	return core.Size{Width: core.Points(cfg.Width), Height: core.Points(cfg.Height)}, true
}

// drawNineSlice draws p over a box of size, stretching the edges and the centre as CSS border-image's default does.
func drawNineSlice(d *core.Drawing, p Panel, size core.Size) {
	iw, ih := float32(p.Pixels.Width), float32(p.Pixels.Height)
	w, h := float32(size.Width), float32(size.Height)
	s, e := p.Slice, p.Width
	// Slices wider than the image, or edges wider than the box, are scaled down together as CSS does.
	if s.Left+s.Right > iw {
		k := iw / (s.Left + s.Right)
		s.Left, s.Right = s.Left*k, s.Right*k
	}
	if s.Top+s.Bottom > ih {
		k := ih / (s.Top + s.Bottom)
		s.Top, s.Bottom = s.Top*k, s.Bottom*k
	}
	if f := min(edgeFit(e.Left+e.Right, w), edgeFit(e.Top+e.Bottom, h)); f < 1 {
		e = Edges{e.Top * f, e.Right * f, e.Bottom * f, e.Left * f}
	}
	srcX := [4]float32{0, s.Left, iw - s.Right, iw}
	srcY := [4]float32{0, s.Top, ih - s.Bottom, ih}
	dstX := [4]float32{0, e.Left, w - e.Right, w}
	dstY := [4]float32{0, e.Top, h - e.Bottom, h}
	for row := range 3 {
		for col := range 3 {
			if row == 1 && col == 1 && !p.Fill {
				continue
			}
			sw, sh := srcX[col+1]-srcX[col], srcY[row+1]-srcY[row]
			dw, dh := dstX[col+1]-dstX[col], dstY[row+1]-dstY[row]
			if sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0 {
				continue
			}
			d.DrawImageFrom(p.Image, srcX[col], srcY[row], sw, sh, dstX[col], dstY[row], dw, dh)
		}
	}
}

func edgeFit(sum, room float32) float32 {
	if sum <= room || sum <= 0 {
		return 1
	}
	return room / sum
}
