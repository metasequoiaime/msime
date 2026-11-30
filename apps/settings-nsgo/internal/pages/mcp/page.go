// Package mcp is the AI 助手 settings page (route settings:mcp): connecting AI assistants to the input method through msime-mcp (mcp-connect.tsx, use-mcp-connect-state.ts, mcp-command-model.ts). Desktop hosts show the same content in the AI 辅助 page's 连接助手 tab, so the router leads settings:mcp there; phones keep the page of its own.
package mcp

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/pages/mcp/locales"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "mcp"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Bot, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	return core.View{TestID: "mcp-page", Style: core.Style{Gap: 20}, Children: []core.Node{Content(cx)}}
}
