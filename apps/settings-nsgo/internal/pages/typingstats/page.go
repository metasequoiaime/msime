// Package typingstats is the 打字统计 settings page (route settings:typing-statistics), ported from typing-statistics.tsx and its parts: the overview, the key heatmap, the daily trend with today's hours, the speed line, the calendar and the daily table, the character, mode and scheme distributions, the candidate positions, the recording switch, automatic clean-up, 上传到云端, the data folder and reset. Every number comes from typing_statistics' status; the page only derives what the React page derived. Phones get the phone's arrangement (a trend line and calendar, an options menu) behind the native authentication gate.
//
// The HarmonyOS summary look of the React page is not ported: NSGo has no HarmonyOS target.
package typingstats

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/typingstats/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/chart"
	"msime/settings-nsgo/internal/widgets/heatmap"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ID is the page's route id.
const ID = "typing-statistics"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.ChartColumn, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Content tabs.
const (
	TabKeys   = "keys"
	TabTrend  = "trend"
	TabKind   = "kind"
	TabMode   = "mode"
	TabScheme = "scheme"
	TabRanks  = "ranks"
)

// desktopTrendDays is how many days the desktop trend bars cover.
const desktopTrendDays = 30

// New builds the page; on phones the content waits behind the authentication gate.
func New(cx *core.Scope) core.Node {
	env := hostenv.Use(cx)
	if env.Mobile {
		return Gate{Prompt: locales.GatePrompt(cx), Reason: locales.GateReason(cx), TestID: "statistics-gate", Content: content}
	}
	return content(cx)
}

// page is what the views read.
type page struct {
	cx           *core.Scope
	s            *stats
	platform     string
	mobile       bool
	aiGeneration bool
	upload       *uploadModel
	selected     *core.Signal[string]
	tab          *core.Signal[string]
	confirming   *core.Signal[bool]
}

func content(cx *core.Scope) core.Node {
	client := rust.Use(cx)
	paths := hostenv.UsePaths(cx)
	env := hostenv.Use(cx)
	c := caps.Use(cx)
	if client == nil || paths.PreferencesDirectory == "" {
		return core.View{}
	}
	p := &page{cx: cx, s: newStats(cx, client, paths.PreferencesDirectory), platform: c.Platform, mobile: env.Mobile,
		aiGeneration: c.Bool("ai_generation", true), selected: core.NewSignal(cx, ""), tab: core.NewSignal(cx, TabKeys),
		confirming: core.NewSignal(cx, false)}
	if u, ok := p.uploader(client, c, paths, env); ok {
		p.upload = newUpload(cx, u)
	}
	return core.View{TestID: "typing-statistics", Style: core.Style{Gap: 16}, Children: []core.Node{
		p.resetDialog(cx),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if p.s.status.Get() == nil {
				return p.loading(cx)
			}
			return p.loaded(cx)
		}),
	}}
}

// uploader is 上传到云端's target where the host can sign in: the account directory on desktop, the injected session store on phones.
func (p *page) uploader(client *rust.Client, host caps.Caps, paths hostenv.Paths, env hostenv.Env) (uploader, bool) {
	if !client.Has(MethodAccount) {
		return uploader{}, false
	}
	u := uploader{client: client, host: host, statistics: paths.PreferencesDirectory, platform: p.platform, today: func() string { return DayKey(p.cx.WallTime()) }}
	switch {
	case env.Mobile && env.SessionStore != 0:
		return u, true
	case !env.Mobile && paths.AccountDirectory != "":
		u.account = paths.AccountDirectory
		return u, true
	}
	return uploader{}, false
}

func (p *page) uploading() bool { return p.upload != nil && p.upload.enabled() }

func (p *page) loading(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if e := p.s.err.Get(); e != "" {
			t := ui.Text(e, 13, ui.Regular, colors.Danger)
			t.Role, t.TestID = core.RoleAlert, "statistics-error"
			return t
		}
		t := ui.Text(locales.Loading(cx), 13, ui.Regular, colors.Muted)
		t.TestID = "statistics-loading"
		return t
	})
}

// statistics is the status's statistics, tracked; call it only once the status is loaded.
func (p *page) statistics() Statistics { return p.s.status.Get().Statistics }

// trendDays are the trend's days: the last 30 on desktop, from the first record on phones.
func (p *page) trendDays() []chart.Day {
	// Tracking today rebuilds the days after midnight; the wall clock gives the date they end on.
	p.s.today.Get()
	now := p.cx.WallTime()
	if p.mobile {
		return RecentDays(MobileTrendLength(p.statistics().Days, now), now)
	}
	return RecentDays(desktopTrendDays, now)
}

// scope is the chosen day, nil for the whole history.
func (p *page) scope() []string {
	if d := p.selected.Get(); d != "" {
		return []string{d}
	}
	return nil
}

func (p *page) selectedLabel() string {
	d := p.selected.Get()
	if d == "" {
		return ""
	}
	for _, day := range p.trendDays() {
		if day.Key == d {
			return day.Label
		}
	}
	return DayLabel(d)
}

func (p *page) toggleDay(key string) {
	if p.selected.GetUntracked() == key {
		p.selected.Set("")
	} else {
		p.selected.Set(key)
	}
}

func (p *page) loaded(cx *core.Scope) core.Node {
	nodes := []core.Node{
		core.Show{When: func() bool { return p.s.err.Get() != "" }, Then: func(cx *core.Scope) core.Node {
			t := ui.Textf(p.s.err.Get, 13, ui.Regular, ui.ColorsOf(cx).Danger)
			t.Role, t.TestID = core.RoleAlert, "statistics-error"
			return t
		}},
	}
	if p.mobile {
		nodes = append(nodes, p.optionsMenu(cx))
	}
	nodes = append(nodes,
		core.Show{When: func() bool { return !p.statistics().Enabled }, Then: p.disabledCard},
		p.overview(cx),
		p.tabs(cx),
		core.Dynamic(func(cx *core.Scope) core.Node { return p.tabContent(cx, p.tab.Get()) }),
	)
	if p.mobile {
		nodes = append(nodes, p.mobileFooter(cx))
	} else {
		nodes = append(nodes, p.settings(cx))
	}
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node { return p.availability(cx) }))
	return core.View{Style: core.Style{Gap: 16}, Children: nodes}
}

// card is a titled block of the page, with the title's "?" holding help.
func card(cx *core.Scope, id string, title func() string, help []string, children ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	heading := ui.Textf(title, 14, ui.Medium, colors.Text)
	heading.Role = core.RoleHeader
	head := []core.Node{heading}
	if len(help) > 0 {
		head = append(head, row.Help{Title: core.Untracked(cx, title), Paragraphs: help, TestID: id + "-help"})
	}
	all := append([]core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: head}}, children...)
	return core.View{TestID: id, Style: core.Style{Padding: core.All(16), CornerRadius: ui.RadiusCard, BorderCurve: core.BorderCurveContinuous},
		StyleFunc: func() core.Style { return core.Style{Background: ui.Alpha(colors.Text(), 0.045)} }, Children: all}
}

func constant(s string) func() string { return func() string { return s } }

func text(cx *core.Scope, id string, content func() string, size core.Points, color func() core.Color) core.Node {
	t := ui.Textf(content, size, ui.Regular, color)
	t.TestID = id
	t.Style.LineHeight = size * 1.5
	return t
}

func (p *page) disabledCard(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return card(cx, "statistics-disabled", constant(locales.DisabledTitle(cx)), nil,
		core.View{Style: core.Style{Margin: core.Edges{Top: 8, Bottom: 10}}, Children: []core.Node{
			text(cx, "statistics-disabled-text", func() string {
				if p.uploading() {
					return locales.DisabledTextUploading(cx)
				}
				return locales.DisabledText(cx)
			}, 13, colors.Muted)}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			label := locales.Enable(cx)
			if p.s.busy.Get() {
				label = locales.Working(cx)
			}
			return core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{
				ui.Button{Text: label, Variant: ui.ButtonSecondary, TestID: "statistics-enable", Disabled: p.s.busy.Get,
					OnPress: func() { p.s.setEnabled(true) }}}}
		}))
}

// metric is one figure of the overview.
type metric struct {
	id, label, help, value, unit, aria, note string
}

func (p *page) metrics(cx *core.Scope) []metric {
	s := p.statistics()
	today := p.s.today.Get()
	a := ActivityOf(s, today)
	scope := p.scope()
	scopeTotal := s.Total
	if scope != nil {
		scopeTotal = 0
		for _, k := range scope {
			scopeTotal += s.Days[k]
		}
	}
	scopeTitle := locales.Cumulative(cx)
	if l := p.selectedLabel(); l != "" {
		scopeTitle = l
	}
	m := []metric{
		{id: "today", label: locales.TodayInput(cx), value: chart.Number(s.Days[today]), unit: locales.UnitCharacters(cx), aria: locales.TodayInputLabel(cx)},
		{id: "scope", label: scopeTitle, value: chart.Number(scopeTotal), unit: locales.UnitCharacters(cx), aria: locales.ScopeTotalLabel(cx),
			note: locales.SummaryNote(cx, chart.Number(chart.Round(a.AveragePerDay)), chart.Number(int64(a.RecordedDays)))},
		{id: "active", label: locales.TodayActive(cx), help: locales.TodayActiveHelp(cx), value: FormatActiveTime(a.TodayActiveMs), aria: locales.TodayActiveLabel(cx)},
		{id: "speed", label: locales.TodaySpeed(cx), value: chart.Number(chart.Round(a.TodaySpeed)), unit: locales.UnitSpeed(cx), aria: locales.TodaySpeedLabel(cx)},
		{id: "average", label: locales.AverageSpeed(cx), value: chart.Number(chart.Round(a.AverageSpeed)), unit: locales.UnitSpeed(cx), aria: locales.AverageSpeedLabel(cx)},
		{id: "streak", label: locales.Streak(cx), value: chart.Number(int64(a.CurrentStreak)), unit: locales.UnitDays(cx), aria: locales.StreakLabel(cx),
			note: locales.LongestNote(cx, chart.Number(int64(a.LongestStreak)))},
	}
	if a.BestDay != "" {
		m[0].note = locales.BestDayNote(cx, chart.Number(a.BestDayCharacters), DayLabel(a.BestDay))
	}
	if a.HasActivity {
		m[2].note = locales.ActiveTotal(cx, FormatActiveTime(a.TotalActiveMs))
	}
	if a.FastestDay != "" {
		m[3].note = locales.FastestNote(cx, chart.Number(chart.Round(a.FastestSpeed)), DayLabel(a.FastestDay))
	}
	return m
}

// bestLine is the line under the overview: the best day and the fastest day, in the Windows page's words.
func bestLine(cx *core.Scope, a Activity) string {
	line := locales.NoRecord(cx)
	if a.BestDay != "" {
		line = locales.Best(cx, DayLabel(a.BestDay), chart.Number(a.BestDayCharacters))
	}
	if a.FastestDay != "" {
		line += locales.FastestSuffix(cx, DayLabel(a.FastestDay), chart.Number(chart.Round(a.FastestSpeed)))
	}
	return line
}

// overview is the six figures in a three-column grid (two on a phone), the best-day line and what the speed counts.
func (p *page) overview(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	perRow := 3
	if p.mobile {
		perRow = 2
	}
	grid := core.Dynamic(func(cx *core.Scope) core.Node {
		ms := p.metrics(cx)
		var rows []core.Node
		for i := 0; i < len(ms); i += perRow {
			var cells []core.Node
			for _, m := range ms[i:min(i+perRow, len(ms))] {
				cells = append(cells, metricView(cx, m))
			}
			rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 24}, Children: cells})
		}
		return core.View{Role: core.RoleGroup, Label: locales.OverviewLabel(cx), Style: core.Style{Gap: 18}, Children: rows}
	})
	best := ui.Textf(func() string { return bestLine(cx, ActivityOf(p.statistics(), p.s.today.Get())) }, 11, ui.Regular, colors.Muted)
	best.TestID = "statistics-best"
	best.Style = best.Style.Merge(core.Style{TextAlign: core.TextAlignRight, Margin: core.Edges{Top: 14}})
	note := ui.Textf(func() string {
		if ActivityOf(p.statistics(), p.s.today.Get()).HasActivity {
			return locales.ActivityNote(cx)
		}
		return locales.ActivityMissing(cx)
	}, 11, ui.Regular, colors.Muted)
	note.TestID = "statistics-activity-note"
	note.Style.LineHeight = 18
	return core.View{TestID: "statistics-overview", Children: []core.Node{
		grid, best,
		core.View{Style: core.Style{Margin: core.Edges{Top: 16}, Padding: core.Edges{Top: 12}, Borders: core.Edges{Top: 1}},
			StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Border()} }, Children: []core.Node{note}},
	}}
}

func metricView(cx *core.Scope, m metric) core.Node {
	colors := ui.ColorsOf(cx)
	label := []core.Node{ui.Text(m.label, 12, ui.Regular, colors.Muted)}
	if m.help != "" {
		label = append(label, row.Help{Title: m.label, Paragraphs: []string{m.help}, TestID: "metric-" + m.id + "-help"})
	}
	value := ui.Text(m.value, 22, ui.Semibold, colors.Accent)
	value.Label, value.TestID = m.aria, "metric-"+m.id
	value.Style = value.Style.Merge(core.Style{FontVariant: core.FontTabularNums})
	figure := []core.Node{value}
	if m.unit != "" {
		figure = append(figure, ui.Text(m.unit, 12, ui.Regular, colors.Muted))
	}
	children := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: label},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 4, Wrap: core.Wrap}, Children: figure},
	}
	if m.note != "" {
		n := ui.Text(m.note, 11, ui.Regular, colors.Muted)
		n.TestID = "metric-" + m.id + "-note"
		n.Style.LineHeight = 17
		children = append(children, n)
	}
	return core.View{Style: core.Style{Gap: 4, FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, Children: children}
}

func (p *page) tabs(cx *core.Scope) core.Node {
	options := []ui.Option[string]{
		{Value: TabKeys, Label: locales.TabKeys(cx), TestID: "tab-" + TabKeys},
		{Value: TabTrend, Label: locales.TabTrend(cx), TestID: "tab-" + TabTrend},
		{Value: TabKind, Label: locales.TabKind(cx), TestID: "tab-" + TabKind},
		{Value: TabMode, Label: locales.TabMode(cx), TestID: "tab-" + TabMode},
		{Value: TabScheme, Label: locales.TabScheme(cx), TestID: "tab-" + TabScheme},
		{Value: TabRanks, Label: locales.TabRanks(cx), TestID: "tab-" + TabRanks},
	}
	return ui.Tabs[string]{Variant: ui.TabsSegmented, Equal: true, Options: options, Value: p.tab.Get, Label: locales.TabsLabel(cx), TestID: "statistics-tabs",
		OnChange: func(tab string) {
			p.tab.Set(tab)
			// On desktop the chosen day stays: its bar is under 趋势, and the other tabs are how its parts are seen. Phones start over.
			if p.mobile {
				p.selected.Set("")
			}
		}}
}

func (p *page) tabContent(cx *core.Scope, tab string) core.Node {
	switch tab {
	case TabTrend:
		return p.trendTab(cx)
	case TabKind, TabMode, TabScheme:
		return p.distribution(cx, tab)
	case TabRanks:
		return p.candidateRanks(cx)
	}
	return p.keys(cx)
}

func (p *page) trendTab(cx *core.Scope) core.Node {
	help := locales.TrendHelp(cx)
	if p.mobile {
		help = locales.TrendHelpMobile(cx)
	}
	counts := func() []int64 {
		days := p.trendDays()
		s := p.statistics()
		out := make([]int64, len(days))
		for i, d := range days {
			out[i] = s.Days[d.Key]
		}
		return out
	}
	trendNote := func() string {
		c := counts()
		var peak int64
		for _, v := range c {
			peak = max(peak, v)
		}
		note := locales.TrendNote(cx, chart.Number(peak))
		if avg := chart.RecordedAverage(c); avg > 0 {
			note += locales.TrendAverage(cx, chart.Number(chart.Round(avg)))
		}
		return note
	}
	trendTitle := func() string {
		n := len(p.trendDays())
		if p.mobile && n >= 360 {
			return locales.TrendTitleYear(cx)
		}
		return locales.TrendTitle(cx, strconv.Itoa(n))
	}
	trend := []core.Node{chart.Note(cx, trendNote, "trend-note")}
	if p.mobile {
		trend = append(trend,
			chart.Trend{Days: p.trendDays, Counts: counts, Selected: p.selected.Get, TestID: "trend-line", Label: func() string {
				if len(p.trendDays()) > 120 {
					return locales.TrendLineAverageLabel(cx)
				}
				return locales.TrendLineLabel(cx)
			}},
			p.axis(cx),
			chart.Note(cx, constant(locales.MobileHeatmapNote(cx)), "trend-heatmap-note"),
			heatmap.Calendar{Days: func() map[string]int64 { return p.statistics().Days }, Today: p.cx.WallTime, Selected: p.selected.Get,
				OnSelect: p.toggleDay, TestID: "calendar"},
		)
	} else {
		trend = append(trend,
			chart.Bars{Days: p.trendDays, Counts: counts, Selected: p.selected.Get, OnSelect: p.toggleDay, ShowValues: false, TestID: "trend",
				ColumnLabel: func(d chart.Day, n int64) string { return locales.DayColumn(cx, d.Label, strconv.FormatInt(n, 10)) }},
			p.axis(cx),
		)
	}
	trend = append(trend, core.Show{When: func() bool { return p.selected.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{AlignItems: core.AlignStart, Margin: core.Edges{Top: 10}}, Children: []core.Node{
			ui.Button{Text: locales.ClearSelection(cx), Variant: ui.ButtonSecondary, TestID: "clear-selection", OnPress: func() { p.selected.Set("") }}}}
	}})
	nodes := []core.Node{card(cx, "statistics-trend", trendTitle, []string{help}, trend...)}
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		a := ActivityOf(p.statistics(), p.s.today.Get())
		if a.TodayHours == nil {
			return core.View{}
		}
		return p.hours(cx)
	}))
	nodes = append(nodes, p.speed(cx))
	if !p.mobile {
		nodes = append(nodes,
			card(cx, "statistics-calendar", constant(locales.CalendarTitle(cx)), nil,
				chart.Note(cx, constant(locales.CalendarNote(cx)), "calendar-note"),
				heatmap.Calendar{Days: func() map[string]int64 { return p.statistics().Days }, Today: p.cx.WallTime, Selected: p.selected.Get,
					OnSelect: p.toggleDay, TestID: "calendar"}),
			p.details(cx))
	}
	return core.View{Style: core.Style{Gap: 16}, Children: nodes}
}

// axis writes the first and last day under a daily chart.
func (p *page) axis(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	end := func(last bool) func() string {
		return func() string {
			days := p.trendDays()
			if len(days) == 0 {
				return ""
			}
			if last {
				return days[len(days)-1].Label
			}
			return days[0].Label
		}
	}
	return core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, Margin: core.Edges{Top: 7}}, Children: []core.Node{
		ui.Textf(end(false), 12, ui.Regular, colors.Muted), ui.Textf(end(true), 12, ui.Regular, colors.Muted),
	}}
}

func (p *page) hours(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	today := func() []int64 { return ActivityOf(p.statistics(), p.s.today.Get()).TodayHours }
	usual := func() ([]float64, int) { return Usual(p.statistics().DailyHours, p.s.today.Get()) }
	note := func() string {
		h := today()
		var peak, total int64
		for _, v := range h {
			peak, total = max(peak, v), total+v
		}
		return locales.HoursNote(cx, chart.Number(peak), chart.Number(total))
	}
	days := core.Untracked(cx, func() int { _, d := usual(); return d })
	children := []core.Node{chart.Note(cx, note, "hours-note")}
	if days > 0 {
		children = append(children, core.View{Style: core.Style{Direction: core.Row, Gap: 16, AlignItems: core.AlignCenter, Margin: core.Edges{Top: 8}}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 2}, StyleFunc: func() core.Style { return core.Style{Background: colors.Accent()} }},
				ui.Text(locales.LegendToday(cx), 11, ui.Regular, colors.Muted)}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(14), Height: core.Pt(2), CornerRadius: 1}, StyleFunc: func() core.Style { return core.Style{Background: colors.Muted()} }},
				ui.Textf(func() string { _, d := usual(); return locales.LegendUsual(cx, chart.Number(int64(d))) }, 11, ui.Regular, colors.Muted)}},
		}})
	}
	var usualHours func() []float64
	if days > 0 {
		usualHours = func() []float64 { h, _ := usual(); return h }
	}
	children = append(children,
		chart.Hours{Hours: today, Usual: usualHours, TestID: "hours", Label: func() string {
			if days > 0 {
				return locales.HoursLabelUsual(cx)
			}
			return locales.HoursLabel(cx)
		}},
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, Margin: core.Edges{Top: 7}}, Children: []core.Node{
			ui.Text(locales.HourStart(cx), 12, ui.Regular, colors.Muted), ui.Text(locales.HourNoon(cx), 12, ui.Regular, colors.Muted),
			ui.Text(locales.HourEnd(cx), 12, ui.Regular, colors.Muted)}})
	return card(cx, "statistics-hours", constant(locales.HoursTitle(cx)), nil, children...)
}

func (p *page) speed(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	speeds := func() []float64 {
		days := p.trendDays()
		keys := make([]string, len(days))
		for i, d := range days {
			keys[i] = d.Key
		}
		return DailySpeeds(p.statistics(), keys)
	}
	average := func() float64 { return ActivityOf(p.statistics(), p.s.today.Get()).AverageSpeed }
	known := func() []float64 {
		var out []float64
		for _, v := range speeds() {
			if !math.IsNaN(v) {
				out = append(out, v)
			}
		}
		return out
	}
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		k := known()
		if len(k) == 0 {
			t := text(cx, "speed-empty", constant(locales.SpeedEmpty(cx)), 13, colors.Muted)
			return core.View{Style: core.Style{Margin: core.Edges{Top: 14}, AlignItems: core.AlignCenter}, Children: []core.Node{t}}
		}
		note := func() string {
			k := known()
			fast, slow := k[0], k[0]
			for _, v := range k {
				fast, slow = math.Max(fast, v), math.Min(slow, v)
			}
			return locales.SpeedNote(cx, chart.Number(chart.Round(fast)), chart.Number(chart.Round(slow)), chart.Number(chart.Round(average())), strconv.Itoa(len(k)))
		}
		return core.View{Children: []core.Node{
			chart.Note(cx, note, "speed-note"),
			chart.Speed{Days: p.trendDays, Speeds: speeds, Average: average, Selected: p.selected.Get, TestID: "speed",
				Label: func() string {
					return locales.SpeedLabel(cx, strconv.Itoa(len(known())), chart.Number(chart.Round(average())))
				}},
			p.axis(cx),
		}}
	})
	return card(cx, "statistics-speed", constant(locales.SpeedTitle(cx)), nil, body)
}

// details is the table of the last 30 recorded days.
func (p *page) details(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	widths := []core.Points{64, 64, 56, 56, 56, 56, 56, 72, 84}
	cellText := func(s string, i int, strong bool, color func() core.Color) core.Node {
		weight := ui.Regular
		if strong {
			weight = ui.Medium
		}
		t := ui.Text(s, 12, weight, color)
		align := core.TextAlignRight
		if i == 0 {
			align = core.TextAlignLeft
		}
		t.MaxLines = 1
		t.Style = t.Style.Merge(core.Style{Width: core.Pt(widths[i]), TextAlign: align, FontVariant: core.FontTabularNums, FlexShrink: 0, Padding: core.Symmetric(6, 8)})
		return t
	}
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		rows := DetailRows(p.statistics(), p.s.today.Get())
		if len(rows) == 0 {
			return core.View{Style: core.Style{Margin: core.Edges{Top: 14}, AlignItems: core.AlignCenter}, Children: []core.Node{
				text(cx, "details-empty", constant(locales.DistributionEmpty(cx)), 13, colors.Muted)}}
		}
		header := []string{locales.ColumnDate(cx), locales.ColumnTotal(cx), locales.ColumnHan(cx), locales.ColumnLatin(cx), locales.ColumnNumber(cx),
			locales.ColumnPunctuation(cx), locales.ColumnOther(cx), locales.ColumnActive(cx), locales.ColumnSpeed(cx)}
		head := make([]core.Node, len(header))
		for i, h := range header {
			c := cellText(h, i, true, colors.Muted)
			if t, ok := c.(core.Text); ok {
				t.Role = core.RoleColumnHeader
				c = t
			}
			head[i] = c
		}
		lines := []core.Node{core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: head}}
		for _, r := range rows {
			active, speed := "—", "—"
			if r.ActiveMs != nil {
				active = FormatActiveTime(*r.ActiveMs)
				speed = locales.SpeedCell(cx, chart.Number(chart.Round(r.Speed)))
			}
			cells := []core.Node{cellText(DayLabel(r.Key), 0, false, colors.Text), cellText(chart.Number(r.Total), 1, true, colors.Text)}
			for i, v := range []int64{r.Han, r.Latin, r.Number, r.Punct, r.Other} {
				cells = append(cells, cellText(chart.Number(v), i+2, false, colors.Muted))
			}
			cells = append(cells, cellText(active, 7, false, colors.Text), cellText(speed, 8, false, colors.Text))
			lines = append(lines, core.View{TestID: "details-" + r.Key, Role: core.RoleRow, Style: core.Style{Direction: core.Row, Borders: core.Edges{Top: 1}},
				StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Border()} }, Children: cells})
		}
		return ui.ScrollView{Horizontal: true, Style: core.Style{Margin: core.Edges{Top: 12}}, Children: []core.Node{
			core.View{Role: core.RoleTable, Label: locales.DetailsTitle(cx, strconv.Itoa(DetailDays)), Children: lines}}}
	})
	return card(cx, "statistics-details", constant(locales.DetailsTitle(cx, strconv.Itoa(DetailDays))),
		[]string{locales.DetailsHelp(cx, strconv.Itoa(DetailDays))}, body)
}

func (p *page) keys(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	model := func() heatmap.Model {
		return heatmap.NewModel(heatmap.ScopedKeys(p.statistics().DailyKeys, p.scope()), p.mobile, p.platform)
	}
	title := func() string {
		scope := locales.ScopeAll(cx)
		if l := p.selectedLabel(); l != "" {
			scope = l
		}
		return locales.KeysTitle(cx, scope)
	}
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		m := model()
		if m.Total == 0 {
			return core.View{Style: core.Style{Margin: core.Edges{Top: 14}, AlignItems: core.AlignCenter}, Children: []core.Node{
				text(cx, "keys-empty", constant(locales.KeysEmpty(cx)), 13, colors.Muted)}}
		}
		return core.View{Children: []core.Node{
			chart.Note(cx, constant(locales.KeysNote(cx, chart.Number(m.Total))), "keys-note"),
			heatmap.Keyboard{Model: func() heatmap.Model { return m }, Mobile: p.mobile, TestID: "keyboard"},
		}}
	})
	return card(cx, "statistics-keys", title, []string{locales.KeysHelp(cx)}, body)
}

func (p *page) distribution(cx *core.Scope, tab string) core.Node {
	colors := ui.ColorsOf(cx)
	var title string
	var help []string
	switch tab {
	case TabKind:
		title = locales.KindTitle(cx)
	case TabMode:
		title = locales.ModeTitle(cx)
		if p.aiGeneration {
			help = []string{locales.ModeHelp(cx)}
		} else {
			help = []string{locales.ModeHelpNoAi(cx)}
		}
	default:
		title = locales.SchemeTitle(cx)
		help = []string{locales.SchemeHelp(cx)}
	}
	slices := func() []Slice {
		characters, sources, modes := Distributions(Scoped(p.statistics(), p.scope()), p.aiGeneration)
		switch tab {
		case TabKind:
			return characters
		case TabMode:
			return modes
		}
		return sources
	}
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		all := slices()
		var total int64
		for _, s := range all {
			total += s.Count
		}
		if total == 0 {
			return core.View{Style: core.Style{Margin: core.Edges{Top: 14}, AlignItems: core.AlignCenter}, Children: []core.Node{
				text(cx, "distribution-empty", constant(locales.DistributionEmpty(cx)), 13, colors.Muted)}}
		}
		if tab == TabScheme {
			var ranked []Slice
			for _, s := range all {
				if s.Count > 0 {
					ranked = append(ranked, s)
				}
			}
			sortSlices(ranked)
			rows := make([]chart.Rank, len(ranked))
			for i, s := range ranked {
				rows[i] = chart.Rank{ID: s.ID, Title: s.Title, Count: s.Count,
					Label: locales.SliceLabel(cx, s.Title, strconv.FormatInt(s.Count, 10), chart.Percent(s.Count, total))}
			}
			return chart.Ranks{Rows: rows, Total: total, Label: locales.RankLabel(cx, title), TestID: "ranks-" + tab}
		}
		return donut(cx, tab, title, all, total, !p.mobile)
	})
	return card(cx, "statistics-"+tab, constant(title), help, body)
}

// sortSlices orders slices by count, most first, keeping the given order between equal counts.
func sortSlices(s []Slice) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j].Count > s[j-1].Count; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// donut is a distribution as a ring with the total inside and a legend of every kind (the history's unclassified only when it has some), beside the ring when there is room.
func donut(cx *core.Scope, tab, title string, all []Slice, total int64, wide bool) core.Node {
	colors := ui.ColorsOf(cx)
	center := core.View{Style: core.Style{AlignItems: core.AlignCenter}, Children: []core.Node{
		func() core.Node {
			t := ui.Text(chart.Number(total), 25, ui.Semibold, colors.Text)
			t.Style = t.Style.Merge(core.Style{FontVariant: core.FontTabularNums})
			t.TestID = "donut-total-" + tab
			return t
		}(),
		ui.Text(locales.UnitCharacters(cx), 11, ui.Regular, colors.Muted),
	}}
	ring := chart.Donut{Label: locales.DonutLabel(cx, title), Center: center, TestID: "donut-" + tab, Slices: func() []chart.Slice {
		out := make([]chart.Slice, len(all))
		for i, s := range all {
			out[i] = chart.Slice{Count: s.Count, Color: core.RGB(s.Color)}
		}
		return out
	}}
	var legend []core.Node
	for _, s := range all {
		if s.Count == 0 && s.ID == "unknown" {
			continue
		}
		color := core.RGB(s.Color)
		symbol := ui.Text(s.Symbol, 12, ui.Semibold, func() core.Color { return color })
		badge := core.View{Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 7, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Background: color.Faded(0.1)}, Children: []core.Node{symbol}}
		name := ui.Text(s.Title, 13, ui.Regular, colors.Text)
		name.Style = name.Style.Merge(core.Style{FlexGrow: 1, FlexShrink: 1})
		count := ui.Text(chart.Number(s.Count), 13, ui.Medium, colors.Text)
		count.Style = count.Style.Merge(core.Style{FontVariant: core.FontTabularNums})
		share := ui.Text(chart.Percent(s.Count, total), 12, ui.Regular, colors.Muted)
		share.Style = share.Style.Merge(core.Style{Width: core.Pt(58), TextAlign: core.TextAlignRight, FontVariant: core.FontTabularNums})
		legend = append(legend, core.View{TestID: "legend-" + tab + "-" + s.ID, Accessible: true,
			Label: locales.SliceLabel(cx, s.Title, strconv.FormatInt(s.Count, 10), chart.Percent(s.Count, total)),
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9}, Children: []core.Node{badge, name, count, share}})
	}
	list := core.View{Style: core.Style{Gap: 11, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: legend}
	direction := core.Column
	if wide {
		direction = core.Row
	}
	return core.View{Style: core.Style{Direction: direction, Gap: 28, AlignItems: core.AlignCenter, Margin: core.Edges{Top: 16}}, Children: []core.Node{ring, list}}
}

func (p *page) candidateRanks(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		ranks, total := SelectionTotal(p.statistics().Selections)
		beyond := total
		for _, r := range ranks {
			beyond -= r
		}
		rate := ui.Text(chart.Percent(ranks[0], total), 30, ui.Semibold, colors.Text)
		rate.Label, rate.TestID = locales.FirstRate(cx), "first-rate"
		rate.Style = rate.Style.Merge(core.Style{FontVariant: core.FontTabularNums})
		summary := locales.RanksNone(cx)
		if total > 0 {
			summary = locales.RanksTotal(cx, chart.Number(total))
		}
		sum := ui.Text(summary, 12, ui.Regular, colors.Muted)
		sum.TestID = "ranks-total"
		head := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 8, Margin: core.Edges{Top: 14, Bottom: 4}}, Children: []core.Node{
			rate, ui.Text(locales.FirstRate(cx), 13, ui.Regular, colors.Muted), core.View{Style: core.Style{FlexGrow: 1}}, sum}}
		if total == 0 {
			return core.View{Children: []core.Node{head, core.View{Style: core.Style{AlignItems: core.AlignCenter}, Children: []core.Node{
				text(cx, "ranks-empty", constant(locales.RanksEmpty(cx)), 13, colors.Muted)}}}}
		}
		var rows []chart.Rank
		for i, n := range ranks {
			label := locales.RankRow(cx, strconv.Itoa(i+1))
			rows = append(rows, chart.Rank{ID: "rank-" + strconv.Itoa(i+1), Title: label, Count: n,
				Label: locales.RankRowLabel(cx, label, strconv.FormatInt(n, 10), chart.Percent(n, total))})
		}
		beyondLabel := locales.RankBeyond(cx)
		rows = append(rows, chart.Rank{ID: "beyond", Title: beyondLabel, Count: beyond,
			Label: locales.RankRowLabel(cx, beyondLabel, strconv.FormatInt(beyond, 10), chart.Percent(beyond, total))})
		first := core.RGB(Palette(0))
		return core.View{Children: []core.Node{head, chart.Ranks{Rows: rows, Total: total, Label: locales.RanksChartLabel(cx), TestID: "candidate-ranks",
			Color: func() core.Color { return first }}}}
	})
	return card(cx, "statistics-ranks", constant(locales.RanksTitle(cx)), []string{locales.RanksHelp(cx)}, body)
}

// settings is the desktop's switches and actions under the charts.
func (p *page) settings(cx *core.Scope) core.Node {
	recordHelp := func() []string {
		detail := locales.RecordHelpLocal(cx)
		if p.uploading() {
			detail = locales.RecordHelpUploading(cx)
		}
		return []string{locales.RecordHelpOff(cx), detail}
	}
	rows := []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			return switchrow.Row{Title: locales.Record(cx), Help: recordHelp(), TestID: "record",
				Checked: func() bool { return p.statistics().Enabled }, Disabled: p.s.busy.Get, OnChange: p.s.setEnabled}
		}),
	}
	if p.upload != nil {
		rows = append(rows, p.upload.view(cx)...)
	}
	retention := map[Retention]string{"forever": locales.RetentionForever(cx), "30d": locales.Retention30d(cx), "90d": locales.Retention90d(cx),
		"180d": locales.Retention180d(cx), "365d": locales.Retention365d(cx)}
	options := make([]ui.Option[Retention], len(RetentionChoices))
	for i, r := range RetentionChoices {
		options[i] = ui.Option[Retention]{Value: r, Label: retention[r], TestID: "retention-" + string(r)}
	}
	rows = append(rows, selectrow.Row[Retention]{Title: locales.Retention(cx), Help: []string{locales.RetentionHelp(cx)}, TestID: "retention", Options: options,
		Value: func() Retention {
			r := p.statistics().Retention
			if _, ok := retention[r]; !ok {
				return "forever"
			}
			return r
		}, OnChange: p.s.setRetention, Disabled: p.s.busy.Get})
	shell := platform.Use(cx)
	actions := []core.Node{}
	if shell != nil && shell.Can(platform.CanOpenDirectory) {
		actions = append(actions, ui.Button{Text: locales.OpenDirectory(cx), Variant: ui.ButtonSecondary, TestID: "open-directory", Disabled: p.s.busy.Get,
			OnPress: p.s.openDirectory})
	}
	actions = append(actions, ui.Button{Text: locales.Reset(cx), Variant: ui.ButtonSecondary, Color: ui.ColorsOf(cx).Danger, TestID: "reset", Disabled: p.s.busy.Get,
		OnPress: func() { p.confirming.Set(true) }})
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 9, Padding: core.Symmetric(10, 12)}, Children: actions})
	return row.Group{TestID: "statistics-settings", Rows: rows}
}

// optionsMenu is the phone's ⋯ menu: the recording switch, a manual refresh and reset.
func (p *page) optionsMenu(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{AlignItems: core.AlignEnd}, Children: []core.Node{
		ui.Menu{Label: locales.Options(cx), TestID: "statistics-options",
			Trigger: ui.Button{Icon: lucide.Ellipsis, Label: locales.Options(cx), Variant: ui.ButtonSecondary},
			Children: []core.Node{
				ui.MenuItem{Text: locales.Record(cx), Checked: func() bool { return p.statistics().Enabled }, Disabled: p.s.busy.Get, TestID: "menu-record",
					OnSelect: func() { p.s.setEnabled(!core.Untracked(cx, p.statistics).Enabled) }},
				ui.MenuItem{Text: locales.Refresh(cx), Disabled: p.s.busy.Get, TestID: "menu-refresh", OnSelect: p.s.refresh},
				ui.MenuItem{Text: locales.Reset(cx), Variant: ui.MenuItemDanger, Disabled: p.s.busy.Get, TestID: "menu-reset",
					OnSelect: func() { p.confirming.Set(true) }},
			}},
	}}
}

// mobileFooter is the phone's 上传到云端 and what the statistics keep, which phones show on the page.
func (p *page) mobileFooter(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	nodes := []core.Node{}
	if p.upload != nil {
		nodes = append(nodes, row.Group{TestID: "statistics-upload", Rows: p.upload.view(cx)})
	}
	nodes = append(nodes, text(cx, "statistics-privacy", func() string {
		if p.uploading() {
			return locales.PrivacyMobileUploading(cx)
		}
		return locales.PrivacyMobile(cx)
	}, 12, colors.Muted))
	return core.View{Style: core.Style{Gap: 12}, Children: nodes}
}

// AvailabilityNotice says why the page has nothing to show, "" when there is nothing to explain. Each message ends in "type a few characters and come back", true only while recording is on, so it stays quiet while recording is off. On iOS the keyboard records nothing without Full Access and the app cannot see that, so a zero count first names it.
func AvailabilityNotice(m locales.Messages, st Status, ios bool, loc func(int64) string) string {
	s := st.Statistics
	if !s.Enabled {
		return ""
	}
	if st.Availability == "neverWritten" {
		if ios {
			return m.NeverWrittenIos()
		}
		return m.NeverWritten()
	}
	if s.Total != 0 {
		return ""
	}
	if st.LastWritten != nil && *st.LastWritten != 0 {
		if ios {
			return m.WrittenZeroIos(loc(*st.LastWritten))
		}
		return m.WrittenZero(loc(*st.LastWritten))
	}
	if ios {
		return m.CreatedEmptyIos()
	}
	return m.CreatedEmpty()
}

func (p *page) availability(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	ios := p.platform == hostenv.PlatformIOS
	notice := AvailabilityNotice(locales.For(cx), *p.s.status.Get(), ios, func(ms int64) string { return formatTime(ms, cx.WallTime().Location()) })
	if notice == "" {
		return core.View{}
	}
	children := []core.Node{core.View{Style: core.Style{Margin: core.Edges{Top: 8}}, Children: []core.Node{
		text(cx, "statistics-no-data-text", constant(notice), 13, colors.Muted)}}}
	shell := platform.Use(cx)
	if ios && shell != nil && shell.Can(platform.CanCallNative) {
		failed := core.NewSignal(cx, "")
		children = append(children, core.View{Style: core.Style{AlignItems: core.AlignStart, Margin: core.Edges{Top: 10}, Gap: 6}, Children: []core.Node{
			ui.Button{Text: locales.OpenSystemSettings(cx), Variant: ui.ButtonSecondary, TestID: "open-system-settings", OnPress: func() {
				failed.Set("")
				rust.Do(cx, func(ctx context.Context) error {
					_, err := shell.CallNative(ctx, platform.NativeOpenIMESettings, nil)
					return err
				}, func(err error) {
					if err != nil {
						failed.Set(locales.OpenSystemSettingsFailed(cx))
					}
				})
			}},
			line(cx, "open-system-settings-failed", failed.Get, colors.Danger),
		}})
	}
	return card(cx, "statistics-no-data", constant(locales.NoDataTitle(cx)), nil, children...)
}

func (p *page) resetDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return ui.AlertDialog{Open: p.confirming.Get, TestID: "reset-confirm",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				p.confirming.Set(false)
			}
		},
		Title: locales.ResetTitle(cx), Description: locales.ResetMessage(cx),
		Actions: []ui.AlertAction{
			{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "reset-cancel", OnPress: func() { p.confirming.Set(false) }},
			{Text: locales.ResetConfirm(cx), Variant: ui.ButtonPrimary, Color: colors.Danger, TestID: "reset-yes", OnPress: func() {
				p.confirming.Set(false)
				p.selected.Set("")
				p.s.reset()
			}},
		}}
}
