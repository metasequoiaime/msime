package shell

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/legacy"
)

// router is the app's navigation state: on desktop the sidebar's selection and the content's stack (a page and the sub-page opened from it); on phones one stack over the root list (route ""). Its methods run on the graph goroutine.
type router struct {
	cx      *core.Scope
	mobile  bool
	offered func(id string) bool

	selected *core.Signal[string]
	stack    *base.Nav[string]

	// pending is a route that came before the pages were known.
	pending         *hostenv.Route
	pendingFromHost bool
}

func newRouter(cx *core.Scope, mobile bool) *router {
	r := &router{cx: cx, mobile: mobile, selected: core.NewSignal(cx, "")}
	if mobile {
		r.stack = base.NewNav(cx, "")
	} else {
		r.stack = base.NewNav[string](cx)
	}
	routerKey.Provide(cx, r)
	return r
}

// exists reports whether page id is registered and offered on this host.
func (r *router) exists(id string) bool {
	if _, ok := Lookup(id); !ok {
		return false
	}
	return r.offered == nil || r.offered(id)
}

// Ready gives the router the host's pages and applies a route that came before them.
func (r *router) Ready(offered func(id string) bool) {
	r.offered = offered
	if r.pending != nil {
		route, fromHost := *r.pending, r.pendingFromHost
		r.pending = nil
		r.Navigate(route, fromHost)
	}
}

// Navigate shows where route leads. fromHost marks a route the host asked for (a launch, a forwarded launch, a phone's route event): one naming a page still in the legacy settings opens it there too.
func (r *router) Navigate(route hostenv.Route, fromHost bool) {
	if r.offered == nil {
		r.pending, r.pendingFromHost = &route, fromHost
		return
	}
	t := Resolve(route, r.mobile, r.exists)
	if t.Host != "" {
		legacy.Open(r.cx, t.Host, nil)
		return
	}
	if tab, ok := desktopMergedTabs[route.Page]; ok && !r.mobile && route.IsSettings() && t.Page == desktopMergedPages[route.Page] {
		RequestTab(t.Page, tab)
	}
	r.show(t)
	if fromHost && t.Page != "" && !t.Fallback && route.Page != "" {
		if p, ok := Lookup(t.Page); ok && p.Legacy != nil && p.Legacy() {
			legacy.Open(r.cx, legacy.Route(t.Page), nil)
		}
	}
}

func same(a, b string) bool { return a == b }

// show puts t on screen, keeping the pages already open on the way.
func (r *router) show(t Target) {
	if r.mobile {
		routes := []string{""}
		if t.Parent != "" {
			routes = append(routes, t.Parent)
		}
		if t.Page != "" {
			routes = append(routes, t.Page)
		}
		r.stack.SetRoutesKeeping(same, routes...)
		return
	}
	top := t.Page
	routes := []string{t.Page}
	if t.Parent != "" {
		top = t.Parent
		routes = []string{t.Parent, t.Page}
	}
	r.selected.Set(top)
	r.stack.SetRoutesKeeping(same, routes...)
}

// open shows top-level page id, as a press in the sidebar or the phone list does.
func (r *router) open(id string) {
	if r.mobile {
		r.stack.Push(id)
		return
	}
	r.selected.Set(id)
	r.stack.SetRoutesKeeping(same, id)
}

// back leaves a sub-page for its parent.
func (r *router) back() {
	if r.stack.Depth() > 0 {
		r.stack.Pop(1)
	}
}

// top is the page on top of the stack, "" on the phone's root list.
func (r *router) top() string {
	routes := r.stack.Routes()
	if len(routes) == 0 {
		return ""
	}
	return routes[len(routes)-1]
}

var routerKey = core.NewKey[*router]("msime.shell.router", nil)

// Navigate opens route ("settings:chat") from inside a page, as a row leading to a sub-page does. Call it on the graph goroutine.
func Navigate(cx *core.Scope, route string) {
	r := routerKey.Use(cx)
	if r == nil {
		return
	}
	parsed, err := hostenv.ParseRoute(route)
	if err != nil {
		return
	}
	r.Navigate(parsed, false)
}
