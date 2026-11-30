package account

import (
	"slices"
	"strings"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/theme"
)

var HarmonyFeedbackKeys = [3]string{
	"platform.harmony.sound_enabled",
	"platform.harmony.haptics_enabled",
	"platform.harmony.haptic_strength",
}

const harmonyKeyboardLayoutKey = "platform.harmony.keyboard_layout"
const harmonyGlobalThemeKey = "platform.harmony.global_theme"
const harmonyCustomThemeBaseKey = "platform.harmony.custom_theme_base"
const harmonyCustomKeyboardSkinKey = "platform.harmony.custom_keyboard_skin"
const harmonyCustomCandidateSkinKey = "platform.harmony.custom_candidate_skin"
const harmonyCustomCandidateSkinDarkKey = "platform.harmony.custom_candidate_skin_dark"
const harmonyThemeKey = "platform.harmony.theme"
const harmonyKeySpacingKey = "platform.harmony.touch_key_spacing_tenths"
const harmonyRowSpacingKey = "platform.harmony.touch_row_spacing_tenths"
const harmonyHeightAdjustmentKey = "platform.harmony.keyboard_height_adjustment"
const harmonyVoiceShortcutKey = "platform.harmony.voice_shortcut"
const harmonyNumberKeypadOrderKey = "platform.harmony.number_keypad_order"
const harmonyNumberLayoutKey = "platform.harmony.twenty_six_key_number_layout"
const harmonyShuangpinHintsKey = "platform.harmony.shuangpin_key_hints"
const harmonyQuanpinShiftKey = "platform.harmony.quanpin_shift"
const harmonyTwentySixStyleKey = "platform.harmony.twenty_six_key_style"
const harmonyFourteenStyleKey = "platform.harmony.fourteen_key_style"
const harmonyNineStyleKey = "platform.harmony.nine_key_style"
const harmonyNumberRowKey = "platform.harmony.number_row"
const harmonySymbolFirstKey = "platform.harmony.twenty_six_symbol_first"
const harmonyNumberPadSpaceKey = "platform.harmony.number_pad_space"
const harmonyNineSymbolsKey = "platform.harmony.nine_key_symbols"
const harmonyNineDigitSymbolsKey = "platform.harmony.nine_key_digit_symbols"
const harmonyOneHandedPanelKey = "platform.harmony.one_handed_side_panel"
const harmonyLanguageKeySideKey = "platform.harmony.language_key_side"
const harmonyNineSwipeKey = "platform.harmony.nine_key_swipe"
const harmonySplitKeyboardKey = "platform.harmony.split_keyboard"

func ExportHarmonySettings(p prefs.Preferences, feedback *HostKeyboardFeedback) (map[string]prefs.AccountPreferenceValue, error) {
	settings := make(map[string]prefs.AccountPreferenceValue)
	insertInputSettings(settings, p)
	settings["local_modes.symbol"] = prefs.AccountBoolean(p.LocalModes.Symbol)
	settings["local_modes.date_time_menu"] = prefs.AccountBoolean(p.LocalModes.DateTimeMenu)
	settings["second_third_candidate.enabled"] = prefs.AccountBoolean(p.SecondThirdCandidate.Enabled)
	settings["second_third_candidate.keys"] = prefs.AccountString("semicolon_quote")
	settings[harmonySplitKeyboardKey] = prefs.AccountBoolean(p.TouchKeyboardSplit)

	if p.TouchKeyboardLayout != prefs.TouchLayoutFourteenKey {
		settings[harmonyKeyboardLayoutKey] = prefs.AccountString(p.TouchKeyboardLayout.String())
	}
	globalTheme := p.GlobalTheme.ID()
	if !p.GlobalTheme.IsOfferedOn(hostplatform.Harmony) {
		globalTheme = "system"
	}
	customSkin := ""
	if p.CustomTheme.Keyboard != nil {
		data, err := sjson.Marshal(p.CustomTheme.Keyboard)
		if err != nil {
			return nil, Invalid
		}
		customSkin = string(data)
	}
	for key, value := range map[string]string{
		harmonyGlobalThemeKey:             globalTheme,
		harmonyCustomThemeBaseKey:         p.CustomTheme.Base.ID(),
		harmonyCustomKeyboardSkinKey:      customSkin,
		harmonyCustomCandidateSkinKey:     optionalAccountString(p.CustomTheme.CandidateSkin),
		harmonyCustomCandidateSkinDarkKey: optionalAccountString(p.CustomTheme.CandidateSkinDark),
		harmonyThemeKey:                   p.Theme.String(),
		harmonyNumberKeypadOrderKey:       p.TouchNumberKeypadOrder.String(),
		harmonyNumberLayoutKey:            p.TouchTwentySixKeyNumberLayout.String(),
		harmonyTwentySixStyleKey:          p.TouchTwentySixKeyStyle.String(),
		harmonyFourteenStyleKey:           p.TouchFourteenKeyStyle.String(),
		harmonyNineStyleKey:               p.TouchNineKeyStyle.String(),
		harmonyNumberPadSpaceKey:          p.TouchNumberPadSpace.String(),
		harmonyNineSymbolsKey:             prefs.FormatNineKeySidebarSymbols(p.TouchNineKeySidebarSymbols),
		harmonyNineDigitSymbolsKey:        prefs.FormatNineKeySidebarSymbols(p.TouchNineKeyDigitSidebarSymbols),
		harmonyOneHandedPanelKey:          p.TouchOneHandedSidePanel.String(),
		harmonyLanguageKeySideKey:         p.TouchLanguageKeySide.String(),
		harmonyNineSwipeKey:               p.TouchNineKeySwipeDigits.String(),
	} {
		settings[key] = prefs.AccountString(value)
	}
	for key, value := range map[string]int64{
		harmonyKeySpacingKey:       int64(p.TouchKeySpacingTenths),
		harmonyRowSpacingKey:       int64(p.TouchRowSpacingTenths),
		harmonyHeightAdjustmentKey: int64(p.TouchKeyboardHeightAdjustment),
	} {
		settings[key] = prefs.AccountInteger(value)
	}
	for key, value := range map[string]bool{
		harmonyVoiceShortcutKey:  p.TouchVoiceShortcut,
		harmonyShuangpinHintsKey: p.TouchShuangpinKeyHints,
		harmonyQuanpinShiftKey:   p.TouchQuanpinShift,
		harmonyNumberRowKey:      p.TouchNumberRow,
		harmonySymbolFirstKey:    p.TouchTwentySixSymbolFirst,
	} {
		settings[key] = prefs.AccountBoolean(value)
	}
	if feedback != nil {
		settings[HarmonyFeedbackKeys[0]] = prefs.AccountBoolean(feedback.SoundEnabled)
		settings[HarmonyFeedbackKeys[1]] = prefs.AccountBoolean(feedback.HapticsEnabled)
		settings[HarmonyFeedbackKeys[2]] = prefs.AccountString(feedback.HapticStrength)
	}
	return settings, nil
}

type HarmonySettingsApplied struct {
	Preferences prefs.Preferences
	Feedback    *HostKeyboardFeedback
	Skipped     []string
}

func ApplyHarmonySettings(local prefs.Preferences, cloud Preferences, schema PreferenceSchema, feedback *HostKeyboardFeedback) (HarmonySettingsApplied, error) {
	if err := ValidatePreferenceSchema(schema); err != nil {
		return HarmonySettingsApplied{}, err
	}
	if err := validateCloudSettings(cloud, schema); err != nil {
		return HarmonySettingsApplied{}, err
	}
	a := settingsApplier{values: cloud.Settings, schema: schema, preferences: local, skipped: []string{}}
	applyInputSettings(&a)
	a.boolean("local_modes.symbol", func(p *prefs.Preferences, value bool) { p.LocalModes.Symbol = value })
	a.boolean("local_modes.date_time_menu", func(p *prefs.Preferences, value bool) { p.LocalModes.DateTimeMenu = value })
	a.boolean("second_third_candidate.enabled", func(p *prefs.Preferences, value bool) { p.SecondThirdCandidate.Enabled = value })
	a.string("second_third_candidate.keys", func(p *prefs.Preferences, value string) bool {
		if value != "semicolon_quote" {
			return false
		}
		p.SecondThirdCandidate.Keys = prefs.SecondThirdSemicolonQuote
		return true
	})
	a.boolean(harmonySplitKeyboardKey, func(p *prefs.Preferences, value bool) { p.TouchKeyboardSplit = value })
	a.string(harmonyKeyboardLayoutKey, func(p *prefs.Preferences, value string) bool {
		if p.TouchKeyboardLayout == prefs.TouchLayoutFourteenKey {
			return true
		}
		next, ok := prefs.ParseTouchKeyboardLayout(value)
		if ok {
			p.TouchKeyboardLayout = next
		}
		return ok
	})
	a.string(harmonyGlobalThemeKey, func(p *prefs.Preferences, value string) bool {
		next, ok := theme.FromID(value)
		if !ok || !next.IsOfferedOn(hostplatform.Harmony) {
			return false
		}
		p.GlobalTheme = next
		return true
	})
	a.string(harmonyCustomThemeBaseKey, func(p *prefs.Preferences, value string) bool {
		next, ok := theme.FromID(value)
		if !ok || !next.IsBase() {
			return false
		}
		p.CustomTheme.Base = next
		return true
	})
	a.string(harmonyCustomKeyboardSkinKey, func(p *prefs.Preferences, value string) bool {
		if value == "" {
			p.CustomTheme.Keyboard = nil
			return true
		}
		design, err := prefs.DeserializeTouchKeyboardSkinDesign([]byte(value))
		if err != nil {
			return false
		}
		p.CustomTheme.Keyboard = &design
		return true
	})
	for _, key := range []string{harmonyCustomCandidateSkinKey, harmonyCustomCandidateSkinDarkKey} {
		key := key
		a.string(key, func(p *prefs.Preferences, value string) bool {
			if value != "" && !theme.IsSelectableID(value) {
				return false
			}
			var next *string
			if value != "" {
				next = &value
			}
			if key == harmonyCustomCandidateSkinDarkKey {
				p.CustomTheme.CandidateSkinDark = next
			} else {
				p.CustomTheme.CandidateSkin = next
			}
			return true
		})
	}
	a.string(harmonyThemeKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseThemeMode(value)
		if ok {
			p.Theme = next
		}
		return ok
	})
	for _, item := range []struct {
		key string
		set func(*prefs.Preferences, int64) bool
	}{
		{harmonyKeySpacingKey, func(p *prefs.Preferences, value int64) bool {
			if value < 0 || value > 255 {
				return false
			}
			p.TouchKeySpacingTenths = uint8(value)
			return true
		}},
		{harmonyRowSpacingKey, func(p *prefs.Preferences, value int64) bool {
			if value < 0 || value > 255 {
				return false
			}
			p.TouchRowSpacingTenths = uint8(value)
			return true
		}},
		{harmonyHeightAdjustmentKey, func(p *prefs.Preferences, value int64) bool {
			if value < -128 || value > 127 {
				return false
			}
			p.TouchKeyboardHeightAdjustment = int8(value)
			return true
		}},
	} {
		a.integer(item.key, item.set)
	}
	a.boolean(harmonyVoiceShortcutKey, func(p *prefs.Preferences, value bool) { p.TouchVoiceShortcut = value })
	a.string(harmonyNumberKeypadOrderKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseNumberKeypadOrder(value)
		if ok {
			p.TouchNumberKeypadOrder = next
		}
		return ok
	})
	a.string(harmonyNumberLayoutKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTwentySixKeyNumberLayout(value)
		if ok {
			p.TouchTwentySixKeyNumberLayout = next
		}
		return ok
	})
	a.boolean(harmonyShuangpinHintsKey, func(p *prefs.Preferences, value bool) { p.TouchShuangpinKeyHints = value })
	a.boolean(harmonyQuanpinShiftKey, func(p *prefs.Preferences, value bool) { p.TouchQuanpinShift = value })
	a.string(harmonyTwentySixStyleKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchTwentySixKeyStyle(value)
		if ok {
			p.TouchTwentySixKeyStyle = next
		}
		return ok
	})
	a.string(harmonyFourteenStyleKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchFourteenKeyStyle(value)
		if ok {
			p.TouchFourteenKeyStyle = next
		}
		return ok
	})
	a.string(harmonyNineStyleKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchNineKeyStyle(value)
		if ok {
			p.TouchNineKeyStyle = next
		}
		return ok
	})
	a.boolean(harmonyNumberRowKey, func(p *prefs.Preferences, value bool) { p.TouchNumberRow = value })
	a.boolean(harmonySymbolFirstKey, func(p *prefs.Preferences, value bool) { p.TouchTwentySixSymbolFirst = value })
	a.string(harmonyNumberPadSpaceKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchNumberPadSpace(value)
		if ok {
			p.TouchNumberPadSpace = next
		}
		return ok
	})
	for _, key := range []string{harmonyNineSymbolsKey, harmonyNineDigitSymbolsKey} {
		key := key
		a.string(key, func(p *prefs.Preferences, value string) bool {
			symbols := prefs.ParseNineKeySidebarSymbols(value)
			if strings.TrimSpace(value) != "" && len(symbols) == 0 {
				return false
			}
			if key == harmonyNineSymbolsKey {
				p.TouchNineKeySidebarSymbols = symbols
			} else {
				p.TouchNineKeyDigitSidebarSymbols = symbols
			}
			return true
		})
	}
	a.string(harmonyOneHandedPanelKey, func(p *prefs.Preferences, value string) bool {
		p.TouchOneHandedSidePanel = prefs.TouchOneHandedSidePanelFromWire(value)
		return true
	})
	a.string(harmonyLanguageKeySideKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchLanguageKeySide(value)
		if ok {
			p.TouchLanguageKeySide = next
		}
		return ok
	})
	a.string(harmonyNineSwipeKey, func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchNineKeySwipeDigits(value)
		if ok {
			p.TouchNineKeySwipeDigits = next
		}
		return ok
	})
	var appliedFeedback *HostKeyboardFeedback
	if NeedsHarmonyFeedback(cloud, schema) && feedback != nil {
		cloned := *feedback
		appliedFeedback = &cloned
	}
	for index, key := range HarmonyFeedbackKeys {
		value, present := cloud.Settings[key]
		if !present {
			continue
		}
		if index < 2 {
			if flag, ok := value.Bool(); ok && a.supports(key, "boolean") {
				if appliedFeedback == nil {
					return HarmonySettingsApplied{}, Storage
				}
				if index == 0 {
					appliedFeedback.SoundEnabled = flag
				} else {
					appliedFeedback.HapticsEnabled = flag
				}
			}
		} else if strength, ok := value.Text(); ok && a.supports(key, "string") {
			if strength == "light" || strength == "medium" || strength == "strong" || strength == "system" {
				if appliedFeedback == nil {
					return HarmonySettingsApplied{}, Storage
				}
				appliedFeedback.HapticStrength = strength
			} else {
				a.skipped = append(a.skipped, key)
			}
		}
	}
	if a.err != nil {
		return HarmonySettingsApplied{}, a.err
	}
	if a.preferences.Validate() != nil {
		return HarmonySettingsApplied{}, Invalid
	}
	slices.Sort(a.skipped)
	return HarmonySettingsApplied{Preferences: a.preferences, Feedback: appliedFeedback, Skipped: a.skipped}, nil
}

func NeedsHarmonyFeedback(cloud Preferences, schema PreferenceSchema) bool {
	for _, key := range HarmonyFeedbackKeys {
		if _, inDocument := cloud.Settings[key]; inDocument {
			if _, inSchema := schema.Fields[key]; inSchema {
				return true
			}
		}
	}
	return false
}

func optionalAccountString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
