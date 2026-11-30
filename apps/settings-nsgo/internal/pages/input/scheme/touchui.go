package scheme

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

func touchLabel(cx *core.Scope, t string) string {
	switch t {
	case "nine_key":
		return locales.TouchNineKey(cx)
	case "xiaohe":
		return locales.TouchXiaohe(cx)
	case "ziranma":
		return locales.TouchZiranma(cx)
	case "microsoft":
		return locales.TouchMicrosoft(cx)
	case "shoudao":
		return locales.TouchShoudao(cx)
	case "japanese_nine_key":
		return locales.TouchJapaneseNineKey(cx)
	case "japanese":
		return locales.TouchJapanese(cx)
	case "handwriting":
		return locales.TouchHandwriting(cx)
	case "korean":
		return locales.TouchKorean(cx)
	case "cantonese":
		return locales.TouchCantonese(cx)
	case "zhuyin":
		return locales.TouchZhuyin(cx)
	case "vietnamese":
		return locales.TouchVietnamese(cx)
	case "tibetan":
		return locales.TouchTibetan(cx)
	case "stroke":
		return locales.TouchStroke(cx)
	case "zhuyin_nine_key":
		return locales.TouchZhuyinNineKey(cx)
	case "fourteen_key":
		return locales.TouchFourteenKey(cx)
	case "nine_key_shuangpin":
		return locales.TouchNineKeyShuangpin(cx)
	case "eighteen_key":
		return locales.TouchEighteenKey(cx)
	case "cantonese_shuangpin":
		return locales.TouchCantoneseShuangpin(cx)
	}
	return locales.TouchQuanpin(cx)
}

// touchRow is one touch keyboard: pressing its name makes it the current one, the switch shows or hides it in the keyboard's quick switcher. The last shown one cannot be hidden. The Wubi keyboard is named after the Wubi version in use.
func (t *tab) touchRow(cx *core.Scope, scheme string) core.Node {
	// The label is a memo, so the row's controls rebuild only when it changes, not on every save.
	label := core.NewMemo(cx, func() string {
		if scheme == Wubi {
			return wubiLabel(cx, t.str("wubi_profile", "wubi86"))
		}
		return touchLabel(cx, scheme)
	}).Get
	shown := func() bool { return slices.Contains(t.touchDoc().enabledList(), scheme) }
	current := func() bool { return inferredTouchScheme(t.touchDoc(), t.handwritingScheme()) == scheme }
	colors := ui.ColorsOf(cx)
	name := core.Dynamic(func(cx *core.Scope) core.Node {
		text := label()
		return ui.Button{Text: text, Variant: ui.ButtonGhost, Label: locales.TouchSelect(cx, text), TestID: "touch-select-" + scheme,
			Disabled: func() bool { return t.notReady() || !shown() },
			OnPress: func() {
				if patch := chooseTouchScheme(t.touchDoc(), scheme, t.handwritingScheme()); patch != nil {
					t.st.SetMany(patch)
				}
			}}
	})
	toggle := core.Dynamic(func(cx *core.Scope) core.Node {
		text := label()
		return ui.Switch{Checked: shown, Label: locales.TouchShow(cx, text), TestID: "touch-show-" + scheme,
			OnChange: func(on bool) {
				if patch := toggleTouchScheme(t.touchDoc(), scheme, on, t.handwritingScheme()); patch != nil {
					t.st.SetMany(patch)
				}
			}}
	})
	return core.View{TestID: "touch-" + scheme, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(40),
		Padding: core.Symmetric(6, 12)}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, AlignItems: core.AlignStart}, Children: []core.Node{name}},
		core.Show{When: current, Then: func(*core.Scope) core.Node {
			return ui.Textf(func() string { return locales.TouchCurrent(cx) }, 11.5, ui.Regular, colors.Muted)
		}},
		core.View{Disabled: func() bool { return t.notReady() || (shown() && len(t.touchDoc().enabledList()) == 1) },
			Style: core.Style{Disabled: ui.Dimmed()}, Children: []core.Node{toggle}},
	}}
}

// nineKeyProfiles are the built-in nine-key shuangpin schemes.
func nineKeyProfiles(cx *core.Scope) []ui.Option[string] {
	return []ui.Option[string]{
		{Value: "migala3", Label: locales.NineKeyMigala3(cx)},
		{Value: "migala2", Label: locales.NineKeyMigala2(cx)},
		{Value: "gushi2_low", Label: locales.NineKeyGushi2Low(cx)},
	}
}

// nineKeyGroup is 九键双拼, shown while the nine-key shuangpin keyboard is the current one: its scheme, and the editor of the custom one. Choosing the custom scheme opens the editor, which switches to it once a usable table is saved.
func (t *tab) nineKeyGroup(cx *core.Scope) core.Node {
	options := append(nineKeyProfiles(cx), ui.Option[string]{Value: "custom", Label: locales.NineKeyCustom(cx), TestID: "nine-key-custom"})
	return row.Group{Title: locales.NineKeyGroup(cx), TestID: "nine-key-group", Rows: []core.Node{
		selectrow.Row[string]{Title: locales.NineKeyProfile(cx), Options: options, TestID: "nine-key-profile", Disabled: t.notReady,
			Value: func() string { return t.str("nine_key_shuangpin_profile", "migala3") },
			OnChange: func(v string) {
				if v == "custom" {
					t.view.Set(viewNine)
					return
				}
				t.st.Set("nine_key_shuangpin_profile", v)
			}},
		row.Row{Title: locales.NineKeyCustomKeys(cx), Help: []string{locales.NineKeyCustomKeysHelp(cx)}, TestID: "nine-key-edit",
			Control: ui.Button{Text: locales.NineKeyEdit(cx), Variant: ui.ButtonSecondary, TestID: "nine-key-edit-button",
				OnPress: func() { t.view.Set(viewNine) }}},
	}}
}
