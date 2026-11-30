// Package theme is the 明暗与配色 tab of the 主题 page: the colour mode, the candidate window's own light or dark, the custom theme's candidate colours and, on hosts where each surface keeps its own appearance, the 高级 overrides, under a preview of the theme they make (the 明暗, 自定义主题 and 高级 groups of pages/skin-page.tsx).
package theme

import (
	"context"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/appearance"
	"msime/settings-nsgo/internal/pages/skin"
	"msime/settings-nsgo/internal/pages/skin/theme/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/colorrow"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/sliderrow"
)

// ID is the tab's id on the 主题 page.
const ID = "theme"

// Order places the tab after 本地皮肤.
const Order = 20

func init() { skin.RegisterTab(ID, Order, locales.Tab, New, nil) }

// tab is one showing of the tab.
type tab struct {
	st     *prefs.Store
	c      caps.Caps
	client *rust.Client
	cx     *core.Scope
	// problem is why the last colour change could not be made.
	problem *core.Signal[string]
}

func (t *tab) host(name string, noHost bool) bool {
	if t.c.Host == nil {
		return noHost
	}
	return t.c.Bool(name, false)
}

// New builds the tab.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	t := &tab{st: st, c: caps.Use(cx), client: rust.Use(cx), cx: cx, problem: core.NewSignal(cx, "")}
	follow := t.host("surface_themes_follow", false)
	groups := []core.Node{appearance.Preview(cx), t.modeGroup(cx, follow)}
	// Phones draw the touch candidate strip in the keyboard skin's colours unless their own keyboard setting hands it the theme's palette, which lives outside the shared preferences; the pickers would change nothing visible there, so phones do not offer them.
	if !t.c.Mobile {
		groups = append(groups, t.customGroup(cx))
	}
	if !follow {
		groups = append(groups, t.advancedGroup(cx))
	}
	return core.View{TestID: "skin-theme", Style: core.Style{Gap: 20}, Children: groups}
}

func (t *tab) surfaceOptions(cx *core.Scope) []ui.Option[string] {
	return []ui.Option[string]{
		{Value: "follow", Label: locales.SurfaceFollow(cx)},
		{Value: "dark", Label: locales.SurfaceDark(cx)},
		{Value: "light", Label: locales.SurfaceLight(cx)},
	}
}

// surfaceRow is one surface's light or dark over the colour mode.
func (t *tab) surfaceRow(cx *core.Scope, key, title, help string) core.Node {
	return selectrow.Row[string]{Title: title, Help: []string{help}, TestID: strings.ReplaceAll(key, "_", "-"), Options: t.surfaceOptions(cx),
		Value: prefs.String(t.st, key, "follow"), OnChange: func(v string) { t.st.Set(key, v) }}
}

// candidateThemeRow is the candidate window's own light or dark (CandidateThemeRow).
func (t *tab) candidateThemeRow(cx *core.Scope) core.Node {
	title, help := locales.CandidateTheme(cx), locales.CandidateThemeHelp(cx)
	switch {
	case t.c.Mobile:
		title, help = locales.CandidateThemeMobile(cx), locales.CandidateThemeHelpMobile(cx)
	case t.c.Platform == hostenv.PlatformLinux:
		help = locales.CandidateThemeHelpLinux(cx)
	case liquidGlass(t.c):
		help = locales.CandidateThemeHelpGlass(cx)
	}
	return t.surfaceRow(cx, "candidate_theme", title, help)
}

// liquidGlass reports a macOS that draws the system theme's candidate window as Liquid Glass (macOS 26 and later).
func liquidGlass(c caps.Caps) bool {
	if c.Platform != hostenv.PlatformMacOS {
		return false
	}
	major, _, _ := strings.Cut(c.String("os_version"), ".")
	n, err := strconv.Atoi(strings.TrimSpace(major))
	return err == nil && n >= 26
}

// modeGroup is 明暗: the colour mode, and on hosts where every surface follows it, the candidate window's own override.
func (t *tab) modeGroup(cx *core.Scope, follow bool) core.Node {
	help := locales.ColorModeHelp(cx)
	if follow {
		help = locales.ColorModeHelpFollow(cx)
	}
	mode := ui.Tabs[string]{Variant: ui.TabsSegmented, Label: locales.ColorMode(cx), TestID: "color-mode-segments",
		Options: []ui.Option[string]{
			{Value: "system", Label: locales.ModeSystem(cx), TestID: "mode-system"},
			{Value: "light", Label: locales.ModeLight(cx), TestID: "mode-light"},
			{Value: "dark", Label: locales.ModeDark(cx), TestID: "mode-dark"},
		},
		Value: prefs.String(t.st, "theme", "system"), OnChange: func(v string) { t.st.Set("theme", v) }}
	rows := []core.Node{row.Row{Title: locales.ColorMode(cx), Help: []string{help}, TestID: "color-mode", Control: mode}}
	if follow {
		rows = append(rows, t.candidateThemeRow(cx))
	}
	return row.Group{Title: locales.ModeGroup(cx), Rows: rows, TestID: "mode"}
}

// advancedGroup is 高级: each surface's own light or dark over the colour mode (ThemeSettingsSection).
func (t *tab) advancedGroup(cx *core.Scope) core.Node {
	linux := t.c.Platform == hostenv.PlatformLinux
	keyboardHelp := locales.ScreenKeyboardThemeHelp(cx)
	if t.c.Mobile {
		keyboardHelp = locales.ScreenKeyboardThemeHelpMobile(cx)
	}
	rows := []core.Node{
		t.surfaceRow(cx, "settings_theme", locales.SettingsTheme(cx), locales.SettingsThemeHelp(cx)),
		t.surfaceRow(cx, "screen_keyboard_theme", locales.ScreenKeyboardTheme(cx), keyboardHelp),
		t.candidateThemeRow(cx),
	}
	// The Linux hosts do not read toolbar_theme: the X11 toolbar follows the colour mode and the 工具栏 submenu is drawn by the desktop panel.
	if t.host("floating_toolbar", !t.c.Mobile) && !linux {
		rows = append(rows, t.surfaceRow(cx, "toolbar_theme", locales.ToolbarTheme(cx), locales.ToolbarThemeHelp(cx)))
	}
	// Linux menus are the IBus property menu and the Fcitx5 status menu, drawn by the desktop panel in its own theme.
	if !t.c.Mobile && !linux {
		rows = append(rows, t.surfaceRow(cx, "menu_theme", locales.MenuTheme(cx), locales.MenuThemeHelp(cx)))
	}
	rows = append(rows,
		t.surfaceRow(cx, "emoji_theme", locales.EmojiTheme(cx), locales.EmojiThemeHelp(cx)),
		t.surfaceRow(cx, "handwriting_theme", locales.HandwritingTheme(cx), locales.HandwritingThemeHelp(cx)))
	if t.host("panel_windows", true) {
		rows = append(rows, t.surfaceRow(cx, "voice_theme", locales.VoiceTheme(cx), locales.VoiceThemeHelp(cx)))
	}
	return row.Group{Title: locales.AdvancedGroup(cx), Help: []string{locales.AdvancedHelp(cx)}, Rows: rows, TestID: "advanced"}
}

// slot is one colour picker of the custom theme.
type slot struct {
	key, title string
	// light and dark are what the picker shows while the slot follows the theme.
	light, dark string
	note        string
}

// customGroup is 自定义主题: the candidate colour pickers, folded under 自定义配色 since the built-in themes and skins already set them.
func (t *tab) customGroup(cx *core.Scope) core.Node {
	linux := t.c.Platform == hostenv.PlatformLinux
	selection := t.host("candidate_selection_appearance", true)
	classic := ""
	if linux && !selection {
		classic = locales.LinuxClassicNote(cx)
	}
	var rows []core.Node
	add := func(s slot) { rows = append(rows, t.colorRow(cx, s)) }
	add(slot{key: "surface", title: locales.ColorSurface(cx), light: "#ffffff", dark: "#202020"})
	add(slot{key: "text", title: locales.ColorText(cx), light: "#1a1a1a", dark: "#e9e8e8"})
	// Hosts that draw the user's number colour say so; the desktop hosts, whose numbers follow the theme, report false (an absent member offers the picker, as `candidate_number_color !== false` reads it).
	if t.c.Host == nil || t.c.Bool("candidate_number_color", true) {
		add(slot{key: "number", title: locales.ColorNumber(cx), light: "#5f6368", dark: "#bdc1c6", note: classic})
	}
	if t.host("candidate_row_colors", true) {
		add(slot{key: "accent", title: locales.ColorAccent(cx), light: "#1a73e8", dark: "#8ab4f8", note: classic})
		add(slot{key: "selected", title: locales.ColorSelected(cx), light: "#e8e8e8", dark: "#3e3e3e"})
		add(slot{key: "selected_text", title: locales.ColorSelectedText(cx), light: "#ffffff", dark: "#ffffff"})
	} else {
		rows = append(rows, note(cx, locales.NoRowColors(cx), "no-row-colors"))
	}
	border := t.host("candidate_border_color", true)
	if selection {
		add(slot{key: "hover", title: locales.ColorHover(cx), light: "#ececec", dark: "#414141"})
	} else {
		text := locales.NoHover(cx)
		if linux {
			text = locales.NoHoverLinux(cx)
			if border {
				text = locales.NoHoverLinuxBorder(cx)
			}
		}
		rows = append(rows, note(cx, text, "no-hover"))
	}
	if border {
		add(slot{key: "border", title: locales.ColorBorder(cx), light: "#dedede", dark: "#303030"})
	}
	open := core.NewSignal(cx, false)
	return row.Group{Title: locales.CustomGroup(cx), Help: []string{locales.CustomColorsHelp(cx)}, TestID: "custom",
		Note: t.problem.Get,
		Rows: []core.Node{core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: []core.Node{
			ui.Collapsible{Text: locales.CustomColors(cx), Open: open.Get, OnOpenChange: open.Set, TestID: "custom-colors",
				Content: core.View{Style: core.Style{Gap: 2}, Children: rows}}}}}}
}

func note(cx *core.Scope, text, id string) core.Node {
	t := ui.Text(text, 12, ui.Regular, ui.ColorsOf(cx).Muted)
	t.TestID = id
	return core.View{Style: core.Style{Padding: core.Symmetric(10, 12)}, Children: []core.Node{t}}
}

// colorValue is the slot's colour when set to a valid #rrggbb, "" while it follows the theme.
func (t *tab) colorValue(key string) string {
	custom, _ := t.st.Get("custom_theme").(map[string]any)
	colors, _ := custom[candidatepreview.CustomCandidateColors].(map[string]any)
	v, _ := colors[key].(string)
	if _, ok := colorrow.ParseHex(v); !ok || !strings.HasPrefix(v, "#") {
		return ""
	}
	return strings.ToLower(v)
}

// colorRow is one picker with 跟随主题, which hands the slot back to the theme underneath. A colour is saved once the picker rests, as a slider is.
func (t *tab) colorRow(cx *core.Scope, s slot) core.Node {
	value := func() string { return t.colorValue(s.key) }
	dark := func() bool { return appearance.PreviewDark(t.st, cx.Env().Dark()) }
	draft := core.NewSignal(cx, "")
	shown := func() string {
		if d := draft.Get(); d != "" {
			return d
		}
		if v := value(); v != "" {
			return v
		}
		if dark() {
			return s.dark
		}
		return s.light
	}
	var stop func() bool
	cx.Cleanup(func() {
		if stop != nil {
			stop()
		}
	})
	well := ui.ColorWell{Label: s.title, TestID: "color-" + s.key + "-well", Picker: ui.ColorPicker{NoAlpha: true},
		Value: func() core.Color { c, _ := colorrow.ParseHex(shown()); return c },
		OnChange: func(c core.Color) {
			draft.Set(strings.ToLower(colorrow.FormatHex(c)))
			if stop != nil {
				stop()
			}
			stop = cx.AfterFunc(sliderrow.Settle, func() {
				stop = nil
				v := draft.GetUntracked()
				if v != core.Untracked(cx, value) {
					t.setColor(s.key, v, func() { draft.Set("") })
				} else {
					draft.Set("")
				}
			})
		}}
	reset := ui.Button{Text: locales.FollowTheme(cx), Label: locales.FollowThemeLabel(cx, s.title), Variant: ui.ButtonSecondary, TestID: "color-" + s.key + "-follow",
		Disabled: func() bool { return value() == "" && draft.Get() == "" },
		OnPress:  func() { draft.Set(""); t.setColor(s.key, "", nil) }}
	status := func() string {
		if v := value(); v != "" {
			return strings.ToUpper(v)
		}
		return locales.FollowTheme(cx)
	}
	help := []string(nil)
	if s.note != "" {
		help = []string{s.note}
	}
	return row.Row{Title: s.title, Help: help, Status: status, TestID: "color-" + s.key,
		Control: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{well, reset}}}
}

// setColor sets or clears (value "") one candidate colour and saves the theme change it brings in one edit. The selected text colour goes through candidate_color_update, the core's rule for it; the other slots follow updateCandidateColor.
func (t *tab) setColor(key, value string, done func()) {
	t.problem.Set("")
	global := prefs.String(t.st, "global_theme", candidatepreview.ThemeSystem)()
	custom, _ := t.st.Get("custom_theme").(map[string]any)
	if key != "selected_text" || t.client == nil || !t.client.Has("candidate_color_update") {
		u := candidatepreview.UpdateColor(global, custom, key, value)
		t.st.SetMany(map[string]any{"global_theme": u.GlobalTheme, "custom_theme": u.Custom})
		if done != nil {
			done()
		}
		return
	}
	req := map[string]any{"current": global, "value": nil}
	if value != "" {
		req["value"] = value
	}
	var patch struct {
		SelectedText *string `json:"selected_text"`
		GlobalTheme  *string `json:"global_theme"`
		Base         *string `json:"base"`
		ResetSkins   bool    `json:"reset_skins"`
	}
	rust.Do(t.cx, func(ctx context.Context) error {
		return t.client.Call(ctx, "candidate_color_update", req, &patch)
	}, func(err error) {
		if done != nil {
			done()
		}
		if err != nil {
			t.problem.Set(locales.ColorFailed(t.cx, err.Error()))
			return
		}
		// Applied to the document as it is now, not as it was when the change was asked for.
		current, _ := t.st.Get("custom_theme").(map[string]any)
		next := candidatepreview.CloneCustom(current)
		colors, _ := next[candidatepreview.CustomCandidateColors].(map[string]any)
		if colors == nil {
			colors = map[string]any{}
		}
		if patch.SelectedText != nil {
			colors["selected_text"] = *patch.SelectedText
		} else {
			colors["selected_text"] = nil
		}
		next[candidatepreview.CustomCandidateColors] = colors
		if patch.Base != nil {
			next[candidatepreview.CustomBase] = *patch.Base
		}
		if patch.ResetSkins {
			next[candidatepreview.CustomCandidateSkin], next[candidatepreview.CustomCandidateSkinDk] = nil, nil
		}
		changes := map[string]any{"custom_theme": next}
		if patch.GlobalTheme != nil {
			changes["global_theme"] = *patch.GlobalTheme
		}
		t.st.SetMany(changes)
	})
}
