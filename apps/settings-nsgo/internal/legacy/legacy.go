// Package legacy is the migration's fallback: a page not ported to NSGo yet opens the legacy settings (Tauri on desktop, the host's own pages on phones) on the same route.
package legacy

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/locales"
)

// Route is the settings route of page id.
func Route(id string) string { return "settings:" + id }

// Open opens the legacy settings on route and reports the outcome to done on the graph goroutine. Call it on the graph goroutine.
func Open(cx *core.Scope, route string, done func(error)) {
	shell := platform.Use(cx)
	if shell == nil || !shell.Can(platform.CanOpenLegacy) {
		if done != nil {
			done(platform.ErrUnavailable)
		}
		return
	}
	// cx's own context, not the running owner's (core.Scope.Context follows it): a press handler runs under the pressed node, which the press may replace.
	var ctx context.Context
	cx.Run(func() { ctx = cx.Context() })
	go func() {
		err := shell.OpenLegacy(ctx, route)
		cx.Post(func() {
			if done != nil {
				done(err)
			}
		})
	}()
}

// Fallback is the content of page id while it lives in the legacy settings: a note and a button opening it there, or, where this platform cannot open the legacy settings, a note saying so. The shell opens the legacy page by itself when the host routed straight to an unported page.
func Fallback(cx *core.Scope, id string) core.Node {
	colors := ui.ColorsOf(cx)
	shell := platform.Use(cx)
	failure := core.NewSignal(cx, "")
	children := []core.Node{
		ui.Icon(lucide.ExternalLink, 28, colors.Muted),
		core.Text{Content: locales.LegacyNote(cx), Style: ui.TypeBody, TestID: "legacy-note",
			StyleFunc: func() core.Style { return core.Style{Color: colors.Text(), TextAlign: core.TextAlignCenter} }},
	}
	if shell != nil && shell.Can(platform.CanOpenLegacy) {
		children = append(children, ui.Button{Text: locales.OpenLegacy(cx), Variant: ui.ButtonSecondary, TestID: "legacy-open",
			OnPress: func() {
				failure.Set("")
				Open(cx, Route(id), func(err error) {
					if err != nil {
						failure.Set(locales.LegacyFailed(cx, err.Error()))
					}
				})
			}})
	} else {
		children = append(children, core.Text{Content: locales.LegacyUnavailable(cx), Style: ui.TypeCaption, TestID: "legacy-unavailable",
			StyleFunc: func() core.Style { return core.Style{Color: colors.Muted(), TextAlign: core.TextAlignCenter} }})
	}
	children = append(children, core.Show{When: func() bool { return failure.Get() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{ContentFunc: failure.Get, Style: ui.TypeCaption, TestID: "legacy-error",
			StyleFunc: func() core.Style { return core.Style{Color: colors.Danger(), TextAlign: core.TextAlignCenter} }}
	}})
	return core.View{TestID: "legacy-" + id, Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Gap: 12, Padding: core.All(32)}, Children: children}
}
