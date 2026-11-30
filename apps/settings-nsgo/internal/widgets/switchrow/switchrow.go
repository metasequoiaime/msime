// Package switchrow is a settings row with a switch.
package switchrow

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
)

// Row is a boolean setting.
type Row struct {
	Title    string
	Help     []string
	Status   func() string
	Checked  func() bool
	OnChange func(bool)
	// Disabled greys the switch alone; ui.Switch has no Disabled of its own, so the row's control wrapper carries it.
	Disabled func() bool
	TestID   string
}

// Render implements core.Node.
func (r Row) Render(*core.Scope) core.Node {
	return row.Row{Title: r.Title, Help: r.Help, Status: r.Status, Disabled: r.Disabled, TestID: r.TestID,
		Control: ui.Switch{Checked: r.Checked, OnChange: r.OnChange, Label: r.Title, TestID: sub(r.TestID, "switch")}}
}

func sub(id, part string) string {
	if id == "" {
		return ""
	}
	return id + "-" + part
}
