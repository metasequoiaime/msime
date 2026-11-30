package voice

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// polishGroup is 文本润色 (VoicePolishSettingsSection): while polishing is off only its switch shows; turned on, the service, its documentation, model, credentials, DeepSeek's thinking strength and the prompt follow with their values intact. Linux keeps the polish credentials in its voice service and edits them here; the other desktops and the phones keep them in the preferences. The check runs where the core resolves it from the saved preferences, and on Linux in the voice service.
func (p *page) polishGroup(cx *core.Scope, s shape, sw *switcher, t *tester) core.Node {
	if !p.polishVisible() {
		return nil
	}
	rows := []core.Node{switchrow.Row{Title: locales.PolishEnable(cx), Checked: p.polishEnabled, Disabled: p.busy, TestID: "polish-enable",
		OnChange: func(on bool) { p.set(map[string]any{"polish_text": on, "polish_enabled": on}) }}}
	if s.polish {
		pr, _ := p.cat().polish(s.polishProvider)
		var providers []ui.Option[string]
		for _, c := range p.cat().Polish {
			providers = append(providers, ui.Option[string]{Value: c.ID, Label: c.Title, TestID: "polish-provider-option-" + c.ID})
		}
		rows = append(rows,
			choiceRow(locales.PolishProvider(cx), nil, providers, sw.value(p.polishProvider), func(v string) { sw.change(v, nil) },
				p.busy, sw.problem.Get, "polish-provider"),
		)
		rows = append(rows, nonNil(
			p.documentationRow(cx, locales.PolishService(cx), pr, "polish-documentation"),
			picker{Title: locales.PolishModel(cx), CustomTitle: locales.CustomModel(cx), Options: modelOptions(pr.Models, "polish-model"),
				Value: func() string { return p.str("polish_model") }, OnChange: p.setString("polish_model"), MaxBytes: 256,
				Disabled: p.busy, TestID: "polish-model"},
		)...)
		if p.linux {
			if s.linuxCreds {
				rows = append(rows, p.linuxCredentialRows(cx, "polish")...)
			}
		} else {
			rows = append(rows,
				field{Title: locales.PolishEndpoint(cx), Help: []string{locales.EndpointDefaultHelp(cx)}, Value: func() string { return p.str("polish_endpoint") },
					Check: p.endpointCheck(false), OnCommit: p.setString("polish_endpoint"), Disabled: p.busy, TestID: "polish-endpoint"},
				field{Title: locales.PolishToken(cx), Help: []string{locales.LocalOnlyHelp(cx)}, Masked: true, Value: func() string { return p.str("polish_token") },
					Check: p.credentialCheck(s.polishProvider), OnCommit: p.setString("polish_token"), Disabled: p.busy, TestID: "polish-token"},
			)
		}
		if s.polishProvider == "deepseek" {
			rows = append(rows, selectrow.Row[string]{Title: locales.PolishThinking(cx), Help: []string{locales.PolishThinkingHelp(cx)}, TestID: "polish-thinking",
				Options: options("polish-thinking", [2]string{"disabled", locales.ThinkingOff(cx)}, [2]string{"low", locales.ThinkingLow(cx)},
					[2]string{"high", locales.ThinkingHigh(cx)}, [2]string{"max", locales.ThinkingMax(cx)}),
				Value: func() string {
					if v := p.str("polish_thinking"); v != "" {
						return v
					}
					return "disabled"
				},
				OnChange: p.setString("polish_thinking"), Disabled: p.busy})
		}
		rows = append(rows, p.promptRows(cx, s)...)
		if n := p.linuxPolishTestRow(cx); n != nil {
			rows = append(rows, n)
		}
		if (p.windows || p.macos || p.ios) && p.canTest() {
			rows = append(rows, t.row(cx, locales.TestPolish(cx), nil, func() bool { return strings.TrimSpace(p.str("polish_token")) == "" }, "polish-test"))
		}
	}
	return row.Group{Title: locales.PolishGroup(cx), Help: []string{locales.PolishGroupHelp(cx)}, Rows: rows, TestID: "polish-group"}
}

// promptID is the chosen polish prompt, the 精炼整理 preset when none is.
func (p *page) promptID() string {
	if v := p.str("polish_prompt_id"); v != "" {
		return v
	}
	return defaultPolishPrompt
}

// promptRows choose the polish prompt and show it (PolishPromptSection): a preset shows its built-in prompt read-only; a custom slot is edited in place, and an empty slot sends the 精炼整理 prompt.
func (p *page) promptRows(cx *core.Scope, s shape) []core.Node {
	var opts []ui.Option[string]
	for _, pr := range polishPresets {
		opts = append(opts, ui.Option[string]{Value: pr.ID, Label: pr.Title, TestID: "polish-prompt-option-" + pr.ID})
	}
	slotNames := []string{locales.CustomOne(cx), locales.CustomTwo(cx), locales.CustomThree(cx)}
	for i, slot := range polishCustomSlots {
		opts = append(opts, ui.Option[string]{Value: slot, Label: slotNames[i], TestID: "polish-prompt-option-" + slot})
	}
	choose := selectrow.Row[string]{Title: locales.PolishPrompt(cx), Options: opts, Value: p.promptID, OnChange: p.setString("polish_prompt_id"),
		Disabled: p.busy, TestID: "polish-prompt"}
	var text core.Node
	if s.customPrompt {
		// Rebuilt per slot only: the memo holds back the preference changes that keep the slot.
		slot := core.NewMemo(cx, p.promptID)
		text = core.Dynamic(func(*core.Scope) core.Node {
			key := "polish_prompt_" + slot.Get()
			return field{Title: locales.PolishPromptText(cx), Help: []string{locales.PolishPromptCustomHelp(cx)}, Multiline: true, MaxBytes: 64 * 1024,
				Value: func() string { return p.str(key) }, OnCommit: p.setString(key), Disabled: p.busy, TestID: "polish-prompt-text"}
		})
	} else {
		text = field{Title: locales.PolishPromptText(cx), Help: []string{locales.PolishPromptPresetHelp(cx)}, Multiline: true, Readonly: true,
			Value: func() string { return presetPrompt(p.promptID()) }, TestID: "polish-prompt-text"}
	}
	return []core.Node{choose, text}
}
