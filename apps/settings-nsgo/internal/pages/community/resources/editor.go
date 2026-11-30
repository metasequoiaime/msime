package resources

import (
	"context"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/community/resources/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
)

// EntryKinds are the shared entry kinds in the editor's order.
var EntryKinds = []string{"pinyin", "wubi", "quick", "english"}

// ParseWeight reads the weight field as JavaScript's Number does for the integers it accepts: blank is 0, surrounding spaces do not count, and only a non-negative safe integer is a weight.
func ParseWeight(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f > 1<<53-1 {
		return 0, false
	}
	return int64(f), true
}

// AddEntry adds a word typed in the editor to entries: the code trimmed and not empty, the word not empty, a non-negative integer weight, no second entry of the same kind, code and word, at most MaxEntries. ok is false, entries as they were, when the word is refused.
func AddEntry(entries []Word, kind, code, word, weight string) ([]Word, bool) {
	w, valid := ParseWeight(weight)
	code = strings.TrimSpace(code)
	if !valid || code == "" || word == "" || len(entries) >= MaxEntries {
		return entries, false
	}
	for _, e := range entries {
		if e.Kind == kind && e.Code == code && e.Word == word {
			return entries, false
		}
	}
	return append(append([]Word(nil), entries...), Word{Kind: kind, Code: code, Word: word, Weight: w}), true
}

// Publishable reports whether a publication may go out (useCommunityResourcePublication's submit): a valid name and description, a reply's non-empty prompt of at most MaxPromptChars characters or a dictionary's entries, and for a new one the rights agreement.
func Publishable(kind, name, description, prompt string, entries []Word, update, agreed bool) bool {
	f := kit.PublishFields(name, description)
	if !f.NameValid || !f.DescriptionOK || (!update && !agreed) {
		return false
	}
	if kind == KindReply {
		return strings.TrimSpace(prompt) != "" && utf8.RuneCountInString(prompt) <= MaxPromptChars
	}
	return len(entries) > 0
}

func (v *gallery) entryKindLabel(cx *core.Scope, kind string) string {
	switch kind {
	case "wubi":
		return locales.EntryWubi(cx)
	case "quick":
		return locales.EntryQuick(cx)
	case "english":
		return locales.EntryEnglish(cx)
	}
	return locales.EntryPinyin(cx)
}

// editorDialog publishes a new resource of the gallery's kind or a new version of one's own (CommunityResourceEditor).
func (v *gallery) editorDialog(cx *core.Scope) core.Node {
	existing := v.editor.Get()
	if existing == nil {
		return core.View{}
	}
	update := existing.ID != ""
	id := existing.ID
	if !update {
		// A new publication's id is chosen here and kept across retries, so the server tells a retry from a second publication.
		id = kit.UUID()
	}
	name := core.NewSignal(cx, existing.Name)
	description := core.NewSignal(cx, existing.Description)
	prompt := core.NewSignal(cx, existing.PromptText())
	entries := core.NewSignalFunc[[]Word](cx, append([]Word(nil), existing.Content.Entries...), func(a, b []Word) bool { return false })
	entryKind := core.NewSignal(cx, "pinyin")
	code := core.NewSignal(cx, "")
	word := core.NewSignal(cx, "")
	weight := core.NewSignal(cx, DefaultWeight)
	agreed := core.NewSignal(cx, false)
	failure := core.NewSignal(cx, "")
	signIn := core.NewSignal(cx, false)
	busy := core.NewSignal(cx, false)
	kind := KindTitle(cx, v.kind)
	closeDialog := func() {
		if !busy.GetUntracked() {
			v.editor.Set(nil)
		}
	}
	addEntry := func() {
		next, ok := AddEntry(entries.GetUntracked(), entryKind.GetUntracked(), code.GetUntracked(), word.GetUntracked(), weight.GetUntracked())
		if !ok {
			failure.Set(locales.EntryInvalid(cx, strconv.Itoa(MaxEntries)))
			return
		}
		entries.Set(next)
		code.Set("")
		word.Set("")
		failure.Set("")
	}
	submit := func() {
		if busy.GetUntracked() {
			return
		}
		if !Publishable(v.kind, name.GetUntracked(), description.GetUntracked(), prompt.GetUntracked(), entries.GetUntracked(), update, agreed.GetUntracked()) {
			if update {
				failure.Set(locales.InvalidUpdate(cx))
			} else {
				failure.Set(locales.InvalidPublication(cx))
			}
			return
		}
		f := kit.PublishFields(name.GetUntracked(), description.GetUntracked())
		content := Content{Entries: entries.GetUntracked()}
		if v.kind == KindReply {
			p := prompt.GetUntracked()
			content = Content{Prompt: &p}
		}
		busy.Set(true)
		failure.Set("")
		signIn.Set(false)
		revision := existing.Revision
		rust.Do(cx, func(ctx context.Context) error {
			return v.api.publish(ctx, id, v.kind, f.Name, f.Description, content, revision)
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				failure.Set(Message(cx, err))
				signIn.Set(kit.NeedsSignIn(err))
				return
			}
			v.published(update, id)
		})
	}
	label := func(s string) core.Node { return ui.Text(s, 12, ui.Medium, ui.ColorsOf(cx).Muted) }
	fields := []core.Node{
		label(locales.NameLabel(cx)),
		ui.Input{Label: locales.NameAria(cx), TestID: "editor-name", Value: name.Get, Disabled: busy.Get, MaxLength: 2 * kit.NameLimit,
			OnChange: func(s string) { name.Set(kit.BoundName(s)) }},
		label(locales.DescriptionLabel(cx)),
		ui.Input{Multiline: true, Label: locales.DescriptionAria(cx), TestID: "editor-description", Value: description.Get, Disabled: busy.Get, OnChange: description.Set},
	}
	if !update {
		fields = append(fields, ui.Checkbox{Text: locales.Agreement(cx), Label: locales.Agreement(cx), TestID: "editor-agree", Checked: agreed.Get, OnChange: agreed.Set, Disabled: busy.Get})
	}
	if v.kind == KindReply {
		fields = append(fields, label(locales.PromptLabel(cx)),
			ui.Input{Multiline: true, Label: locales.PromptAria(cx), TestID: "editor-prompt", Value: prompt.Get, Disabled: busy.Get, MaxLength: MaxPromptChars, OnChange: prompt.Set})
	} else {
		var kinds []ui.Option[string]
		for _, k := range EntryKinds {
			kinds = append(kinds, ui.Option[string]{Value: k, Label: v.entryKindLabel(cx, k)})
		}
		fields = append(fields,
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignEnd}, Children: []core.Node{
				ui.Select[string]{Options: kinds, Value: entryKind.Get, OnChange: entryKind.Set, Disabled: busy.Get, Label: locales.EntryKindAria(cx), TestID: "editor-entry-kind"},
				ui.Input{Label: locales.EntryCodeAria(cx), Placeholder: locales.EntryCode(cx), TestID: "editor-code", Value: code.Get, OnChange: code.Set, Disabled: busy.Get, Style: core.Style{Width: core.Pt(110)}},
				ui.Input{Label: locales.EntryWordAria(cx), Placeholder: locales.EntryWord(cx), TestID: "editor-word", Value: word.Get, OnChange: word.Set, Disabled: busy.Get, Style: core.Style{Width: core.Pt(130)}},
				ui.Input{Label: locales.EntryWeightAria(cx), Placeholder: locales.EntryWeight(cx), TestID: "editor-weight", Value: weight.Get, OnChange: weight.Set, Disabled: busy.Get,
					KeyboardType: core.KeyboardNumber, Style: core.Style{Width: core.Pt(90)}},
				ui.Button{Text: locales.AddEntry(cx), Variant: ui.ButtonSecondary, TestID: "editor-add", Disabled: busy.Get, OnPress: addEntry},
			}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				colors := ui.ColorsOf(cx)
				list := entries.Get()
				rows := []core.Node{ui.Text(locales.EntryCount(cx, strconv.Itoa(len(list)), strconv.Itoa(MaxEntries)), 12, ui.Regular, colors.Muted)}
				for i, e := range list {
					index := i
					rows = append(rows, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
						ui.Text(locales.EntryLine(cx, e.Word, e.Code, strconv.FormatInt(e.Weight, 10)), 12.5, ui.Regular, colors.Text),
						ui.Button{Text: locales.RemoveEntry(cx), Variant: ui.ButtonGhost, TestID: "editor-remove-" + strconv.Itoa(index), Disabled: busy.Get,
							OnPress: func() {
								cur := entries.GetUntracked()
								if index < len(cur) {
									entries.Set(append(append([]Word(nil), cur[:index]...), cur[index+1:]...))
								}
							}},
					}})
				}
				return core.View{Label: locales.EntryCountAria(cx, strconv.Itoa(len(list)), strconv.Itoa(MaxEntries)), TestID: "editor-entries", Style: core.Style{Gap: 4}, Children: rows}
			}))
	}
	colors := ui.ColorsOf(cx)
	fields = append(fields, ui.Text(locales.PublicWarning(cx), 12, ui.Regular, colors.Muted))
	if v.kind == KindDictionary {
		fields = append(fields, ui.Text(locales.SourceNote(cx), 12, ui.Regular, colors.Muted))
	}
	fields = append(fields, kit.Feedback(cx, failure.Get, signIn.Get, "editor-error"))
	title := locales.PublishTitle(cx, kind)
	submitText := func() string {
		switch {
		case busy.Get():
			return locales.Publishing(cx)
		case update:
			return locales.PublishUpdate(cx)
		}
		return locales.PublishSubmit(cx)
	}
	if update {
		title = locales.UpdateTitle(cx)
	}
	return ui.Dialog{Open: func() bool { return v.editor.Get() != nil }, Title: title, TestID: "editor-dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		Children: []core.Node{ui.ScrollView{Style: core.Style{MaxHeight: core.Pt(520)}, ContentStyle: core.Style{Gap: 8}, Children: fields}},
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "editor-cancel", Disabled: busy.Get, OnPress: closeDialog},
			core.Dynamic(func(cx *core.Scope) core.Node {
				return ui.Button{Text: submitText(), Variant: ui.ButtonPrimary, TestID: "editor-submit", Disabled: busy.Get, OnPress: submit}
			}),
		}}
}
