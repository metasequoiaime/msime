// Package phrases is the 常用语 settings page (route settings:phrases) of the phone hosts: the phrases without a code that the keyboard's 常用语 panel sends with a tap. It reads and writes the shared CommonPhrases.json in the preferences directory through Rust's common_phrases, the same store the keyboard panel reads, so a change shows the next time the panel opens.
//
// On Android it is PhrasesPage: the categories (at most six, local to the device) and the group the panel opens on, each phrase's text, note and category, adding, editing and deleting, and the way to the community phrase packs. On iOS it is CommonPhrasesSettingsView, whose keyboard has no categories or notes: the list, adding and deleting after a confirmation. A change the cloud sync carries is reported to the host (native.common_phrases_changed), which marks it for the next round; before the first read Android's host seeds the starter phrases once (native.common_phrases_seed).
package phrases

import (
	"context"
	"log"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/phrases/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

// ID is the page's route id.
const ID = "phrases"

// communityRoute is where the community phrase packs are browsed.
const communityRoute = "settings:community"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.MessageSquareText, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// page is one showing of the page.
type page struct {
	cx    *core.Scope
	store Store
	// full is Android's page: categories, notes, editing and the community packs. iOS shows the list, adding and deleting.
	full   bool
	shell  platform.Shell
	native bool

	doc     *core.Signal[*Document]
	failed  *core.Signal[bool]
	busy    *core.Signal[bool]
	notice  *core.Signal[string]
	problem *core.Signal[string]
	// gen counts reloads and writes, so a reload that a later write overtook does not replace its document.
	gen int

	// The phrase dialog: open, the phrase edited ("" adds one), and its fields.
	editing  *core.Signal[bool]
	target   *core.Signal[string]
	text     *core.Signal[string]
	note     *core.Signal[string]
	original Phrase

	// The category dialog: open, the category renamed ("" adds one), and its name.
	naming   *core.Signal[bool]
	category *core.Signal[string]
	name     *core.Signal[string]

	// deleting is the phrase iOS asks about before deleting it, "" when none.
	deleting *core.Signal[string]
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	sh := platform.Use(cx)
	p := &page{cx: cx, store: Store{Client: rust.Use(cx), Directory: hostenv.UsePaths(cx).PreferencesDirectory},
		full: c.Platform != hostenv.PlatformIOS, shell: sh, native: sh != nil && sh.Can(platform.CanCallNative),
		doc: core.NewSignalFunc[*Document](cx, nil, nil), failed: core.NewSignal(cx, false), busy: core.NewSignal(cx, false),
		notice: core.NewSignal(cx, ""), problem: core.NewSignal(cx, ""),
		editing: core.NewSignal(cx, false), target: core.NewSignal(cx, ""), text: core.NewSignal(cx, ""), note: core.NewSignal(cx, ""),
		naming: core.NewSignal(cx, false), category: core.NewSignal(cx, ""), name: core.NewSignal(cx, ""),
		deleting: core.NewSignal(cx, "")}
	if p.store.Client == nil {
		return core.View{TestID: "phrases"}
	}
	p.reload(true)
	// Back in the app, the keyboard or another device may have changed the list: read it again, as both hosts do when the page shows again.
	active := core.NewMemo(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive })
	was := true
	cx.Effect(func() {
		now := active.Get()
		if now && !was {
			core.Untracked(cx, func() struct{} { p.reload(false); return struct{}{} })
		}
		was = now
	})

	colors := ui.ColorsOf(cx)
	line := func(id string, text func() string, color func() core.Color) core.Node {
		return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(text, 12.5, ui.Regular, color)
			t.TestID = id
			t.Style.Padding = core.Symmetric(0, 12)
			return t
		}}
	}
	children := []core.Node{
		line("phrases-problem", p.problem.Get, colors.Danger),
		line("phrases-notice", p.notice.Get, colors.Muted),
	}
	if p.full {
		children = append(children, core.Show{When: func() bool { return p.doc.Get() != nil }, Then: p.categoriesGroup})
	}
	children = append(children, p.phrasesGroup(cx), p.actions(cx), p.editor(cx))
	if p.full {
		children = append(children, p.categoryEditor(cx))
	} else {
		children = append(children, p.deleteConfirm(cx))
	}
	return core.View{TestID: "phrases", Style: core.Style{Gap: 16}, Children: children}
}

// reload reads the store. first is the page's first read, before which Android's host seeds the starter phrases. A failed read keeps a list already shown and says why.
func (p *page) reload(first bool) {
	p.gen++
	gen := p.gen
	m := locales.For(p.cx)
	seed := first && p.full && p.native
	var d Document
	rust.Do(p.cx, func(ctx context.Context) error {
		if seed {
			if _, err := p.shell.CallNative(ctx, platform.NativeCommonPhrasesSeed, nil); err != nil {
				log.Printf("phrases: %s: %v", platform.NativeCommonPhrasesSeed, err)
			}
		}
		var err error
		d, err = p.store.Do(ctx, Load())
		return err
	}, func(err error) {
		if gen != p.gen {
			return
		}
		if err != nil {
			if p.doc.GetUntracked() == nil {
				p.failed.Set(true)
			}
			if code := Code(err); code != "" {
				p.problem.Set(Failure(m, code))
			}
			return
		}
		p.failed.Set(false)
		p.doc.Set(&d)
	})
}

// mutate performs action and shows the document it returns, with success as the notice; a refused write says why and reads the store again, so a phrase deleted elsewhere (common_phrases_not_found) leaves the list. adopt names the texts the user wrote, which Android's host takes out of its starter record so they sync like any other phrase.
func (p *page) mutate(action Action, success string, adopt func(Document) []string) {
	if p.busy.GetUntracked() {
		return
	}
	p.busy.Set(true)
	p.notice.Set("")
	p.problem.Set("")
	m := locales.For(p.cx)
	var d Document
	rust.Do(p.cx, func(ctx context.Context) error {
		var err error
		if d, err = p.store.Do(ctx, action); err != nil {
			return err
		}
		if p.native && Synced(action) {
			texts := []string{}
			if adopt != nil {
				texts = adopt(d)
			}
			// As CommonPhrasesStore: the write stands even when the host cannot record it; the next sync compares the whole list.
			if _, err := p.shell.CallNative(ctx, platform.NativeCommonPhrasesChanged, map[string]any{"adopt": texts}); err != nil {
				log.Printf("phrases: %s: %v", platform.NativeCommonPhrasesChanged, err)
			}
		}
		return nil
	}, func(err error) {
		p.busy.Set(false)
		p.gen++
		if err != nil {
			p.problem.Set(Failure(m, Code(err)))
			p.reload(false)
			return
		}
		p.failed.Set(false)
		p.doc.Set(&d)
		p.notice.Set(success)
	})
}

func adoptText(text string) func(Document) []string {
	return func(Document) []string { return []string{text} }
}

// adoptOwn adopts phrase id's text when the user added it: a starter they put in a category is theirs now and belongs in the backup and the sync.
func adoptOwn(id string) func(Document) []string {
	return func(d Document) []string {
		if ph, ok := d.Phrase(id); ok && ph.Own() {
			return []string{ph.Text}
		}
		return nil
	}
}

func (p *page) idle() bool { return !p.busy.Get() && p.doc.Get() != nil }

// categoriesGroup is Android's 分类: the group the panel opens on, each category with its rename and delete, and adding one.
func (p *page) categoriesGroup(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		d := p.doc.Get()
		if d == nil {
			return core.View{}
		}
		m := locales.For(cx)
		busy := func() bool { return !p.idle() }
		options := []ui.Option[string]{{Value: ExpandAll, Label: m.ExpandAll()}, {Value: ExpandNone, Label: m.ExpandNone()}}
		for _, c := range d.Categories {
			options = append(options, ui.Option[string]{Value: c.ID, Label: c.Name})
		}
		rows := []core.Node{selectrow.Row[string]{Title: m.Expanded(), Help: []string{m.ExpandedHelp()}, TestID: "expanded", Options: options,
			Value: func() string { return d.ExpandedCategory }, Disabled: busy,
			OnChange: func(v string) {
				if v != d.ExpandedCategory {
					p.mutate(SetExpandedCategory(v), "", nil)
				}
			}}}
		for i, c := range d.Categories {
			id := "category-" + strconv.Itoa(i)
			rows = append(rows, row.Row{Title: c.Name, TestID: id, Disabled: busy,
				Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					ui.Button{Text: m.RenameCategory(), Label: m.RenameCategoryLabel(c.Name), Variant: ui.ButtonSecondary, TestID: id + "-rename",
						OnPress: func() { p.openCategory(c.ID, c.Name) }},
					ui.Button{Text: m.DeleteCategory(), Label: m.DeleteCategoryLabel(c.Name), Variant: ui.ButtonSecondary, Color: ui.ColorsOf(cx).Danger,
						TestID: id + "-delete", OnPress: func() { p.mutate(RemoveCategory(c.ID), "", nil) }},
				}}})
		}
		rows = append(rows, row.Row{Title: m.AddCategory(), Help: []string{m.AddCategoryHelp(strconv.Itoa(MaxCategories), strconv.Itoa(MaxCategoryUTF16))},
			TestID: "add-category", Disabled: busy,
			Control: ui.Button{Text: m.NewCategory(), Variant: ui.ButtonSecondary, TestID: "add-category-button", OnPress: func() { p.openCategory("", "") }}})
		return row.Group{Title: m.CategoriesGroup(strconv.Itoa(len(d.Categories)), strconv.Itoa(MaxCategories)), Help: []string{m.CategoriesHelp()},
			TestID: "categories-group", Rows: rows}
	})
}

// phrasesGroup is the list, with what stands in its place while it loads, fails or is empty.
func (p *page) phrasesGroup(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		m := locales.For(cx)
		d := p.doc.Get()
		help := []string{m.PhrasesHelpTap()}
		var rows []core.Node
		note := func() string { return "" }
		switch {
		case d == nil && p.failed.Get():
			rows = append(rows, row.Row{Title: m.LoadFailed(), TestID: "load-failed",
				Control: ui.Button{Text: m.Retry(), Variant: ui.ButtonSecondary, TestID: "retry", OnPress: func() {
					p.problem.Set("")
					p.reload(true)
				}}})
		case d == nil:
			note = m.Loading
		default:
			if len(d.Phrases) == 0 {
				note = m.EmptyShort
				if p.full {
					note = m.EmptyFull
				}
			} else if p.full {
				help = append(help, m.PhrasesHelpEdit())
			}
			for i, ph := range d.Phrases {
				rows = append(rows, p.phraseRow(cx, d, i, ph))
			}
		}
		return row.Group{Title: m.PhrasesGroup(), Help: help, Note: note, TestID: "phrases-group", Rows: rows}
	})
}

// phraseRow is one phrase: its text, its note, and its category, edit and delete controls under it.
func (p *page) phraseRow(cx *core.Scope, d *Document, i int, ph Phrase) core.Node {
	m := locales.For(cx)
	id := "phrase-" + strconv.Itoa(i)
	busy := func() bool { return !p.idle() }
	var controls []core.Node
	if p.full && len(d.Categories) > 0 {
		options := []ui.Option[string]{{Value: "", Label: m.Uncategorized()}}
		current := ""
		for _, c := range d.Categories {
			options = append(options, ui.Option[string]{Value: c.ID, Label: c.Name})
			if c.ID == ph.Category {
				current = c.ID
			}
		}
		controls = append(controls, core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
			ui.Select[string]{Options: options, Value: func() string { return current }, Disabled: busy, Label: m.PhraseCategoryLabel(ph.Text),
				TestID: id + "-category", OnChange: func(v string) {
					if v != current {
						p.mutate(Categorize(ph.ID, v), "", adoptOwn(ph.ID))
					}
				}}}})
	} else {
		controls = append(controls, core.View{Style: core.Style{FlexGrow: 1}})
	}
	if p.full {
		controls = append(controls, ui.Button{Text: m.Edit(), Label: m.EditLabel(ph.Text), Variant: ui.ButtonSecondary, TestID: id + "-edit",
			Disabled: busy, OnPress: func() { p.openEditor(ph) }})
	}
	controls = append(controls, ui.Button{Text: m.Delete(), Label: m.DeleteLabel(ph.Text), Variant: ui.ButtonSecondary, Color: ui.ColorsOf(cx).Danger,
		TestID: id + "-delete", Disabled: busy, OnPress: func() {
			if p.full {
				p.mutate(Remove(ph.ID), m.Deleted(), nil)
				return
			}
			p.deleting.Set(ph.ID)
		}})
	var status func() string
	if p.full && ph.Note != "" {
		status = func() string { return m.NoteStatus(ph.Note) }
	}
	return row.Row{Title: ph.Text, Status: status, Stacked: true, TestID: id,
		Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: controls}}
}

// actions is adding a phrase and, on Android, the way to the community phrase packs.
func (p *page) actions(cx *core.Scope) core.Node {
	m := locales.For(cx)
	busy := func() bool { return !p.idle() }
	rows := []core.Node{row.Row{Title: m.AddPhrase(), TestID: "add-phrase", Disabled: busy,
		Control: ui.Button{Text: m.Add(), TestID: "add-phrase-button", OnPress: func() { p.openEditor(Phrase{}) }}}}
	if p.full {
		rows = append(rows, row.Row{Title: m.BrowsePacks(), Help: []string{m.BrowsePacksHelp()}, TestID: "browse-packs",
			Control: ui.Button{Text: m.Browse(), Variant: ui.ButtonSecondary, TestID: "browse-packs-button",
				OnPress: func() { shell.Navigate(p.cx, communityRoute) }}})
	}
	return row.Group{TestID: "phrase-actions", Rows: rows}
}

// openEditor opens the phrase dialog on ph, or empty to add one; an add past the user's 200 is refused before the dialog opens.
func (p *page) openEditor(ph Phrase) {
	if ph.ID == "" {
		if d := p.doc.GetUntracked(); d != nil && d.OwnCount() >= MaxOwnPhrases {
			p.notice.Set("")
			p.problem.Set(Failure(locales.For(p.cx), "common_phrases_limit"))
			return
		}
	}
	p.original = ph
	p.target.Set(ph.ID)
	p.text.Set(ph.Text)
	p.note.Set(ph.Note)
	p.editing.Set(true)
}

// overBy is how far s runs past the limit, 0 within it.
func overBy(s string) int { return max(UTF16Len(s)-MaxPhraseUTF16, 0) }

// editor is the dialog adding or editing a phrase: the text over several lines and, on Android, the note; the primary button stays off while either breaks the store's rules.
func (p *page) editor(cx *core.Scope) core.Node {
	m := locales.For(cx)
	limit := strconv.Itoa(MaxPhraseUTF16)
	textProblem := func() string {
		t := p.text.Get()
		if n := overBy(t); n > 0 {
			return m.TextOver(limit, strconv.Itoa(n))
		}
		if t != "" && !ValidText(t) {
			return m.TextInvalid()
		}
		return ""
	}
	noteProblem := func() string {
		n := p.note.Get()
		if over := overBy(n); over > 0 {
			return m.NoteOver(limit, strconv.Itoa(over))
		}
		if !ValidNote(n) {
			return m.NoteInvalid()
		}
		return ""
	}
	valid := func() bool { return ValidText(p.text.Get()) && (!p.full || ValidNote(p.note.Get())) }
	fields := []core.Node{row.Row{Title: m.TextLabel(), Problem: textProblem, Stacked: true, TestID: "phrase-text-row",
		Control: ui.Input{Value: p.text.Get, OnChange: p.text.Set, Multiline: true, Placeholder: m.TextPlaceholder(), Label: m.TextLabel(),
			AutoCapitalize: core.AutoCapitalizeSentences, Style: core.Style{MinHeight: core.Pt(72)}, TestID: "phrase-text"}}}
	description := m.TextRuleShort(limit)
	if p.full {
		description = m.TextRule(limit)
		fields = append(fields, row.Row{Title: m.NoteLabel(), Problem: noteProblem, Stacked: true, TestID: "phrase-note-row",
			Control: ui.Input{Value: p.note.Get, OnChange: p.note.Set, Multiline: true, Placeholder: m.NotePlaceholder(), Label: m.NoteLabel(),
				Style: core.Style{MinHeight: core.Pt(48)}, TestID: "phrase-note"}})
	}
	save := func() {
		if !valid() {
			return
		}
		text, note := p.text.GetUntracked(), p.note.GetUntracked()
		p.editing.Set(false)
		var notePtr *string
		if p.full {
			notePtr = &note
		}
		if p.original.ID == "" {
			p.mutate(Add(text, notePtr), m.Added(), adoptText(text))
			return
		}
		if text == p.original.Text && note == p.original.Note {
			return
		}
		p.mutate(Replace(p.original.ID, text, notePtr), m.Edited(), adoptText(text))
	}
	title := func() string {
		if p.target.Get() == "" {
			return m.AddPhrase()
		}
		return m.EditPhraseTitle()
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		primary := m.Add()
		if p.target.Get() != "" {
			primary = m.Save()
		}
		return ui.Dialog{Open: p.editing.Get, OnOpenChange: func(o bool, _ base.Reason) { p.editing.Set(o) }, Title: title(), Description: description,
			TestID: "phrase-editor", Children: []core.Node{core.View{Style: core.Style{Gap: 4}, Children: fields}},
			Footer: []core.Node{
				ui.Button{Text: m.Cancel(), Variant: ui.ButtonSecondary, TestID: "phrase-editor-cancel", OnPress: func() { p.editing.Set(false) }},
				ui.Button{Text: primary, TestID: "phrase-editor-save", Disabled: func() bool { return !valid() }, OnPress: save},
			}}
	})
}

// openCategory opens the category dialog on category id named name, or empty to add one.
func (p *page) openCategory(id, name string) {
	p.category.Set(id)
	p.name.Set(name)
	p.naming.Set(true)
}

// categoryEditor is the dialog adding or renaming a category; the store trims the name and checks its rules.
func (p *page) categoryEditor(cx *core.Scope) core.Node {
	m := locales.For(cx)
	save := func() {
		name := p.name.GetUntracked()
		if strings.TrimSpace(name) == "" {
			return
		}
		p.naming.Set(false)
		if id := p.category.GetUntracked(); id != "" {
			p.mutate(RenameCategory(id, name), "", nil)
			return
		}
		p.mutate(AddCategory(name), "", nil)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		title := m.AddCategory()
		if p.category.Get() != "" {
			title = m.EditCategoryTitle()
		}
		return ui.Dialog{Open: p.naming.Get, OnOpenChange: func(o bool, _ base.Reason) { p.naming.Set(o) }, Title: title,
			Description: m.CategoryRule(strconv.Itoa(MaxCategoryUTF16)), TestID: "category-editor",
			Children: []core.Node{ui.Input{Value: p.name.Get, OnChange: p.name.Set, Placeholder: m.CategoryName(), Label: m.CategoryNameLabel(),
				OnSubmit: func(string) { save() }, TestID: "category-name"}},
			Footer: []core.Node{
				ui.Button{Text: m.Cancel(), Variant: ui.ButtonSecondary, TestID: "category-editor-cancel", OnPress: func() { p.naming.Set(false) }},
				ui.Button{Text: m.Save(), TestID: "category-editor-save", Disabled: func() bool { return strings.TrimSpace(p.name.Get()) == "" }, OnPress: save},
			}}
	})
}

// deleteConfirm is iOS's question before deleting a phrase, which shows its text.
func (p *page) deleteConfirm(cx *core.Scope) core.Node {
	m := locales.For(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		id := p.deleting.Get()
		text := ""
		if d := p.doc.GetUntracked(); d != nil {
			if ph, ok := d.Phrase(id); ok {
				text = ph.Text
			}
		}
		return ui.AlertDialog{Open: func() bool { return p.deleting.Get() != "" }, OnOpenChange: func(o bool, _ base.Reason) {
			if !o {
				p.deleting.Set("")
			}
		}, Title: m.DeleteTitle(), Description: text, TestID: "delete-confirm", Actions: []ui.AlertAction{
			{Text: m.Cancel(), Variant: ui.ButtonSecondary, TestID: "delete-confirm-cancel"},
			{Text: m.Delete(), Color: ui.ColorsOf(cx).Danger, TestID: "delete-confirm-ok", OnPress: func() {
				if id != "" {
					p.mutate(Remove(id), m.Deleted(), nil)
				}
			}},
		}}
	})
}
