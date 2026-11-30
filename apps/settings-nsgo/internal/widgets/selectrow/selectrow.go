// Package selectrow is a settings row with a select.
package selectrow

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
)

// Row picks one of Options. The chosen option's label shows in the select itself, so the row needs no status for it.
type Row[T comparable] struct {
	Title    string
	Help     []string
	Status   func() string
	Options  []ui.Option[T]
	Value    func() T
	OnChange func(T)
	Disabled func() bool
	TestID   string
}

// Render implements core.Node.
func (r Row[T]) Render(*core.Scope) core.Node {
	sel := ui.Select[T]{Options: r.Options, Value: r.Value, OnChange: r.OnChange, Disabled: r.Disabled, Label: r.Title,
		Style: core.Style{MinWidth: core.Pt(140)}}
	if r.TestID != "" {
		sel.TestID = r.TestID + "-select"
	}
	return row.Row{Title: r.Title, Help: r.Help, Status: r.Status, Disabled: r.Disabled, TestID: r.TestID, Control: sel}
}
