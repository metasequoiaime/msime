package editor

import (
	"math"
	"strconv"
	"strings"

	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
)

// minimumContrast is body text's WCAG AA floor.
const minimumContrast = 4.5

type rgbaColor struct {
	r, g, b float64
	a       float64
}

func parseRGBA(s string) rgbaColor {
	c, ok := normalizedColor(s)
	if !ok {
		c = "#000000"
	}
	hex := strings.TrimPrefix(c, "#")
	channel := func(i int) float64 {
		v, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		return float64(v)
	}
	out := rgbaColor{r: channel(0), g: channel(2), b: channel(4), a: 1}
	if len(hex) == 8 {
		out.a = channel(6) / 255
	}
	return out
}

// over is top drawn over an opaque bottom.
func over(top, bottom rgbaColor) rgbaColor {
	mix := func(f, b float64) float64 { return math.Round(f*top.a + b*(1-top.a)) }
	return rgbaColor{r: mix(top.r, bottom.r), g: mix(top.g, bottom.g), b: mix(top.b, bottom.b), a: 1}
}

func (c rgbaColor) rgb() uint32 { return uint32(c.r)<<16 | uint32(c.g)<<8 | uint32(c.b) }

// contrastRatio is two colours' WCAG contrast: a translucent foreground is drawn over the background first, a translucent background over canvas.
func contrastRatio(foreground, background, canvas string) float64 {
	back := over(parseRGBA(background), parseRGBA(canvas))
	front := over(parseRGBA(foreground), back)
	return keyboard.Contrast(front.rgb(), back.rgb())
}

func hexOf(c rgbaColor) string {
	return "#" + strings.ToUpper(hex2(int(c.r))+hex2(int(c.g))+hex2(int(c.b)))
}

// Reading is one text colour on one background of a mode: which (text, number or translation on surface or selected) and the ratio.
type Reading struct {
	Text, Place string
	Ratio       float64
}

// OK reports whether the reading reaches the floor.
func (r Reading) OK() bool { return r.Ratio >= minimumContrast }

// Contrast measures the three texts of one mode on the surface and on the selected background (paletteContrast); a translucent surface is measured over white in the light mode and near-black in the dark.
func Contrast(p Palette, mode string) []Reading {
	canvas := "#FFFFFF"
	if mode == ModeDark {
		canvas = "#1F1F1F"
	}
	surface := over(parseRGBA(p.Colors["surface"]), parseRGBA(canvas))
	selected := over(parseRGBA(p.Colors["selected"]), surface)
	var out []Reading
	for _, text := range []string{"text", "number", "translation"} {
		for _, place := range []struct {
			key string
			c   rgbaColor
		}{{"surface", surface}, {"selected", selected}} {
			out = append(out, Reading{Text: text, Place: place.key, Ratio: contrastRatio(p.Colors[text], hexOf(place.c), "#FFFFFF")})
		}
	}
	return out
}
