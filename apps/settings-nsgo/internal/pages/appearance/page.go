// Package appearance is the 候选窗口 settings page (route settings:appearance; 候选栏 on phones): the candidate window's layout, fonts, window style and preedit over a live preview. On desktops the groups are tabs (layout, font, style, preedit) under one preview; phones list the layout and font rows with the rest under 更多选项, as pages/appearance-page.tsx does.
//
// The preview's colours come from resolve_theme for the theme the preferences hold and the mode the candidate window draws in, its fonts from resolve_font_families, and a drawn skin package's images from skin_resource, so it shows the window the input method draws.
package appearance

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/appearance/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/fontpicker"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/sliderrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ID is the page's route id.
const ID = "appearance"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.PanelTop, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Tabs are the desktop page's tabs in order (candidate-tabs.ts).
var Tabs = []string{"layout", "font", "style", "preedit"}

// page is one showing of the page.
type page struct {
	st       *prefs.Store
	c        caps.Caps
	client   *rust.Client
	platform string
	fonts    *fontpicker.Catalog
	// custom is set while the user picked 自定义… with the font still on a preset, so the font field shows; choosing a preset hides it again.
	custom *core.Signal[bool]
}

// host reports a host capability as the React page reads it: the host's value, or noHost when no host capabilities were loaded.
func (p *page) host(name string, noHost bool) bool {
	if p.c.Host == nil {
		return noHost
	}
	return p.c.Bool(name, false)
}

// hostNumber is a numeric host capability, ok false when absent.
func (p *page) hostNumber(name string) (int, bool) {
	raw, ok := p.c.Host[name]
	if !ok {
		return 0, false
	}
	var n int
	if json.Unmarshal(raw, &n) != nil {
		return 0, false
	}
	return n, true
}

// hostPresent reports whether a host capability is present and not null, as `host?.fixed_candidate_layout !== undefined` reads it.
func (p *page) hostPresent(name string) bool {
	raw, ok := p.c.Host[name]
	return ok && string(raw) != "null"
}

func (p *page) set(key string, value any) { p.st.Set(key, value) }

// New builds the page.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	client := rust.Use(cx)
	p := &page{st: st, c: c, client: client, platform: c.Platform, fonts: fontpicker.NewCatalog(cx, client), custom: core.NewSignal(cx, false)}
	preview := p.previewGroup(cx)
	if c.Mobile {
		more := []core.Node{}
		more = append(more, p.extraLayoutRows(cx)...)
		more = append(more, p.englishFontRows(cx, false)...)
		more = append(more, p.preeditFontRows(cx)...)
		more = append(more, p.scaleRows(cx)...)
		more = append(more, p.windowStyleRows(cx)...)
		more = append(more, p.preeditRows(cx)...)
		open := core.NewSignal(cx, false)
		rows := append(p.layoutRows(cx), p.fontRows(cx)...)
		rows = append(rows, ui.Collapsible{Text: locales.MoreOptions(cx), Open: open.Get, OnOpenChange: open.Set, TestID: "more-options",
			Content: core.View{Style: core.Style{Gap: 2}, Children: more}})
		return core.View{TestID: "appearance", Style: core.Style{Gap: 20}, Children: []core.Node{
			preview,
			row.Group{Title: locales.GroupLayoutAndFont(cx), Rows: rows, TestID: "group-layout-font"},
		}}
	}
	selected := core.NewSignal(cx, Tabs[0])
	titles := []string{locales.TabLayout(cx), locales.TabFont(cx), locales.TabStyle(cx), locales.TabPreedit(cx)}
	options := make([]ui.Option[string], len(Tabs))
	for i, id := range Tabs {
		options[i] = ui.Option[string]{Value: id, Label: titles[i], TestID: "appearance-tab-" + id}
	}
	return core.View{TestID: "appearance", Style: core.Style{Gap: 16}, Children: []core.Node{
		ui.Tabs[string]{Variant: ui.TabsUnderline, Options: options, Value: selected.Get, OnChange: selected.Set, Label: locales.TabsLabel(cx)},
		preview,
		core.Dynamic(func(cx *core.Scope) core.Node {
			switch selected.Get() {
			case "font":
				rows := append(p.fontRows(cx), p.englishFontRows(cx, true)...)
				rows = append(rows, p.scaleRows(cx)...)
				return row.Group{Title: locales.GroupFont(cx), Rows: rows, TestID: "group-font"}
			case "style":
				return row.Group{Title: locales.GroupStyle(cx), Rows: append(p.windowStyleRows(cx), p.badgeRows(cx)...), TestID: "group-style"}
			case "preedit":
				return row.Group{Title: locales.GroupPreedit(cx), Rows: append(p.preeditFontRows(cx), p.preeditRows(cx)...), TestID: "group-preedit"}
			}
			return row.Group{Title: locales.GroupLayout(cx), Rows: append(p.layoutRows(cx), p.extraLayoutRows(cx)...), TestID: "group-layout"}
		}),
	}}
}

// Preview is the page's candidate preview with its notes, for the pages that show the window the theme draws, such as the 主题 page's tabs.
func Preview(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	client := rust.Use(cx)
	p := &page{st: st, c: c, client: client, platform: c.Platform, custom: core.NewSignal(cx, false)}
	return p.previewGroup(cx)
}

// PanelLimit is the note for a Linux desktop component that draws the candidate panel and ignores the candidate window and theme settings, "" for none.
func PanelLimit(cx *core.Scope) string {
	p := &page{c: caps.Use(cx)}
	return p.panelLimit(cx)
}

// panelLimit is the note for a Linux desktop component that draws the candidate panel itself, "" for none.
func (p *page) panelLimit(cx *core.Scope) string {
	switch p.c.String("candidate_panel_limit") {
	case "gnome_shell":
		return locales.LimitGnomeShell(cx)
	case "fcitx_theme":
		return locales.LimitFcitxTheme(cx)
	case "kimpanel":
		return locales.LimitKimpanel(cx)
	case "ibus_panel":
		return locales.LimitIbusPanel(cx)
	}
	return ""
}

// previewGroup is the preview with the panel limit note under it.
func (p *page) previewGroup(cx *core.Scope) core.Node {
	st := p.st
	paths := hostenv.UsePaths(cx)
	dark := func() bool { return PreviewDark(st, cx.Env().Dark()) }
	layout := prefs.String(st, KeyLayout, "vertical")
	drawn := candidatepreview.NewDrawn(cx, p.client, paths.PreferencesDirectory, func() candidatepreview.Key {
		custom, _ := st.Get(KeyCustomTheme).(map[string]any)
		return candidatepreview.KeyOf(prefs.String(st, KeyGlobalTheme, candidatepreview.ThemeSystem)(), custom, dark(), layout(), 0)
	})
	fonts := p.resolvedFonts(cx)
	appLogo := p.host("app_logo", false)
	label := locales.PreviewDesktop(cx)
	if p.c.Mobile {
		label = locales.PreviewMobile(cx)
	}
	look := func() candidatepreview.Look {
		d := candidatepreview.DrawnOr(drawn, dark())
		pageSize := BoundedOr(st, KeyPageSize, 1, 99, DefaultPageSize)
		return candidatepreview.Look{
			Colors:     d.Colors,
			Horizontal: layout() == "horizontal",
			Count:      min(max(pageSize, 1), 9),
			Preedit:    prefs.String(st, KeyCandidatePreedit, "pinyin")() != "empty",
			Helpcode:   Helpcode(st),
			Brand:      !appLogo || prefs.Bool(st, KeyAppLogo, false)(),
			Window:     WindowOf(st, fonts()),
			Art:        d.Art,
		}
	}
	var note func() string
	if limit := p.panelLimit(cx); limit != "" {
		note = func() string { return limit }
	}
	return row.Group{Title: label, Help: []string{locales.PreviewHelp(cx)}, Note: note, TestID: "preview-group",
		Rows: []core.Node{core.View{Style: core.Style{Padding: core.All(16), AlignItems: core.AlignStart},
			Children: []core.Node{candidatepreview.Preview{Look: look, Label: label, TestID: "candidate-preview"}}}}}
}

// resolvedFonts follows the families the preview draws in: the font preferences with every name resolve_font_families can resolve replaced for display. Resolution never writes back; an unresolvable list keeps the literal names.
func (p *page) resolvedFonts(cx *core.Scope) func() string {
	st := p.st
	names := core.NewMemo(cx, func() string {
		b, _ := json.Marshal(FontNames(FontsOf(st)))
		return string(b)
	})
	can := p.client != nil && p.client.Has("resolve_font_families")
	res := core.NewResource(cx, func() (string, bool) { return names.Get(), can }, func(ctx context.Context, encoded string, _ core.ResourceInfo) ([]string, error) {
		var list []string
		if err := json.Unmarshal([]byte(encoded), &list); err != nil {
			return nil, err
		}
		if len(list) > 33 {
			return list, nil
		}
		for _, n := range list {
			if !fontpicker.ValidFamily(n) {
				return list, nil
			}
		}
		var out []string
		if err := p.client.Call(ctx, "resolve_font_families", list, &out); err != nil || len(out) != len(list) {
			return list, nil
		}
		for _, n := range out {
			if !fontpicker.ValidFamily(n) {
				return list, nil
			}
		}
		return out, nil
	})
	return func() string {
		var list []string
		if r, ok := res.Get(); ok && len(r) > 0 {
			list = r
		} else {
			_ = json.Unmarshal([]byte(names.Get()), &list)
		}
		return candidatepreview.FontList(list...)
	}
}

// layoutRows are the arrangement and the page size, or on macOS horizontal windows the count mode with its width and columns.
func (p *page) layoutRows(cx *core.Scope) []core.Node {
	st := p.st
	var rows []core.Node
	layout := prefs.String(st, KeyLayout, "vertical")
	if !p.hostPresent("fixed_candidate_layout") {
		rows = append(rows, segmented{Title: locales.Layout(cx), TestID: "layout",
			Options: []ui.Option[string]{
				{Value: "horizontal", Label: locales.LayoutHorizontal(cx), TestID: "layout-horizontal"},
				{Value: "vertical", Label: locales.LayoutVertical(cx), TestID: "layout-vertical"},
			},
			Value: layout, OnChange: func(v string) { p.set(KeyLayout, v) }})
	}
	countMode := func() bool { return p.platform == hostenv.PlatformMacOS && layout() == "horizontal" }
	adaptive := func() bool { return countMode() && prefs.String(st, KeyCountMode, "fixed")() == "adaptive" }
	pageSizeFixed := p.hostPresent("fixed_candidate_page_size")
	maxSize, _ := p.hostNumber("max_candidate_page_size")
	rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
		var nodes []core.Node
		if countMode() {
			nodes = append(nodes, segmented{Title: locales.CountMode(cx), TestID: "count-mode",
				Options: []ui.Option[string]{
					{Value: "adaptive", Label: locales.CountAdaptive(cx), TestID: "count-adaptive"},
					{Value: "fixed", Label: locales.CountFixed(cx), TestID: "count-fixed"},
				},
				Value: prefs.String(st, KeyCountMode, "fixed"), OnChange: func(v string) { p.set(KeyCountMode, v) }})
		}
		if adaptive() {
			nodes = append(nodes,
				sliderrow.Row{Title: locales.MaxWidth(cx), Min: 160, Max: 1200, Step: 10, TestID: "max-width",
					Value:    func() float64 { return float64(BoundedOr(st, KeyMaxWidth, 0, 65535, DefaultMaxWidth)) },
					Format:   func(v float64) string { return locales.Points(cx, strconv.Itoa(int(v))) },
					OnCommit: func(v float64) { p.set(KeyMaxWidth, int(v)) }},
				sliderrow.Row{Title: locales.Columns(cx), Min: 1, Max: 10, Step: 1, TestID: "columns",
					Value:    func() float64 { return float64(BoundedOr(st, KeyColumns, 0, 255, DefaultColumns)) },
					Format:   func(v float64) string { return strconv.Itoa(int(v)) },
					OnCommit: func(v float64) { p.set(KeyColumns, int(v)) }})
		} else if !pageSizeFixed {
			current := BoundedOr(st, KeyPageSize, 1, 99, DefaultPageSize)
			sizes := PageSizes(current, maxSize)
			nodes = append(nodes, sliderrow.Row{Title: locales.PageSize(cx), Min: float64(sizes[0]), Max: float64(sizes[len(sizes)-1]), Step: 1, TestID: "page-size",
				Value:    func() float64 { return float64(BoundedOr(st, KeyPageSize, 1, 99, DefaultPageSize)) },
				Format:   func(v float64) string { return strconv.Itoa(int(v)) },
				OnCommit: func(v float64) { p.set(KeyPageSize, int(v)) }})
		}
		return core.View{Children: nodes}
	}))
	return rows
}

// extraLayoutRows are the switches only some hosts read: expansion, the page number, the logo and following the cursor.
func (p *page) extraLayoutRows(cx *core.Scope) []core.Node {
	st := p.st
	var rows []core.Node
	if p.host("expand_candidates", false) {
		expand := prefs.Bool(st, KeyExpand, false)
		rows = append(rows, switchrow.Row{Title: locales.Expand(cx), Help: []string{locales.ExpandHelp(cx)}, TestID: "expand",
			Checked: expand, OnChange: func(v bool) { p.set(KeyExpand, v) }},
			core.Show{When: expand, Then: func(cx *core.Scope) core.Node {
				return switchrow.Row{Title: locales.ExpandButton(cx), Help: []string{locales.ExpandButtonHelp(cx)}, TestID: "expand-button",
					Checked: prefs.Bool(st, KeyExpandButton, true), OnChange: func(v bool) { p.set(KeyExpandButton, v) }}
			}})
	}
	if p.host("candidate_page_number", false) {
		arrows := p.platform == hostenv.PlatformMacOS || p.platform == hostenv.PlatformWindows || p.platform == hostenv.PlatformLinux
		title, help := locales.PageNumber(cx), locales.PageNumberHelp(cx)
		if arrows {
			title, help = locales.PageNumberArrows(cx), locales.PageNumberHelpArrows(cx)
		}
		if p.platform == hostenv.PlatformLinux {
			help = locales.PageNumberHelpLinux(cx)
		}
		rows = append(rows, switchrow.Row{Title: title, Help: []string{help}, TestID: "page-number",
			Checked: prefs.Bool(st, KeyPageNumber, true), OnChange: func(v bool) { p.set(KeyPageNumber, v) }})
	}
	if p.host("app_logo", false) {
		rows = append(rows, switchrow.Row{Title: locales.AppLogo(cx), Help: []string{locales.AppLogoHelp(cx)}, TestID: "app-logo",
			Checked: prefs.Bool(st, KeyAppLogo, false), OnChange: func(v bool) { p.set(KeyAppLogo, v) }})
	}
	if p.host("candidate_follow_cursor", false) {
		rows = append(rows, switchrow.Row{Title: locales.FollowCursor(cx), Help: []string{locales.FollowCursorHelp(cx)}, TestID: "follow-cursor",
			Checked: prefs.Bool(st, KeyFollowCursor, true), OnChange: func(v bool) { p.set(KeyFollowCursor, v) }})
	}
	return rows
}

// fontRows are the 候选字体 presets, the main font field when the font is no preset or the user chose 自定义…, and the font size; or, where the host draws the panel itself, the note that it takes no fonts.
func (p *page) fontRows(cx *core.Scope) []core.Node {
	st := p.st
	if !p.host("candidate_font_controls", true) {
		return []core.Node{note(cx, locales.FontUnsupported(cx), "font-unsupported")}
	}
	fonts := func() Fonts { return FontsOf(st) }
	current := func() string { return CurrentPreset(fonts(), p.platform) }
	labels := map[string]string{"default": locales.PresetDefault(cx), "song": locales.PresetSong(cx), "hei": locales.PresetHei(cx),
		"kai": locales.PresetKai(cx), "yuan": locales.PresetYuan(cx)}
	options := make([]ui.Option[string], 0, len(FontPresets)+1)
	for _, pr := range FontPresets {
		available := pr.Available(p.platform)
		options = append(options, ui.Option[string]{Value: pr.ID, Label: labels[pr.ID], TestID: "preset-" + pr.ID,
			Disabled: func() bool { return !available }})
	}
	options = append(options, ui.Option[string]{Value: CustomPreset, Label: locales.PresetCustom(cx), TestID: "preset-custom"})
	rows := []core.Node{segmented{Title: locales.FontPreset(cx), TestID: "font-preset", Options: options,
		Value: func() string {
			if cur := current(); cur != "" && !p.custom.Get() {
				return cur
			}
			return CustomPreset
		},
		Status: func() string {
			if current() == "" {
				return locales.PresetCustomStatus(cx, fonts().Family)
			}
			if p.platform == hostenv.PlatformWindows {
				return locales.PresetWindowsNote(cx)
			}
			return ""
		},
		OnChange: func(id string) {
			if id == CustomPreset {
				p.custom.Set(true)
				return
			}
			p.custom.Set(false)
			p.st.SetMany(PresetPatch(id, p.platform, FontsOf(st)))
		}}}
	rows = append(rows, core.Show{When: func() bool { return p.custom.Get() || current() == "" }, Then: func(cx *core.Scope) core.Node {
		return fontpicker.Row{Title: locales.MainFont(cx), Catalog: p.fonts, ShowStatus: true, TestID: "main-font",
			Value: func() string { return fonts().Family },
			OnCommit: func(family string) {
				p.st.SetMany(MainFontPatch(family, p.platform == hostenv.PlatformWindows, FontsOf(st)))
			}}
	}})
	rows = append(rows, selectrow.Row[int]{Title: locales.FontSize(cx), TestID: "font-size", Options: sizeOptions(),
		Value:    func() int { return BoundedOr(st, KeyFontSize, 12, 32, DefaultFontSize) },
		OnChange: func(v int) { p.set(KeyFontSize, v) }})
	if p.platform == hostenv.PlatformMacOS {
		options := append([]ui.Option[int]{{Value: 0, Label: locales.TranslationDefault(cx), TestID: "translation-default"}}, sizeOptions()...)
		rows = append(rows, selectrow.Row[int]{Title: locales.TranslationFontSize(cx), TestID: "translation-font-size", Options: options,
			Value: func() int { return BoundedOr(st, KeyTranslationSize, 12, 32, 0) },
			OnChange: func(v int) {
				if v == 0 {
					p.set(KeyTranslationSize, nil)
				} else {
					p.set(KeyTranslationSize, v)
				}
			}})
	}
	return rows
}

func sizeOptions() []ui.Option[int] {
	var out []ui.Option[int]
	for _, s := range FontSizes() {
		out = append(out, ui.Option[int]{Value: s, Label: strconv.Itoa(s)})
	}
	return out
}

// englishFontRows is the English font, where the host draws one; mainShown says whether the main font row carries the font list's state, so this row shows it only when that one does not.
func (p *page) englishFontRows(cx *core.Scope, desktop bool) []core.Node {
	st := p.st
	if !p.host("candidate_font_controls", true) || !p.host("candidate_english_font", false) {
		return nil
	}
	windows := p.platform == hostenv.PlatformWindows
	help := locales.EnglishFontHelp(cx)
	if windows {
		help = locales.EnglishFontHelpWindows(cx)
	}
	mainShown := func() bool {
		return desktop && (p.custom.Get() || CurrentPreset(FontsOf(st), p.platform) == "")
	}
	return []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		return fontpicker.Row{Title: locales.EnglishFont(cx), Help: []string{help}, Catalog: p.fonts, ShowStatus: !mainShown(), TestID: "english-font",
			Value: func() string {
				f := FontsOf(st)
				switch {
				case f.English != "":
					return f.English
				case windows:
					return DefaultEnglishFont
				}
				return f.Family
			},
			OnCommit: func(font string) { p.set(KeyEnglishFont, font) }}
	})}
}

// preeditFontRows is the preedit font size.
func (p *page) preeditFontRows(cx *core.Scope) []core.Node {
	st := p.st
	if !p.host("candidate_font_controls", true) || !p.host("candidate_preedit_font", true) {
		return nil
	}
	return []core.Node{selectrow.Row[int]{Title: locales.PreeditFontSize(cx), TestID: "preedit-font-size", Options: sizeOptions(),
		Value:    func() int { return BoundedOr(st, KeyPreeditFontSize, 12, 32, DefaultPreeditFontSize) },
		OnChange: func(v int) { p.set(KeyPreeditFontSize, v) }}}
}

// scaleRows is 整体大小, or 候选栏大小 on touch keyboards, with the range each offers.
func (p *page) scaleRows(cx *core.Scope) []core.Node {
	if !p.host("candidate_window_scale", true) {
		return nil
	}
	touch := p.platform == hostenv.PlatformAndroid || p.platform == hostenv.PlatformIOS
	title, help, lo, hi := locales.Scale(cx), locales.ScaleHelp(cx), 75.0, 150.0
	if touch {
		title, help, lo, hi = locales.ScaleTouch(cx), locales.ScaleTouchHelp(cx), 50, 200
	}
	return []core.Node{sliderrow.Row{Title: title, Help: []string{help}, Min: lo, Max: hi, Step: 5, TestID: "scale",
		Value:    func() float64 { return float64(BoundedOr(p.st, KeyScale, 50, 200, DefaultScale)) },
		Format:   func(v float64) string { return locales.Percent(cx, strconv.Itoa(int(v))) },
		OnCommit: func(v float64) { p.set(KeyScale, int(v)) }}}
}

// liquidGlass reports a macOS that draws the system theme's candidate window as Liquid Glass (macOS 26 and later), whose opacity macOS manages.
func (p *page) liquidGlass() bool {
	if p.platform != hostenv.PlatformMacOS {
		return false
	}
	major, _, _ := strings.Cut(p.c.String("os_version"), ".")
	n, err := strconv.Atoi(strings.TrimSpace(major))
	return err == nil && n >= 26
}

// windowStyleRows are the window's fit, opacity, radius and padding, or the per-item geometry where the host draws it.
func (p *page) windowStyleRows(cx *core.Scope) []core.Node {
	st := p.st
	var rows []core.Node
	if p.platform == hostenv.PlatformMacOS {
		rows = append(rows, core.Show{When: func() bool { return prefs.String(st, KeyLayout, "vertical")() != "horizontal" }, Then: func(cx *core.Scope) core.Node {
			return switchrow.Row{Title: locales.FitContent(cx), Help: []string{locales.FitContentHelp(cx)}, TestID: "fit-content",
				Checked: prefs.Bool(st, KeyFitContent, false), OnChange: func(v bool) { p.set(KeyFitContent, v) }}
		}})
	}
	if p.host("candidate_window_opacity", true) {
		system := func() bool {
			return p.liquidGlass() && prefs.String(st, KeyGlobalTheme, candidatepreview.ThemeSystem)() == candidatepreview.ThemeSystem
		}
		rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
			help, format := locales.OpacityHelp(cx), func(v float64) string { return locales.Percent(cx, strconv.Itoa(int(v))) }
			if system() {
				help, format = locales.OpacityGlassHelp(cx), func(float64) string { return locales.FollowSystem(cx) }
			}
			return sliderrow.Row{Title: locales.Opacity(cx), Help: []string{help}, Min: 50, Max: 100, Step: 5, TestID: "opacity",
				Disabled: system, Format: format,
				Value:    func() float64 { return float64(BoundedOr(st, KeyOpacity, 50, 100, DefaultOpacity)) },
				OnCommit: func(v float64) { p.set(KeyOpacity, int(v)) }}
		}))
	}
	followed := 6
	padFollowed := 2
	if p.platform == hostenv.PlatformMacOS || p.platform == hostenv.PlatformLinux {
		followed, padFollowed = 10, 4
	}
	if p.host("candidate_corner_radius", true) {
		rows = append(rows, followSlider{Title: locales.CornerRadius(cx), Help: []string{locales.CornerRadiusHelp(cx)}, Max: 16, Followed: followed,
			FollowText: locales.FollowSkin(cx), TestID: "corner-radius",
			Value: func() (int, bool) { return Bounded(st, KeyCornerRadius, 0, 32) },
			OnChange: func(v int, set bool) {
				if set {
					p.set(KeyCornerRadius, v)
				} else {
					p.set(KeyCornerRadius, nil)
				}
			}})
	}
	geometry := p.host("candidate_item_geometry", p.platform == hostenv.PlatformMacOS)
	if p.host("candidate_padding", true) && !geometry {
		rows = append(rows, followSlider{Title: locales.Padding(cx), Help: []string{locales.PaddingHelp(cx)}, Max: 16, Followed: padFollowed,
			FollowText: locales.FollowSkin(cx), TestID: "padding",
			Value: func() (int, bool) { return Bounded(st, KeyPadding, 0, 16) },
			OnChange: func(v int, set bool) {
				if set {
					p.set(KeyPadding, v)
				} else {
					p.set(KeyPadding, nil)
				}
			}})
	}
	if geometry {
		titles := []string{locales.GeometryPaddingHorizontal(cx), locales.GeometryPaddingVertical(cx), locales.GeometryItemPaddingHorizontal(cx),
			locales.GeometryItemPaddingVertical(cx), locales.GeometryItemCornerRadius(cx), locales.GeometryItemSpacing(cx)}
		for i, f := range GeometryFields {
			field := f
			rows = append(rows, followSlider{Title: titles[i], Help: []string{locales.GeometryHelp(cx)}, Max: field.Max, Followed: field.Followed,
				FollowText: locales.FollowSkinLayout(cx), TestID: "geometry-" + strings.ReplaceAll(strings.TrimPrefix(field.Key, "candidate_"), "_", "-"),
				Value:    func() (int, bool) { return GeometryValue(st, field) },
				OnChange: func(v int, set bool) { p.st.SetMany(GeometryPatch(st, field, v, set)) }})
		}
	}
	if p.c.Mobile {
		rows = append(rows, p.badgeRows(cx)...)
	}
	return rows
}

// badgeRows are the candidate badges, which only the macOS host draws.
func (p *page) badgeRows(cx *core.Scope) []core.Node {
	st := p.st
	if p.platform != hostenv.PlatformMacOS {
		return nil
	}
	fixed := prefs.Bool(st, KeyFixedBadge, true)
	return []core.Node{
		switchrow.Row{Title: locales.FixedBadge(cx), Help: []string{locales.FixedBadgeHelp(cx)}, TestID: "fixed-badge",
			Checked: fixed, OnChange: func(v bool) { p.set(KeyFixedBadge, v) }},
		selectrow.Row[string]{Title: locales.FixedBadgeStyle(cx), TestID: "fixed-badge-style", Disabled: func() bool { return !fixed() },
			Options: []ui.Option[string]{
				{Value: "paperclip", Label: locales.BadgePaperclip(cx)},
				{Value: "pushpin", Label: locales.BadgePushpin(cx)},
				{Value: "dot", Label: locales.BadgeDot(cx)},
			},
			Value: prefs.String(st, KeyFixedBadgeStyle, "paperclip"), OnChange: func(v string) { p.set(KeyFixedBadgeStyle, v) }},
		selectrow.Row[string]{Title: locales.AiBadgeStyle(cx), Help: []string{locales.AiBadgeStyleHelp(cx)}, TestID: "ai-badge-style",
			Options: []ui.Option[string]{
				{Value: "robot", Label: locales.BadgeRobot(cx)},
				{Value: "whale", Label: locales.BadgeWhale(cx)},
			},
			Value: prefs.String(st, KeyAIBadgeStyle, "robot"), OnChange: func(v string) { p.set(KeyAIBadgeStyle, v) }},
	}
}

// ShuangpinStyle is the 双拼预编辑 choice the two preferences hold: raw keys, raw keys split by syllable, or the expanded pinyin.
func ShuangpinStyle(st *prefs.Store) string {
	if !prefs.Bool(st, KeyShuangpinRaw, true)() {
		return "pinyin"
	}
	if prefs.Bool(st, KeyShuangpinSplit, false)() {
		return "separated"
	}
	return "raw"
}

// ShuangpinPatch writes a 双拼预编辑 choice: the expanded pinyin clears the split, so it does not quietly come back with raw keys.
func ShuangpinPatch(style string) map[string]any {
	return map[string]any{KeyShuangpinRaw: style != "pinyin", KeyShuangpinSplit: style == "separated"}
}

// preeditRows are the candidate window's preedit, the 双拼 preedit on touch keyboard hosts (desktops set it with the 双拼 scheme on the input page), the inline preedit, and on macOS the status decoration.
func (p *page) preeditRows(cx *core.Scope) []core.Node {
	st := p.st
	var rows []core.Node
	raw, separated, pinyin, empty := locales.PreeditRaw(cx), locales.PreeditSeparated(cx), locales.PreeditPinyin(cx), locales.PreeditEmpty(cx)
	if !p.c.Mobile {
		rows = append(rows, selectrow.Row[string]{Title: locales.CandidatePreedit(cx), TestID: "candidate-preedit",
			Options: []ui.Option[string]{{Value: "pinyin", Label: pinyin}, {Value: "empty", Label: empty}},
			Value:   prefs.String(st, KeyCandidatePreedit, "pinyin"), OnChange: func(v string) { p.set(KeyCandidatePreedit, v) }})
	}
	if p.c.Mobile && p.host("shuangpin_preedit", false) {
		rows = append(rows, selectrow.Row[string]{Title: locales.ShuangpinPreedit(cx), Help: []string{locales.ShuangpinPreeditHelp(cx)}, TestID: "shuangpin-preedit",
			Options: []ui.Option[string]{{Value: "raw", Label: raw}, {Value: "separated", Label: separated}, {Value: "pinyin", Label: pinyin}},
			Value:   func() string { return ShuangpinStyle(st) }, OnChange: func(v string) { p.st.SetMany(ShuangpinPatch(v)) }})
	}
	if !p.c.Mobile {
		rows = append(rows, selectrow.Row[string]{Title: locales.InlinePreedit(cx), TestID: "inline-preedit",
			Options: []ui.Option[string]{{Value: "raw", Label: raw}, {Value: "pinyin", Label: pinyin}, {Value: "empty", Label: empty}},
			Value:   prefs.String(st, KeyInlinePreedit, "raw"), OnChange: func(v string) { p.set(KeyInlinePreedit, v) }})
	}
	if p.platform == hostenv.PlatformMacOS {
		rows = append(rows, switchrow.Row{Title: locales.ShowStatus(cx), Help: []string{locales.ShowStatusHelp(cx)}, TestID: "show-status",
			Checked: prefs.Bool(st, KeyShowStatus, true), OnChange: func(v bool) { p.set(KeyShowStatus, v) }})
	}
	return rows
}

// note is a line the host's limits put on the page in place of rows it cannot offer.
func note(cx *core.Scope, text, id string) core.Node {
	t := ui.Text(text, 12, ui.Regular, ui.ColorsOf(cx).Muted)
	t.TestID = id
	return core.View{Style: core.Style{Padding: core.Symmetric(10, 12)}, Children: []core.Node{t}}
}
