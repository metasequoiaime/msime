// Package local is the 本地皮肤 tab of the 主题 page: the built-in themes and the installed skin packages as cards to choose from, each previewed as resolve_theme draws it, with the skin folder's actions (open or import, rescan, delete), as the desktop 本地皮肤 tab of pages/skin-page.tsx and skin/external-skins.tsx do.
//
// Choosing a built-in theme sets global_theme; choosing a package puts it in the custom theme's slot for its base (light, dark or both) and selects the custom theme; turning a package off takes it out of its slot.
package local

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/appearance"
	"msime/settings-nsgo/internal/pages/skin"
	"msime/settings-nsgo/internal/pages/skin/local/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/toolbarpreview"
)

// ID is the tab's id on the 主题 page.
const ID = "local"

// Order places the tab first, as the desktop tabs start with 本地皮肤 (desktop-skin-tabs.ts).
const Order = 10

func init() { skin.RegisterTab(ID, Order, locales.Tab, New, nil) }

// notice is the outcome of the last deletion.
type notice struct {
	failed bool
	text   string
}

// tab is one showing of the tab.
type tab struct {
	st       *prefs.Store
	c        caps.Caps
	client   *rust.Client
	shell    platform.Shell
	paths    hostenv.Paths
	platform string

	themes *core.Resource[candidatepreview.Themes]

	// catalog is the last scan that landed, nil before the first; revision counts them, so the cards read the images again even when the manifests did not change.
	catalog  *core.Signal[*candidatepreview.Catalog]
	revision *core.Signal[int]
	busy     *core.Signal[bool]
	failed   *core.Signal[bool]
	queued   bool

	opening    *core.Signal[bool]
	openFailed *core.Signal[string]

	notice   *core.Signal[notice]
	confirm  *core.Signal[string]
	deleting bool

	// previews are each card's own light or dark preview, "" while it follows the mode; they never change the preferences.
	previews map[string]*core.Signal[string]
	cx       *core.Scope
}

// New builds the tab.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	client := rust.Use(cx)
	t := &tab{st: st, c: c, client: client, shell: platform.Use(cx), paths: hostenv.UsePaths(cx), platform: c.Platform, cx: cx,
		catalog: core.NewSignal[*candidatepreview.Catalog](cx, nil), revision: core.NewSignal(cx, 0),
		busy: core.NewSignal(cx, false), failed: core.NewSignal(cx, false),
		opening: core.NewSignal(cx, false), openFailed: core.NewSignal(cx, ""),
		notice: core.NewSignal(cx, notice{}), confirm: core.NewSignal(cx, ""), previews: map[string]*core.Signal[string]{}}
	t.themes = core.NewResource(cx, func() (struct{}, bool) { return struct{}{}, client != nil },
		func(ctx context.Context, _ struct{}, _ core.ResourceInfo) (candidatepreview.Themes, error) {
			return candidatepreview.LoadThemes(ctx, client)
		})
	t.scan(true)
	// Back in the window, the user may have copied a skin in or an MCP client made one: scan again, keeping the cards when nothing changed.
	active := core.NewMemo(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive })
	was := true
	cx.Effect(func() {
		now := active.Get()
		if now && !was {
			t.scan(false)
		}
		was = now
	})

	var groups []core.Node
	if limit := appearance.PanelLimit(cx); limit != "" {
		groups = append(groups, row.Group{TestID: "panel-limit", Note: func() string { return limit }})
	}
	help := locales.ThemesHelpDesktop(cx)
	switch {
	case c.Mobile:
		help = locales.ThemesHelpMobile(cx)
	case t.platform == hostenv.PlatformLinux:
		help = locales.ThemesHelpLinux(cx)
	}
	groups = append(groups, row.Group{Title: locales.ThemesGroup(cx), Help: []string{help}, TestID: "themes",
		Rows: []core.Node{core.Dynamic(t.cards)}, Note: t.summary(cx)})
	groups = append(groups, core.Show{When: func() bool { return t.notice.Get().text != "" }, Then: func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		color := colors.Muted
		if t.notice.Get().failed {
			color = colors.Danger
		}
		text := ui.Textf(func() string { return t.notice.Get().text }, 12, ui.Regular, color)
		text.TestID = "delete-notice"
		return core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{text}}
	}})
	if !c.Mobile {
		groups = append(groups, t.directoryGroup(cx))
	}
	groups = append(groups, t.confirmation(cx))
	return core.View{TestID: "skin-local", Style: core.Style{Gap: 20}, Children: groups}
}

// globalTheme is the selected theme id.
func (t *tab) globalTheme() string {
	return prefs.String(t.st, "global_theme", candidatepreview.ThemeSystem)()
}

// custom is the custom theme as the preferences hold it.
func (t *tab) custom() map[string]any {
	m, _ := t.st.Get("custom_theme").(map[string]any)
	return m
}

// previewDark is the mode the cards preview in by default: the candidate window's (useCandidatePreviewTheme).
func (t *tab) previewDark() bool { return appearance.PreviewDark(t.st, t.cx.Env().Dark()) }

// layout is the candidate layout packages must support: the host's fixed one, else the preferences'.
func (t *tab) layout() string {
	if raw, ok := t.c.Host["fixed_candidate_layout"]; ok {
		var fixed string
		if json.Unmarshal(raw, &fixed) == nil && fixed != "" {
			return fixed
		}
	}
	return prefs.String(t.st, "candidate_layout", "vertical")()
}

func (t *tab) packages() []candidatepreview.Package {
	if cat := t.catalog.Get(); cat != nil {
		return cat.Packages
	}
	return nil
}

func (t *tab) selection() candidatepreview.Selection {
	themes, _ := t.themes.Get()
	return themes.Select(t.globalTheme(), t.custom(), t.packages(), t.previewDark())
}

// scan reads the skin root, one scan at a time. A manual scan always lands; an automatic one lands only when the catalog changed, so the cards are not redrawn for nothing.
func (t *tab) scan(manual bool) {
	if t.client == nil {
		return
	}
	if t.busy.GetUntracked() {
		t.queued = true
		return
	}
	t.busy.Set(true)
	t.failed.Set(false)
	t.queued = false
	dir := t.paths.PreferencesDirectory
	var got candidatepreview.Catalog
	rust.Do(t.cx, func(ctx context.Context) error {
		var err error
		got, err = candidatepreview.LoadCatalog(ctx, t.client, dir)
		return err
	}, func(err error) {
		t.busy.Set(false)
		if err != nil {
			t.failed.Set(true)
		} else if prev := t.catalog.GetUntracked(); manual || prev == nil || !sameCatalog(*prev, got) {
			t.land(got)
		}
		if t.queued {
			t.scan(false)
		}
	})
}

func (t *tab) land(cat candidatepreview.Catalog) {
	t.catalog.Set(&cat)
	t.revision.Set(t.revision.GetUntracked() + 1)
}

func sameCatalog(a, b candidatepreview.Catalog) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// preview is card id's preview override.
func (t *tab) preview(id string) *core.Signal[string] {
	s, ok := t.previews[id]
	if !ok {
		s = core.NewSignal(t.cx, "")
		t.previews[id] = s
	}
	return s
}

// cards are the built-in themes the host offers and the installed packages, one carousel, brought to the card in use.
func (t *tab) cards(cx *core.Scope) core.Node {
	themes, ok := t.themes.Get()
	if !ok {
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{ui.Spinner{}}}
	}
	t.revision.Get()
	offered := themes.Offered(t.platform)
	packages := t.packages()
	n := len(offered) + len(packages)
	labels := make([]string, 0, n)
	for _, e := range offered {
		labels = append(labels, t.themeTitle(cx, e))
	}
	for _, p := range packages {
		labels = append(labels, p.Name)
	}
	selectedIndex := func() int {
		s := t.selection()
		if s.Shown != "" {
			for i, p := range t.packages() {
				if p.ID == s.Shown {
					return len(offered) + i
				}
			}
		}
		g := t.globalTheme()
		for i, e := range offered {
			if e.ID == g {
				return i
			}
		}
		return 0
	}
	index := core.NewSignal(cx, core.Untracked(cx, selectedIndex))
	sel := core.NewMemo(cx, selectedIndex)
	cx.Effect(func() { index.Set(sel.Get()) })
	return ui.Carousel{Count: n, Index: index.Get, OnChange: index.Set, Label: locales.Carousel(cx), TestID: "theme-carousel", SlideWidth: 420,
		SlideLabel: func(i, count int) string { return labels[i] + " " + strconv.Itoa(i+1) + " / " + strconv.Itoa(count) },
		Slide: func(cx *core.Scope, i int) core.Node {
			if i < len(offered) {
				return t.themeCard(cx, themes, offered[i])
			}
			return t.packageCard(cx, themes, packages[i-len(offered)])
		}}
}

// themeTitle is a theme's title on its card: the custom theme is 我的皮肤.
func (t *tab) themeTitle(cx *core.Scope, e candidatepreview.ThemeEntry) string {
	if e.ID == candidatepreview.ThemeCustom {
		return locales.CustomTitle(cx)
	}
	return e.Title
}

// themeDescription says what a built-in theme colours (globalThemeDescription): Linux hosts have no floating toolbar to colour.
func (t *tab) themeDescription(cx *core.Scope, e candidatepreview.ThemeEntry) string {
	candidateOnly := t.platform == hostenv.PlatformLinux
	switch e.ID {
	case candidatepreview.ThemeSystem:
		if candidateOnly {
			return locales.DescSystemCandidate(cx)
		}
		return locales.DescSystem(cx)
	case candidatepreview.ThemeNative:
		return locales.DescNative(cx)
	case candidatepreview.ThemeCustom:
		return locales.DescCustom(cx)
	}
	dark := e.Appearance == "dark"
	switch {
	case dark && candidateOnly:
		return locales.DescDarkCandidate(cx)
	case dark:
		return locales.DescDark(cx)
	case candidateOnly:
		return locales.DescLightCandidate(cx)
	}
	return locales.DescLight(cx)
}

func modeOf(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

// cardDark is a card's preview mode: its fixed appearance, else the user's preview toggle, else fallback.
func cardDark(fixed string, override *core.Signal[string], fallback func() bool) func() bool {
	return func() bool {
		switch {
		case fixed != "":
			return fixed == "dark"
		case override.Get() != "":
			return override.Get() == "dark"
		}
		return fallback()
	}
}

// themeCard is one built-in theme, or the custom theme drawn over its base without skins.
func (t *tab) themeCard(cx *core.Scope, themes candidatepreview.Themes, e candidatepreview.ThemeEntry) core.Node {
	id := e.ID
	custom := id == candidatepreview.ThemeCustom
	selected := func() bool { return t.globalTheme() == id && (!custom || t.selection().Shown == "") }
	fixed := e.Appearance
	if custom {
		fixed = themes.Appearance(candidatepreview.CustomBaseOf(t.custom()))
	}
	override := t.preview("theme:" + id)
	dark := cardDark(fixed, override, t.previewDark)
	key := func() candidatepreview.Key {
		if !custom {
			return candidatepreview.KeyOf(id, nil, dark(), "vertical", 0)
		}
		c := candidatepreview.CloneCustom(t.custom())
		c[candidatepreview.CustomCandidateSkin], c[candidatepreview.CustomCandidateSkinDk] = nil, nil
		return candidatepreview.KeyOf(candidatepreview.ThemeCustom, c, dark(), "vertical", 0)
	}
	drawn := candidatepreview.NewDrawn(cx, t.client, t.paths.PreferencesDirectory, key)
	look := func(horizontal bool) func() candidatepreview.Look {
		return func() candidatepreview.Look {
			d := candidatepreview.DrawnOr(drawn, dark())
			return candidatepreview.Look{Colors: d.Colors, Horizontal: horizontal, Count: 6, Preedit: true, Brand: true,
				Window: appearance.WindowOf(t.st, "")}
		}
	}
	choose := func(bool) {
		if custom {
			c := candidatepreview.CloneCustom(t.custom())
			c[candidatepreview.CustomCandidateSkin], c[candidatepreview.CustomCandidateSkinDk] = nil, nil
			t.st.SetMany(map[string]any{"global_theme": candidatepreview.ThemeCustom, "custom_theme": c})
			return
		}
		t.st.Set("global_theme", id)
	}
	toolbar := func() toolbarpreview.Look {
		return toolbarpreview.Look{Colors: candidatepreview.DrawnOr(drawn, dark()).Colors, ScalePercent: 100, IconSize: 24}
	}
	return t.card(cx, cardSpec{id: "theme-" + id, title: t.themeTitle(cx, e), description: func() string { return t.themeDescription(cx, e) },
		selected: selected, onSwitch: choose, fixed: fixed, override: override, dark: dark,
		previews: []core.Node{
			candidatepreview.Preview{Look: look(true), Label: t.themeTitle(cx, e), TestID: "theme-" + id + "-horizontal"},
			candidatepreview.Preview{Look: look(false), Label: t.themeTitle(cx, e), TestID: "theme-" + id + "-vertical"},
		}, toolbar: toolbar})
}

// slotLabel says which mode a package over base is used in (skinSlotLabel).
func (t *tab) slotLabel(cx *core.Scope, themes candidatepreview.Themes, base string) string {
	switch themes.Slot(base) {
	case "light":
		return locales.SlotLight(cx)
	case "dark":
		return locales.SlotDark(cx)
	}
	return locales.SlotBoth(cx)
}

// packageCard is one installed skin package.
func (t *tab) packageCard(cx *core.Scope, themes candidatepreview.Themes, p candidatepreview.Package) core.Node {
	fixed := themes.Appearance(p.Base)
	override := t.preview("package:" + p.ID)
	active := func() bool { return t.previewDark() }
	dark := cardDark(fixed, override, func() bool {
		if slices.Contains(p.Themes, modeOf(active())) {
			return active()
		}
		return len(p.Themes) == 0 || p.Themes[0] != "light"
	})
	selected := func() bool { return slices.Contains(t.selection().InUse, p.ID) }
	compatible := func() bool {
		return slices.Contains(p.Layouts, t.layout()) && (fixed != "" || slices.Contains(p.Themes, modeOf(active())))
	}
	description := func() string {
		if !compatible() {
			return locales.Unsupported(cx, strings.Join(p.Layouts, "/"), strings.Join(p.Themes, "/"))
		}
		if p.Description != nil && *p.Description != "" {
			return *p.Description
		}
		return locales.BasedOn(cx, themes.Entry(p.Base).Title)
	}
	slotCustom := map[string]any{candidatepreview.CustomBase: p.Base, candidatepreview.CustomCandidateSkin: p.ID, candidatepreview.CustomCandidateSkinDk: p.ID}
	resolve := func(layout string) *core.Resource[candidatepreview.Drawn] {
		return candidatepreview.NewDrawn(cx, t.client, t.paths.PreferencesDirectory, func() candidatepreview.Key {
			return candidatepreview.KeyOf(candidatepreview.ThemeCustom, slotCustom, dark(), layout, t.revision.Get())
		})
	}
	horizontal, vertical := resolve("horizontal"), resolve("vertical")
	look := func(r *core.Resource[candidatepreview.Drawn], h bool) func() candidatepreview.Look {
		return func() candidatepreview.Look {
			d := candidatepreview.DrawnOr(r, dark())
			return candidatepreview.Look{Colors: d.Colors, Horizontal: h, Count: 6, Preedit: true, Brand: true,
				Window: appearance.WindowOf(t.st, ""), Art: d.Art}
		}
	}
	slotOf := func(id string) (string, bool) {
		for _, q := range t.packages() {
			if q.ID == id {
				return themes.Slot(q.Base), true
			}
		}
		return "", false
	}
	onSwitch := func(on bool) {
		if core.Untracked(cx, selected) {
			t.st.SetMany(map[string]any{"global_theme": candidatepreview.ThemeCustom, "custom_theme": candidatepreview.RemoveSkin(t.custom(), p.ID)})
			return
		}
		t.st.SetMany(map[string]any{"global_theme": candidatepreview.ThemeCustom, "custom_theme": themes.ApplySkin(t.custom(), p.ID, p.Base, slotOf)})
	}
	meta := []string{p.ID}
	if p.Version != "" {
		meta = append(meta, "v"+p.Version)
	}
	if p.Author != nil && *p.Author != "" {
		meta = append(meta, *p.Author)
	}
	var notes []func() string
	notes = append(notes, func() string {
		h, _ := horizontal.Get()
		v, _ := vertical.Get()
		if (h.Art != nil && h.Art.Failed) || (v.Art != nil && v.Art.Failed) {
			return locales.ImageFailed(cx)
		}
		return ""
	})
	toolbarShown := t.toolbarPreview()
	if toolbarShown && p.ToolbarStylesheet != nil && *p.ToolbarStylesheet != "" {
		// The settings app draws no CSS, so the stylesheet is only read through skin_toolbar_stylesheet, which revalidates the package and the path: a sheet that cannot be read is a broken skin the user should hear of, one that can is drawn by the input method alone.
		root := ""
		if cat := t.catalog.GetUntracked(); cat != nil {
			root = cat.Directory
		}
		sheet := core.NewResource(cx, func() (int, bool) { return t.revision.Get(), t.client != nil && root != "" },
			func(ctx context.Context, _ int, _ core.ResourceInfo) (bool, error) {
				var css *string
				err := t.client.Call(ctx, "skin_toolbar_stylesheet", map[string]string{"directory": root, "id": p.ID}, &css)
				return err == nil, nil
			})
		notes = append(notes, func() string {
			if ok, loaded := sheet.Get(); loaded && !ok {
				return locales.StylesheetFailed(cx)
			}
			return locales.StylesheetUnsupported(cx)
		})
	}
	if toolbarShown && len(p.ToolbarImage) > 0 && string(p.ToolbarImage) != "null" {
		notes = append(notes, func() string { return locales.ImageToolbarUnsupported(cx) })
	}
	for _, n := range p.Notices {
		text := n
		notes = append(notes, func() string { return text })
	}
	toolbar := func() toolbarpreview.Look {
		d := candidatepreview.DrawnOr(vertical, dark())
		l := toolbarpreview.Look{Colors: d.Colors, ScalePercent: 100, IconSize: 24}
		if tb := p.Toolbar; tb != nil {
			colors := tb.Light
			if dark() {
				colors = tb.Dark
			}
			l.Package = &colors
			if r := tb.CornerRadiusDip; r != nil && *r >= 0 && *r <= 32 {
				radius := float32(*r)
				l.Radius = &radius
			}
		}
		return l
	}
	spec := cardSpec{id: "package-" + p.ID, title: p.Name, description: description, selected: selected, onSwitch: onSwitch,
		switchDisabled: func() bool { return !compatible() && !selected() },
		fixed:          fixed, override: override, dark: dark,
		details: []string{t.slotLabel(cx, themes, p.Base), strings.Join(meta, " · ")},
		previews: []core.Node{
			candidatepreview.Preview{Look: look(horizontal, true), Label: p.Name, TestID: "package-" + p.ID + "-horizontal"},
			candidatepreview.Preview{Look: look(vertical, false), Label: p.Name, TestID: "package-" + p.ID + "-vertical"},
		},
		toolbar: toolbar, notes: notes}
	if t.client != nil && t.client.Has("skin_delete") {
		spec.onDelete = func() { t.askDelete(p.ID) }
	}
	return t.card(cx, spec)
}

// toolbarPreview reports whether cards show the floating toolbar: the Linux hosts present the toolbar as an input method menu and phones have none.
func (t *tab) toolbarPreview() bool {
	return !t.c.Mobile && t.platform != hostenv.PlatformLinux
}

// cardSpec is what one card shows.
type cardSpec struct {
	id             string
	title          string
	description    func() string
	details        []string
	selected       func() bool
	onSwitch       func(bool)
	switchDisabled func() bool
	fixed          string
	override       *core.Signal[string]
	dark           func() bool
	previews       []core.Node
	toolbar        func() toolbarpreview.Look
	notes          []func() string
	onDelete       func()
}

// card lays out one theme card: the title with its state, the switch and the preview toggle, the descriptions, then the samples.
func (t *tab) card(cx *core.Scope, s cardSpec) core.Node {
	colors := ui.ColorsOf(cx)
	title := ui.Text(s.title, 14, ui.Medium, colors.Text)
	head := []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 2}, Children: []core.Node{
		title,
		core.Show{When: s.selected, Then: func(*core.Scope) core.Node {
			t := ui.Text(locales.InUse(cx), 11.5, ui.Medium, colors.Accent)
			t.TestID = s.id + "-in-use"
			return t
		}},
	}}}
	var actions []core.Node
	if s.fixed == "" {
		actions = append(actions, core.Dynamic(func(cx *core.Scope) core.Node {
			text := locales.PreviewDark(cx)
			if s.dark() {
				text = locales.PreviewLight(cx)
			}
			return ui.Button{Variant: ui.ButtonGhost, Text: text, TestID: s.id + "-preview-mode",
				OnPress: func() {
					if core.Untracked(cx, s.dark) {
						s.override.Set("light")
					} else {
						s.override.Set("dark")
					}
				}}
		}))
	}
	if s.onDelete != nil {
		actions = append(actions, ui.Button{Variant: ui.ButtonGhost, Text: locales.Delete(cx), Label: locales.DeleteLabel(cx, s.title), TestID: s.id + "-delete",
			OnPress: s.onDelete})
	}
	disabled := s.switchDisabled
	if disabled == nil {
		disabled = func() bool { return false }
	}
	actions = append(actions, core.View{Disabled: disabled, Style: core.Style{Disabled: ui.Dimmed()}, Children: []core.Node{
		ui.Switch{Checked: s.selected, OnChange: s.onSwitch, Label: locales.Use(cx, s.title), TestID: s.id + "-switch"}}})
	head = append(head, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: actions})

	texts := []core.Node{ui.Textf(s.description, 12, ui.Regular, colors.Muted)}
	for _, d := range s.details {
		texts = append(texts, ui.Text(d, 11.5, ui.Regular, colors.Muted))
	}
	stage := core.View{Style: core.Style{Gap: 12, Padding: core.All(12), CornerRadius: 8, AlignItems: core.AlignStart,
		Background: core.RGBA(0x808080, 0.08)}, Children: s.previews}
	body := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: head},
		core.View{Style: core.Style{Gap: 2}, Children: texts},
		stage,
	}
	if s.toolbar != nil && t.toolbarPreview() {
		body = append(body, toolbarpreview.Preview{Look: s.toolbar, Label: s.title, TestID: s.id + "-toolbar"})
	}
	for i, n := range s.notes {
		note := n
		text := ui.Textf(note, 11.5, ui.Regular, colors.Muted)
		text.TestID = s.id + "-note-" + strconv.Itoa(i)
		body = append(body, core.Show{When: func() bool { return note() != "" }, Then: func(*core.Scope) core.Node { return text }})
	}
	return core.View{TestID: s.id, Label: s.title, Style: core.Style{Gap: 10, Padding: core.All(14), CornerRadius: 10, BorderWidth: 1},
		StyleFunc: func() core.Style {
			if s.selected() {
				return core.Style{BorderColor: colors.Accent()}
			}
			return core.Style{BorderColor: colors.Border()}
		}, Children: body}
}

// summary says which skin each mode draws while the custom theme uses skins (slotSummary).
func (t *tab) summary(cx *core.Scope) func() string {
	return func() string {
		s := t.selection()
		if !s.Configured {
			return ""
		}
		part := func(mode, name string) string {
			if name == "" {
				return locales.SummaryNone(cx, mode)
			}
			return locales.SummaryUses(cx, mode, name)
		}
		return part(locales.SummaryLight(cx), s.Light) + "，" + part(locales.SummaryDark(cx), s.Dark) + "。"
	}
}

// askDelete opens the confirmation for package id; one deletion at a time.
func (t *tab) askDelete(id string) {
	if t.deleting || t.confirm.GetUntracked() != "" {
		return
	}
	t.notice.Set(notice{})
	t.confirm.Set(id)
}

func (t *tab) packageName(id string) string {
	for _, p := range t.packages() {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// confirmation is the dialog that asks before a skin folder is deleted.
func (t *tab) confirmation(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		id := t.confirm.Get()
		if id == "" {
			return core.View{}
		}
		name := core.Untracked(cx, func() string { return t.packageName(id) })
		return ui.AlertDialog{Open: func() bool { return t.confirm.Get() != "" }, TestID: "delete-confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					t.confirm.Set("")
				}
			},
			Title: locales.DeleteTitle(cx), Description: locales.DeleteMessage(cx, name),
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "delete-cancel", OnPress: func() { t.confirm.Set("") }},
				{Text: locales.DeleteConfirm(cx), Variant: ui.ButtonPrimary, Color: ui.ColorsOf(cx).Danger, TestID: "delete-confirm-button",
					OnPress: func() { t.confirm.Set(""); t.remove(id, name) }},
			}}
	})
}

// remove deletes package id through skin_delete, which refuses a skin a custom theme slot still holds.
func (t *tab) remove(id, name string) {
	cat := t.catalog.GetUntracked()
	if cat == nil || t.client == nil {
		return
	}
	shownInUse := slices.Contains(core.Untracked(t.cx, t.selection).InUse, id)
	t.deleting = true
	var result struct {
		Synced bool `json:"synced"`
		candidatepreview.Catalog
	}
	req := map[string]string{"directory": cat.Directory, "preferences_directory": t.paths.PreferencesDirectory, "id": id}
	rust.Do(t.cx, func(ctx context.Context) error {
		return t.client.Call(ctx, "skin_delete", req, &result)
	}, func(err error) {
		t.deleting = false
		if err == nil {
			if result.Directory == "" {
				result.Directory = cat.Directory
			}
			t.land(result.Catalog)
			if result.Synced {
				t.notice.Set(notice{text: locales.DeletedSynced(t.cx, name)})
			} else {
				t.notice.Set(notice{text: locales.Deleted(t.cx, name)})
			}
			return
		}
		var e *rust.Error
		code := ""
		if errors.As(err, &e) {
			code = e.Code
		}
		t.notice.Set(notice{failed: true, text: deletionFailure(t.cx, code, name, shownInUse)})
		if code == "candidate_skin_not_installed" {
			t.scan(false)
		}
	})
}

// deletionFailure says why a deletion failed, by the host's code (skinDeletionFailure).
func deletionFailure(cx *core.Scope, code, name string, shownInUse bool) string {
	switch code {
	case "candidate_skin_in_use":
		if shownInUse {
			return locales.DeleteInUse(cx, name)
		}
		return locales.DeleteInSlot(cx, name)
	case "candidate_skin_not_installed":
		return locales.DeleteMissing(cx, name)
	case "candidate_skin_package":
		return locales.DeletePackage(cx, name)
	}
	return locales.DeleteFailed(cx, name)
}

// importsSkin reports whether the folder action imports a picked skin instead of opening the skin folder: the hosts whose skin folder sits in a sandbox say so (skin_directory_import), and so do desktops whose shell cannot reveal a folder.
func (t *tab) importsSkin() bool {
	return t.c.Bool("skin_directory_import", false) || !t.c.Can(platform.CanOpenDirectory)
}

// directoryGroup is the 外部皮肤 row: where external skins come from and what the last scan found.
func (t *tab) directoryGroup(cx *core.Scope) core.Node {
	imports := t.importsSkin()
	help := locales.ExternalHelp(cx)
	actionText, actionBusy := locales.OpenDirectory(cx), locales.Opening(cx)
	if imports {
		help, actionText, actionBusy = locales.ExternalHelpImport(cx), locales.Import(cx), locales.Importing(cx)
	}
	status := func() string {
		cat := t.catalog.Get()
		switch {
		case t.busy.Get():
			return locales.Scanning(cx)
		case cat == nil:
			return locales.NotScanned(cx)
		case len(cat.Packages) == 0:
			return locales.NoSkins(cx)
		}
		if !imports {
			return cat.Directory
		}
		return ""
	}
	problem := func() string {
		if f := t.openFailed.Get(); f != "" {
			return f
		}
		if t.failed.Get() {
			if t.catalog.Get() != nil {
				return locales.ScanFailedKept(cx)
			}
			return locales.ScanFailed(cx)
		}
		return ""
	}
	action := core.Dynamic(func(cx *core.Scope) core.Node {
		text := actionText
		if t.opening.Get() {
			text = actionBusy
		}
		return ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: "skin-folder",
			Disabled: t.opening.Get, OnPress: func() { t.folderAction(cx, imports) }}
	})
	refresh := core.Dynamic(func(cx *core.Scope) core.Node {
		text := locales.Refresh(cx)
		if t.busy.Get() {
			text = locales.Refreshing(cx)
		}
		return ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: "skin-refresh", Disabled: t.busy.Get, OnPress: func() { t.scan(true) }}
	})
	rows := []core.Node{row.Row{Title: locales.External(cx), Help: []string{help}, Status: status, Problem: problem, TestID: "external",
		Control: core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{action, refresh}}}}
	rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
		cat := t.catalog.Get()
		if cat == nil || len(cat.Issues) == 0 {
			return core.View{}
		}
		colors := ui.ColorsOf(cx)
		var lines []core.Node
		for _, issue := range cat.Issues {
			lines = append(lines, ui.Text(locales.Issue(cx, issue.Folder, issue.Reason), 11.5, ui.Regular, colors.Muted))
		}
		open := core.NewSignal(cx, false)
		return core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: []core.Node{
			ui.Collapsible{Text: locales.Issues(cx, strconv.Itoa(len(cat.Issues))), Open: open.Get, OnOpenChange: open.Set, TestID: "skin-issues",
				Content: core.View{Style: core.Style{Gap: 2}, Children: lines}}}}
	}))
	return row.Group{Title: locales.DirectoryGroup(cx), Rows: rows, TestID: "directory"}
}

// folderAction opens the skin folder, which the shell creates when it is missing, or imports a picked folder through the skin_import job and rescans.
func (t *tab) folderAction(cx *core.Scope, imports bool) {
	if t.opening.GetUntracked() {
		return
	}
	cat := t.catalog.GetUntracked()
	if cat == nil {
		t.scan(true)
		return
	}
	root := cat.Directory
	t.openFailed.Set("")
	if !imports {
		t.opening.Set(true)
		// The shell creates the folder: on macOS settings-host does, through real directories only, as the Tauri skin folder command did.
		rust.Do(t.cx, func(ctx context.Context) error {
			return t.shell.OpenDirectory(ctx, root)
		}, func(err error) {
			t.opening.Set(false)
			if err != nil {
				t.openFailed.Set(locales.OpenFailed(t.cx))
			}
		})
		return
	}
	t.opening.Set(true)
	cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
		if err != nil || len(dirs) == 0 {
			t.opening.Set(false)
			if err != nil {
				t.openFailed.Set(locales.ImportFailed(t.cx))
			}
			return
		}
		source := dirs[0].Path
		if source == "" {
			t.opening.Set(false)
			t.openFailed.Set(locales.ImportNoPath(t.cx))
			return
		}
		rust.Do(t.cx, func(ctx context.Context) error {
			job, err := t.client.Start(ctx, "skin_import", map[string]string{"source": source, "directory": root})
			if err != nil {
				return err
			}
			return job.Wait(ctx, nil)
		}, func(err error) {
			t.opening.Set(false)
			if err != nil {
				t.openFailed.Set(locales.ImportFailed(t.cx))
				return
			}
			t.scan(true)
		})
	})
}
