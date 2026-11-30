package svc

import (
	"unicode"

	"msime/core/prefs"
	"msime/core/wire"
)

const crossCommitSpacingRequestLimit = 64 * 1024

func init() { addArea("cross_commit_spacing", crossCommitSpacingRegister) }

func crossCommitSpacingRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "cross_commit_spacing", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, crossCommitSpacing)
}

func crossCommitSpacing(r *Request) []byte {
	if len(r.Params) > crossCommitSpacingRequestLimit {
		return Err("invalid spacing buffer", nil)
	}
	var request struct {
		_           Serde                    `serde:"Request,deny_unknown_fields"`
		Config      prefs.CrossCommitSpacing `serde:"config"`
		Application string                   `serde:"application"`
		Context     *struct {
			_         Serde  `serde:"Context"`
			Scheme    uint8  `serde:"scheme"`
			LocalMode string `serde:"local_mode"`
			PluginRow bool   `serde:"plugin_row,default"`
		} `serde:"context,default"`
		Text      string `serde:"text,default"`
		Preceding uint32 `serde:"preceding,default"`
		Secure    bool   `serde:"secure,default"`
		FullWidth bool   `serde:"full_width,default"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("invalid spacing request", nil)
	}
	if !request.Config.Validate() {
		return Err("invalid spacing configuration", nil)
	}
	enabled := !request.Secure && !request.FullWidth && request.Config.EnabledForApplication(request.Application) && crossCommitSpacingContextEnabled(request.Context)
	text := request.Text
	if enabled {
		if preceding, ok := crossCommitSpacingRune(request.Preceding); ok && len(text) > 0 {
			first, _ := runeAtStart(text)
			if crossCommitSpacingBoundary(preceding, first) {
				text = " " + text
			}
		}
	}
	return OK(map[string]any{"enabled": enabled, "text": text})
}

func crossCommitSpacingContextEnabled(context *struct {
	_         Serde  `serde:"Context"`
	Scheme    uint8  `serde:"scheme"`
	LocalMode string `serde:"local_mode"`
	PluginRow bool   `serde:"plugin_row,default"`
}) bool {
	if context == nil || context.PluginRow {
		return false
	}
	if _, ok := prefs.ChineseSchemeOf(prefs.InputScheme(context.Scheme)); !ok {
		return false
	}
	switch context.LocalMode {
	case "none", "quick_phrase", "super_jianpin", "temporary_english", "direct_english":
		return true
	default:
		return false
	}
}

func crossCommitSpacingRune(value uint32) (rune, bool) {
	if value > unicode.MaxRune || value >= 0xD800 && value <= 0xDFFF {
		return 0, false
	}
	return rune(value), true
}

func runeAtStart(value string) (rune, bool) {
	for _, character := range value {
		return character, true
	}
	return 0, false
}

func crossCommitSpacingHan(character rune) bool {
	return character >= 0x3400 && character <= 0x4DBF || character >= 0x4E00 && character <= 0x9FFF || character >= 0xF900 && character <= 0xFAFF || character >= 0x20000 && character <= 0x2FA1F
}

func crossCommitSpacingBoundary(left, right rune) bool {
	leftASCII := left >= '0' && left <= '9' || left >= 'A' && left <= 'Z' || left >= 'a' && left <= 'z'
	rightASCII := right >= '0' && right <= '9' || right >= 'A' && right <= 'Z' || right >= 'a' && right <= 'z'
	return crossCommitSpacingHan(left) && rightASCII || leftASCII && crossCommitSpacingHan(right)
}
