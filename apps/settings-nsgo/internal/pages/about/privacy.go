package about

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/about/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// TelemetryKey is the preference for anonymous usage reporting; absent means on, the default.
const TelemetryKey = "usage_reporting"

// CantoneseRepository is the repository of the Cantonese shuangpin layout's designer, which the credit opens.
const CantoneseRepository = "https://github.com/swithinchan/rime-cantonese-shuangpin"

// privacyPanel is 许可与隐私: the license, the copyright on macOS and Windows, the credit for the Cantonese shuangpin layout, the privacy policy, anonymous usage reporting with what it sends, and on desktops the blocked community authors.
func privacyPanel(cx *core.Scope, c caps.Caps) []core.Node {
	store := prefs.Use(cx)
	canOpen := c.Can(platform.CanOpenURL)
	var rows []core.Node
	if canOpen {
		rows = append(rows, linkRow(cx, "license", locales.License(cx), "", appinfo.LicenseURL))
	}
	if c.Platform == hostenv.PlatformMacOS || c.Platform == hostenv.PlatformWindows {
		colors := ui.ColorsOf(cx)
		value := ui.Text(locales.CopyrightValue(cx), 13, ui.Regular, colors.Muted)
		rows = append(rows, row.Row{Title: locales.Copyright(cx), Help: []string{locales.CopyrightHelp(cx)}, Control: value, TestID: "copyright"})
	}
	problem := core.NewSignal(cx, "")
	rows = append(rows, row.Row{Title: locales.Cantonese(cx), Status: func() string { return locales.CantoneseValue(cx) }, Problem: problem.Get, TestID: "cantonese",
		Control: ui.Button{Text: locales.View(cx), Variant: ui.ButtonGhost, TestID: "cantonese-button", OnPress: func() {
			actions := []core.AlertAction{{Label: locales.Close(cx), Role: core.AlertCancel}}
			if canOpen {
				actions = append(actions, core.AlertAction{Label: locales.CantoneseRepository(cx)})
			}
			cx.ShowAlert(core.AlertConfig{Title: locales.Cantonese(cx), Message: locales.CantoneseCredit(cx), Actions: actions, Cancelable: true}, func(index int) {
				if index == 1 {
					openURL(cx, CantoneseRepository, problem.Set)
				}
			})
		}}})
	if canOpen {
		rows = append(rows, linkRow(cx, "privacy", locales.Privacy(cx), "", appinfo.PrivacyURL))
	}
	if store != nil {
		rows = append(rows, switchrow.Row{Title: locales.Telemetry(cx), Help: []string{locales.TelemetryHelp(cx)}, TestID: "telemetry",
			Checked:  prefs.Bool(store, TelemetryKey, true),
			OnChange: func(on bool) { store.Set(TelemetryKey, on) },
			Disabled: func() bool { return store.State() != prefs.Ready }})
	}
	if _, ok := shell.Lookup("usage-reporting"); ok {
		rows = append(rows, navRow(cx, "telemetry-details", locales.TelemetryDetails(cx), "", "settings:usage-reporting"))
	}
	// The blocked authors are under 我的 › 隐私 on phones; desktops have no such page, so the row is here.
	if _, ok := shell.Lookup("blocked-authors"); ok && !c.Mobile && c.Page("blocked-authors") {
		rows = append(rows, navRow(cx, "blocked-authors", locales.BlockedAuthors(cx), locales.BlockedAuthorsHelp(cx), "settings:blocked-authors"))
	}
	return []core.Node{row.Group{Title: locales.PrivacyGroup(cx), TestID: "privacy-group", Rows: rows}}
}

// navRow is a row leading to another settings page.
func navRow(cx *core.Scope, id, title, help, route string) core.Node {
	r := row.Row{Title: title, TestID: id,
		Control: ui.Button{Text: "›", Label: title, Variant: ui.ButtonGhost, TestID: id + "-button", OnPress: func() { shell.Navigate(cx, route) }}}
	if help != "" {
		r.Help = []string{help}
	}
	return r
}
