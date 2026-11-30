// Package floatingtoolbar is the 悬浮工具栏 settings page (route settings:floating-toolbar): whether the toolbar shows and how it hides, which buttons it has and how large it is, over a preview drawn in the current theme, as pages/floating-toolbar-page.tsx does. Linux hosts that only have the input method menu's 工具栏 submenu get a note in place of the preview and no size group.
package floatingtoolbar

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/floatingtoolbar/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/sliderrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
	"msime/settings-nsgo/internal/widgets/toolbarpreview"
)

// ID is the page's route id.
const ID = "floating-toolbar"

// Key is the preferences member the page edits, an object written whole.
const Key = "floating_toolbar"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.AppWindow, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Defaults mirror client-core's FloatingToolbarPreferences::default().
var Defaults = map[string]any{
	"enabled": true, "english_mode": true, "input_scheme": true, "fullwidth": true, "punctuation": true, "character_set": true,
	"emoji": false, "handwriting": false, "screen_keyboard": false, "voice": false, "settings": true,
	"auto_hide": false, "auto_hide_delay": 5, "shadow": true, "scale_percent": 100, "font_size": 24,
}

// Size is one 工具栏大小 step: the size relative to the standard toolbar (100% zoom, 24 icons), written as both values.
type Size struct {
	Percent, Scale, Icon int
}

// Sizes are the steps (floatingToolbarSizes). The first four only zoom; 175% is 150% zoom with 28 icons (150 × 28 = 175 × 24), so the largest toolbar stays as large as the two former selects allowed, and no step writes a zoom or icon size a host does not accept.
var Sizes = []Size{{75, 75, 24}, {100, 100, 24}, {125, 125, 24}, {150, 150, 24}, {175, 150, 28}}

// Button is one button the toolbar can show, with the host capability that offers it ("" for every host).
type Button struct {
	Key, Capability string
}

// Buttons are the toolbar's buttons in display order (floatingToolbarOptions).
var Buttons = []Button{
	{"english_mode", ""}, {"input_scheme", "floating_toolbar_input_scheme"}, {"fullwidth", ""}, {"punctuation", ""},
	{"character_set", ""}, {"emoji", ""}, {"handwriting", "floating_toolbar_handwriting"}, {"screen_keyboard", ""},
	{"voice", "floating_toolbar_voice"}, {"settings", ""},
}

// Toolbar reads the floating_toolbar object over the defaults (floatingToolbarPreferences).
func Toolbar(st *prefs.Store) map[string]any {
	out := make(map[string]any, len(Defaults))
	for k, v := range Defaults {
		out[k] = v
	}
	if m, ok := st.Get(Key).(map[string]any); ok {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func boolAt(m map[string]any, key string) bool {
	b, _ := m[key].(bool)
	return b
}

func intAt(m map[string]any, key string) (int, bool) {
	var f float64
	switch n := m[key].(type) {
	case json.Number:
		v, err := n.Float64()
		if err != nil {
			return 0, false
		}
		f = v
	case int:
		f = float64(n)
	case float64:
		f = n
	default:
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return int(math.Round(f)), true
}

// AutoHideDelay is the stored delay within the slider's 1-60 seconds; a missing, out-of-range or non-finite value reads as the default 5, as macOS FloatingToolbarBehavior.h parses it.
func AutoHideDelay(m map[string]any) int {
	if v, ok := intAt(m, "auto_hide_delay"); ok && v >= 1 && v <= 60 {
		return v
	}
	return 5
}

// SizeOf is the step the stored zoom and icon size make, ok false for a combination no step has (set separately before), which shows as 自定义 without being rewritten.
func SizeOf(m map[string]any) (Size, bool) {
	scale, _ := intAt(m, "scale_percent")
	icon, _ := intAt(m, "font_size")
	for _, s := range Sizes {
		if s.Scale == scale && s.Icon == icon {
			return s, true
		}
	}
	return Size{}, false
}

// page is one showing of the page.
type page struct {
	st *prefs.Store
	c  caps.Caps
}

func (p *page) host(name string, noHost bool) bool {
	if p.c.Host == nil {
		return noHost
	}
	return p.c.Bool(name, false)
}

// change writes the floating_toolbar object with patch over what is stored and the defaults, as the React page's onChange does.
func (p *page) change(patch map[string]any) {
	next := Toolbar(p.st)
	for k, v := range patch {
		next[k] = v
	}
	p.st.Set(Key, next)
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	p := &page{st: st, c: caps.Use(cx)}
	linux := p.c.Platform == hostenv.PlatformLinux
	appearance := p.host("floating_toolbar_appearance", true)
	menu := linux && !appearance
	gnome := linux && p.c.String("candidate_panel_limit") == "gnome_shell"
	components := p.host("floating_toolbar_components", true)
	idle := p.host("floating_toolbar_idle_behavior", true)
	tb := func() map[string]any { return Toolbar(st) }

	var groups []core.Node
	if menu {
		notice := locales.MenuNoticeSwitch(cx)
		switch {
		case gnome:
			notice = locales.MenuNoticeGnome(cx)
		case components:
			notice = locales.MenuNoticeButtons(cx)
		}
		groups = append(groups, row.Group{TestID: "menu-notice", Note: func() string { return notice }})
	} else {
		var note func() string
		if linux {
			text := locales.WindowNotice(cx)
			if gnome {
				text = locales.WindowNoticeGnome(cx)
			}
			note = func() string { return text }
		}
		groups = append(groups, row.Group{TestID: "preview-group", Note: note,
			Rows: []core.Node{core.View{Style: core.Style{Padding: core.All(16), AlignItems: core.AlignStart},
				Children: []core.Node{p.preview(cx, tb)}}}})
	}

	enabledTitle, enabledHelp := locales.EnabledDesktop(cx), []string{locales.EnabledDesktopHelp(cx)}
	var enabledStatus func() string
	if menu {
		enabledTitle, enabledHelp = locales.EnabledMenu(cx), []string{locales.EnabledMenuHelp(cx)}
		if gnome {
			enabledHelp = nil
			enabledStatus = func() string { return locales.EnabledMenuGnome(cx) }
		}
	}
	display := []core.Node{switchrow.Row{Title: enabledTitle, Help: enabledHelp, Status: enabledStatus, TestID: "enabled",
		Checked: func() bool { return boolAt(tb(), "enabled") }, OnChange: func(v bool) { p.change(map[string]any{"enabled": v}) }}}
	if idle && !menu {
		autoHide := func() bool { return boolAt(tb(), "auto_hide") }
		display = append(display,
			switchrow.Row{Title: locales.AutoHide(cx), Help: []string{locales.AutoHideHelp(cx)}, TestID: "auto-hide",
				Checked: autoHide, OnChange: func(v bool) { p.change(map[string]any{"auto_hide": v}) }},
			// As the Windows page has it: the row stays while auto-hide is off, its control greyed, the chosen seconds kept.
			sliderrow.Row{Title: locales.AutoHideDelay(cx), Help: []string{locales.AutoHideDelayHelp(cx)}, Min: 1, Max: 60, Step: 1, TestID: "auto-hide-delay",
				Disabled: func() bool { return !autoHide() },
				Value:    func() float64 { return float64(AutoHideDelay(tb())) },
				Format:   func(v float64) string { return locales.Seconds(cx, strconv.Itoa(int(v))) },
				OnCommit: func(v float64) { p.change(map[string]any{"auto_hide_delay": int(v)}) }},
			switchrow.Row{Title: locales.Shadow(cx), Help: []string{locales.ShadowHelp(cx)}, TestID: "shadow",
				Checked: func() bool { return boolAt(tb(), "shadow") }, OnChange: func(v bool) { p.change(map[string]any{"shadow": v}) }})
	}
	groups = append(groups, row.Group{Title: locales.GroupDisplay(cx), Rows: display, TestID: "group-display"})

	if components {
		help := locales.ButtonsHelpDesktop(cx)
		switch {
		case menu && gnome:
			help = locales.ButtonsHelpGnome(cx)
		case menu:
			help = locales.ButtonsHelpMenu(cx)
		}
		groups = append(groups, row.Group{Title: locales.GroupButtons(cx), Help: []string{help}, TestID: "group-buttons",
			Rows: []core.Node{core.View{Style: core.Style{Padding: core.Symmetric(10, 12), Gap: 8}, Children: p.checks(cx, tb)}}})
	}

	if !menu {
		var sizeRows []core.Node
		if appearance {
			sizeRows = append(sizeRows, p.sizeRow(cx, tb))
		}
		colorsHelp := locales.ColorsOwn(cx)
		if p.host("surface_themes_follow", false) {
			colorsHelp = locales.ColorsFollow(cx)
		}
		sizeRows = append(sizeRows, row.Row{Title: locales.Colors(cx), Help: []string{colorsHelp}, TestID: "colors",
			Control: ui.Button{Text: locales.ColorsOpen(cx), Variant: ui.ButtonSecondary, TestID: "colors-open",
				OnPress: func() { shell.Navigate(cx, "settings:skin") }}})
		groups = append(groups, row.Group{Title: locales.GroupSize(cx), Rows: sizeRows, TestID: "group-size"})
	}
	return core.View{TestID: "floating-toolbar", Style: core.Style{Gap: 20}, Children: groups}
}

// checks are the buttons the host offers, each a checkbox.
func (p *page) checks(cx *core.Scope, tb func() map[string]any) []core.Node {
	labels := map[string]string{
		"english_mode": locales.ButtonEnglishMode(cx), "input_scheme": locales.ButtonInputScheme(cx), "fullwidth": locales.ButtonFullwidth(cx),
		"punctuation": locales.ButtonPunctuation(cx), "character_set": locales.ButtonCharacterSet(cx), "emoji": locales.ButtonEmoji(cx),
		"handwriting": locales.ButtonHandwriting(cx), "screen_keyboard": locales.ButtonScreenKeyboard(cx), "voice": locales.ButtonVoice(cx),
		"settings": locales.ButtonSettings(cx),
	}
	var out []core.Node
	for _, b := range Buttons {
		if b.Capability != "" && !p.host(b.Capability, true) {
			continue
		}
		key := b.Key
		out = append(out, ui.Checkbox{Text: labels[key], TestID: "button-" + key,
			Checked: func() bool { return boolAt(tb(), key) }, OnChange: func(v bool) { p.change(map[string]any{key: v}) }})
	}
	return out
}

// sizeRow is 工具栏大小: one step writes the zoom and the icon size together; a stored combination no step has shows as 自定义 and is kept until the user picks a step.
func (p *page) sizeRow(cx *core.Scope, tb func() map[string]any) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		m := tb()
		var options []ui.Option[int]
		if _, ok := SizeOf(m); !ok {
			scale, _ := intAt(m, "scale_percent")
			icon, _ := intAt(m, "font_size")
			options = append(options, ui.Option[int]{Value: 0, Label: locales.SizeCustom(cx, strconv.Itoa(scale), strconv.Itoa(icon)),
				Disabled: func() bool { return true }, TestID: "size-custom"})
		}
		for _, s := range Sizes {
			options = append(options, ui.Option[int]{Value: s.Percent, Label: locales.SizePercent(cx, strconv.Itoa(s.Percent)), TestID: "size-" + strconv.Itoa(s.Percent)})
		}
		return selectrow.Row[int]{Title: locales.Size(cx), Help: []string{locales.SizeHelp(cx)}, TestID: "size", Options: options,
			Value: func() int {
				if s, ok := SizeOf(tb()); ok {
					return s.Percent
				}
				return 0
			},
			OnChange: func(percent int) {
				for _, s := range Sizes {
					if s.Percent == percent {
						p.change(map[string]any{"scale_percent": s.Scale, "font_size": s.Icon})
					}
				}
			}}
	})
}

// previewDark is the mode the toolbar preview draws in: the toolbar's own override where the host reads one, else the colour mode, else the system's.
func (p *page) previewDark(cx *core.Scope) bool {
	if !p.host("surface_themes_follow", false) {
		switch prefs.String(p.st, "toolbar_theme", "follow")() {
		case "dark":
			return true
		case "light":
			return false
		}
	}
	switch prefs.String(p.st, "theme", "system")() {
	case "dark":
		return true
	case "light":
		return false
	}
	return cx.Env().Dark()
}

// preview draws the toolbar in the resolved theme, with a drawn skin package's toolbar colours.
func (p *page) preview(cx *core.Scope, tb func() map[string]any) core.Node {
	st := p.st
	paths := hostenv.UsePaths(cx)
	drawn := candidatepreview.NewDrawn(cx, rust.Use(cx), paths.PreferencesDirectory, func() candidatepreview.Key {
		custom, _ := st.Get("custom_theme").(map[string]any)
		return candidatepreview.KeyOf(prefs.String(st, "global_theme", candidatepreview.ThemeSystem)(), custom, p.previewDark(cx),
			prefs.String(st, "candidate_layout", "vertical")(), 0)
	})
	look := func() toolbarpreview.Look {
		dark := p.previewDark(cx)
		d := candidatepreview.DrawnOr(drawn, dark)
		m := tb()
		shown := map[string]bool{}
		for _, key := range toolbarpreview.Items {
			shown[key] = boolAt(m, key)
		}
		scale, _ := intAt(m, "scale_percent")
		icon, _ := intAt(m, "font_size")
		l := toolbarpreview.Look{Shown: shown, ScalePercent: float32(scale), IconSize: float32(icon), Colors: d.Colors}
		if d.Package != nil && d.Package.Toolbar != nil {
			colors := d.Package.Toolbar.Light
			if dark {
				colors = d.Package.Toolbar.Dark
			}
			l.Package = &colors
			if r := d.Package.Toolbar.CornerRadiusDip; r != nil && *r >= 0 && *r <= 32 {
				radius := float32(*r)
				l.Radius = &radius
			}
		}
		return l
	}
	return toolbarpreview.Preview{Look: look, Label: locales.Preview(cx), TestID: "toolbar-preview"}
}
