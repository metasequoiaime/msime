package ai

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
)

// textArea is a row with a multiline field: the custom prompt, committed when the field loses focus, or the polish test's text, which the caller holds.
type textArea struct {
	Title       string
	Help        []string
	Placeholder string
	Status      func() string
	Value       func() string
	// OnChange makes the field the caller's; without it the row keeps a draft while the field has focus and commits it with OnCommit when the field loses it.
	OnChange func(string)
	OnCommit func(string)
	Disabled func() bool
	// Below follows the field, such as the button that sends it.
	Below  core.Node
	TestID string
}

// Render implements core.Node.
func (t textArea) Render(cx *core.Scope) core.Node {
	value, change := t.Value, t.OnChange
	var commit func()
	if change == nil {
		editing := core.NewSignal(cx, false)
		draft := core.NewSignal(cx, "")
		value = func() string {
			if editing.Get() {
				return draft.Get()
			}
			return t.Value()
		}
		change = func(text string) {
			if !editing.GetUntracked() {
				editing.Set(true)
			}
			draft.Set(text)
		}
		commit = func() {
			if !editing.GetUntracked() {
				return
			}
			text := draft.GetUntracked()
			editing.Set(false)
			if text != core.Untracked(cx, t.Value) && t.OnCommit != nil {
				t.OnCommit(text)
			}
		}
	}
	input := ui.Input{Value: value, OnChange: change, Multiline: true, Placeholder: t.Placeholder, Label: t.Title, Disabled: t.Disabled,
		OnBlur: commit, Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(88)}}
	if t.TestID != "" {
		input.TestID = t.TestID + "-input"
	}
	control := core.Node(input)
	if t.Below != nil {
		control = core.View{Style: core.Style{Gap: 8, AlignItems: core.AlignStart}, Children: []core.Node{
			core.View{Style: core.Style{AlignSelf: core.AlignStretch}, Children: []core.Node{input}}, t.Below}}
	}
	return row.Row{Title: t.Title, Help: t.Help, Status: t.Status, Disabled: t.Disabled, Stacked: true, TestID: t.TestID, Control: control}
}
