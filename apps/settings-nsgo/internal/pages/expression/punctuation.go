package expression

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/expression/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// punctuationTab is the 标点 group: the punctuation choice, the quote style and paired punctuation, with the bracket style, the enumeration comma keys, smart punctuation and its refinements and the Caps Lock punctuation under 更多选项 (PunctuationSection). Full-width input sits on the 输入 page with the other output settings.
func (p *page) punctuationTab(cx *core.Scope) core.Node {
	state := p.punct
	rows := []core.Node{
		selectrow.Row[string]{Title: locales.PunctuationMode(cx), Help: []string{locales.PunctuationModeHelp(cx)}, TestID: "punctuation-mode",
			Options: []ui.Option[string]{{Value: ModeChinese, Label: locales.ModeChinese(cx)}, {Value: ModeEnglish, Label: locales.ModeEnglish(cx)},
				{Value: ModeAlwaysChinese, Label: locales.ModeAlwaysChinese(cx)}, {Value: ModeAlwaysEnglish, Label: locales.ModeAlwaysEnglish(cx)}},
			Value: func() string { return state().Mode() }, OnChange: func(v string) { p.st.SetMany(ModePatch(v)) }, Disabled: p.busy},
		selectrow.Row[string]{Title: locales.QuoteStyle(cx), Help: []string{locales.QuoteStyleHelp(cx)}, TestID: "quote-style",
			Options: []ui.Option[string]{{Value: "curly", Label: locales.QuoteCurly(cx)}, {Value: "corner", Label: locales.QuoteCorner(cx)},
				{Value: "corner_when_traditional", Label: locales.QuoteCornerTraditional(cx)}},
			Value: func() string { return state().Quote }, OnChange: func(v string) { p.st.Set("quote_style", v) }, Disabled: p.busy},
		switchrow.Row{Title: locales.Paired(cx), Help: []string{locales.PairedHelp(cx)}, TestID: "paired",
			Checked: func() bool { return state().Paired }, OnChange: p.set("paired_punctuation"), Disabled: p.busy},
	}
	comma := func(key, title, help, other, id string) core.Node {
		return switchrow.Row{Title: title, Help: []string{help}, TestID: id,
			Checked: func() bool {
				if key == "enumeration_comma_backslash" {
					return state().CommaBackslash
				}
				return state().CommaSlash
			},
			OnChange: func(on bool) { p.st.SetMany(core.Untracked(cx, state).CommaPatch(key, on)) },
			// The only key on cannot go off: at least one key types the enumeration comma.
			Disabled: func() bool {
				if p.busy() {
					return true
				}
				if other == "enumeration_comma_slash" {
					return !state().CommaSlash
				}
				return !state().CommaBackslash
			}}
	}
	refinement := func(key, title, help, id string, value func(Punctuation) bool) core.Node {
		return switchrow.Row{Title: title, Help: []string{help}, TestID: id,
			Checked: func() bool { return value(state()) }, OnChange: p.set(key),
			// They only act while smart punctuation is on; their values stay as they are.
			Disabled: func() bool { return p.busy() || !state().Smart }}
	}
	hidden := []core.Node{
		selectrow.Row[string]{Title: locales.BracketStyle(cx), Help: []string{locales.BracketStyleHelp(cx)}, TestID: "bracket-style",
			Options: []ui.Option[string]{{Value: "solid", Label: locales.BracketSolid(cx)}, {Value: "hollow", Label: locales.BracketHollow(cx)}},
			Value:   func() string { return state().Bracket }, OnChange: func(v string) { p.st.Set("bracket_style", v) }, Disabled: p.busy},
		comma("enumeration_comma_backslash", locales.CommaBackslash(cx), locales.CommaBackslashHelp(cx), "enumeration_comma_slash", "comma-backslash"),
		comma("enumeration_comma_slash", locales.CommaSlash(cx), locales.CommaSlashHelp(cx), "enumeration_comma_backslash", "comma-slash"),
		switchrow.Row{Title: locales.Smart(cx), Help: []string{locales.SmartHelp(cx)}, TestID: "smart",
			// A document from versions that wrote only the main switch can have it on with both halves off; the row says so and leaves the document alone.
			Status: func() string {
				s := state()
				if s.Smart && !s.SmartDigit && !s.SmartLetter {
					return locales.SmartInert(cx)
				}
				return ""
			},
			Checked: func() bool { return state().Smart }, OnChange: func(on bool) { p.st.SetMany(SmartPatch(on)) }, Disabled: p.busy},
		refinement("smart_punctuation_repeat", locales.SmartRepeat(cx), locales.SmartRepeatHelp(cx), "smart-repeat", func(s Punctuation) bool { return s.SmartRepeat }),
		refinement("smart_punctuation_space_convert", locales.SmartSpace(cx), locales.SmartSpaceHelp(cx), "smart-space", func(s Punctuation) bool { return s.SmartSpace }),
		refinement("smart_punctuation_direct_digit", locales.SmartDigit(cx), locales.SmartDigitHelp(cx), "smart-digit", func(s Punctuation) bool { return s.SmartDigit }),
		refinement("smart_punctuation_direct_letter", locales.SmartLetter(cx), locales.SmartLetterHelp(cx), "smart-letter", func(s Punctuation) bool { return s.SmartLetter }),
	}
	if p.caps.Bool("caps_lock_punctuation", false) {
		hidden = append(hidden, switchrow.Row{Title: locales.CapsLock(cx), Help: []string{locales.CapsLockHelp(cx)}, TestID: "caps-lock",
			Checked: func() bool { return state().CapsLock }, OnChange: p.set("caps_lock_ascii_punctuation"), Disabled: p.busy})
	}
	rows = append(rows, more(cx, "punctuation-more", false, hidden...))
	return tab(TabPunctuation, row.Group{Title: locales.PunctuationGroup(cx), Rows: rows, TestID: "punctuation-group"})
}
