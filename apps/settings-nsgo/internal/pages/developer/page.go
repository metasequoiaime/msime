// Package developer is the 维护与诊断 settings page (route settings:developer), as packages/ui/src/settings/pages/developer-page.tsx draws it on desktops: the input method service, the diagnostic logs, the command line tools, the data directory and, on macOS, uninstalling; Linux adds its first-run setup and dictionary update (account/linux-setup-page.tsx), and Windows its settings file export and import (platforms/windows/settings README, 设置文件).
//
// What needs the AppKit main thread or the Tauri bundle stays in the legacy settings, whose page the rows open: repairing the macOS input source, moving the macOS data directory and uninstalling. The phones' maintenance pages (log sharing, debug overlays, the export folder) keep their settings in the host's own storage, which Rust cannot reach, so on phones the page is the legacy one.
package developer

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/pages/developer/locales"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "developer"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Stethoscope, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) },
		Legacy:   func() bool { return hostenv.IsMobile(hostenv.CurrentPlatform()) }})
	shell.RegisterBanner(SetupBanner)
}

// New builds the page for the host it runs in.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	if c.Mobile {
		return legacy.Fallback(cx, ID)
	}
	var groups []core.Node
	if g := setupGroup(cx, c); g != nil {
		groups = append(groups, g)
	}
	if g := serviceGroup(cx, c); g != nil {
		groups = append(groups, g)
	}
	groups = append(groups, logsGroup(cx, c), cliGroup(cx, c))
	if g := dataGroup(cx, c); g != nil {
		groups = append(groups, g)
	}
	if g := uninstallGroup(cx, c); g != nil {
		groups = append(groups, g)
	}
	if g := settingsFileGroup(cx, c); g != nil {
		groups = append(groups, g)
	}
	return core.View{TestID: "developer", Style: core.Style{Gap: 20}, Children: groups}
}
