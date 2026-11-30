package plugins

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/widgets/row"
)

// header is a sub-view's title with the way back to 我的插件.
func header(cx *core.Scope, title string, back func()) core.Node {
	colors := ui.ColorsOf(cx)
	t := ui.Text(title, 18, ui.Medium, colors.Text)
	t.Role = core.RoleHeader
	t.TestID = "view-title"
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		ui.Button{Text: locales.BackToList(cx), Icon: lucide.ChevronLeft, Label: locales.BackToListLabel(cx), Variant: ui.ButtonGhost, Size: ui.SizeSmall,
			TestID: "plugin-back", OnPress: back},
		t,
	}}
}

// note is an always-visible line: a state, a precondition or a host limit.
func note(cx *core.Scope, text, id string) core.Node {
	t := ui.Text(text, 12.5, ui.Regular, ui.ColorsOf(cx).Muted)
	t.Style.LineHeight = 18
	t.TestID = id
	return t
}

// noteFunc is a tracked always-visible line, hidden while empty.
func noteFunc(cx *core.Scope, text func() string, id string, danger bool) core.Node {
	return core.Show{When: func() bool { return text() != "" }, Then: func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		c := colors.Muted
		if danger {
			c = colors.Danger
		}
		t := ui.Textf(text, 12.5, ui.Regular, c)
		t.Style.LineHeight = 18
		t.TestID = id
		if danger {
			t.Role = core.RoleAlert
		} else {
			t.LiveRegion = core.LiveRegionPolite
		}
		return t
	}}
}

// actionBlock is a detail's state line with its actions under it (PluginActionBlock); no buttons leave only the line.
func actionBlock(cx *core.Scope, text, id string, buttons ...core.Node) core.Node {
	var children []core.Node
	if text != "" {
		children = append(children, note(cx, text, id+"-note"))
	}
	var bs []core.Node
	for _, b := range buttons {
		if b != nil {
			bs = append(bs, b)
		}
	}
	if len(bs) > 0 {
		children = append(children, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8}, Children: bs})
	}
	return core.View{TestID: id, Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: children}
}

// valueRow is a read-only row: a title with its "?" and the value on its right (SummaryRow).
func valueRow(cx *core.Scope, title, value string, help []string, id string) core.Node {
	v := ui.Text(value, 13, ui.Regular, ui.ColorsOf(cx).Muted)
	v.TestID = id + "-value"
	v.MaxLines = 3
	return row.Row{Title: title, Help: help, TestID: id, Control: v}
}

// button is a secondary action.
func button(text, id string, disabled func() bool, press func()) core.Node {
	return ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: id, Disabled: disabled, OnPress: press}
}

// confirmDialog asks the open question, if any.
func (s *section) confirmDialog(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		q := s.asking.Get()
		if q == nil {
			return core.View{}
		}
		colors := ui.ColorsOf(cx)
		var color func() core.Color
		if q.danger {
			color = colors.Danger
		}
		yes := q.yes
		return ui.AlertDialog{Open: func() bool { return s.asking.Get() != nil }, Title: q.title, Description: q.message, TestID: "confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					s.asking.Set(nil)
				}
			},
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "confirm-cancel"},
				{Text: q.confirm, Variant: ui.ButtonPrimary, Color: color, TestID: "confirm-ok", OnPress: func() { s.asking.Set(nil); yes() }},
			}}
	})
}
