package habits

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/input/habits/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ChineseOutputForm is the 中文输出 choice for the stored traditional_chinese_output and traditional_chinese_variant: a host that cannot convert by variant shows any traditional choice as standard traditional and keeps the stored variant (chinese-output-preferences.ts).
func ChineseOutputForm(traditional bool, variant string, variants bool) string {
	switch {
	case !traditional:
		return "simplified"
	case !variants || variant == "":
		return "s2t"
	}
	return variant
}

// ChineseOutputPatch is what choosing form writes: only the members that change, so choosing simplified keeps the variant for the next time traditional is chosen, and a host without variants never touches it.
func ChineseOutputPatch(form, variant string, variants bool) map[string]any {
	if form == "simplified" {
		return map[string]any{"traditional_chinese_output": false}
	}
	if variant == "" {
		variant = "s2t"
	}
	if !variants || form == variant {
		return map[string]any{"traditional_chinese_output": true}
	}
	return map[string]any{"traditional_chinese_variant": form, "traditional_chinese_output": true}
}

// Output is the 输出设置 tab: the Chinese output form, spacing between Chinese and English, macOS's cross-commit spacing with its excluded applications, and full-width input where the host offers it.
func Output(cx *core.Scope) core.Node {
	p := newPage(cx)
	rows := []core.Node{chineseOutputRow(cx, p),
		switchrow.Row{Title: locales.Spacing(cx), Help: []string{locales.SpacingHelp(cx)}, TestID: "spacing",
			Checked: p.boolAt("chinese_english_spacing", false), OnChange: p.set("chinese_english_spacing"), Disabled: p.busy},
	}
	if p.macos() {
		rows = append(rows, crossCommitRows(cx, p)...)
	}
	if p.caps.Bool("character_width", true) {
		rows = append(rows, switchrow.Row{Title: locales.FullWidth(cx), Help: []string{locales.FullWidthHelp(cx)}, TestID: "full-width",
			Checked:  func() bool { return p.stringAt("character_width", "halfwidth")() == "fullwidth" },
			OnChange: func(on bool) { p.st.Set("character_width", map[bool]string{true: "fullwidth", false: "halfwidth"}[on]) },
			Disabled: p.busy})
	}
	return tab(TabOutput, row.Group{Title: locales.OutputGroup(cx), Rows: rows, TestID: "output-group"})
}

// chineseOutputRow is simplified or traditional, with Taiwan's standard forms and Taiwan's wording where the host converts by OpenCC variant. Cantonese and Zhuyin always output traditional and stroke outputs the characters chosen, which the row says while one of them is the scheme.
func chineseOutputRow(cx *core.Scope, p *page) core.Node {
	variants := p.caps.Bool("traditional_chinese_variants", false)
	traditional := p.boolAt("traditional_chinese_output", false)
	variant := p.stringAt("traditional_chinese_variant", "s2t")
	form := func() string { return ChineseOutputForm(traditional(), variant(), variants) }
	opts := []ui.Option[string]{{Value: "simplified", Label: locales.OutputSimplified(cx)}, {Value: "s2t", Label: locales.OutputTraditional(cx)}}
	if variants {
		opts = append(opts, ui.Option[string]{Value: "s2tw", Label: locales.OutputTaiwan(cx)}, ui.Option[string]{Value: "s2twp", Label: locales.OutputTaiwanWords(cx)})
	}
	help := []string{locales.OutputSimplifiedHelp(cx), locales.OutputTraditionalHelp(cx)}
	if variants {
		help = append(help, locales.OutputTaiwanHelp(cx), locales.OutputTaiwanWordsHelp(cx))
	}
	return selectrow.Row[string]{Title: locales.ChineseOutput(cx), Help: help, TestID: "chinese-output", Options: opts, Value: form,
		Status: func() string {
			switch p.stringAt("scheme", "")() {
			case "cantonese", "zhuyin":
				return locales.OutputNativeTraditional(cx)
			case "stroke":
				return locales.OutputStroke(cx)
			}
			return ""
		},
		OnChange: func(next string) {
			patch := ChineseOutputPatch(next, core.Untracked(cx, variant), variants)
			// The variant goes before the switch, so the file never holds traditional output with a variant the user did not choose.
			if v, ok := patch["traditional_chinese_variant"]; ok {
				p.st.Set("traditional_chinese_variant", v)
			}
			p.st.Set("traditional_chinese_output", patch["traditional_chinese_output"])
		},
		Disabled: p.busy}
}

// crossCommitRows are macOS's spacing across separate commits and, while it is on, the applications that keep their text as typed.
func crossCommitRows(cx *core.Scope, p *page) []core.Node {
	on := p.boolAt("cross_commit_spacing", false)
	return []core.Node{
		switchrow.Row{Title: locales.CrossCommit(cx), Help: []string{locales.CrossCommitHelp(cx)}, TestID: "cross-commit",
			Checked: on, OnChange: p.set("cross_commit_spacing"), Disabled: p.busy},
		core.Show{When: on, Then: func(cx *core.Scope) core.Node {
			l := stringList(cx, p, "cross_commit_spacing_excluded_apps", "cross-commit-apps")
			l.listName = func() string { return locales.CrossCommitListName(cx) }
			l.pickLabel = locales.ChooseApplication(cx)
			l.addTitle = locales.CrossCommitAdd(cx)
			l.removeLabel = func(name string) string { return locales.CrossCommitRemove(cx, name) }
			return core.View{TestID: "cross-commit-apps", Children: append([]core.Node{
				row.Row{Title: locales.CrossCommitExcluded(cx), Help: []string{locales.CrossCommitExcludedHelp(cx)}, TestID: "cross-commit-excluded"},
			}, l.nodes(cx)...)}
		}},
	}
}
