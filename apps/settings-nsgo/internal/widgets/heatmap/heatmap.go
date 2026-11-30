package heatmap

import (
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/chart"
	"msime/settings-nsgo/internal/widgets/heatmap/locales"
)

const (
	cell    core.Points = 14
	cellGap core.Points = 3
	// rowLabels is the width of the weekday labels' column.
	rowLabels core.Points = 18
)

// Calendar is the last year of characters per day, a column of seven days per week from Monday with the months over the weeks they start in and 一, 三, 五 beside the rows; each past day is a button choosing it, the chosen one outlined (StatisticsHeatmap). It scrolls sideways when the page is narrower than the year.
type Calendar struct {
	Days     func() map[string]int64
	Today    func() time.Time
	Selected func() string
	OnSelect func(key string)
	TestID   string
}

// Render implements core.Node.
func (c Calendar) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	shades := make([]func() core.Color, Levels)
	for i := range shades {
		shades[i] = chart.Shade(cx, i)
	}
	label := func(text string, width core.Points, align core.TextAlign) core.Node {
		t := ui.Text(text, 9, ui.Regular, colors.Muted)
		t.MaxLines = 1
		t.Style = t.Style.Merge(core.Style{Width: core.Pt(width), Height: core.Pt(cell), LineHeight: cell, TextAlign: align})
		return t
	}
	grid := core.Dynamic(func(cx *core.Scope) core.Node {
		weeks := Weeks(c.Days(), c.Today())
		maximum := Maximum(weeks)
		months := MonthLabels(weeks)
		head := []core.Node{core.View{Style: core.Style{Width: core.Pt(rowLabels), FlexShrink: 0}}}
		for _, m := range months {
			t := ui.Text(m, 9, ui.Regular, colors.Muted)
			t.MaxLines = 1
			// A label may run past its narrow column over the next weeks, as the month names do.
			t.Style = t.Style.Merge(core.Style{Width: core.Pt(cell), Margin: core.Edges{Right: cellGap}, Overflow: core.Visible})
			head = append(head, core.View{Style: core.Style{Width: core.Pt(cell), Margin: core.Edges{Right: cellGap}, Overflow: core.Visible},
				Children: []core.Node{t}})
		}
		weekdays := core.View{Style: core.Style{Width: core.Pt(rowLabels), Gap: cellGap, FlexShrink: 0}, Children: []core.Node{
			label(locales.Monday(cx), rowLabels, core.TextAlignRight), label("", rowLabels, core.TextAlignRight),
			label(locales.Wednesday(cx), rowLabels, core.TextAlignRight), label("", rowLabels, core.TextAlignRight),
			label(locales.Friday(cx), rowLabels, core.TextAlignRight), label("", rowLabels, core.TextAlignRight),
			label("", rowLabels, core.TextAlignRight),
		}}
		columns := []core.Node{}
		for _, week := range weeks {
			days := make([]core.Node, len(week))
			for i, d := range week {
				if d.Future {
					days[i] = core.View{Style: core.Style{Width: core.Pt(cell), Height: core.Pt(cell)}}
					continue
				}
				shade := shades[Level(d.Count, maximum)]
				days[i] = ui.Press{Scale: 1, TestID: testID(c.TestID, d.Key),
					Label:    locales.DayLabel(cx, d.Label, strconv.FormatInt(d.Count, 10)),
					Selected: func() bool { return c.Selected() == d.Key },
					OnPress: func() {
						if c.OnSelect != nil {
							c.OnSelect(d.Key)
						}
					},
					Style: core.Style{Width: core.Pt(cell), Height: core.Pt(cell), CornerRadius: 3},
					StyleFunc: func() core.Style {
						s := core.Style{Background: shade()}
						if c.Selected() == d.Key {
							s.OutlineWidth, s.OutlineOffset, s.OutlineColor = 2, 1, chart.Selected
						}
						return s
					}}
			}
			columns = append(columns, core.View{Style: core.Style{Gap: cellGap}, Children: days})
		}
		body := core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
			weekdays, core.View{Role: core.RoleGrid, Style: core.Style{Direction: core.Row, Gap: cellGap}, Children: columns},
		}}
		return core.View{Style: core.Style{Gap: 2, Padding: core.Edges{Bottom: 4}}, Children: []core.Node{
			core.View{Accessible: false, Style: core.Style{Direction: core.Row, Height: core.Pt(16), AlignItems: core.AlignEnd}, Children: head},
			body,
		}}
	})
	return core.View{TestID: c.TestID, Role: core.RoleGroup, Label: locales.CalendarLabel(cx), Style: core.Style{Margin: core.Edges{Top: 8}},
		Children: []core.Node{
			ui.ScrollView{Horizontal: true, Children: []core.Node{grid}},
			chart.Legend(cx, locales.Few(cx), locales.Many(cx)),
		}}
}

func testID(base, part string) string {
	if base == "" {
		return ""
	}
	return base + "-" + part
}

// Keyboard is the key presses of a scope on the chosen keyboard: the drawn rows, the nine-key grid when it was used, the keys the layout has no place for, the shade legend and the five most pressed keys (KeyboardHeatmap). It draws nothing when the model has no presses; the page says so instead.
type Keyboard struct {
	Model  func() Model
	Mobile bool
	TestID string
}

// Render implements core.Node.
func (k Keyboard) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	shades := make([]func() core.Color, Levels)
	for i := range shades {
		shades[i] = chart.Shade(cx, i)
	}
	keyHeight := core.Points(36)
	if k.Mobile {
		keyHeight = 32
	}
	rows := func(cx *core.Scope, rows [][]Key, maximum int64, width core.Length, id string) core.Node {
		nodes := make([]core.Node, len(rows))
		for i, r := range rows {
			keys := make([]core.Node, len(r))
			for j, key := range r {
				grow := float32(key.Weight)
				if key.Code == "" {
					keys[j] = core.View{Style: core.Style{FlexGrow: grow, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}}
					continue
				}
				level := Level(key.Count, maximum)
				shade := shades[level]
				text := ui.Text(key.Label, 11, ui.Regular, colors.Muted)
				if level >= 3 {
					text = ui.Text(key.Label, 11, ui.Regular, colors.OnAccent)
				}
				text.MaxLines = 1
				text.Style = text.Style.Merge(core.Style{Padding: core.Symmetric(0, 2)})
				keys[j] = core.View{TestID: testID(id, key.Code), Accessible: true, Role: core.RoleImage,
					Label: locales.KeyCount(cx, key.Name, chart.Number(key.Count)),
					Style: core.Style{FlexGrow: grow, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Height: core.Pt(keyHeight), CornerRadius: 5,
						BorderWidth: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Overflow: core.Hidden},
					StyleFunc: func() core.Style { return core.Style{Background: shade(), BorderColor: colors.Border()} },
					Children:  []core.Node{text}}
			}
			nodes[i] = core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: keys}
		}
		return core.View{Style: core.Style{Gap: 4, Width: width, AlignSelf: core.AlignCenter, Margin: core.Edges{Top: 12}}, Children: nodes}
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		m := k.Model()
		children := []core.Node{rows(cx, m.Rows, m.Maximum, core.Pct(100), k.TestID+"-key")}
		if m.NineRows != nil {
			children = append(children, core.View{Role: core.RoleGroup, Label: locales.NineGridLabel(cx), Style: core.Style{Margin: core.Edges{Top: 14}},
				Children: []core.Node{
					ui.Text(locales.NineGrid(cx), 12, ui.Regular, colors.Muted),
					rows(cx, m.NineRows, m.Maximum, core.Pt(260), k.TestID+"-nine"),
				}})
		}
		if len(m.Others) > 0 {
			chips := make([]core.Node, len(m.Others))
			for i, o := range m.Others {
				shade := shades[Level(o.Count, m.Maximum)]
				count := ui.Text(chart.Number(o.Count), 12, ui.Medium, colors.Muted)
				count.Style = count.Style.Merge(core.Style{FontVariant: core.FontTabularNums})
				chips[i] = core.View{TestID: testID(k.TestID+"-other", o.Code), Accessible: true, Label: locales.KeyCount(cx, o.Label, chart.Number(o.Count)),
					Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(4, 8), CornerRadius: 5, BorderWidth: 1},
					StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Border()} },
					Children: []core.Node{
						core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 2}, StyleFunc: func() core.Style { return core.Style{Background: shade()} }},
						ui.Text(o.Label, 12, ui.Regular, colors.Text), count,
					}}
			}
			children = append(children, core.View{Style: core.Style{Margin: core.Edges{Top: 14}, Gap: 8}, Children: []core.Node{
				ui.Text(locales.OtherKeys(cx), 12, ui.Regular, colors.Muted),
				core.View{Role: core.RoleGroup, Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: chips},
			}})
		}
		children = append(children, chart.Legend(cx, locales.Few(cx), locales.Many(cx)))
		top := make([]core.Node, len(m.Top))
		for i, t := range m.Top {
			rank := ui.Text(strconv.Itoa(i+1), 12, ui.Regular, colors.Muted)
			rank.Style = rank.Style.Merge(core.Style{Width: core.Pt(16), TextAlign: core.TextAlignRight, FontVariant: core.FontTabularNums})
			name := ui.Text(t.Label, 12, ui.Regular, colors.Text)
			name.MaxLines = 1
			name.Style = name.Style.Merge(core.Style{FlexGrow: 1, FlexShrink: 1})
			count := ui.Text(locales.Times(cx, chart.Number(t.Count)), 12, ui.Medium, colors.Muted)
			count.Style = count.Style.Merge(core.Style{FontVariant: core.FontTabularNums})
			top[i] = core.View{TestID: testID(k.TestID+"-top", t.Code), Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{rank, name, count}}
		}
		children = append(children, core.View{Role: core.RoleGroup, Label: locales.TopKeys(cx), Style: core.Style{Gap: 6, Margin: core.Edges{Top: 14}}, Children: top})
		return core.View{TestID: k.TestID, Role: core.RoleGroup, Label: locales.KeyboardLabel(cx), Children: children}
	})
}
