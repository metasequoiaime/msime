package expression

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/expression/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// The macOS methods of msime-settings-host's macos_translation module.
const (
	MethodOnDeviceLanguages = "macos.on_device_translation_languages"
	MethodOpenLanguages     = "macos.open_translation_language_settings"
)

// The reading packs Linux downloads, whose hosts mark only English readings themselves.
const (
	PackPronunciations       = "pronunciations"
	PackTargetPronunciations = "target-pronunciations"
)

// glossTab is 候选释义: the 多语言与释义 group (the offline English glosses and English suggestions) and the 候选词翻译 group, which the offline English glosses and the candidate translations share the target language of.
func (p *page) glossTab(cx *core.Scope) core.Node {
	language := []core.Node{
		switchrow.Row{Title: locales.EnglishGloss(cx), Help: []string{locales.EnglishGlossHelp(cx)}, TestID: "english-gloss",
			Checked: p.boolAt("candidate_english_gloss", false), OnChange: p.set("candidate_english_gloss"), Disabled: p.busy},
	}
	if p.caps.Bool("english_suggestions", false) && !p.ios() {
		language = append(language, switchrow.Row{Title: locales.EnglishSuggestions(cx), Help: []string{locales.EnglishSuggestionsHelp(cx)},
			TestID: "english-suggestions", Checked: p.boolAt("english_suggestions", true), OnChange: p.set("english_suggestions"), Disabled: p.busy})
	}
	return tab(TabGloss,
		row.Group{Title: locales.LanguageGroup(cx), Rows: language, TestID: "language-group"},
		p.translationGroup(cx))
}

// languageOptions are the target choices: the phones leave Russian out but keep a saved Russian choice, marked as saved.
func (p *page) languageOptions(cx *core.Scope, saved string, none bool) []ui.Option[string] {
	list := Languages
	if p.mobile {
		list = MobileLanguages
	}
	var out []ui.Option[string]
	if none {
		out = append(out, ui.Option[string]{Value: "", Label: locales.SecondaryNone(cx)})
	}
	listed := false
	for _, code := range list {
		out = append(out, ui.Option[string]{Value: code, Label: languageName(cx, code)})
		listed = listed || code == saved
	}
	if !listed && saved != "" {
		out = append(out, ui.Option[string]{Value: saved, Label: locales.SavedLanguage(cx, languageName(cx, saved))})
	}
	return out
}

// translationGroup is 候选词翻译 (CandidateTranslationOptionsSection and its settings section): the switch, its scope, the target language, the macOS gloss display rows, the readings with Linux's reading downloads, Android's account switch, the second language under 更多选项, the macOS note about undownloaded system translation languages, and on iOS the service choice.
func (p *page) translationGroup(cx *core.Scope) core.Node {
	tr := p.tr
	enabled := func() bool { return tr().Candidates }
	rows := []core.Node{
		switchrow.Row{Title: locales.CandidateTranslation(cx), Help: []string{locales.CandidateTranslationHelp(cx)}, TestID: "candidate-translation",
			Checked: enabled, OnChange: p.set("candidate_translations"), Disabled: p.busy},
		// The scope rules the candidate translations only; the offline English glosses stay on every candidate.
		selectrow.Row[string]{Title: locales.Scope(cx), Help: []string{locales.ScopeHelp(cx)}, TestID: "translation-scope",
			Options:  []ui.Option[string]{{Value: "highlighted", Label: locales.ScopeHighlighted(cx)}, {Value: "all", Label: locales.ScopeAll(cx)}},
			Value:    func() string { return ScopeOf(p.st.Get("candidate_translation_scope")) },
			OnChange: func(v string) { p.st.Set("candidate_translation_scope", v) },
			Disabled: func() bool { return p.busy() || !enabled() }},
		core.Dynamic(func(cx *core.Scope) core.Node {
			saved := core.Untracked(cx, func() string { return tr().Target })
			return selectrow.Row[string]{Title: locales.Target(cx), TestID: "translation-target", Options: p.languageOptions(cx, saved, false),
				Value: func() string { return tr().Target }, OnChange: func(v string) { p.st.Set("translation_target_language", v) },
				Disabled: func() bool { return p.busy() || !p.glossLanguages() }}
		}),
	}
	if p.macos() {
		// Organizing glosses only applies while some gloss source is on; the values stay meanwhile.
		rows = append(rows, core.Show{When: p.glossLanguages, Then: func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{
				switchrow.Row{Title: locales.ShowPos(cx), Help: []string{locales.ShowPosHelp(cx)}, TestID: "show-pos",
					Checked: p.boolAt("candidate_translation_show_pos", true), OnChange: p.set("candidate_translation_show_pos"), Disabled: p.busy},
				switchrow.Row{Title: locales.SingleSense(cx), Help: []string{locales.SingleSenseHelp(cx)}, TestID: "single-sense",
					Checked: p.boolAt("candidate_translation_single_sense", false), OnChange: p.set("candidate_translation_single_sense"), Disabled: p.busy},
			}}
		}})
	}
	if p.desktop() {
		rows = append(rows, p.pronunciationRows(cx))
	}
	if p.android() {
		rows = append(rows, switchrow.Row{Title: locales.Account(cx), Help: []string{locales.AccountHelp(cx)}, TestID: "translation-account",
			Checked: func() bool { return tr().Account },
			OnChange: func(on bool) {
				if on {
					p.setService(ServiceAccount)
					return
				}
				p.st.SetMany(map[string]any{"translation_account": false, "translation_ai": false})
			},
			Disabled: func() bool { return p.busy() || !enabled() }})
	}
	if !p.mobile && (p.macos() || p.windows()) {
		rows = append(rows, more(cx, "translation-more", false, core.Dynamic(func(cx *core.Scope) core.Node {
			saved := core.Untracked(cx, func() string { return tr().Secondary })
			return selectrow.Row[string]{Title: locales.Secondary(cx), Help: []string{locales.SecondaryHelp(cx)}, TestID: "translation-secondary",
				Options: p.languageOptions(cx, saved, true), Value: func() string { return tr().Secondary },
				OnChange: func(v string) {
					if v == "" {
						p.st.Set("translation_secondary_language", nil)
						return
					}
					p.st.Set("translation_secondary_language", v)
				},
				Disabled: func() bool { return p.busy() || !p.glossLanguages() }}
		})))
	}
	if p.macos() {
		rows = append(rows, p.onDeviceNotice(cx))
	}
	if p.ios() {
		rows = append(rows, p.serviceRow(cx))
	}
	return row.Group{Title: locales.TranslationGroup(cx), Rows: rows, TestID: "translation-group"}
}

// pronunciationRows are 显示读音 on the hosts that draw readings after the glosses (macOS, Windows, Linux) while a gloss source is on, and on Linux the reading downloads while it is on: English readings always, the other languages' only for a target with a reading table.
func (p *page) pronunciationRows(cx *core.Scope) core.Node {
	help := locales.PronunciationHelpRomaji(cx)
	if p.linuxHost() {
		help = locales.PronunciationHelpDownload(cx)
	}
	on := p.boolAt("candidate_pronunciation", false)
	return core.Show{When: p.glossLanguages, Then: func(cx *core.Scope) core.Node {
		nodes := []core.Node{switchrow.Row{Title: locales.Pronunciation(cx), Help: []string{help}, TestID: "pronunciation",
			Checked: on, OnChange: p.set("candidate_pronunciation"), Disabled: p.busy}}
		if p.linuxHost() && p.packs != nil {
			nodes = append(nodes,
				core.Show{When: on, Then: func(cx *core.Scope) core.Node {
					return p.packs.row(cx, PackPronunciations, locales.PackPronunciations(cx), []string{locales.PackPronunciationsNote(cx)}, false)
				}},
				core.Show{When: func() bool { return on() && ReadingLanguages[p.tr().Target] }, Then: func(cx *core.Scope) core.Node {
					return p.packs.row(cx, PackTargetPronunciations, locales.PackTargetPronunciations(cx), []string{locales.PackTargetPronunciationsNote(cx)}, false)
				}})
		}
		return core.View{Children: nodes}
	}}
}

// onDeviceNotice tells, on macOS, which of the target languages the system has not downloaded for its on-device translation of whole phrases, while that translation is in use, with the button to System Settings.
func (p *page) onDeviceNotice(cx *core.Scope) core.Node {
	if p.client == nil || !p.client.Has(MethodOnDeviceLanguages) {
		return core.View{}
	}
	downloadable := core.NewSignalFunc[[]string](cx, nil, nil)
	var codes []string
	client := p.client
	rust.Do(cx, func(ctx context.Context) error {
		return client.Call(ctx, MethodOnDeviceLanguages, nil, &codes)
	}, func(err error) {
		if err == nil {
			downloadable.Set(codes)
		}
	})
	missing := func() []string {
		t := p.tr()
		service := p.service()
		inUse := !t.LocalEnabled && t.Candidates && (service == ServiceNone || (service == ServiceTencent && !t.TencentConfigured()))
		if !inUse {
			return nil
		}
		var out []string
		for _, code := range Languages {
			if (code == t.Target || code == t.Secondary) && contains(downloadable.Get(), code) {
				out = append(out, languageName(cx, code))
			}
		}
		return out
	}
	failed := core.NewSignal(cx, "")
	return core.Show{When: func() bool { return len(missing()) > 0 }, Then: func(cx *core.Scope) core.Node {
		var control core.Node
		if client.Has(MethodOpenLanguages) {
			control = ui.Button{Text: locales.OnDeviceOpen(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "on-device-open",
				OnPress: func() {
					failed.Set("")
					rust.Do(cx, func(ctx context.Context) error { return client.Call(ctx, MethodOpenLanguages, nil, nil) }, func(err error) {
						if err != nil {
							failed.Set(locales.OnDeviceOpenFailed(cx))
						}
					})
				}}
		}
		// The languages named follow the targets while the notice shows.
		languages := core.NewMemo(cx, func() string { return strings.Join(missing(), locales.LanguageSeparator(cx)) })
		return core.Dynamic(func(cx *core.Scope) core.Node {
			return row.Row{Title: locales.OnDeviceMissing(cx, languages.Get()), Help: []string{locales.OnDeviceHelp(cx)},
				Problem: failed.Get, Control: control, TestID: "on-device-notice"}
		})
	}}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// aiNotice is the phones' 高情商回复 entry into the AI 辅助 page, where the keyboard's AI is configured.
func (p *page) aiNotice(cx *core.Scope) core.Node {
	return row.Group{Title: locales.AiNoticeGroup(cx), TestID: "ai-notice", Rows: []core.Node{
		row.Row{Title: locales.AiNotice(cx), Help: []string{locales.AiNoticeHelp(cx)}, TestID: "ai-notice-row",
			Control: ui.Button{Text: locales.AiNoticeOpen(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "ai-notice-open",
				OnPress: func() { shell.Navigate(cx, AIRoute) }}},
	}}
}
