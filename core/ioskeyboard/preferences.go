// Package ioskeyboard 定义 App Group 中供键盘扩展读取的原生偏好契约，不负责宿主读写。
package ioskeyboard

import (
	"msime/core/base/serde"
	"msime/core/theme"
)

const MaxCustomKeyboardSkinBytes = 800_000

type Preferences struct {
	_                              serde.Serde `serde:"IosKeyboardPreferences"`
	InputScheme                    string      `serde:"inputScheme" json:"inputScheme"`
	TraditionalChineseOutput       bool        `serde:"traditionalChineseOutput" json:"traditionalChineseOutput"`
	SoundEnabled                   bool        `serde:"soundEnabled" json:"soundEnabled"`
	HapticsEnabled                 bool        `serde:"hapticsEnabled" json:"hapticsEnabled"`
	HapticStrength                 string      `serde:"hapticStrength" json:"hapticStrength"`
	EnglishSuggestions             bool        `serde:"englishSuggestions" json:"englishSuggestions"`
	CandidatePaletteFollowsDesktop bool        `serde:"candidatePaletteFollowsDesktop" json:"candidatePaletteFollowsDesktop"`
	InlinePreedit                  bool        `serde:"inlinePreedit" json:"inlinePreedit"`
	HapticsAvailable               bool        `serde:"hapticsAvailable" json:"hapticsAvailable"`
	TabletFullKeys                 *bool       `serde:"tabletFullKeys,default" json:"tabletFullKeys,omitzero"`
	TabletSplitKeyboard            *bool       `serde:"tabletSplitKeyboard,default" json:"tabletSplitKeyboard,omitzero"`
	DictionaryLearning             bool        `serde:"dictionaryLearning" json:"dictionaryLearning"`
	GlobalTheme                    string      `serde:"globalTheme" json:"globalTheme"`
	CustomKeyboardSkin             *string     `serde:"customKeyboardSkin" json:"customKeyboardSkin"`
}

func (p Preferences) Clone() Preferences {
	if p.TabletFullKeys != nil {
		value := *p.TabletFullKeys
		p.TabletFullKeys = &value
	}
	if p.TabletSplitKeyboard != nil {
		value := *p.TabletSplitKeyboard
		p.TabletSplitKeyboard = &value
	}
	if p.CustomKeyboardSkin != nil {
		value := *p.CustomKeyboardSkin
		p.CustomKeyboardSkin = &value
	}
	return p
}

func (p Preferences) IsValid() bool {
	switch p.InputScheme {
	case "quanpin", "nineKey", "shuangpin", "ziranma", "microsoft", "shoudao", "wubi", "japaneseNineKey", "japanese", "korean", "handwriting", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke", "fourteenKey", "nineKeyShuangpin", "eighteenKey":
	default:
		return false
	}
	switch p.HapticStrength {
	case "light", "medium", "strong", "system":
	default:
		return false
	}
	if _, valid := theme.FromID(p.GlobalTheme); !valid {
		return false
	}
	if p.CustomKeyboardSkin == nil {
		return true
	}
	if len(*p.CustomKeyboardSkin) > MaxCustomKeyboardSkinBytes {
		return false
	}
	document, err := serde.ParseValue([]byte(*p.CustomKeyboardSkin))
	if err != nil {
		return false
	}
	_, object := document.(map[string]any)
	return object
}
