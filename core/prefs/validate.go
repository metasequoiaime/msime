package prefs

import (
	"errors"
	"slices"
	"strings"

	"msime/core/base/text"
	"msime/core/clipboard/history"
	"msime/core/keychord"
)

// Preferences::validate (preferences.rs:3862-4157) and the PreferencesError kinds (preferences.rs:4188-4334).

// PreferencesErrorKind is the variant of PreferencesError. The validation kinds are what Preferences.Validate fails with; Conflict, UnsupportedFormat, RevisionExhausted, DocumentTooLarge, InvalidPatch, Io and Json are the store's and the patch's. crates/settings-host/src/settings.rs:28-47 maps the kinds to the error codes the settings pages act on.
type PreferencesErrorKind uint8

const (
	PreferencesInvalidTextEditButtonOrder PreferencesErrorKind = iota + 1
	PreferencesInvalidHelpcodeTriggerKey
	PreferencesInvalidWubiCandidateSelection
	PreferencesInvalidFloatingToolbar
	PreferencesInvalidAiAssistant
	PreferencesInvalidNetwork
	PreferencesInvalidVoiceInput
	PreferencesInvalidVoicePause
	PreferencesInvalidLocalTranslation
	PreferencesInvalidCustomTranslation
	PreferencesInvalidTencentTmt
	PreferencesInvalidAliyunTranslation
	PreferencesInvalidNiuTrans
	PreferencesInvalidPageSize
	PreferencesInvalidAdaptiveCandidateLayout
	PreferencesInvalidTouchKeyboardSpacing
	PreferencesInvalidTouchKeyboardSplit
	PreferencesInvalidTextTrackpad
	PreferencesInvalidTouchQuickSymbols
	PreferencesInvalidTouchNineKeySidebarSymbols
	PreferencesInvalidTouchKeyboardSchemes
	PreferencesInvalidShuangpinCustomProfile
	PreferencesInvalidNineKeyShuangpinCustomProfile
	PreferencesInvalidTouchKeyboardSkinDesign
	PreferencesInvalidAndroidKeyboardSkinChoice
	PreferencesInvalidCustomThemeBase
	PreferencesInvalidCandidateFontSize
	PreferencesInvalidCandidateWindowStyle
	PreferencesInvalidCandidateTextColor
	PreferencesInvalidCandidateNumberColor
	PreferencesInvalidCandidateAccentColor
	PreferencesInvalidCandidateSelectedColor
	PreferencesInvalidCandidateSelectedTextColor
	PreferencesInvalidCandidateHoverColor
	PreferencesInvalidCandidateSurfaceColor
	PreferencesInvalidCandidateBorderColor
	PreferencesInvalidCandidateFontFamily
	PreferencesInvalidCandidateSkin
	PreferencesConflictingKeyBindings
	PreferencesInvalidToggleHotkey
	PreferencesConflictingToggleHotkeys
	PreferencesInvalidFrequency
	PreferencesInvalidMixedInput
	PreferencesInvalidPlugins
	PreferencesInvalidGameCompatibility
	PreferencesInvalidAppInputModeRules
	PreferencesInvalidVimModeApps
	PreferencesInvalidCrossCommitSpacingApps
	PreferencesInvalidCloudClipboardRelay
	PreferencesInvalidCloudClipboardWebDav
	PreferencesInvalidDictionarySyncWebDav
	PreferencesInvalidCloudCandidateProvider
	PreferencesInvalidClipboardHistoryLimit
	PreferencesInvalidPatch
	PreferencesConflict
	PreferencesUnsupportedFormat
	PreferencesRevisionExhausted
	PreferencesDocumentTooLarge
	PreferencesIo
	PreferencesJSON
)

// preferencesErrorTexts are the Rust variant names and their thiserror messages, indexed by kind. Io and Json append the wrapped error.
var preferencesErrorTexts = [...]struct{ name, message string }{
	PreferencesInvalidTextEditButtonOrder:           {"InvalidTextEditButtonOrder", "text edit button order must contain each side action once"},
	PreferencesInvalidHelpcodeTriggerKey:            {"InvalidHelpcodeTriggerKey", "辅助码触发键必须为空或 ; / \\ ` = 中的一个标点"},
	PreferencesInvalidWubiCandidateSelection:        {"InvalidWubiCandidateSelection", "五笔二三候选键必须是两个不同的单个 ASCII 标点"},
	PreferencesInvalidFloatingToolbar:               {"InvalidFloatingToolbar", "floating toolbar settings are invalid"},
	PreferencesInvalidAiAssistant:                   {"InvalidAiAssistant", "AI assistant provider or candidate limit is invalid"},
	PreferencesInvalidNetwork:                       {"InvalidNetwork", "网络代理地址必须是 host:port（可带 http:// 或 https:// 前缀），不能包含用户名、路径、查询或片段"},
	PreferencesInvalidVoiceInput:                    {"InvalidVoiceInput", "voice recognition or polishing provider is not supported"},
	PreferencesInvalidVoicePause:                    {"InvalidVoicePause", "本地识别停顿时间须为 500–5000 毫秒、步进 100，判停灵敏度须为 10–90"},
	PreferencesInvalidLocalTranslation:              {"InvalidLocalTranslation", "local translation target language is invalid"},
	PreferencesInvalidCustomTranslation:             {"InvalidCustomTranslation", "custom translation endpoint or API key is invalid"},
	PreferencesInvalidTencentTmt:                    {"InvalidTencentTmt", "Tencent translation credentials or region are invalid"},
	PreferencesInvalidAliyunTranslation:             {"InvalidAliyunTranslation", "阿里云翻译凭据、地域、版本或场景无效"},
	PreferencesInvalidNiuTrans:                      {"InvalidNiuTrans", "NiuTrans translation credentials are invalid"},
	PreferencesInvalidPageSize:                      {"InvalidPageSize", "candidate page size must be between 1 and 10"},
	PreferencesInvalidAdaptiveCandidateLayout:       {"InvalidAdaptiveCandidateLayout", "候选词框最大宽度须为 160–1200pt，每行候选词列数须为 1–10"},
	PreferencesInvalidTouchKeyboardSpacing:          {"InvalidTouchKeyboardSpacing", "touch keyboard key spacing must be 3.0-6.0 and row spacing must be 4.0-10.0"},
	PreferencesInvalidTouchKeyboardSplit:            {"InvalidTouchKeyboardSplit", "分离键盘启用宽度须为 480–1000、步进 20，中间空隙须为 10–40%、步进 5"},
	PreferencesInvalidTextTrackpad:                  {"InvalidTextTrackpad", "触控板水平步长须为 4–48 dp，垂直步长须为 8–96 dp"},
	PreferencesInvalidTouchQuickSymbols:             {"InvalidTouchQuickSymbols", "快捷符号必须是去重的单字素列表，最多十二项且不含空白或控制字符"},
	PreferencesInvalidTouchNineKeySidebarSymbols:    {"InvalidTouchNineKeySidebarSymbols", "九键左侧符号栏必须是去重的列表，最多三十项、用空格连起来不超过 200 个 UTF-16 单元，每项最多四个码位且不含空白或控制字符"},
	PreferencesInvalidTouchKeyboardSchemes:          {"InvalidTouchKeyboardSchemes", "at least one touch keyboard scheme must be enabled and the selection must be visible"},
	PreferencesInvalidShuangpinCustomProfile:        {"InvalidShuangpinCustomProfile", "custom shuangpin profile table is too large or has non-ASCII units or keys"},
	PreferencesInvalidNineKeyShuangpinCustomProfile: {"InvalidNineKeyShuangpinCustomProfile", "nine-key shuangpin custom table is too large or has non-ASCII units or keys"},
	PreferencesInvalidTouchKeyboardSkinDesign:       {"InvalidTouchKeyboardSkinDesign", "custom theme keyboard design is invalid"},
	PreferencesInvalidAndroidKeyboardSkinChoice:     {"InvalidAndroidKeyboardSkinChoice", "Android 键盘皮肤选择不是有效主题或设计库 id"},
	PreferencesInvalidCustomThemeBase:               {"InvalidCustomThemeBase", "custom theme base must be system or a built-in theme"},
	PreferencesInvalidCandidateFontSize:             {"InvalidCandidateFontSize", "candidate font size must be between 12 and 32"},
	PreferencesInvalidCandidateWindowStyle:          {"InvalidCandidateWindowStyle", "candidate window scale must be 50-200%, opacity 50-100%, corner radius 0-32 and padding 0-16"},
	PreferencesInvalidCandidateTextColor:            {"InvalidCandidateTextColor", "candidate text color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateNumberColor:          {"InvalidCandidateNumberColor", "candidate number color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateAccentColor:          {"InvalidCandidateAccentColor", "candidate accent color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateSelectedColor:        {"InvalidCandidateSelectedColor", "candidate selected color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateSelectedTextColor:    {"InvalidCandidateSelectedTextColor", "candidate selected text color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateHoverColor:           {"InvalidCandidateHoverColor", "candidate hover color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateSurfaceColor:         {"InvalidCandidateSurfaceColor", "candidate surface color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateBorderColor:          {"InvalidCandidateBorderColor", "candidate border color must be #RRGGBB or omitted"},
	PreferencesInvalidCandidateFontFamily:           {"InvalidCandidateFontFamily", "candidate font family must be non-empty, contain no control characters, and be at most 128 bytes"},
	PreferencesInvalidCandidateSkin:                 {"InvalidCandidateSkin", "custom theme candidate skin identifier is invalid"},
	PreferencesConflictingKeyBindings:               {"ConflictingKeyBindings", "word-to-character and paging cannot use the same keys"},
	PreferencesInvalidToggleHotkey:                  {"InvalidToggleHotkey", "切换热键必须是合法的快捷键组合；留空表示不绑定"},
	PreferencesConflictingToggleHotkeys:             {"ConflictingToggleHotkeys", "切换热键不能互相相同，也不能和已启用的快捷键相同"},
	PreferencesInvalidFrequency:                     {"InvalidFrequency", "frequency trigger count and linear step must be between 1 and 10"},
	PreferencesInvalidMixedInput:                    {"InvalidMixedInput", "mixed English minimum prefix must be between 1 and 8"},
	PreferencesInvalidPlugins:                       {"InvalidPlugins", "plugin settings are invalid"},
	PreferencesInvalidGameCompatibility:             {"InvalidGameCompatibility", "game compatibility process names must be distinct .exe base names of at most 64 characters, at most 32 in total"},
	PreferencesInvalidAppInputModeRules:             {"InvalidAppInputModeRules", "app input mode rules must use distinct application identifiers of at most 64 bytes without control characters or path separators, at most 32 in total"},
	PreferencesInvalidVimModeApps:                   {"InvalidVimModeApps", "vim mode app identifiers must be distinct of at most 64 bytes without control characters or path separators, at most 32 in total"},
	PreferencesInvalidCrossCommitSpacingApps:        {"InvalidCrossCommitSpacingApps", "cross-commit spacing app identifiers must be distinct of at most 64 bytes without control characters or path separators, at most 32 in total"},
	PreferencesInvalidCloudClipboardRelay:           {"InvalidCloudClipboardRelay", "cloud clipboard relay needs an https address (http only for loopback) without query, fragment or credentials, and a token of 16-256 printable ASCII characters"},
	PreferencesInvalidCloudClipboardWebDav:          {"InvalidCloudClipboardWebDav", "cloud clipboard webdav needs an https address (http only for loopback) without query, fragment or credentials, an account without a colon and an app password, and cannot be set together with a relay"},
	PreferencesInvalidDictionarySyncWebDav:          {"InvalidDictionarySyncWebDav", "dictionary sync webdav needs an https address (http only for loopback) without query, fragment or credentials, an account without a colon and an app password"},
	PreferencesInvalidCloudCandidateProvider:        {"InvalidCloudCandidateProvider", "云候选配置无效：请检查地址、方法、请求头、JSON 模板、响应路径和超时（100–10000 毫秒）"},
	PreferencesInvalidClipboardHistoryLimit:         {"InvalidClipboardHistoryLimit", "clipboard history limit must be one of 50, 100, 200, 500 or 1000"},
	PreferencesInvalidPatch:                         {"InvalidPatch", "preferences patch must be an object with supported fields"},
	PreferencesConflict:                             {"Conflict", "preferences changed; reload before saving"},
	PreferencesUnsupportedFormat:                    {"UnsupportedFormat", "unsupported preferences format"},
	PreferencesRevisionExhausted:                    {"RevisionExhausted", "preferences revision exhausted"},
	PreferencesDocumentTooLarge:                     {"DocumentTooLarge", "preferences document is too large"},
	PreferencesIo:                                   {"Io", "preferences storage failed: "},
	PreferencesJSON:                                 {"Json", "invalid preferences document: "},
}

// String is the Rust variant name.
func (k PreferencesErrorKind) String() string {
	if int(k) < len(preferencesErrorTexts) && preferencesErrorTexts[k].name != "" {
		return preferencesErrorTexts[k].name
	}
	return "PreferencesErrorKind(?)"
}

// PreferencesError is the Rust PreferencesError: a kind, and for PreferencesIo and PreferencesJSON the wrapped error. Error is the thiserror message.
type PreferencesError struct {
	Kind PreferencesErrorKind
	Err  error
}

func (e *PreferencesError) Error() string {
	if int(e.Kind) >= len(preferencesErrorTexts) || preferencesErrorTexts[e.Kind].name == "" {
		return "preferences error"
	}
	message := preferencesErrorTexts[e.Kind].message
	if e.Kind == PreferencesIo || e.Kind == PreferencesJSON {
		if e.Err != nil {
			return message + e.Err.Error()
		}
	}
	return message
}

func (e *PreferencesError) Unwrap() error { return e.Err }

// Is matches another *PreferencesError of the same kind, so errors.Is(err, &PreferencesError{Kind: k}) tests the kind.
func (e *PreferencesError) Is(target error) bool {
	t, ok := target.(*PreferencesError)
	return ok && t.Kind == e.Kind && t.Err == nil
}

// PreferencesErrorKindOf is the kind of a PreferencesError in err's chain, 0 when there is none.
func PreferencesErrorKindOf(err error) PreferencesErrorKind {
	var e *PreferencesError
	if errors.As(err, &e) {
		return e.Kind
	}
	return 0
}

func preferencesFail(kind PreferencesErrorKind) error { return &PreferencesError{Kind: kind} }

// preferencesCustomThemeKinds maps CustomTheme.Validate's errors to their PreferencesError kinds.
var preferencesCustomThemeKinds = map[CustomThemeError]PreferencesErrorKind{
	CustomThemeInvalidBase:                       PreferencesInvalidCustomThemeBase,
	CustomThemeInvalidKeyboardDesign:             PreferencesInvalidTouchKeyboardSkinDesign,
	CustomThemeInvalidCandidateTextColor:         PreferencesInvalidCandidateTextColor,
	CustomThemeInvalidCandidateNumberColor:       PreferencesInvalidCandidateNumberColor,
	CustomThemeInvalidCandidateAccentColor:       PreferencesInvalidCandidateAccentColor,
	CustomThemeInvalidCandidateSelectedColor:     PreferencesInvalidCandidateSelectedColor,
	CustomThemeInvalidCandidateSelectedTextColor: PreferencesInvalidCandidateSelectedTextColor,
	CustomThemeInvalidCandidateHoverColor:        PreferencesInvalidCandidateHoverColor,
	CustomThemeInvalidCandidateSurfaceColor:      PreferencesInvalidCandidateSurfaceColor,
	CustomThemeInvalidCandidateBorderColor:       PreferencesInvalidCandidateBorderColor,
	CustomThemeInvalidCandidateSkin:              PreferencesInvalidCandidateSkin,
}

// preferencesValidFontFamily is valid_font_family (preferences.rs:52-54): non-empty, at most 128 bytes, no control character.
func preferencesValidFontFamily(value string) bool {
	return value != "" && text.IsBoundedText(value, 128)
}

// preferencesHelpcodeTriggerKeys are the helpcode trigger keys a document may hold.
var preferencesHelpcodeTriggerKeys = []string{"", ";", "/", "\\", "`", "="}

// Validate is Preferences::validate (preferences.rs:3862-4157): nil, or a *PreferencesError of the first check that fails, in the Rust order.
func (p Preferences) Validate() error {
	expected := DefaultTextEditButtonOrder()
	if len(p.TouchTextEditButtonOrder) != len(expected) {
		return preferencesFail(PreferencesInvalidTextEditButtonOrder)
	}
	for _, button := range expected {
		if !slices.Contains(p.TouchTextEditButtonOrder, button) {
			return preferencesFail(PreferencesInvalidTextEditButtonOrder)
		}
	}
	for _, helpcode := range []HelpcodePreferences{p.QuanpinHelpcode, p.ShuangpinHelpcode} {
		if !slices.Contains(preferencesHelpcodeTriggerKeys, helpcode.TriggerKey) {
			return preferencesFail(PreferencesInvalidHelpcodeTriggerKey)
		}
	}
	if !p.CloudCandidateProvider.Validate() {
		return preferencesFail(PreferencesInvalidCloudCandidateProvider)
	}
	if !slices.ContainsFunc(history.Limits[:], func(limit int) bool { return limit >= 0 && uint(limit) == p.ClipboardHistoryLimit }) {
		return preferencesFail(PreferencesInvalidClipboardHistoryLimit)
	}
	if !p.WubiCandidateSelection.Validate() {
		return preferencesFail(PreferencesInvalidWubiCandidateSelection)
	}
	if p.WubiCandidateSelection.Enabled {
		edgeKeys := "[]"
		if p.WordCharacter.Keys == WordCharacterMinusEqual {
			edgeKeys = "-="
		}
		for _, key := range []string{p.WubiCandidateSelection.SecondKey, p.WubiCandidateSelection.ThirdKey} {
			// str::contains on &str: a substring test, as in Rust (Validate above has made each key one byte).
			if (p.Navigation.CommaPeriod && strings.Contains(",.", key)) ||
				(p.Navigation.MinusEqual && strings.Contains("-=", key)) ||
				(p.Navigation.Brackets && strings.Contains("[]", key)) ||
				(p.WordCharacter.Enabled && strings.Contains(edgeKeys, key)) {
				return preferencesFail(PreferencesConflictingKeyBindings)
			}
		}
	}
	if _, issue := p.AliyunTranslation.Issue(); issue {
		return preferencesFail(PreferencesInvalidAliyunTranslation)
	}
	if !p.TencentTmt.Validate() {
		return preferencesFail(PreferencesInvalidTencentTmt)
	}
	if !p.Niutrans.Validate() {
		return preferencesFail(PreferencesInvalidNiuTrans)
	}
	if !p.LocalTranslation.Validate() {
		return preferencesFail(PreferencesInvalidLocalTranslation)
	}
	if !p.CustomTranslation.Validate() {
		return preferencesFail(PreferencesInvalidCustomTranslation)
	}
	if !p.AiAssistant.Validate() {
		return preferencesFail(PreferencesInvalidAiAssistant)
	}
	if !p.Network.Validate() {
		return preferencesFail(PreferencesInvalidNetwork)
	}
	voice := p.VoiceInput
	if !slices.Contains(ASRProviders[:], voice.ASRProvider) || !slices.Contains(PolishProviders[:], voice.PolishProvider) || !ValidModelPath(voice.ASRModelPath) || !ValidModelMirror(voice.ASRModelMirror) {
		return preferencesFail(PreferencesInvalidVoiceInput)
	}
	if !voice.ValidPause() {
		return preferencesFail(PreferencesInvalidVoicePause)
	}
	if p.FloatingToolbar.ScalePercent < 50 || p.FloatingToolbar.ScalePercent > 200 || p.FloatingToolbar.FontSize < 12 || p.FloatingToolbar.FontSize > 48 {
		return preferencesFail(PreferencesInvalidFloatingToolbar)
	}
	if p.MixedInput.MinimumPrefix < 1 || p.MixedInput.MinimumPrefix > 8 || p.MixedInput.FirstPageCount < 1 || p.MixedInput.FirstPageCount > 3 {
		return preferencesFail(PreferencesInvalidMixedInput)
	}
	if !p.Plugins.Validate() {
		return preferencesFail(PreferencesInvalidPlugins)
	}
	if !p.ShuangpinCustomProfile.Validate() {
		return preferencesFail(PreferencesInvalidShuangpinCustomProfile)
	}
	if !p.NineKeyShuangpinCustomProfile.Validate() {
		return preferencesFail(PreferencesInvalidNineKeyShuangpinCustomProfile)
	}
	if !p.GameCompatibility.Validate() {
		return preferencesFail(PreferencesInvalidGameCompatibility)
	}
	if !ValidAppInputModeRules(p.AppInputModeRules) {
		return preferencesFail(PreferencesInvalidAppInputModeRules)
	}
	if !ValidAppIdentifierList(p.VimModeApps) {
		return preferencesFail(PreferencesInvalidVimModeApps)
	}
	if !ValidAppIdentifierList(p.CrossCommitSpacingExcludedApps) {
		return preferencesFail(PreferencesInvalidCrossCommitSpacingApps)
	}
	if !p.CloudClipboardRelay.Validate() {
		return preferencesFail(PreferencesInvalidCloudClipboardRelay)
	}
	if !p.CloudClipboardWebDav.Validate() || (p.CloudClipboardWebDav.IsConfigured() && p.CloudClipboardRelay.IsConfigured()) {
		return preferencesFail(PreferencesInvalidCloudClipboardWebDav)
	}
	if !p.DictionarySyncWebDav.Validate() {
		return preferencesFail(PreferencesInvalidDictionarySyncWebDav)
	}
	if p.Frequency.TriggerCount < 1 || p.Frequency.TriggerCount > 10 || p.Frequency.LinearStep < 1 || p.Frequency.LinearStep > 10 {
		return preferencesFail(PreferencesInvalidFrequency)
	}
	if p.CandidatePageSize < 1 || p.CandidatePageSize > MaxCandidatePageSize {
		return preferencesFail(PreferencesInvalidPageSize)
	}
	if p.CandidateMaxWidth < 160 || p.CandidateMaxWidth > 1200 || p.CandidateColumns < 1 || p.CandidateColumns > 10 {
		return preferencesFail(PreferencesInvalidAdaptiveCandidateLayout)
	}
	if !p.AndroidTextTrackpad.Validate() {
		return preferencesFail(PreferencesInvalidTextTrackpad)
	}
	if p.TouchKeySpacingTenths < 30 || p.TouchKeySpacingTenths > 60 || p.TouchRowSpacingTenths < 40 || p.TouchRowSpacingTenths > 100 || p.TouchKeyboardHeightAdjustment < -12 || p.TouchKeyboardHeightAdjustment > 48 {
		return preferencesFail(PreferencesInvalidTouchKeyboardSpacing)
	}
	threshold, gap := p.TouchKeyboardSplitThreshold, p.TouchKeyboardSplitGap
	if threshold < TouchKeyboardSplitThresholdMin || threshold > TouchKeyboardSplitThresholdMax || (threshold-TouchKeyboardSplitThresholdMin)%TouchKeyboardSplitThresholdStep != 0 ||
		gap < TouchKeyboardSplitGapMin || gap > TouchKeyboardSplitGapMax || (gap-TouchKeyboardSplitGapMin)%TouchKeyboardSplitGapStep != 0 {
		return preferencesFail(PreferencesInvalidTouchKeyboardSplit)
	}
	if !slices.Equal(p.TouchQuickPunctuationSymbols, NormalizeTouchQuickSymbols(p.TouchQuickPunctuationSymbols)) {
		return preferencesFail(PreferencesInvalidTouchQuickSymbols)
	}
	for _, symbols := range [][]string{p.TouchNineKeySidebarSymbols, p.TouchNineKeyDigitSidebarSymbols} {
		if !slices.Equal(symbols, NormalizeNineKeySidebarSymbols(symbols)) {
			return preferencesFail(PreferencesInvalidTouchNineKeySidebarSymbols)
		}
	}
	if err := p.CustomTheme.Validate(); err != nil {
		var themeErr CustomThemeError
		if errors.As(err, &themeErr) {
			if kind, ok := preferencesCustomThemeKinds[themeErr]; ok {
				return preferencesFail(kind)
			}
		}
		panic("prefs: CustomTheme.Validate returned an error without a PreferencesError kind: " + err.Error())
	}
	for _, choice := range []*string{p.AndroidKeyboardSkinLight, p.AndroidKeyboardSkinDark} {
		if choice != nil && !ValidAndroidKeyboardSkinChoice(*choice) {
			return preferencesFail(PreferencesInvalidAndroidKeyboardSkinChoice)
		}
	}
	schemes := p.TouchKeyboardSchemes
	if schemes.Enabled.Len() == 0 || (schemes.Selected != nil && !schemes.Enabled.Contains(*schemes.Selected)) {
		return preferencesFail(PreferencesInvalidTouchKeyboardSchemes)
	}
	if p.CandidateFontSize < 12 || p.CandidateFontSize > 32 || p.CandidatePreeditFontSize < 12 || p.CandidatePreeditFontSize > 32 {
		return preferencesFail(PreferencesInvalidCandidateFontSize)
	}
	if size := p.CandidateTranslationFontSize; size != nil && (*size < 12 || *size > 32) {
		return preferencesFail(PreferencesInvalidCandidateFontSize)
	}
	if !p.validCandidateWindowStyle() {
		return preferencesFail(PreferencesInvalidCandidateWindowStyle)
	}
	// Font family names are Unicode display names, not paths or identifiers; the UTF-8 byte budget stays while localized families are allowed.
	if !preferencesValidFontFamily(p.CandidateFontFamily) {
		return preferencesFail(PreferencesInvalidCandidateFontFamily)
	}
	if font := p.CandidateEnglishFont; font != nil && !preferencesValidFontFamily(*font) {
		return preferencesFail(PreferencesInvalidCandidateFontFamily)
	}
	// The 32 ordered supplementary families of Windows appearance.ts.
	if len(p.CandidateFallbackFonts) > 32 || slices.ContainsFunc(p.CandidateFallbackFonts, func(font string) bool { return !preferencesValidFontFamily(font) }) {
		return preferencesFail(PreferencesInvalidCandidateFontFamily)
	}
	paging := p.Navigation.Brackets
	if p.WordCharacter.Keys == WordCharacterMinusEqual {
		paging = p.Navigation.MinusEqual
	}
	if p.WordCharacter.Enabled && paging {
		return preferencesFail(PreferencesConflictingKeyBindings)
	}
	return p.validateToggleHotkeys()
}

// validCandidateWindowStyle is the InvalidCandidateWindowStyle check: scale 50-200, opacity 50-100, the two corner radii at most 32, every padding and the spacing at most 16.
func (p Preferences) validCandidateWindowStyle() bool {
	if p.CandidateScalePercent < 50 || p.CandidateScalePercent > 200 || p.CandidateOpacityPercent < 50 || p.CandidateOpacityPercent > 100 {
		return false
	}
	for _, radius := range []*uint8{p.CandidateCornerRadius, p.CandidateItemCornerRadius} {
		if radius != nil && *radius > 32 {
			return false
		}
	}
	for _, padding := range []*uint8{p.CandidatePadding, p.CandidatePaddingHorizontal, p.CandidatePaddingVertical, p.CandidateItemPaddingHorizontal, p.CandidateItemPaddingVertical, p.CandidateItemSpacing} {
		if padding != nil && *padding > 16 {
			return false
		}
	}
	return true
}

// validateToggleHotkeys is the toggle hotkey check (preferences.rs:4131-4155): the four toggle hotkeys that are bound (not blank after trimming) must parse, differ from each other and take no chord another enabled switch already owns (occupied_toggle_chords).
func (p Preferences) validateToggleHotkeys() error {
	bindings := p.Keybindings
	occupied := bindings.occupiedToggleChords(p.VoiceInput.HotkeyCtrlF9)
	var toggles []keychord.Chord
	for _, spelling := range []string{bindings.ToggleEnglishCandidates, bindings.ToggleFullWidth, bindings.TogglePunctuation, bindings.ToggleVoiceInput} {
		if strings.TrimSpace(spelling) == "" {
			continue
		}
		chord, err := keychord.Parse(spelling)
		if err != nil {
			return preferencesFail(PreferencesInvalidToggleHotkey)
		}
		taken := slices.Contains(toggles, chord) || slices.ContainsFunc(occupied, func(entry sectionsInputOccupiedChord) bool { return entry.chord == chord })
		if taken {
			return preferencesFail(PreferencesConflictingToggleHotkeys)
		}
		toggles = append(toggles, chord)
	}
	return nil
}
