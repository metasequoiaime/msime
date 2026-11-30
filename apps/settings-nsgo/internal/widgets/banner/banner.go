// Package banner is a page-level message with actions: a conflict to resolve, a failure, a host limit.
package banner

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Kind is a banner's tone.
type Kind uint8

const (
	Info Kind = iota
	Warning
	Error
)

// Action is a button on a banner.
type Action struct {
	Label   string
	OnPress func()
	TestID  string
	// Primary fills the button with the accent, for the action the banner recommends.
	Primary bool
}

// Banner shows Title and Text with Actions under them.
type Banner struct {
	Kind    Kind
	Title   string
	Text    func() string
	Actions []Action
	TestID  string
}

// Render implements core.Node.
func (b Banner) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	tint, icon := colors.Accent, lucide.Info
	switch b.Kind {
	case Warning:
		tint, icon = colors.Warn, lucide.TriangleAlert
	case Error:
		tint, icon = colors.Danger, lucide.CircleAlert
	}
	var texts []core.Node
	if b.Title != "" {
		texts = append(texts, core.Text{Content: b.Title, Style: ui.TypeLabel, Role: core.RoleHeader,
			StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }})
	}
	if b.Text != nil {
		t := ui.Textf(b.Text, 12, ui.Regular, colors.Muted)
		t.Style.LineHeight = 16
		texts = append(texts, t)
	}
	if len(b.Actions) > 0 {
		var buttons []core.Node
		for _, a := range b.Actions {
			v := ui.ButtonSecondary
			if a.Primary {
				v = ui.ButtonPrimary
			}
			buttons = append(buttons, ui.Button{Text: a.Label, Variant: v, Size: ui.SizeSmall, OnPress: a.OnPress, TestID: a.TestID})
		}
		texts = append(texts, core.View{Style: core.Style{Direction: core.Row, Gap: 8, Wrap: core.Wrap, Margin: core.Edges{Top: 4}}, Children: buttons})
	}
	return core.View{TestID: b.TestID, Role: core.RoleAlert,
		Style: core.Style{Direction: core.Row, Gap: 10, Padding: core.All(12), CornerRadius: ui.RadiusCard, BorderWidth: 1},
		StyleFunc: func() core.Style {
			return core.Style{Background: ui.Alpha(tint(), 0.08), BorderColor: ui.Alpha(tint(), 0.35)}
		},
		Children: []core.Node{
			ui.Icon(icon, 16, tint),
			core.View{Style: core.Style{Gap: 2, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: texts},
		}}
}
