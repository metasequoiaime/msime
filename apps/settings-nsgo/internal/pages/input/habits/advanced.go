package habits

import (
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/input/habits/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// DefaultLocalModes is client-core's quick mode defaults; members added later stay unwritten until the user sets them.
var DefaultLocalModes = map[string]any{
	"unicode": true, "date_time": true, "quick_phrase": true, "emoji": true, "kaomoji": true,
	"symbol": true, "super_jianpin": true, "temporary_english": true, "temporary_japanese": true,
}

// shiftLetterModes are the modes entered with Shift and a letter, which the master switch holds; / and @ are not among them.
var shiftLetterModes = map[string]bool{
	"unicode": true, "date_time": true, "quick_phrase": true, "emoji": true, "kaomoji": true, "symbol": true,
	"super_jianpin": true, "temporary_english": true, "temporary_japanese": true, "chaizi": true, "expression": true,
}

// LocalModeState is one quick mode's switch as local-mode-preferences.ts reads it: a missing key reads on for the symbol mode, the inline date and its menu, and for the radical lookup on touch hosts (which show no master switch); other late members read off. A mode is disabled while the master switch, where shown, is off, @ places while @ is off and the date menu while inline dates are off.
func LocalModeState(modes map[string]any, key string, shiftLetterSwitch bool) (checked, disabled bool) {
	entry := !shiftLetterSwitch || boolOf(modes, "shift_letter_entry", true)
	defaultOn := key == "symbol" || key == "date_time_menu" || key == "date_time_inline" || (key == "chaizi" && !shiftLetterSwitch)
	checked = boolOf(modes, key, defaultOn)
	disabled = (key == "mention_places" && !boolOf(modes, "mention", false)) ||
		(key == "date_time_menu" && !boolOf(modes, "date_time_inline", true)) ||
		(!entry && shiftLetterModes[key])
	return checked, disabled
}

// localMode is one quick mode's row.
type localMode struct{ key, title, help string }

// localModes are the quick modes this host offers, as local-mode-options.ts lists them: temporary Japanese where the edition carries it, then V, / and @ where the host routes them, @ only where the name list can be edited, with @ places after it.
func localModes(cx *core.Scope, p *page, triggers, mentions, quickPhraseCandidates, translationService bool) []localMode {
	ios := p.ios()
	entry := func(title string) string { return locales.IosEntry(cx, title) }
	modes := []localMode{
		{"quick_phrase", locales.LmQuickPhrase(cx), locales.LmQuickPhraseHelp(cx)},
		{"date_time", locales.LmDateTime(cx), locales.LmDateTimeHelp(cx)},
		{"date_time_inline", locales.LmDateTimeInline(cx), locales.LmDateTimeInlineHelp(cx)},
		{"date_time_menu", locales.LmDateTimeMenu(cx), locales.LmDateTimeMenuHelp(cx)},
		{"unicode", locales.LmUnicode(cx), locales.LmUnicodeHelp(cx)},
		{"emoji", locales.LmEmoji(cx), locales.LmEmojiHelp(cx)},
		{"kaomoji", locales.LmKaomoji(cx), locales.LmKaomojiHelp(cx)},
		{"symbol", locales.LmSymbol(cx), locales.LmSymbolHelp(cx)},
		{"super_jianpin", locales.LmSuperJianpin(cx), locales.LmSuperJianpinHelp(cx)},
		{"temporary_english", locales.LmTemporaryEnglish(cx), locales.LmTemporaryEnglishHelp(cx)},
		{"temporary_japanese", locales.LmTemporaryJapanese(cx), locales.LmTemporaryJapaneseHelp(cx)},
		{"chaizi", locales.LmChaizi(cx), locales.LmChaiziHelp(cx)},
	}
	if ios {
		iosHelp := map[string]string{
			"quick_phrase":       entry(locales.IosQuickPhrase(cx)) + locales.LmQuickPhraseHelpIos(cx),
			"date_time":          entry(locales.IosDateTime(cx)) + locales.LmDateTimeHelpIos(cx),
			"unicode":            entry(locales.IosUnicode(cx)) + locales.LmUnicodeHelpIos(cx),
			"emoji":              entry(locales.IosEmoji(cx)) + locales.LmEmojiHelpIos(cx),
			"kaomoji":            entry(locales.IosKaomoji(cx)) + locales.LmKaomojiHelpIos(cx),
			"symbol":             entry(locales.IosSymbol(cx)) + locales.LmSymbolHelpIos(cx),
			"super_jianpin":      entry(locales.IosSuperJianpin(cx)) + locales.LmSuperJianpinHelpIos(cx),
			"temporary_english":  entry(locales.IosTemporaryEnglish(cx)) + locales.LmTemporaryEnglishHelpIos(cx),
			"temporary_japanese": entry(locales.IosTemporaryJapanese(cx)) + locales.LmTemporaryJapaneseHelpIos(cx),
			"chaizi":             entry(locales.IosChaizi(cx)) + locales.LmChaiziHelpIos(cx),
		}
		for i, m := range modes {
			if h, ok := iosHelp[m.key]; ok {
				modes[i].help = h
			}
		}
	}
	if !p.temporaryJapanese() {
		kept := modes[:0]
		for _, m := range modes {
			if m.key != "temporary_japanese" {
				kept = append(kept, m)
			}
		}
		modes = kept
	}
	if triggers {
		command := localMode{"command", locales.LmCommand(cx), locales.LmCommandHelp(cx)}
		if !translationService {
			command.help += locales.LmCommandNoTranslation(cx)
		}
		modes = append(modes, localMode{"expression", locales.LmExpression(cx), locales.LmExpressionHelp(cx)}, command)
		if mentions {
			modes = append(modes,
				localMode{"mention", locales.LmMention(cx), locales.LmMentionHelp(cx)},
				localMode{"mention_places", locales.LmMentionPlaces(cx), locales.LmMentionPlacesHelp(cx)})
		}
	}
	for i, m := range modes {
		if m.key == "quick_phrase" && quickPhraseCandidates {
			modes[i].help = locales.LmQuickPhraseHelpMixed(cx)
		}
	}
	return modes
}

// translationServiceChosen reports whether a translation service answers the / mode's fy command, as use-translation-settings.ts derives the provider: the account on desktops, NiuTrans, a custom service, Tencent Cloud with usable keys (Linux keeps them in the provider's own file, so there an enabled Tencent counts), or the AI assistant where the host offers AI generation.
func translationServiceChosen(p *page) bool {
	st := p.st
	desktop := !p.mobile
	niutrans := core.Untracked(p.cx, p.boolAt("niutrans.enabled", false))
	custom := core.Untracked(p.cx, p.boolAt("custom_translation.enabled", false))
	tencentOn := core.Untracked(p.cx, p.boolAt("tencent_tmt.enabled", true))
	configured := func(path string) bool {
		v := strings.TrimSpace(core.Untracked(p.cx, prefsString(st, path)))
		return v != "" && !(strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) && !strings.HasPrefix(v, "FAKESECRET_")
	}
	tencentConfigured := configured("tencent_tmt.secret_id") && configured("tencent_tmt.secret_key")
	switch {
	case desktop && core.Untracked(p.cx, p.boolAt("translation_account", false)) && !niutrans && !custom && !(tencentOn && tencentConfigured):
		return true
	case niutrans, custom:
		return true
	case tencentOn:
		return tencentConfigured || p.linux()
	}
	return core.Untracked(p.cx, p.boolAt("translation_ai", false)) && p.caps.Bool("ai_generation", true)
}

// Advanced is the 高级选项 tab: the quick modes, fuzzy pinyin, the pinyin autocorrection of full and double pinyin, and how the candidate order follows what the user picks.
func Advanced(cx *core.Scope) core.Node {
	p := newPage(cx)
	groups := localModeGroups(cx, p)
	if p.caps.Bool("fuzzy_pinyin", false) {
		groups = append(groups, fuzzyGroup(cx, p))
	}
	groups = append(groups, autocorrectGroup(cx, p), frequencyGroup(cx, p))
	return tab(TabAdvanced, groups...)
}

// localModeGroups are the quick modes. Desktops, which have the Shift+letter master switch, show it alone and keep the per-mode switches under 更多选项 of their own group; touch hosts list the modes directly. Temporary Japanese is followed by its dictionary's download while it needs one.
func localModeGroups(cx *core.Scope, p *page) []core.Node {
	shiftSwitch := p.caps.Bool("shift_letter_entry_switch", false)
	triggers := p.caps.Bool("plugin_triggers", false)
	mentions := triggers && p.client != nil && p.client.Has("plugins")
	modes := localModes(cx, p, triggers, mentions, p.caps.Bool("quick_phrase_candidates", false), translationServiceChosen(p))
	lm := p.objectGetter("local_modes", DefaultLocalModes)
	var k *packs
	if p.temporaryJapanese() {
		k = newPacks(cx, p)
	}
	var rows []core.Node
	for _, m := range modes {
		mode := m
		rows = append(rows, switchrow.Row{Title: mode.title, Help: []string{mode.help}, TestID: "mode-" + strings.ReplaceAll(mode.key, "_", "-"),
			Checked: func() bool {
				c, _ := LocalModeState(lm(), mode.key, shiftSwitch)
				return c
			},
			Disabled: func() bool {
				_, d := LocalModeState(lm(), mode.key, shiftSwitch)
				return p.busy() || d
			},
			OnChange: func(on bool) {
				p.patch("local_modes", DefaultLocalModes, func(m map[string]any) { m[mode.key] = on })
			}})
		if mode.key == "temporary_japanese" && k != nil {
			rows = append(rows, core.Show{
				When: func() bool {
					return boolOf(lm(), "temporary_japanese", true) && p.stringAt("scheme", "")() != "japanese"
				},
				Then: func(cx *core.Scope) core.Node {
					return k.row(cx, PackJapanese, locales.PackJapanese(cx), []string{locales.PackJapaneseHelp(cx)}, false)
				}})
		}
	}
	if !shiftSwitch {
		return []core.Node{row.Group{Title: locales.LocalModesGroup(cx), Rows: rows, TestID: "local-modes-group"}}
	}
	return []core.Node{
		row.Group{Title: locales.LocalModesGroup(cx), TestID: "local-modes-group", Rows: []core.Node{
			switchrow.Row{Title: locales.ShiftLetterEntry(cx), Help: []string{locales.ShiftLetterEntryHelp(cx)}, TestID: "shift-letter-entry",
				Checked: func() bool { return boolOf(lm(), "shift_letter_entry", true) }, Disabled: p.busy,
				OnChange: func(on bool) {
					p.patch("local_modes", DefaultLocalModes, func(m map[string]any) { m["shift_letter_entry"] = on })
				}},
		}},
		row.Group{Title: locales.EachModeGroup(cx), TestID: "each-mode-group", Rows: []core.Node{more(cx, "each-mode-more", rows...)}},
	}
}

// FuzzyRuleGroups are the fuzzy pinyin rules by group, as fuzzy-pinyin-preferences.ts lists them.
var FuzzyRuleGroups = []struct {
	Title string
	Rules []string
}{
	{"fuzzyGroupRetroflex", []string{"z-zh", "c-ch", "s-sh"}},
	{"fuzzyGroupInitials", []string{"n-l", "f-h", "r-l"}},
	{"fuzzyGroupNasals", []string{"an-ang", "en-eng", "in-ing"}},
	{"fuzzyGroupFinals", []string{"ian-iang", "uan-uang"}},
}

// fuzzyRuleIDs are every rule, in list order.
func fuzzyRuleIDs() []any {
	var out []any
	for _, g := range FuzzyRuleGroups {
		for _, r := range g.Rules {
			out = append(out, r)
		}
	}
	return out
}

// FuzzyEnabledChange turns fuzzy pinyin on or off; the first time it goes on, every rule is chosen and the document remembers that it was seeded, so turning it off and on again keeps the user's choice.
func FuzzyEnabledChange(m map[string]any, on bool) {
	if on && !boolOf(m, "seeded", false) {
		m["rules"] = fuzzyRuleIDs()
		m["seeded"] = true
	}
	m["enabled"] = on
}

// FuzzyRuleChange chooses or drops one rule, keeping the rules sorted.
func FuzzyRuleChange(m map[string]any, rule string, on bool) {
	set := map[string]bool{}
	for _, r := range stringsOf(m["rules"]) {
		set[r] = true
	}
	if on {
		set[rule] = true
	} else {
		delete(set, rule)
	}
	rules := sortedKeys(set)
	m["rules"] = anyStrings(rules)
}

// fuzzyGroup is fuzzy pinyin: its switch and, while on, the rules by group and the reset, which asks first since it clears every rule. Turning it off keeps the rules.
func fuzzyGroup(cx *core.Scope, p *page) core.Node {
	def := map[string]any{"enabled": false, "rules": []any{}}
	fz := p.objectGetter("fuzzy_pinyin", def)
	enabled := func() bool { return boolOf(fz(), "enabled", false) }
	rows := []core.Node{switchrow.Row{Title: locales.FuzzyEnable(cx), Help: []string{locales.FuzzyEnableHelp(cx)}, TestID: "fuzzy",
		Checked: enabled, Disabled: p.busy,
		OnChange: func(on bool) { p.patch("fuzzy_pinyin", def, func(m map[string]any) { FuzzyEnabledChange(m, on) }) }}}
	rows = append(rows, core.Show{When: enabled, Then: func(cx *core.Scope) core.Node {
		var nodes []core.Node
		for _, g := range FuzzyRuleGroups {
			var checks []core.Node
			for _, r := range g.Rules {
				rule := r
				checks = append(checks, ui.Checkbox{Text: strings.ReplaceAll(rule, "-", " ↔ "), Label: locales.FuzzyRule(cx, rule),
					TestID: "fuzzy-" + rule, Disabled: p.busy,
					Checked: func() bool {
						for _, x := range stringsOf(fz()["rules"]) {
							if x == rule {
								return true
							}
						}
						return false
					},
					OnChange: func(on bool) {
						p.patch("fuzzy_pinyin", def, func(m map[string]any) { FuzzyRuleChange(m, rule, on) })
					}})
			}
			nodes = append(nodes, row.Row{Title: fuzzyGroupTitle(cx, g.Title), Stacked: true, TestID: "fuzzy-group-" + g.Title,
				Control: core.View{Style: core.Style{Direction: core.Row, Gap: 16, Wrap: core.Wrap}, Children: checks}})
		}
		nodes = append(nodes, row.Row{Title: locales.FuzzyReset(cx), Help: []string{locales.FuzzyResetHelp(cx)}, TestID: "fuzzy-reset",
			Control: ui.Button{Text: locales.Reset(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "fuzzy-reset-button",
				Label: locales.FuzzyReset(cx), Disabled: p.busy,
				OnPress: func() {
					cx.ShowAlert(core.AlertConfig{Title: locales.FuzzyResetTitle(cx), Message: locales.FuzzyResetMessage(cx), Cancelable: true,
						Actions: []core.AlertAction{
							{Label: locales.Cancel(cx), Role: core.AlertCancel},
							{Label: locales.FuzzyResetConfirm(cx), Role: core.AlertDestructive},
						}}, func(i int) {
						if i != 1 {
							return
						}
						p.patch("fuzzy_pinyin", def, func(m map[string]any) {
							seeded := boolOf(m, "seeded", false)
							for k := range m {
								delete(m, k)
							}
							m["enabled"], m["rules"], m["seeded"] = false, []any{}, seeded
						})
					})
				}}})
		return core.View{Children: nodes}
	}})
	return row.Group{Title: locales.FuzzyGroup(cx), Rows: rows, TestID: "fuzzy-group"}
}

func fuzzyGroupTitle(cx *core.Scope, key string) string {
	switch key {
	case "fuzzyGroupRetroflex":
		return locales.FuzzyGroupRetroflex(cx)
	case "fuzzyGroupInitials":
		return locales.FuzzyGroupInitials(cx)
	case "fuzzyGroupNasals":
		return locales.FuzzyGroupNasals(cx)
	}
	return locales.FuzzyGroupFinals(cx)
}

// autocorrectGroup is the neighbouring-key and transposition correction of full and double pinyin on desktops (touch hosts keep their own). Both schemes read the switches under quanpin, so the group follows the scheme, worded for it, and is hidden for the others.
func autocorrectGroup(cx *core.Scope, p *page) core.Node {
	if p.mobile {
		return nil
	}
	scheme := core.NewMemo(cx, p.stringAt("scheme", "quanpin")).Get
	return core.Dynamic(func(cx *core.Scope) core.Node {
		s := scheme()
		if s != "quanpin" && s != "shuangpin" {
			return nil
		}
		sp := s == "shuangpin"
		pick := func(full, double string) string {
			if sp {
				return double
			}
			return full
		}
		set := func(key string) func(bool) {
			return func(on bool) { p.patch("quanpin", nil, func(m map[string]any) { m[key] = on }) }
		}
		return row.Group{Title: pick(locales.AutocorrectQuanpin(cx), locales.AutocorrectShuangpin(cx)), TestID: "autocorrect-group", Rows: []core.Node{
			switchrow.Row{Title: pick(locales.NeighborQuanpin(cx), locales.NeighborShuangpin(cx)),
				Help: []string{pick(locales.NeighborQuanpinHelp(cx), locales.NeighborShuangpinHelp(cx))}, TestID: "autocorrect-neighbor",
				Checked: p.boolAt("quanpin.autocorrect_neighbor", true), OnChange: set("autocorrect_neighbor"), Disabled: p.busy},
			switchrow.Row{Title: pick(locales.TranspositionQuanpin(cx), locales.TranspositionShuangpin(cx)),
				Help: []string{pick(locales.TranspositionQuanpinHelp(cx), locales.TranspositionShuangpinHelp(cx))}, TestID: "autocorrect-transposition",
				Checked: p.boolAt("quanpin.autocorrect_transposition", true), OnChange: set("autocorrect_transposition"), Disabled: p.busy},
		}}
	})
}

// DefaultFrequency is client-core's frequency default.
var DefaultFrequency = map[string]any{"mode": "promote", "trigger_count": num(1), "linear_step": num(1)}

// FrequencyValues are the choices of a count: 1 to 6, and a larger saved value so it stays selectable.
func FrequencyValues(current int) []int {
	values := []int{1, 2, 3, 4, 5, 6}
	if current > 6 {
		values = append(values, current)
	}
	sort.Ints(values)
	return values
}

// frequencyGroup is how candidates move with use. Without learning the engine reorders nothing, so the group is hidden (its values stay); the trigger count shows while frequency is not off, the step only for linear frequency, which alone reads it.
func frequencyGroup(cx *core.Scope, p *page) core.Node {
	learning := p.boolAt("learning", true)
	freq := p.objectGetter("frequency", DefaultFrequency)
	mode := func() string { return stringOf(freq(), "mode", "promote") }
	count := func(cx *core.Scope, key string, title string) core.Node {
		// The saved count, notifying only when it changes, so the select is built again only for a new value.
		value := core.NewMemo(cx, func() int { return intOf(freq()[key], 1) }).Get
		return core.Dynamic(func(cx *core.Scope) core.Node {
			current := value()
			return selectrow.Row[string]{Title: title, TestID: "frequency-" + strings.ReplaceAll(key, "_", "-"),
				Options: numberOptions(FrequencyValues(current)...), Value: func() string { return strconv.Itoa(value()) },
				OnChange: func(v string) {
					n, _ := strconv.Atoi(v)
					p.patch("frequency", DefaultFrequency, func(m map[string]any) { m[key] = num(n) })
				}, Disabled: p.busy}
		})
	}
	return core.Show{When: learning, Then: func(cx *core.Scope) core.Node {
		return row.Group{Title: locales.FrequencyGroup(cx), TestID: "frequency-group", Rows: []core.Node{
			selectrow.Row[string]{Title: locales.FrequencyMode(cx), TestID: "frequency-mode",
				Options: options("disabled", locales.Off(cx), "pin", locales.FrequencyPin(cx), "halve", locales.FrequencyHalve(cx),
					"linear", locales.FrequencyLinear(cx), "promote", locales.FrequencyPromote(cx)),
				Value: mode, OnChange: func(v string) {
					p.patch("frequency", DefaultFrequency, func(m map[string]any) { m["mode"] = v })
				}, Disabled: p.busy},
			core.Show{When: func() bool { return mode() != "disabled" }, Then: func(cx *core.Scope) core.Node {
				return count(cx, "trigger_count", locales.FrequencyTrigger(cx))
			}},
			core.Show{When: func() bool { return mode() == "linear" }, Then: func(cx *core.Scope) core.Node {
				return count(cx, "linear_step", locales.FrequencyStep(cx))
			}},
		}}
	}}
}

// prefsString follows the string at path, "" when absent.
func prefsString(st interface{ Get(string) any }, path string) func() string {
	return func() string {
		s, _ := st.Get(path).(string)
		return s
	}
}
