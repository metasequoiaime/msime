package account

import (
	"runtime"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

// 桌面同步只导出该宿主原有设置页可以修改的字段，避免默认值覆盖别的设备上的选择。
type DesktopHost uint8

const (
	DesktopWindows DesktopHost = iota
	DesktopLinux
	DesktopMacOS
)

func CurrentDesktopHost() DesktopHost {
	switch runtime.GOOS {
	case "windows":
		return DesktopWindows
	case "darwin":
		return DesktopMacOS
	default:
		return DesktopLinux
	}
}

func AccountInputSchema(scheme prefs.InputScheme) (string, bool) {
	switch scheme {
	case prefs.InputSchemeQuanpin, prefs.InputSchemeShuangpin, prefs.InputSchemeWubi, prefs.InputSchemeJapanese, prefs.InputSchemeKorean:
		return scheme.String(), true
	default:
		return "", false
	}
}

func AccountWubiSchema(profile prefs.WubiProfile) (string, bool) {
	switch profile.String() {
	case "wubi86", "wubi98":
		return profile.String(), true
	default:
		return "", false
	}
}

func accountShuangpinSchema(profile prefs.ShuangpinProfile) (string, bool) {
	switch profile.String() {
	case "xiaohe", "ziranma", "shoudao", "microsoft":
		return profile.String(), true
	default:
		return "", false
	}
}

func ExportDesktopSettings(preferences prefs.Preferences) map[string]prefs.AccountPreferenceValue {
	return ExportDesktopSettingsFor(CurrentDesktopHost(), preferences)
}

func ExportDesktopSettingsFor(host DesktopHost, p prefs.Preferences) map[string]prefs.AccountPreferenceValue {
	settings := make(map[string]prefs.AccountPreferenceValue)
	insertInputSettings(settings, p)
	settings["sentence_association.grammar_model"] = prefs.AccountString(p.SentenceAssociation.GrammarModel.String())
	settings["plugins.plugin_order"] = prefs.AccountString(settingsStringList(p.Plugins.PluginOrder))
	if host == DesktopLinux || host == DesktopMacOS {
		for key, value := range map[string]bool{
			"mixed_input.quick_phrase":           p.MixedInput.QuickPhrase,
			"mixed_input.quick_phrase_frequency": p.MixedInput.QuickPhraseFrequency,
			"local_modes.symbol":                 p.LocalModes.Symbol,
			"local_modes.date_time_menu":         p.LocalModes.DateTimeMenu,
			"second_third_candidate.enabled":     p.SecondThirdCandidate.Enabled,
			"translation.ai":                     p.TranslationAI,
		} {
			settings[key] = prefs.AccountBoolean(value)
		}
		settings["second_third_candidate.keys"] = prefs.AccountString(p.SecondThirdCandidate.Keys.String())
	}
	if host == DesktopMacOS {
		insertMacOSCandidateSettings(settings, p)
	}
	return settings
}

func insertInputSettings(settings map[string]prefs.AccountPreferenceValue, p prefs.Preferences) {
	if value, ok := AccountInputSchema(p.Scheme); ok {
		settings["input.schema"] = prefs.AccountString(value)
	}
	characterSet := "simplified"
	if p.TraditionalChineseOutput {
		characterSet = "traditional"
	}
	settings["input.character_set"] = prefs.AccountString(characterSet)
	settings["input.traditional_variant"] = prefs.AccountString(p.TraditionalChineseVariant.String())
	if value, ok := accountShuangpinSchema(p.ShuangpinProfile); ok {
		settings["input.shuangpin_schema"] = prefs.AccountString(value)
	}
	if p.Scheme == prefs.InputSchemeWubi {
		if value, ok := AccountWubiSchema(p.WubiProfile); ok {
			settings["input.wubi_schema"] = prefs.AccountString(value)
		}
	}
	for key, value := range map[string]string{
		"input.frequency_mode": p.Frequency.Mode.String(),
		"input.quote_style":    p.QuoteStyle.String(),
		"input.bracket_style":  p.BracketStyle.String(),
	} {
		settings[key] = prefs.AccountString(value)
	}
	settings["input.frequency_trigger_count"] = prefs.AccountInteger(int64(p.Frequency.TriggerCount))
	settings["input.frequency_linear_step"] = prefs.AccountInteger(int64(p.Frequency.LinearStep))
	for key, value := range map[string]bool{
		"input.learning":                    p.Learning,
		"input.chinese_punctuation":         p.ChinesePunctuation,
		"input.smart_punctuation":           p.SmartPunctuation,
		"input.paired_punctuation":          p.PairedPunctuation,
		"input.enumeration_comma_backslash": p.EnumerationCommaBackslash,
		"input.enumeration_comma_slash":     p.EnumerationCommaSlash,
		"input.wubi_code_hint":              p.WubiCodeHint,
		"input.wubi_auto_commit_unique":     p.WubiAutoCommitUnique,
		"input.wubi_fifth_code_top_commit":  p.WubiFifthCodeTopCommit,
	} {
		settings[key] = prefs.AccountBoolean(value)
	}
}

func settingsOptionalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func settingsOptionalByte(value *uint8) int64 {
	if value == nil {
		return -1
	}
	return int64(*value)
}

func settingsStringList(value []string) string {
	encoded, err := sjson.Marshal(value)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

func insertMacOSCandidateSettings(settings map[string]prefs.AccountPreferenceValue, p prefs.Preferences) {
	colors := p.CustomTheme.CandidateColors
	for key, value := range map[string]string{
		"global_theme":                  p.GlobalTheme.ID(),
		"custom_theme_base":             p.CustomTheme.Base.ID(),
		"custom_candidate_skin":         settingsOptionalString(p.CustomTheme.CandidateSkin),
		"custom_candidate_skin_dark":    settingsOptionalString(p.CustomTheme.CandidateSkinDark),
		"candidate_theme":               p.CandidateTheme.String(),
		"candidate_layout":              p.CandidateLayout.String(),
		"candidate_preedit_style":       p.CandidatePreeditStyle.String(),
		"candidate_count_mode":          p.CandidateCountMode.String(),
		"candidate_font_weight":         p.CandidateFontWeight.String(),
		"candidate_font_family":         p.CandidateFontFamily,
		"candidate_english_font":        settingsOptionalString(p.CandidateEnglishFont),
		"candidate_fallback_fonts":      settingsStringList(p.CandidateFallbackFonts),
		"candidate_color_text":          settingsOptionalString(colors.Text),
		"candidate_color_accent":        settingsOptionalString(colors.Accent),
		"candidate_color_selected":      settingsOptionalString(colors.Selected),
		"candidate_color_selected_text": settingsOptionalString(colors.SelectedText),
		"candidate_color_hover":         settingsOptionalString(colors.Hover),
		"candidate_color_surface":       settingsOptionalString(colors.Surface),
	} {
		settings["platform.macos."+key] = prefs.AccountString(value)
	}
	panelStyle := int64(0)
	if p.CandidateLayout == prefs.CandidateLayoutVertical {
		panelStyle = 1
	}
	for key, value := range map[string]int64{
		"candidate_panel_style":             panelStyle,
		"candidate_page_size":               int64(p.CandidatePageSize),
		"candidate_font_size":               int64(p.CandidateFontSize),
		"candidate_max_width":               int64(p.CandidateMaxWidth),
		"candidate_columns":                 int64(p.CandidateColumns),
		"candidate_preedit_font_size":       int64(p.CandidatePreeditFontSize),
		"candidate_translation_font_size":   settingsOptionalByte(p.CandidateTranslationFontSize),
		"candidate_scale_percent":           int64(p.CandidateScalePercent),
		"candidate_opacity_percent":         int64(p.CandidateOpacityPercent),
		"candidate_corner_radius":           settingsOptionalByte(p.CandidateCornerRadius),
		"candidate_padding":                 settingsOptionalByte(p.CandidatePadding),
		"candidate_padding_horizontal":      settingsOptionalByte(p.CandidatePaddingHorizontal),
		"candidate_padding_vertical":        settingsOptionalByte(p.CandidatePaddingVertical),
		"candidate_item_padding_horizontal": settingsOptionalByte(p.CandidateItemPaddingHorizontal),
		"candidate_item_padding_vertical":   settingsOptionalByte(p.CandidateItemPaddingVertical),
		"candidate_item_corner_radius":      settingsOptionalByte(p.CandidateItemCornerRadius),
		"candidate_item_spacing":            settingsOptionalByte(p.CandidateItemSpacing),
	} {
		settings["platform.macos."+key] = prefs.AccountInteger(value)
	}
	for key, value := range map[string]bool{
		"candidate_window_fit_content": p.CandidateWindowFitContent,
		"candidate_follow_cursor":      p.CandidateFollowCursor,
		"show_candidate_page_number":   p.ShowCandidatePageNumber,
		"show_candidate_status":        p.ShowCandidateStatus,
		"show_app_logo":                p.ShowAppLogo,
		"expand_candidates":            p.ExpandCandidates,
		"show_candidate_expand_button": p.ShowCandidateExpandButton,
	} {
		settings["platform.macos."+key] = prefs.AccountBoolean(value)
	}
}
