package dictionary

import (
	"context"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/dictionary/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// newWordWeight is the weight a new entry starts at, and cantoneseNewWordWeight a new Cantonese word's (CANTONESE_NEW_WORD_WEIGHT, the weight the Cantonese scheme ranks a user's word with).
const (
	newWordWeight          = 10
	cantoneseNewWordWeight = 100000
)

// maxWeight is the largest weight the host accepts.
const maxWeight = 100_000_000

// entryForm is the entry being added or edited; previous is nil for a new one.
type entryForm struct {
	key, value *core.Signal[string]
	weight     *core.Signal[float64]
	previous   *Entry
}

// lookupGroup is 本地词库管理: the dictionary select over the personal dictionary's paged table, or a language dictionary's lookup.
func (p *page) lookupGroup(cx *core.Scope) core.Node {
	options := []ui.Option[string]{}
	for _, k := range kinds {
		options = append(options, ui.Option[string]{Value: string(k), Label: kindTitle(locales.For(cx), k)})
	}
	for _, r := range resources {
		options = append(options, ui.Option[string]{Value: resourceOption(r), Label: resourceTitle(locales.For(cx), r)})
	}
	value := func() string {
		if r := p.resource.Get(); r != "" {
			return resourceOption(r)
		}
		return string(p.kind.Get())
	}
	choose := func(v string) {
		p.form.Set(nil)
		p.search.Set("")
		p.entries.Set(nil)
		if r := resourceFromOption(v); r != "" {
			p.resource.Set(r)
			return
		}
		kind := Kind(v)
		p.resource.Set("")
		p.kind.Set(kind)
		p.format.Set(formatForKind(kind, p.format.GetUntracked()))
	}
	pick := row.Row{Title: locales.DictionaryLabel(cx), TestID: "lookup-kind",
		Control: ui.Select[string]{Options: options, Value: value, OnChange: choose, Label: locales.LookupKindLabel(cx), TestID: "lookup-kind-select",
			Style: core.Style{MinWidth: core.Pt(200)}}}
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		if r := p.resource.Get(); r != "" {
			return newResourceLookup(cx, p, r)
		}
		return p.personalLookup(cx)
	})
	return row.Group{Title: locales.LookupGroup(cx), Help: []string{locales.LookupHelp(cx)}, TestID: "lookup",
		Rows: []core.Node{pick, content}}
}

// personalLookup is the search field, the entry form, the table of the current page and its footer.
func (p *page) personalLookup(cx *core.Scope) core.Node {
	search := row.Row{Title: locales.SearchLabel(cx), Stacked: true, TestID: "lookup-search",
		Control: ui.Input{Value: p.search.Get, OnChange: p.search.Set, Placeholder: locales.SearchPlaceholder(cx), Label: locales.SearchLabel(cx),
			NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, TestID: "lookup-search-input", Style: core.Style{FlexGrow: 1}}}
	children := []core.Node{search}
	if p.mobile {
		children = append(children, p.feedback(cx))
	}
	children = append(children,
		core.Dynamic(func(cx *core.Scope) core.Node {
			f := p.form.Get()
			if f == nil {
				return core.View{}
			}
			return p.formView(cx, f)
		}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			return entryTable(cx, entryTableSpec{kind: string(p.kind.Get()), entries: p.entries.Get(), busy: p.busy.Get, empty: p.status.Get,
				emptyKind: kindTitle(locales.For(cx), p.kind.Get()), personal: true, allowBundled: p.allowBundled(),
				onEdit: p.edit, onRemove: p.askRemove})
		}),
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(8, 12), Wrap: core.Wrap},
			Children: []core.Node{
				ui.Button{Text: locales.AddEntry(cx), Variant: ui.ButtonSecondary, Disabled: p.busy.Get, TestID: "add-entry", OnPress: p.add},
				core.View{Style: core.Style{FlexGrow: 1}},
				pagination(cx, paginationSpec{busy: p.busy.Get, offset: p.offset.Get, hasMore: p.hasMore.Get, status: p.status.Get,
					turn: func(offset int) { p.list(offset, false) }, testID: "lookup"}),
			}},
	)
	return core.View{Children: children}
}

// allowBundled reports whether bundled entries can be re-weighted or deleted: the macOS settings allow it for the bundled quick phrases; elsewhere the bundled dictionary stays read-only.
func (p *page) allowBundled() bool {
	return p.platform == hostenv.PlatformMacOS && p.kind.Get() == KindQuickPhrase
}

func (p *page) newForm(key, value string, weight int64, previous *Entry) *entryForm {
	return &entryForm{key: core.NewSignal(p.cx, key), value: core.NewSignal(p.cx, value), weight: core.NewSignal(p.cx, float64(weight)), previous: previous}
}

// add opens an empty form.
func (p *page) add() {
	weight := int64(newWordWeight)
	if p.kind.GetUntracked() == KindCantonese {
		weight = cantoneseNewWordWeight
	}
	p.form.Set(p.newForm("", "", weight, nil))
}

// edit opens the form on e.
func (p *page) edit(e Entry) {
	previous := e
	p.form.Set(p.newForm(e.Key, e.Value, e.Weight, &previous))
}

// formView is the entry form: 编码, 词条 (短语 for quick phrases), 权重, 保存 and 取消, with the code rule of the kind always under it.
func (p *page) formView(cx *core.Scope, f *entryForm) core.Node {
	colors := ui.ColorsOf(cx)
	kind := p.kind.GetUntracked()
	bundled := f.previous != nil && f.previous.bundled()
	field := func(title string, help []string, control core.Node) core.Node {
		head := []core.Node{ui.Text(title, 12, ui.Medium, colors.Muted)}
		if len(help) > 0 {
			head = append(head, row.Help{Title: title, Paragraphs: help, TestID: "entry-value-help"})
		}
		return core.View{Style: core.Style{Gap: 4, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(120)}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: head}, control}}
	}
	valueTitle, valueHelp := locales.EntryWord(cx), []string(nil)
	if kind == KindQuickPhrase {
		valueTitle, valueHelp = locales.EntryPhrase(cx), []string{locales.CursorHelp(cx)}
	}
	fields := []core.Node{
		field(locales.EntryCode(cx), nil, ui.Input{Value: f.key.Get, OnChange: f.key.Set, Readonly: bundled, Label: locales.EntryCode(cx),
			NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, TestID: "entry-key"}),
		field(valueTitle, valueHelp, ui.Input{Value: f.value.Get, OnChange: f.value.Set, Readonly: bundled, Label: valueTitle,
			NoAutoCorrect: true, TestID: "entry-value"}),
		core.View{Style: core.Style{Gap: 4, Width: core.Pt(140)}, Children: []core.Node{
			ui.Text(locales.EntryWeight(cx), 12, ui.Medium, colors.Muted),
			ui.NumberInput{Value: f.weight.Get, OnChange: f.weight.Set, Min: 1, Max: maxWeight, Step: 1, HideSteppers: true,
				Label: locales.EntryWeight(cx), TestID: "entry-weight"}}},
	}
	actions := core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignEnd}, Children: []core.Node{
		ui.Button{Text: locales.Save(cx), Variant: ui.ButtonPrimary, Disabled: p.busy.Get, TestID: "entry-save", OnPress: p.save},
		ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, Disabled: p.busy.Get, TestID: "entry-cancel", OnPress: func() { p.form.Set(nil) }},
	}}
	children := []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 10, AlignItems: core.AlignEnd, Wrap: core.Wrap},
		Children: append(fields, actions)}}
	if hint := keyHint(locales.For(cx), kind); hint != "" {
		t := ui.Text(hint, 11.5, ui.Regular, colors.Muted)
		t.TestID = "entry-key-hint"
		children = append(children, t)
	}
	return core.View{TestID: "entry-form", Style: core.Style{Gap: 6, Padding: core.Symmetric(8, 12)}, Children: children}
}

// save adds or replaces the form's entry; a bundled entry only takes a new weight.
func (p *page) save() {
	f := p.form.GetUntracked()
	if f == nil {
		return
	}
	kind := p.kind.GetUntracked()
	weight := int64(f.weight.GetUntracked())
	var replacement Entry
	if f.previous != nil && f.previous.bundled() {
		replacement = *f.previous
		replacement.Weight = weight
	} else {
		replacement = Entry{Kind: string(kind), Key: strings.TrimSpace(f.key.GetUntracked()), Value: f.value.GetUntracked(), Weight: weight}
	}
	if replacement.Key == "" || replacement.Value == "" {
		p.err.Set(locales.EmptyEntry(p.cx))
		return
	}
	prefix := "ui-add"
	offset := 0
	if f.previous != nil {
		prefix, offset = "ui-edit", p.offset.GetUntracked()
	}
	id := newRequestID(prefix)
	previous := f.previous
	m := locales.For(p.cx)
	p.action(func(ctx context.Context) error { return p.api.edit(ctx, previous, &replacement, id) },
		func() {
			p.form.Set(nil)
			p.changed()
			p.reload(offset)
		},
		func(err error) string { return errorMessage(m, err, m.SaveFailed(kindLabel(m, kind)), kind) }, false)
}

// askRemove confirms before e is deleted.
func (p *page) askRemove(e Entry) {
	m := locales.For(p.cx)
	p.confirm.ask(confirmation{title: m.RemoveTitle(), message: m.RemoveMessage(e.Value, e.Key), confirm: m.Remove(), danger: true,
		yes: func() { p.remove(e) }})
}

// remove deletes e and lists the page again, or the one before it when e was the last entry of a later page.
func (p *page) remove(e Entry) {
	kind := p.kind.GetUntracked()
	id := newRequestID("ui-remove")
	m := locales.For(p.cx)
	entry := e
	p.action(func(ctx context.Context) error { return p.api.edit(ctx, &entry, nil, id) },
		func() {
			offset := p.offset.GetUntracked()
			if len(p.entries.GetUntracked())-1 == 0 && offset > 0 {
				offset = max(0, offset-PageSize)
			}
			p.changed()
			p.reload(offset)
		},
		func(err error) string { return errorMessage(m, err, m.RemoveFailed(kindLabel(m, kind)), kind) }, false)
}

// entryTableSpec is what one table of entries shows.
type entryTableSpec struct {
	kind    string
	entries []Entry
	busy    func() bool
	// empty is what shows instead of an empty table: the page status, else the hint to search emptyKind.
	empty     func() string
	emptyKind string
	// personal tables show the weight, the source and the actions; a language dictionary's shows code and word alone.
	personal     bool
	allowBundled bool
	onEdit       func(Entry)
	onRemove     func(Entry)
}

// entryTable lays out a page of entries as columns (DictionaryEntryList).
func entryTable(cx *core.Scope, s entryTableSpec) core.Node {
	colors := ui.ColorsOf(cx)
	if len(s.entries) == 0 {
		text := func() string {
			if t := s.empty(); t != "" {
				return t
			}
			return locales.SearchHint(cx, s.emptyKind)
		}
		t := ui.Textf(text, 12, ui.Regular, colors.Muted)
		t.TestID = "entries-empty"
		return core.View{Style: core.Style{Padding: core.Symmetric(16, 12), AlignItems: core.AlignCenter}, Children: []core.Node{t}}
	}
	reading := s.kind == string(ResourceJapanese) || s.kind == string(ResourceKoreanHanja)
	codeTitle, wordTitle := locales.ColumnCode(cx), locales.ColumnWord(cx)
	if reading {
		codeTitle = locales.ColumnReading(cx)
	}
	if s.kind == string(KindQuickPhrase) {
		wordTitle = locales.ColumnPhrase(cx)
	}
	cell := func(node core.Node, grow float32, width core.Points, end bool) core.Node {
		style := core.Style{FlexGrow: grow, FlexShrink: 1, MinWidth: core.Pt(0)}
		if width > 0 {
			style = core.Style{Width: core.Pt(width), FlexShrink: 0}
		}
		if end {
			style.AlignItems = core.AlignEnd
		}
		return core.View{Style: style, Children: []core.Node{node}}
	}
	header := []core.Node{
		cell(ui.Text(codeTitle, 11.5, ui.Medium, colors.Muted), 1, 0, false),
		cell(ui.Text(wordTitle, 11.5, ui.Medium, colors.Muted), 2, 0, false),
	}
	if s.personal {
		header = append(header,
			cell(ui.Text(locales.ColumnWeight(cx), 11.5, ui.Medium, colors.Muted), 0, 80, true),
			cell(ui.Text(locales.ColumnSource(cx), 11.5, ui.Medium, colors.Muted), 0, 44, false),
			cell(ui.Text(locales.ColumnActions(cx), 11.5, ui.Medium, colors.Muted), 0, 140, true))
	}
	rows := []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(6, 12)}, Children: header}}
	for i, e := range s.entries {
		entry := e
		id := fmt.Sprintf("entry-%d", i)
		code := ui.Text(e.Key, 12.5, ui.Regular, colors.Text)
		code.Style.FontFamily = ui.Mono
		code.MaxLines = 1
		code.TestID = id + "-key"
		word := ui.Text(e.Value, 13, ui.Regular, colors.Text)
		word.MaxLines = 1
		word.TestID = id + "-value"
		cells := []core.Node{cell(code, 1, 0, false), cell(word, 2, 0, false)}
		if s.personal {
			source := locales.SourceUser(cx)
			if e.bundled() {
				source = locales.SourceBundled(cx)
			}
			var actions []core.Node
			if (!e.bundled() || s.allowBundled) && s.onEdit != nil && s.onRemove != nil {
				editText := locales.Edit(cx)
				if e.bundled() {
					editText = locales.Reweight(cx)
				}
				actions = []core.Node{
					ui.Button{Text: editText, Variant: ui.ButtonGhost, Size: ui.SizeSmall, Disabled: s.busy, TestID: id + "-edit",
						Label: editText + " " + e.Value, OnPress: func() { s.onEdit(entry) }},
					ui.Button{Text: locales.Remove(cx), Variant: ui.ButtonGhost, Size: ui.SizeSmall, Disabled: s.busy, TestID: id + "-remove",
						Label: locales.Remove(cx) + " " + e.Value, OnPress: func() { s.onRemove(entry) }},
				}
			}
			cells = append(cells,
				cell(ui.Text(fmt.Sprint(e.Weight), 12, ui.Regular, colors.Muted), 0, 80, true),
				cell(ui.Text(source, 11.5, ui.Regular, colors.Muted), 0, 44, false),
				core.View{Style: core.Style{Width: core.Pt(140), FlexShrink: 0, Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 2}, Children: actions})
		}
		rows = append(rows, core.View{TestID: id, Label: e.Key + " " + e.Value, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			MinHeight: core.Pt(34), Padding: core.Symmetric(2, 12)}, Children: cells})
	}
	return core.View{TestID: "entries", Label: locales.ResultsLabel(cx), Children: rows}
}

// paginationSpec is one 上一页 / 下一页 footer.
type paginationSpec struct {
	busy, hasMore func() bool
	offset        func() int
	status        func() string
	turn          func(offset int)
	testID        string
}

// pagination is the footer's 上一页, the page status and 下一页 (DictionaryPagination).
func pagination(cx *core.Scope, s paginationSpec) core.Node {
	colors := ui.ColorsOf(cx)
	status := ui.Textf(s.status, 12, ui.Regular, colors.Muted)
	status.TestID = s.testID + "-status"
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
		ui.Button{Text: locales.PreviousPage(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: s.testID + "-previous",
			Disabled: func() bool { return s.busy() || s.offset() == 0 },
			OnPress:  func() { s.turn(max(0, s.offset()-PageSize)) }},
		status,
		ui.Button{Text: locales.NextPage(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: s.testID + "-next",
			Disabled: func() bool { return s.busy() || !s.hasMore() },
			OnPress:  func() { s.turn(s.offset() + PageSize) }},
	}}
}

// resourceLookup is a published language dictionary searched and paged by the host; it never reaches the personal dictionary's validation or writes (ResourceDictionaryLookup).
type resourceLookup struct {
	p         *page
	kind      Resource
	query     *core.Signal[string]
	offset    *core.Signal[int]
	entries   *core.Signal[[]Entry]
	hasMore   *core.Signal[bool]
	available *core.Signal[bool]
	busy      *core.Signal[bool]
	err       *core.Signal[string]
	gen       int
	stop      func() bool
}

func newResourceLookup(cx *core.Scope, p *page, kind Resource) core.Node {
	l := &resourceLookup{p: p, kind: kind, query: core.NewSignal(cx, ""), offset: core.NewSignal(cx, 0), entries: core.NewSignalFunc[[]Entry](cx, nil, nil),
		hasMore: core.NewSignal(cx, false), available: core.NewSignal(cx, true), busy: core.NewSignal(cx, true), err: core.NewSignal(cx, "")}
	cx.Effect(func() {
		query, offset := l.query.Get(), l.offset.Get()
		core.Untracked(cx, func() bool { l.schedule(cx, query, offset); return true })
	})
	cx.Cleanup(func() {
		if l.stop != nil {
			l.stop()
		}
	})
	colors := ui.ColorsOf(cx)
	m := locales.For(cx)
	status := func() string {
		switch {
		case l.busy.Get():
			return locales.Querying(cx)
		case l.err.Get() != "":
			return locales.LookupFailed(cx)
		case !l.available.Get():
			return locales.ResourceMissing(cx, resourceTitle(m, kind))
		}
		return pageStatus(locales.For(cx), l.offset.Get(), len(l.entries.Get()), l.hasMore.Get())
	}
	note := locales.ResourceReadonly(cx)
	switch kind {
	case ResourceJapanese:
		note = locales.ResourceReadonlyJapanese(cx)
	case ResourceKoreanHanja:
		note = locales.ResourceReadonlyKorean(cx)
	}
	search := row.Row{Title: locales.SearchLabel(cx), Status: func() string { return note }, Stacked: true, TestID: "resource-search",
		Control: ui.Input{Value: l.query.Get, OnChange: func(text string) { l.query.Set(text); l.offset.Set(0) },
			Placeholder: resourcePlaceholder(m, kind), Label: locales.SearchLabel(cx), NoAutoCorrect: true,
			AutoCapitalize: core.AutoCapitalizeNone, TestID: "resource-search-input", Style: core.Style{FlexGrow: 1}}}
	errLine := core.Show{When: func() bool { return l.err.Get() != "" }, Then: func(*core.Scope) core.Node {
		t := ui.Textf(l.err.Get, 12, ui.Regular, colors.Danger)
		t.TestID = "resource-error"
		return core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{t}}
	}}
	table := core.Dynamic(func(cx *core.Scope) core.Node {
		return entryTable(cx, entryTableSpec{kind: string(kind), entries: l.entries.Get(), busy: l.busy.Get, empty: status,
			emptyKind: resourceTitle(m, kind)})
	})
	footer := core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Padding: core.Symmetric(8, 12)}, Children: []core.Node{
		pagination(cx, paginationSpec{busy: l.busy.Get, offset: l.offset.Get, status: status,
			hasMore: func() bool { return l.hasMore.Get() && l.available.Get() }, turn: l.offset.Set, testID: "resource"}),
	}}
	return core.View{TestID: "resource-lookup", Children: []core.Node{search, errLine, table, footer}}
}

// schedule browses once typing pauses; an answer to an older query or page is dropped.
func (l *resourceLookup) schedule(cx *core.Scope, query string, offset int) {
	if l.stop != nil {
		l.stop()
	}
	l.gen++
	gen := l.gen
	l.busy.Set(true)
	l.err.Set("")
	l.stop = cx.AfterFunc(queryDelay, func() {
		var got browsePage
		m := locales.For(cx)
		rust.Do(cx, func(ctx context.Context) error {
			var err error
			got, err = l.p.api.browse(ctx, offset, PageSize, string(l.kind), strings.TrimSpace(query))
			return err
		}, func(err error) {
			if gen != l.gen {
				return
			}
			l.busy.Set(false)
			if err != nil {
				l.entries.Set(nil)
				l.hasMore.Set(false)
				l.available.Set(true)
				l.err.Set(errorMessage(m, err, m.ReadRetry(), ""))
				return
			}
			entries := make([]Entry, 0, len(got.Entries))
			for _, e := range got.Entries {
				if e.Kind == string(l.kind) {
					entries = append(entries, e)
				}
			}
			l.entries.Set(entries)
			l.hasMore.Set(got.HasMore)
			l.available.Set(got.Available == nil || *got.Available)
		})
	})
}
