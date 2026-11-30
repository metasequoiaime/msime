package chart

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/base/plot"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// columns is the band scale every daily chart puts its rows on: the outer gap half the inner one, so the band centers divide the width evenly and a row of equal columns over the plot lines up with them.
func columns(inner float32) func() plot.Scale {
	return func() plot.Scale { return plot.BandScale(plot.Band{PaddingInner: inner, PaddingOuter: inner / 2}) }
}

// fill is an absolutely positioned box over the whole of its parent.
var fill = core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0)}

// nan is a row without a value: a bar or a point that is not drawn.
var nan = math.NaN()

// stub raises zero rows to a sliver of the peak, as the page draws an empty day as a 2% stub rather than nothing.
func stub(v, peak float64) float64 { return math.Max(v, peak*0.02) }

// dashed is the paint of a reference line: the muted color in 4-point dashes.
func dashed(cx *core.Scope) func() core.Style {
	colors := ui.ColorsOf(cx)
	return func() core.Style {
		return core.Style{Stroke: core.PaintColor(colors.Muted().Faded(0.7)), StrokeWidth: 1, StrokeDash: []core.Points{4, 4}}
	}
}

// reference is the dashed line at value on the plot's y scale, none while value is not positive.
func reference(cx *core.Scope, value func() float64) core.Node {
	return plot.Grid{Y: func() []float64 {
		if v := value(); v > 0 {
			return []float64{v}
		}
		return nil
	}, StyleFunc: dashed(cx)}
}

// Bars is the daily trend of the desktop page: a bar per day, the chosen one orange and the others dimmed while one is chosen, the average of the days with input as a dashed line, and each day a button that chooses it (StatisticsDailyTrend).
type Bars struct {
	Days   func() []Day
	Counts func() []int64
	// Selected is the chosen day's key, "" for none; OnSelect receives the key of a pressed day.
	Selected func() string
	OnSelect func(key string)
	// ShowValues writes each day's count over its bar, as the page does for a week.
	ShowValues bool
	// ColumnLabel is what a day's button is announced as.
	ColumnLabel func(day Day, count int64) string
	Height      core.Points
	TestID      string
}

// Render implements core.Node.
func (b Bars) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	counts := func() []int64 {
		c := b.Counts()
		if n := len(b.Days()); len(c) > n {
			c = c[:n]
		}
		return c
	}
	selected := func() int {
		key := b.Selected()
		for i, d := range b.Days() {
			if d.Key == key {
				return i
			}
		}
		return -1
	}
	peak := func() float64 { return float64(Peak(counts()...)) }
	values := func(chosen bool) func() []float64 {
		return func() []float64 {
			c, s, p := counts(), selected(), peak()
			out := make([]float64, len(c))
			for i, v := range c {
				if (i == s) == chosen {
					out[i] = stub(float64(v), p)
				} else {
					out[i] = nan
				}
			}
			return out
		}
	}
	var labels func() []string
	if b.ShowValues {
		labels = func() []string {
			c := counts()
			out := make([]string, len(c))
			for i, v := range c {
				out[i] = strconv.FormatInt(v, 10)
			}
			return out
		}
	}
	tip := plot.Corners{TopLeft: 3, TopRight: 3, BottomLeft: 1, BottomRight: 1}
	height := b.Height
	if height == 0 {
		height = 145
	}
	chart := plot.Plot{
		Count:   func() int { return len(counts()) },
		XScale:  columns(0.2),
		YScale:  func() plot.Scale { return plot.LinearScale(0, peak()) },
		NoHover: true,
		Style:   fill,
		Children: []core.Node{
			plot.Bar{Value: values(false), Corners: tip, Label: labels,
				LabelStyleFunc: func() core.Style {
					return core.Style{FontSize: 10, Color: colors.Muted(), Padding: core.Edges{Bottom: 3}}
				},
				StyleFunc: func() core.Style {
					opacity := float32(0.85)
					if selected() >= 0 {
						opacity = 0.4
					}
					return core.Style{Fill: core.PaintColor(colors.Accent().Faded(opacity))}
				}},
			plot.Bar{Value: values(true), Corners: tip, Label: labels,
				LabelStyleFunc: func() core.Style {
					return core.Style{FontSize: 10, Color: colors.Muted(), Padding: core.Edges{Bottom: 3}}
				},
				StyleFunc: func() core.Style { return core.Style{Fill: core.PaintColor(Selected)} }},
			reference(cx, func() float64 { return RecordedAverage(counts()) }),
		},
	}
	presses := core.Dynamic(func(cx *core.Scope) core.Node {
		days, c := b.Days(), counts()
		children := make([]core.Node, len(days))
		for i, d := range days {
			var n int64
			if i < len(c) {
				n = c[i]
			}
			label := ""
			if b.ColumnLabel != nil {
				label = b.ColumnLabel(d, n)
			}
			children[i] = ui.Press{Scale: 1, Label: label, TestID: testID(b.TestID, d.Key),
				Selected: func() bool { return b.Selected() == d.Key },
				OnPress: func() {
					if b.OnSelect != nil {
						b.OnSelect(d.Key)
					}
				},
				Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Height: core.Pct(100)}}
		}
		return core.View{Style: fill.Merge(core.Style{Direction: core.Row}), Children: children}
	})
	return core.View{TestID: b.TestID, Style: core.Style{Height: core.Pt(height), Margin: core.Edges{Top: 12}},
		Children: []core.Node{chart, presses}}
}

func testID(base, part string) string {
	if base == "" {
		return ""
	}
	return base + "-" + part
}

// Speed is the speed per active minute of each day as a line that lifts at days not measured, on a scale that starts near the slowest speed with its two ends written inside the chart, the average dashed and the chosen day's point orange (SpeedTrend).
type Speed struct {
	Days func() []Day
	// Speeds is one value per day, NaN where the day was not measured long enough.
	Speeds   func() []float64
	Average  func() float64
	Selected func() string
	Label    func() string
	Height   core.Points
	TestID   string
}

// Render implements core.Node.
func (s Speed) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	known := func() []float64 {
		var out []float64
		for _, v := range s.Speeds() {
			if !math.IsNaN(v) {
				out = append(out, v)
			}
		}
		return out
	}
	span := func() (float64, float64) { return SpeedRange(known(), s.Average()) }
	height := s.Height
	if height == 0 {
		height = 120
	}
	dot := func(values func() []float64, size core.Points, color func() core.Color) core.Node {
		return plot.Dot{Value: values, R: size / 2, StyleFunc: func() core.Style {
			return core.Style{Fill: core.PaintColor(color()), Stroke: core.PaintColor(colors.Surface()), StrokeWidth: 2}
		}}
	}
	lines := core.Dynamic(func(cx *core.Scope) core.Node {
		speeds := s.Speeds()
		dotted := Dotted(speeds, len(s.Days()))
		var marks core.Group
		for _, seg := range Segments(speeds) {
			y := make([]float64, len(speeds))
			for i := range y {
				y[i] = nan
				if i >= seg[0] && i < seg[1] {
					y[i] = speeds[i]
				}
			}
			marks = append(marks, plot.Line{Y: func() []float64 { return y }, Curve: plot.CurveLinear,
				StyleFunc: func() core.Style { return core.Style{Stroke: core.PaintColor(colors.Accent()), StrokeWidth: 2} }})
		}
		points := make([]float64, len(speeds))
		for i := range points {
			points[i] = nan
			if dotted[i] {
				points[i] = speeds[i]
			}
		}
		marks = append(marks, dot(func() []float64 { return points }, 7, colors.Accent))
		return marks
	})
	chosen := func() []float64 {
		speeds, key := s.Speeds(), s.Selected()
		out := make([]float64, len(speeds))
		for i, d := range s.Days() {
			if i >= len(out) {
				break
			}
			out[i] = nan
			if d.Key == key {
				out[i] = speeds[i]
			}
		}
		return out
	}
	chart := plot.Plot{
		Count:   func() int { return len(s.Days()) },
		XScale:  columns(0.2),
		YScale:  func() plot.Scale { top, bottom := span(); return plot.LinearScale(bottom, top) },
		NoHover: true,
		Style:   fill,
		Children: []core.Node{
			reference(cx, s.Average),
			lines,
			dot(chosen, 10, func() core.Color { return Selected }),
		},
	}
	edge := func(text func() string, style core.Style) core.Node {
		t := ui.Textf(text, 10, ui.Regular, colors.Muted)
		t.Style = t.Style.Merge(style).Merge(core.Style{Position: core.Absolute, Left: core.Pt(0), FontVariant: core.FontTabularNums})
		return t
	}
	return core.View{TestID: s.TestID, Role: core.RoleImage, Accessible: true, LabelFunc: s.Label,
		Style:     core.Style{Height: core.Pt(height), Margin: core.Edges{Top: 12}, Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Border()} },
		Children: []core.Node{
			edge(func() string { top, _ := span(); return strconv.FormatFloat(top, 'f', 0, 64) }, core.Style{Top: core.Pt(0)}),
			edge(func() string { _, bottom := span(); return strconv.FormatFloat(bottom, 'f', 0, 64) }, core.Style{Bottom: core.Pt(4)}),
			chart,
		}}
}

// Hours is today's characters per local hour as bars, with the usual day's hours, when known, as a neutral line on the same scale (StatisticsHourlyBars).
type Hours struct {
	Hours func() []int64
	// Usual is the mean of each hour over the earlier days, nil when there is none.
	Usual       func() []float64
	Label       func() string
	ColumnLabel func(hour int, count int64) string
	TestID      string
}

// Render implements core.Node.
func (h Hours) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	peak := func() float64 {
		p := float64(Peak(h.Hours()...))
		if h.Usual != nil {
			for _, v := range h.Usual() {
				p = math.Max(p, v)
			}
		}
		return p
	}
	bars := func(zero bool) func() []float64 {
		return func() []float64 {
			hours, p := h.Hours(), peak()
			out := make([]float64, len(hours))
			for i, v := range hours {
				out[i] = nan
				if (v == 0) == zero {
					out[i] = stub(float64(v), p)
				}
			}
			return out
		}
	}
	tip := plot.Corners{TopLeft: 3, TopRight: 3, BottomLeft: 1, BottomRight: 1}
	children := []core.Node{
		plot.Bar{Value: bars(true), Corners: tip, StyleFunc: func() core.Style {
			return core.Style{Fill: core.PaintColor(colors.Accent().Faded(0.25))}
		}},
		plot.Bar{Value: bars(false), Corners: tip, StyleFunc: func() core.Style {
			return core.Style{Fill: core.PaintColor(colors.Accent().Faded(0.85))}
		}},
	}
	if h.Usual != nil {
		children = append(children, plot.Line{Y: h.Usual, Curve: plot.CurveLinear, StyleFunc: func() core.Style {
			return core.Style{Stroke: core.PaintColor(colors.Muted()), StrokeWidth: 1.5}
		}})
	}
	chart := plot.Plot{
		Count:    func() int { return len(h.Hours()) },
		XScale:   columns(0.2),
		YScale:   func() plot.Scale { return plot.LinearScale(0, peak()) },
		NoHover:  true,
		Style:    fill,
		Children: children,
	}
	return core.View{TestID: h.TestID, Role: core.RoleImage, Accessible: true, LabelFunc: h.Label,
		Style: core.Style{Height: core.Pt(110), Margin: core.Edges{Top: 12}}, Children: []core.Node{chart}}
}

// Trend is the phone's daily trend: the counts as a filled area, the line over it the counts themselves or, over more than 120 days, their seven-day average, the average of the days with input dashed and the chosen day marked (StatisticsTrendLine).
type Trend struct {
	Days     func() []Day
	Counts   func() []int64
	Selected func() string
	Label    func() string
	TestID   string
}

// Render implements core.Node.
func (t Trend) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	floats := func() []float64 {
		c := t.Counts()
		out := make([]float64, len(c))
		for i, v := range c {
			out[i] = float64(v)
		}
		return out
	}
	line := func() []float64 {
		if c := t.Counts(); len(c) > 120 {
			return SevenDayAverage(c)
		}
		return floats()
	}
	peak := func() float64 {
		p := float64(Peak(t.Counts()...))
		for _, v := range line() {
			p = math.Max(p, v)
		}
		return p
	}
	chosen := func() []float64 {
		values, key := floats(), t.Selected()
		out := make([]float64, len(values))
		for i, d := range t.Days() {
			if i >= len(out) {
				break
			}
			out[i] = nan
			if d.Key == key {
				out[i] = values[i]
			}
		}
		return out
	}
	chart := plot.Plot{
		Count: func() int { return len(t.Counts()) },
		// The top of the scale leaves an eighth of the height free over the peak, as the line's 88% of the box does.
		YScale:  func() plot.Scale { return plot.LinearScale(0, peak()/0.88) },
		NoHover: true,
		Style:   fill,
		Children: []core.Node{
			plot.Area{Y1: floats, Curve: plot.CurveLinear, StyleFunc: func() core.Style {
				return core.Style{Fill: core.PaintColor(colors.Accent().Faded(0.18))}
			}},
			reference(cx, func() float64 { return RecordedAverage(t.Counts()) }),
			plot.Line{Y: line, Curve: plot.CurveLinear, StyleFunc: func() core.Style {
				return core.Style{Stroke: core.PaintColor(colors.Accent()), StrokeWidth: 1.5}
			}},
			plot.Dot{Value: chosen, R: 4.5, StyleFunc: func() core.Style {
				return core.Style{Fill: core.PaintColor(Selected), Stroke: core.PaintColor(colors.Surface()), StrokeWidth: 1.5}
			}},
		},
	}
	return core.View{TestID: t.TestID, Role: core.RoleImage, Accessible: true, LabelFunc: t.Label,
		Style: core.Style{Height: core.Pt(170), Margin: core.Edges{Top: 12}}, Children: []core.Node{chart}}
}

// Slice is one part of a donut.
type Slice struct {
	Count int64
	Color core.Color
}

// donutInner is the hole's share of the radius: the ring is 13 of the outer 50.
const donutInner = 37.0 / 50.0

// Donut is the shares of the slices with a count as a ring, clockwise from 12 o'clock in their order, each at least a few degrees wide with a gap of the card's color between them, and Center over the hole (statistics-distributions.tsx ShapeChart).
type Donut struct {
	Slices func() []Slice
	Label  string
	Center core.Node
	Size   core.Points
	TestID string
}

// Render implements core.Node.
func (d Donut) Render(cx *core.Scope) core.Node {
	visible := func() []Slice {
		var out []Slice
		for _, s := range d.Slices() {
			if s.Count > 0 {
				out = append(out, s)
			}
		}
		return out
	}
	size := d.Size
	if size == 0 {
		size = 190
	}
	sweeps := func() []float64 {
		v := visible()
		counts := make([]int64, len(v))
		for i, s := range v {
			counts[i] = s.Count
		}
		return Sweeps(counts)
	}
	ring := plot.Pie{
		Value:       sweeps,
		InnerRadius: func() core.Length { return core.Pct(donutInner * 100) },
		// A gap about 2 points wide on a 190-point ring; a lone slice is a whole ring without one.
		PadAngle: func() float32 {
			if len(visible()) <= 1 {
				return 0
			}
			return 0.022
		},
		SliceStyleOf: func(row int) core.Style {
			v := visible()
			if row < 0 || row >= len(v) {
				return core.Style{}
			}
			return core.Style{Fill: core.PaintColor(v[row].Color)}
		},
	}
	chart := plot.Plot{Count: func() int { return len(visible()) }, NoHover: true, Style: fill, Children: []core.Node{ring}}
	children := []core.Node{chart}
	if d.Center != nil {
		children = append(children, core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}),
			PointerEvents: core.PointerEventsNone, Children: []core.Node{d.Center}})
	}
	return core.View{TestID: d.TestID, Role: core.RoleImage, Accessible: true, Label: d.Label,
		Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), AlignSelf: core.AlignCenter, FlexShrink: 0}, Children: children}
}

// Rank is one row of a ranked bar list.
type Rank struct {
	ID    string
	Title string
	Count int64
	// Label is what the row is announced as.
	Label string
}

// Ranks lists rows as name, a bar against the largest count, the count and its share of Total, the columns aligned across rows (statistics-distributions.tsx rank variant and CandidateRanks).
type Ranks struct {
	Rows  []Rank
	Total int64
	// Color is the bars' color; the accent without it.
	Color  func() core.Color
	Label  string
	TestID string
}

// Render implements core.Node.
func (r Ranks) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	color := r.Color
	if color == nil {
		color = colors.Accent
	}
	var peak int64 = 1
	for _, row := range r.Rows {
		peak = max(peak, row.Count)
	}
	rows := make([]core.Node, len(r.Rows))
	for i, row := range r.Rows {
		share := float32(row.Count) / float32(peak) * 100
		title := ui.Text(row.Title, 12, ui.Regular, colors.Text)
		title.MaxLines = 1
		title.Style = title.Style.Merge(core.Style{Width: core.Pt(96), FlexShrink: 0})
		count := ui.Text(Number(row.Count), 12, ui.Medium, colors.Muted)
		count.Style = count.Style.Merge(core.Style{Width: core.Pt(72), TextAlign: core.TextAlignRight, FontVariant: core.FontTabularNums, FlexShrink: 0})
		pct := ui.Text(Percent(row.Count, r.Total), 12, ui.Regular, colors.Faint)
		pct.Style = pct.Style.Merge(core.Style{Width: core.Pt(48), TextAlign: core.TextAlignRight, FontVariant: core.FontTabularNums, FlexShrink: 0})
		track := core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(80), Height: core.Pt(11), CornerRadius: 5.5, Overflow: core.Hidden},
			StyleFunc: func() core.Style { return core.Style{Background: colors.Inset()} },
			Children: []core.Node{core.View{Style: core.Style{Width: core.Pct(share), Height: core.Pct(100), CornerRadius: 5.5},
				StyleFunc: func() core.Style { return core.Style{Background: color()} }}}}
		rows[i] = core.View{TestID: testID(r.TestID, row.ID), Accessible: true, Label: row.Label,
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9},
			Children: []core.Node{title, track, count, pct}}
	}
	return core.View{TestID: r.TestID, Role: core.RoleImage, Label: r.Label,
		Style: core.Style{Gap: 11, Margin: core.Edges{Top: 16, Bottom: 18}}, Children: rows}
}
