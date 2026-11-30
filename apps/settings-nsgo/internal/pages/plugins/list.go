package plugins

import (
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/widgets/reorder"
	"msime/settings-nsgo/internal/widgets/row"
)

// navRow is one row that opens a view: its title, an always-visible description and the marker of what the pack does now.
func navRow(cx *core.Scope, title, description, marker, id string, open func()) core.Node {
	colors := ui.ColorsOf(cx)
	texts := []core.Node{core.Text{Content: title, Style: ui.TypeBody, MaxLines: 1, StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }}}
	if description != "" {
		d := ui.Text(description, 11.5, ui.Regular, colors.Muted)
		d.MaxLines = 1
		d.TestID = id + "-description"
		texts = append(texts, d)
	}
	children := []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Gap: 1}, Children: texts}}
	if marker != "" {
		m := ui.Text(marker, 11.5, ui.Regular, colors.Muted)
		m.TestID = id + "-marker"
		m.MaxLines = 1
		children = append(children, m)
	}
	children = append(children, ui.Icon(lucide.ChevronRight, 14, colors.Faint))
	label := title
	if marker != "" {
		label += "，" + marker
	}
	return core.View{Role: core.RoleButton, Accessible: true, Label: label, TestID: id, OnPress: func(core.PressEvent) { open() },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinHeight: core.Pt(36), Padding: core.Symmetric(4, 12), FlexGrow: 1}, Children: children}
}

// packDescription is a list row's line: what tells packs apart. Built-in packs share their version and author, so only the melody mark stays for them; the detail shows everything.
func packDescription(cx *core.Scope, p pluginkit.Package) string {
	var parts []string
	if !p.Builtin && p.Version != "" {
		parts = append(parts, p.Version)
	}
	if p.Kind == pluginkit.KindSound && p.Mode == "sequence" {
		parts = append(parts, locales.Melody(cx))
	}
	if !p.Builtin && p.AuthorName() != "" {
		parts = append(parts, locales.ByAuthor(cx, p.AuthorName()))
	}
	return strings.Join(parts, " · ")
}

// library reports whether this host's list filters by kind and words: macOS and Linux show their installed packs as a library.
func (s *section) library() bool {
	return s.f.platform == hostenv.PlatformMacOS || s.f.platform == hostenv.PlatformLinux
}

func (s *section) soundEffectParts(cx *core.Scope) []string {
	var parts []string
	if s.f.keySound {
		parts = append(parts, locales.PartKeySounds(cx))
	}
	if s.f.typingEffects {
		parts = append(parts, locales.PartTypingEffects(cx))
	}
	if s.f.music {
		parts = append(parts, locales.PartMusic(cx))
	}
	return parts
}

func (s *section) mentionsDescription(cx *core.Scope) string {
	s.mentions.Get()
	if s.mentionsDirty() {
		return locales.MentionsUnsaved(cx)
	}
	gap := ""
	switch sc := s.scheme(); {
	case sc != "" && !SchemeOpensTableModes(sc):
		gap = locales.MentionsGapScheme(cx)
	case !s.mentionMode():
		gap = locales.MentionsGapMode(cx)
	}
	return locales.MentionsCount(cx, strconv.Itoa(len(s.saved.Get())), gap)
}

// matches reports whether p answers the library's search.
func matches(cx *core.Scope, p pluginkit.Package, query string) bool {
	if query == "" {
		return true
	}
	for _, t := range []string{p.Name, p.ID, p.AuthorName(), p.About(), pluginkit.KindLabel(cx, p.Kind)} {
		if strings.Contains(strings.ToLower(t), query) {
			return true
		}
	}
	return false
}

// listView is 我的插件's list: 声音与效果 and the @ list above the installed packs grouped by kind, each group in its saved order, the script plugins, making and importing packs, and the folders that do not load.
func (s *section) listView(cx *core.Scope) core.Node {
	nodes := []core.Node{}
	if parts := s.soundEffectParts(cx); len(parts) > 0 || s.f.mentions {
		var rows []core.Node
		if len(parts) > 0 {
			rows = append(rows, navRow(cx, locales.SoundEffects(cx), locales.SoundEffectsDescription(cx, strings.Join(parts, "、")), "", "open-sound-effects",
				func() { s.open(View{Kind: viewSound}) }))
		}
		if s.f.mentions {
			rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
				return navRow(cx, locales.MentionsTitle(cx), s.mentionsDescription(cx), "", "open-mentions", func() { s.open(View{Kind: viewMentions}) })
			}))
		}
		nodes = append(nodes, row.Group{TestID: "shortcuts", Rows: rows})
	}
	if s.f.hasClient && s.library() {
		nodes = append(nodes, s.libraryTools(cx))
	}
	nodes = append(nodes, s.stable(cx, s.listInputs, s.installed))
	if s.f.hasClient && s.f.authoring {
		nodes = append(nodes, row.Group{Title: locales.CreateGroup(cx), TestID: "create-group", Rows: []core.Node{
			row.Row{Title: locales.CreateTitle(cx), Help: []string{locales.CreateHelp(cx)}, TestID: "create",
				Control: ui.Button{Text: locales.CreateButton(cx), Variant: ui.ButtonSecondary, TestID: "create-button", Disabled: s.working.Get,
					OnPress: func() { s.open(View{Kind: viewCreate}) }}},
		}})
	}
	if s.f.hasClient {
		help := locales.ImportHelp(cx)
		switch {
		case s.f.scripts:
			help = locales.ImportHelpScripts(cx)
		case s.f.touch:
			help = locales.ImportHelpTouch(cx)
		}
		var buttons []core.Node
		// The phones' and tablets' system pickers cannot choose folders, so a touch page takes .zip files only.
		if !s.f.touch {
			buttons = append(buttons, button(locales.ImportFolder(cx), "import-folder", s.working.Get, func() { s.pickImport(true) }))
		}
		buttons = append(buttons, button(locales.ImportZip(cx), "import-zip", s.working.Get, func() { s.pickImport(false) }))
		nodes = append(nodes, row.Group{Title: locales.ImportGroup(cx), TestID: "import-group", Note: s.notice.Get, Rows: []core.Node{
			row.Row{Title: locales.ImportTitle(cx), Help: []string{help}, TestID: "import",
				Control: core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: buttons}},
		}})
	}
	nodes = append(nodes, s.stable(cx, s.listInputs, s.issues))
	return core.View{TestID: "plugin-list", Style: core.Style{Gap: 18}, Children: nodes}
}

// libraryTools are the library's search and its kind filter with each kind's count.
func (s *section) libraryTools(cx *core.Scope) core.Node {
	search := ui.Input{Label: locales.SearchLabel(cx), Placeholder: locales.SearchPlaceholder(cx), TestID: "library-search", Value: s.filterQuery.Get,
		OnChange: s.filterQuery.Set, Style: core.Style{FlexGrow: 1}}
	filter := s.stable(cx, s.listInputs, func(cx *core.Scope) core.Node {
		installed := s.installedPacks()
		kinds := s.categories(installed)
		selected := s.selectedKind(kinds)
		chip := func(kind, label string, n int) core.Node {
			variant := ui.ButtonSecondary
			if selected == kind {
				variant = ui.ButtonPrimary
			}
			id := "filter-all"
			if kind != "" {
				id = "filter-" + kind
			}
			k := kind
			return ui.Button{Text: locales.FilterChip(cx, label, strconv.Itoa(n)), Variant: variant, Size: ui.SizeSmall, TestID: id, OnPress: func() { s.filterKind.Set(k) }}
		}
		chips := []core.Node{chip("", locales.FilterAll(cx), len(installed))}
		for _, k := range kinds {
			n := 0
			for _, p := range installed {
				if p.Kind == k {
					n++
				}
			}
			chips = append(chips, chip(k, s.groupTitle(cx, k), n))
		}
		return core.View{Role: core.RoleGroup, Label: locales.FilterLabel(cx), TestID: "library-filter", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: chips}
	})
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{search, filter}}
}

// listInputs is everything the list is laid out from. A preferences document read again after another process wrote it, or a catalog read again unchanged, gives equal inputs and leaves the list as it is, so a row being pressed or dragged is not replaced under the pointer.
func (s *section) listInputs() any {
	return []any{s.catalogState.Get(), s.catalog.Get(), s.prefs(), s.modes(), s.missing(), s.filterQuery.Get(), s.filterKind.Get(), s.grants.Get()}
}

// stable builds a part of the list whenever inputs read differently, and only then.
func (s *section) stable(cx *core.Scope, inputs func() any, build func(cx *core.Scope) core.Node) core.Node {
	m := core.NewMemoFunc(cx, inputs, func(a, b any) bool { return reflect.DeepEqual(a, b) })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		m.Get()
		return core.Untracked(cx, func() core.Node { return build(cx) })
	})
}

// installedPacks are the packs the list may show: on a touch page only those its keyboard uses, and scripts only where the host runs them.
func (s *section) installedPacks() []pluginkit.Package {
	c, _ := s.listedCatalog()
	var out []pluginkit.Package
	for _, p := range c.Packages {
		if p.Kind != pluginkit.KindScript || s.f.scripts {
			out = append(out, p)
		}
	}
	return out
}

// categories are the kinds with something to list: installed packs, missing selections, or the command table group the / mode keeps.
func (s *section) categories(installed []pluginkit.Package) []string {
	order := slices.Clone(pluginkit.KindOrder)
	if s.f.scripts {
		order = append(order, pluginkit.KindScript)
	}
	missing := s.missing()
	var out []string
	for _, k := range order {
		has := k == pluginkit.KindCommandTable && s.f.triggers
		for _, p := range installed {
			has = has || p.Kind == k
		}
		for _, m := range missing {
			has = has || m.Kind == k
		}
		if has {
			out = append(out, k)
		}
	}
	return out
}

// selectedKind is the filter's kind, all ("") once its kind left the catalog, so no filter is left with no button to undo it.
func (s *section) selectedKind(kinds []string) string {
	k := s.filterKind.Get()
	if k != "" && !slices.Contains(kinds, k) {
		return ""
	}
	return k
}

func (s *section) groupTitle(cx *core.Scope, kind string) string {
	if kind == pluginkit.KindScript {
		return locales.ScriptGroup(cx)
	}
	return pluginkit.KindLabel(cx, kind)
}

// installed lists the packs by kind.
func (s *section) installed(cx *core.Scope) core.Node {
	if !s.f.hasClient {
		return core.View{}
	}
	switch s.catalogState.Get() {
	case catalogLoading:
		return note(cx, locales.CatalogLoading(cx), "catalog-loading")
	case catalogFailed:
		return note(cx, locales.CatalogRetry(cx), "catalog-failed")
	}
	p := s.prefs()
	modes := s.modes()
	kinds := s.actedKinds()
	missing := s.missing()
	installed := s.installedPacks()
	query := ""
	selected := ""
	if s.library() {
		query = strings.ToLower(strings.TrimSpace(s.filterQuery.Get()))
		selected = s.selectedKind(s.categories(installed))
	}
	position := map[string]int{}
	for i, k := range OrderedKeys(s.catalog.Get().Packages, p.PluginOrder) {
		position[k] = i
	}
	running := s.running()
	grants := s.grants.Get()
	var groups []core.Node
	for _, kind := range s.categories(installed) {
		if selected != "" && selected != kind {
			continue
		}
		var packs []pluginkit.Package
		for _, pk := range installed {
			if pk.Kind == kind && matches(cx, pk, query) {
				packs = append(packs, pk)
			}
		}
		slices.SortStableFunc(packs, func(a, b pluginkit.Package) int { return position[a.Key()] - position[b.Key()] })
		var gone []Missing
		for _, m := range missing {
			if m.Kind == kind && (query == "" || strings.Contains(strings.ToLower(m.Title(cx)+" "+m.ID), query)) {
				gone = append(gone, m)
			}
		}
		if len(packs) == 0 && len(gone) == 0 && !(kind == pluginkit.KindCommandTable && s.f.triggers && query == "") {
			continue
		}
		if kind == pluginkit.KindScript {
			groups = append(groups, s.scriptGroup(cx, packs, grants, running))
			continue
		}
		groups = append(groups, s.kindGroup(cx, kind, packs, gone, p, kinds, modes))
	}
	if len(groups) == 0 {
		text := locales.Empty(cx)
		if query != "" {
			text = locales.NoMatch(cx)
		}
		return note(cx, text, "catalog-empty")
	}
	if _, unlisted := s.listedCatalog(); len(unlisted) > 0 {
		var labels []string
		for _, u := range unlisted {
			if l := pluginkit.PackKindLabel(cx, u); !slices.Contains(labels, l) {
				labels = append(labels, l)
			}
		}
		groups = append(groups, note(cx, locales.Unlisted(cx, strconv.Itoa(len(unlisted)), strings.Join(labels, "、")), "unlisted"))
	}
	return core.View{TestID: "installed", Style: core.Style{Gap: 18}, Children: groups}
}

// kindGroup is one kind's packs: each opens its detail; tables carry their 启用 switch; a group of more than one pack reorders by drag or by its up and down buttons, which changes the list's order only.
func (s *section) kindGroup(cx *core.Scope, kind string, packs []pluginkit.Package, gone []Missing, p Prefs, kinds map[string]bool, modes Modes) core.Node {
	var help []string
	var groupNote func() string
	if kind == pluginkit.KindCommandTable && s.f.triggers {
		help = []string{locales.CommandGroupHelp(cx, strconv.Itoa(MaxCommandTables))}
		if s.f.touch {
			help = []string{locales.CommandGroupHelpTouch(cx, strconv.Itoa(MaxCommandTables))}
		}
		if len(packs) == 0 && len(gone) == 0 {
			groupNote = func() string { return locales.NoCommandTables(cx) }
		}
	}
	content := func(pk pluginkit.Package) core.Node {
		id := "pack-" + pk.Kind + "-" + pk.ID
		nav := navRow(cx, pk.Name, packDescription(cx, pk), Marker(cx, pk, p, kinds, modes, s.f.touch, nil), id, func() {
			s.open(View{Kind: viewPack, PackKind: pk.Kind, ID: pk.ID})
		})
		if pk.Kind != pluginkit.KindCommandTable && pk.Kind != pluginkit.KindPhraseTable {
			return nav
		}
		limit := MaxCommandTables
		if pk.Kind == pluginkit.KindPhraseTable {
			limit = MaxPhraseTables
		}
		enabled := slices.Contains(p.Tables(pk.Kind), pk.ID)
		full := !enabled && len(p.Tables(pk.Kind)) >= limit
		k, packID := pk.Kind, pk.ID
		toggle := core.View{Disabled: func() bool { return full }, Style: core.Style{Disabled: ui.Dimmed()}, Children: []core.Node{
			ui.Switch{Label: locales.EnablePack(cx, pk.Name), TestID: id + "-enable", Checked: func() bool { return enabled },
				OnChange: func(on bool) { s.setTable(k, packID, on) }},
		}}
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexGrow: 1, Gap: 6}, Children: []core.Node{nav, toggle}}
	}
	var rows []core.Node
	if len(packs) > 1 {
		items := make([]reorder.Item, len(packs))
		for i, pk := range packs {
			items[i] = reorder.Item{Key: pk.Key(), Label: pk.Name, Content: content(pk)}
		}
		list := slices.Clone(packs)
		rows = append(rows, reorder.List{Items: func() []reorder.Item { return items }, TestID: "order-" + kind, Disabled: s.working.Get,
			OnMove: func(from, to int) { s.reorder(list[from].Key(), list[to].Key()) }})
	} else {
		for _, pk := range packs {
			rows = append(rows, content(pk))
		}
	}
	for _, m := range gone {
		entry := m
		rows = append(rows, navRow(cx, m.Title(cx), locales.MissingLine(cx, m.UsesText(cx), m.Reason(cx)), "", "missing-"+m.Kind+"-"+m.ID,
			func() { s.open(View{Kind: viewMissing, PackKind: entry.Kind, ID: entry.ID}) }))
	}
	return row.Group{Title: pluginkit.KindLabel(cx, kind), Help: help, Note: groupNote, Rows: rows, TestID: "group-" + kind}
}

// scriptGroup is 脚本插件（实验）: each script with its grant state; the residual risk stays on the page.
func (s *section) scriptGroup(cx *core.Scope, packs []pluginkit.Package, grants *pluginkit.Grants, running []string) core.Node {
	var rows []core.Node
	for _, pk := range packs {
		p := pk
		var parts []string
		if p.Version != "" {
			parts = append(parts, p.Version)
		}
		if p.AuthorName() != "" {
			parts = append(parts, locales.ByAuthor(cx, p.AuthorName()))
		}
		rows = append(rows, navRow(cx, p.Name, strings.Join(parts, " · "), pluginkit.ScriptMarker(cx, p, grants, running), "pack-script-"+p.ID,
			func() { s.open(View{Kind: viewPack, PackKind: pluginkit.KindScript, ID: p.ID}) }))
	}
	risk := pluginkit.ResidualRisk(cx, s.f.platform)
	var groupNote func() string
	if risk != "" {
		groupNote = func() string { return risk }
	}
	return row.Group{Title: locales.ScriptGroup(cx), Help: []string{locales.ScriptGroupHelp(cx)}, Note: groupNote, Rows: rows, TestID: "group-script"}
}

// issues lists the folders that are not loadable packs, and why.
func (s *section) issues(cx *core.Scope) core.Node {
	c, _ := s.listedCatalog()
	var lines []core.Node
	for _, i := range c.Issues {
		if i.Kind == pluginkit.KindScript && !s.f.scripts {
			continue
		}
		folder := i.Folder
		if folder == "" {
			folder = locales.Folder(cx)
		}
		lines = append(lines, note(cx, locales.IssueLine(cx, pluginkit.KindLabel(cx, i.Kind), folder, i.Reason), "issue-"+i.Kind+"-"+i.Folder))
	}
	if len(lines) == 0 {
		return core.View{}
	}
	return row.Group{Title: locales.IssuesGroup(cx), TestID: "issues", Rows: []core.Node{core.View{Role: core.RoleGroup, Style: core.Style{Gap: 4, Padding: core.Symmetric(8, 12)}, Children: lines}}}
}
