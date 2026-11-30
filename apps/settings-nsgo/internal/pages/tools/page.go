// Package tools is the 剪贴板 settings page (route settings:tools), ported from pages/tools-page.tsx with clipboard-history-section.tsx, the cloud clipboard send of use-clipboard-history-cloud.ts and cloud-clipboard-relay-section.tsx: the history switch and its size, the saved history with copy, pin, delete, clear and sending an entry to the cloud clipboard, and on desktop how the cloud clipboard syncs (the account, the user's relay or a WebDAV drive). Desktops split it into 设置 and 历史记录 tabs; phones show the groups one after another, the history behind the native authentication gate.
//
// Capturing the clipboard while the settings are open is the desktop monitor's (WP14); this page only reads and edits what was saved.
package tools

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/tools/locales"
	"msime/settings-nsgo/internal/pages/typingstats"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ID is the page's route id.
const ID = "tools"

// CloudPanelSurface is the desktop surface route of the cloud clipboard panel.
const CloudPanelSurface = "cloud-clipboard"

// Tabs of the desktop page.
const (
	TabSettings = "clipboard"
	TabHistory  = "history"
)

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Clipboard, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// page is what the groups read.
type page struct {
	cx      *core.Scope
	st      *prefs.Store
	env     hostenv.Env
	caps    caps.Caps
	history *history
	cloud   *cloud
	relay   *relayForm
	problem *core.Signal[string]
	ios     bool
	macos   bool
	hasList bool
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	client := rust.Use(cx)
	st := prefs.Use(cx)
	if client == nil || st == nil {
		return core.View{}
	}
	env := hostenv.Use(cx)
	paths := hostenv.UsePaths(cx)
	p := &page{cx: cx, st: st, env: env, caps: caps.Use(cx), problem: core.NewSignal(cx, ""),
		ios: env.Platform == hostenv.PlatformIOS, macos: env.Platform == hostenv.PlatformMacOS}
	fail := func(message string) { p.problem.Set(message) }
	if hc, ok := newHistoryClient(client, env, paths); ok {
		p.hasList = true
		p.history = newHistory(cx, hc, st, p.ios, fail)
	} else {
		p.history = &history{cx: cx, store: st, ios: p.ios, fail: fail}
	}
	requester, cloudOK := newCloudRequester(client, env, paths)
	// follow starts what reads the history and the cloud clipboard, under cx: the page on desktop, the authentication gate's content on phones.
	follow := func(cx *core.Scope) {
		p.history.follow(cx)
		if cloudOK {
			route := func() string {
				r, w := savedRelay(st), savedWebDav(st)
				return strings.Join([]string{r.url, r.token, w.url, w.username, w.password}, "\n")
			}
			p.cloud = newCloud(cx, requester, func() bool { return st.State() == prefs.Ready && p.history.shown() }, route)
		}
	}
	if !env.Mobile && client.Has(MethodRelayCloud) && paths.AccountDirectory != "" {
		p.relay = newRelayForm(cx, st, client, paths.AccountDirectory)
	}
	settings := p.settingsTab(cx)
	if env.Mobile {
		nodes := append([]core.Node{p.problemLine(cx)}, settings...)
		if p.hasList {
			nodes = append(nodes, typingstats.Gate{Prompt: locales.GatePrompt(cx), Reason: locales.GateReason(cx), TestID: "history-gate",
				Content: func(cx *core.Scope) core.Node {
					follow(cx)
					return p.historyGroup(cx)
				}})
		}
		return core.View{TestID: "tools", Style: core.Style{Gap: 20}, Children: nodes}
	}
	if !p.hasList {
		return core.View{TestID: "tools", Style: core.Style{Gap: 20}, Children: append([]core.Node{p.problemLine(cx)}, settings...)}
	}
	follow(cx)
	selected := core.NewSignal(cx, TabSettings)
	return core.View{TestID: "tools", Style: core.Style{Gap: 16}, Children: []core.Node{
		ui.Tabs[string]{Label: locales.TabsLabel(cx), Value: selected.Get, OnChange: selected.Set, TestID: "tools-tabs", Options: []ui.Option[string]{
			{Value: TabSettings, Label: locales.TabSettings(cx), TestID: "tab-" + TabSettings},
			{Value: TabHistory, Label: locales.TabHistory(cx), TestID: "tab-" + TabHistory},
		}},
		p.problemLine(cx),
		panel(selected.Get, TabSettings, settings...),
		panel(selected.Get, TabHistory, p.historyGroup(cx)),
	}}
}

// panel shows children while tab is selected and keeps them mounted while another is, so drafts survive a switch.
func panel(selected func() string, tab string, children ...core.Node) core.Node {
	return core.View{TestID: "tools-" + tab, Style: core.Style{Gap: 20}, Children: children,
		StyleFunc: func() core.Style {
			if selected() == tab {
				return core.Style{}
			}
			return core.Style{Display: core.DisplayNone}
		}}
}

// problemLine is the last failure of a history action, as the React form's error banner shows it.
func (p *page) problemLine(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return p.problem.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		t := ui.Textf(p.problem.Get, 13, ui.Regular, ui.ColorsOf(cx).Danger)
		t.Role, t.TestID = core.RoleAlert, "tools-problem"
		return t
	}}
}

// settingsTab is the 剪贴板 group, the cloud clipboard panel's row where this desktop opens panels, and the sync mode.
func (p *page) settingsTab(cx *core.Scope) []core.Node {
	busy := func() bool { return p.st.State() != prefs.Ready || p.history.busy != nil && p.history.busy.Get() }
	var historyRow core.Node
	if p.ios {
		historyRow = row.Row{Title: locales.History(cx), Help: []string{locales.HistoryHelpIos(cx)}, TestID: "history",
			Status: func() string { return locales.HistoryIosStatus(cx) }}
	} else {
		historyRow = switchrow.Row{Title: locales.History(cx), Help: []string{locales.HistoryHelp(cx)}, TestID: "history",
			Checked: p.history.enabled, OnChange: p.history.toggle, Disabled: busy}
	}
	options := make([]ui.Option[int64], len(Limits))
	for i, l := range Limits {
		n := strconv.FormatInt(l, 10)
		options[i] = ui.Option[int64]{Value: l, Label: locales.LimitOption(cx, n), TestID: "limit-" + n}
	}
	limit := selectrow.Row[int64]{Title: locales.Limit(cx), Help: []string{locales.LimitHelp(cx)}, TestID: "limit", Options: options,
		Value:    func() int64 { return Limit(prefs.Int(p.st, KeyLimit, DefaultLimit)()) },
		OnChange: func(v int64) { p.st.Set(KeyLimit, v) }, Disabled: busy}
	var note func() string
	if p.macos {
		// macOS opens the cloud clipboard from the input method's menu, which has the input session pasting needs; the note stays whether or not the history is on.
		note = func() string { return locales.CloudPanelNote(cx) }
	}
	groups := []core.Node{row.Group{Title: locales.ClipboardGroup(cx), Note: note, TestID: "clipboard-group", Rows: []core.Node{historyRow, limit}}}
	if !p.macos && p.caps.Can(platform.CanOpenPanel) {
		problem := core.NewSignal(cx, "")
		shell := platform.Use(cx)
		groups = append(groups, row.Group{Title: locales.CloudGroup(cx), TestID: "cloud-group", Rows: []core.Node{
			row.Row{Title: locales.CloudGroup(cx), Problem: problem.Get, TestID: "open-cloud",
				Control: ui.Button{Text: locales.OpenCloud(cx), Variant: ui.ButtonSecondary, TestID: "open-cloud-button", OnPress: func() {
					problem.Set("")
					rust.Do(cx, func(ctx context.Context) error { return shell.OpenPanel(ctx, CloudPanelSurface) }, func(err error) {
						if err != nil {
							problem.Set(locales.OpenCloudFailed(cx, err.Error()))
						}
					})
				}}},
		}})
	}
	if p.relay != nil {
		groups = append(groups, p.relay.view(cx))
	}
	return groups
}

// entryTime is an entry's time as zh-CN's toLocaleString writes it, or 旧记录 for an entry from before times were saved.
func entryTime(cx *core.Scope, e Entry, loc *time.Location) string {
	if e.TimestampMs > 1_000_000_000_000 {
		return time.UnixMilli(e.TimestampMs).In(loc).Format("2006/1/2 15:04:05")
	}
	return locales.LegacyEntry(cx)
}

// historyGroup is 历史记录: the cloud clipboard's status, clearing and paging, and the entries with their actions.
func (p *page) historyGroup(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	h := p.history
	pages := func() (current, last int) {
		n := len(h.entries.Get())
		lastOffset := max(0, (n+PageSize-1)/PageSize-1) * PageSize
		return min(h.offset.Get(), lastOffset), lastOffset
	}
	var rows []core.Node
	if p.cloud != nil {
		rows = append(rows, core.Show{When: func() bool { return p.cloud.note() != "" }, Then: func(cx *core.Scope) core.Node {
			t := ui.Textf(p.cloud.note, 12, ui.Regular, colors.Muted)
			t.Role, t.TestID = core.RoleText, "cloud-note"
			t.Style.LineHeight = 17
			return core.View{Style: core.Style{Padding: core.Symmetric(8, 12)}, Children: []core.Node{t}}
		}})
	}
	rows = append(rows, core.Show{When: func() bool { return h.shown() && len(h.entries.Get()) > 0 }, Then: func(cx *core.Scope) core.Node {
		clear := core.Dynamic(func(cx *core.Scope) core.Node {
			text := locales.Clear(cx)
			if h.armed.Get() {
				text = locales.ClearConfirm(cx)
			}
			return ui.Button{Text: text, Variant: ui.ButtonSecondary, Color: colors.Danger, TestID: "history-clear",
				Disabled: func() bool { return !h.enabled() || h.busy.Get() }, OnPress: h.clear}
		})
		paging := core.Show{When: func() bool { return len(h.entries.Get()) > PageSize }, Then: func(cx *core.Scope) core.Node {
			status := ui.Textf(func() string {
				current, last := pages()
				return locales.PageStatus(cx, strconv.Itoa(current/PageSize+1), strconv.Itoa(last/PageSize+1), strconv.Itoa(len(h.entries.Get())))
			}, 12, ui.Regular, colors.Muted)
			status.TestID = "history-page"
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				ui.Button{Icon: lucide.ChevronLeft, Label: locales.PreviousPage(cx), Variant: ui.ButtonGhost, TestID: "history-previous",
					Disabled: func() bool { current, _ := pages(); return h.busy.Get() || current == 0 },
					OnPress: func() {
						current := core.Untracked(cx, func() int { c, _ := pages(); return c })
						h.offset.Set(max(0, current-PageSize))
					}},
				status,
				ui.Button{Icon: lucide.ChevronRight, Label: locales.NextPage(cx), Variant: ui.ButtonGhost, TestID: "history-next",
					Disabled: func() bool { current, last := pages(); return h.busy.Get() || current >= last },
					OnPress: func() {
						current := core.Untracked(cx, func() int { c, _ := pages(); return c })
						h.offset.Set(current + PageSize)
					}},
			}}
		}}
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Wrap: core.Wrap,
			Gap: 8, Padding: core.Symmetric(8, 12)}, Children: []core.Node{clear, paging}}
	}})
	list := core.Dynamic(func(cx *core.Scope) core.Node {
		message := func(text string) core.Node {
			t := ui.Text(text, 13, ui.Regular, colors.Muted)
			t.TestID = "history-empty"
			return core.View{Style: core.Style{Padding: core.Symmetric(16, 12), AlignItems: core.AlignCenter}, Children: []core.Node{t}}
		}
		if !h.shown() {
			return message(locales.EnableFirst(cx))
		}
		entries := h.entries.Get()
		if len(entries) == 0 {
			return message(locales.Empty(cx))
		}
		current, _ := pages()
		visible := entries[current:min(current+PageSize, len(entries))]
		nodes := make([]core.Node, len(visible))
		for i, e := range visible {
			nodes[i] = p.entryRow(cx, e, current+i)
		}
		return core.View{Role: core.RoleGroup, Label: locales.HistoryListLabel(cx), TestID: "history-list", Children: nodes}
	})
	rows = append(rows, list)
	return row.Group{Title: locales.HistoryGroup(cx), TestID: "history-group", Rows: rows}
}

// entryRow is one entry: its text and time, and the actions this host offers on it.
func (p *page) entryRow(cx *core.Scope, e Entry, index int) core.Node {
	colors := ui.ColorsOf(cx)
	h := p.history
	text := ui.Text(e.Text, 13, ui.Regular, colors.Text)
	text.MaxLines = 3
	text.TestID = "entry-" + strconv.Itoa(index) + "-text"
	when := entryTime(cx, e, cx.WallTime().Location())
	if e.Pinned {
		when = locales.PinnedPrefix(cx) + when
	}
	meta := ui.Text(when, 11, ui.Regular, colors.Muted)
	meta.TestID = "entry-" + strconv.Itoa(index) + "-meta"
	id := "entry-" + strconv.Itoa(index)
	actions := []core.Node{
		ui.Button{Text: locales.Copy(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: id + "-copy", OnPress: func() { h.copy(e.Text) }},
	}
	if p.cloud != nil {
		actions = append(actions, ui.Button{Text: locales.SendCloud(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: id + "-cloud",
			Disabled: func() bool { return !p.cloud.canSend() }, OnPress: func() { p.cloud.send(e.Text) }})
	}
	pinText, pinLabel := locales.Pin(cx), locales.PinLabel(cx)
	if e.Pinned {
		pinText, pinLabel = locales.Unpin(cx), locales.UnpinLabel(cx)
	}
	actions = append(actions,
		ui.Button{Text: pinText, Label: pinLabel, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: id + "-pin", Disabled: h.busy.Get,
			OnPress: func() { h.setPinned(e.Text, !e.Pinned) }},
		ui.Button{Text: locales.Remove(cx), Label: locales.RemoveLabel(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: id + "-remove", Disabled: h.busy.Get,
			OnPress: func() { h.remove(e.Text) }},
	)
	return core.View{TestID: id, Style: core.Style{Gap: 6, Padding: core.Symmetric(10, 12), Borders: core.Edges{Top: 1}},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} },
		Children:  []core.Node{text, meta, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: actions}}}
}
