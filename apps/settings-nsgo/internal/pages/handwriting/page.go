// Package handwriting is the 手写输入 settings page (route settings:handwriting), the end-to-end example of a ported page: it reads and writes the shared preferences through prefs (load_preferences, settings.save_preferences, events.watch), shows only what the host offers (settings.host_capabilities and the platform shell) and opens the desktop recognition board.
//
// The handwriting pad's recognition delay, stroke colour and stroke width are not in the shared preferences document: Android keeps them in its own local settings (platform.android.handwriting_*) and iOS in its app group defaults (HandwritingPreference.swift), so this page cannot edit them through Rust; the phones' own pages keep doing so.
package handwriting

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/handwriting/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

// ID is the page's route id.
const ID = "handwriting"

// ThemeKey is the preference holding the recognition board's appearance: follow, dark or light (client-core SettingsTheme).
const ThemeKey = "handwriting_theme"

// PanelSurface is the desktop surface route of the recognition board.
const PanelSurface = "handwriting"

// SDKPrivacyURL is Google ML Kit's terms, which iOS and Android recognize handwriting with.
const SDKPrivacyURL = "https://developers.google.com/ml-kit/terms"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.PenLine, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// New builds the page for the host it runs in.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	var groups []core.Node
	switch c.Platform {
	case hostenv.PlatformIOS:
		groups = mobileGroup(cx, c, locales.IosGroup(cx), locales.IosHelp(cx), locales.IosPrivacy(cx), locales.IosSystemSettings(cx))
	case hostenv.PlatformAndroid:
		groups = mobileGroup(cx, c, locales.AndroidGroup(cx), locales.AndroidHelp(cx), locales.AndroidPrivacy(cx), locales.AndroidSystemSettings(cx))
	default:
		groups = desktopGroups(cx, c)
	}
	return core.View{TestID: "handwriting", Style: core.Style{Gap: 20}, Children: groups}
}

// run calls fn on a goroutine with cx's context and reports a failure to fail on the graph goroutine. The context is cx's own, not that of the owner running in the press handler that calls run (core.Scope.Context follows it).
func run(cx *core.Scope, fn func(ctx context.Context) error, fail func(string)) {
	var ctx context.Context
	cx.Run(func() { ctx = cx.Context() })
	go func() {
		err := fn(ctx)
		cx.Post(func() {
			if err != nil {
				fail(err.Error())
			} else {
				fail("")
			}
		})
	}()
}

// desktopGroups are the recognition board, opened as a panel of the desktop client where this platform can, and its appearance.
func desktopGroups(cx *core.Scope, c caps.Caps) []core.Node {
	shell := platform.Use(cx)
	board := []core.Node{}
	var note func() string
	if c.Can(platform.CanOpenPanel) {
		problem := core.NewSignal(cx, "")
		help := []string{locales.OpenBoardHelp(cx)}
		if c.Platform == hostenv.PlatformMacOS {
			help = []string{locales.OpenBoardHelpMacOS(cx)}
		}
		board = append(board, row.Row{Title: locales.OpenBoard(cx), Help: help, Problem: problem.Get, TestID: "open-board",
			Control: ui.Button{Text: locales.OpenBoardButton(cx), Variant: ui.ButtonSecondary, TestID: "open-board-button",
				OnPress: func() {
					problem.Set("")
					run(cx, func(ctx context.Context) error { return shell.OpenPanel(ctx, PanelSurface) }, func(reason string) {
						if reason != "" {
							problem.Set(locales.OpenBoardFailed(cx, reason))
						}
					})
				}}})
	} else {
		note = func() string { return locales.BoardUnavailable(cx) }
	}
	groups := []core.Node{}
	if len(board) > 0 || note != nil {
		groups = append(groups, row.Group{Title: locales.BoardGroup(cx), Rows: board, Note: note, TestID: "board-group"})
	}
	if st := prefs.Use(cx); st != nil {
		groups = append(groups, row.Group{Title: locales.AppearanceGroup(cx), TestID: "appearance-group", Rows: []core.Node{
			selectrow.Row[string]{Title: locales.BoardTheme(cx), Help: []string{locales.BoardThemeHelp(cx)}, TestID: "board-theme",
				Options: []ui.Option[string]{
					{Value: "follow", Label: locales.ThemeFollow(cx), TestID: "theme-follow"},
					{Value: "dark", Label: locales.ThemeDark(cx), TestID: "theme-dark"},
					{Value: "light", Label: locales.ThemeLight(cx), TestID: "theme-light"},
				},
				Value:    prefs.String(st, ThemeKey, "follow"),
				OnChange: func(v string) { st.Set(ThemeKey, v) },
				Disabled: func() bool { return st.State() != prefs.Ready },
			},
		}})
	}
	return groups
}

// mobileGroup is the phone keyboard's handwriting: how to turn it on behind the group's "?", the system keyboard settings, and the privacy terms of the recognizer, whose disclosure stays visible.
func mobileGroup(cx *core.Scope, c caps.Caps, title, help, privacy, systemSettings string) []core.Node {
	shell := platform.Use(cx)
	problem := core.NewSignal(cx, "")
	var rows []core.Node
	if c.Can(platform.CanCallNative) {
		rows = append(rows, row.Row{Title: systemSettings, Problem: problem.Get, TestID: "system-settings",
			Control: ui.Button{Text: locales.OpenSystemSettings(cx), Variant: ui.ButtonSecondary, TestID: "system-settings-button",
				OnPress: func() {
					run(cx, func(ctx context.Context) error {
						_, err := shell.CallNative(ctx, platform.NativeOpenIMESettings, nil)
						return err
					}, problem.Set)
				}}})
	}
	if c.Can(platform.CanOpenURL) {
		rows = append(rows, row.Row{Title: locales.SdkPrivacy(cx), Help: []string{locales.SdkPrivacyHelp(cx)}, TestID: "sdk-privacy",
			Control: ui.Button{Text: locales.SdkPrivacyOpen(cx), Variant: ui.ButtonGhost, TestID: "sdk-privacy-button",
				OnPress: func() {
					run(cx, func(ctx context.Context) error { return shell.OpenURL(ctx, SDKPrivacyURL) }, problem.Set)
				}}})
	}
	return []core.Node{row.Group{Title: title, Help: []string{help}, Rows: rows, Note: func() string { return privacy }, TestID: "keyboard-group"}}
}
