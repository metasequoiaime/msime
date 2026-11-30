// Package ai is the AI 辅助 settings page (route settings:ai): the shared AI service the keyboards use for candidates and polishing, its credential, models and prompt, the network proxy, and on desktop the 连接助手 tab with the MCP connection (pages/ai-page.tsx, ai-settings-content.tsx, ai-settings-page-section.tsx, use-ai-assistant.ts).
//
// Two parts of the React page stay elsewhere: the phones' 回复模板 come from the community resources and belong to that page, and the per-provider icons of the provider menu are not drawn; the select lists the providers by name.
package ai

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai/locales"
	"msime/settings-nsgo/internal/pages/mcp"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "ai"

// The tabs of the desktop page (ai-tabs.ts).
const (
	TabAssistance = "assistance"
	TabConnection = "connection"
)

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Sparkles, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// New builds the page: on desktop the 输入辅助 and 连接助手 tabs, the second where the core can connect assistants; on phones the assistance alone, MCP being a page of its own there.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	mobile := c.Mobile
	if c.Platform == "" {
		mobile = hostenv.Use(cx).Mobile
	}
	if mobile || !mcp.Available(cx) {
		return Assistance(cx)
	}
	first := TabAssistance
	// settings:mcp leads here on desktop; a launch on that route opens the connection.
	if hostenv.Use(cx).Route.Page == mcp.ID {
		first = TabConnection
	}
	selected := core.NewSignal(cx, first)
	return core.View{TestID: "ai-page", Style: core.Style{Gap: 16}, Children: []core.Node{
		ui.Tabs[string]{Options: []ui.Option[string]{
			{Value: TabAssistance, Label: locales.TabAssistance(cx), TestID: "tab-" + TabAssistance},
			{Value: TabConnection, Label: locales.TabConnection(cx), TestID: "tab-" + TabConnection},
		}, Value: selected.Get, OnChange: selected.Set, Label: locales.Title(cx)},
		// Both tabs stay mounted, as the React page keeps its form and drafts while the other tab shows.
		panel(selected.Get, TabAssistance, "ai-assistance", Assistance(cx)),
		panel(selected.Get, TabConnection, "ai-connection", mcp.Content(cx)),
	}}
}

// panel shows content while tab is the selected one and keeps it mounted while another is.
func panel(selected func() string, tab, id string, content core.Node) core.Node {
	return core.View{TestID: id, Style: core.Style{Gap: 20}, Children: []core.Node{content},
		StyleFunc: func() core.Style {
			if selected() == tab {
				return core.Style{}
			}
			return core.Style{Display: core.DisplayNone}
		}}
}
