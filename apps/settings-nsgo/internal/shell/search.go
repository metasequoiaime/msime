package shell

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// searchOrder is every page in navigation order, then the pages reached only from inside others, so results read as the sidebar does.
func searchOrder() []string {
	var ids []string
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, g := range navGroups {
		for _, id := range g.pages {
			add(id)
		}
	}
	for _, id := range mobileGroup.pages {
		add(id)
	}
	for _, p := range Pages() {
		add(p.ID)
	}
	return ids
}

// Search returns the pages whose title or keywords contain query, ignoring case, in navigation order. An empty query finds nothing.
func Search(cx *core.Scope, query string, exists func(string) bool) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []string
	for _, id := range searchOrder() {
		p, ok := Lookup(id)
		if !ok || !exists(id) {
			continue
		}
		if matches(cx, p, q) {
			out = append(out, id)
		}
	}
	return out
}

func matches(cx *core.Scope, p Page, q string) bool {
	if strings.Contains(strings.ToLower(p.Title(cx)), q) || strings.Contains(p.ID, q) {
		return true
	}
	if p.Keywords == nil {
		return false
	}
	for _, k := range p.Keywords(cx) {
		if strings.Contains(strings.ToLower(k), q) {
			return true
		}
	}
	return false
}
