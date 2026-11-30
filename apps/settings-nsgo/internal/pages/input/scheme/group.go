package scheme

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ---- labels ----

func modeLabel(cx *core.Scope, mode string) string {
	switch mode {
	case Japanese:
		return locales.ModeJapanese(cx)
	case Korean:
		return locales.ModeKorean(cx)
	case Vietnamese:
		return locales.ModeVietnamese(cx)
	case Tibetan:
		return locales.ModeTibetan(cx)
	}
	return locales.ModeChinese(cx)
}

// schemeTitle names a scheme in a sentence, as label-helpers' schemeTitle.
func schemeTitle(cx *core.Scope, scheme string) string {
	switch scheme {
	case Shuangpin:
		return locales.SchemeShuangpin(cx)
	case Wubi:
		return locales.SchemeWubi(cx)
	case Japanese:
		return locales.SchemeJapanese(cx)
	case Korean:
		return locales.SchemeKorean(cx)
	case Cantonese:
		return locales.SchemeCantonese(cx)
	case Zhuyin:
		return locales.SchemeZhuyin(cx)
	case Vietnamese:
		return locales.SchemeVietnamese(cx)
	case Tibetan:
		return locales.SchemeTibetan(cx)
	case Stroke:
		return locales.SchemeStroke(cx)
	}
	return locales.SchemeQuanpin(cx)
}

func shuangpinProfiles(cx *core.Scope) []ui.Option[string] {
	return []ui.Option[string]{
		{Value: "xiaohe", Label: locales.ProfileXiaohe(cx)},
		{Value: "ziranma", Label: locales.ProfileZiranma(cx)},
		{Value: "shoudao", Label: locales.ProfileShoudao(cx)},
		{Value: "microsoft", Label: locales.ProfileMicrosoft(cx)},
		{Value: "smart_abc", Label: locales.ProfileSmartAbc(cx)},
	}
}

func wubiLabel(cx *core.Scope, profile string) string {
	switch knownWubiProfile(profile) {
	case "wubi98":
		return locales.Wubi98(cx)
	case "wubixsj":
		return locales.WubiXsj(cx)
	}
	return locales.Wubi86(cx)
}

func join(cx *core.Scope, items []string) string {
	return strings.Join(items, locales.ListSeparator(cx))
}

// ---- the scheme group ----

// schemeRowKeys are the rows the 方案 group shows now; the group rebuilds when they change and its rows follow everything else themselves.
func (t *tab) schemeRowKeys() []string {
	var keys []string
	scheme := t.scheme()
	if t.caps.Mobile {
		for _, s := range offeredTouchSchemes(t.h) {
			keys = append(keys, "touch:"+s)
		}
		if t.touchHasWubi() {
			keys = append(keys, "wubi-profile")
		}
	} else {
		if len(t.modes()) > 1 {
			keys = append(keys, "language")
		}
		outside := t.h.edition != nil && !slices.Contains(t.h.edition.InputSchemes, scheme)
		if (isChinese(scheme) || outside) && len(t.listedChinese()) > 1 {
			keys = append(keys, "chinese")
		}
		keys = append(keys, t.detailKeys(scheme)...)
		if id := packForScheme(scheme); id != "" {
			if _, ok := t.packs.Status(id); ok {
				keys = append(keys, "pack")
			}
		}
	}
	if t.showWubi() {
		keys = append(keys, "wubi-mixed", "wubi-hint", "wubi-quick")
		if t.wubiSelection().enabled {
			keys = append(keys, "wubi-second", "wubi-third", "wubi-keys")
		}
		keys = append(keys, "wubi-z", "wubi-fifth", "wubi-auto")
	}
	if t.caps.Platform == hostenv.PlatformMacOS && t.has(methodEnabledModes) {
		keys = append(keys, "menu")
	}
	return keys
}

// detailKeys are the current scheme's own rows on desktop.
func (t *tab) detailKeys(scheme string) []string {
	var keys []string
	switch scheme {
	case Shuangpin:
		keys = append(keys, "shuangpin")
		if t.letterEditable() && t.str("shuangpin_profile", "xiaohe") == "custom" {
			keys = append(keys, "custom-edit")
		}
		if t.h.keymapHint {
			keys = append(keys, "keymap")
		}
		if t.h.shuangpinPreedit {
			keys = append(keys, "preedit")
		}
	case Wubi:
		keys = append(keys, "wubi-profile")
	case Japanese:
		keys = append(keys, "japanese")
	case Korean:
		keys = append(keys, "korean")
	case Cantonese:
		keys = append(keys, "cantonese")
		if t.h.shuangpinPreedit && t.str("cantonese.input_method", "jyutping") == "shuangpin" {
			keys = append(keys, "cantonese-preedit")
		}
	case Zhuyin:
		keys = append(keys, "zhuyin")
	case Stroke:
		keys = append(keys, "stroke")
	case Vietnamese:
		keys = append(keys, "vietnamese", "tone")
	case Tibetan:
		keys = append(keys, "tibetan")
	}
	return keys
}

func (t *tab) schemeGroup(cx *core.Scope) core.Node {
	keys := core.NewMemo(cx, func() string { return joinKeys(t.schemeRowKeys()) })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		var rows []core.Node
		for _, key := range strings.Split(keys.Get(), ",") {
			if n := t.schemeRow(cx, key); n != nil {
				rows = append(rows, n)
			}
		}
		g := row.Group{Title: locales.SchemeGroup(cx), Rows: rows, TestID: "scheme-group"}
		if t.caps.Mobile {
			g.Title = locales.TouchSchemes(cx)
			g.Help = []string{locales.TouchSchemesHelp(cx)}
		}
		return g
	})
}

// schemeRow builds the row key names.
func (t *tab) schemeRow(cx *core.Scope, key string) core.Node {
	if s, ok := strings.CutPrefix(key, "touch:"); ok {
		return t.touchRow(cx, s)
	}
	switch key {
	case "language":
		return t.languageRow(cx)
	case "chinese":
		return t.chineseRow(cx)
	case "shuangpin":
		return t.shuangpinRow(cx)
	case "custom-edit":
		return row.Row{Title: locales.EditCustomKeys(cx), Help: []string{locales.EditCustomKeysHelp(cx)}, TestID: "custom-edit",
			Control: ui.Button{Text: locales.Edit(cx), Variant: ui.ButtonSecondary, TestID: "custom-edit-button", OnPress: func() { t.view.Set(viewLetter) }}}
	case "keymap":
		help := locales.KeymapHintHelp(cx)
		if t.caps.Platform == hostenv.PlatformLinux {
			help = locales.KeymapHintHelpLinux(cx)
		}
		return switchrow.Row{Title: locales.KeymapHint(cx), Help: []string{help}, TestID: "keymap-hint", Disabled: t.notReady,
			Checked: t.keymapHint, OnChange: func(on bool) { t.st.Set("shuangpin_keymap_hint", on) }}
	case "preedit":
		return selectrow.Row[string]{Title: locales.ShuangpinPreedit(cx), Help: []string{locales.ShuangpinPreeditHelp(cx)}, TestID: "shuangpin-preedit",
			Options: []ui.Option[string]{{Value: preeditRaw, Label: locales.PreeditRaw(cx)}, {Value: preeditSeparated, Label: locales.PreeditSeparated(cx)},
				{Value: preeditPinyin, Label: locales.PreeditPinyin(cx)}},
			Value: t.preedit, OnChange: func(v string) { t.st.SetMany(preeditPatch(v)) }, Disabled: t.notReady}
	case "cantonese-preedit":
		return selectrow.Row[string]{Title: locales.ShuangpinPreedit(cx), Help: []string{locales.CantonesePreeditHelp(cx)}, TestID: "cantonese-preedit",
			Options: []ui.Option[string]{{Value: preeditRaw, Label: locales.PreeditRaw(cx)}, {Value: preeditPinyin, Label: locales.PreeditJyutping(cx)}},
			// The engine's Cantonese shuangpin ignores the separated style, which shows raw keys there.
			Value: func() string {
				if t.preedit() == preeditPinyin {
					return preeditPinyin
				}
				return preeditRaw
			},
			OnChange: func(v string) { t.st.SetMany(preeditPatch(v)) }, Disabled: t.notReady}
	case "wubi-profile":
		return selectrow.Row[string]{Title: locales.WubiProfile(cx), TestID: "wubi-profile",
			Options: []ui.Option[string]{{Value: "wubi86", Label: locales.Wubi86(cx)}, {Value: "wubi98", Label: locales.Wubi98(cx)},
				{Value: "wubixsj", Label: locales.WubiXsj(cx)}},
			Value:    func() string { return knownWubiProfile(t.str("wubi_profile", "wubi86")) },
			OnChange: func(v string) { t.st.Set("wubi_profile", v) }, Disabled: t.notReady}
	case "japanese":
		return noteRow(locales.JapaneseScheme(cx), locales.JapaneseRomaji(cx), locales.JapaneseHelp(cx), "japanese-scheme")
	case "korean":
		if !t.h.koreanRomaja {
			return noteRow(locales.KoreanScheme(cx), locales.KoreanDubeolsik(cx), locales.KoreanSchemeHelp(cx), "korean-scheme")
		}
		return selectrow.Row[string]{Title: locales.KoreanLayout(cx), Help: []string{locales.KoreanLayoutHelp(cx)}, TestID: "korean-layout",
			Options: []ui.Option[string]{{Value: "dubeolsik", Label: locales.KoreanDubeolsik(cx)}, {Value: "romaja", Label: locales.KoreanRomaja(cx)}},
			Value: func() string {
				if t.str("korean.layout", "") == "romaja" {
					return "romaja"
				}
				return "dubeolsik"
			},
			OnChange: func(v string) { t.st.Set("korean.layout", v) }, Disabled: t.notReady}
	case "cantonese":
		// The help follows the chosen method; the row rebuilds only when that changes, not on every save.
		method := core.NewMemo(cx, func() string {
			if t.str("cantonese.input_method", "") == "shuangpin" {
				return "shuangpin"
			}
			return "jyutping"
		})
		return core.Dynamic(func(cx *core.Scope) core.Node {
			help := locales.CantoneseJyutpingHelp(cx)
			if method.Get() == "shuangpin" {
				help = locales.CantoneseShuangpinHelp(cx)
			}
			return selectrow.Row[string]{Title: locales.CantoneseScheme(cx), Help: []string{help}, TestID: "cantonese-scheme",
				Options:  []ui.Option[string]{{Value: "jyutping", Label: locales.CantoneseJyutping(cx)}, {Value: "shuangpin", Label: locales.CantoneseShuangpin(cx)}},
				Value:    method.Get,
				OnChange: func(v string) { t.st.Set("cantonese.input_method", v) }, Disabled: t.notReady}
		})
	case "zhuyin":
		return noteRow(locales.ZhuyinKeyboard(cx), locales.ZhuyinDachen(cx), locales.ZhuyinHelp(cx), "zhuyin-scheme")
	case "stroke":
		return noteRow(locales.StrokeScheme(cx), locales.StrokeHspnz(cx), locales.StrokeHelp(cx), "stroke-scheme")
	case "tibetan":
		return noteRow(locales.TibetanScheme(cx), locales.TibetanEwts(cx), locales.TibetanHelp(cx), "tibetan-scheme")
	case "vietnamese":
		return selectrow.Row[string]{Title: locales.VietnameseScheme(cx), Help: []string{locales.VietnameseHelp(cx)}, TestID: "vietnamese-scheme",
			Options: []ui.Option[string]{{Value: "telex", Label: "Telex"}, {Value: "vni", Label: "VNI"}},
			Value:   t.vietnameseMethod, OnChange: func(v string) { t.setVietnamese(v, t.vietnameseTone()) }, Disabled: t.notReady}
	case "tone":
		return selectrow.Row[string]{Title: locales.ToneStyle(cx), Help: []string{locales.ToneStyleHelp(cx)}, TestID: "vietnamese-tone",
			Options: []ui.Option[string]{{Value: "modern", Label: locales.ToneModern(cx)}, {Value: "classic", Label: locales.ToneClassic(cx)}},
			Value:   t.vietnameseTone, OnChange: func(v string) { t.setVietnamese(t.vietnameseMethod(), v) }, Disabled: t.notReady}
	case "pack":
		return PackRow{Packs: t.packs, ID: packForScheme(core.Untracked(cx, t.scheme)), TestID: "scheme-pack"}
	case "menu":
		return t.menuRow(cx)
	}
	if strings.HasPrefix(key, "wubi-") {
		return t.wubiRow(cx, key)
	}
	return nil
}

// noteRow is a scheme with a single layout: the layout stays visible, how it types sits behind the "?".
func noteRow(title, layout, help, id string) core.Node {
	return row.Row{Title: title, Help: []string{help}, Status: func() string { return layout }, TestID: id}
}

func (t *tab) keymapHint() bool {
	if v, ok := t.st.Get("shuangpin_keymap_hint").(bool); ok {
		return v
	}
	return t.legacyKeymap.Get()
}

func (t *tab) preedit() string {
	return preeditStyle(t.boolean("shuangpin_preedit_uses_raw", true), t.boolean("shuangpin_preedit_separated", false))
}

func (t *tab) vietnameseMethod() string {
	if t.str("vietnamese.input_method", "") == "vni" {
		return "vni"
	}
	return "telex"
}

func (t *tab) vietnameseTone() string {
	if t.str("vietnamese.tone_style", "") == "classic" {
		return "classic"
	}
	return "modern"
}

// setVietnamese writes both members, as the React page wrote the resolved pair.
func (t *tab) setVietnamese(method, tone string) {
	t.st.SetMany(map[string]any{"vietnamese.input_method": method, "vietnamese.tone_style": tone})
}

// modes are the input languages this edition lists: Chinese and the non-Chinese schemes in it.
func (t *tab) modes() []string {
	modes := []string{"chinese"}
	for _, m := range nonChineseSchemes {
		if t.h.inEdition(m) {
			modes = append(modes, m)
		}
	}
	return modes
}

// setScheme changes the scheme and starts downloading what it needs, without waiting for the download.
func (t *tab) setScheme(patch map[string]any) {
	t.st.SetMany(patch)
	if s, ok := patch["scheme"].(string); ok {
		t.packs.Ensure(packForScheme(s))
	}
}

func (t *tab) languageRow(cx *core.Scope) core.Node {
	var options []ui.Option[string]
	var unsupported []string
	for _, m := range t.modes() {
		opt := ui.Option[string]{Value: m, Label: modeLabel(cx, m), TestID: "mode-" + m}
		if m != "chinese" && !t.h.supports(m) {
			unsupported = append(unsupported, m)
			opt.Disabled = func() bool { return true }
		}
		options = append(options, opt)
	}
	status := func() string {
		scheme := t.scheme()
		if !isChinese(scheme) && slices.Contains(unsupported, scheme) {
			return locales.UnsupportedFallback(cx, modeLabel(cx, scheme), schemeTitle(cx, t.h.fallbackChinese(t.lastChinese())))
		}
		if len(unsupported) > 0 {
			labels := make([]string, len(unsupported))
			for i, m := range unsupported {
				labels[i] = modeLabel(cx, m)
			}
			return locales.UnsupportedModes(cx, join(cx, labels))
		}
		return ""
	}
	return selectrow.Row[string]{Title: locales.InputLanguage(cx), Status: status, Options: options, TestID: "input-language",
		Value: func() string {
			if s := t.scheme(); !isChinese(s) {
				return s
			}
			return "chinese"
		},
		OnChange: func(mode string) {
			scheme := t.scheme()
			if mode == "chinese" {
				t.setScheme(map[string]any{"scheme": t.h.fallbackChinese(t.lastChinese())})
				return
			}
			last := t.lastChinese()
			if isChinese(scheme) {
				last = scheme
			}
			patch := map[string]any{"scheme": mode, "last_chinese_scheme": nil}
			if last != "" {
				patch["last_chinese_scheme"] = last
			}
			t.setScheme(patch)
		},
		Disabled: t.notReady,
	}
}

// listedChinese are the Chinese schemes this edition has; the ones the host does not offer show disabled.
func (t *tab) listedChinese() []string {
	var out []string
	for _, s := range chineseSchemes {
		if t.h.inEdition(s) {
			out = append(out, s)
		}
	}
	return out
}

func (t *tab) chineseRow(cx *core.Scope) core.Node {
	listed := t.listedChinese()
	var options []ui.Option[string]
	var unsupported []string
	for _, s := range listed {
		opt := ui.Option[string]{Value: s, Label: schemeTitle(cx, s), TestID: "chinese-" + s}
		if !t.h.supports(s) {
			unsupported = append(unsupported, schemeTitle(cx, s))
			opt.Disabled = func() bool { return true }
		}
		options = append(options, opt)
	}
	// The value the core runs: the document's Chinese scheme, else, for a document from another edition, its fallback.
	value := func() string {
		scheme := t.scheme()
		if isChinese(scheme) {
			return scheme
		}
		if t.h.edition != nil && !slices.Contains(t.h.edition.InputSchemes, scheme) {
			return t.h.fallbackChinese(t.lastChinese())
		}
		return Quanpin
	}
	status := func() string {
		note := ""
		if len(unsupported) > 0 {
			note = locales.UnsupportedModes(cx, join(cx, unsupported))
		}
		v := value()
		if t.h.supports(v) {
			return note
		}
		fallback := schemeTitle(cx, t.h.fallbackChinese(t.lastChinese()))
		if note == "" {
			return locales.FallbackOnly(cx, fallback)
		}
		return locales.FallbackAfter(cx, note, fallback)
	}
	return selectrow.Row[string]{Title: locales.ChineseScheme(cx), Status: status, Options: options, TestID: "chinese-scheme",
		Value:    value,
		OnChange: func(s string) { t.setScheme(map[string]any{"scheme": s, "last_chinese_scheme": s}) },
		Disabled: t.notReady,
	}
}

func (t *tab) shuangpinRow(cx *core.Scope) core.Node {
	editable := t.letterEditable()
	// The custom table is listed where the host can edit it, and where the document already uses it, then disabled, so the select still shows the scheme in use. The row rebuilds only when that changes, so a save or an outside write never closes an open select.
	listCustom := core.NewMemo(cx, func() bool { return editable || t.str("shuangpin_profile", "xiaohe") == "custom" })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		options := shuangpinProfiles(cx)
		if listCustom.Get() {
			opt := ui.Option[string]{Value: "custom", Label: locales.ProfileCustom(cx), TestID: "profile-custom"}
			if !editable {
				opt.Disabled = func() bool { return true }
			}
			options = append(options, opt)
		}
		return selectrow.Row[string]{Title: locales.ShuangpinProfile(cx), Options: options, TestID: "shuangpin-profile",
			Value: func() string { return t.str("shuangpin_profile", "xiaohe") },
			OnChange: func(v string) {
				// Choosing the custom table opens the editor; only a usable table saved there switches to it.
				if v == "custom" {
					t.view.Set(viewLetter)
					return
				}
				t.st.Set("shuangpin_profile", v)
			},
			Disabled: t.notReady,
		}
	})
}
