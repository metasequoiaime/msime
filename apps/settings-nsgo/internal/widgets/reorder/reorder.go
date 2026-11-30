// Package reorder is a list the user puts in order: each row drags by its handle, and moves one place with its up and down buttons for keyboards, screen readers and anyone who cannot drag. NSGo has no sortable list of its own (core/list.go).
package reorder

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/locales"
)

// RowHeight is every row's height: a drag moves an item one place per RowHeight of travel.
const RowHeight core.Points = 40

// Item is one entry: Key identifies it across moves, Label names it, Content (optional) replaces the label's text.
type Item struct {
	Key     string
	Label   string
	Content core.Node
}

// List shows Items in order and reports each move.
type List struct {
	Items func() []Item
	// OnMove moves the item at from to index to, the others shifting.
	OnMove   func(from, to int)
	Disabled func() bool
	TestID   string
}

// Target is where a drag of the item at from by dy points lands among n items.
func Target(from, n int, dy core.Points) int {
	shift := int(dy / RowHeight)
	if rem := dy - core.Points(shift)*RowHeight; rem > RowHeight/2 {
		shift++
	} else if rem < -RowHeight/2 {
		shift--
	}
	return min(max(from+shift, 0), n-1)
}

func (l List) id(part string) string {
	if l.TestID == "" {
		return ""
	}
	return l.TestID + "-" + part
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	disabled := l.Disabled
	if disabled == nil {
		disabled = func() bool { return false }
	}
	// dragKey is the item being dragged and dragY how far.
	dragKey := core.NewSignal(cx, "")
	dragY := core.NewSignal[core.Points](cx, 0)
	move := func(from, to int) {
		if from != to && l.OnMove != nil {
			l.OnMove(from, to)
		}
	}
	rows := core.Each(l.Items, func(it Item) string { return it.Key }, func(cx *core.Scope, item func() Item, index func() int) core.Node {
		key := core.Untracked(cx, item).Key
		label := core.Untracked(cx, item).Label
		content := core.Untracked(cx, item).Content
		if content == nil {
			content = core.Text{ContentFunc: func() string { return item().Label }, Style: ui.TypeBody, MaxLines: 1,
				StyleFunc: func() core.Style { return core.Style{Color: colors.Text(), FlexShrink: 1} }}
		}
		handle := core.View{TestID: l.id("handle-" + key), Label: locales.DragItem(cx, label), Role: core.RoleButton,
			Disabled: disabled, Style: core.Style{Width: core.Pt(24), Height: core.Pt(RowHeight), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			OnPan: func(e core.PanEvent) {
				switch e.Phase {
				case core.GestureBegan:
					dragKey.Set(key)
					dragY.Set(e.Translation.Y)
				case core.GestureChanged:
					dragY.Set(e.Translation.Y)
				case core.GestureEnded:
					from := index()
					dragKey.Set("")
					dragY.Set(0)
					move(from, Target(from, len(core.Untracked(cx, l.Items)), e.Translation.Y))
				case core.GestureCancelled:
					dragKey.Set("")
					dragY.Set(0)
				}
			},
			Children: []core.Node{ui.Icon(lucide.GripVertical, 14, colors.Faint)}}
		up := ui.IconButton{Icon: lucide.ChevronUp, Label: locales.MoveUpItem(cx, label), TestID: l.id("up-" + key),
			Disabled: func() bool { return disabled() || index() == 0 },
			OnPress:  func() { i := index(); move(i, i-1) }}
		down := ui.IconButton{Icon: lucide.ChevronDown, Label: locales.MoveDownItem(cx, label), TestID: l.id("down-" + key),
			Disabled: func() bool { return disabled() || index() == len(l.Items())-1 },
			OnPress:  func() { i := index(); move(i, i+1) }}
		return core.View{TestID: l.id("row-" + key),
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(RowHeight), Padding: core.Edges{Left: 6, Right: 6}},
			StyleFunc: func() core.Style {
				if dragKey.Get() != key {
					return core.Style{}
				}
				return core.Style{Transform: core.Transform{TranslateY: dragY.Get()}, ZIndex: 1, Background: colors.Raised(),
					Shadows: []core.BoxShadow{ui.Shadow(0, 4, 12, 0, ui.Black(0.15))}}
			},
			Children: []core.Node{handle, core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{content}}, up, down}}
	})
	return core.View{TestID: l.TestID, Role: core.RoleGroup, Children: []core.Node{rows}}
}
