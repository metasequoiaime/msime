package shell

import (
	"fmt"
	"sort"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// Page is one settings page, registered by its package's init.
type Page struct {
	// ID is the page's route id, the part after "settings:" (client-core's SettingsCategory names, plus the phone-only pages).
	ID string
	// Title is the page's title in the language shown, from the page package's own catalog.
	Title func(cx *core.Scope) string
	// Keywords help search find the page, beyond its title.
	Keywords func(cx *core.Scope) []string
	// Icon is shown beside the title in the sidebar and the phone list.
	Icon func() *core.SVG
	// New builds the page's content. It runs on the graph goroutine under a scope that lives as long as the page is shown.
	New func(cx *core.Scope) core.Node
	// Legacy reports whether the page still lives in the legacy settings (its content is legacy.Fallback): a host routing straight to it opens the legacy settings there. Nil means the page is ported. It is a function because a frame page is legacy only until its tabs register.
	Legacy func() bool
}

var registry struct {
	sync.Mutex
	pages map[string]Page
}

// Register adds p. It panics on a missing ID, title or constructor and on an ID registered twice, so a mistake fails at startup and in every test.
func Register(p Page) {
	if p.ID == "" || p.Title == nil || p.New == nil {
		panic(fmt.Sprintf("shell: incomplete page registration %q", p.ID))
	}
	registry.Lock()
	defer registry.Unlock()
	if registry.pages == nil {
		registry.pages = map[string]Page{}
	}
	if _, dup := registry.pages[p.ID]; dup {
		panic(fmt.Sprintf("shell: page %q registered twice", p.ID))
	}
	registry.pages[p.ID] = p
}

// Lookup returns the page registered as id.
func Lookup(id string) (Page, bool) {
	registry.Lock()
	defer registry.Unlock()
	p, ok := registry.pages[id]
	return p, ok
}

// Pages returns every registered page, by ID.
func Pages() []Page {
	registry.Lock()
	defer registry.Unlock()
	out := make([]Page, 0, len(registry.pages))
	for _, p := range registry.pages {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

var banners struct {
	sync.Mutex
	list []func(cx *core.Scope, page string) core.Node
}

// RegisterBanner adds a window-level notice that a page package shows above every page on desktop, such as the console's notices or a pending Linux setup: fn builds it under the scope of page (its id) and returns nil to show nothing. Call it from the package's init.
func RegisterBanner(fn func(cx *core.Scope, page string) core.Node) {
	if fn == nil {
		panic("shell: nil banner")
	}
	banners.Lock()
	defer banners.Unlock()
	banners.list = append(banners.list, fn)
}

// Banners returns the registered banners, in registration order.
func Banners() []func(cx *core.Scope, page string) core.Node {
	banners.Lock()
	defer banners.Unlock()
	return append([]func(cx *core.Scope, page string) core.Node(nil), banners.list...)
}
