package dictionary

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/dictionary/locales"
	"msime/settings-nsgo/internal/widgets/row"
)

// actionRow is a row whose control is one button.
type actionRow struct {
	title  string
	help   []string
	status func() string
	button string
	// buttonText replaces button while it says something else, such as 更新中….
	buttonText func() string
	danger     bool
	disabled   func() bool
	press      func()
	testID     string
}

// groupSpec is a group of action rows.
type groupSpec struct {
	title  string
	help   []string
	note   func() string
	rows   []actionRow
	extra  []core.Node
	testID string
}

func (r actionRow) node(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	variant := ui.ButtonSecondary
	var color func() core.Color
	if r.danger {
		color = colors.Danger
	}
	button := core.Dynamic(func(cx *core.Scope) core.Node {
		text := r.button
		if r.buttonText != nil {
			text = r.buttonText()
		}
		return ui.Button{Text: text, Variant: variant, Color: color, Disabled: r.disabled, OnPress: r.press, TestID: r.testID + "-button"}
	})
	return row.Row{Title: r.title, Help: r.help, Status: r.status, TestID: r.testID, Control: button}
}

// actionGroup lays out g.
func actionGroup(cx *core.Scope, g groupSpec) core.Node {
	rows := make([]core.Node, 0, len(g.rows)+len(g.extra))
	for _, r := range g.rows {
		rows = append(rows, r.node(cx))
	}
	rows = append(rows, g.extra...)
	return row.Group{Title: g.title, Help: g.help, Note: g.note, Rows: rows, TestID: g.testID}
}

// confirmation is one question before a destructive action.
type confirmation struct {
	title, message, confirm string
	danger                  bool
	yes                     func()
}

// confirmer shows one confirmation at a time, as useConfirm does.
type confirmer struct {
	pending *core.Signal[*confirmation]
}

func newConfirmer(cx *core.Scope) *confirmer {
	return &confirmer{pending: core.NewSignal[*confirmation](cx, nil)}
}

// ask shows c unless another question is open.
func (c *confirmer) ask(q confirmation) {
	if c.pending.GetUntracked() != nil {
		return
	}
	c.pending.Set(&q)
}

// dialog is the alert the pending question shows in.
func (c *confirmer) dialog(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		q := c.pending.Get()
		if q == nil {
			return core.View{}
		}
		colors := ui.ColorsOf(cx)
		var color func() core.Color
		if q.danger {
			color = colors.Danger
		}
		return ui.AlertDialog{Open: func() bool { return c.pending.Get() != nil }, TestID: "confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					c.pending.Set(nil)
				}
			},
			Title: q.title, Description: q.message,
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "confirm-cancel", OnPress: func() { c.pending.Set(nil) }},
				{Text: q.confirm, Variant: ui.ButtonPrimary, Color: color, TestID: "confirm-yes", OnPress: func() {
					c.pending.Set(nil)
					q.yes()
				}},
			}}
	})
}
