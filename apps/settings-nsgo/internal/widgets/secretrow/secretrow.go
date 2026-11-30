// Package secretrow is a settings row for a secret such as an API key: masked until the user asks to see it.
package secretrow

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/textrow"
	"msime/settings-nsgo/locales"
)

// Row edits a secret.
type Row struct {
	Title       string
	Help        []string
	Placeholder string
	Value       func() string
	Validate    func(string) string
	OnCommit    func(string)
	Disabled    func() bool
	TestID      string
}

// Render implements core.Node. The field is rebuilt when the mask toggles, since a field's masking is fixed when it mounts; the committed value carries over.
func (r Row) Render(cx *core.Scope) core.Node {
	revealed := core.NewSignal(cx, false)
	toggleID := ""
	if r.TestID != "" {
		toggleID = r.TestID + "-reveal"
	}
	toggle := ui.IconButton{
		IconFunc: func() *core.SVG {
			if revealed.Get() {
				return lucide.EyeOff()
			}
			return lucide.Eye()
		},
		LabelFunc: func() string {
			if revealed.Get() {
				return locales.Hide(cx)
			}
			return locales.Show(cx)
		},
		OnPress: func() { revealed.Set(!revealed.GetUntracked()) },
		TestID:  toggleID,
	}
	return core.Dynamic(func(*core.Scope) core.Node {
		return textrow.Row{Title: r.Title, Help: r.Help, Placeholder: r.Placeholder, Value: r.Value, Validate: r.Validate,
			OnCommit: r.OnCommit, Disabled: r.Disabled, Masked: !revealed.Get(), Trailing: toggle, TestID: r.TestID}
	})
}
