package account

import (
	"slices"
	"strings"
	"unicode/utf8"

	"msime/core/base/hostplatform"
	"msime/core/prefs"
	"msime/core/theme"
)

type AndroidSettingsApplied struct {
	Preferences prefs.Preferences
	Feedback    *HostKeyboardFeedback
	Skipped     []string
}

func ApplyAndroidSettings(local prefs.Preferences, cloud Preferences, schema PreferenceSchema, feedback *HostKeyboardFeedback) (AndroidSettingsApplied, error) {
	if err := validateCloudSettings(cloud, schema); err != nil {
		return AndroidSettingsApplied{}, err
	}
	a := settingsApplier{values: cloud.Settings, schema: schema, preferences: local, skipped: []string{}}
	applyInputSettings(&a)
	a.string("platform.android.keyboard_layout", func(p *prefs.Preferences, value string) bool {
		layout, ok := prefs.ParseTouchKeyboardLayout(value)
		if ok {
			p.TouchKeyboardLayout = layout
		}
		return ok
	})
	a.string("platform.android.global_theme", func(p *prefs.Preferences, value string) bool {
		next, ok := theme.FromID(value)
		if !ok || !next.IsOfferedOn(hostplatform.Android) {
			return false
		}
		p.GlobalTheme = next
		return true
	})
	a.string("platform.android.custom_theme_base", func(p *prefs.Preferences, value string) bool {
		next, ok := theme.FromID(value)
		if !ok || !next.IsBase() {
			return false
		}
		p.CustomTheme.Base = next
		return true
	})
	a.string("platform.android.custom_keyboard_skin", func(p *prefs.Preferences, value string) bool {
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
	for _, key := range []string{"platform.android.custom_candidate_skin", "platform.android.custom_candidate_skin_dark"} {
		a.string(key, func(p *prefs.Preferences, value string) bool {
			if value != "" && !theme.IsSelectableID(value) {
				return false
			}
			var next *string
			if value != "" {
				next = &value
			}
			if strings.HasSuffix(key, "_dark") {
				p.CustomTheme.CandidateSkinDark = next
			} else {
				p.CustomTheme.CandidateSkin = next
			}
			return true
		})
	}
	a.string("platform.android.theme", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseThemeMode(value)
		if ok {
			p.Theme = next
		}
		return ok
	})
	for _, key := range []string{"touch_key_spacing_tenths", "touch_row_spacing_tenths", "keyboard_height_adjustment"} {
		a.integer("platform.android."+key, func(p *prefs.Preferences, value int64) bool {
			if key == "keyboard_height_adjustment" {
				if value < -128 || value > 127 {
					return false
				}
				p.TouchKeyboardHeightAdjustment = int8(value)
				return true
			}
			if value < 0 || value > 255 {
				return false
			}
			if key == "touch_key_spacing_tenths" {
				p.TouchKeySpacingTenths = uint8(value)
			} else {
				p.TouchRowSpacingTenths = uint8(value)
			}
			return true
		})
	}
	a.boolean("platform.android.voice_shortcut", func(p *prefs.Preferences, value bool) { p.TouchVoiceShortcut = value })
	a.string("platform.android.number_keypad_order", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseNumberKeypadOrder(value)
		if ok {
			p.TouchNumberKeypadOrder = next
		}
		return ok
	})
	a.string("platform.android.twenty_six_key_number_layout", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTwentySixKeyNumberLayout(value)
		if ok {
			p.TouchTwentySixKeyNumberLayout = next
		}
		return ok
	})
	a.boolean("platform.android.shuangpin_key_hints", func(p *prefs.Preferences, value bool) { p.TouchShuangpinKeyHints = value })
	a.boolean("platform.android.quanpin_shift", func(p *prefs.Preferences, value bool) { p.TouchQuanpinShift = value })
	a.string("platform.android.twenty_six_key_style", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchTwentySixKeyStyle(value)
		if ok {
			p.TouchTwentySixKeyStyle = next
		}
		return ok
	})
	a.string("platform.android.fourteen_key_style", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchFourteenKeyStyle(value)
		if ok {
			p.TouchFourteenKeyStyle = next
		}
		return ok
	})
	a.string("platform.android.nine_key_style", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchNineKeyStyle(value)
		if ok {
			p.TouchNineKeyStyle = next
		}
		return ok
	})
	a.boolean("platform.android.number_row", func(p *prefs.Preferences, value bool) { p.TouchNumberRow = value })
	a.boolean("platform.android.twenty_six_symbol_first", func(p *prefs.Preferences, value bool) { p.TouchTwentySixSymbolFirst = value })
	a.string("platform.android.number_pad_space", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchNumberPadSpace(value)
		if ok {
			p.TouchNumberPadSpace = next
		}
		return ok
	})
	for _, key := range []string{"platform.android.nine_key_symbols", "platform.android.nine_key_digit_symbols"} {
		a.string(key, func(p *prefs.Preferences, value string) bool {
			symbols := prefs.ParseNineKeySidebarSymbols(value)
			if strings.TrimSpace(value) != "" && len(symbols) == 0 {
				return false
			}
			if key == "platform.android.nine_key_symbols" {
				p.TouchNineKeySidebarSymbols = symbols
			} else {
				p.TouchNineKeyDigitSidebarSymbols = symbols
			}
			return true
		})
	}
	a.string("platform.android.one_handed_side_panel", func(p *prefs.Preferences, value string) bool {
		p.TouchOneHandedSidePanel = prefs.TouchOneHandedSidePanelFromWire(value)
		return true
	})
	a.string("platform.android.language_key_side", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchLanguageKeySide(value)
		if ok {
			p.TouchLanguageKeySide = next
		}
		return ok
	})
	a.string("platform.android.nine_key_swipe", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchNineKeySwipeDigits(value)
		if ok {
			p.TouchNineKeySwipeDigits = next
		}
		return ok
	})
	applyNewAndroidSettings(&a)
	var appliedFeedback *HostKeyboardFeedback
	if NeedsHostFeedback(cloud, schema) && feedback != nil {
		cloned := *feedback
		appliedFeedback = &cloned
	}
	for index, key := range AndroidFeedbackKeys {
		value, present := cloud.Settings[key]
		if !present {
			continue
		}
		if index < 2 {
			if flag, ok := value.Bool(); ok && a.supports(key, "boolean") {
				if appliedFeedback == nil {
					return AndroidSettingsApplied{}, Storage
				}
				if index == 0 {
					appliedFeedback.SoundEnabled = flag
				} else {
					appliedFeedback.HapticsEnabled = flag
				}
			}
		} else if strength, ok := value.Text(); ok && a.supports(key, "string") {
			switch strength {
			case "light", "medium", "strong", "system":
				if appliedFeedback == nil {
					return AndroidSettingsApplied{}, Storage
				}
				appliedFeedback.HapticStrength = strength
			default:
				a.skipped = append(a.skipped, key)
			}
		}
	}
	if a.err != nil {
		return AndroidSettingsApplied{}, a.err
	}
	if a.preferences.Validate() != nil {
		return AndroidSettingsApplied{}, Invalid
	}
	slices.Sort(a.skipped)
	return AndroidSettingsApplied{Preferences: a.preferences, Feedback: appliedFeedback, Skipped: a.skipped}, nil
}

func applyNewAndroidSettings(a *settingsApplier) {
	a.string("platform.android.fourteen_key_letter_widths", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseTouchFourteenKeyLetterWidths(value)
		if ok {
			p.TouchFourteenKeyLetterWidths = next
		}
		return ok
	})
	for _, key := range []string{"platform.android.keyboard_skin_light", "platform.android.keyboard_skin_dark"} {
		a.string(key, func(p *prefs.Preferences, value string) bool {
			if value != "" && !prefs.ValidAndroidKeyboardSkinChoice(value) {
				return false
			}
			var next *string
			if value != "" {
				next = &value
			}
			if strings.HasSuffix(key, "_dark") {
				p.AndroidKeyboardSkinDark = next
			} else {
				p.AndroidKeyboardSkinLight = next
			}
			return true
		})
	}
	a.string("platform.android.key_sound_pack", func(p *prefs.Preferences, value string) bool {
		if utf8.RuneCountInString(value) > 64 {
			return false
		}
		p.Plugins.KeySound.Pack = value
		return true
	})
	for _, key := range []string{"layout", "emoji", "clipboard", "skin", "ai", "character_set", "fullwidth", "punctuation"} {
		a.boolean("platform.android.toolbar_"+key, func(p *prefs.Preferences, value bool) {
			switch key {
			case "layout":
				p.TouchToolbar.Layout = value
			case "emoji":
				p.TouchToolbar.Emoji = value
			case "clipboard":
				p.TouchToolbar.Clipboard = value
			case "skin":
				p.TouchToolbar.Skin = value
			case "ai":
				p.TouchToolbar.AI = value
			case "character_set":
				p.TouchToolbar.CharacterSet = value
			case "fullwidth":
				p.TouchToolbar.Fullwidth = value
			case "punctuation":
				p.TouchToolbar.Punctuation = value
			}
		})
	}
	a.string("platform.android.voice_language", func(p *prefs.Preferences, value string) bool {
		if utf8.RuneCountInString(value) > 16 {
			return false
		}
		p.VoiceInput.Language = value
		return true
	})
}
