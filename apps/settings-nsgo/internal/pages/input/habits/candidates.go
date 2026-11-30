package habits

import (
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/habits/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// DefaultCloudProvider is what the provider rows show before the document has one (cloud-candidates-section.tsx); Rust validates what is saved.
var DefaultCloudProvider = map[string]any{
	"source": "google", "endpoint": "", "method": "GET", "headers_json": "{}",
	"body_template": `{"query":"{query}"}`, "response_format": "candidates", "response_path": "data.0",
	"timeout_ms": num(2000), "cache_enabled": true,
}

// mixedInputDefaults is the mixed input a document without one reads as: emoji mixing is on by default on Windows and macOS, as client-core's source_mixed_emoji_default.
func mixedInputDefaults(platform string) map[string]any {
	emoji := platform == hostenv.PlatformMacOS || platform == hostenv.PlatformWindows
	return map[string]any{"english": true, "minimum_prefix": num(5), "emoji": emoji, "kaomoji": false}
}

// Candidates is the 候选与联想 tab: where candidates come from (cloud, mixed English and emoji, the sentence models) and learning, with the rarely changed rows under 更多选项.
func Candidates(cx *core.Scope) core.Node {
	p := newPage(cx)
	k := newPacks(cx, p)
	rows := cloudRows(cx, p)
	rows = append(rows, mixedInputRows(cx, p)...)
	rows = append(rows, sentenceRows(cx, p, k)...)
	rows = append(rows,
		switchrow.Row{Title: locales.Learning(cx), Help: []string{locales.LearningHelp(cx)}, TestID: "learning",
			Checked: p.boolAt("learning", true), OnChange: p.set("learning"), Disabled: p.busy},
		switchrow.Row{Title: locales.EnterLearns(cx), Help: []string{locales.EnterLearnsHelp(cx)}, TestID: "enter-learns",
			Checked: p.boolAt("enter_learns_english_word", true), OnChange: p.set("enter_learns_english_word"), Disabled: p.busy},
	)
	// Touch hosts keep the switch on the expression page beside the prediction bar's keys.
	if !p.mobile && p.caps.Bool("next_word_prediction", false) {
		rows = append(rows, switchrow.Row{Title: locales.NextWord(cx), Help: []string{locales.NextWordHelp(cx)}, TestID: "next-word",
			Checked: p.boolAt("next_word_prediction", false), OnChange: p.set("next_word_prediction"), Disabled: p.busy})
	}
	rows = append(rows, more(cx, "candidates-more", candidatesMoreRows(cx, p)...))
	return tab(TabCandidates, row.Group{Title: locales.CandidatesGroup(cx), Rows: rows, TestID: "candidates-group"})
}

// cloudRows are the cloud candidates switch and the service it asks: Google input-tools or a custom HTTP endpoint, edited as a draft and saved together, as only a complete service is worth validating.
func cloudRows(cx *core.Scope, p *page) []core.Node {
	// The saved service, notifying only when it changes: other preferences changing must not reset the draft.
	saved := core.NewMemoFunc(cx, p.objectGetter("cloud_candidate_provider", DefaultCloudProvider), sameObject).Get
	draft := core.NewSignalFunc(cx, core.Untracked(cx, saved), nil)
	field := func(key string) func() string {
		return func() string { return stringOf(draft.Get(), key, stringOf(DefaultCloudProvider, key, "")) }
	}
	change := func(key string, v any) {
		next := objectOf(draft.GetUntracked(), nil)
		next[key] = v
		draft.Set(next)
	}
	recipient := func() string {
		s := saved()
		if stringOf(s, "source", "google") != "custom" {
			return locales.CloudRecipientGoogle(cx)
		}
		u, err := url.Parse(strings.ReplaceAll(stringOf(s, "endpoint", ""), "{query}", "query"))
		if err != nil || u.Hostname() == "" || u.Scheme == "" {
			return locales.CloudRecipientCustom(cx)
		}
		return u.Hostname()
	}
	custom := func() bool { return field("source")() == "custom" }
	text := func(key, title, placeholder string, help []string, max int, multiline bool) core.Node {
		return row.Row{Title: title, Help: help, Stacked: true, TestID: "cloud-" + strings.ReplaceAll(key, "_", "-"),
			Control: ui.Input{Value: field(key), Placeholder: placeholder, Label: title, MaxLength: max, Multiline: multiline,
				NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, Disabled: p.busy,
				TestID: "cloud-" + strings.ReplaceAll(key, "_", "-") + "-input", Style: core.Style{FlexGrow: 1},
				OnChange: func(s string) { change(key, s) }}}
	}
	timeoutProblem := core.NewSignal(cx, "")
	timeout := core.NewSignal(cx, "")
	// A saved change, here or elsewhere, replaces the draft, as the React section resets it from its props.
	cx.Effect(func() {
		s := saved()
		draft.Set(s)
		timeout.Set(strconv.Itoa(intOf(s["timeout_ms"], 2000)))
		timeoutProblem.Set("")
	})
	rows := []core.Node{
		switchrow.Row{Title: locales.Cloud(cx), Help: []string{locales.CloudHelp(cx)}, TestID: "cloud",
			Status:  func() string { return locales.CloudRecipient(cx, recipient()) },
			Checked: p.boolAt("cloud_candidates", true), OnChange: p.set("cloud_candidates"), Disabled: p.busy},
		selectrow.Row[string]{Title: locales.CloudSource(cx), TestID: "cloud-source",
			Options: options("google", "Google input-tools", "custom", locales.CloudSourceCustom(cx)),
			Value:   field("source"), OnChange: func(v string) { change("source", v) }, Disabled: p.busy},
		core.Show{When: custom, Then: func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{
				text("endpoint", locales.CloudEndpoint(cx), "https://example.com/candidates?q={query}", []string{locales.CloudEndpointHelp(cx)}, 2048, false),
				selectrow.Row[string]{Title: locales.CloudMethod(cx), TestID: "cloud-method",
					Options: options("GET", "GET", "POST", "POST"),
					Value:   field("method"), OnChange: func(v string) { change("method", v) }, Disabled: p.busy},
				text("headers_json", locales.CloudHeaders(cx), "", []string{locales.CloudHeadersHelp(cx)}, 4096, true),
				core.Show{When: func() bool { return field("method")() == "POST" }, Then: func(cx *core.Scope) core.Node {
					return text("body_template", locales.CloudBody(cx), "", []string{locales.CloudBodyHelp(cx)}, 4096, true)
				}},
				selectrow.Row[string]{Title: locales.CloudFormat(cx), TestID: "cloud-format",
					Options: options("candidates", locales.CloudFormatCandidates(cx), "google", "Google input-tools", "json_path", locales.CloudFormatPath(cx)),
					Value:   field("response_format"), OnChange: func(v string) { change("response_format", v) }, Disabled: p.busy},
				core.Show{When: func() bool { return field("response_format")() == "json_path" }, Then: func(cx *core.Scope) core.Node {
					return text("response_path", locales.CloudPath(cx), "data.0", []string{locales.CloudPathHelp(cx)}, 128, false)
				}},
			}}
		}},
		row.Row{Title: locales.CloudTimeout(cx), TestID: "cloud-timeout", Problem: timeoutProblem.Get,
			Control: ui.Input{Value: timeout.Get, Label: locales.CloudTimeout(cx), KeyboardType: core.KeyboardNumber, Disabled: p.busy,
				TestID: "cloud-timeout-input", MaxLength: 5, Style: core.Style{Width: core.Pt(96)},
				OnChange: func(s string) {
					timeout.Set(s)
					n, err := strconv.Atoi(strings.TrimSpace(s))
					if err != nil || n < 100 || n > 10000 {
						timeoutProblem.Set(locales.CloudTimeoutRange(cx))
						return
					}
					timeoutProblem.Set("")
					change("timeout_ms", num(n))
				}}},
		switchrow.Row{Title: locales.CloudCache(cx), Help: []string{locales.CloudCacheHelp(cx)}, TestID: "cloud-cache",
			Checked:  func() bool { return boolOf(draft.Get(), "cache_enabled", true) },
			OnChange: func(v bool) { change("cache_enabled", v) }, Disabled: p.busy},
		row.Row{Title: locales.CloudSave(cx), TestID: "cloud-save",
			Control: ui.Button{Text: locales.Save(cx), Variant: ui.ButtonSecondary, TestID: "cloud-save-button",
				Disabled: func() bool { return p.busy() || timeoutProblem.Get() != "" },
				OnPress:  func() { p.st.Set("cloud_candidate_provider", objectOf(draft.GetUntracked(), DefaultCloudProvider)) }}},
	}
	return rows
}

// mixedInputRows are the mixed input switches that stay in view: the master switch, English with its first-page count and trigger length, and emoji. The rest are in candidatesMoreRows.
func mixedInputRows(cx *core.Scope, p *page) []core.Node {
	def := mixedInputDefaults(p.platform)
	mixed := p.objectGetter("mixed_input", def)
	setMixed := func(key string, v any) {
		p.patch("mixed_input", def, func(m map[string]any) { m[key] = v })
	}
	enabled := func() bool { return boolOf(mixed(), "enabled", true) }
	englishOff := func() bool { return p.busy() || !enabled() || !boolOf(mixed(), "english", true) }
	rows := []core.Node{
		switchrow.Row{Title: locales.MixedEnabled(cx), Help: []string{locales.MixedEnabledHelp(cx)}, TestID: "mixed-enabled",
			Checked: enabled, OnChange: func(v bool) { setMixed("enabled", v) }, Disabled: p.busy},
		switchrow.Row{Title: locales.MixedEnglish(cx), Help: []string{locales.MixedEnglishHelp(cx)}, TestID: "mixed-english",
			Checked:  func() bool { return boolOf(mixed(), "english", true) },
			OnChange: func(v bool) { setMixed("english", v) }, Disabled: func() bool { return p.busy() || !enabled() }},
		selectrow.Row[string]{Title: locales.MixedFirstPage(cx), Help: []string{locales.MixedFirstPageHelp(cx)}, TestID: "mixed-first-page",
			Options: numberOptions(1, 2, 3),
			Value:   func() string { return strconv.Itoa(intOf(mixed()["first_page_count"], 1)) },
			OnChange: func(v string) {
				n, _ := strconv.Atoi(v)
				setMixed("first_page_count", num(n))
			}, Disabled: englishOff},
	}
	// Hosts that fix the trigger length (the three desktops, at 5) do not offer it.
	if p.caps.Bool("mixed_input_minimum_prefix", true) {
		rows = append(rows, selectrow.Row[string]{Title: locales.MixedPrefix(cx), Help: []string{locales.MixedPrefixHelp(cx)}, TestID: "mixed-prefix",
			Options: numberOptions(1, 2, 3, 4, 5, 6, 7, 8),
			Value:   func() string { return strconv.Itoa(intOf(mixed()["minimum_prefix"], 5)) },
			OnChange: func(v string) {
				n, _ := strconv.Atoi(v)
				setMixed("minimum_prefix", num(n))
			}, Disabled: englishOff})
	}
	rows = append(rows, switchrow.Row{Title: locales.MixedEmoji(cx), Help: []string{locales.MixedEmojiHelp(cx)}, TestID: "mixed-emoji",
		Checked:  func() bool { return boolOf(mixed(), "emoji", false) },
		OnChange: func(v bool) { setMixed("emoji", v) }, Disabled: func() bool { return p.busy() || !enabled() }})
	return rows
}

// candidatesMoreRows are the rows few people change: editing after the caret, the remaining mixed inputs, continuous multilingual input, single characters only and the word lattice.
func candidatesMoreRows(cx *core.Scope, p *page) []core.Node {
	var rows []core.Node
	if p.caps.Bool("caret_edit_suffix", false) {
		rows = append(rows, switchrow.Row{Title: locales.CaretEdit(cx), Help: []string{locales.CaretEditHelp(cx)}, TestID: "caret-edit",
			Checked: p.boolAt("caret_edit_suffix", false), OnChange: p.set("caret_edit_suffix"), Disabled: p.busy})
	}
	def := mixedInputDefaults(p.platform)
	mixed := p.objectGetter("mixed_input", def)
	setMixed := func(key string) func(bool) {
		return func(v bool) { p.patch("mixed_input", def, func(m map[string]any) { m[key] = v }) }
	}
	enabled := func() bool { return boolOf(mixed(), "enabled", true) }
	off := func() bool { return p.busy() || !enabled() }
	// Only hosts that mix quick phrases into the candidates (macOS, Linux) offer these two.
	if p.caps.Bool("quick_phrase_candidates", false) {
		rows = append(rows,
			switchrow.Row{Title: locales.MixedQuickPhrase(cx), Help: []string{locales.MixedQuickPhraseHelp(cx)}, TestID: "mixed-quick-phrase",
				Checked: func() bool { return boolOf(mixed(), "quick_phrase", true) }, OnChange: setMixed("quick_phrase"), Disabled: off},
			switchrow.Row{Title: locales.MixedQuickPhraseFrequency(cx), Help: []string{locales.MixedQuickPhraseFrequencyHelp(cx)}, TestID: "mixed-quick-phrase-frequency",
				Checked:  func() bool { return boolOf(mixed(), "quick_phrase_frequency", true) },
				OnChange: setMixed("quick_phrase_frequency"),
				Disabled: func() bool { return off() || !boolOf(mixed(), "quick_phrase", true) }})
	}
	rows = append(rows,
		switchrow.Row{Title: locales.MixedSymbols(cx), Help: []string{locales.MixedSymbolsHelp(cx)}, TestID: "mixed-symbols",
			Checked: func() bool { return boolOf(mixed(), "symbols", true) }, OnChange: setMixed("symbols"), Disabled: off},
		switchrow.Row{Title: locales.MixedKaomoji(cx), Help: []string{locales.MixedKaomojiHelp(cx)}, TestID: "mixed-kaomoji",
			Checked: func() bool { return boolOf(mixed(), "kaomoji", false) }, OnChange: setMixed("kaomoji"), Disabled: off})
	if p.temporaryJapanese() {
		rows = append(rows, switchrow.Row{Title: locales.MixedJapanese(cx), Help: []string{locales.MixedJapaneseHelp(cx)}, TestID: "mixed-japanese",
			Checked: func() bool { return boolOf(mixed(), "japanese", false) }, OnChange: setMixed("japanese"), Disabled: off})
	}
	// Continuous multilingual input needs full pinyin.
	if p.offersScheme("quanpin") {
		rows = append(rows, multilingualRows(cx, p)...)
	}
	rows = append(rows,
		switchrow.Row{Title: locales.SingleCharacter(cx), Help: []string{locales.SingleCharacterHelp(cx)}, TestID: "single-character",
			Checked: p.boolAt("single_character_only", false), OnChange: p.set("single_character_only"), Disabled: p.busy},
		switchrow.Row{Title: locales.WordLattice(cx), Help: []string{locales.WordLatticeHelp(cx)}, TestID: "word-lattice",
			Checked: p.boolAt("sentence_association.word_lattice", true), Disabled: p.busy,
			OnChange: func(v bool) { p.patch("sentence_association", nil, func(m map[string]any) { m["word_lattice"] = v }) }},
	)
	return rows
}

// The languages of continuous multilingual input, in the order the section lists them.
var multilingualLanguages = []string{"chinese", "english", "japanese"}

// multilingualRows are continuous multilingual input and the languages it mixes; Japanese only where the edition carries temporary Japanese, whose dictionary it uses.
func multilingualRows(cx *core.Scope, p *page) []core.Node {
	def := map[string]any{"enabled": false, "languages": anyStrings(multilingualLanguages)}
	ml := p.objectGetter("multilingual_input", def)
	rows := []core.Node{switchrow.Row{Title: locales.Multilingual(cx), Help: []string{locales.MultilingualHelp(cx)}, TestID: "multilingual",
		Checked:  func() bool { return boolOf(ml(), "enabled", false) },
		OnChange: func(v bool) { p.patch("multilingual_input", def, func(m map[string]any) { m["enabled"] = v }) }, Disabled: p.busy}}
	labels := map[string]string{"chinese": locales.LanguageChinese(cx), "english": locales.LanguageEnglish(cx), "japanese": locales.LanguageJapanese(cx)}
	for _, l := range multilingualLanguages {
		lang := l
		if lang == "japanese" && !p.temporaryJapanese() {
			continue
		}
		var help []string
		if lang == "japanese" {
			help = []string{locales.MultilingualJapaneseHelp(cx)}
		}
		rows = append(rows, switchrow.Row{Title: locales.MultilingualLanguage(cx, labels[lang]), Help: help, TestID: "multilingual-" + lang,
			Checked: func() bool {
				for _, x := range stringsOf(ml()["languages"]) {
					if x == lang {
						return true
					}
				}
				return false
			},
			OnChange: func(on bool) {
				p.patch("multilingual_input", def, func(m map[string]any) {
					var kept []string
					for _, x := range stringsOf(m["languages"]) {
						if x != lang {
							kept = append(kept, x)
						}
					}
					if on {
						kept = append(kept, lang)
					}
					m["languages"] = anyStrings(kept)
				})
			},
			Disabled: func() bool { return p.busy() || !boolOf(ml(), "enabled", false) }})
	}
	return rows
}

// sentenceRows are the sentence models. Desktops choose the per-key rerank level (where the edition carries its model), the desktop neural model with its download, the next-best fill for duplicates and the grammar model with its download and updates; touch hosts have only their keyboard's neural switch.
func sentenceRows(cx *core.Scope, p *page, k *packs) []core.Node {
	sa := p.objectGetter("sentence_association", nil)
	setSA := func(key string, v any) {
		p.patch("sentence_association", nil, func(m map[string]any) { m[key] = v })
	}
	if p.mobile {
		if !p.neuralKeyboard() {
			return nil
		}
		return []core.Node{switchrow.Row{Title: locales.NeuralKeyboard(cx), Help: []string{locales.NeuralKeyboardHelp(cx)}, TestID: "neural-keyboard",
			Checked:  func() bool { return boolOf(sa(), "neural_keyboard", true) },
			OnChange: func(v bool) { setSA("neural_keyboard", v) }, Disabled: p.busy}}
	}
	var rows []core.Node
	if p.neuralKeyboard() {
		rows = append(rows, selectrow.Row[string]{Title: locales.Rerank(cx), Help: []string{locales.RerankHelp(cx)}, TestID: "rerank",
			Options: options("1", locales.RerankStandard(cx), "2", locales.RerankEnhanced(cx)),
			Value: func() string {
				if boolOf(sa(), "neural_keyboard", true) {
					return "2"
				}
				return "1"
			},
			OnChange: func(v string) { setSA("neural_keyboard", v == "2") }, Disabled: p.busy})
	}
	neuralHelp := func() []string {
		if k != nil {
			if s, ok := k.peek(PackSettledModel); ok && s.State != "installed" {
				return []string{locales.NeuralDesktopHelpDownload(cx, FormatBytes(s.Size))}
			}
		}
		return []string{locales.NeuralDesktopHelp(cx)}
	}
	neural := func() bool { return boolOf(sa(), "neural_desktop", false) }
	rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
		if k != nil {
			k.statuses.Get()
		}
		return switchrow.Row{Title: locales.NeuralDesktop(cx), Help: neuralHelp(), TestID: "neural-desktop",
			Checked: neural, Disabled: p.busy,
			OnChange: func(v bool) {
				setSA("neural_desktop", v)
				if v && k != nil {
					k.ensure(PackSettledModel)
				}
			}}
	}))
	if k != nil {
		rows = append(rows, core.Show{When: neural, Then: func(cx *core.Scope) core.Node {
			return k.row(cx, PackSettledModel, locales.PackSettledModel(cx), []string{locales.PackSettledModelHelp(cx)}, false)
		}})
	}
	rows = append(rows, switchrow.Row{Title: locales.NextOnDuplicate(cx), Help: []string{locales.NextOnDuplicateHelp(cx)}, TestID: "next-on-duplicate",
		Checked:  func() bool { return boolOf(sa(), "show_next_on_duplicate", false) },
		OnChange: func(v bool) { setSA("show_next_on_duplicate", v) }, Disabled: p.busy})
	return append(rows, grammarRows(cx, p, k, sa, setSA)...)
}

// grammarRows are the grammar model choice and its pack: download while chosen and not installed, a check for a newer model in the official catalog (never automatic), its download, and removal once installed.
func grammarRows(cx *core.Scope, p *page, k *packs, sa func() map[string]any, setSA func(string, any)) []core.Node {
	// The chosen model, notifying only when it changes, so the update check's state survives other edits.
	model := core.NewMemo(cx, func() string { return stringOf(sa(), "grammar_model", "none") }).Get
	rows := []core.Node{selectrow.Row[string]{Title: locales.Grammar(cx), Help: []string{locales.GrammarHelp(cx)}, TestID: "grammar",
		Options: options("none", locales.GrammarNone(cx), "wanxiang", locales.GrammarWanxiang(cx),
			"baguwen_word", locales.GrammarBaguwen(cx), "baguwen_compact", locales.GrammarBaguwenCompact(cx)),
		Value: model, OnChange: func(v string) { setSA("grammar_model", v) }, Disabled: p.busy}}
	if k == nil {
		return rows
	}
	titles := map[string]string{
		"grammar-model-wanxiang":        locales.PackGrammarWanxiang(cx),
		"grammar-model-baguwen":         locales.PackGrammarBaguwen(cx),
		"grammar-model-baguwen-compact": locales.PackGrammarBaguwenCompact(cx),
		"grammar-model-baishuang":       locales.PackGrammarBaishuang(cx),
	}
	rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
		pack := grammarPacks[model()]
		if pack == "" {
			return nil
		}
		checking := core.NewSignal(cx, false)
		update := core.NewSignal(cx, false)
		checkErr := core.NewSignal(cx, "")
		nodes := []core.Node{k.row(cx, pack, titles[pack], []string{locales.PackGrammarHelp(cx)}, true)}
		if p.client.Has(MethodGrammarUpdates) {
			nodes = append(nodes,
				row.Row{Title: locales.GrammarUpdates(cx), Help: []string{locales.GrammarUpdatesHelp(cx)}, TestID: "grammar-updates",
					Status: func() string {
						if update.Get() {
							return locales.GrammarUpdateFound(cx)
						}
						return ""
					},
					Problem: checkErr.Get,
					Control: ui.Button{Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "grammar-updates-button",
						Text:     locales.GrammarCheck(cx),
						Label:    locales.GrammarCheckLabel(cx, titles[pack]),
						Disabled: func() bool { return p.busy() || checking.Get() },
						OnPress: func() {
							checking.Set(true)
							checkErr.Set("")
							k.checkGrammarUpdates(cx, func(found []string, err error) {
								checking.Set(false)
								if err != nil {
									checkErr.Set(locales.GrammarCheckFailed(cx))
									return
								}
								update.Set(slices.Contains(found, pack))
							})
						}}},
				core.Show{
					When: func() bool {
						s, _ := k.status(pack)
						return update.Get() && s.State == "installed"
					},
					Then: func(cx *core.Scope) core.Node {
						return row.Row{Title: locales.GrammarDownloadUpdate(cx), Help: []string{locales.GrammarDownloadUpdateHelp(cx)}, TestID: "grammar-update",
							Problem: func() string { return k.errs.Get()[pack] },
							Control: ui.Button{Variant: ui.ButtonPrimary, Size: ui.SizeSmall, TestID: "grammar-update-button",
								Text:     locales.GrammarDownloadUpdateButton(cx),
								Label:    locales.GrammarDownloadUpdateLabel(cx, titles[pack]),
								Disabled: func() bool { return p.busy() || k.busy(pack) },
								OnPress:  func() { k.install(pack) }}}
					}})
		}
		return core.View{Children: nodes}
	}))
	return rows
}

// sameObject reports whether two decoded objects hold the same members.
func sameObject(a, b map[string]any) bool { return reflect.DeepEqual(a, b) }
