// Package chart is the typing statistics' charts, drawn with base/plot where a chart has marks to draw (statistics-trends.tsx's daily bars, speed line, hourly bars and phone trend line, statistics-distributions.tsx's donut) and with views where it is a list (the ranked bars), plus the number formatting and the shades the statistics pages share.
package chart

import (
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Number writes n the way zh-CN's toLocaleString does: digits grouped by thousands with commas.
func Number(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	first := len(digits) % 3
	if first == 0 {
		first = 3
	}
	b.WriteString(digits[:first])
	for i := first; i < len(digits); i += 3 {
		b.WriteByte(',')
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

// Round is v rounded half away from zero, as the page rounds averages and speeds before writing them.
func Round(v float64) int64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return int64(math.Round(v))
}

// Percent is value's share of total with one decimal, such as 12.5%, and — while total is zero (formatZhPercent).
func Percent(value, total int64) string {
	if total == 0 {
		return "—"
	}
	return strconv.FormatFloat(float64(value)/float64(total)*100, 'f', 1, 64) + "%"
}

// Selected is the orange the charts mark the chosen day with.
var Selected = core.RGB(0xe59b43)

// shadeAlpha is the accent's opacity at each heat level above zero.
var shadeAlpha = [5]float32{0, 0.28, 0.46, 0.68, 1}

// Shade is the color of heat level 0 to 4: the inset's empty track at 0, then the accent ever more opaque.
func Shade(cx *core.Scope, level int) func() core.Color {
	colors := ui.ColorsOf(cx)
	level = min(max(level, 0), 4)
	if level == 0 {
		return colors.Inset
	}
	return func() core.Color { return colors.Accent().Faded(shadeAlpha[level]) }
}

// Legend is the 少 … 多 strip of the five shades under a heatmap.
func Legend(cx *core.Scope, few, many string) core.Node {
	colors := ui.ColorsOf(cx)
	children := []core.Node{ui.Text(few, 10, ui.Regular, colors.Muted)}
	for level := range shadeAlpha {
		fill := Shade(cx, level)
		children = append(children, core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 2},
			StyleFunc: func() core.Style { return core.Style{Background: fill()} }})
	}
	children = append(children, ui.Text(many, 10, ui.Regular, colors.Muted))
	return core.View{Accessible: false, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Margin: core.Edges{Top: 8}},
		Children: children}
}

// Note is the small muted line under a chart's title that says what it shows.
func Note(cx *core.Scope, text func() string, id string) core.Node {
	t := ui.Textf(text, 12, ui.Regular, ui.ColorsOf(cx).Muted)
	t.Style.LineHeight = 16
	t.Style.Margin = core.Edges{Top: 7}
	t.TestID = id
	return t
}
