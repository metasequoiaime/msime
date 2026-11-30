package feedback

import (
	"context"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/feedback/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

// copiedFor is how long a copy button says it copied (use-feedback-report.ts useTemporaryFlag(1600)).
const copiedFor = 1600 * time.Millisecond

// Flash sets on to true and back to false after d, bound to cx rather than to the press handler that calls it, whose node the change may replace.
func Flash(cx *core.Scope, on *core.Signal[bool], d time.Duration) {
	on.Set(true)
	cx.Run(func() { cx.AfterFunc(d, func() { on.Set(false) }) })
}

// open opens u off the graph goroutine and reports a failure through fail.
func open(cx *core.Scope, u string, fail func(string)) {
	shell := platform.Use(cx)
	fail("")
	rust.Do(cx, func(ctx context.Context) error { return shell.OpenURL(ctx, u) }, func(err error) {
		if err != nil {
			fail(locales.OpenFailed(cx))
		}
	})
}

// HelpEntry is the row leading to the 帮助 page.
func HelpEntry(cx *core.Scope) core.Node {
	return row.Group{TestID: "help-entry", Rows: []core.Node{
		row.Row{Title: locales.Help(cx), Help: []string{locales.HelpEntryHelp(cx)}, TestID: "help",
			Control: ui.Button{Text: "›", Variant: ui.ButtonGhost, Label: locales.Help(cx), TestID: "help-button",
				OnPress: func() { shell.Navigate(cx, "settings:help") }}},
	}}
}

// Sections are the body of 帮助与反馈 as a desktop draws it inside 关于 (feedback-page.tsx FeedbackSections): the 帮助 row, the reproducible problem report and the channels.
func Sections(cx *core.Scope) []core.Node {
	return []core.Node{HelpEntry(cx), reportGroup(cx), ChannelsGroup(cx, false)}
}

// kinds are the report kinds the GitHub report offers (feedback-kind-options.tsx).
func kinds(cx *core.Scope) []ui.Option[string] {
	var out []ui.Option[string]
	for i, k := range []string{locales.KindBug(cx), locales.KindCandidates(cx), locales.KindSuggestion(cx), locales.KindOther(cx)} {
		out = append(out, ui.Option[string]{Value: k, Label: k, TestID: "kind-" + string(rune('a'+i))})
	}
	return out
}

// reportGroup is 提交可复现的问题: a kind, a description and the environment that goes with them, copied as a report or opened as a prefilled GitHub issue.
func reportGroup(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	app := appinfo.UseApp(cx)
	store := prefs.Use(cx)
	kind := core.NewSignal(cx, locales.KindBug(cx))
	detail := core.NewSignal(cx, "")
	copied := core.NewSignal(cx, false)
	problem := core.NewSignal(cx, "")
	diagnostics := func() string {
		scheme := ""
		if store != nil {
			scheme = appinfo.SchemeTitle(prefs.String(store, "scheme", "")())
		}
		return appinfo.SupportDiagnostics(app().Version, c, scheme)
	}
	report := func() string {
		return Report(kind.GetUntracked(), detail.GetUntracked(), core.Untracked(cx, diagnostics))
	}
	actions := []core.Node{
		appinfo.Button{Text: func() string {
			if copied.Get() {
				return locales.ReportCopied(cx)
			}
			return locales.CopyReport(cx)
		}, Variant: ui.ButtonSecondary, TestID: "copy-report", OnPress: func() {
			problem.Set("")
			cx.SetClipboard(report())
			Flash(cx, copied, copiedFor)
		}},
	}
	if c.Can(platform.CanOpenURL) {
		actions = append(actions, ui.Button{Text: locales.SubmitGitHub(cx), TestID: "submit-github", OnPress: func() {
			open(cx, IssueURL(appinfo.IssuesURL, kind.GetUntracked(), report()), problem.Set)
		}})
	}
	rows := []core.Node{
		selectrow.Row[string]{Title: locales.Kind(cx), Options: kinds(cx), Value: kind.Get, OnChange: kind.Set, TestID: "kind"},
		row.Row{Title: locales.Detail(cx), Stacked: true, TestID: "detail", Control: ui.Input{Value: detail.Get, OnChange: detail.Set,
			Multiline: true, MaxLength: MaxDetail, Placeholder: locales.DetailPlaceholder(cx), Label: locales.Detail(cx), TestID: "detail-input",
			Style: core.Style{MinHeight: core.Pt(110)}}},
		row.Row{Title: locales.Attached(cx), Status: diagnostics, TestID: "attached"},
		row.Row{Title: locales.Send(cx), Help: []string{locales.SendHelp(cx)}, Problem: problem.Get, TestID: "send",
			Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: actions}},
	}
	if diagnosticLogsOffered(c) {
		rows = append(rows, row.Row{Title: locales.DiagnosticLogs(cx), Help: []string{locales.DiagnosticLogsHelp(cx)}, TestID: "diagnostic-logs",
			Control: ui.Button{Text: locales.Open(cx), Variant: ui.ButtonGhost, TestID: "diagnostic-logs-button",
				OnPress: func() { shell.Navigate(cx, "settings:developer") }}})
	}
	return row.Group{Title: locales.ReportGroup(cx), Help: []string{locales.ReportGroupHelp(cx), locales.ReportGroupAdvice(cx)}, Rows: rows, TestID: "report"}
}

// diagnosticLogsOffered is whether the maintenance page draws its 诊断日志 group here, the desktop hosts; elsewhere the link would open a page without it.
func diagnosticLogsOffered(c caps.Caps) bool {
	if _, ok := shell.Lookup("developer"); !ok || !c.Page("developer") {
		return false
	}
	switch c.Platform {
	case hostenv.PlatformMacOS, hostenv.PlatformWindows, hostenv.PlatformLinux:
		return true
	}
	return false
}

// ChannelsGroup is 反馈与交流: GitHub Issues, the QQ group and the Telegram group (feedback-channels.tsx). intro puts the page's lead into the group's "?" when the page stands alone.
func ChannelsGroup(cx *core.Scope, intro bool) core.Node {
	c := caps.Use(cx)
	copied := core.NewSignal(cx, false)
	canOpen := c.Can(platform.CanOpenURL)
	channel := func(id, title, help, code string, action func() string, press func(fail func(string)), enabled bool) core.Node {
		problem := core.NewSignal(cx, "")
		r := row.Row{Title: title, Help: []string{help}, Status: func() string { return code }, Problem: problem.Get, TestID: "channel-" + id}
		if enabled {
			r.Control = appinfo.Button{Text: action, Variant: ui.ButtonSecondary, TestID: "channel-" + id + "-button", OnPress: func() { press(problem.Set) }}
		}
		return r
	}
	var groupHelp []string
	if intro {
		groupHelp = []string{locales.ChannelsHelp(cx)}
	}
	return row.Group{Title: locales.ChannelsGroup(cx), Help: groupHelp, TestID: "channels", Rows: []core.Node{
		channel("github", locales.Github(cx), locales.GithubHelp(cx), strings.TrimPrefix(appinfo.IssuesURL, "https://"),
			func() string { return locales.GithubAction(cx) }, func(fail func(string)) { open(cx, appinfo.IssuesURL, fail) }, canOpen),
		channel("qq", locales.Qq(cx), locales.QqHelp(cx), locales.QqCode(cx, appinfo.QQGroup),
			func() string {
				if copied.Get() {
					return locales.QqCopied(cx)
				}
				return locales.QqAction(cx)
			}, func(func(string)) {
				cx.SetClipboard(appinfo.QQGroup)
				Flash(cx, copied, copiedFor)
			}, true),
		channel("telegram", locales.Telegram(cx), locales.TelegramHelp(cx), strings.TrimPrefix(appinfo.TelegramURL, "https://"),
			func() string { return locales.TelegramAction(cx) }, func(fail func(string)) { open(cx, appinfo.TelegramURL, fail) }, canOpen),
	}}
}
