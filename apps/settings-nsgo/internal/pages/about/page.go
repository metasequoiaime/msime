// Package about is the 关于 settings page (route settings:about), as packages/ui/src/settings/pages/about-page.tsx and about-tabs.ts draw it. Desktops split it into four tabs: 版本更新 (the brand, the version and the update check, which runs as a job, the update channel on macOS and Linux, and the other platforms), 帮助与反馈 (the feedback package's sections; settings:feedback opens this tab), 系统信息 (copied into reports) and 许可与隐私 (licenses, the privacy policy and anonymous usage reporting). Phones list the version, system and privacy panels one after another; their feedback is a page of its own.
//
// macOS checks for updates with Sparkle inside the Tauri bundle, which this process cannot drive, so 检查更新 there opens the legacy settings' about page. The console's notices show above every desktop page (NoticeBanner, registered with the shell).
package about

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/pages/about/locales"
	"msime/settings-nsgo/internal/pages/feedback"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "about"

// Tab ids, as about-tabs.ts names them.
const (
	TabVersion  = "version"
	TabFeedback = "feedback"
	TabSystem   = "system"
	TabPrivacy  = "privacy"
)

var tabs shell.TabSet

func panel(fn func(cx *core.Scope, c caps.Caps) []core.Node) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 20}, Children: fn(cx, caps.Use(cx))}
	}
}

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Info, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
	tabs.Register(shell.Tab{ID: TabVersion, Order: 0, Title: locales.TabVersion, New: panel(versionPanel)})
	tabs.Register(shell.Tab{ID: TabFeedback, Order: 1, Title: locales.TabFeedback,
		New: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Gap: 20}, Children: feedback.Sections(cx)}
		},
		Visible: func(cx *core.Scope) bool { return !caps.Use(cx).Mobile }})
	tabs.Register(shell.Tab{ID: TabSystem, Order: 2, Title: locales.TabSystem, New: panel(systemPanel)})
	tabs.Register(shell.Tab{ID: TabPrivacy, Order: 3, Title: locales.TabPrivacy, New: panel(privacyPanel)})
	shell.RegisterBanner(func(cx *core.Scope, _ string) core.Node { return NoticeBanner(cx) })
}

// New builds the page: tabs on desktops, the panels one after another on phones.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	updatesKey.Provide(cx, newUpdates(cx, c))
	if !c.Mobile {
		return core.View{TestID: "about", Children: []core.Node{tabs.Render(cx, ID)}}
	}
	var children []core.Node
	children = append(children, versionPanel(cx, c)...)
	children = append(children, systemPanel(cx, c)...)
	children = append(children, privacyPanel(cx, c)...)
	return core.View{TestID: "about", Style: core.Style{Gap: 20}, Children: children}
}
