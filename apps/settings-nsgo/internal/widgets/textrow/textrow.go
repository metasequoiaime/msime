// Package textrow is a settings row with a one-line text field, committed when the user leaves the field or presses Return.
package textrow

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
)

// Row edits a string.
type Row struct {
	Title       string
	Help        []string
	Placeholder string
	// Value is the committed value.
	Value func() string
	// Validate returns why a draft cannot be saved, or "". A draft that fails stays in the field with its problem shown and is not committed.
	Validate func(string) string
	OnCommit func(string)
	Disabled func() bool
	// Masked hides the text, as for an API key (see secretrow, which adds a show button).
	Masked bool
	// Trailing follows the field, such as secretrow's show button.
	Trailing core.Node
	TestID   string
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	editing := core.NewSignal(cx, false)
	draft := core.NewSignal(cx, "")
	problem := core.NewSignal(cx, "")
	value := func() string {
		if editing.Get() {
			return draft.Get()
		}
		return r.Value()
	}
	commit := func() {
		if !editing.GetUntracked() {
			return
		}
		text := draft.GetUntracked()
		if r.Validate != nil {
			if p := r.Validate(text); p != "" {
				problem.Set(p)
				return
			}
		}
		problem.Set("")
		editing.Set(false)
		if text != core.Untracked(cx, r.Value) && r.OnCommit != nil {
			r.OnCommit(text)
		}
	}
	input := ui.Input{Value: value, Placeholder: r.Placeholder, Masked: r.Masked, Disabled: r.Disabled, Label: r.Title,
		NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
		OnChange: func(text string) {
			if !editing.GetUntracked() {
				editing.Set(true)
			}
			draft.Set(text)
			if problem.GetUntracked() != "" && r.Validate != nil && r.Validate(text) == "" {
				problem.Set("")
			}
		},
		OnSubmit: func(string) { commit() },
		OnBlur:   commit,
		Style:    core.Style{FlexGrow: 1},
	}
	if r.TestID != "" {
		input.TestID = r.TestID + "-input"
	}
	control := core.Node(input)
	if r.Trailing != nil {
		control = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{input, r.Trailing}}
	}
	return row.Row{Title: r.Title, Help: r.Help, Problem: problem.Get, Disabled: r.Disabled, Stacked: true, TestID: r.TestID, Control: control}
}
