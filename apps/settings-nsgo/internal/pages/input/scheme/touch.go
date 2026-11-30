package scheme

import (
	"slices"
)

// Touch keyboard schemes, client-core's TouchKeyboardScheme names, in picker order (TouchKeyboardScheme::ALL); schemes are appended, never reordered.
var allTouchSchemes = []string{
	"quanpin", "nine_key", "xiaohe", "ziranma", "microsoft", "shoudao", "wubi", "japanese_nine_key", "japanese",
	"handwriting", "korean", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke", "zhuyin_nine_key",
	"fourteen_key", "nine_key_shuangpin", "eighteen_key", "cantonese_shuangpin",
}

// legacyTouchSchemes is what a document without a list shows (TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED): every scheme but the language keyboards added later. New installs get an explicit list from client-core.
var legacyTouchSchemes = func() []string {
	later := []string{"cantonese", "zhuyin", "vietnamese", "tibetan", "stroke", "zhuyin_nine_key", "nine_key_shuangpin",
		"fourteen_key", "eighteen_key", "cantonese_shuangpin"}
	var out []string
	for _, s := range allTouchSchemes {
		if !slices.Contains(later, s) {
			out = append(out, s)
		}
	}
	return out
}()

// touchInputScheme is the input scheme behind a touch keyboard, "" for handwriting, which the platform recognizer reads (client-core's Edition::offers_touch_scheme).
func touchInputScheme(t string) string {
	switch t {
	case "handwriting":
		return ""
	case "quanpin", "nine_key", "nine_key_shuangpin", "fourteen_key", "eighteen_key":
		return Quanpin
	case "xiaohe", "ziranma", "microsoft", "shoudao":
		return Shuangpin
	case "japanese", "japanese_nine_key":
		return Japanese
	case "zhuyin_nine_key":
		return Zhuyin
	case "cantonese_shuangpin":
		return Cantonese
	}
	return t
}

// touchDoc is what the touch scheme rules read of the preferences.
type touchDoc struct {
	scheme, lastChinese, shuangpinProfile, layout string
	enabled                                       []string // nil when the document has no list
	selected                                      string
}

func (d touchDoc) enabledList() []string {
	if d.enabled == nil {
		return legacyTouchSchemes
	}
	return d.enabled
}

// touchSchemeOf is the touch scheme of the document's scheme; the language schemes without their own keyboard fall back to the remembered Chinese scheme's, else quanpin.
func touchSchemeOf(d touchDoc, scheme string) string {
	switch scheme {
	case Shuangpin:
		if d.shuangpinProfile == "custom" || d.shuangpinProfile == "smart_abc" || d.shuangpinProfile == "" {
			return "xiaohe"
		}
		return d.shuangpinProfile
	case Quanpin, Wubi, Japanese, Korean:
		return scheme
	case Cantonese, Zhuyin, Vietnamese, Tibetan, Stroke:
		if r := d.lastChinese; r == Quanpin || r == Shuangpin || r == Wubi {
			return touchSchemeOf(d, r)
		}
	}
	return "quanpin"
}

// inferredTouchScheme is the touch keyboard the document shows (inferredTouchKeyboardScheme). handwritingScheme is what handwriting writes into scheme: the edition's default scheme.
func inferredTouchScheme(d touchDoc, handwritingScheme string) string {
	enabled := d.enabledList()
	if d.selected != "" && slices.Contains(enabled, d.selected) {
		return d.selected
	}
	s := d.scheme
	if s == Zhuyin && d.layout == "nine_key" && slices.Contains(enabled, "zhuyin_nine_key") {
		return "zhuyin_nine_key"
	}
	if (s == Cantonese || s == Zhuyin || s == Vietnamese || s == Tibetan || s == Stroke) && slices.Contains(enabled, s) {
		return s
	}
	inferred := touchSchemeOf(d, s)
	switch {
	case d.layout == "handwriting" && s == handwritingScheme:
		inferred = "handwriting"
	case d.layout == "nine_key" && s != Korean:
		if s == Japanese {
			inferred = "japanese_nine_key"
		} else {
			inferred = "nine_key"
		}
	case d.layout == "nine_key_shuangpin" && s == Quanpin:
		inferred = "nine_key_shuangpin"
	case d.layout == "fourteen_key" && s == Quanpin:
		inferred = "fourteen_key"
	case d.layout == "eighteen_key" && s == Quanpin:
		inferred = "eighteen_key"
	}
	if slices.Contains(enabled, inferred) {
		return inferred
	}
	if len(enabled) > 0 {
		return enabled[0]
	}
	return "quanpin"
}

// rememberedChinese is the Chinese scheme to return to after a non-Chinese one.
func rememberedChinese(d touchDoc) string {
	if isChinese(d.scheme) {
		return d.scheme
	}
	return d.lastChinese
}

// selectTouchScheme is the preferences patch of choosing touch keyboard t with the list enabled (selectTouchKeyboardScheme).
func selectTouchScheme(d touchDoc, t string, enabled []string, handwritingScheme string) map[string]any {
	patch := map[string]any{"touch_keyboard_schemes": map[string]any{"enabled": anyList(enabled), "selected": t}}
	set := func(scheme, last, layout string) map[string]any {
		patch["scheme"] = scheme
		if last == "" {
			patch["last_chinese_scheme"] = nil
		} else {
			patch["last_chinese_scheme"] = last
		}
		patch["touch_keyboard_layout"] = layout
		return patch
	}
	switch t {
	case "nine_key_shuangpin":
		return set(Quanpin, Quanpin, "nine_key_shuangpin")
	case "xiaohe", "ziranma", "microsoft", "shoudao":
		patch["shuangpin_profile"] = t
		return set(Shuangpin, Shuangpin, "twenty_six_key")
	case "japanese", "japanese_nine_key":
		layout := "twenty_six_key"
		if t == "japanese_nine_key" {
			layout = "nine_key"
		}
		return set(Japanese, rememberedChinese(d), layout)
	case "korean", "vietnamese", "tibetan":
		return set(t, rememberedChinese(d), "twenty_six_key")
	case "zhuyin_nine_key":
		return set(Zhuyin, Zhuyin, "nine_key")
	case "cantonese", "zhuyin", "stroke":
		return set(t, t, "twenty_six_key")
	case "cantonese_shuangpin":
		return set(Cantonese, Cantonese, "twenty_six_key")
	case "wubi":
		return set(Wubi, Wubi, "twenty_six_key")
	case "handwriting":
		if handwritingScheme != Quanpin {
			last := rememberedChinese(d)
			if isChinese(handwritingScheme) {
				last = handwritingScheme
			}
			return set(handwritingScheme, last, "handwriting")
		}
		return set(Quanpin, Quanpin, "handwriting")
	case "nine_key", "fourteen_key", "eighteen_key":
		return set(Quanpin, Quanpin, t)
	}
	return set(Quanpin, Quanpin, "twenty_six_key")
}

// toggleTouchScheme is the patch of showing or hiding t, keeping one shown and a valid selection (updateTouchKeyboardSchemeEnabled); nil when it would hide the last one.
func toggleTouchScheme(d touchDoc, t string, on bool, handwritingScheme string) map[string]any {
	visible := slices.Clone(d.enabledList())
	if on {
		if !slices.Contains(visible, t) {
			visible = append(visible, t)
		}
	} else {
		visible = slices.DeleteFunc(visible, func(s string) bool { return s == t })
	}
	if len(visible) == 0 {
		return nil
	}
	var ordered []string
	for _, s := range allTouchSchemes {
		if slices.Contains(visible, s) {
			ordered = append(ordered, s)
		}
	}
	current := inferredTouchScheme(d, handwritingScheme)
	selected := current
	if !slices.Contains(visible, current) {
		selected = ordered[0]
	}
	return selectTouchScheme(d, selected, ordered, handwritingScheme)
}

// chooseTouchScheme is the patch of making t the current keyboard; it must be shown.
func chooseTouchScheme(d touchDoc, t string, handwritingScheme string) map[string]any {
	return selectTouchScheme(d, t, d.enabledList(), handwritingScheme)
}

// offeredTouchSchemes are the touch keyboards this host and edition offer: the language keyboards only where the host offers their scheme, and nothing outside the edition (handwriting only where it offers handwriting).
func offeredTouchSchemes(h host) []string {
	var out []string
	for _, t := range allTouchSchemes {
		switch t {
		case "cantonese", "cantonese_shuangpin", "zhuyin", "vietnamese", "tibetan", "stroke", "zhuyin_nine_key":
			if !h.supports(touchInputScheme(t)) {
				continue
			}
		}
		if h.edition != nil {
			input := touchInputScheme(t)
			if input == "" && !h.edition.Handwriting {
				continue
			}
			if input != "" && !slices.Contains(h.edition.InputSchemes, input) {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func anyList(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}
