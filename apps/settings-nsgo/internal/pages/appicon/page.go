// Package appicon is iOS's 应用图标 settings page (route settings:app-icon), as AppIconSettingsView draws it: five icons to put on the home screen, the one in use ringed, a press switching to another. The icon is the system's own setting: the iOS host reads and switches it with native.set_app_icon (UIApplication's alternateIconName and setAlternateIconName), and the page reads it again whenever the app comes back to the front, since the user may have answered the system's prompt there.
package appicon

import (
	"context"
	"embed"
	"encoding/json"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/appicon/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "app-icon"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.LayoutGrid, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// previews are the cards' pictures, the iOS asset catalog's AppIconPreview* images.
//
//go:embed previews/*.png
var previews embed.FS

// Icon is one of the app's icons.
type Icon string

// The icons in the order the page shows them (AppIconStyle.allCases).
const (
	Classic   Icon = "classic"
	Forest    Icon = "forest"
	Sky       Icon = "sky"
	Dusk      Icon = "dusk"
	Vermilion Icon = "vermilion"
)

// Icons are every icon, in order.
var Icons = []Icon{Classic, Forest, Sky, Dusk, Vermilion}

// Name is the alternate icon's name in the app's Info.plist, "" for the primary icon.
func (i Icon) Name() string {
	if i == Classic {
		return ""
	}
	return "AppIcon" + strings.ToUpper(string(i[:1])) + string(i[1:])
}

// IconNamed is the icon the system holds under alternate icon name, false for a name that is none of them.
func IconNamed(name string) (Icon, bool) {
	for _, i := range Icons {
		if i.Name() == name {
			return i, true
		}
	}
	return "", false
}

func (i Icon) title(m locales.Messages) (string, string) {
	switch i {
	case Forest:
		return m.Forest(), m.ForestDetail()
	case Sky:
		return m.Sky(), m.SkyDetail()
	case Dusk:
		return m.Dusk(), m.DuskDetail()
	case Vermilion:
		return m.Vermilion(), m.VermilionDetail()
	}
	return m.Classic(), m.ClassicDetail()
}

// State is native.set_app_icon's answer: whether the device can change the icon, the alternate icon it holds ("" the primary), and the system's description of a switch that failed.
type State struct {
	Supported bool   `json:"supported"`
	Name      string `json:"name"`
	Error     string `json:"error"`
}

// call asks the host for the icon, switching it to name first when name is not nil.
func call(ctx context.Context, sh platform.Shell, name *string) (State, error) {
	var data any
	if name != nil {
		data = map[string]any{"name": *name}
	}
	res, err := sh.CallNative(ctx, platform.NativeSetAppIcon, data)
	if err != nil {
		return State{}, err
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return State{}, err
	}
	var s State
	err = json.Unmarshal(raw, &s)
	return s, err
}

type page struct {
	cx    *core.Scope
	shell platform.Shell

	loaded    *core.Signal[bool]
	supported *core.Signal[bool]
	// selected is the icon in use, "" while the system holds one the page does not know.
	selected *core.Signal[Icon]
	pending  *core.Signal[Icon]
	failure  *core.Signal[string]
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	sh := platform.Use(cx)
	p := &page{cx: cx, shell: sh, loaded: core.NewSignal(cx, false), supported: core.NewSignal(cx, false),
		selected: core.NewSignal[Icon](cx, ""), pending: core.NewSignal[Icon](cx, ""), failure: core.NewSignal(cx, "")}
	native := sh != nil && sh.Can(platform.CanCallNative)
	if native {
		p.refresh()
		// The system keeps the choice: read it again on coming back, as the SwiftUI page does on appear and on becoming active.
		active := core.NewMemo(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive })
		was := true
		cx.Effect(func() {
			now := active.Get()
			if now && !was {
				core.Untracked(cx, func() struct{} { p.refresh(); return struct{}{} })
			}
			was = now
		})
	} else {
		p.loaded.Set(true)
	}

	m := locales.For(cx)
	colors := ui.ColorsOf(cx)
	heading := ui.Text(m.Heading(), 20, ui.Bold, colors.Text)
	heading.Role = core.RoleHeader
	var cards []core.Node
	for _, i := range Icons {
		cards = append(cards, p.card(cx, i))
	}
	unsupported := ui.Textf(m.Unsupported, 12.5, ui.Regular, colors.Muted)
	unsupported.TestID = "unsupported"
	return core.View{TestID: "app-icon", Style: core.Style{Gap: 20}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			heading,
			row.Help{Title: m.Heading(), Paragraphs: []string{m.HeadingHelp(), m.HeadingHelpConfirm()}, TestID: "heading-help"},
		}},
		core.Show{When: func() bool { return p.loaded.Get() && !p.supported.Get() }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				ui.Icon(lucide.Info, 14, colors.Muted), unsupported}}
		}},
		core.View{TestID: "icons", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 14}, Children: cards},
		p.failureDialog(cx),
	}}
}

// refresh reads the icon in use, unless a switch is under way.
func (p *page) refresh() {
	if p.pending.GetUntracked() != "" {
		return
	}
	var s State
	rust.Do(p.cx, func(ctx context.Context) error {
		var err error
		s, err = call(ctx, p.shell, nil)
		return err
	}, func(err error) {
		if p.pending.GetUntracked() != "" {
			return
		}
		p.loaded.Set(true)
		if err != nil {
			p.supported.Set(false)
			return
		}
		p.apply(s)
	})
}

func (p *page) apply(s State) {
	p.supported.Set(s.Supported)
	i, _ := IconNamed(s.Name)
	p.selected.Set(i)
}

// choose switches to i. The simulator reports an error even when the icon changed, so a failure is only shown when the system still holds another icon.
func (p *page) choose(i Icon) {
	if !p.supported.GetUntracked() || p.pending.GetUntracked() != "" || i == p.selected.GetUntracked() {
		return
	}
	p.pending.Set(i)
	p.failure.Set("")
	m := locales.For(p.cx)
	name := i.Name()
	var s State
	var reason string
	rust.Do(p.cx, func(ctx context.Context) error {
		var err error
		s, err = call(ctx, p.shell, &name)
		if err != nil {
			reason = err.Error()
			// What the system holds now decides whether the switch failed.
			if s, err = call(ctx, p.shell, nil); err != nil {
				return err
			}
		} else {
			reason = s.Error
		}
		return nil
	}, func(err error) {
		p.pending.Set("")
		if err != nil {
			p.failure.Set(m.Failed(reason))
			return
		}
		p.apply(s)
		if reason != "" && s.Name != name {
			p.failure.Set(m.Failed(reason))
		}
	})
}

// card is one icon: its picture, name and line, and whether it is in use, being switched to or free to choose.
func (p *page) card(cx *core.Scope, i Icon) core.Node {
	m := locales.For(cx)
	colors := ui.ColorsOf(cx)
	title, detail := i.title(m)
	data, _ := previews.ReadFile("previews/" + string(i) + ".png")
	selected := func() bool { return p.selected.Get() == i }
	pending := func() bool { return p.pending.Get() == i }
	state := func() string {
		switch {
		case pending():
			return m.Changing()
		case selected():
			return m.InUse()
		}
		return m.Use()
	}
	stateColor := func() core.Color {
		if selected() {
			return colors.Accent()
		}
		return colors.Muted()
	}
	stateText := ui.Textf(state, 12, ui.Medium, stateColor)
	stateText.TestID = "icon-" + string(i) + "-state"
	name := ui.Text(title, 15, ui.Semibold, colors.Text)
	line := ui.Text(detail, 12, ui.Regular, colors.Muted)
	line.Style.TextAlign = core.TextAlignCenter
	return base.Button{TestID: "icon-" + string(i), Selected: selected,
		Disabled: func() bool { return !p.supported.Get() || p.pending.Get() != "" },
		LabelFunc: func() string {
			s := m.NotChosen()
			switch {
			case pending():
				s = m.Changing()
			case selected():
				s = m.InUse()
			}
			return m.CardLabel(title, detail, s)
		},
		OnPress: func(core.PressEvent) { p.choose(i) },
		Style: core.Style{Width: core.Pt(150), AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(20, 10), CornerRadius: 22,
			BorderWidth: 2, Disabled: ui.Dimmed()},
		StyleFunc: func() core.Style {
			// Only the icon in use is ringed; the others keep the ring's room, clear, so the cards do not shift.
			border := ui.Alpha(colors.Accent(), 0)
			if selected() {
				border = colors.Accent()
			}
			return core.Style{Background: colors.Surface(), BorderColor: border}
		},
		Children: []core.Node{
			core.Image{Source: core.ImageSource{Data: data}, ResizeMode: core.Contain, ElementsHidden: true,
				Style: core.Style{Width: core.Pt(88), Height: core.Pt(88), CornerRadius: 20}},
			core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{name, line}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5}, Children: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					switch {
					case pending():
						return ui.Spinner{Size: 12}
					case selected():
						return ui.Icon(lucide.CircleCheck, 13, colors.Accent)
					}
					return ui.Icon(lucide.Circle, 13, colors.Muted)
				}),
				stateText,
			}},
		},
	}
}

// failureDialog says the icon did not change and why.
func (p *page) failureDialog(cx *core.Scope) core.Node {
	m := locales.For(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		f := p.failure.Get()
		if f == "" {
			return core.View{}
		}
		return ui.AlertDialog{Open: func() bool { return p.failure.Get() != "" }, OnOpenChange: func(o bool, _ base.Reason) {
			if !o {
				p.failure.Set("")
			}
		}, Title: m.FailedTitle(), Description: f, TestID: "icon-failed", Actions: []ui.AlertAction{{Text: m.Ok(), TestID: "icon-failed-ok"}}}
	})
}
