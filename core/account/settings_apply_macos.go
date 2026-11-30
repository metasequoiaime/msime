package account

import (
	"strings"

	"msime/core/base/hostplatform"
	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/prefs"
	"msime/core/theme"
)

func applyMacOSCandidateSettings(a *settingsApplier) {
	a.string("platform.macos.global_theme", func(p *prefs.Preferences, value string) bool {
		next, ok := theme.FromID(value)
		if !ok || !next.IsOfferedOn(hostplatform.MacOS) {
			return false
		}
		p.GlobalTheme = next
		return true
	})
	a.string("platform.macos.custom_theme_base", func(p *prefs.Preferences, value string) bool {
		next, ok := theme.FromID(value)
		if !ok || !next.IsBase() {
			return false
		}
		p.CustomTheme.Base = next
		return true
	})
	for _, key := range []string{"platform.macos.custom_candidate_skin", "platform.macos.custom_candidate_skin_dark"} {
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
	a.string("platform.macos.candidate_theme", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseSettingsTheme(value)
		if ok {
			p.CandidateTheme = next
		}
		return ok
	})
	a.string("platform.macos.candidate_layout", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseCandidateLayout(value)
		if ok {
			p.CandidateLayout = next
		}
		return ok
	})
	a.string("platform.macos.candidate_preedit_style", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseCandidatePreeditStyle(value)
		if ok {
			p.CandidatePreeditStyle = next
		}
		return ok
	})
	a.string("platform.macos.candidate_count_mode", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseCandidateCountMode(value)
		if ok {
			p.CandidateCountMode = next
		}
		return ok
	})
	a.string("platform.macos.candidate_font_weight", func(p *prefs.Preferences, value string) bool {
		next, ok := prefs.ParseCandidateFontWeight(value)
		if ok {
			p.CandidateFontWeight = next
		}
		return ok
	})
	a.integer("platform.macos.candidate_panel_style", func(p *prefs.Preferences, value int64) bool {
		switch value {
		case 0:
			p.CandidateLayout = prefs.CandidateLayoutHorizontal
		case 1:
			p.CandidateLayout = prefs.CandidateLayoutVertical
		default:
			return false
		}
		return true
	})
	for _, name := range []string{"candidate_page_size", "candidate_font_size", "candidate_max_width", "candidate_columns", "candidate_preedit_font_size", "candidate_translation_font_size", "candidate_scale_percent", "candidate_opacity_percent", "candidate_corner_radius", "candidate_padding", "candidate_padding_horizontal", "candidate_padding_vertical", "candidate_item_padding_horizontal", "candidate_item_padding_vertical", "candidate_item_corner_radius", "candidate_item_spacing"} {
		a.integer("platform.macos."+name, func(p *prefs.Preferences, value int64) bool {
			switch name {
			case "candidate_max_width", "candidate_scale_percent":
				if value < 0 || value > 65535 {
					return false
				}
				if name == "candidate_max_width" {
					p.CandidateMaxWidth = uint16(value)
				} else {
					p.CandidateScalePercent = uint16(value)
				}
				return true
			case "candidate_page_size", "candidate_font_size", "candidate_columns", "candidate_preedit_font_size", "candidate_opacity_percent":
				if value < 0 || value > 255 {
					return false
				}
				switch name {
				case "candidate_page_size":
					p.CandidatePageSize = uint8(value)
				case "candidate_font_size":
					p.CandidateFontSize = uint8(value)
				case "candidate_columns":
					p.CandidateColumns = uint8(value)
				case "candidate_preedit_font_size":
					p.CandidatePreeditFontSize = uint8(value)
				case "candidate_opacity_percent":
					p.CandidateOpacityPercent = uint8(value)
				}
				return true
			default:
				if value < -1 || value > 255 {
					return false
				}
				var next *uint8
				if value != -1 {
					converted := uint8(value)
					next = &converted
				}
				switch name {
				case "candidate_translation_font_size":
					p.CandidateTranslationFontSize = next
				case "candidate_corner_radius":
					p.CandidateCornerRadius = next
				case "candidate_padding":
					p.CandidatePadding = next
				case "candidate_padding_horizontal":
					p.CandidatePaddingHorizontal = next
				case "candidate_padding_vertical":
					p.CandidatePaddingVertical = next
				case "candidate_item_padding_horizontal":
					p.CandidateItemPaddingHorizontal = next
				case "candidate_item_padding_vertical":
					p.CandidateItemPaddingVertical = next
				case "candidate_item_corner_radius":
					p.CandidateItemCornerRadius = next
				case "candidate_item_spacing":
					p.CandidateItemSpacing = next
				}
				return true
			}
		})
	}
	for _, name := range []string{"candidate_window_fit_content", "candidate_follow_cursor", "show_candidate_page_number", "show_candidate_status", "show_app_logo", "expand_candidates", "show_candidate_expand_button"} {
		a.boolean("platform.macos."+name, func(p *prefs.Preferences, value bool) {
			switch name {
			case "candidate_window_fit_content":
				p.CandidateWindowFitContent = value
			case "candidate_follow_cursor":
				p.CandidateFollowCursor = value
			case "show_candidate_page_number":
				p.ShowCandidatePageNumber = value
			case "show_candidate_status":
				p.ShowCandidateStatus = value
			case "show_app_logo":
				p.ShowAppLogo = value
			case "expand_candidates":
				p.ExpandCandidates = value
			case "show_candidate_expand_button":
				p.ShowCandidateExpandButton = value
			}
		})
	}
	a.string("platform.macos.candidate_font_family", func(p *prefs.Preferences, value string) bool { p.CandidateFontFamily = value; return true })
	a.string("platform.macos.candidate_english_font", func(p *prefs.Preferences, value string) bool {
		p.CandidateEnglishFont = nil
		if value != "" {
			p.CandidateEnglishFont = &value
		}
		return true
	})
	a.string("platform.macos.candidate_fallback_fonts", func(p *prefs.Preferences, value string) bool {
		if value == "" {
			p.CandidateFallbackFonts = prefs.DefaultPreferences().CandidateFallbackFonts
			return true
		}
		var fonts []string
		if serde.Parse([]byte(value), &fonts) != nil {
			return false
		}
		p.CandidateFallbackFonts = fonts
		return true
	})
	for _, name := range []string{"text", "accent", "selected", "selected_text", "hover", "surface"} {
		a.string("platform.macos.candidate_color_"+name, func(p *prefs.Preferences, value string) bool {
			var next *string
			if value != "" {
				if !text.IsHexColor(value, []int{6}) {
					return false
				}
				value = strings.ToUpper(value)
				next = &value
			}
			switch name {
			case "text":
				p.CustomTheme.CandidateColors.Text = next
			case "accent":
				p.CustomTheme.CandidateColors.Accent = next
			case "selected":
				p.CustomTheme.CandidateColors.Selected = next
			case "selected_text":
				p.CustomTheme.CandidateColors.SelectedText = next
			case "hover":
				p.CustomTheme.CandidateColors.Hover = next
			case "surface":
				p.CustomTheme.CandidateColors.Surface = next
			}
			return true
		})
	}
}
