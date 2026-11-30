package account

import (
	"context"
	"strconv"
	"time"
	"unicode"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/account/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/widgets/row"
)

// syncOffered reports whether the page has settings sync: the three desktops, whose account session uploads and applies the shared preferences (createDesktopSettingsSync). The phones keep their own sync pages.
func (p *page) syncOffered() bool {
	return !p.mobile && p.api.directory != "" && p.api.preferences != ""
}

// syncHelp says which settings sync carries on this desktop: Windows carries the input settings every platform shares, macOS and Linux also those of the shared settings pages.
func (p *page) syncHelp(cx *core.Scope) string {
	if p.caps.Platform == hostenv.PlatformWindows {
		return locales.SyncHelpWindows(cx)
	}
	return locales.SyncHelp(cx)
}

// syncCard uploads this device's settings or applies the cloud's (SettingsSyncCard): it reads the schema and the cloud document as it opens, and asks before either action.
func (p *page) syncCard(cx *core.Scope, user User) core.Node {
	colors := ui.ColorsOf(cx)
	r := newRunner(cx)
	cloud := core.NewSignal[*CloudPreferences](cx, nil)
	schema := core.NewSignal(cx, false)
	confirmation := core.NewSignal(cx, "")
	message := func() string {
		if f := r.failure.Get(); f != "" {
			return f
		}
		return r.notice.Get()
	}
	a := p.api
	read := func(allowBusy bool) {
		var doc CloudPreferences
		r.run(func(ctx context.Context) error {
			if err := a.syncSchema(ctx); err != nil {
				return err
			}
			var err error
			doc, err = a.syncLoad(ctx)
			return err
		}, func() {
			schema.Set(true)
			cloud.Set(&doc)
		}, allowBusy)
	}
	read(true)
	ready := func() bool { return !r.busy.Get() && cloud.Get() != nil && schema.Get() }
	hasCloud := func() bool { c := cloud.Get(); return c != nil && c.Count > 0 }
	run := func(op string) {
		c := cloud.GetUntracked()
		if c == nil || !schema.GetUntracked() || r.busy.GetUntracked() {
			return
		}
		confirmation.Set("")
		doc := *c
		var next CloudPreferences
		r.run(func(ctx context.Context) error {
			if op == "upload" {
				var err error
				next, err = a.syncUpload(ctx)
				return err
			}
			return a.syncApply(ctx, user.ID, doc)
		}, func() {
			if op == "upload" {
				cloud.Set(&next)
				r.notice.Set(locales.SyncUploaded(cx))
				return
			}
			r.notice.Set(locales.SyncApplied(cx))
			// The applied settings are on disk; the page shows them at once rather than at the next change event.
			if st := prefs.Use(cx); st != nil && !st.Dirty() {
				st.Reload()
			}
		}, false)
	}
	heading := ui.Text(locales.SyncTitle(cx), 15, ui.Medium, colors.Text)
	heading.Role = core.RoleHeader
	return core.View{TestID: "sync", Style: core.Style{Gap: 10, Padding: core.All(16), CornerRadius: 12, BorderWidth: 1, BorderColor: colors.Border()}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
			heading, row.Help{Title: locales.SyncTitle(cx), Paragraphs: []string{p.syncHelp(cx)}, TestID: "sync-help"}}},
		line(cx, func() string {
			if c := cloud.Get(); c != nil {
				return locales.SyncRevision(cx, strconv.FormatInt(c.Revision, 10))
			}
			return ""
		}, false, "sync-revision"),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8}, Children: []core.Node{
			ui.Button{Text: locales.SyncRefresh(cx), Variant: ui.ButtonSecondary, TestID: "sync-refresh", Disabled: r.busy.Get, OnPress: func() { read(false) }},
			ui.Button{Text: locales.SyncUpload(cx), Variant: ui.ButtonPrimary, TestID: "sync-upload", Disabled: func() bool { return !ready() },
				OnPress: func() { confirmation.Set("upload") }},
			ui.Button{Text: locales.SyncApply(cx), Variant: ui.ButtonSecondary, TestID: "sync-apply", Disabled: func() bool { return !ready() || !hasCloud() },
				OnPress: func() { confirmation.Set("apply") }},
		}},
		line(cx, func() string {
			if r.busy.Get() {
				return locales.Working(cx)
			}
			return ""
		}, false, "sync-busy"),
		line(cx, message, false, "sync-message"),
		core.Dynamic(func(cx *core.Scope) core.Node {
			op := confirmation.Get()
			if op == "" {
				return core.View{}
			}
			title, text, ok := locales.SyncConfirmUploadTitle(cx), locales.SyncConfirmUpload(cx), locales.SyncConfirmUploadButton(cx)
			if op == "apply" {
				title, text, ok = locales.SyncConfirmApplyTitle(cx), locales.SyncConfirmApply(cx), locales.SyncConfirmApplyButton(cx)
			}
			return ui.AlertDialog{Open: func() bool { return confirmation.Get() != "" }, Title: title, Description: text, TestID: "sync-confirm",
				OnOpenChange: func(open bool, _ base.Reason) {
					if !open && confirmation.GetUntracked() == op {
						confirmation.Set("")
					}
				},
				Actions: []ui.AlertAction{
					{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "sync-confirm-cancel", OnPress: func() { confirmation.Set("") }},
					{Text: ok, Variant: ui.ButtonPrimary, TestID: "sync-confirm-ok", OnPress: func() { run(op) }},
				}}
		}),
	}}
}

// qqCard is 绑定 QQ 群助手 (QqLinkCard): the code the group's bot gives, the bindings with their times, and unbinding.
func (p *page) qqCard(cx *core.Scope, user User, heading bool) core.Node {
	colors := ui.ColorsOf(cx)
	r := newRunner(cx)
	r.message = Message
	links := core.NewSignalFunc[[]QQLink](cx, nil, func(a, b []QQLink) bool { return false })
	loaded := core.NewSignal(cx, false)
	code := core.NewSignal(cx, "")
	adding := core.NewSignal(cx, false)
	a := p.api
	reload := func(ctx context.Context, into *[]QQLink) error {
		l, err := a.qqLinks(ctx)
		*into = l
		return err
	}
	show := func(l []QQLink) {
		links.Set(l)
		loaded.Set(true)
	}
	var first []QQLink
	r.run(func(ctx context.Context) error { return reload(ctx, &first) }, func() { show(first) }, true)
	digits := func() string { return QQDigits(code.Get()) }
	redeem := func() {
		c := QQDigits(code.GetUntracked())
		var next []QQLink
		r.message = QQMessage
		r.run(func(ctx context.Context) error {
			if err := a.qqRedeem(ctx, c); err != nil {
				return err
			}
			return reload(ctx, &next)
		}, func() {
			code.Set("")
			show(next)
			adding.Set(false)
			r.notice.Set(locales.QqBound(cx))
		}, false)
	}
	remove := func(id string) {
		var next []QQLink
		r.message = Message
		r.run(func(ctx context.Context) error {
			if err := a.qqDelete(ctx, id); err != nil {
				return err
			}
			return reload(ctx, &next)
		}, func() {
			show(next)
			r.notice.Set(locales.QqUnbound(cx))
		}, false)
	}
	has := func() bool { return len(links.Get()) > 0 }
	formShown := func() bool { return loaded.Get() && (!has() || adding.Get()) }
	help := func() string {
		switch {
		case formShown():
			return locales.QqHelpForm(cx)
		case has():
			return locales.QqHelpBound(cx)
		}
		return ""
	}
	title := func() string {
		if has() {
			return locales.QqTitleBound(cx)
		}
		return locales.QqTitle(cx)
	}
	message := func() string {
		if f := r.failure.Get(); f != "" {
			return f
		}
		return r.notice.Get()
	}
	var head core.Node
	if heading {
		head = core.Dynamic(func(cx *core.Scope) core.Node {
			t := ui.Text(title(), 15, ui.Medium, colors.Text)
			t.Role = core.RoleHeader
			nodes := []core.Node{t}
			if h := help(); h != "" {
				nodes = append(nodes, row.Help{Title: title(), Paragraphs: []string{h}, TestID: "qq-help"})
			}
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: nodes}
		})
	} else {
		head = line(cx, help, false, "qq-help-text")
	}
	return core.View{TestID: "qq", Style: core.Style{Gap: 10, Padding: core.All(16), CornerRadius: 12, BorderWidth: 1, BorderColor: colors.Border()}, Children: []core.Node{
		head,
		core.Show{When: formShown, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				ui.Text(locales.QqCode(cx), 12, ui.Medium, colors.Muted),
				ui.Input{Label: locales.QqCode(cx), Placeholder: locales.QqCodePlaceholder(cx), TestID: "qq-code", Value: code.Get, OnChange: code.Set,
					Disabled: r.busy.Get, MaxLength: 10, KeyboardType: core.KeyboardNumber, AutoComplete: core.AutoCompleteOneTimeCode},
				core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					ui.Button{Text: locales.QqBind(cx), Variant: ui.ButtonPrimary, TestID: "qq-bind", OnPress: redeem,
						Disabled: func() bool { return r.busy.Get() || len(digits()) != 8 || !allDigits(digits()) }},
					core.Show{When: has, Then: func(cx *core.Scope) core.Node {
						return ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "qq-cancel", Disabled: r.busy.Get, OnPress: func() {
							adding.Set(false)
							code.Set("")
							r.failure.Set("")
							r.notice.Set("")
						}}
					}},
				}},
			}}
		}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			var rows []core.Node
			for _, l := range links.Get() {
				id := l.ID
				rows = append(rows, core.View{TestID: "qq-link-" + id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, JustifyContent: core.JustifySpaceBetween},
					Children: []core.Node{
						ui.Text(locales.QqBoundAt(cx, DateTime(l.CreatedAt)), 12.5, ui.Regular, colors.Muted),
						ui.Button{Text: locales.QqUnbind(cx), Variant: ui.ButtonSecondary, TestID: "qq-unbind-" + id, Disabled: r.busy.Get, OnPress: func() { remove(id) }},
					}})
			}
			if len(rows) == 0 {
				return core.View{}
			}
			return core.View{Role: core.RoleGroup, Label: locales.QqListLabel(cx), Style: core.Style{Gap: 8}, Children: rows}
		}),
		core.Show{When: func() bool { return has() && !adding.Get() }, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: locales.QqBindOther(cx), Variant: ui.ButtonSecondary, TestID: "qq-add", Disabled: r.busy.Get, OnPress: func() {
				adding.Set(true)
				r.failure.Set("")
				r.notice.Set("")
			}}
		}},
		core.Show{When: func() bool { return !loaded.Get() && !r.busy.Get() && r.failure.Get() != "" }, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: locales.Retry(cx), Variant: ui.ButtonSecondary, TestID: "qq-retry", OnPress: func() {
				var l []QQLink
				r.message = Message
				r.run(func(ctx context.Context) error { return reload(ctx, &l) }, func() { show(l) }, false)
			}}
		}},
		line(cx, func() string {
			if r.busy.Get() {
				return locales.Working(cx)
			}
			return ""
		}, false, "qq-busy"),
		line(cx, message, false, "qq-message"),
	}}
}

// QQDigits is a binding code without the spaces and hyphens people type in it.
func QQDigits(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '-' || unicode.IsSpace(r) {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// DateTime writes an RFC 3339 time as the local date and time; "" for a time it cannot read.
func DateTime(value string) string {
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return ""
	}
	return t.Local().Format("2006/1/2 15:04:05")
}

// mobileQQ is the phone's 绑定 QQ 群助手 sub-view.
func (p *page) mobileQQ(cx *core.Scope, user User) core.Node {
	t := ui.Text(locales.QqTitle(cx), 15, ui.Medium, ui.ColorsOf(cx).Text)
	t.Role = core.RoleHeader
	return core.View{TestID: "account-qq", Style: core.Style{Gap: 16}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			ui.Button{Text: locales.Back(cx), Variant: ui.ButtonGhost, TestID: "qq-back", OnPress: func() { p.sub.Set("") }}, t}},
		p.qqCard(cx, user, false),
	}}
}
