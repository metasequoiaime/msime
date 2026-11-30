package plugins

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// rowPage is how many rows of a long list the editor lays out at once: a word book can hold 20,000.
const rowPage = 100

// editor is the settings page's plugin editor: pick a kind, fill in the basics and the content, and the host checks and installs it as an import would. The draft lives in the view only; leaving with unsaved changes asks first.
type editor struct {
	s        *section
	cx       *core.Scope
	target   *View
	draft    *core.Signal[*Draft]
	baseline *core.Signal[*Draft]
	// kind is the draft's kind once there is a draft: the form is laid out once per kind, so typing never rebuilds the fields being typed in.
	kind    *core.Signal[string]
	loadErr *core.Signal[string]
	saveErr *core.Signal[string]
	saving  *core.Signal[bool]
	shown   *core.Signal[int]
	bulk    *core.Signal[string]
	bulkErr *core.Signal[string]
}

// editorView opens the editor: target is the installed pack to edit, nil for a new one.
func (s *section) editorView(cx *core.Scope, target *View) core.Node {
	e := &editor{s: s, cx: cx, target: target,
		draft: core.NewSignalFunc[*Draft](cx, nil, never[*Draft]), baseline: core.NewSignalFunc[*Draft](cx, nil, never[*Draft]), kind: core.NewSignal(cx, ""),
		loadErr: core.NewSignal(cx, ""), saveErr: core.NewSignal(cx, ""), saving: core.NewSignal(cx, false), shown: core.NewSignal(cx, rowPage),
		bulk: core.NewSignal(cx, ""), bulkErr: core.NewSignal(cx, "")}
	if target != nil {
		var pack AuthoredPack
		kind, id := target.PackKind, target.ID
		rust.Do(cx, func(ctx context.Context) error {
			return s.call(ctx, map[string]any{"operation": "authoring_load", "kind": kind, "id": id}, &pack)
		}, func(err error) {
			if err != nil {
				e.loadErr.Set(pluginkit.ErrorMessage(cx, err, locales.EditorLoadFailed(cx)))
				return
			}
			e.start(DraftFromPack(pack))
		})
	}
	return core.View{TestID: "editor", Style: core.Style{Gap: 16}, Children: []core.Node{core.Dynamic(e.render)}}
}

// start puts d in the editor as its unchanged baseline.
func (e *editor) start(d Draft) {
	b := d
	e.draft.Set(&d)
	e.baseline.Set(&b)
	e.kind.Set(d.Kind)
}

func (e *editor) dirty() bool {
	d, b := e.draft.Get(), e.baseline.Get()
	return d != nil && (b == nil || !d.Equal(*b))
}

func (e *editor) issue() string {
	if d := e.draft.Get(); d != nil {
		return d.Issue(e.cx)
	}
	return ""
}

// update edits the draft.
func (e *editor) update(edit func(*Draft)) {
	cur := e.draft.GetUntracked()
	if cur == nil {
		return
	}
	next := *cur
	edit(&next)
	e.saveErr.Set("")
	e.draft.Set(&next)
}

func (e *editor) back() {
	leave := func() {
		if e.target != nil {
			e.s.open(View{Kind: viewPack, PackKind: e.target.PackKind, ID: e.target.ID})
			return
		}
		e.s.backToList()
	}
	if !core.Untracked(e.cx, e.dirty) {
		leave()
		return
	}
	e.s.asking.Set(&question{title: locales.DiscardTitle(e.cx), message: locales.DiscardMessage(e.cx), confirm: locales.Discard(e.cx), danger: true, yes: leave})
}

func (e *editor) title(cx *core.Scope) string {
	switch kind := e.kind.Get(); {
	case e.target != nil:
		name := e.target.ID
		if b := e.baseline.Get(); b != nil {
			name = b.Name
		}
		return locales.EditingTitle(cx, name)
	case kind != "":
		return locales.CreatingTitle(cx, pluginkit.KindLabel(cx, kind))
	}
	return locales.CreateTitlePlain(cx)
}

func authoredKindHelp(cx *core.Scope, kind string) string {
	switch kind {
	case pluginkit.KindPhraseTable:
		return locales.AuthoredPhraseHelp(cx)
	case pluginkit.KindCommandTable:
		return locales.AuthoredCommandHelp(cx)
	case pluginkit.KindSymbolSet:
		return locales.AuthoredSymbolHelp(cx)
	}
	return locales.AuthoredWordbookHelp(cx)
}

func (e *editor) render(cx *core.Scope) core.Node {
	nodes := []core.Node{header(cx, e.title(cx), e.back)}
	kind := e.kind.Get()
	if kind == "" {
		if e.target != nil {
			if msg := e.loadErr.Get(); msg != "" {
				return core.View{Style: core.Style{Gap: 12}, Children: append(nodes, noteFunc(cx, func() string { return msg }, "editor-load-error", true))}
			}
			return core.View{Style: core.Style{Gap: 12}, Children: append(nodes, note(cx, locales.EditorLoading(cx), "editor-loading"))}
		}
		// A touch page that routes no K or / mode lists no tables, so it does not make them either.
		tables := !e.s.f.touch || e.s.f.triggers
		var rows []core.Node
		for _, k := range AuthoredKinds {
			if !tables && (k == pluginkit.KindPhraseTable || k == pluginkit.KindCommandTable) {
				continue
			}
			kind := k
			rows = append(rows, row.Row{Title: pluginkit.KindLabel(cx, kind), Help: []string{authoredKindHelp(cx, kind)}, TestID: "create-" + kind,
				Control: ui.Button{Text: locales.Choose(cx), Label: locales.ChooseKind(cx, pluginkit.KindLabel(cx, kind)), Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
					TestID: "create-" + kind + "-button", OnPress: func() {
						e.start(EmptyDraft(kind))
					}}})
		}
		return core.View{Style: core.Style{Gap: 12}, Children: append(nodes, row.Group{Title: locales.PickKind(cx), Rows: rows, TestID: "kinds"})}
	}
	nodes = append(nodes, e.basics(cx, kind))
	switch kind {
	case pluginkit.KindPhraseTable:
		nodes = append(nodes, e.phraseRows(cx))
	case pluginkit.KindCommandTable:
		nodes = append(nodes, e.commandRows(cx))
	case pluginkit.KindSymbolSet:
		nodes = append(nodes, e.symbolGroups(cx))
	case pluginkit.KindWordbook:
		nodes = append(nodes, e.wordRows(cx))
	}
	if kind == pluginkit.KindPhraseTable || kind == pluginkit.KindWordbook {
		nodes = append(nodes, e.bulkGroup(cx, kind))
	}
	nodes = append(nodes, e.saveGroup(cx))
	return core.View{Style: core.Style{Gap: 16}, Children: nodes}
}

// field is a labelled one-line field of the draft.
func field(cx *core.Scope, label, placeholder, id string, value func() string, change func(string), plain bool) core.Node {
	in := ui.Input{Label: label, Placeholder: placeholder, TestID: id, Value: value, OnChange: change, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(120)}}
	if plain {
		in.NoAutoCorrect = true
		in.AutoCapitalize = core.AutoCapitalizeNone
	}
	return core.View{Style: core.Style{Gap: 4, FlexGrow: 1, FlexBasis: core.Pt(160)}, Children: []core.Node{
		ui.Text(label, 12, ui.Medium, ui.ColorsOf(cx).Muted), in}}
}

func (e *editor) str(get func(Draft) string) func() string {
	return func() string {
		if d := e.draft.Get(); d != nil {
			return get(*d)
		}
		return ""
	}
}

func (e *editor) basics(cx *core.Scope, kind string) core.Node {
	label := pluginkit.KindLabel(cx, kind)
	form := core.View{Style: core.Style{Gap: 10, Padding: core.Symmetric(8, 12)}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 10}, Children: []core.Node{
			field(cx, locales.FieldName(cx), locales.NamePlaceholder(cx, label), "field-name", e.str(func(d Draft) string { return d.Name }),
				func(v string) { e.update(func(d *Draft) { d.Name = v }) }, false),
			field(cx, locales.FieldAuthor(cx), "", "field-author", e.str(func(d Draft) string { return d.Author }),
				func(v string) { e.update(func(d *Draft) { d.Author = v }) }, false),
			field(cx, locales.FieldVersion(cx), "", "field-version", e.str(func(d Draft) string { return d.Version }),
				func(v string) { e.update(func(d *Draft) { d.Version = v }) }, true),
			field(cx, locales.FieldLicense(cx), "", "field-license", e.str(func(d Draft) string { return d.License }),
				func(v string) { e.update(func(d *Draft) { d.License = v }) }, true),
		}},
		core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
			ui.Text(locales.FieldDescription(cx), 12, ui.Medium, ui.ColorsOf(cx).Muted),
			ui.Input{Multiline: true, Label: locales.FieldDescription(cx), TestID: "field-description", Value: e.str(func(d Draft) string { return d.Description }),
				OnChange: func(v string) { e.update(func(d *Draft) { d.Description = v }) }, Style: core.Style{MinHeight: core.Pt(64)}},
		}},
	}}
	return row.Group{Title: locales.BasicsGroup(cx), Help: []string{locales.LicenseHelp(cx, DefaultLicense)}, Rows: []core.Node{form}, TestID: "basics"}
}

// indexes lists 0..n-1 of a draft list, at most shown of them.
func indexes(n, shown int) []int {
	n = min(n, shown)
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func (e *editor) moreRows(cx *core.Scope, total func() int) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		t, shown := total(), e.shown.Get()
		if t <= shown {
			return core.View{}
		}
		return core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{
			button(locales.ShowMore(cx, strconv.Itoa(min(rowPage, t-shown)), strconv.Itoa(t)), "show-more", nil, func() { e.shown.Set(e.shown.GetUntracked() + rowPage) })}}
	})
}

func removeAt[T any](list []T, i int) []T {
	if i < 0 || i >= len(list) {
		return list
	}
	return slices.Delete(slices.Clone(list), i, i+1)
}

func (e *editor) phraseRows(cx *core.Scope) core.Node {
	count := func() int { return len(e.draft.Get().Phrases) }
	at := func(i int, get func(pluginkit.Phrase) string) func() string {
		return func() string {
			if l := e.draft.Get().Phrases; i < len(l) {
				return get(l[i])
			}
			return ""
		}
	}
	set := func(i int, edit func(*pluginkit.Phrase)) {
		e.update(func(d *Draft) {
			if i < len(d.Phrases) {
				d.Phrases = slices.Clone(d.Phrases)
				edit(&d.Phrases[i])
			}
		})
	}
	rows := core.Each(func() []int { return indexes(count(), e.shown.Get()) }, strconv.Itoa, func(cx *core.Scope, item func() int, _ func() int) core.Node {
		i := core.Untracked(cx, item)
		n := strconv.Itoa(i + 1)
		return core.View{TestID: "phrase-row-" + n, Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter, Padding: core.Symmetric(4, 12)}, Children: []core.Node{
			ui.Input{Label: locales.PhraseKeyLabel(cx, n), Placeholder: "dz", TestID: "phrase-key-" + n, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
				Value: at(i, func(p pluginkit.Phrase) string { return p.Key }), OnChange: func(v string) { set(i, func(p *pluginkit.Phrase) { p.Key = v }) },
				Style: core.Style{Width: core.Pt(110)}},
			ui.Input{Label: locales.PhraseTextLabel(cx, n), Placeholder: locales.PhraseText(cx), TestID: "phrase-text-" + n,
				Value: at(i, func(p pluginkit.Phrase) string { return p.Text }), OnChange: func(v string) { set(i, func(p *pluginkit.Phrase) { p.Text = v }) },
				Style: core.Style{FlexGrow: 1}},
			ui.Button{Text: locales.Delete(cx), Label: locales.DeletePhrase(cx, n), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: "phrase-delete-" + n,
				OnPress: func() { e.update(func(d *Draft) { d.Phrases = removeAt(d.Phrases, i) }) }},
		}}
	})
	add := core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{
		button(locales.AddOne(cx), "phrase-add", func() bool { return count() >= MaxPhrases }, func() {
			e.shown.Set(max(e.shown.GetUntracked(), len(e.draft.GetUntracked().Phrases)+1))
			e.update(func(d *Draft) { d.Phrases = append(slices.Clone(d.Phrases), pluginkit.Phrase{}) })
		})}}
	n := core.NewMemo(cx, count)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return row.Group{Title: locales.PhrasesEditGroup(cx, strconv.Itoa(n.Get())),
			Help: []string{locales.PhrasesEditHelp(cx, strconv.Itoa(MaxTextUTF16)), locales.CursorHelp(cx)}, TestID: "phrase-rows",
			Rows: []core.Node{rows, e.moreRows(cx, count), add}}
	})
}

func (e *editor) commandRows(cx *core.Scope) core.Node {
	count := func() int { return len(e.draft.Get().Commands) }
	at := func(i int, get func(pluginkit.Command) string) func() string {
		return func() string {
			if l := e.draft.Get().Commands; i < len(l) {
				return get(l[i])
			}
			return ""
		}
	}
	set := func(i int, edit func(*pluginkit.Command)) {
		e.update(func(d *Draft) {
			if i < len(d.Commands) {
				d.Commands = slices.Clone(d.Commands)
				edit(&d.Commands[i])
			}
		})
	}
	rows := core.Each(func() []int { return indexes(count(), count()) }, strconv.Itoa, func(cx *core.Scope, item func() int, _ func() int) core.Node {
		i := core.Untracked(cx, item)
		n := strconv.Itoa(i + 1)
		return core.View{TestID: "command-row-" + n, Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter, Padding: core.Symmetric(4, 12)}, Children: []core.Node{
			ui.Input{Label: locales.CommandTriggerLabel(cx, n), Placeholder: "sig", TestID: "command-trigger-" + n, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
				Value: at(i, func(c pluginkit.Command) string { return c.Trigger }), OnChange: func(v string) { set(i, func(c *pluginkit.Command) { c.Trigger = v }) },
				Style: core.Style{Width: core.Pt(90)}},
			ui.Input{Label: locales.CommandTitleLabel(cx, n), Placeholder: locales.CommandTitlePlaceholder(cx), TestID: "command-title-" + n,
				Value: at(i, func(c pluginkit.Command) string { return c.Title }), OnChange: func(v string) { set(i, func(c *pluginkit.Command) { c.Title = v }) },
				Style: core.Style{Width: core.Pt(120)}},
			ui.Input{Label: locales.CommandTemplateLabel(cx, n), Placeholder: locales.CommandTemplate(cx), TestID: "command-template-" + n,
				Value: at(i, func(c pluginkit.Command) string { return c.Template }), OnChange: func(v string) { set(i, func(c *pluginkit.Command) { c.Template = v }) },
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(160)}},
			ui.Button{Text: locales.Delete(cx), Label: locales.DeleteCommand(cx, n), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: "command-delete-" + n,
				OnPress: func() { e.update(func(d *Draft) { d.Commands = removeAt(d.Commands, i) }) }},
		}}
	})
	add := core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{
		button(locales.AddOne(cx), "command-add", func() bool { return count() >= MaxCommands }, func() {
			e.update(func(d *Draft) { d.Commands = append(slices.Clone(d.Commands), pluginkit.Command{}) })
		})}}
	n := core.NewMemo(cx, count)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return row.Group{Title: locales.CommandsEditGroup(cx, strconv.Itoa(n.Get())), Help: []string{locales.CommandsEditHelp(cx)}, TestID: "command-rows",
			Rows: []core.Node{rows, add}}
	})
}

func (e *editor) symbolGroups(cx *core.Scope) core.Node {
	count := func() int { return len(e.draft.Get().Groups) }
	at := func(i int, get func(DraftGroup) string) func() string {
		return func() string {
			if l := e.draft.Get().Groups; i < len(l) {
				return get(l[i])
			}
			return ""
		}
	}
	set := func(i int, edit func(*DraftGroup)) {
		e.update(func(d *Draft) {
			if i < len(d.Groups) {
				d.Groups = slices.Clone(d.Groups)
				edit(&d.Groups[i])
			}
		})
	}
	groups := core.Each(func() []int { return indexes(count(), count()) }, strconv.Itoa, func(cx *core.Scope, item func() int, _ func() int) core.Node {
		i := core.Untracked(cx, item)
		n := strconv.Itoa(i + 1)
		tabs := []ui.Option[string]{{Value: "symbols", Label: locales.TabSymbols(cx)}, {Value: "kaomoji", Label: locales.TabKaomoji(cx)}}
		form := core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignEnd}, Children: []core.Node{
				core.View{Style: core.Style{Gap: 4}, Children: []core.Node{ui.Text(locales.GroupTab(cx), 12, ui.Medium, ui.ColorsOf(cx).Muted),
					ui.Select[string]{Options: tabs, Label: locales.GroupTabLabel(cx, n), TestID: "group-tab-" + n, Style: core.Style{Width: core.Pt(110)},
						Value: at(i, func(g DraftGroup) string { return g.Tab }), OnChange: func(v string) { set(i, func(g *DraftGroup) { g.Tab = v }) }}}},
				field(cx, locales.GroupTitleField(cx), locales.GroupTitlePlaceholder(cx), "group-title-"+n, at(i, func(g DraftGroup) string { return g.Title }),
					func(v string) { set(i, func(g *DraftGroup) { g.Title = v }) }, false),
				field(cx, locales.GroupKeywordsField(cx), "jiantou arrow", "group-keywords-"+n, at(i, func(g DraftGroup) string { return g.Keywords }),
					func(v string) { set(i, func(g *DraftGroup) { g.Keywords = v }) }, true),
			}},
			row.Row{Title: locales.GroupItemsField(cx), Help: []string{locales.GroupItemsHelp(cx)}, Stacked: true, TestID: "group-items-row-" + n,
				Control: ui.Input{Multiline: true, Label: locales.GroupItemsLabel(cx, n), TestID: "group-items-" + n, Style: core.Style{MinHeight: core.Pt(96)},
					Value: at(i, func(g DraftGroup) string { return g.Items }), OnChange: func(v string) { set(i, func(g *DraftGroup) { g.Items = v }) }}},
			ui.Button{Text: locales.DeleteGroup(cx), Label: locales.DeleteGroupLabel(cx, n), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: "group-delete-" + n,
				OnPress: func() { e.update(func(d *Draft) { d.Groups = removeAt(d.Groups, i) }) }},
		}}
		return row.Group{Title: locales.GroupN(cx, n), Rows: []core.Node{form}, TestID: "symbol-group-" + n}
	})
	add := row.Group{Help: []string{locales.SymbolPlacementHelp(cx)}, Title: locales.MoreGroups(cx), TestID: "group-add-row", Rows: []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: []core.Node{
			button(locales.AddGroup(cx), "group-add", func() bool { return count() >= MaxGroups }, func() {
				e.update(func(d *Draft) { d.Groups = append(slices.Clone(d.Groups), DraftGroup{Tab: "symbols"}) })
			})}}}}
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{groups, add}}
}

func (e *editor) wordRows(cx *core.Scope) core.Node {
	count := func() int { return len(e.draft.Get().Words) }
	at := func(i int, get func(DraftWord) string) func() string {
		return func() string {
			if l := e.draft.Get().Words; i < len(l) {
				return get(l[i])
			}
			return ""
		}
	}
	set := func(i int, edit func(*DraftWord)) {
		e.update(func(d *Draft) {
			if i < len(d.Words) {
				d.Words = slices.Clone(d.Words)
				edit(&d.Words[i])
			}
		})
	}
	rows := core.Each(func() []int { return indexes(count(), e.shown.Get()) }, strconv.Itoa, func(cx *core.Scope, item func() int, _ func() int) core.Node {
		i := core.Untracked(cx, item)
		n := strconv.Itoa(i + 1)
		return core.View{TestID: "word-row-" + n, Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter, Padding: core.Symmetric(4, 12)}, Children: []core.Node{
			ui.Input{Label: locales.WordLabel(cx, n), Placeholder: locales.Word(cx), TestID: "word-" + n, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
				Value: at(i, func(w DraftWord) string { return w.Word }), OnChange: func(v string) { set(i, func(w *DraftWord) { w.Word = v }) }, Style: core.Style{Width: core.Pt(120)}},
			ui.Input{Label: locales.PhoneticLabel(cx, n), Placeholder: locales.Phonetic(cx), TestID: "phonetic-" + n, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
				Value: at(i, func(w DraftWord) string { return w.Phonetic }), OnChange: func(v string) { set(i, func(w *DraftWord) { w.Phonetic = v }) }, Style: core.Style{Width: core.Pt(110)}},
			ui.Input{Label: locales.GlossLabel(cx, n), Placeholder: locales.Gloss(cx), TestID: "gloss-" + n,
				Value: at(i, func(w DraftWord) string { return w.Gloss }), OnChange: func(v string) { set(i, func(w *DraftWord) { w.Gloss = v }) }, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(140)}},
			ui.Button{Text: locales.Delete(cx), Label: locales.DeleteWord(cx, n), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: "word-delete-" + n,
				OnPress: func() { e.update(func(d *Draft) { d.Words = removeAt(d.Words, i) }) }},
		}}
	})
	add := core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{
		button(locales.AddWord(cx), "word-add", func() bool { return count() >= MaxWords }, func() {
			e.shown.Set(max(e.shown.GetUntracked(), len(e.draft.GetUntracked().Words)+1))
			e.update(func(d *Draft) { d.Words = append(slices.Clone(d.Words), DraftWord{}) })
		})}}
	n := core.NewMemo(cx, count)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return row.Group{Title: locales.WordsEditGroup(cx, strconv.Itoa(n.Get())), Help: []string{locales.WordsEditHelp(cx, strconv.Itoa(MaxWords))}, TestID: "word-rows",
			Rows: []core.Node{rows, e.moreRows(cx, count), add}}
	})
}

// bulkGroup is 批量添加: paste lines and append them to the list, the first unreadable line said in place.
func (e *editor) bulkGroup(cx *core.Scope, kind string) core.Node {
	title, help := locales.BulkPhrases(cx), locales.BulkPhrasesHelp(cx)
	if kind == pluginkit.KindWordbook {
		title, help = locales.BulkWords(cx), locales.BulkWordsHelp(cx)
	}
	add := func() {
		text := e.bulk.GetUntracked()
		if kind == pluginkit.KindPhraseTable {
			rows, issue := ParsePhraseLines(cx, text)
			e.bulkErr.Set(issue)
			if issue != "" {
				return
			}
			e.update(func(d *Draft) { d.Phrases = AppendRows(d.Phrases, rows, blankPhrase) })
			e.shown.Set(max(e.shown.GetUntracked(), len(e.draft.GetUntracked().Phrases)))
		} else {
			rows, issue := ParseWordLines(cx, text)
			e.bulkErr.Set(issue)
			if issue != "" {
				return
			}
			e.update(func(d *Draft) { d.Words = AppendRows(d.Words, rows, blankWord) })
			e.shown.Set(max(e.shown.GetUntracked(), len(e.draft.GetUntracked().Words)))
		}
		e.bulk.Set("")
	}
	body := core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: []core.Node{
		row.Row{Title: title, Help: []string{help}, Stacked: true, TestID: "bulk-row",
			Control: ui.Input{Multiline: true, Label: locales.BulkLabel(cx), TestID: "bulk-text", Style: core.Style{MinHeight: core.Pt(96)},
				Value: e.bulk.Get, OnChange: func(v string) { e.bulk.Set(v); e.bulkErr.Set("") }}},
		noteFunc(cx, e.bulkErr.Get, "bulk-issue", true),
		button(locales.BulkAdd(cx), "bulk-add", func() bool { return strings.TrimSpace(e.bulk.Get()) == "" }, add),
	}}
	return row.Group{Title: locales.BulkGroup(cx), Rows: []core.Node{body}, TestID: "bulk"}
}

// saveGroup is 保存: the first problem once something changed, the host's refusal, and the button.
func (e *editor) saveGroup(cx *core.Scope) core.Node {
	editing := e.target != nil
	label, help := locales.SaveNew(cx), locales.SaveNewHelp(cx)
	if editing {
		label, help = locales.SaveEdit(cx), locales.SaveEditHelp(cx)
	}
	save := func() {
		d := e.draft.GetUntracked()
		if d == nil || e.saving.GetUntracked() || d.Issue(cx) != "" {
			return
		}
		e.saving.Set(true)
		e.saveErr.Set("")
		e.s.saveAuthored(d.Pack(), d.ID != "", func(err error) {
			e.saving.Set(false)
			if err != nil {
				e.saveErr.Set(pluginkit.ErrorMessage(cx, err, locales.SaveFailed(cx)))
			}
		})
	}
	issue := func() string {
		if e.dirty() {
			return e.issue()
		}
		return ""
	}
	return row.Group{TestID: "save", Rows: []core.Node{
		core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: []core.Node{
			noteFunc(cx, issue, "draft-issue", true),
			noteFunc(cx, e.saveErr.Get, "save-error", true),
			row.Row{Title: label, Help: []string{help}, TestID: "save-row",
				Control: ui.Button{Text: label, Variant: ui.ButtonPrimary, TestID: "save-button", OnPress: save,
					Disabled: func() bool { return e.saving.Get() || !e.dirty() || e.issue() != "" }}},
		}},
	}}
}
