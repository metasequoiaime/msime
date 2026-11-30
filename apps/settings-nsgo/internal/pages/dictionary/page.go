// Package dictionary is the 词库 settings page (route settings:dictionary), as pages/dictionary-page.tsx, use-dictionary-manager.ts and the dictionary-* parts of packages/ui draw it: on desktops a 查找词库 tab (the personal dictionaries as a paged table to search, add to, edit and delete from, and the published language dictionaries to look up) and a 管理词库 tab (import and export through the system's file pickers, the 「我的词条」 WebDAV sync, the official dictionary's updates, the 背单词 sub-page and clearing the learned data); phones show the same groups one after another.
//
// Every dictionary action goes to dictionary.settings with the HostOptions document the launcher named. The 云词库 lives in its own panel, which is not part of these settings: desktops whose shell opens panels offer to open it.
package dictionary

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/pages/dictionary/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "dictionary"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.BookOpen, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Tab ids of the desktop page (dictionary-tabs.ts).
const (
	tabLookup = "lookup"
	tabManage = "manage"
)

// queryDelay is how long the page waits after the last keystroke or kind change before it lists again.
const queryDelay = 280 * millisecond

// page is one showing of the page.
type page struct {
	cx       *core.Scope
	api      api
	caps     caps.Caps
	shell    platform.Shell
	store    *prefs.Store
	paths    hostenv.Paths
	env      hostenv.Env
	mobile   bool
	platform string

	kind     *core.Signal[Kind]
	resource *core.Signal[Resource]
	search   *core.Signal[string]
	format   *core.Signal[Format]

	entries *core.Signal[[]Entry]
	offset  *core.Signal[int]
	hasMore *core.Signal[bool]
	status  *core.Signal[string]

	busy          *core.Signal[bool]
	err           *core.Signal[string]
	notice        *core.Signal[string]
	learnedErr    *core.Signal[string]
	learnedNotice *core.Signal[string]
	pending       *core.Signal[int]
	failures      *core.Signal[[]Failure]
	snapshotErr   *core.Signal[string]

	form    *core.Signal[*entryForm]
	confirm *confirmer

	// listGen counts list requests; an answer to an older one is dropped. actionBusy guards an action from a second press before busy is drawn.
	listGen    int
	actionBusy bool
	stopQuery  func() bool

	sync *syncModel
}

// New builds the page. Without the HostOptions document there is no dictionary to manage, so the page stays in the legacy settings.
func New(cx *core.Scope) core.Node {
	env := hostenv.Use(cx)
	client := rust.Use(cx)
	if client == nil || env.HostOptions == "" || !client.Has(methodSettings) {
		return legacy.Fallback(cx, ID)
	}
	c := caps.Use(cx)
	p := &page{cx: cx, api: api{client: client, hostOptions: env.HostOptions}, caps: c, shell: platform.Use(cx),
		store: prefs.Use(cx), paths: hostenv.UsePaths(cx), env: env, mobile: c.Mobile, platform: c.Platform,
		kind: core.NewSignal(cx, KindQuickPhrase), resource: core.NewSignal[Resource](cx, ""), search: core.NewSignal(cx, ""),
		format: core.NewSignal(cx, FormatStandard), entries: core.NewSignalFunc[[]Entry](cx, nil, nil), offset: core.NewSignal(cx, 0),
		hasMore: core.NewSignal(cx, false), status: core.NewSignal(cx, ""), busy: core.NewSignal(cx, false),
		err: core.NewSignal(cx, ""), notice: core.NewSignal(cx, ""), learnedErr: core.NewSignal(cx, ""), learnedNotice: core.NewSignal(cx, ""),
		pending: core.NewSignal(cx, 0), failures: core.NewSignalFunc[[]Failure](cx, nil, nil), snapshotErr: core.NewSignal(cx, ""),
		form: core.NewSignal[*entryForm](cx, nil), confirm: newConfirmer(cx)}
	if p.syncOffered() {
		p.sync = newSyncModel(cx, p)
	}
	// Opening the page lists the current kind; a changed kind or query lists again once typing pauses. The feedback of an earlier action goes when the query changes.
	first := true
	cx.Effect(func() {
		p.kind.Get()
		p.search.Get()
		if p.resource.Get() != "" {
			return
		}
		core.Untracked(cx, func() bool {
			if !first {
				p.clearFeedback()
			}
			first = false
			p.scheduleList()
			return true
		})
	})
	cx.Cleanup(func() {
		if p.stopQuery != nil {
			p.stopQuery()
		}
	})
	return core.View{TestID: "dictionary", Style: core.Style{Gap: 20}, Children: []core.Node{p.body(cx), p.confirm.dialog(cx)}}
}

// syncOffered reports whether the 「我的词条」 WebDAV sync is offered: the macOS and Linux settings offered it, with the account directory the input method shares.
func (p *page) syncOffered() bool {
	return (p.platform == hostenv.PlatformMacOS || p.platform == hostenv.PlatformLinux) && p.store != nil &&
		p.paths.AccountDirectory != "" && p.api.client.Has(methodSync)
}

// body is the desktop tabs over their panels, or every group in a column on phones.
func (p *page) body(cx *core.Scope) core.Node {
	if p.mobile {
		children := []core.Node{p.contribution(cx), p.lookupGroup(cx)}
		children = append(children, p.manageGroups(cx)...)
		return core.View{Style: core.Style{Gap: 20}, Children: compact(children)}
	}
	selected := core.NewSignal(cx, tabLookup)
	options := []ui.Option[string]{
		{Value: tabLookup, Label: locales.TabLookup(cx), TestID: "tab-" + tabLookup},
		{Value: tabManage, Label: locales.TabManage(cx), TestID: "tab-" + tabManage},
	}
	return core.View{Style: core.Style{Gap: 16}, Children: compact([]core.Node{
		ui.Tabs[string]{Options: options, Value: selected.Get, Label: locales.TabsLabel(cx), TestID: "dictionary-tabs",
			OnChange: func(id string) {
				if id != selected.GetUntracked() {
					// An action's outcome belongs to the tab it happened on.
					p.clearFeedback()
				}
				selected.Set(id)
			}},
		p.feedback(cx),
		p.contribution(cx),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if selected.Get() == tabManage {
				return core.View{Style: core.Style{Gap: 20}, Children: compact(p.manageGroups(cx))}
			}
			return p.lookupGroup(cx)
		}),
	})}
}

// compact drops the nil groups a host does not offer.
func compact(nodes []core.Node) []core.Node {
	out := nodes[:0]
	for _, n := range nodes {
		if n != nil {
			out = append(out, n)
		}
	}
	return out
}

// clearFeedback drops what the last action said, the learned data reset's outcome included.
func (p *page) clearFeedback() {
	p.err.Set("")
	p.notice.Set("")
	p.learnedErr.Set("")
	p.learnedNotice.Set("")
}

// action runs one dictionary action at a time: fn on a goroutine, then done on the graph goroutine with its error, which formatError words; feedback says where the outcome shows.
func (p *page) action(fn func(ctx context.Context) error, done func(), formatError func(error) string, learned bool) {
	if p.actionBusy || p.busy.GetUntracked() {
		return
	}
	p.actionBusy = true
	p.clearFeedback()
	p.busy.Set(true)
	rust.Do(p.cx, fn, func(err error) {
		p.actionBusy = false
		p.busy.Set(false)
		if err != nil {
			text := formatError(err)
			if learned {
				p.learnedErr.Set(text)
			} else {
				p.err.Set(text)
			}
			return
		}
		if done != nil {
			done()
		}
	})
}

// changed tells the dictionary sync that the user changed 「我的词条」, so it records the change.
func (p *page) changed() {
	if p.sync != nil {
		p.sync.localChange()
	}
}

// scheduleList lists the current kind and query once typing pauses, from the first page.
func (p *page) scheduleList() {
	if p.stopQuery != nil {
		p.stopQuery()
	}
	// An answer to the previous query must not land while the next one waits.
	p.listGen++
	p.stopQuery = p.cx.AfterFunc(queryDelay, func() { p.list(0, true) })
}

// list reads one page of the current kind and query at offset. Pinyin and the other kinds with bundled rows list through browse, which includes them; the user's Cantonese has no bundled rows and browse's cantonese is the published dictionary, so it always lists through list.
func (p *page) list(offset int, preserveError bool) {
	p.listGen++
	gen := p.listGen
	kind := p.kind.GetUntracked()
	query := strings.TrimSpace(p.search.GetUntracked())
	p.busy.Set(true)
	if !preserveError {
		p.err.Set("")
	}
	p.status.Set(locales.Querying(p.cx))
	var got listPage
	browse := kind != KindCantonese
	rust.Do(p.cx, func(ctx context.Context) error {
		if browse {
			b, err := p.api.browse(ctx, offset, PageSize, string(kind), query)
			got = listPage{Entries: b.Entries, HasMore: b.HasMore}
			return err
		}
		var err error
		got, err = p.api.list(ctx, offset, PageSize, kind, query)
		return err
	}, func(err error) {
		if gen != p.listGen {
			return
		}
		if !p.actionBusy {
			p.busy.Set(false)
		}
		if err != nil {
			p.err.Set(locales.ReadFailed(p.cx))
			p.status.Set(locales.QueryFailed(p.cx))
			return
		}
		entries := make([]Entry, 0, len(got.Entries))
		for _, e := range got.Entries {
			if Kind(e.Kind) == kind && entryMatches(e, query) {
				entries = append(entries, e)
			}
		}
		p.entries.Set(entries)
		if !browse {
			p.pending.Set(got.PendingCount)
			p.failures.Set(got.FailedRequests)
			snapshot := ""
			if got.SnapshotError != nil {
				snapshot = *got.SnapshotError
			}
			p.snapshotErr.Set(snapshot)
		} else {
			p.pending.Set(0)
			p.failures.Set(nil)
			p.snapshotErr.Set("")
		}
		p.offset.Set(offset)
		p.hasMore.Set(got.HasMore && len(got.Entries) > 0)
		p.status.Set(pageStatus(locales.For(p.cx), offset, len(entries), got.HasMore))
	})
}

// reload lists the page shown again after the dictionary changed, keeping the feedback of the action that changed it.
func (p *page) reload(offset int) { p.list(offset, true) }

// feedback is what stays above the panels on desktops: requests waiting for the keyboard, a snapshot that cannot be read, failed requests with their recovery, and the last action's outcome.
func (p *page) feedback(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	line := func(id string, text func() string, color func() core.Color) core.Node {
		return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(text, 12, ui.Regular, color)
			t.TestID = id
			t.Style.LineHeight = 16
			return t
		}}
	}
	return core.View{Style: core.Style{Gap: 6, Padding: core.Symmetric(0, 12)}, Children: []core.Node{
		line("dictionary-pending", func() string {
			if n := p.pending.Get(); n > 0 {
				return locales.Pending(cx, itoa(n))
			}
			return ""
		}, colors.Muted),
		line("dictionary-snapshot-error", p.snapshotErr.Get, colors.Danger),
		p.failuresNotice(cx),
		line("dictionary-error", p.err.Get, colors.Danger),
		line("dictionary-notice", p.notice.Get, colors.Muted),
	}}
}

// failuresNotice lists the dictionary requests that failed to sync, each with 重试 and 移除记录 (DictionaryFailuresNotice).
func (p *page) failuresNotice(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		failures := p.failures.Get()
		if len(failures) == 0 {
			return core.View{}
		}
		colors := ui.ColorsOf(cx)
		rows := []core.Node{ui.Text(locales.Failures(cx, itoa(len(failures))), 12, ui.Medium, colors.Danger)}
		for _, f := range failures {
			id := f.RequestID
			rows = append(rows, core.View{TestID: "failure-" + id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 2}, Children: []core.Node{
						ui.Text(f.Label, 12.5, ui.Medium, colors.Text),
						ui.Text(f.Error, 11.5, ui.Regular, colors.Muted),
					}},
					ui.Button{Text: locales.Retry(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, Disabled: p.busy.Get, TestID: "failure-" + id + "-retry",
						OnPress: func() { p.retryFailure(id) }},
					ui.Button{Text: locales.DismissFailure(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, Disabled: p.busy.Get, TestID: "failure-" + id + "-dismiss",
						OnPress: func() { p.dismissFailure(id) }},
				}})
		}
		return core.View{TestID: "dictionary-failures", Style: core.Style{Gap: 6, Padding: core.All(10), CornerRadius: 8, BorderWidth: 1},
			StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Danger()} }, Children: rows}
	})
}

func (p *page) retryFailure(id string) {
	offset := p.offset.GetUntracked()
	p.action(func(ctx context.Context) error { return p.api.retry(ctx, id) },
		func() { p.changed(); p.reload(offset) },
		func(error) string { return locales.RetryFailed(p.cx) }, false)
}

func (p *page) dismissFailure(id string) {
	offset := p.offset.GetUntracked()
	p.action(func(ctx context.Context) error { return p.api.dismiss(ctx, id) },
		func() { p.reload(offset) },
		func(error) string { return locales.DismissFailed(p.cx) }, false)
}

// contributionURL is where missing words are submitted for the public dictionary.
const contributionURL = "https://msime.app/words/"

// contribution is 完善公共词库: a link to submit a missing word, where the shell opens web pages.
func (p *page) contribution(cx *core.Scope) core.Node {
	if p.shell == nil || !p.shell.Can(platform.CanOpenURL) {
		return nil
	}
	return actionGroup(cx, groupSpec{title: locales.ContributionGroup(cx), testID: "contribution", rows: []actionRow{{
		title: locales.Contribute(cx), help: []string{locales.ContributeHelp(cx)}, button: locales.ContributeButton(cx), testID: "contribute",
		press: func() {
			shell := p.shell
			rust.Do(p.cx, func(ctx context.Context) error { return shell.OpenURL(ctx, contributionURL) }, nil)
		}}}})
}
