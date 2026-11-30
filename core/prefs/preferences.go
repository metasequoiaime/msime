package prefs

import (
	"bytes"
	"maps"
	"reflect"
	"runtime"
	"strings"
	"sync"

	"msime/core/base/hostplatform"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/edition"
	"msime/core/theme"
)

// The Preferences document: crates/client-core/src/preferences.rs Preferences (:1117-1717), its Default (:3350-3547), the field defaults and skip predicates beside them (:3014-3348), for_edition, restored_to_defaults and restored_to_defaults_for (:3653-3735). Validation is in validate.go, the disk document in document.go, redaction in redact.go, the touch symbol lists in defaults_symbols.go.

// MaxCandidatePageSize is MAX_CANDIDATE_PAGE_SIZE (engine-runtime prefs/types.rs:1340, re-exported by preferences.rs:25): the largest candidate page a document may ask for.
const MaxCandidatePageSize = hostplatform.MaxCandidatePageSize

// TouchKeyboardSplitThreshold* are TOUCH_KEYBOARD_SPLIT_THRESHOLD_RANGE, _STEP and _DEFAULT (preferences.rs:3271-3274), the HarmonyOS split keyboard's shortest screen side in vp, the same as Android's SplitKeyboardPolicy local setting.
const (
	TouchKeyboardSplitThresholdMin     uint16 = 480
	TouchKeyboardSplitThresholdMax     uint16 = 1000
	TouchKeyboardSplitThresholdStep    uint16 = 20
	TouchKeyboardSplitThresholdDefault uint16 = 600
)

// TouchKeyboardSplitGap* are TOUCH_KEYBOARD_SPLIT_GAP_RANGE, _STEP and _DEFAULT (preferences.rs:3275-3278), the least share of the row the split keyboard's middle gap takes, in percent.
const (
	TouchKeyboardSplitGapMin     uint8 = 10
	TouchKeyboardSplitGapMax     uint8 = 40
	TouchKeyboardSplitGapStep    uint8 = 5
	TouchKeyboardSplitGapDefault uint8 = 25
)

// The values of the field default functions (preferences.rs:3014-3313, default_candidate_max_width and default_candidate_columns at :2227-2234) that are not exported elsewhere.
const (
	preferencesDefaultCandidateFontSize        uint8  = 18
	preferencesDefaultCandidatePreeditFontSize uint8  = 15
	preferencesDefaultCandidateScalePercent    uint16 = 100
	preferencesDefaultCandidateOpacityPercent  uint8  = 100
	preferencesDefaultCandidateMaxWidth        uint16 = 420
	preferencesDefaultCandidateColumns         uint8  = 6
	preferencesDefaultTouchKeySpacingTenths    uint8  = 60
	preferencesDefaultTouchRowSpacingTenths    uint8  = 70
	preferencesDefaultCandidateFontFamily             = "Noto Sans SC"
	preferencesDefaultCandidateFixedBadgeStyle        = "paperclip"
	preferencesDefaultCandidateAIBadgeStyle           = "robot"
	preferencesDefaultCandidatePageSize        uint8  = 6
)

// preferencesDefaultCandidateFallbackFonts is default_candidate_fallback_fonts (preferences.rs:3303-3305); the slice is new on every call.
func preferencesDefaultCandidateFallbackFonts() []string {
	return []string{"Noto Sans SC", "Microsoft YaHei"}
}

// preferencesSmartPunctuationWasOffByDefault is SMART_PUNCTUATION_WAS_OFF_BY_DEFAULT (preferences.rs:3039-3040): macOS and Windows used to ship the smart punctuation family off, so a document without smart_punctuation_migrated read there gets them turned on once (Preferences::settle_smart_punctuation_default, which the store runs).
func preferencesSmartPunctuationWasOffByDefault() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

// preferencesTranslationAIWasImplicit is TRANSLATION_AI_WAS_IMPLICIT (preferences.rs:3058-3059): Android and iOS used AI translation without translation_ai, so a document without translation_ai_migrated read there may get the explicit choice written once (Preferences::settle_translation_ai_selection, which the store runs).
func preferencesTranslationAIWasImplicit() bool {
	return runtime.GOOS == "android" || runtime.GOOS == "ios"
}

// Preferences is the shared preferences document, the preferences object of preferences.json. Fields are declared in Rust declaration order with their serde names; the comment of each field that is left out of the document says when (doc.go explains the conventions). Four members have no default and must be present when reading: scheme, candidate_page_size, learning and chinese_punctuation. A member missing from the input takes its field default, which is the Default value except where a field comment says otherwise. Six booleans written only when off (touch_japanese_toggle_input, touch_spelling_editor, touch_quanpin_shift, enter_learns_english_word, enumeration_comma_backslash, backspace_reverts_selection) and the split threshold and gap written only when they differ from their defaults are carried by MarshalJSON, the other omissions by the tags.
//
// Comparing two documents: the derived PartialEq of Rust treats a nil and an empty map or list as equal, as the sections' Equal methods do; compare the encoded bytes (sjson.Marshal) when that matters.
type Preferences struct {
	DefaultImeMode DefaultImeMode `json:"default_ime_mode"`
	ImeModeScope   ImeModeScope   `json:"ime_mode_scope"`
	// AppInputModeRules start the named applications in fixed Chinese or English, ahead of per-app memory, the global state and DefaultImeMode; left out while empty.
	AppInputModeRules map[string]AppInputModeRule `json:"app_input_mode_rules,omitempty"`
	// VimModeApps are the applications where an unmodified Esc handed to the application also switches to English; left out while empty.
	VimModeApps         []string                       `json:"vim_mode_apps,omitempty"`
	VoiceInput          VoiceInputPreferences          `json:"voice_input"`
	AiAssistant         AiAssistantPreferences         `json:"ai_assistant"`
	SentenceAssociation SentenceAssociationPreferences `json:"sentence_association"`
	// NextWordPrediction recommends a next word after a commit, off by default; left out while off.
	NextWordPrediction bool `json:"next_word_prediction,omitzero"`
	// NextWordPredictionButtons is the right end of the candidate bar while predicting; left out while the default.
	NextWordPredictionButtons NextWordPredictionButtons    `json:"next_word_prediction_buttons,omitzero"`
	CustomTranslation         CustomTranslationPreferences `json:"custom_translation"`
	// LocalTranslation is the embedded offline translation; left out while the default.
	LocalTranslation LocalTranslationPreferences `json:"local_translation,omitzero"`
	TencentTmt       TencentTmtPreferences       `json:"tencent_tmt"`
	// AliyunTranslation is left out while the default.
	AliyunTranslation   AliyunTranslationPreferences `json:"aliyun_translation,omitzero"`
	Niutrans            NiuTransPreferences          `json:"niutrans"`
	FloatingToolbar     FloatingToolbarPreferences   `json:"floating_toolbar"`
	CharacterWidth      CharacterWidthPreference     `json:"character_width"`
	Theme               ThemeMode                    `json:"theme"`
	SettingsTheme       SettingsTheme                `json:"settings_theme"`
	CandidateTheme      SettingsTheme                `json:"candidate_theme"`
	ToolbarTheme        SettingsTheme                `json:"toolbar_theme"`
	ScreenKeyboardTheme SettingsTheme                `json:"screen_keyboard_theme"`
	HandwritingTheme    SettingsTheme                `json:"handwriting_theme"`
	VoiceTheme          SettingsTheme                `json:"voice_theme"`
	EmojiTheme          SettingsTheme                `json:"emoji_theme"`
	MenuTheme           SettingsTheme                `json:"menu_theme"`
	// GlobalTheme colours the candidate window, toolbar, menus and touch keyboard on every host; Theme stays the light and dark mode the system theme and the settings window follow.
	GlobalTheme theme.GlobalTheme `json:"global_theme"`
	// AndroidKeyboardSkinLight and AndroidKeyboardSkinDark are theme:<id> or design:<id>; nil follows GlobalTheme and is left out.
	AndroidKeyboardSkinLight *string                  `json:"android_keyboard_skin_light,omitzero"`
	AndroidKeyboardSkinDark  *string                  `json:"android_keyboard_skin_dark,omitzero"`
	CustomTheme              CustomTheme              `json:"custom_theme"`
	CandidateLayout          CandidateLayout          `json:"candidate_layout"`
	CandidatePreeditStyle    CandidatePreeditStyle    `json:"candidate_preedit_style"`
	ShowCandidatePageNumber  bool                     `json:"show_candidate_page_number"`
	ShowCandidateStatus      bool                     `json:"show_candidate_status"`
	TsfPreeditStyle          PreeditStyle             `json:"tsf_preedit_style"`
	DiagnosticLog            DiagnosticLogPreferences `json:"diagnostic_log"`
	CandidateFollowCursor    bool                     `json:"candidate_follow_cursor"`
	InputModeHud             bool                     `json:"input_mode_hud"`
	InputModeFocusHud        bool                     `json:"input_mode_focus_hud"`
	InputModeCornerHud       bool                     `json:"input_mode_corner_hud"`
	InputModeStatusItem      bool                     `json:"input_mode_status_item"`
	// ShowAppLogo is off in Default (a new installation hides the logo) but reads as on when missing, so an upgraded document keeps its look.
	ShowAppLogo               bool `json:"show_app_logo"`
	ExpandCandidates          bool `json:"expand_candidates"`
	ShowCandidateExpandButton bool `json:"show_candidate_expand_button"`
	// Scheme is required.
	Scheme                     InputScheme         `json:"scheme"`
	WubiCodeHint               bool                `json:"wubi_code_hint"`
	WubiAutoCommitUnique       bool                `json:"wubi_auto_commit_unique"`
	WubiZWildcard              bool                `json:"wubi_z_wildcard"`
	WubiFifthCodeTopCommit     bool                `json:"wubi_fifth_code_top_commit"`
	WubiMixedPinyin            bool                `json:"wubi_mixed_pinyin"`
	WubiProfile                WubiProfile         `json:"wubi_profile"`
	TouchKeyboardLayout        TouchKeyboardLayout `json:"touch_keyboard_layout"`
	TouchKeyboardSplitPortrait bool                `json:"touch_keyboard_split_portrait"`
	// TouchKeyboardSplit is the HarmonyOS large-screen split keyboard; left out while off.
	TouchKeyboardSplit bool `json:"touch_keyboard_split,omitzero"`
	// TouchKeyboardSplitThreshold is TouchKeyboardSplitThresholdMin to Max in Step steps; left out while TouchKeyboardSplitThresholdDefault (MarshalJSON).
	TouchKeyboardSplitThreshold uint16 `json:"touch_keyboard_split_threshold"`
	// TouchKeyboardSplitGap is TouchKeyboardSplitGapMin to Max in Step steps; left out while TouchKeyboardSplitGapDefault (MarshalJSON).
	TouchKeyboardSplitGap uint8 `json:"touch_keyboard_split_gap"`
	// TouchShuangpinLayout and TouchWubiLayout are left out while the default.
	TouchShuangpinLayout TouchShuangpinLayout `json:"touch_shuangpin_layout,omitzero"`
	TouchWubiLayout      TouchWubiLayout      `json:"touch_wubi_layout,omitzero"`
	// TouchKeyboardSchemes is always written; a document without it is from a version that left the default out, and reads as TouchKeyboardSchemePreferencesWithoutStoredList.
	TouchKeyboardSchemes          TouchKeyboardSchemePreferences `json:"touch_keyboard_schemes"`
	TouchKeySpacingTenths         uint8                          `json:"touch_key_spacing_tenths"`
	TouchRowSpacingTenths         uint8                          `json:"touch_row_spacing_tenths"`
	TouchKeyboardHeightAdjustment int8                           `json:"touch_keyboard_height_adjustment"`
	TouchVoiceShortcut            bool                           `json:"touch_voice_shortcut"`
	TouchNumberKeypadOrder        NumberKeypadOrder              `json:"touch_number_keypad_order"`
	// TouchTextEditButtonOrder is read leniently (TextEditButtonOrder.UnmarshalJSON) and left out of the disk document while it equals the default (DocumentForDisk), not of the encoded value.
	TouchTextEditButtonOrder      TextEditButtonOrder      `json:"touch_text_edit_button_order"`
	TouchTwentySixKeyNumberLayout TwentySixKeyNumberLayout `json:"touch_twenty_six_key_number_layout"`
	TouchShuangpinKeyHints        bool                     `json:"touch_shuangpin_key_hints"`
	// TouchJapaneseToggleInput is left out while on (MarshalJSON).
	TouchJapaneseToggleInput bool                  `json:"touch_japanese_toggle_input"`
	TouchSpellingPosition    TouchSpellingPosition `json:"touch_spelling_position"`
	// TouchSpellingEditor and TouchQuanpinShift are left out while on (MarshalJSON).
	TouchSpellingEditor bool `json:"touch_spelling_editor"`
	TouchQuanpinShift   bool `json:"touch_quanpin_shift"`
	// The four touch key styles are left out while the default.
	TouchTwentySixKeyStyle       TouchTwentySixKeyStyle       `json:"touch_twenty_six_key_style,omitzero"`
	TouchFourteenKeyStyle        TouchFourteenKeyStyle        `json:"touch_fourteen_key_style,omitzero"`
	TouchFourteenKeyLetterWidths TouchFourteenKeyLetterWidths `json:"touch_fourteen_key_letter_widths,omitzero"`
	TouchNineKeyStyle            TouchNineKeyStyle            `json:"touch_nine_key_style,omitzero"`
	// TouchNineKeySidebarSymbols and TouchNineKeyDigitSidebarSymbols are read leniently (non-string elements dropped, then NormalizeNineKeySidebarSymbols); empty means each host's factory list and is left out.
	TouchNineKeySidebarSymbols      []string `json:"touch_nine_key_sidebar_symbols,omitempty"`
	TouchNineKeyDigitSidebarSymbols []string `json:"touch_nine_key_digit_sidebar_symbols,omitempty"`
	// TouchNumberRow and TouchTwentySixSymbolFirst are left out while off.
	TouchNumberRow            bool `json:"touch_number_row,omitzero"`
	TouchTwentySixSymbolFirst bool `json:"touch_twenty_six_symbol_first,omitzero"`
	// The next four are left out while the default.
	TouchNumberPadSpace          TouchNumberPadSpace     `json:"touch_number_pad_space,omitzero"`
	TouchOneHandedSidePanel      TouchOneHandedSidePanel `json:"touch_one_handed_side_panel,omitzero"`
	TouchLanguageKeySide         TouchLanguageKeySide    `json:"touch_language_key_side,omitzero"`
	TouchNineKeySwipeDigits      TouchNineKeySwipeDigits `json:"touch_nine_key_swipe_digits,omitzero"`
	AndroidTextTrackpad          TextTrackpadPreferences `json:"android_text_trackpad"`
	TouchQuickPunctuationSymbols []string                `json:"touch_quick_punctuation_symbols"`
	TouchToolbar                 TouchToolbarPreferences `json:"touch_toolbar"`
	// HarmonyToolbar is left out while the default.
	HarmonyToolbar HarmonyToolbarPreferences `json:"harmony_toolbar,omitzero"`
	// LastChineseScheme remembers the Chinese scheme to return to while a Japanese, Korean, Vietnamese or Tibetan scheme is current; nil is left out.
	LastChineseScheme *ChineseScheme   `json:"last_chinese_scheme,omitzero"`
	ShuangpinProfile  ShuangpinProfile `json:"shuangpin_profile"`
	// ShuangpinCustomProfile, NineKeyShuangpinProfile and NineKeyShuangpinCustomProfile are left out while empty or the default.
	ShuangpinCustomProfile        ShuangpinCustomProfile  `json:"shuangpin_custom_profile,omitzero"`
	NineKeyShuangpinProfile       NineKeyShuangpinProfile `json:"nine_key_shuangpin_profile,omitzero"`
	NineKeyShuangpinCustomProfile ShuangpinCustomProfile  `json:"nine_key_shuangpin_custom_profile,omitzero"`
	ShuangpinPreeditUsesRaw       bool                    `json:"shuangpin_preedit_uses_raw"`
	// ShuangpinPreeditSeparated is left out while off.
	ShuangpinPreeditSeparated bool `json:"shuangpin_preedit_separated,omitzero"`
	// ShuangpinKeymapHint is nil until written; nil is left out.
	ShuangpinKeymapHint *bool                 `json:"shuangpin_keymap_hint,omitzero"`
	Vietnamese          VietnamesePreferences `json:"vietnamese"`
	Korean              KoreanPreferences     `json:"korean"`
	// Cantonese is left out while the default.
	Cantonese           CantonesePreferences `json:"cantonese,omitzero"`
	SingleCharacterOnly bool                 `json:"single_character_only"`
	// CaretEditSuffix is left out while off.
	CaretEditSuffix bool `json:"caret_edit_suffix,omitzero"`
	// CandidatePageSize is required.
	CandidatePageSize        uint8              `json:"candidate_page_size"`
	CandidateCountMode       CandidateCountMode `json:"candidate_count_mode"`
	CandidateMaxWidth        uint16             `json:"candidate_max_width"`
	CandidateColumns         uint8              `json:"candidate_columns"`
	NumberRowSelection       bool               `json:"number_row_selection"`
	CandidateFontSize        uint8              `json:"candidate_font_size"`
	CandidatePreeditFontSize uint8              `json:"candidate_preedit_font_size"`
	// The optional candidate window sizes below are nil while the host or skin decides, and nil is left out.
	CandidateTranslationFontSize   *uint8 `json:"candidate_translation_font_size,omitzero"`
	CandidateScalePercent          uint16 `json:"candidate_scale_percent"`
	CandidateOpacityPercent        uint8  `json:"candidate_opacity_percent"`
	CandidateCornerRadius          *uint8 `json:"candidate_corner_radius,omitzero"`
	CandidatePadding               *uint8 `json:"candidate_padding,omitzero"`
	CandidatePaddingHorizontal     *uint8 `json:"candidate_padding_horizontal,omitzero"`
	CandidatePaddingVertical       *uint8 `json:"candidate_padding_vertical,omitzero"`
	CandidateItemPaddingHorizontal *uint8 `json:"candidate_item_padding_horizontal,omitzero"`
	CandidateItemPaddingVertical   *uint8 `json:"candidate_item_padding_vertical,omitzero"`
	CandidateItemCornerRadius      *uint8 `json:"candidate_item_corner_radius,omitzero"`
	CandidateItemSpacing           *uint8 `json:"candidate_item_spacing,omitzero"`
	// CandidateWindowFitContent is left out while off.
	CandidateWindowFitContent bool   `json:"candidate_window_fit_content,omitzero"`
	CandidateFontFamily       string `json:"candidate_font_family"`
	// CandidateEnglishFont is nil while the host supplies its default; nil is left out.
	CandidateEnglishFont   *string  `json:"candidate_english_font,omitzero"`
	CandidateFallbackFonts []string `json:"candidate_fallback_fonts"`
	// CandidateFontWeight is left out while regular.
	CandidateFontWeight CandidateFontWeight `json:"candidate_font_weight,omitzero"`
	// Learning is required.
	Learning bool `json:"learning"`
	// EnterLearnsEnglishWord is left out while on (MarshalJSON).
	EnterLearnsEnglishWord   bool                   `json:"enter_learns_english_word"`
	Quanpin                  QuanpinPreferences     `json:"quanpin"`
	FuzzyPinyin              FuzzyPinyinPreferences `json:"fuzzy_pinyin"`
	QuanpinHelpcode          HelpcodePreferences    `json:"quanpin_helpcode"`
	ShuangpinHelpcode        HelpcodePreferences    `json:"shuangpin_helpcode"`
	TraditionalChineseOutput bool                   `json:"traditional_chinese_output"`
	// The next five are left out while the default or off, the list while empty.
	TraditionalChineseVariant      TraditionalVariant `json:"traditional_chinese_variant,omitzero"`
	CantoneseSimplifiedOutput      bool               `json:"cantonese_simplified_output,omitzero"`
	ChineseEnglishSpacing          bool               `json:"chinese_english_spacing,omitzero"`
	CrossCommitSpacing             bool               `json:"cross_commit_spacing,omitzero"`
	CrossCommitSpacingExcludedApps []string           `json:"cross_commit_spacing_excluded_apps,omitempty"`
	// ChinesePunctuation is required.
	ChinesePunctuation           bool `json:"chinese_punctuation"`
	SmartPunctuation             bool `json:"smart_punctuation"`
	SmartPunctuationRepeat       bool `json:"smart_punctuation_repeat"`
	SmartPunctuationSpaceConvert bool `json:"smart_punctuation_space_convert"`
	SmartPunctuationDirectDigit  bool `json:"smart_punctuation_direct_digit"`
	SmartPunctuationDirectLetter bool `json:"smart_punctuation_direct_letter"`
	// SmartPunctuationMigrated is an internal marker, not a setting: on in Default, off when missing (an older document); left out while off.
	SmartPunctuationMigrated bool            `json:"smart_punctuation_migrated,omitzero"`
	PairedPunctuation        bool            `json:"paired_punctuation"`
	PunctuationLock          PunctuationLock `json:"punctuation_lock"`
	CapsLockASCIIPunctuation bool            `json:"caps_lock_ascii_punctuation"`
	// QuoteStyle and BracketStyle are left out while the default.
	QuoteStyle   QuoteStyle   `json:"quote_style,omitzero"`
	BracketStyle BracketStyle `json:"bracket_style,omitzero"`
	// EnumerationCommaBackslash is left out while on (MarshalJSON).
	EnumerationCommaBackslash bool `json:"enumeration_comma_backslash"`
	// EnumerationCommaSlash is left out while off.
	EnumerationCommaSlash bool                     `json:"enumeration_comma_slash,omitzero"`
	Navigation            NavigationPreferences    `json:"navigation"`
	Keybindings           KeybindingPreferences    `json:"keybindings"`
	WordCharacter         WordCharacterPreferences `json:"word_character"`
	// SecondThirdCandidate and WubiCandidateSelection are left out while the default.
	SecondThirdCandidate   SecondThirdCandidatePreferences   `json:"second_third_candidate,omitzero"`
	WubiCandidateSelection WubiCandidateSelectionPreferences `json:"wubi_candidate_selection,omitzero"`
	// BackspaceRevertsSelection is left out while on (MarshalJSON).
	BackspaceRevertsSelection bool `json:"backspace_reverts_selection"`
	// EscapeKeepsSelectedWord is left out while off.
	EscapeKeepsSelectedWord bool                  `json:"escape_keeps_selected_word,omitzero"`
	Frequency               FrequencyPreferences  `json:"frequency"`
	MixedInput              MixedInputPreferences `json:"mixed_input"`
	// MultilingualInput, Plugins and GameCompatibility are left out while the default.
	MultilingualInput MultilingualInputPreferences `json:"multilingual_input,omitzero"`
	LocalModes        LocalModePreferences         `json:"local_modes"`
	Plugins           PluginPreferences            `json:"plugins,omitzero"`
	GameCompatibility GameCompatibilityPreferences `json:"game_compatibility,omitzero"`
	ClipboardHistory  bool                         `json:"clipboard_history"`
	// ClipboardHistoryLimit is one of history.Limits; local to the device.
	ClipboardHistoryLimit uint `json:"clipboard_history_limit"`
	// The three cloud storage sections are left out until configured.
	CloudClipboardRelay  CloudClipboardRelayPreferences  `json:"cloud_clipboard_relay,omitzero"`
	CloudClipboardWebDav CloudClipboardWebDavPreferences `json:"cloud_clipboard_webdav,omitzero"`
	DictionarySyncWebDav DictionarySyncWebDavPreferences `json:"dictionary_sync_webdav,omitzero"`
	// CloudCandidates is off in Default but reads as on when missing.
	CloudCandidates        bool                      `json:"cloud_candidates"`
	CloudCandidateProvider CloudCandidatePreferences `json:"cloud_candidate_provider"`
	// Network is left out while the default.
	Network NetworkPreferences `json:"network,omitzero"`
	// CandidateTranslations is off in Default but reads as on when missing.
	CandidateTranslations           bool                      `json:"candidate_translations"`
	CandidateTranslationScope       CandidateTranslationScope `json:"candidate_translation_scope"`
	CandidateEnglishGloss           bool                      `json:"candidate_english_gloss"`
	CandidatePronunciation          bool                      `json:"candidate_pronunciation"`
	CandidateTranslationShowPos     bool                      `json:"candidate_translation_show_pos"`
	CandidateTranslationSingleSense bool                      `json:"candidate_translation_single_sense"`
	CandidateFixedBadge             bool                      `json:"candidate_fixed_badge"`
	CandidateFixedBadgeStyle        string                    `json:"candidate_fixed_badge_style"`
	CandidateAIBadgeStyle           string                    `json:"candidate_ai_badge_style"`
	EnglishSuggestions              bool                      `json:"english_suggestions"`
	EnglishOnlineCandidates         bool                      `json:"english_online_candidates"`
	TranslationTargetLanguage       TranslationTargetLanguage `json:"translation_target_language"`
	// TranslationSecondaryLanguage is nil for a single language and is left out.
	TranslationSecondaryLanguage *TranslationTargetLanguage `json:"translation_secondary_language,omitzero"`
	TranslationAccount           bool                       `json:"translation_account"`
	TranslationAI                bool                       `json:"translation_ai"`
	// TranslationAIMigrated and KeyboardRerankerMigrated are internal markers, not settings: on in Default, off when missing; left out while off.
	TranslationAIMigrated    bool `json:"translation_ai_migrated,omitzero"`
	KeyboardRerankerMigrated bool `json:"keyboard_reranker_migrated,omitzero"`
	UsageReporting           bool `json:"usage_reporting"`
	// UsageReportingConsent is the local consent history the store keeps; read leniently (a damaged value reads as nil), nil is left out.
	UsageReportingConsent *UsageReportingConsent `json:"usage_reporting_consent,omitzero"`
	// UpdateChannel is left out while stable.
	UpdateChannel UpdateChannel `json:"update_channel,omitzero"`
}

// DefaultPreferences is Preferences::default (preferences.rs:3350-3547), the factory document of the full edition. Every slice and map is new on every call.
func DefaultPreferences() Preferences {
	return Preferences{
		DefaultImeMode:               DefaultDefaultImeMode(),
		VoiceInput:                   DefaultVoiceInputPreferences(),
		AiAssistant:                  DefaultAiAssistantPreferences(),
		SentenceAssociation:          DefaultSentenceAssociationPreferences(),
		LocalTranslation:             DefaultLocalTranslationPreferences(),
		TencentTmt:                   DefaultTencentTmtPreferences(),
		AliyunTranslation:            DefaultAliyunTranslationPreferences(),
		FloatingToolbar:              DefaultFloatingToolbarPreferences(),
		ShowCandidatePageNumber:      true,
		ShowCandidateStatus:          true,
		CandidateFollowCursor:        true,
		InputModeHud:                 true,
		InputModeCornerHud:           true,
		ShowCandidateExpandButton:    true,
		WubiCodeHint:                 true,
		WubiAutoCommitUnique:         true,
		WubiFifthCodeTopCommit:       true,
		TouchKeyboardSplitThreshold:  TouchKeyboardSplitThresholdDefault,
		TouchKeyboardSplitGap:        TouchKeyboardSplitGapDefault,
		TouchKeyboardSchemes:         DefaultTouchKeyboardSchemePreferences(),
		TouchKeySpacingTenths:        preferencesDefaultTouchKeySpacingTenths,
		AndroidTextTrackpad:          DefaultTextTrackpadPreferences(),
		TouchRowSpacingTenths:        preferencesDefaultTouchRowSpacingTenths,
		TouchTextEditButtonOrder:     DefaultTextEditButtonOrder(),
		TouchJapaneseToggleInput:     true,
		TouchSpellingEditor:          true,
		TouchQuanpinShift:            true,
		TouchQuickPunctuationSymbols: DefaultTouchQuickSymbols(),
		TouchToolbar:                 DefaultTouchToolbarPreferences(),
		HarmonyToolbar:               DefaultHarmonyToolbarPreferences(),
		ShuangpinPreeditUsesRaw:      true,
		CandidatePageSize:            preferencesDefaultCandidatePageSize,
		CandidateMaxWidth:            preferencesDefaultCandidateMaxWidth,
		CandidateColumns:             preferencesDefaultCandidateColumns,
		NumberRowSelection:           true,
		CandidateFontSize:            preferencesDefaultCandidateFontSize,
		CandidatePreeditFontSize:     preferencesDefaultCandidatePreeditFontSize,
		CandidateScalePercent:        preferencesDefaultCandidateScalePercent,
		CandidateOpacityPercent:      preferencesDefaultCandidateOpacityPercent,
		CandidateFontFamily:          preferencesDefaultCandidateFontFamily,
		CandidateFallbackFonts:       preferencesDefaultCandidateFallbackFonts(),
		Learning:                     true,
		EnterLearnsEnglishWord:       true,
		Quanpin:                      DefaultQuanpinPreferences(),
		QuanpinHelpcode:              DefaultQuanpinHelpcode(),
		ShuangpinHelpcode:            DefaultShuangpinHelpcode(),
		ChinesePunctuation:           true,
		SmartPunctuation:             true,
		SmartPunctuationRepeat:       true,
		SmartPunctuationDirectDigit:  true,
		SmartPunctuationDirectLetter: true,
		SmartPunctuationMigrated:     true,
		PairedPunctuation:            true,
		EnumerationCommaBackslash:    true,
		Navigation:                   DefaultNavigationPreferences(),
		Keybindings:                  DefaultKeybindingPreferences(),
		WordCharacter:                DefaultWordCharacterPreferences(),
		WubiCandidateSelection:       DefaultWubiCandidateSelectionPreferences(),
		BackspaceRevertsSelection:    true,
		Frequency:                    DefaultFrequencyPreferences(),
		MixedInput:                   DefaultMixedInputPreferences(),
		MultilingualInput:            DefaultMultilingualInputPreferences(),
		LocalModes:                   DefaultLocalModePreferences(),
		Plugins:                      DefaultPluginPreferences(),
		GameCompatibility:            DefaultGameCompatibilityPreferences(),
		ClipboardHistoryLimit:        history.DefaultLimit,
		CloudCandidateProvider:       DefaultCloudCandidatePreferences(),
		CandidateTranslationShowPos:  true,
		CandidateFixedBadge:          true,
		CandidateFixedBadgeStyle:     preferencesDefaultCandidateFixedBadgeStyle,
		CandidateAIBadgeStyle:        preferencesDefaultCandidateAIBadgeStyle,
		EnglishSuggestions:           true,
		TranslationAIMigrated:        true,
		KeyboardRerankerMigrated:     true,
		UsageReporting:               true,
	}
}

// preferencesFieldDefaults is what each member reads as when it is missing: Default, except show_app_logo, cloud_candidates and candidate_translations (enabled_by_default), the three migration markers (false), touch_keyboard_schemes (TouchKeyboardSchemePreferences::without_stored_list) and the four required members, which have no default (the zero value here; reading reports them missing).
func preferencesFieldDefaults() Preferences {
	p := DefaultPreferences()
	p.ShowAppLogo = true
	p.CloudCandidates = true
	p.CandidateTranslations = true
	p.SmartPunctuationMigrated = false
	p.TranslationAIMigrated = false
	p.KeyboardRerankerMigrated = false
	p.TouchKeyboardSchemes = TouchKeyboardSchemePreferencesWithoutStoredList()
	p.Scheme = 0
	p.CandidatePageSize = 0
	p.Learning = false
	p.ChinesePunctuation = false
	return p
}

// preferencesRequired are the members without a default, in declaration order, which serde reports missing in.
var preferencesRequired = []string{"scheme", "candidate_page_size", "learning", "chinese_punctuation"}

// preferencesOmitWhenEqual are the members whose skip_serializing_if is not Go's zero value (is_true and the two split predicates), by serde name, with the value that is left out.
var preferencesOmitWhenEqual = map[string]any{
	"touch_keyboard_split_threshold": TouchKeyboardSplitThresholdDefault,
	"touch_keyboard_split_gap":       TouchKeyboardSplitGapDefault,
	"touch_japanese_toggle_input":    true,
	"touch_spelling_editor":          true,
	"touch_quanpin_shift":            true,
	"enter_learns_english_word":      true,
	"enumeration_comma_backslash":    true,
	"backspace_reverts_selection":    true,
}

// preferencesJSONName is the member name of a field's json tag.
func preferencesJSONName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	return name
}

// preferencesWire is the written form of Preferences, built once from the struct itself so the two cannot drift: the same fields in the same order, except that each member of preferencesOmitWhenEqual becomes a pointer tagged omitzero, which MarshalJSON leaves nil while the field holds the value that is left out. omit lists those fields by index.
var preferencesWire = sync.OnceValues(func() (reflect.Type, map[int]any) {
	t := reflect.TypeFor[Preferences]()
	fields := make([]reflect.StructField, t.NumField())
	omit := map[int]any{}
	for i := range t.NumField() {
		field := t.Field(i)
		wire := reflect.StructField{Name: field.Name, Type: field.Type, Tag: field.Tag}
		name := preferencesJSONName(field)
		if value, ok := preferencesOmitWhenEqual[name]; ok {
			if reflect.TypeOf(value) != field.Type {
				panic("prefs: the omitted value of " + name + " is not of its field's type")
			}
			wire.Type = reflect.PointerTo(field.Type)
			wire.Tag = reflect.StructTag(`json:"` + name + `,omitzero"`)
			omit[i] = value
		}
		fields[i] = wire
	}
	if len(omit) != len(preferencesOmitWhenEqual) {
		panic("prefs: preferencesOmitWhenEqual names a member Preferences does not have")
	}
	return reflect.StructOf(fields), omit
})

// MarshalJSON writes the members in declaration order with the omissions of the Rust skip_serializing_if attributes.
func (p Preferences) MarshalJSON() ([]byte, error) {
	wireType, omit := preferencesWire()
	wire := reflect.New(wireType).Elem()
	source := reflect.ValueOf(p)
	for i := range source.NumField() {
		field := source.Field(i)
		value, special := omit[i]
		if !special {
			wire.Field(i).Set(field)
			continue
		}
		if field.Interface() == value {
			continue
		}
		pointer := reflect.New(field.Type())
		pointer.Elem().Set(field)
		wire.Field(i).Set(pointer)
	}
	return sjson.Marshal(wire.Interface())
}

// preferencesPlain is Preferences without its methods, for decoding.
type preferencesPlain Preferences

// preferencesDecode reads a document: the members with a deserialize_with of their own are shadowed by fields of the outer struct, which take precedence over the embedded ones of the same name.
type preferencesDecode struct {
	preferencesPlain
	TouchNineKeySidebarSymbols      preferencesSidebarSymbols `json:"touch_nine_key_sidebar_symbols"`
	TouchNineKeyDigitSidebarSymbols preferencesSidebarSymbols `json:"touch_nine_key_digit_sidebar_symbols"`
	UsageReportingConsent           preferencesLenientConsent `json:"usage_reporting_consent"`
}

// UnmarshalJSON reads a document as the derived Deserialize does: members missing from the input take their field defaults (preferencesFieldDefaults), unknown members are skipped, the two nine-key sidebar lists and the reporting consent are read leniently, and after the members present were read a missing required member fails with "missing field `x`".
func (p *Preferences) UnmarshalJSON(data []byte) error {
	// serde 的结构体不能从标量读取；自定义解码错误保留 Rust 的类型名。
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] != '{' && trimmed[0] != '[' {
		return serde.StructTypeError(trimmed, "Preferences")
	}
	defaults := preferencesFieldDefaults()
	decoded := preferencesDecode{
		preferencesPlain:                preferencesPlain(defaults),
		TouchNineKeySidebarSymbols:      preferencesSidebarSymbols(defaults.TouchNineKeySidebarSymbols),
		TouchNineKeyDigitSidebarSymbols: preferencesSidebarSymbols(defaults.TouchNineKeyDigitSidebarSymbols),
		UsageReportingConsent:           preferencesLenientConsent{consent: defaults.UsageReportingConsent},
	}
	if err := sjson.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if err := sectionsInputRequire(data, preferencesRequired...); err != nil {
		return err
	}
	result := Preferences(decoded.preferencesPlain)
	result.TouchNineKeySidebarSymbols = []string(decoded.TouchNineKeySidebarSymbols)
	result.TouchNineKeyDigitSidebarSymbols = []string(decoded.TouchNineKeyDigitSidebarSymbols)
	result.UsageReportingConsent = decoded.UsageReportingConsent.consent
	*p = result
	return nil
}

// preferencesSidebarSymbols is deserialize_nine_key_sidebar_symbols (preferences.rs:3252-3265): an array of any JSON values, the strings kept and normalized item by item (NormalizeNineKeySidebarSymbols); a value that is not an array fails.
type preferencesSidebarSymbols []string

func (s *preferencesSidebarSymbols) UnmarshalJSON(data []byte) error {
	var values []any
	if err := sjson.Unmarshal(data, &values); err != nil {
		return err
	}
	symbols := make([]string, 0, len(values))
	for _, value := range values {
		if symbol, ok := value.(string); ok {
			symbols = append(symbols, symbol)
		}
	}
	*s = NormalizeNineKeySidebarSymbols(symbols)
	return nil
}

// ActiveHelpcode is Preferences::active_helpcode (preferences.rs:3645-3651): the helpcode settings of the current scheme.
func (p Preferences) ActiveHelpcode() HelpcodePreferences {
	return ActiveHelpcode(p.Scheme, p.QuanpinHelpcode, p.ShuangpinHelpcode)
}

// preferencesEditionOffers is the TouchSchemeOffers impl of Edition (preferences.rs:1002-1011).
type preferencesEditionOffers struct{ edition *edition.Edition }

func (o preferencesEditionOffers) OffersTouchScheme(scheme TouchKeyboardScheme) bool {
	return o.edition.OffersTouchScheme(scheme.String())
}

func (o preferencesEditionOffers) InputSchemeCount() int { return len(o.edition.InputSchemes) }

// PreferencesForEdition is Preferences::for_edition (preferences.rs:3653-3667): Default with the edition's default scheme (and LastChineseScheme pointing at it when that is not quanpin), the edition table's preference_defaults laid over it, and the touch keyboard schemes narrowed to those the edition offers. The full edition gets Default. The edition table is part of the build and its default schemes are checked when it is parsed, so an unknown default scheme panics.
func PreferencesForEdition(e *edition.Edition) Preferences {
	p := DefaultPreferences()
	scheme, ok := ParseInputScheme(e.DefaultScheme)
	if !ok {
		panic("prefs: edition " + e.ID + " has an unknown default scheme " + e.DefaultScheme)
	}
	if scheme != p.Scheme {
		p.Scheme = scheme
		p.LastChineseScheme = nil
		if chinese, ok := ChineseSchemeOf(scheme); ok {
			p.LastChineseScheme = &chinese
		}
	}
	if mixed := e.PreferenceDefaults.WubiMixedPinyin; mixed != nil {
		p.WubiMixedPinyin = *mixed
	}
	p.TouchKeyboardSchemes = TouchKeyboardSchemePreferencesForEdition(preferencesEditionOffers{e})
	return p
}

// RestoredToDefaults is Preferences::restored_to_defaults (preferences.rs:3669-3683): RestoredToDefaultsFor the full edition.
func (p Preferences) RestoredToDefaults() Preferences {
	return p.RestoredToDefaultsFor(edition.Full())
}

// RestoredToDefaultsFor is Preferences::restored_to_defaults_for (preferences.rs:3685-3735): every setting back to the edition's default except what the user cannot simply retype. The voice, AI, translation and cloud storage services keep their credentials together with the provider, endpoint and model they belong to (and the downloaded local model path), Aliyun keeps its whole section but is turned off, the cloud candidate provider and the proxy stay, and fuzzy_pinyin.seeded stays because it records the one-time seeding rather than a setting. Maps are copied, so the result shares nothing mutable with p.
func (p Preferences) RestoredToDefaultsFor(e *edition.Edition) Preferences {
	next := PreferencesForEdition(e)

	voice, from := &next.VoiceInput, p.VoiceInput
	voice.ASRProvider = from.ASRProvider
	voice.ASRAppKey = from.ASRAppKey
	voice.ASRToken = from.ASRToken
	voice.ASRTokens = maps.Clone(from.ASRTokens)
	voice.ASREndpoint = from.ASREndpoint
	voice.ASRModel = from.ASRModel
	voice.ASRModelPath = from.ASRModelPath
	voice.ASRModelMirror = from.ASRModelMirror
	voice.ASRResourceID = from.ASRResourceID
	voice.DoubaoAuthMode = from.DoubaoAuthMode
	voice.PolishProvider = from.PolishProvider
	voice.PolishToken = from.PolishToken
	voice.PolishTokens = maps.Clone(from.PolishTokens)
	voice.PolishEndpoint = from.PolishEndpoint
	voice.PolishModel = from.PolishModel

	ai := &next.AiAssistant
	ai.Provider = p.AiAssistant.Provider
	ai.Model = p.AiAssistant.Model
	ai.Token = p.AiAssistant.Token
	ai.Tokens = maps.Clone(p.AiAssistant.Tokens)
	ai.Endpoint = p.AiAssistant.Endpoint

	next.CustomTranslation.Endpoint = p.CustomTranslation.Endpoint
	next.CustomTranslation.APIKey = p.CustomTranslation.APIKey

	next.TencentTmt.SecretID = p.TencentTmt.SecretID
	next.TencentTmt.SecretKey = p.TencentTmt.SecretKey
	next.TencentTmt.Region = p.TencentTmt.Region

	next.AliyunTranslation = p.AliyunTranslation
	next.AliyunTranslation.Enabled = false

	next.Niutrans.AppID = p.Niutrans.AppID
	next.Niutrans.APIKey = p.Niutrans.APIKey

	// The relay keeps its address and token as a pair, for the same reason as the service endpoints above; the proxy stays because the kept credentials are only usable through it.
	next.CloudClipboardRelay = p.CloudClipboardRelay
	next.CloudClipboardWebDav = p.CloudClipboardWebDav
	next.DictionarySyncWebDav = p.DictionarySyncWebDav
	next.CloudCandidateProvider = p.CloudCandidateProvider
	next.Network = p.Network

	next.FuzzyPinyin.Seeded = p.FuzzyPinyin.Seeded
	return next
}
