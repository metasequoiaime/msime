package tools

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/tools/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// Sync modes of the cloud clipboard.
const (
	ModeAccount = "account"
	ModeRelay   = "relay"
	ModeWebDav  = "webdav"
)

// relayConfig is the saved relay; webdavConfig the saved WebDAV drive.
type relayConfig struct{ url, token string }
type webdavConfig struct{ url, username, password string }

func savedString(st *prefs.Store, path string) string {
	s, _ := st.Get(path).(string)
	return s
}

func savedRelay(st *prefs.Store) relayConfig {
	return relayConfig{url: savedString(st, KeyRelay+".url"), token: savedString(st, KeyRelay+".token")}
}

func savedWebDav(st *prefs.Store) webdavConfig {
	return webdavConfig{url: savedString(st, KeyWebDav+".url"), username: savedString(st, KeyWebDav+".username"), password: savedString(st, KeyWebDav+".password")}
}

func initialMode(r relayConfig, w webdavConfig) string {
	switch {
	case w.url != "":
		return ModeWebDav
	case r.url != "":
		return ModeRelay
	}
	return ModeAccount
}

// Empty configurations: Rust leaves both out of the document, so writing these is how a configuration is cleared.
var (
	noRelay  = map[string]any{"url": "", "token": ""}
	noWebDav = map[string]any{"url": "", "username": "", "password": ""}
)

// probeState is 测试连接's state: idle, probing, passed, or failed with what to say.
type probeState struct {
	kind    string
	message string
}

// relayForm is 云剪贴板同步方式 (use-cloud-clipboard-relay.ts): the account, the user's relay or a WebDAV drive. Addresses and credentials are drafts saved only by their save button once valid, never by autosave half typed; a WebDAV drive is saved only after 测试连接 passes, since a drive without exclusive creation lets several devices corrupt the log. An empty token or password keeps the saved one, which never fills the field. A change of the saved configuration resets the drafts.
type relayForm struct {
	cx     *core.Scope
	st     *prefs.Store
	client *rust.Client
	// account is where the relay key ring lives, whose drive cache a passed probe clears.
	account string
	webdav  bool

	mode                          *core.Signal[string]
	relayURL, token               *core.Signal[string]
	webdavURL, username, password *core.Signal[string]
	probe                         *core.Signal[probeState]
	// draft counts edits, so a probe answered for an older draft is dropped.
	draft uint64
}

func newRelayForm(cx *core.Scope, st *prefs.Store, client *rust.Client, account string) *relayForm {
	f := &relayForm{cx: cx, st: st, client: client, account: account, webdav: client.Has(MethodWebDavProbe),
		mode: core.NewSignal(cx, ModeAccount), relayURL: core.NewSignal(cx, ""), token: core.NewSignal(cx, ""),
		webdavURL: core.NewSignal(cx, ""), username: core.NewSignal(cx, ""), password: core.NewSignal(cx, ""), probe: core.NewSignal(cx, probeState{})}
	type saved struct {
		r relayConfig
		w webdavConfig
	}
	current := core.NewMemo(cx, func() saved { return saved{savedRelay(st), savedWebDav(st)} })
	cx.Effect(func() {
		s := current.Get()
		core.Untracked(cx, func() bool {
			f.mode.Set(initialMode(s.r, s.w))
			f.relayURL.Set(s.r.url)
			f.token.Set("")
			f.webdavURL.Set(s.w.url)
			f.username.Set(s.w.username)
			f.password.Set("")
			f.probe.Set(probeState{})
			f.draft++
			return true
		})
	})
	return f
}

func (f *relayForm) disabled() bool { return f.st.State() != prefs.Ready }

func (f *relayForm) relayIssues(m locales.Messages) (u, t string) {
	saved := savedRelay(f.st)
	u = RelayURLIssue(m, strings.TrimSpace(f.relayURL.Get()))
	if token := strings.TrimSpace(f.token.Get()); token != "" || saved.token == "" {
		t = RelayTokenIssue(m, token)
	}
	return u, t
}

func (f *relayForm) canSaveRelay(m locales.Messages) bool {
	saved, w := savedRelay(f.st), savedWebDav(f.st)
	url, token := strings.TrimSpace(f.relayURL.Get()), strings.TrimSpace(f.token.Get())
	changed := url != saved.url || (token != "" && token != saved.token) || w.url != ""
	u, t := f.relayIssues(m)
	return !f.disabled() && f.mode.Get() == ModeRelay && changed && u == "" && t == ""
}

func (f *relayForm) saveRelay() {
	if !core.Untracked(f.cx, func() bool { return f.canSaveRelay(locales.For(f.cx)) }) {
		return
	}
	token := strings.TrimSpace(f.token.GetUntracked())
	if token == "" {
		token = core.Untracked(f.cx, func() string { return savedRelay(f.st).token })
	}
	// A relay replaces a drive: Rust refuses a document with both.
	f.st.SetMany(map[string]any{KeyRelay: map[string]any{"url": strings.TrimSpace(f.relayURL.GetUntracked()), "token": token}, KeyWebDav: noWebDav})
}

func (f *relayForm) configured() bool       { return savedRelay(f.st).url != "" }
func (f *relayForm) webdavConfigured() bool { return savedWebDav(f.st).url != "" }

func (f *relayForm) canSwitchToAccount() bool {
	return !f.disabled() && f.mode.Get() == ModeAccount && (f.configured() || f.webdavConfigured())
}

func (f *relayForm) switchToAccount() {
	if core.Untracked(f.cx, f.canSwitchToAccount) {
		f.st.SetMany(map[string]any{KeyRelay: noRelay, KeyWebDav: noWebDav})
	}
}

// webdavDraft is the drive as it would be saved: trimmed address and account, the password as typed (some drives allow spaces in it) or the saved one.
func (f *relayForm) webdavDraft() webdavConfig {
	password := f.password.Get()
	if password == "" {
		password = savedWebDav(f.st).password
	}
	return webdavConfig{url: strings.TrimSpace(f.webdavURL.Get()), username: strings.TrimSpace(f.username.Get()), password: password}
}

func (f *relayForm) webdavIssues(m locales.Messages) (u, n, p string) {
	d := f.webdavDraft()
	u, n = WebDavURLIssue(m, d.url), WebDavUsernameIssue(m, d.username)
	if f.password.Get() != "" || savedWebDav(f.st).password == "" {
		p = WebDavPasswordIssue(m, f.password.Get())
	}
	return u, n, p
}

func (f *relayForm) canProbe(m locales.Messages) bool {
	u, n, p := f.webdavIssues(m)
	return f.webdav && !f.disabled() && f.mode.Get() == ModeWebDav && u == "" && n == "" && p == "" && f.probe.Get().kind != "probing"
}

func (f *relayForm) canSaveWebDav(m locales.Messages) bool {
	return f.canProbe(m) && (f.webdavDraft() != savedWebDav(f.st) || f.configured())
}

func (f *relayForm) edit(target *core.Signal[string]) func(string) {
	return func(v string) {
		f.draft++
		f.probe.Set(probeState{})
		target.Set(v)
	}
}

// runProbe tests the draft and calls passed when it passed and was not edited meanwhile.
func (f *relayForm) runProbe(passed func(webdavConfig)) {
	d := core.Untracked(f.cx, f.webdavDraft)
	gen := f.draft
	f.probe.Set(probeState{kind: "probing"})
	params := map[string]any{"url": d.url, "username": d.username, "password": d.password}
	if f.account != "" {
		params["directory"] = f.account
	}
	var probeErr error
	rust.Do(f.cx, func(ctx context.Context) error {
		probeErr = f.client.Call(ctx, MethodWebDavProbe, params, nil)
		return nil
	}, func(error) {
		if gen != f.draft {
			return
		}
		if probeErr != nil {
			f.probe.Set(probeState{kind: "failed", message: ProbeMessage(locales.For(f.cx), probeErr)})
			return
		}
		f.probe.Set(probeState{kind: "passed"})
		if passed != nil {
			passed(d)
		}
	})
}

func (f *relayForm) probeNow() {
	if core.Untracked(f.cx, func() bool { return f.canProbe(locales.For(f.cx)) }) {
		f.runProbe(nil)
	}
}

func (f *relayForm) saveWebDav() {
	if !core.Untracked(f.cx, func() bool { return f.canSaveWebDav(locales.For(f.cx)) }) {
		return
	}
	f.runProbe(func(d webdavConfig) {
		f.st.SetMany(map[string]any{KeyWebDav: map[string]any{"url": d.url, "username": d.username, "password": d.password}, KeyRelay: noRelay})
	})
}

// field is one draft field, with its problem once it has text.
func field(title string, help []string, value *core.Signal[string], onChange func(string), placeholder func() string,
	masked bool, issue func() string, disabled func() bool, id string) core.Node {
	problem := func() string {
		if value.Get() == "" {
			return ""
		}
		return issue()
	}
	input := ui.Input{Value: value.Get, OnChange: onChange, PlaceholderFunc: placeholder, Masked: masked, Disabled: disabled, Label: title,
		NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, TestID: id + "-input", Style: core.Style{FlexGrow: 1}}
	return row.Row{Title: title, Help: help, Problem: problem, Stacked: true, TestID: id, Control: input}
}

// view is the group: the mode, then the relay's or the drive's draft with its buttons and what is saved, or on 水杉账号 the way back from a saved relay or drive.
func (f *relayForm) view(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	m := locales.For(cx)
	options := []ui.Option[string]{{Value: ModeAccount, Label: m.ModeAccount(), TestID: "mode-account"}, {Value: ModeRelay, Label: m.ModeRelay(), TestID: "mode-relay"}}
	help := []string{m.SyncModeHelp()}
	if f.webdav {
		options = append(options, ui.Option[string]{Value: ModeWebDav, Label: m.ModeWebdav(), TestID: "mode-webdav"})
		help = []string{m.SyncModeHelpWebdav(), m.WebdavNote()}
	}
	mode := row.Row{Title: m.SyncMode(), Help: help, TestID: "sync-mode", Disabled: f.disabled, Stacked: true,
		Control: ui.Tabs[string]{Variant: ui.TabsSegmented, Equal: true, Label: m.RelayGroup(), Options: options, Value: f.mode.Get, TestID: "sync-mode-tabs",
			OnChange: func(v string) {
				f.draft++
				f.probe.Set(probeState{})
				f.mode.Set(v)
			}}}
	status := func(id string, fn func() string) core.Node {
		return core.Show{When: func() bool { return fn() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(fn, 12, ui.Regular, colors.Muted)
			t.Role, t.TestID = core.RoleText, id
			t.Style.LineHeight = 17
			return t
		}}
	}
	block := func(children ...core.Node) core.Node {
		return core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: children}
	}
	buttons := func(children ...core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 8, Wrap: core.Wrap}, Children: children}
	}
	relay := func(cx *core.Scope) core.Node {
		m := locales.For(cx)
		return core.View{Children: []core.Node{
			field(m.RelayUrl(), []string{m.RelayUrlHelp()}, f.relayURL, f.relayURL.Set, func() string { return "https://relay.example.com/msime" }, false,
				func() string { u, _ := f.relayIssues(locales.For(cx)); return u }, f.disabled, "relay-url"),
			field(m.RelayToken(), []string{m.RelayTokenHelp()}, f.token, f.token.Set, func() string {
				if savedRelay(f.st).token != "" {
					return locales.RelayTokenKeep(cx)
				}
				return ""
			}, true, func() string { _, t := f.relayIssues(locales.For(cx)); return t }, f.disabled, "relay-token"),
			block(
				buttons(ui.Button{Text: m.SaveRelay(), Variant: ui.ButtonSecondary, TestID: "relay-save",
					Disabled: func() bool { return !f.canSaveRelay(locales.For(cx)) }, OnPress: f.saveRelay}),
				status("relay-active", func() string {
					if !f.configured() {
						return ""
					}
					return locales.RelayActive(cx, savedRelay(f.st).url)
				})),
		}}
	}
	webdav := func(cx *core.Scope) core.Node {
		m := locales.For(cx)
		return core.View{Children: []core.Node{
			field(m.WebdavUrl(), []string{m.WebdavUrlHelp()}, f.webdavURL, f.edit(f.webdavURL), func() string { return "https://dav.jianguoyun.com/dav/" }, false,
				func() string { u, _, _ := f.webdavIssues(locales.For(cx)); return u }, f.disabled, "webdav-url"),
			field(m.WebdavUsername(), []string{m.WebdavUsernameHelp()}, f.username, f.edit(f.username), nil, false,
				func() string { _, n, _ := f.webdavIssues(locales.For(cx)); return n }, f.disabled, "webdav-username"),
			field(m.WebdavPassword(), []string{m.WebdavPasswordHelp()}, f.password, f.edit(f.password), func() string {
				if savedWebDav(f.st).password != "" {
					return locales.WebdavPasswordKeep(cx)
				}
				return ""
			}, true, func() string { _, _, p := f.webdavIssues(locales.For(cx)); return p }, f.disabled, "webdav-password"),
			block(
				buttons(
					ui.Button{Text: m.Probe(), Variant: ui.ButtonSecondary, TestID: "webdav-probe",
						Disabled: func() bool { return !f.canProbe(locales.For(cx)) }, OnPress: f.probeNow},
					ui.Button{Text: m.SaveWebdav(), Variant: ui.ButtonSecondary, TestID: "webdav-save",
						Disabled: func() bool { return !f.canSaveWebDav(locales.For(cx)) }, OnPress: f.saveWebDav}),
				status("webdav-probe-state", func() string {
					switch p := f.probe.Get(); p.kind {
					case "probing":
						return locales.Probing(cx)
					case "passed":
						return locales.ProbePassed(cx)
					case "failed":
						return p.message
					}
					return ""
				}),
				status("webdav-active", func() string {
					if !f.webdavConfigured() {
						return ""
					}
					return locales.WebdavActive(cx, savedWebDav(f.st).url)
				})),
		}}
	}
	account := func(cx *core.Scope) core.Node {
		note := func() string {
			switch {
			case f.webdavConfigured():
				return locales.AccountFromWebdav(cx, savedWebDav(f.st).url)
			case f.configured():
				return locales.AccountFromRelay(cx, savedRelay(f.st).url)
			}
			return ""
		}
		return core.Show{When: func() bool { return note() != "" }, Then: func(cx *core.Scope) core.Node {
			return block(status("account-switch-note", note),
				buttons(ui.Button{Text: locales.SwitchToAccount(cx), Variant: ui.ButtonSecondary, TestID: "switch-to-account",
					Disabled: func() bool { return !f.canSwitchToAccount() }, OnPress: f.switchToAccount}))
		}}
	}
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		switch f.mode.Get() {
		case ModeRelay:
			return relay(cx)
		case ModeWebDav:
			if f.webdav {
				return webdav(cx)
			}
		}
		return account(cx)
	})
	return row.Group{Title: m.RelayGroup(), TestID: "relay", Rows: []core.Node{mode, body}}
}
