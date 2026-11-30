// Package devices is the 我的设备 settings page (route settings:devices), a sub-page of 账号 on the phones, as Android's DevicesPage draws it: the account's live sign-in sessions, one row each with the device's name, platform, version and when it was last active, this device marked 本机; removing one after a confirmation. Removing this device is signing out: Rust revokes the session and forgets it, and the host then clears what it keeps of the sign-in itself (native.signed_out) before the page goes back to 账号.
//
// The page binds the account signed in when it loaded: before and after each request it reads Rust's status again, and a different account (or none) drops the answer as account_cancelled. Rust reads the session from the host's registered session store, which the client injects.
package devices

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/devices/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "devices"

// accountRoute is where the page goes once this device signed out.
const accountRoute = "settings:account"

// Method is the Rust export of the account operations: {session_store | directory, action:{operation,...}}.
const Method = "account"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Smartphone, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Session is one live sign-in of the account, as sessions_list reports it; the times are RFC 3339, "" when unknown.
type Session struct {
	ID         string `json:"id"`
	Platform   string `json:"platform"`
	Name       string `json:"name"`
	AppVersion string `json:"app_version"`
	CreatedAt  string `json:"created_at"`
	LastActive string `json:"last_active"`
	Current    bool   `json:"current"`
}

// DisplayName is the device's name, 未知设备 when the server could not tell it from the sign-in's User-Agent (DeviceNamePolicy).
func DisplayName(m locales.Messages, name string) string {
	if name == "" {
		return m.UnknownDevice()
	}
	return name
}

// PlatformName names the server's platform tag as DevicesPage.platformName does.
func PlatformName(m locales.Messages, p string) string {
	switch p {
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	case "ipados":
		return "iPadOS"
	case "windows":
		return "Windows"
	case "macos":
		return "macOS"
	case "linux":
		return "Linux"
	case "harmony":
		return "HarmonyOS"
	case "harmony-pc":
		return m.PlatformHarmonyPC()
	case "web":
		return m.PlatformWeb()
	case "":
		return m.UnknownPlatform()
	}
	return p
}

// RelativeTime says how long before now then was, in whole minutes as RelativeTimePolicy does: 刚刚 under a minute, then minutes, hours and days; "" when then is unknown.
func RelativeTime(m locales.Messages, now time.Time, then string) string {
	t, err := time.Parse(time.RFC3339Nano, then)
	if then == "" || err != nil || t.UnixMilli() <= 0 {
		return ""
	}
	minutes := max(now.Sub(t), 0) / time.Minute
	switch {
	case minutes < 1:
		return m.JustNow()
	case minutes < 60:
		return m.MinutesAgo(strconv.FormatInt(int64(minutes), 10))
	case minutes/60 < 24:
		return m.HoursAgo(strconv.FormatInt(int64(minutes/60), 10))
	}
	return m.DaysAgo(strconv.FormatInt(int64(minutes/60/24), 10))
}

// Detail is the line under a device's name: its platform and version, then 当前在用 for this device or when the other was last active, when that is known.
func Detail(m locales.Messages, s Session, now time.Time) string {
	d := PlatformName(m, s.Platform)
	if s.AppVersion != "" {
		d += " " + s.AppVersion
	}
	if active := RelativeTime(m, now, s.LastActive); active != "" {
		if s.Current {
			d += " · " + m.CurrentUse()
		} else {
			d += " · " + m.LastActive(active)
		}
	}
	return d
}

// LoadFailure is the sentence for a list that could not be read (AccountFailureText.devices, not removing).
func LoadFailure(m locales.Messages, code string) string {
	switch code {
	case "account_unauthorized":
		return m.LoadUnauthorized()
	case "account_network":
		return m.LoadNetwork()
	case "account_cancelled":
		return m.LoadCancelled()
	case "account_not_found":
		return m.LoadNotFound()
	}
	return m.LoadFailed()
}

// RemoveFailure is the sentence for a removal that failed (AccountFailureText.devices, removing).
func RemoveFailure(m locales.Messages, code string) string {
	switch code {
	case "account_unauthorized":
		return m.RemoveUnauthorized()
	case "account_network":
		return m.RemoveNetwork()
	case "account_cancelled":
		return m.LoadCancelled()
	case "account_not_found":
		return m.LoadNotFound()
	}
	return m.NotRemoved()
}

// SignedOutLocally is the sentence when this device signed out but the server did not revoke the session (AccountFailureText.signedOutLocally).
func SignedOutLocally(m locales.Messages, code string) string {
	if code == "account_network" || code == "account_unavailable" {
		return m.SignedOutLocallyNetwork()
	}
	return m.SignedOutLocallyOther()
}

// Code is the account error code in err, "" for a failure that is not Rust's.
func Code(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Caller is the part of rust.Client the account needs.
type Caller interface {
	Call(ctx context.Context, method string, params, out any) error
}

// Account runs account operations with the session the client injects.
type Account struct{ Client Caller }

func (a Account) call(ctx context.Context, action map[string]any, out any) error {
	return a.Client.Call(ctx, Method, map[string]any{"action": action}, out)
}

// failed is an account failure the page makes itself, with Rust's code.
func failed(code string) error { return &rust.Error{Code: code} }

// UserID is the signed-in account's id, "" when none is signed in (RustAccount.userId).
func (a Account) UserID(ctx context.Context) (string, error) {
	var status struct {
		User *struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := a.call(ctx, map[string]any{"operation": "status"}, &status); err != nil {
		return "", err
	}
	if status.User == nil {
		return "", nil
	}
	return status.User.ID, nil
}

// RequireUser fails with account_cancelled unless the account signed in is still want.
func (a Account) RequireUser(ctx context.Context, want string) error {
	got, err := a.UserID(ctx)
	if err != nil {
		return err
	}
	if got != want {
		return failed("account_cancelled")
	}
	return nil
}

// Sessions lists the account's live sessions for user, checking it is still the one signed in before and after.
func (a Account) Sessions(ctx context.Context, user string) ([]Session, error) {
	if err := a.RequireUser(ctx, user); err != nil {
		return nil, err
	}
	var v struct {
		Sessions *[]Session `json:"sessions"`
	}
	if err := a.call(ctx, map[string]any{"operation": "sessions_list"}, &v); err != nil {
		return nil, err
	}
	if v.Sessions == nil {
		return nil, failed("account_unavailable")
	}
	if err := a.RequireUser(ctx, user); err != nil {
		return nil, err
	}
	return *v.Sessions, nil
}

// Revoke removes session id of user's account and reports whether that was this device's, which Rust then signed out.
func (a Account) Revoke(ctx context.Context, user, id string) (bool, error) {
	if err := a.RequireUser(ctx, user); err != nil {
		return false, err
	}
	var v struct {
		SignedOut bool `json:"signed_out"`
	}
	if err := a.call(ctx, map[string]any{"operation": "session_revoke", "id": id}, &v); err != nil {
		return false, err
	}
	return v.SignedOut, nil
}

type page struct {
	cx      *core.Scope
	account Account
	shell   platform.Shell

	loading  *core.Signal[bool]
	failure  *core.Signal[string]
	sessions *core.Signal[[]Session]
	user     string // the account the list belongs to, "" while none is loaded
	gen      int

	confirming *core.Signal[*Session]
	busy       *core.Signal[bool]
	notice     *core.Signal[string]
	problem    *core.Signal[string]
	// leaving is the sentence shown before the page goes back to 账号 once this device signed out, "" while it stays.
	leaving *core.Signal[string]
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	p := &page{cx: cx, account: Account{Client: rust.Use(cx)}, shell: platform.Use(cx),
		loading: core.NewSignal(cx, true), failure: core.NewSignal(cx, ""), sessions: core.NewSignalFunc[[]Session](cx, nil, nil),
		confirming: core.NewSignalFunc[*Session](cx, nil, nil), busy: core.NewSignal(cx, false),
		notice: core.NewSignal(cx, ""), problem: core.NewSignal(cx, ""), leaving: core.NewSignal(cx, "")}
	if p.account.Client == nil {
		return core.View{TestID: "devices"}
	}
	p.reload()
	active := core.NewMemo(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive })
	was := true
	cx.Effect(func() {
		now := active.Get()
		if now && !was {
			core.Untracked(cx, func() struct{} {
				if !p.busy.GetUntracked() && p.leaving.GetUntracked() == "" {
					p.reload()
				}
				return struct{}{}
			})
		}
		was = now
	})
	colors := ui.ColorsOf(cx)
	line := func(id string, text func() string, color func() core.Color) core.Node {
		return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(text, 12.5, ui.Regular, color)
			t.TestID = id
			t.Style.Padding = core.Symmetric(0, 12)
			return t
		}}
	}
	return core.View{TestID: "devices", Style: core.Style{Gap: 16}, Children: []core.Node{
		line("devices-problem", p.problem.Get, colors.Danger),
		line("devices-notice", p.notice.Get, colors.Muted),
		core.Dynamic(p.content),
		p.confirm(cx),
		p.leave(cx),
	}}
}

// reload reads the list for whoever is signed in now.
func (p *page) reload() {
	p.gen++
	gen := p.gen
	p.user = ""
	p.loading.Set(true)
	p.failure.Set("")
	m := locales.For(p.cx)
	var user string
	var list []Session
	rust.Do(p.cx, func(ctx context.Context) error {
		var err error
		if user, err = p.account.UserID(ctx); err != nil {
			return err
		}
		if user == "" {
			return failed("account_unauthorized")
		}
		list, err = p.account.Sessions(ctx, user)
		return err
	}, func(err error) {
		if gen != p.gen {
			return
		}
		p.loading.Set(false)
		if err != nil {
			p.failure.Set(LoadFailure(m, Code(err)))
			return
		}
		p.user = user
		p.sessions.Set(list)
	})
}

// content is the list, or what stands in its place while it loads or after it failed.
func (p *page) content(cx *core.Scope) core.Node {
	m := locales.For(cx)
	if p.loading.Get() {
		return row.Group{TestID: "devices-group", Note: m.Loading}
	}
	if f := p.failure.Get(); f != "" {
		return row.Group{TestID: "devices-group", Rows: []core.Node{row.Row{Title: f, TestID: "devices-failure",
			Control: ui.Button{Text: m.Reload(), Variant: ui.ButtonSecondary, TestID: "devices-reload", OnPress: p.reload}}}}
	}
	list := p.sessions.Get()
	now := time.Now()
	colors := ui.ColorsOf(cx)
	var rows []core.Node
	for i, s := range list {
		name := DisplayName(m, s.Name)
		detail := Detail(m, s, now)
		id := "device-" + strconv.Itoa(i)
		controls := []core.Node{}
		if s.Current {
			controls = append(controls, ui.Badge{Text: m.ThisDevice()})
		}
		controls = append(controls, ui.Button{Text: m.Remove(), Label: m.RemoveLabel(name), Variant: ui.ButtonSecondary, Color: colors.Danger,
			TestID: id + "-remove", Disabled: p.busy.Get, OnPress: func() { p.confirming.Set(&s) }})
		rows = append(rows, row.Row{Title: name, Status: func() string { return detail }, TestID: id,
			Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: controls}})
	}
	note := m.None()
	if len(list) > 0 {
		note = m.Count(strconv.Itoa(len(list)))
	}
	return row.Group{Title: m.Group(), Help: []string{m.GroupHelp()}, Note: func() string { return note }, TestID: "devices-group", Rows: rows}
}

// confirm asks before removing a device; for this device the removal is a sign-out and says so.
func (p *page) confirm(cx *core.Scope) core.Node {
	m := locales.For(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		s := p.confirming.Get()
		if s == nil {
			return core.View{}
		}
		name := DisplayName(m, s.Name)
		desc, action := m.ConfirmOther(), m.Remove()
		if s.Current {
			desc, action = m.ConfirmThis(), m.ConfirmSignOut()
		}
		session := *s
		return ui.AlertDialog{Open: func() bool { return p.confirming.Get() != nil }, OnOpenChange: func(o bool, _ base.Reason) {
			if !o {
				p.confirming.Set(nil)
			}
		}, Title: m.ConfirmTitle(name), Description: desc, TestID: "remove-confirm", Actions: []ui.AlertAction{
			{Text: m.Cancel(), Variant: ui.ButtonSecondary, TestID: "remove-confirm-cancel"},
			{Text: action, Color: ui.ColorsOf(cx).Danger, TestID: "remove-confirm-ok", OnPress: func() { p.remove(session) }},
		}}
	})
}

// remove revokes s. When it was this device, or when the server failed after Rust had already forgotten this device's session, the host clears its own sign-in state and the page says so before going back to 账号.
func (p *page) remove(s Session) {
	user := p.user
	if user == "" || p.busy.GetUntracked() {
		return
	}
	p.busy.Set(true)
	p.notice.Set("")
	p.problem.Set("")
	p.gen++
	gen := p.gen
	m := locales.For(p.cx)
	var signedOut bool
	var leaving string
	rust.Do(p.cx, func(ctx context.Context) error {
		out, err := p.account.Revoke(ctx, user, s.ID)
		if err == nil {
			// Revoking this device's own session is signing out, whatever Rust reports, as DevicesPage leaves then.
			if out {
				p.signedOut(ctx)
			}
			if out || s.Current {
				signedOut = true
				leaving = m.SignedOut()
			}
			return nil
		}
		// Revoking this device's session, Rust forgets it before it asks the server: when the server step failed the device has still signed out. An unreadable status counts as still signed in.
		if s.Current {
			if id, readErr := p.account.UserID(ctx); readErr == nil && id == "" {
				signedOut = true
				p.signedOut(ctx)
				leaving = SignedOutLocally(m, Code(err))
				return nil
			}
		}
		return err
	}, func(err error) {
		if gen != p.gen {
			return
		}
		p.busy.Set(false)
		switch {
		case signedOut:
			p.leaving.Set(leaving)
		case err != nil:
			p.problem.Set(RemoveFailure(m, Code(err)))
		default:
			p.notice.Set(m.Removed())
			p.reload()
		}
	})
}

// signedOut has the host clear its own sign-in state; Rust has already forgotten the session, so a host that cannot only leaves its local sync state for Rust to realign on its next read.
func (p *page) signedOut(ctx context.Context) {
	if p.shell == nil || !p.shell.Can(platform.CanCallNative) {
		return
	}
	if _, err := p.shell.CallNative(ctx, platform.NativeSignedOut, map[string]any{}); err != nil {
		log.Printf("devices: %s: %v", platform.NativeSignedOut, err)
	}
}

// leave says this device signed out, with why the server may still hold the session when it did not revoke it, then goes back to 账号.
func (p *page) leave(cx *core.Scope) core.Node {
	m := locales.For(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		said := p.leaving.Get()
		if said == "" {
			return core.View{}
		}
		desc := ""
		if said != m.SignedOut() {
			desc = said
		}
		return ui.AlertDialog{Open: func() bool { return p.leaving.Get() != "" }, OnOpenChange: func(o bool, _ base.Reason) {
			if !o && p.leaving.GetUntracked() != "" {
				p.leaving.Set("")
				shell.Navigate(p.cx, accountRoute)
			}
		}, Title: m.SignedOut(), Description: desc, TestID: "signed-out", Actions: []ui.AlertAction{{Text: m.Ok(), TestID: "signed-out-ok"}}}
	})
}
