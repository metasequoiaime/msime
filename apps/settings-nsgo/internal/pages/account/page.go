// Package account is the 账号与同步 settings page (route settings:account), ported from packages/ui's account page (account-page.tsx and its hooks, except the macOS install, Linux setup and onboarding pages): sign in with an email or phone code or, on the three desktops, with Google in the browser, the profile with its avatar and nickname, settings sync, the 绑定 QQ 群助手 bindings, the rows that open one's community work, and signing out or closing the account. On phones the page is the 我的 list of the host, with the profile and the QQ bindings as sub-views.
//
// Every operation is msime_client_account with the operation inside action: by the account directory (settings.host_paths) and this device's User-Agent (client_agent) on desktop, by the session store the core injects on phones. The Google sign-in runs as a job, which the core answers by asking this app to open the browser (host.call open_url, served by the shell) and which job.cancel ends with google_cancel on the same session.
package account

import (
	"context"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/account/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "account"

// The documents the sign-in consent names, and the download page phones without the download page open.
const (
	PrivacyURL         = "https://msime.app/privacy/"
	TermsURL           = "https://msime.app/terms/"
	DesktopDownloadURL = "https://msime.app/download/"
)

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.User, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Sub-views of the phone layout.
const (
	subProfile = "profile"
	subQQ      = "qq-links"
)

// Confirmations of a session action.
const (
	confirmLogout    = "logout"
	confirmLogoutAll = "logout-all"
	confirmRelogin   = "relogin"
	confirmDelete    = "delete"
)

// runner runs one account action at a time and publishes its outcome (useAccountAction): busy while it runs, the error and notice cleared as it starts, a cancellation saying nothing.
type runner struct {
	cx      *core.Scope
	busy    *core.Signal[bool]
	failure *core.Signal[string]
	notice  *core.Signal[string]
	// message words a failure, Message unless set.
	message func(*core.Scope, error) string
}

func newRunner(cx *core.Scope) *runner {
	return &runner{cx: cx, busy: core.NewSignal(cx, false), failure: core.NewSignal(cx, ""), notice: core.NewSignal(cx, ""), message: Message}
}

// run runs work off the graph goroutine and then, if it succeeded, then on it; allowBusy lets it start while another action runs, as a card's first read does.
func (r *runner) run(work func(ctx context.Context) error, then func(), allowBusy bool) {
	if r.busy.GetUntracked() && !allowBusy {
		return
	}
	r.busy.Set(true)
	r.failure.Set("")
	r.notice.Set("")
	rust.Do(r.cx, work, func(err error) {
		r.busy.Set(false)
		switch {
		case err == nil:
			if then != nil {
				then()
			}
		case !Cancelled(err):
			r.failure.Set(r.message(r.cx, err))
		}
	})
}

// page is the account page's state.
type page struct {
	cx     *core.Scope
	api    api
	caps   caps.Caps
	shell  platform.Shell
	mobile bool
	*runner

	loading           *core.Signal[bool]
	providers         *core.Signal[Providers]
	providersLoaded   *core.Signal[bool]
	user              *core.Signal[*User]
	profile           *core.Signal[*Profile]
	sessionUnreadable *core.Signal[bool]
	confirmation      *core.Signal[string]
	editing           *core.Signal[bool]
	sub               *core.Signal[string]
	copied            *core.Signal[bool]

	signIn *signIn
	avatar *avatars
}

// New builds the page for the host it runs in.
func New(cx *core.Scope) core.Node {
	client := rust.Use(cx)
	c := caps.Use(cx)
	if client == nil || !client.Has(MethodAccount) {
		// Without an account client the phones keep their privacy and support rows (AccountPage's branch without a client).
		p := &page{cx: cx, caps: c, shell: platform.Use(cx), mobile: c.Mobile, runner: newRunner(cx)}
		return core.View{TestID: "account", Style: core.Style{Gap: 20}, Children: p.withoutAccount(cx)}
	}
	paths := hostenv.UsePaths(cx)
	p := &page{cx: cx, caps: c, shell: platform.Use(cx), mobile: c.Mobile, runner: newRunner(cx),
		api:               api{client: client, preferences: paths.PreferencesDirectory},
		loading:           core.NewSignal(cx, true),
		providers:         core.NewSignal(cx, Providers{}),
		providersLoaded:   core.NewSignal(cx, false),
		user:              core.NewSignal[*User](cx, nil),
		profile:           core.NewSignal[*Profile](cx, nil),
		sessionUnreadable: core.NewSignal(cx, false),
		confirmation:      core.NewSignal(cx, ""),
		editing:           core.NewSignal(cx, false),
		sub:               core.NewSignal(cx, ""),
		copied:            core.NewSignal(cx, false),
	}
	if !p.mobile {
		p.api.directory = paths.AccountDirectory
	}
	p.signIn = newSignIn(p)
	p.avatar = newAvatars(p)
	p.load()
	// Leaving the page must not leave the loopback listener waiting for a browser the user abandoned.
	cx.Cleanup(p.signIn.cancelGoogle)
	// The page is built again when who is signed in changes, not when the signed-in user's name or avatar does: the cards below keep their state and the card and dialog follow the user themselves.
	signedIn := core.NewMemo(cx, func() string {
		if u := p.user.Get(); u != nil {
			return u.ID
		}
		return ""
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if p.loading.Get() {
			return core.View{TestID: "account", Children: []core.Node{
				ui.Text(locales.Loading(cx), 13, ui.Regular, ui.ColorsOf(cx).Muted)}}
		}
		signedIn.Get()
		user := core.Untracked(cx, p.user.Get)
		switch {
		case user != nil && p.sub.Get() == subProfile:
			return p.mobileProfile(cx, *user)
		case user != nil && p.sub.Get() == subQQ:
			return p.mobileQQ(cx, *user)
		}
		return core.View{TestID: "account", Style: core.Style{Gap: 20}, Children: p.main(cx, user)}
	})
}

// load reads the sign-in state and the sign-in methods as the page opens, and the profile of a signed-in user.
func (p *page) load() {
	p.loading.Set(true)
	var (
		agent    string
		user     *User
		userErr  error
		prov     Providers
		provErr  error
		prof     *Profile
		profErr  error
		desktop  = !p.mobile && p.api.directory != ""
		hostCaps = p.caps
	)
	rust.Do(p.cx, func(ctx context.Context) error {
		a := p.api
		if desktop {
			agent = caps.ClientAgent(ctx, a.client, hostCaps)
			a.agent = agent
		}
		user, userErr = a.status(ctx)
		prov, provErr = a.providers(ctx)
		if userErr == nil && user != nil {
			pr, err := a.profile(ctx)
			if err == nil {
				prof = &pr
			}
			profErr = err
		}
		return nil
	}, func(error) {
		p.api.agent = agent
		if provErr == nil {
			p.applyProviders(prov)
		} else if !Cancelled(provErr) {
			p.failure.Set(Message(p.cx, provErr))
		}
		if userErr == nil {
			p.sessionUnreadable.Set(false)
			p.setUser(user)
			switch {
			case prof != nil:
				p.applyProfile(*prof)
			case profErr != nil && !Cancelled(profErr):
				p.failure.Set(Message(p.cx, profErr))
			}
		} else if !Cancelled(userErr) {
			p.failure.Set(Message(p.cx, userErr))
			p.sessionUnreadable.Set(true)
		}
		p.loading.Set(false)
	})
}

func (p *page) applyProviders(v Providers) {
	p.providers.Set(v)
	p.providersLoaded.Set(true)
}

// setUser shows user signed in, or signed out when nil. A user read or signed in proves the saved sign-in readable, so 清除失效登录状态 goes, and the consent must be given again on the next sign-in.
func (p *page) setUser(user *User) {
	p.user.Set(user)
	if user != nil {
		p.sessionUnreadable.Set(false)
		p.signIn.consentReset()
		p.avatar.follow(user)
	}
}

func (p *page) applyProfile(v Profile) {
	p.profile.Set(&v)
	u := v.User
	p.setUser(&u)
}

// clearSession forgets the signed-in user, after a sign-out, a closed account or a forgotten session, and tells a phone host, which keeps sign-in state of its own.
func (p *page) clearSession() {
	p.user.Set(nil)
	p.profile.Set(nil)
	p.sub.Set("")
	p.editing.Set(false)
	p.confirmation.Set("")
	if p.mobile && p.shell != nil && p.shell.Can(platform.CanCallNative) {
		sh := p.shell
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _ = sh.CallNative(ctx, platform.NativeSignedOut, map[string]any{})
		}()
	}
}

func (p *page) signOut(all bool) {
	p.run(func(ctx context.Context) error { return p.api.logout(ctx, all) }, func() {
		p.clearSession()
		if all {
			p.notice.Set(locales.SignedOutAll(p.cx))
		} else {
			p.notice.Set(locales.SignedOut(p.cx))
		}
	}, false)
}

func (p *page) deleteAccount() {
	var kept bool
	p.run(func(ctx context.Context) error {
		var err error
		kept, err = p.api.deleteAccount(ctx)
		return err
	}, func() {
		p.clearSession()
		if kept {
			p.notice.Set(locales.DeletedVoiceKept(p.cx))
		} else {
			p.notice.Set(locales.Deleted(p.cx))
		}
	}, false)
}

func (p *page) clearExpired() {
	p.run(func(ctx context.Context) error { return p.api.forget(ctx) }, func() {
		p.clearSession()
		p.sessionUnreadable.Set(false)
		p.notice.Set(locales.ClearedExpired(p.cx))
	}, false)
}

// confirmed runs the confirmed session action.
func (p *page) confirmed(action string) {
	p.confirmation.Set("")
	switch action {
	case confirmLogout:
		p.signOut(false)
	case confirmLogoutAll:
		p.signOut(true)
	case confirmRelogin:
		p.clearExpired()
	case confirmDelete:
		p.deleteAccount()
	}
}

// copyID copies the account id and says so for 1.8 s.
func (p *page) copyID(id string) {
	if id == "" {
		return
	}
	p.cx.SetClipboard(id)
	p.copied.Set(true)
	p.cx.AfterFunc(1800*time.Millisecond, func() { p.copied.Set(false) })
}

// open runs fn with the shell off the graph goroutine, saying why it failed.
func (p *page) open(fn func(ctx context.Context, sh platform.Shell) error, failed func(*core.Scope) string) {
	sh := p.shell
	if sh == nil {
		return
	}
	rust.Do(p.cx, func(ctx context.Context) error { return fn(ctx, sh) }, func(err error) {
		if err != nil {
			p.failure.Set(failed(p.cx))
		}
	})
}

func (p *page) openURL(url string) {
	p.open(func(ctx context.Context, sh platform.Shell) error { return sh.OpenURL(ctx, url) }, locales.OpenURLFailed)
}

// statusLines are the page's failure and notice, kept on the page.
func (p *page) statusLines(cx *core.Scope, failure, notice func() string, id string) core.Node {
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		line(cx, failure, true, id+"-error"),
		line(cx, notice, false, id+"-notice"),
	}}
}

// line is one always-visible sentence, hidden while empty: a failure in the danger color read out at once, else a polite status.
func line(cx *core.Scope, text func() string, danger bool, testID string) core.Node {
	return core.Show{When: func() bool { return text() != "" }, Then: func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		color := colors.Muted
		if danger {
			color = colors.Danger
		}
		t := ui.Textf(text, 12.5, ui.Regular, color)
		t.TestID = testID
		if danger {
			t.Role = core.RoleAlert
		} else {
			t.LiveRegion = core.LiveRegionPolite
		}
		return t
	}}
}
