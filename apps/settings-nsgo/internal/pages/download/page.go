// Package download is the 下载 settings page (route settings:download), the phones' 其他平台下载 under the account, as Android's DownloadPage draws it: a card with the download page's address to open on a computer, the computers, whose download page link the account service mails to the account's verified address (msime_client_account download_link), and the phones and tablets, opened in the browser, this device marked as such. Desktops show the same two links in 关于 instead.
package download

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/download/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "download"

// MethodAccount is msime_client_account; the mailed link is its download_link operation.
const MethodAccount = "account"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Download, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// PageURL is a platform's download page: the site's download page, on that release.
func PageURL(release string) string { return appinfo.DownloadURL + "?release=" + release }

// Later is how long to wait before trying again: about N seconds, minutes or hours rounded up, or soon without a Retry-After (Android AccountFailureText.later).
func Later(cx *core.Scope, seconds int64) string {
	switch {
	case seconds <= 0:
		return locales.LaterSoon(cx)
	case seconds < 60:
		return locales.LaterAbout(cx, locales.Seconds(cx, strconv.FormatInt(seconds, 10)))
	case seconds < 3600:
		return locales.LaterAbout(cx, locales.Minutes(cx, strconv.FormatInt((seconds+59)/60, 10)))
	}
	return locales.LaterAbout(cx, locales.Hours(cx, strconv.FormatInt((seconds+3599)/3600, 10)))
}

// sendFailure is what the page says when the link was not mailed, pointing at 复制链接 where mail cannot help.
func sendFailure(cx *core.Scope, err error) string {
	var rerr *rust.Error
	if e, ok := err.(*rust.Error); ok {
		rerr = e
	}
	if rerr == nil {
		return locales.FailOther(cx)
	}
	switch rerr.Code {
	case "account_no_verified_email":
		return locales.FailNoEmail(cx)
	case "account_unauthorized":
		return locales.FailUnauthorized(cx)
	case "account_rate_limited":
		var after int64
		if raw, ok := rerr.Extra["retry_after_seconds"]; ok {
			_ = json.Unmarshal(raw, &after)
		}
		return locales.FailRateLimited(cx, Later(cx, after))
	case "account_unavailable":
		return locales.FailUnavailable(cx)
	case "account_network":
		return locales.FailNetwork(cx)
	case "account_cancelled":
		return locales.FailCancelled(cx)
	}
	return locales.FailOther(cx)
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	client := rust.Use(cx)
	shell := platform.Use(cx)
	paths := hostenv.UsePaths(cx)
	copied := core.NewSignal(cx, false)
	hero := row.Group{TestID: "hero", Rows: []core.Node{
		row.Row{Title: locales.OpenOnComputer(cx), Status: func() string { return locales.DownloadLabel(cx) }, TestID: "open-on-computer",
			Control: appinfo.Button{Text: func() string {
				if copied.Get() {
					return locales.LinkCopied(cx)
				}
				return locales.CopyLink(cx)
			}, TestID: "copy-link", OnPress: func() {
				cx.SetClipboard(appinfo.DownloadURL)
				copied.Set(true)
				cx.Run(func() { cx.AfterFunc(1600*time.Millisecond, func() { copied.Set(false) }) })
			}}},
	}}
	send := func(title, help, release string) core.Node {
		state := core.NewSignal(cx, "")
		result := core.NewSignal(cx, "")
		problem := core.NewSignal(cx, "")
		return row.Row{Title: title, Help: []string{help}, Status: result.Get, Problem: problem.Get, TestID: "send-" + release,
			Control: appinfo.Button{Text: func() string {
				switch state.Get() {
				case "sending":
					return locales.Sending(cx)
				case "sent":
					return locales.Sent(cx)
				}
				return locales.Send(cx)
			}, Variant: ui.ButtonSecondary, Disabled: func() bool { return state.Get() != "" || client == nil }, TestID: "send-" + release + "-button",
				OnPress: func() {
					if state.GetUntracked() != "" || client == nil {
						return
					}
					state.Set("sending")
					problem.Set("")
					var value struct {
						SentTo *string `json:"sent_to"`
					}
					rust.Do(cx, func(ctx context.Context) error {
						var directory, agent string
						if !c.Mobile && paths.AccountDirectory != "" {
							directory, agent = paths.AccountDirectory, caps.ClientAgent(ctx, client, c)
						}
						return client.Call(ctx, MethodAccount, caps.AccountRequest(map[string]string{"operation": "download_link", "platform": release}, directory, agent), &value)
					}, func(err error) {
						if err != nil {
							state.Set("")
							problem.Set(sendFailure(cx, err))
							return
						}
						state.Set("sent")
						if value.SentTo != nil && *value.SentTo != "" {
							result.Set(locales.SentTo(cx, *value.SentTo))
						} else {
							result.Set(locales.SentToMail(cx))
						}
					})
				}}}
	}
	get := func(id, title, help, release string, current bool) core.Node {
		r := row.Row{Title: title, Help: []string{help}, TestID: "get-" + id}
		if current {
			colors := ui.ColorsOf(cx)
			r.Control = ui.Text(locales.ThisDevice(cx), 13, ui.Medium, colors.Text)
			return r
		}
		if shell == nil || !shell.Can(platform.CanOpenURL) {
			return r
		}
		problem := core.NewSignal(cx, "")
		r.Problem = problem.Get
		r.Control = ui.Button{Text: locales.Get(cx), Variant: ui.ButtonSecondary, Label: locales.Get(cx) + "，" + title, TestID: "get-" + id + "-button",
			OnPress: func() {
				problem.Set("")
				rust.Do(cx, func(ctx context.Context) error { return shell.OpenURL(ctx, PageURL(release)) }, func(err error) {
					if err != nil {
						problem.Set(locales.OpenFailed(cx))
					}
				})
			}}
		return r
	}
	ios := c.Platform == hostenv.PlatformIOS
	android := c.Platform == hostenv.PlatformAndroid
	return core.View{TestID: "download", Style: core.Style{Gap: 20}, Children: []core.Node{
		hero,
		row.Group{Title: locales.Computers(cx), TestID: "computers", Rows: []core.Node{
			send(locales.HarmonyPC(cx), locales.HarmonyPCHelp(cx), "harmony-pc"),
			send(locales.Windows(cx), locales.WindowsHelp(cx), "windows"),
			send(locales.Macos(cx), locales.MacosHelp(cx), "macos"),
			send(locales.Linux(cx), locales.LinuxHelp(cx), "linux"),
		}},
		row.Group{Title: locales.Mobiles(cx), TestID: "mobiles", Rows: []core.Node{
			get("ios", locales.Ios(cx), locales.IosHelp(cx), "ios", ios),
			get("ipados", locales.Ipados(cx), locales.IpadosHelp(cx), "ios", false),
			get("android", locales.Android(cx), locales.AndroidHelp(cx), "android", android),
			get("harmony", locales.Harmony(cx), locales.HarmonyHelp(cx), "harmony", false),
		}},
	}}
}
