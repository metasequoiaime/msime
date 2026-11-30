package providers

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/ai/providers/locales"
	"msime/settings-nsgo/internal/widgets/row"
)

// Secret edits a credential such as an API key without ever showing one: the field is masked and holds only what the user types now, never the stored value, which the row reports only as stored or not. Typing a new value replaces the stored one; 清除 removes it.
type Secret struct {
	Title string
	Help  []string
	// Label names the field for assistive technology, Title when empty.
	Label       string
	Placeholder string
	// Stored reports whether a value is stored. It is never read back into the field.
	Stored func() bool
	// Status is shown before the stored or empty line, which only a row with Stored has.
	Status  func() string
	Problem func() string
	// Draft and OnDraftChange hold the text for a caller that saves on a button of its own (the Linux credential files). Without them the row keeps the text itself and commits it with OnCommit on Return or when the field loses focus, then empties the field.
	Draft         func() string
	OnDraftChange func(string)
	OnCommit      func(string)
	// OnClear shows 清除 while a value is stored; nil hides it.
	OnClear  func()
	Disabled func() bool
	TestID   string
}

func (s Secret) id(part string) string {
	if s.TestID == "" {
		return ""
	}
	return s.TestID + "-" + part
}

// Render implements core.Node.
func (s Secret) Render(cx *core.Scope) core.Node {
	draft, setDraft := s.Draft, s.OnDraftChange
	if draft == nil {
		local := core.NewSignal(cx, "")
		draft, setDraft = local.Get, local.Set
	}
	stored := func() bool { return s.Stored != nil && s.Stored() }
	commit := func() {
		if s.Draft != nil || s.OnCommit == nil {
			return
		}
		text := core.Untracked(cx, draft)
		if text == "" {
			return
		}
		setDraft("")
		s.OnCommit(text)
	}
	label := s.Label
	if label == "" {
		label = s.Title
	}
	input := ui.Input{Value: draft, OnChange: setDraft, Masked: true, Placeholder: s.Placeholder, Label: label, Disabled: s.Disabled,
		NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, AutoComplete: core.AutoCompleteOff,
		OnSubmit: func(string) { commit() }, OnBlur: commit, TestID: s.id("input"), Style: core.Style{FlexGrow: 1}}
	controls := []core.Node{input}
	if s.OnClear != nil {
		controls = append(controls, core.Show{When: stored, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: locales.SecretClear(cx), Label: locales.SecretClearLabel(cx, s.Title), Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
				Disabled: s.Disabled, TestID: s.id("clear"), OnPress: func() {
					setDraft("")
					s.OnClear()
				}}
		}})
	}
	// The caller's line comes first (where the secret is bound, why it cannot be entered); the stored state follows unless the caller tracks no stored value.
	status := func() string {
		var parts []string
		if s.Status != nil {
			if text := s.Status(); text != "" {
				parts = append(parts, text)
			}
		}
		if s.Stored != nil {
			if stored() {
				parts = append(parts, locales.SecretStored(cx))
			} else {
				parts = append(parts, locales.SecretEmpty(cx))
			}
		}
		return strings.Join(parts, " · ")
	}
	return row.Row{Title: s.Title, Help: s.Help, Status: status, Problem: s.Problem, Disabled: s.Disabled, Stacked: true, TestID: s.TestID,
		Control: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: controls}}
}
