// Package skin is the 主题 settings page (route settings:skin), a frame of tabs. The candidate skins and the app theme: the local and theme tabs (WP4) and the editor, AI and community tabs (WP5) register here. Until a tab registers, the page is the legacy fallback.
package skin

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/pages/skin/locales"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "skin"

var tabs shell.TabSet

// RegisterTab adds a tab to the page, from the tab package's init: id names it, order places it (lower first), title says it in the shown language and newTab builds its content. visible, when not nil, hides the tab on hosts that do not offer it.
func RegisterTab(id string, order int, title func(*core.Scope) string, newTab func(*core.Scope) core.Node, visible func(*core.Scope) bool) {
	tabs.Register(shell.Tab{ID: id, Order: order, Title: title, New: newTab, Visible: visible})
}

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Palette, New: New, Legacy: tabs.Empty})
}

// New builds the page.
func New(cx *core.Scope) core.Node { return tabs.Render(cx, ID) }
