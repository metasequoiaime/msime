package shell

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/locales"
)

// mobileShell is the phone layout: one navigation stack whose root lists the groups, each page pushed on top with the system's header and back. There is no tab bar: the iOS and Android hosts draw their own, and NSGo's would stack a second one under it.
func mobileShell(cx *core.Scope, r *router) core.Node {
	return r.stack.Stack(ui.FillRest, func(cx *core.Scope, id string, _ func() int) base.NavPage {
		if id == "" {
			return base.NavPage{Title: locales.AppName(cx), TestID: "page-root", Style: ui.FillRest, Children: []core.Node{mobileList(cx, r)}}
		}
		p, _ := Lookup(id)
		return base.NavPage{Title: p.Title(cx), TestID: "page-" + id, Style: ui.FillRest, Children: []core.Node{pageContent(cx, id)}}
	})
}

// mobileList is the root list: the navigation groups, then the phone-only pages.
func mobileList(cx *core.Scope, r *router) core.Node {
	var sections []core.Node
	for _, g := range append(append([]navGroup{}, navGroups...), mobileGroup) {
		var rows []core.Node
		for _, id := range mobilePages(g, r.exists) {
			p, _ := Lookup(id)
			rows = append(rows, ui.FormRow{Icon: p.Icon, Title: p.Title(cx), OnPress: func() { r.open(id) }, TestID: "nav-" + id})
		}
		if len(rows) > 0 {
			sections = append(sections, ui.FormSection{Title: g.title(cx), Children: rows, TestID: "nav-group-" + g.id})
		}
	}
	return ui.ScrollView{TestID: "root-list", Style: ui.FillRest, ContentStyle: core.Style{Padding: core.All(16), Gap: 20}, Children: sections}
}
