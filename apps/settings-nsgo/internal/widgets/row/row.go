// Package row lays out one settings row and one group of rows under the "?" rule of docs/ARCHITECTURE.md ("设置项说明收进「?」"): explanations live behind a "?" beside the title, opened by hover or focus on desktops (a click pins it) and by a press on phones; status, current values, validation, progress, preconditions and host limits stay on the page; a disabled row disables only its control, never its "?".
package row

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/locales"
)

// Row is one setting: its title with the "?" holding Help, what must stay visible below the title, and its control.
type Row struct {
	Title string
	// Help is the explanation behind the "?", one paragraph each; no "?" shows without it.
	Help []string
	// Status is what must stay visible under the title: a current value, a state, a precondition or a host limit. Nil or "" shows nothing.
	Status func() string
	// Problem is a validation error or failure, shown under the title in the danger color while not "".
	Problem func() string
	// Control is the row's switch, select, slider or button.
	Control core.Node
	// Disabled disables the control alone; the "?" stays pressable, since its text often says why the row is off.
	Disabled func() bool
	// Stacked puts the control under the title, at full width, for sliders, text fields and lists.
	Stacked bool
	TestID  string
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	head := []core.Node{core.Text{Content: r.Title, Style: ui.TypeBody, MaxLines: 2, StyleFunc: func() core.Style {
		return core.Style{Color: colors.Text(), FlexShrink: 1}
	}}}
	if len(r.Help) > 0 {
		head = append(head, Help{Title: r.Title, Paragraphs: r.Help, TestID: testID(r.TestID, "help")})
	}
	texts := []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: head}}
	if r.Status != nil {
		texts = append(texts, line(cx, r.Status, colors.Muted, testID(r.TestID, "status")))
	}
	if r.Problem != nil {
		texts = append(texts, line(cx, r.Problem, colors.Danger, testID(r.TestID, "problem")))
	}
	label := core.View{Style: core.Style{Gap: 2, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: texts}
	var control core.Node
	if r.Control != nil {
		control = core.View{TestID: testID(r.TestID, "control"), Disabled: r.Disabled,
			Style: core.Style{FlexShrink: 0, Disabled: ui.Dimmed()}, Children: []core.Node{r.Control}}
	}
	if r.Stacked {
		children := []core.Node{label}
		if control != nil {
			c := control.(core.View)
			c.Style.FlexShrink = 1
			c.Style.AlignSelf = core.AlignStretch
			children = append(children, c)
		}
		return core.View{TestID: r.TestID, Style: core.Style{Gap: 8, Padding: core.Symmetric(10, 12)}, Children: children}
	}
	children := []core.Node{label}
	if control != nil {
		children = append(children, control)
	}
	return core.View{TestID: r.TestID, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
		MinHeight: core.Pt(40), Padding: core.Symmetric(6, 12)}, Children: children}
}

// line is one always-visible text under a title, hidden while empty.
func line(cx *core.Scope, text func() string, color func() core.Color, id string) core.Node {
	return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
		t := ui.Textf(text, 11.5, ui.Regular, color)
		t.Style.LineHeight = 15
		t.TestID = id
		return t
	}}
}

func testID(base, part string) string {
	if base == "" {
		return ""
	}
	return base + "-" + part
}

// Help is the "?" beside a title: a hover card on a question-mark button named "<title>的说明". On desktops it opens while the pointer rests or the focus is on it and a click pins it open until a click on it, a press elsewhere or Escape; on phones a press opens and closes it.
type Help struct {
	Title      string
	Paragraphs []string
	TestID     string
}

// Render implements core.Node.
func (h Help) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open := core.NewSignal(cx, false)
	pinned := core.NewSignal(cx, false)
	var body []core.Node
	for _, p := range h.Paragraphs {
		t := ui.Text(p, 12.5, ui.Regular, colors.Text)
		t.Style.LineHeight = 18
		body = append(body, t)
	}
	card := []core.Node{core.View{TestID: testID(h.TestID, "card"), Style: core.Style{Gap: 6}, Children: body}}
	return ui.HoverCard{
		Open: open.Get,
		OnOpenChange: func(o bool, reason base.Reason) {
			if !o && pinned.GetUntracked() && (reason == base.ReasonHover || reason == base.ReasonFocus) {
				return
			}
			if !o {
				pinned.Set(false)
			}
			open.Set(o)
		},
		Placement: core.PlaceBottom,
		Trigger: ui.IconButton{Icon: lucide.CircleQuestionMark, Label: locales.HelpLabel(cx, h.Title), Size: 20, IconSize: 13,
			Tint: colors.Muted, TestID: h.TestID,
			OnPress: func() {
				p := !pinned.GetUntracked()
				pinned.Set(p)
				open.Set(p)
			}},
		Children: card,
	}
}

// Group is related rows on one card under a title, with the group's own "?" beside the title and an optional always-visible note under the card (a host limit, an empty-list hint).
type Group struct {
	Title  string
	Help   []string
	Note   func() string
	Rows   []core.Node
	TestID string
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	var nodes []core.Node
	if g.Title != "" {
		title := ui.Text(g.Title, 12, ui.Medium, colors.Muted)
		title.Role = core.RoleHeader
		head := []core.Node{title}
		if len(g.Help) > 0 {
			head = append(head, Help{Title: g.Title, Paragraphs: g.Help, TestID: testID(g.TestID, "help")})
		}
		nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Padding: core.Symmetric(0, 12)}, Children: head})
	}
	if len(g.Rows) > 0 {
		nodes = append(nodes, ui.FormSection{Children: g.Rows})
	}
	if g.Note != nil {
		nodes = append(nodes, core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{line(cx, g.Note, colors.Muted, testID(g.TestID, "note"))}})
	}
	return core.View{TestID: g.TestID, Style: core.Style{Gap: 6}, Children: nodes}
}
