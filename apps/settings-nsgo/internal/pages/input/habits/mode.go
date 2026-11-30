package habits

import (
	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/input/habits/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// Mode is the 中英模式 tab: the 中英文 group of input-shared-settings-section.tsx, with the app exceptions and the Vim mode apps the input page adds to it.
func Mode(cx *core.Scope) core.Node {
	p := newPage(cx)
	rows := []core.Node{
		selectrow.Row[string]{Title: locales.DefaultMode(cx), Help: []string{locales.DefaultModeHelp(cx)}, TestID: "default-mode",
			Options: options(ModeChinese, locales.ModeChinese(cx), ModeEnglish, locales.ModeEnglish(cx)),
			Value:   p.stringAt("default_ime_mode", ModeChinese), OnChange: func(v string) { p.st.Set("default_ime_mode", v) },
			Disabled: p.busy},
	}
	if p.caps.Bool("ime_mode_scope", false) {
		rows = append(rows, selectrow.Row[string]{Title: locales.ModeScope(cx), Help: []string{locales.ModeScopeHelp(cx)}, TestID: "mode-scope",
			Options: options("app", locales.ModeScopeApp(cx), "global", locales.ModeScopeGlobal(cx)),
			Value:   p.stringAt("ime_mode_scope", "app"), OnChange: func(v string) { p.st.Set("ime_mode_scope", v) },
			Disabled: p.busy})
	}
	if p.caps.Bool("input_mode_hud", false) {
		rows = append(rows, switchrow.Row{Title: locales.ModeHud(cx), Help: []string{locales.ModeHudHelp(cx)}, TestID: "mode-hud",
			Checked: p.boolAt("input_mode_hud", true), OnChange: p.set("input_mode_hud"), Disabled: p.busy})
		// Linux adds the corner hint and the focus hint, each saved apart from the switch hint.
		if p.linux() {
			rows = append(rows,
				switchrow.Row{Title: locales.ModeCornerHud(cx), Help: []string{locales.ModeCornerHudHelp(cx)}, TestID: "mode-corner-hud",
					Checked: p.boolAt("input_mode_corner_hud", true), OnChange: p.set("input_mode_corner_hud"), Disabled: p.busy},
				switchrow.Row{Title: locales.ModeFocusHud(cx), Help: []string{locales.ModeFocusHudHelp(cx)}, TestID: "mode-focus-hud",
					Checked: p.boolAt("input_mode_focus_hud", false), OnChange: p.set("input_mode_focus_hud"), Disabled: p.busy})
		}
	}
	if p.caps.Bool("input_mode_status_item", false) {
		rows = append(rows, switchrow.Row{Title: locales.ModeStatusItem(cx), Help: []string{locales.ModeStatusItemHelp(cx)}, TestID: "mode-status-item",
			Checked: p.boolAt("input_mode_status_item", false), OnChange: p.set("input_mode_status_item"), Disabled: p.busy})
	}
	groups := []core.Node{row.Group{Title: locales.ModeGroup(cx), Rows: rows, TestID: "mode-group"}}
	// App exceptions exist only on hosts that know the foreground application (macOS by bundle identifier, Windows by process base name, Linux by the program name its framework reports).
	if p.caps.Bool("app_input_mode_rules", false) {
		groups = append(groups, appRulesGroup(cx, p))
	}
	if p.caps.Bool("vim_mode_apps", false) {
		groups = append(groups, vimAppsGroup(cx, p))
	}
	return tab(TabMode, groups...)
}

// appRulesGroup is the app exceptions: a starting mode per application, which wins over the default mode and the remembered one, "global" scope included, until the user switches by hand in that application. New exceptions start in Chinese, as in the macOS native settings.
func appRulesGroup(cx *core.Scope, p *page) core.Node {
	const path = "app_input_mode_rules"
	rules := func() map[string]any { return p.object(path, nil) }
	l := &appList{p: p, id: "app-rules",
		ids: func() []string { return sortedKeys(rules()) },
		add: func(id string) {
			p.patch(path, nil, func(m map[string]any) { m[id] = ModeChinese })
		},
		remove: func(id string) {
			p.patch(path, nil, func(m map[string]any) { delete(m, id) })
		},
		mode: func(id string) string {
			if s, ok := rules()[id].(string); ok {
				return s
			}
			return ModeChinese
		},
		setMode: func(id, mode string) {
			p.patch(path, nil, func(m map[string]any) { m[id] = mode })
		},
		listName:     func() string { return locales.AppRulesListName(cx) },
		pickLabel:    locales.AddApplication(cx),
		addTitle:     locales.AppRulesAdd(cx),
		addHelp:      []string{locales.AppRulesAddHelp(cx)},
		removeLabel:  func(name string) string { return locales.AppRulesRemove(cx, name) },
		modeLabel:    func(name string) string { return locales.AppRulesMode(cx, name) },
		typedLabel:   typedLabel(cx, p),
		typedExample: typedExample(cx, p),
	}
	help := []string{locales.AppRulesHelp(cx)}
	if p.linux() {
		help = append(help, locales.AppRulesHelpLinux(cx))
	}
	return row.Group{Title: locales.AppRulesGroup(cx), Help: help, Rows: l.nodes(cx), TestID: "app-rules-group",
		Note: func() string {
			if len(l.ids()) == 0 {
				return locales.AppRulesEmpty(cx)
			}
			return ""
		}}
}

// vimAppsGroup is the Vim mode apps: in these applications an unmodified Esc also switches the input method to English as the application receives it; with a composition or candidates open, Esc still only cancels them.
func vimAppsGroup(cx *core.Scope, p *page) core.Node {
	l := stringList(cx, p, "vim_mode_apps", "vim-apps")
	l.listName = func() string { return locales.VimListName(cx) }
	l.pickLabel = locales.AddApplication(cx)
	l.addTitle = locales.VimAdd(cx)
	l.addHelp = []string{locales.VimAddHelp(cx)}
	l.removeLabel = func(name string) string { return locales.VimRemove(cx, name) }
	return row.Group{Title: locales.VimGroup(cx), Help: []string{locales.VimHelp(cx)}, Rows: l.nodes(cx), TestID: "vim-apps-group",
		Note: func() string {
			if len(l.ids()) == 0 {
				return locales.VimEmpty(cx)
			}
			return ""
		}}
}

// stringList is an appList over the array of identifiers at path, sorted for display, appended to and filtered as the React lists are.
func stringList(cx *core.Scope, p *page, path, id string) *appList {
	ids := func() []string { return stringsOf(p.st.Get(path)) }
	return &appList{p: p, id: id,
		ids: func() []string {
			s := ids()
			sortStrings(s)
			return s
		},
		add: func(app string) {
			p.st.Set(path, anyStrings(append(core.Untracked(cx, ids), app)))
		},
		remove: func(app string) {
			var kept []string
			for _, x := range core.Untracked(cx, ids) {
				if x != app {
					kept = append(kept, x)
				}
			}
			p.st.Set(path, anyStrings(kept))
		},
		typedLabel:   typedLabel(cx, p),
		typedExample: typedExample(cx, p),
	}
}

// typedLabel names the typed identifier field per platform.
func typedLabel(cx *core.Scope, p *page) string {
	switch {
	case p.windows():
		return locales.TypedWindows(cx)
	case p.linux():
		return locales.TypedLinux(cx)
	}
	return locales.TypedMacos(cx)
}

// typedExample is the placeholder of the typed identifier field.
func typedExample(cx *core.Scope, p *page) string {
	switch {
	case p.windows():
		return locales.TypedExampleWindows(cx)
	case p.linux():
		return locales.TypedExampleLinux(cx)
	}
	return locales.TypedExampleMacos(cx)
}
