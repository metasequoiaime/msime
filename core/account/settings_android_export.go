package account

import (
	"unicode/utf8"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

func ExportAndroidSettings(p prefs.Preferences, feedback *HostKeyboardFeedback) (map[string]prefs.AccountPreferenceValue, error) {
	settings := make(map[string]prefs.AccountPreferenceValue)
	insertInputSettings(settings, p)
	customSkin := ""
	if p.CustomTheme.Keyboard != nil {
		data, err := sjson.Marshal(p.CustomTheme.Keyboard)
		if err != nil {
			return nil, Invalid
		}
		customSkin = string(data)
	}
	for key, value := range map[string]string{
		"keyboard_layout":              p.TouchKeyboardLayout.String(),
		"global_theme":                 p.GlobalTheme.ID(),
		"custom_theme_base":            p.CustomTheme.Base.ID(),
		"custom_keyboard_skin":         customSkin,
		"custom_candidate_skin":        settingsOptionalString(p.CustomTheme.CandidateSkin),
		"custom_candidate_skin_dark":   settingsOptionalString(p.CustomTheme.CandidateSkinDark),
		"theme":                        p.Theme.String(),
		"number_keypad_order":          p.TouchNumberKeypadOrder.String(),
		"twenty_six_key_number_layout": p.TouchTwentySixKeyNumberLayout.String(),
		"twenty_six_key_style":         p.TouchTwentySixKeyStyle.String(),
		"fourteen_key_style":           p.TouchFourteenKeyStyle.String(),
		"nine_key_style":               p.TouchNineKeyStyle.String(),
		"number_pad_space":             p.TouchNumberPadSpace.String(),
		"nine_key_symbols":             prefs.FormatNineKeySidebarSymbols(p.TouchNineKeySidebarSymbols),
		"nine_key_digit_symbols":       prefs.FormatNineKeySidebarSymbols(p.TouchNineKeyDigitSidebarSymbols),
		"one_handed_side_panel":        p.TouchOneHandedSidePanel.String(),
		"language_key_side":            p.TouchLanguageKeySide.String(),
		"nine_key_swipe":               p.TouchNineKeySwipeDigits.String(),
		"fourteen_key_letter_widths":   p.TouchFourteenKeyLetterWidths.String(),
		"keyboard_skin_light":          settingsOptionalString(p.AndroidKeyboardSkinLight),
		"keyboard_skin_dark":           settingsOptionalString(p.AndroidKeyboardSkinDark),
	} {
		settings["platform.android."+key] = prefs.AccountString(value)
	}
	for key, value := range map[string]int64{"touch_key_spacing_tenths": int64(p.TouchKeySpacingTenths), "touch_row_spacing_tenths": int64(p.TouchRowSpacingTenths), "keyboard_height_adjustment": int64(p.TouchKeyboardHeightAdjustment)} {
		settings["platform.android."+key] = prefs.AccountInteger(value)
	}
	toolbar := p.TouchToolbar
	for key, value := range map[string]bool{
		"voice_shortcut":          p.TouchVoiceShortcut,
		"shuangpin_key_hints":     p.TouchShuangpinKeyHints,
		"quanpin_shift":           p.TouchQuanpinShift,
		"number_row":              p.TouchNumberRow,
		"twenty_six_symbol_first": p.TouchTwentySixSymbolFirst,
		"toolbar_layout":          toolbar.Layout,
		"toolbar_emoji":           toolbar.Emoji,
		"toolbar_clipboard":       toolbar.Clipboard,
		"toolbar_skin":            toolbar.Skin,
		"toolbar_ai":              toolbar.AI,
		"toolbar_character_set":   toolbar.CharacterSet,
		"toolbar_fullwidth":       toolbar.Fullwidth,
		"toolbar_punctuation":     toolbar.Punctuation,
	} {
		settings["platform.android."+key] = prefs.AccountBoolean(value)
	}
	if feedback != nil {
		settings[AndroidFeedbackKeys[0]] = prefs.AccountBoolean(feedback.SoundEnabled)
		settings[AndroidFeedbackKeys[1]] = prefs.AccountBoolean(feedback.HapticsEnabled)
		settings[AndroidFeedbackKeys[2]] = prefs.AccountString(feedback.HapticStrength)
	}
	if utf8.RuneCountInString(p.Plugins.KeySound.Pack) <= 64 {
		settings["platform.android.key_sound_pack"] = prefs.AccountString(p.Plugins.KeySound.Pack)
	}
	if utf8.RuneCountInString(p.VoiceInput.Language) <= 16 {
		settings["platform.android.voice_language"] = prefs.AccountString(p.VoiceInput.Language)
	}
	return settings, nil
}
