package account

import (
	"msime/core/base/sjson"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
)

func decodedIOSCustomSkin(value *string, fallback *prefs.TouchKeyboardSkinDesign) *prefs.TouchKeyboardSkinDesign {
	if value != nil {
		if design, err := prefs.DeserializeTouchKeyboardSkinDesign([]byte(*value)); err == nil {
			normalized := design.Normalized()
			return &normalized
		}
	}
	if fallback != nil {
		cloned := fallback.Clone()
		return &cloned
	}
	return nil
}

func iosUnsyncedScheme(scheme string) bool {
	switch scheme {
	case "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke":
		return true
	default:
		return false
	}
}

func LocalIOSAccountPreferences(native ioskeyboard.Preferences, shared prefs.Preferences, fallback *prefs.TouchKeyboardSkinDesign) (map[string]prefs.AccountPreferenceValue, error) {
	if !native.IsValid() {
		return nil, Storage
	}
	settings := make(map[string]prefs.AccountPreferenceValue)
	scheme, profile, layout := "", "", "twenty_six_key"
	switch native.InputScheme {
	case "quanpin":
		scheme = "quanpin"
	case "nineKey":
		scheme = "quanpin"
		layout = "nine_key"
	case "fourteenKey":
		scheme = "quanpin"
		layout = "fourteen_key"
	case "eighteenKey":
		scheme = "quanpin"
		layout = "eighteen_key"
	case "nineKeyShuangpin":
		scheme = "quanpin"
		layout = "nine_key_shuangpin"
	case "handwriting":
		scheme = "quanpin"
		layout = "handwriting"
	case "shuangpin":
		scheme = "shuangpin"
		profile = "xiaohe"
	case "ziranma", "microsoft", "shoudao":
		scheme = "shuangpin"
		profile = native.InputScheme
	case "wubi", "japanese", "korean":
		scheme = native.InputScheme
	case "japaneseNineKey":
		scheme = "japanese"
		layout = "nine_key"
	default:
		if !iosUnsyncedScheme(native.InputScheme) {
			return nil, Storage
		}
	}
	if scheme != "" {
		settings["input.schema"] = prefs.AccountString(scheme)
		if profile != "" {
			settings["input.shuangpin_schema"] = prefs.AccountString(profile)
		}
		if scheme == "wubi" {
			if value, ok := AccountWubiSchema(shared.WubiProfile); ok {
				settings["input.wubi_schema"] = prefs.AccountString(value)
			}
		}
		settings["platform.ios.keyboard_layout"] = prefs.AccountString(layout)
		settings["platform.ios.nine_key"] = prefs.AccountBoolean(layout == "nine_key")
	}
	characterSet := "simplified"
	if native.TraditionalChineseOutput {
		characterSet = "traditional"
	}
	settings["input.character_set"] = prefs.AccountString(characterSet)
	settings["platform.ios.sound_enabled"] = prefs.AccountBoolean(native.SoundEnabled)
	settings["platform.ios.haptics_enabled"] = prefs.AccountBoolean(native.HapticsEnabled)
	settings["platform.ios.haptic_strength"] = prefs.AccountString(native.HapticStrength)
	settings["platform.ios.dictionary_learning"] = prefs.AccountBoolean(shared.Learning)
	settings["input.frequency_mode"] = prefs.AccountString(shared.Frequency.Mode.String())
	settings["input.frequency_trigger_count"] = prefs.AccountInteger(int64(shared.Frequency.TriggerCount))
	settings["input.frequency_linear_step"] = prefs.AccountInteger(int64(shared.Frequency.LinearStep))
	if native.GlobalTheme != "native" {
		settings["platform.ios.global_theme"] = prefs.AccountString(native.GlobalTheme)
	}
	settings["platform.ios.custom_theme_base"] = prefs.AccountString(shared.CustomTheme.Base.ID())
	if design := decodedIOSCustomSkin(native.CustomKeyboardSkin, fallback); design != nil {
		data, err := sjson.Marshal(design)
		if err != nil {
			return nil, Invalid
		}
		settings["platform.ios.custom_keyboard_skin"] = prefs.AccountString(string(data))
	}
	return settings, nil
}
