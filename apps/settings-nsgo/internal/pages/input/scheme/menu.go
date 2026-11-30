package scheme

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// The macOS methods of msime-settings-host this tab uses.
const (
	methodEnabledModes = "macos.enabled_input_modes"
	methodKeymapLegacy = "macos.shuangpin_keymap_legacy"
	// methodOpenInputSettings opens System Settings' keyboard pane, where input sources are added (P-mac's macos_shell).
	methodOpenInputSettings = "macos.open_input_source_settings"
)

// After 打开键盘设置 the list is read again this often for this long: the settings window does not always regain the focus when the user adds a mode in System Settings.
const (
	menuRecheck       = 3 * time.Second
	menuRecheckWindow = 2 * time.Minute
)

func entryText(cx *core.Scope, key string) string {
	switch key {
	case "modeHans":
		return locales.ModeHans(cx)
	case "modeShuangpin":
		return locales.ModeShuangpin(cx)
	case "modeWubi":
		return locales.ModeWubi(cx)
	case "modeCantonese":
		return locales.ModeCantonese(cx)
	case "modeZhuyin":
		return locales.ModeZhuyin(cx)
	case "modeJapaneseEntry":
		return locales.ModeJapaneseEntry(cx)
	case "modeKoreanEntry":
		return locales.ModeKoreanEntry(cx)
	case "modeVietnameseEntry":
		return locales.ModeVietnameseEntry(cx)
	case "modeTibetanEntry":
		return locales.ModeTibetanEntry(cx)
	case "modeStroke":
		return locales.ModeStroke(cx)
	case "modeRoman":
		return locales.ModeRoman(cx)
	case "languageCantonese":
		return locales.LanguageCantonese(cx)
	case "languageTraditional":
		return locales.LanguageTraditional(cx)
	case "languageJapanese":
		return locales.LanguageJapanese(cx)
	case "languageKorean":
		return locales.LanguageKorean(cx)
	case "languageVietnamese":
		return locales.LanguageVietnamese(cx)
	case "languageTibetan":
		return locales.LanguageTibetan(cx)
	}
	return locales.LanguageSimplified(cx)
}

// entryName is an entry's name in the input menu: the product name in it becomes the edition's.
func (t *tab) entryName(cx *core.Scope, e shownEntry) string {
	name := entryText(cx, e.nameOf)
	if t.h.edition != nil && t.h.edition.DisplayName != "" {
		name = strings.Replace(name, locales.ProductName(cx), t.h.edition.DisplayName, 1)
	}
	return name
}

func (t *tab) productName(cx *core.Scope) string {
	if t.h.edition != nil && t.h.edition.DisplayName != "" {
		return t.h.edition.DisplayName
	}
	return locales.ProductName(cx)
}

// menuRow is 菜单栏入口: the modes still missing from the macOS input menu, grouped by the language System Settings' Add dialog lists them under, and the button that opens it. macOS lets no process enable a keyboard input mode, so the user adds them there. The row is empty until the list could be read.
func (t *tab) menuRow(cx *core.Scope) core.Node {
	enabled := anySignal[[]string](cx, nil)
	known := core.NewSignal(cx, false)
	problem := core.NewSignal(cx, "")
	expanded := core.NewSignal(cx, false)
	opening := core.NewSignal(cx, false)
	reading := false
	refresh := func() {
		if reading {
			return
		}
		reading = true
		var modes []string
		rust.Do(cx, func(ctx context.Context) error {
			return t.client.Call(ctx, methodEnabledModes, nil, &modes)
		}, func(err error) {
			reading = false
			if err != nil {
				return
			}
			enabled.Set(modes)
			known.Set(modes != nil)
		})
	}
	refresh()
	var until time.Time
	var tick func()
	tick = func() {
		if time.Now().After(until) {
			return
		}
		refresh()
		cx.AfterFunc(menuRecheck, tick)
	}
	missing := func() []shownEntry {
		return missingEntries(enabled.Get(), t.h.schemes, t.h.edition)
	}
	status := func() string {
		if !known.Get() {
			return ""
		}
		m := missing()
		if len(m) == 0 {
			return locales.MenuEntriesComplete(cx, t.productName(cx))
		}
		scheme := t.scheme()
		for _, e := range m {
			if e.scheme == scheme {
				return locales.MenuEntriesCurrentMissing(cx, t.entryName(cx, e), entryText(cx, e.language))
			}
		}
		return locales.MenuEntriesMissing(cx, strconv.Itoa(len(m)))
	}
	canOpen := t.has(methodOpenInputSettings)
	control := core.Dynamic(func(cx *core.Scope) core.Node {
		if !known.Get() || len(missing()) == 0 || !canOpen {
			return core.View{}
		}
		return ui.Button{Text: locales.MenuEntriesOpen(cx), Variant: ui.ButtonSecondary, TestID: "menu-entries-open",
			Disabled: opening.Get,
			OnPress: func() {
				opening.Set(true)
				problem.Set("")
				until = time.Now().Add(menuRecheckWindow)
				rust.Do(cx, func(ctx context.Context) error {
					return t.client.Call(ctx, methodOpenInputSettings, nil, nil)
				}, func(err error) {
					opening.Set(false)
					if err != nil {
						problem.Set(locales.MenuEntriesOpenFailed(cx))
						return
					}
					cx.AfterFunc(menuRecheck, tick)
				})
			}}
	})
	head := row.Row{Title: locales.MenuEntries(cx), Help: []string{locales.MenuEntriesHelp(cx)}, Status: status, Problem: problem.Get,
		TestID: "menu-entries", Control: control}
	list := core.Show{When: func() bool { return known.Get() && len(missing()) > 0 }, Then: func(cx *core.Scope) core.Node {
		return ui.Collapsible{Open: expanded.Get, OnOpenChange: expanded.Set, TestID: "menu-entries-list",
			Text:    locales.MenuEntriesShow(cx, strconv.Itoa(len(core.Untracked(cx, missing)))),
			Content: core.Dynamic(func(cx *core.Scope) core.Node { return t.menuGroups(cx, groupEntries(missing())) }),
			Style:   core.Style{Padding: core.Edges{Left: 12, Right: 12, Bottom: 8}}}
	}}
	return core.View{Children: []core.Node{head, list}}
}

// menuGroups lists the missing entries a language a line, in the input menu's order.
func (t *tab) menuGroups(cx *core.Scope, groups []entryGroup) core.Node {
	colors := ui.ColorsOf(cx)
	var lines []core.Node
	for _, g := range groups {
		names := make([]string, len(g.entries))
		for i, e := range g.entries {
			names[i] = t.entryName(cx, e)
		}
		lines = append(lines, core.View{TestID: "menu-language-" + g.language, Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(72)}, Children: []core.Node{ui.Text(entryText(cx, g.language), 12, ui.Medium, colors.Muted)}},
			ui.Text(join(cx, names), 12, ui.Regular, colors.Text),
		}})
	}
	return core.View{Style: core.Style{Gap: 4, Padding: core.Edges{Top: 6}}, Children: lines}
}
