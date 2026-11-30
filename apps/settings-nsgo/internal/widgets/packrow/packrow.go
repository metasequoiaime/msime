// Package packrow is a row for a downloadable resource pack (a dictionary, a model, a scheme's data): its state and version stay visible, with download, update, cancel and remove actions and a progress bar while it downloads.
package packrow

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/locales"
)

// State is where a pack stands.
type State struct {
	Installed bool
	// Update is true when a newer version is available.
	Update bool
	// Busy is true while a download, update or removal runs; Progress is its fraction in [0, 1], negative when unknown.
	Busy     bool
	Progress float64
	// Problem is why the last action failed, "" when it did not.
	Problem string
}

// Row is one pack.
type Row struct {
	Title string
	Help  []string
	// Meta is the pack's version, size or source, always visible.
	Meta  func() string
	State func() State
	// The actions; nil hides the action. OnCancel shows only while Busy.
	OnInstall func()
	OnUpdate  func()
	OnRemove  func()
	OnCancel  func()
	Disabled  func() bool
	TestID    string
}

func (r Row) id(part string) string {
	if r.TestID == "" {
		return ""
	}
	return r.TestID + "-" + part
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	status := func() string {
		st := r.State()
		var s string
		switch {
		case st.Busy && st.Progress >= 0:
			s = locales.PackProgress(cx, st.Progress)
		case st.Installed && st.Update:
			s = locales.PackUpdateAvailable(cx)
		case st.Installed:
			s = locales.PackInstalled(cx)
		default:
			s = locales.PackNotInstalled(cx)
		}
		if r.Meta != nil {
			if m := r.Meta(); m != "" {
				s += " · " + m
			}
		}
		return s
	}
	button := func(text string, v ui.ButtonVariant, on func(), id string) core.Node {
		return ui.Button{Text: text, Variant: v, Size: ui.SizeSmall, OnPress: on, TestID: r.id(id)}
	}
	// The buttons are built again only when the actions offered change, not on every progress report: a button built again between a press's down and up loses the press, and a download reports progress many times a second.
	type offer struct{ busy, installed, update bool }
	offered := core.NewMemo(cx, func() offer { st := r.State(); return offer{st.Busy, st.Installed, st.Update} })
	actions := core.Dynamic(func(*core.Scope) core.Node {
		st := offered.Get()
		var nodes []core.Node
		switch {
		case st.busy:
			if r.OnCancel != nil {
				nodes = append(nodes, button(locales.PackCancel(cx), ui.ButtonSecondary, r.OnCancel, "cancel"))
			}
		case !st.installed:
			if r.OnInstall != nil {
				nodes = append(nodes, button(locales.PackDownload(cx), ui.ButtonPrimary, r.OnInstall, "install"))
			}
		default:
			if st.update && r.OnUpdate != nil {
				nodes = append(nodes, button(locales.PackUpdate(cx), ui.ButtonPrimary, r.OnUpdate, "update"))
			}
			if r.OnRemove != nil {
				nodes = append(nodes, button(locales.PackRemove(cx), ui.ButtonSecondary, r.OnRemove, "remove"))
			}
		}
		return core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: nodes}
	})
	main := row.Row{Title: r.Title, Help: r.Help, Status: status, Problem: func() string { return r.State().Problem },
		Disabled: r.Disabled, TestID: r.TestID, Control: actions}
	progress := core.Show{When: func() bool { return r.State().Busy }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Padding: core.Edges{Left: 12, Right: 12, Bottom: 8}}, Children: []core.Node{
			ui.Progress{Label: r.Title, TestID: r.id("progress"),
				Value:         func() float32 { return float32(max(r.State().Progress, 0)) },
				Indeterminate: func() bool { return r.State().Progress < 0 }},
		}}
	}}
	return core.View{Children: []core.Node{main, progress}}
}
