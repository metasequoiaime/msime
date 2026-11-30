package shell

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/locales"
)

// desktopShell is the desktop window: ui.SidebarShell with the six groups and a search field; the content shows the selected page, or a sub-page opened from it with a back button in the header. A narrow window hides the sidebar through the shell's own toggle.
func desktopShell(cx *core.Scope, r *router) core.Node {
	colors := ui.ColorsOf(cx)
	open := core.NewSignal(cx, true)
	query := core.NewSignal(cx, "")
	title := func(id string) string {
		if p, ok := Lookup(id); ok {
			return p.Title(cx)
		}
		return ""
	}
	item := func(id string) ui.SidebarItem {
		p, _ := Lookup(id)
		return ui.SidebarItem{ID: id, Text: p.Title(cx), Icon: p.Icon, TestID: "nav-" + id}
	}
	var sections []ui.SidebarSection
	for _, g := range navGroups {
		var items []ui.SidebarItem
		for _, id := range sidebarPages(g, r.exists) {
			items = append(items, item(id))
		}
		if len(items) > 0 {
			sections = append(sections, ui.SidebarSection{Title: g.title(cx), Items: items, TestID: "nav-group-" + g.id})
		}
	}
	results := func() []ui.SidebarSection {
		var items []ui.SidebarItem
		for _, id := range Search(cx, query.Get(), r.exists) {
			items = append(items, item(id))
		}
		return []ui.SidebarSection{{Items: items, Note: emptyNote(cx, len(items) == 0)}}
	}
	choose := func(id string) {
		if query.GetUntracked() != "" {
			query.Set("")
			r.Navigate(routeTo(id), false)
			return
		}
		r.open(id)
	}
	search := core.View{Style: core.Style{Padding: core.Edges{Left: 10, Right: 10, Bottom: 8}}, Children: []core.Node{
		ui.Input{Value: query.Get, OnChange: query.Set, Placeholder: locales.SearchPlaceholder(cx), Label: locales.SearchPlaceholder(cx),
			NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, TestID: "search"},
	}}
	sidebar := core.Show{When: func() bool { return query.Get() == "" },
		Then: func(*core.Scope) core.Node {
			return ui.Sidebar{Sections: sections, Selected: r.selected.Get, OnSelect: choose, TestID: "sidebar"}
		},
		Else: func(*core.Scope) core.Node {
			return ui.Sidebar{SectionsFunc: results, OnSelect: choose, TestID: "search-results"}
		}}
	header := []core.Node{
		core.Show{When: func() bool { return r.stack.Depth() > 0 }, Then: func(cx *core.Scope) core.Node {
			return ui.IconButton{Icon: lucide.ChevronLeft, Label: locales.Back(cx), OnPress: r.back, TestID: "back"}
		}},
		core.Text{ContentFunc: func() string { return title(r.top()) }, Style: ui.TypeTitle, MaxLines: 1, TestID: "page-title",
			StyleFunc: func() core.Style { return core.Style{Color: colors.Text(), FlexShrink: 1} }},
	}
	content := r.stack.Stack(ui.FillRest, func(cx *core.Scope, id string, _ func() int) base.NavPage {
		return base.NavPage{HeaderHidden: true, TestID: "page-" + id, Style: ui.FillRest, Children: []core.Node{pageContent(cx, id)}}
	})
	return ui.SidebarShell{TestID: "shell",
		Sidebar:      []core.Node{search, core.View{Style: ui.FillRest, Children: []core.Node{sidebar}}},
		Open:         open.Get,
		OnOpenChange: open.Set,
		ToggleLabel:  locales.ToggleSidebar(cx),
		ResizeLabel:  locales.ResizeSidebar(cx),
		DefaultWidth: 220,
		MinWidth:     180,
		MaxWidth:     320,
		Header:       header,
		Content:      []core.Node{content},
	}
}

// routeTo is the route of page id.
func routeTo(id string) hostenv.Route {
	return hostenv.Route{Surface: hostenv.SurfaceSettings, Page: id}
}

// emptyNote says that a search found nothing.
func emptyNote(cx *core.Scope, empty bool) core.Node {
	if !empty {
		return nil
	}
	colors := ui.ColorsOf(cx)
	t := ui.Text(locales.SearchEmpty(cx), 12, ui.Regular, colors.Muted)
	t.TestID = "search-empty"
	t.Style.Padding = core.Symmetric(8, 12)
	return t
}

// pageContent is a page in its frame: the preferences banner and the registered window banners above the page's own content, scrolling as one.
func pageContent(cx *core.Scope, id string) core.Node {
	p, ok := Lookup(id)
	if !ok {
		return nil
	}
	children := []core.Node{}
	if s := prefs.Use(cx); s != nil {
		children = append(children, prefs.StatusBanner(cx, s))
	}
	for _, banner := range Banners() {
		if n := banner(cx, id); n != nil {
			children = append(children, n)
		}
	}
	children = append(children, p.New(cx))
	return ui.ScrollView{TestID: "scroll-" + id, Style: ui.FillRest,
		ContentStyle: core.Style{Padding: core.All(20), Gap: 16}, Children: children}
}
