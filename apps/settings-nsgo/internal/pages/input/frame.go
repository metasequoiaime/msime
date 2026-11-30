// Package input is the 输入 settings page (route settings:input), a frame of tabs. Input schemes and typing habits: the scheme tab (WP1) and the habits tabs (WP2) register here. Until a tab registers, the page is the legacy fallback.
package input

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/pages/input/locales"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "input"

var tabs shell.TabSet

// RegisterTab adds a tab to the page, from the tab package's init: id names it, order places it (lower first), title says it in the shown language and newTab builds its content. visible, when not nil, hides the tab on hosts that do not offer it.
func RegisterTab(id string, order int, title func(*core.Scope) string, newTab func(*core.Scope) core.Node, visible func(*core.Scope) bool) {
	tabs.Register(shell.Tab{ID: id, Order: order, Title: title, New: newTab, Visible: visible})
}

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.TextCursorInput, New: New, Legacy: tabs.Empty})
}

// New builds the page.
func New(cx *core.Scope) core.Node { return tabs.Render(cx, ID) }
