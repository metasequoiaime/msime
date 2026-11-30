package habits

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/input/habits/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// The paging keys of the navigation preferences, in the order the 翻页方式 list shows them (candidate-paging-options.ts).
var navigationKeys = []string{"minus_equal", "comma_period", "brackets", "tab", "page_up_down", "mouse_wheel", "arrows", "left_right"}

// DefaultNavigation is client-core's navigation default; mouse_wheel is optional and stays unwritten until the user sets it.
var DefaultNavigation = map[string]any{
	"minus_equal": true, "comma_period": true, "brackets": false, "tab": true,
	"page_up_down": true, "arrows": true, "left_right": true,
}

// DefaultWordCharacter is client-core's word-to-character default.
var DefaultWordCharacter = map[string]any{"enabled": true, "keys": "brackets"}

// The key groups word to character can use.
var wordCharacterKeys = []string{"brackets", "minus_equal"}

// navigationLabel is how each paging key shows.
func navigationLabel(cx *core.Scope, key string) string {
	switch key {
	case "minus_equal":
		return "- / ="
	case "comma_period":
		return ", / ."
	case "brackets":
		return "[ / ]"
	case "tab":
		return "Shift+Tab / Tab"
	case "page_up_down":
		return "PageUp / PageDown"
	case "mouse_wheel":
		return locales.PagingMouseWheel(cx)
	case "arrows":
		return locales.PagingArrows(cx)
	case "left_right":
		return locales.PagingLeftRight(cx)
	}
	return key
}

// navigationOn reads one paging key: mouse_wheel is off while unset, left_right on, as candidate-paging-options.ts reads them.
func navigationOn(nav map[string]any, key string) bool {
	return boolOf(nav, key, key == "left_right")
}

// Selection is the 选词与翻页 tab: word to character, the second and third candidate keys, what Backspace and Esc keep, and the paging keys, which share keys with word to character and so sit in the same group.
func Selection(cx *core.Scope) core.Node {
	p := newPage(cx)
	nav := p.objectGetter("navigation", DefaultNavigation)
	wc := p.objectGetter("word_character", DefaultWordCharacter)
	rows := []core.Node{wordCharacterRow(cx, p, nav, wc),
		switchrow.Row{Title: locales.SecondThird(cx), Help: []string{locales.SecondThirdHelp(cx)}, TestID: "second-third",
			Checked: p.boolAt("second_third_candidate.enabled", false), Disabled: p.busy,
			OnChange: func(on bool) {
				p.st.Set("second_third_candidate", map[string]any{"enabled": on, "keys": "semicolon_quote"})
			}},
		switchrow.Row{Title: locales.BackspaceReverts(cx), Help: []string{locales.BackspaceRevertsHelp(cx)}, TestID: "backspace-reverts",
			Checked: p.boolAt("backspace_reverts_selection", true), OnChange: p.set("backspace_reverts_selection"), Disabled: p.busy},
		switchrow.Row{Title: locales.EscapeKeeps(cx), Help: []string{locales.EscapeKeepsHelp(cx)}, TestID: "escape-keeps",
			Checked: p.boolAt("escape_keeps_selected_word", false), OnChange: p.set("escape_keeps_selected_word"), Disabled: p.busy},
		pagingRow(cx, p, nav, wc),
	}
	return tab(TabSelection, row.Group{Title: locales.SelectionGroup(cx), Rows: rows, TestID: "selection-group"})
}

// wordCharacterRow is word to character: on iOS, whose keyboard gets no hardware keys, a switch for the long press on a candidate; elsewhere one choice of off or the key group, a group paging already uses being unavailable unless it is the current one.
func wordCharacterRow(cx *core.Scope, p *page, nav, wc func() map[string]any) core.Node {
	if p.ios() {
		return switchrow.Row{Title: locales.WordCharacter(cx), Help: []string{locales.WordCharacterHelpIos(cx)}, TestID: "word-character",
			Checked: func() bool { return boolOf(wc(), "enabled", true) }, Disabled: p.busy,
			OnChange: func(on bool) {
				w := core.Untracked(cx, wc)
				if on {
					// The paging key group goes first, so the file never holds both on one key group.
					p.patch("navigation", DefaultNavigation, func(m map[string]any) { m[stringOf(w, "keys", "brackets")] = false })
				}
				w["enabled"] = on
				p.st.Set("word_character", w)
			}}
	}
	current := func() string {
		w := wc()
		if !boolOf(w, "enabled", true) {
			return "off"
		}
		return stringOf(w, "keys", "brackets")
	}
	opts := []ui.Option[string]{{Value: "off", Label: locales.Off(cx), TestID: "word-character-off"}}
	for _, k := range wordCharacterKeys {
		key := k
		opts = append(opts, ui.Option[string]{Value: key, Label: navigationLabel(cx, key), TestID: "word-character-" + key,
			Disabled: func() bool { return navigationOn(nav(), key) && current() != key }})
	}
	return selectrow.Row[string]{Title: locales.WordCharacter(cx), Help: []string{locales.WordCharacterHelp(cx)}, TestID: "word-character",
		Options: opts, Value: current, Disabled: p.busy,
		OnChange: func(choice string) {
			// Off keeps the remembered key group for the next time it is turned on.
			p.patch("word_character", DefaultWordCharacter, func(m map[string]any) {
				if choice == "off" {
					m["enabled"] = false
					return
				}
				m["enabled"] = true
				m["keys"] = choice
			})
		}}
}

// pagingRow is the paging keys. Turning on a key group word to character uses turns word to character off first. Hosts that fix Tab and PageUp/PageDown on (tab_page_paging_switches false: macOS, Windows) list neither and say so.
func pagingRow(cx *core.Scope, p *page, nav, wc func() map[string]any) core.Node {
	tabPage := p.caps.Bool("tab_page_paging_switches", true)
	var checks []core.Node
	for _, k := range navigationKeys {
		key := k
		if !tabPage && (key == "tab" || key == "page_up_down") {
			continue
		}
		checks = append(checks, ui.Checkbox{Text: navigationLabel(cx, key), TestID: "paging-" + key, Disabled: p.busy,
			Checked: func() bool { return navigationOn(nav(), key) },
			OnChange: func(on bool) {
				w := core.Untracked(cx, wc)
				if on && boolOf(w, "enabled", true) && stringOf(w, "keys", "brackets") == key {
					w["enabled"] = false
					p.st.Set("word_character", w)
				}
				p.patch("navigation", DefaultNavigation, func(m map[string]any) { m[key] = on })
			}})
	}
	var help []string
	if p.linux() {
		help = append(help, locales.PagingWheelLinux(cx))
	}
	var status func() string
	if !tabPage {
		status = func() string { return locales.PagingFixed(cx) }
	}
	return row.Row{Title: locales.Paging(cx), Help: help, Status: status, Stacked: true, TestID: "paging", Disabled: p.busy,
		Control: core.View{Style: core.Style{Gap: 6}, Children: checks}}
}
