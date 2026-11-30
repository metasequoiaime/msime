package shell

import (
	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/locales"
)

// navGroup is one titled group of the navigation, as settingsNavGroups in packages/ui/src/settings/settings-page-registry.ts orders it.
type navGroup struct {
	id    string
	title func(cx *core.Scope) string
	pages []string
}

// navGroups is the one source of navigation order (settings-page-registry.ts:133-140): the desktop sidebar and the phone list both derive from it.
var navGroups = []navGroup{
	{"typing", locales.GroupTyping, []string{"input", "dictionary", "shortcuts", "expression"}},
	{"input-methods", locales.GroupInputMethods, []string{"voice", "screen-keyboard", "handwriting"}},
	{"appearance", locales.GroupAppearance, []string{"skin", "appearance", "floating-toolbar"}},
	{"tools", locales.GroupTools, []string{"tools", "ai", "mcp", "plugins"}},
	{"data", locales.GroupData, []string{"typing-statistics", "account"}},
	{"support", locales.GroupSupport, []string{"developer", "feedback", "about"}},
}

// mobileGroup lists the pages only the phone hosts have that are not sub-pages of another.
var mobileGroup = navGroup{"device", locales.GroupMobile, []string{"phrases", "contacts", "backup", "app-icon"}}

// subPageParents are the pages reached from inside another (settings-page-registry.ts:143-151), and the phone-only sub-pages: the iPad layout and Android key styles under the screen keyboard, the device list and the download page under the account.
var subPageParents = map[string]string{
	"chat":              "ai",
	"vocabulary":        "dictionary",
	"help":              "feedback",
	"usage-reporting":   "about",
	"privacy":           "account",
	"blocked-authors":   "about",
	"tablet":            "screen-keyboard",
	"key-layout-styles": "screen-keyboard",
	"devices":           "account",
	"download":          "account",
}

// desktopMergedPages are pages a desktop draws inside another (settings-page-registry.ts:159-162): still routable, shown as their host page, absent from the sidebar.
var desktopMergedPages = map[string]string{
	"feedback": "about",
	"mcp":      "ai",
}

// desktopMergedTabs are the tabs of their host page the merged pages are drawn in, which their routes open: settings:feedback opens 关于 on its 帮助与反馈 tab.
var desktopMergedTabs = map[string]string{"feedback": "feedback"}

// mobileHostRoots are mobile routes that belong to the host app's own tabs, not to settings: NSGo hands them back with native.open_legacy.
var mobileHostRoots = map[string]bool{"home": true, "try-keyboard": true}

// defaultDesktopPage is where desktop settings open without a route, as the React shell's first page.
const defaultDesktopPage = "input"

// Target is where a route leads.
type Target struct {
	// Page is the page to show, "" for the phone's root list.
	Page string
	// Parent is the page Page is reached from, "" for a top-level page. On desktop it is the sidebar's selection.
	Parent string
	// Host is set when the route belongs to the embedding host (a phone's home or try-keyboard): open it there and show nothing new.
	Host string
	// Fallback is set when the route named a page this host does not have and the default took its place.
	Fallback bool
}

// Resolve decides where route r leads. exists reports whether a page is registered and offered on this host. On desktop the merged pages' routes lead to their host page (settings:mcp to ai, settings:feedback to about); a route to anything unknown, a panel route included, opens the default page, as an unparseable route does in the Tauri shell.
func Resolve(r hostenv.Route, mobile bool, exists func(id string) bool) Target {
	if mobile && mobileHostRoots[r.Surface] && r.Page == "" {
		return Target{Host: r.String()}
	}
	fallback := Target{Fallback: r.Page != ""}
	if !mobile {
		fallback.Page = defaultDesktopPage
	}
	if !r.IsSettings() || r.Page == "" {
		return fallback
	}
	id := r.Page
	if !mobile {
		if host, ok := desktopMergedPages[id]; ok {
			id = host
		}
	}
	if !exists(id) {
		return fallback
	}
	parent := subPageParents[id]
	if !mobile {
		if host, ok := desktopMergedPages[parent]; ok {
			parent = host
		}
	}
	if parent != "" && !exists(parent) {
		parent = ""
	}
	return Target{Page: id, Parent: parent}
}

// sidebarPages are the pages of a group the desktop sidebar lists: merged pages are drawn inside their host and left out.
func sidebarPages(g navGroup, exists func(string) bool) []string {
	var out []string
	for _, id := range g.pages {
		if _, merged := desktopMergedPages[id]; merged {
			continue
		}
		if exists(id) {
			out = append(out, id)
		}
	}
	return out
}

// mobilePages are the pages of a group the phone list shows.
func mobilePages(g navGroup, exists func(string) bool) []string {
	var out []string
	for _, id := range g.pages {
		if exists(id) {
			out = append(out, id)
		}
	}
	return out
}
