// Package hostsurface is the Go port of crates/client-core/src/host_surface.rs and host_surface/environment.rs: the host capabilities the shared settings UI renders from instead of sniffing the user agent, the surface routes every platform host uses to reach the shared management UI, the settings categories, the panel geometry beside each route, the Linux candidate panel status report and the parsers for the system information the About page shows.
//
// HostPlatform and RouteError are in msime/core/base/hostplatform (a leaf package, so the preferences and theme ports can import them without a cycle). Every JSON byte this package writes goes through msime/core/base/sjson. Rust serializes HostCapabilities with serde_json in struct declaration order when it hands the struct to a serializer directly (the Tauri command host_capabilities); host-api's msime_client_host_capabilities goes through serde_json::to_value first, whose map (no preserve_order feature in this workspace) sorts the keys. MarshalJSON gives the declaration order; a caller that reproduces the host-api envelope must sort the keys the same way, for example by decoding into an any value and writing that back with sjson.
package hostsurface

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
)

// HostCapabilities is what the surrounding host can actually do (host_surface.rs:210-514). The shared UI renders from this rather than guessing from navigator.userAgent. Field order is the Rust declaration order, which MarshalJSON keeps; the JSON names are the Rust field names.
//
// ForPlatform gives each shipped host's capabilities; a host then fills the runtime fields (OSVersion, Arch, KernelVersion, DesktopSession, InputMethodFramework, DeviceModel, CandidatePanelLimit, SystemFonts, ReadAloud on Linux) and may call ApplyLinuxNativeCanvas and NarrowToEdition. Compare two values with reflect.DeepEqual, which is Rust's derived PartialEq here.
type HostCapabilities struct {
	// Platform is the host these capabilities describe. (host_surface.rs:216)
	Platform hostplatform.Platform `json:"-"`
	// MobileSettings makes the shared settings surface use phone navigation and touch-oriented copy; usually the inverse of IsDesktop, but a host may override it from the device form factor (one HarmonyOS HAP runs on phones and 2-in-1 machines). (host_surface.rs:217-220)
	MobileSettings bool `json:"mobile_settings"`
	// KoreanRomaja is set when the host's hardware keyboard session wires the Korean romaja layout. (host_surface.rs:221-222)
	KoreanRomaja bool `json:"korean_romaja"`
	// RestartInputMethod is set when the host can restart the input method service from the settings page. (host_surface.rs:223-224)
	RestartInputMethod bool `json:"restart_input_method"`
	// PanelWindows is set when the host can open the shared panels as separate always-on-top windows. (host_surface.rs:225-226)
	PanelWindows bool `json:"panel_windows"`
	// IMEModeScope is set when the host keeps per-application versus global Chinese/English mode state. (host_surface.rs:227-228)
	IMEModeScope bool `json:"ime_mode_scope"`
	// AppInputModeRules is set when the host recognizes the foreground application and applies app_input_mode_rules. (host_surface.rs:229-230)
	AppInputModeRules bool `json:"app_input_mode_rules"`
	// VimModeApps is set when the host switches to English on a bare Esc for the applications in vim_mode_apps. (host_surface.rs:231-232)
	VimModeApps bool `json:"vim_mode_apps"`
	// TypingStatistics is set when the host records typing statistics. (host_surface.rs:233-234)
	TypingStatistics bool `json:"typing_statistics"`
	// FuzzyPinyin is set when the host exposes the shared fuzzy-pinyin settings. (host_surface.rs:235-236)
	FuzzyPinyin bool `json:"fuzzy_pinyin"`
	// SystemFonts is set when the host can enumerate installed font families. (host_surface.rs:237-238)
	SystemFonts bool `json:"system_fonts"`
	// WindowChrome is set when the shared UI draws its own titlebar and resize handles. (host_surface.rs:239-240)
	WindowChrome bool `json:"window_chrome"`
	// FloatingToolbar is set when the host offers a floating toolbar in some form. (host_surface.rs:241-242)
	FloatingToolbar bool `json:"floating_toolbar"`
	// FloatingToolbarAppearance is set when the toolbar scales by scale_percent and font_size. (host_surface.rs:243-244)
	FloatingToolbarAppearance bool `json:"floating_toolbar_appearance"`
	// FloatingToolbarComponents is set when the host can show or hide each toolbar button separately. (host_surface.rs:245-246)
	FloatingToolbarComponents bool `json:"floating_toolbar_components"`
	// FloatingToolbarHandwriting is set when the toolbar carries a button that opens the handwriting panel; NarrowToEdition clears it for editions without handwriting. (host_surface.rs:247-250)
	FloatingToolbarHandwriting bool `json:"floating_toolbar_handwriting"`
	// FloatingToolbarVoice is set when the toolbar carries a button that starts and stops voice input. (host_surface.rs:251-253)
	FloatingToolbarVoice bool `json:"floating_toolbar_voice"`
	// FloatingToolbarInputScheme is set when the toolbar carries a button that switches the input scheme. (host_surface.rs:254-255)
	FloatingToolbarInputScheme bool `json:"floating_toolbar_input_scheme"`
	// FloatingToolbarIdleBehavior is set when the host applies floating_toolbar.auto_hide, auto_hide_delay and shadow (only macOS). (host_surface.rs:256-259)
	FloatingToolbarIdleBehavior bool `json:"floating_toolbar_idle_behavior"`
	// ModeSwitchShortcuts is set when the host consumes the shared keybindings to switch Chinese/English and simplified/traditional mode. (host_surface.rs:260-262)
	ModeSwitchShortcuts bool `json:"mode_switch_shortcuts"`
	// PanelShortcuts is set when the desktop environment forwards a shortcut that opens a shared panel. (host_surface.rs:263-264)
	PanelShortcuts bool `json:"panel_shortcuts"`
	// NumberRowSelection is set when the host can release number-row candidate selection back to the focused application. (host_surface.rs:265-267)
	NumberRowSelection bool `json:"number_row_selection"`
	// VoiceCaptureDevices is set when the host can enumerate audio capture devices for voice input. (host_surface.rs:268-269)
	VoiceCaptureDevices bool `json:"voice_capture_devices"`
	// CandidateFontControls is set when the host applies the candidate font family, fallback family and size preferences. (host_surface.rs:270-271)
	CandidateFontControls bool `json:"candidate_font_controls"`
	// CandidatePreeditFont is set when the composition drawn beside the candidates has its own size. (host_surface.rs:272-275)
	CandidatePreeditFont bool `json:"candidate_preedit_font"`
	// CandidatePageNumber is set when the host can hide the candidate page number by show_candidate_page_number without changing paging. (host_surface.rs:276-277)
	CandidatePageNumber bool `json:"candidate_page_number"`
	// AppLogo is set when the host shows or hides the logo by show_app_logo. (host_surface.rs:278-279)
	AppLogo bool `json:"app_logo"`
	// TraditionalChineseVariants is set when the host picks the OpenCC configuration (s2t, s2tw, s2twp) by traditional_chinese_variant. (host_surface.rs:280-281)
	TraditionalChineseVariants bool `json:"traditional_chinese_variants"`
	// CandidateRowColors is set when the host applies candidate foreground/background RGB row colours. (host_surface.rs:282-285)
	CandidateRowColors bool `json:"candidate_row_colors"`
	// CandidateSelectionAppearance is set when the host applies candidate accent, selection, hover and border appearance. (host_surface.rs:286-287)
	CandidateSelectionAppearance bool `json:"candidate_selection_appearance"`
	// CandidateBorderColor is set when the host strokes the candidate window with custom_theme.candidate_colors.border. (host_surface.rs:288-289)
	CandidateBorderColor bool `json:"candidate_border_color"`
	// CandidateNumberColor is set when the host draws candidate numbers with custom_theme.candidate_colors.number. (host_surface.rs:290-291)
	CandidateNumberColor bool `json:"candidate_number_color"`
	// CandidateWindowScale is set when the host applies candidate_scale_percent. (host_surface.rs:292-293)
	CandidateWindowScale bool `json:"candidate_window_scale"`
	// CandidateWindowOpacity is set when the host lowers the alpha of its candidate card by candidate_opacity_percent while keeping text opaque. (host_surface.rs:294-295)
	CandidateWindowOpacity bool `json:"candidate_window_opacity"`
	// CandidateCornerRadius is set when the host rounds its candidate card by candidate_corner_radius. (host_surface.rs:296-297)
	CandidateCornerRadius bool `json:"candidate_corner_radius"`
	// CandidatePadding is set when the host insets its candidates by candidate_padding. (host_surface.rs:298-299)
	CandidatePadding bool `json:"candidate_padding"`
	// CandidateItemGeometry is set when the host supports per-axis window padding, item padding, separate radii and spacing. (host_surface.rs:300-302)
	CandidateItemGeometry bool `json:"candidate_item_geometry"`
	// CandidateFollowCursor is set when the host places its own candidate window and can pin it where it first appeared. (host_surface.rs:303-307)
	CandidateFollowCursor bool `json:"candidate_follow_cursor"`
	// VoiceCommitMode is set when the host has more than one way to put a recognized result into the editor. (host_surface.rs:308-312)
	VoiceCommitMode bool `json:"voice_commit_mode"`
	// ShuangpinPreedit is set when the host draws the Engine's composition text, so raw shuangpin keys versus the expanded reading is visible. (host_surface.rs:313-314)
	ShuangpinPreedit bool `json:"shuangpin_preedit"`
	// ShuangpinKeymapHint is set when the host draws the current scheme's key map beside the candidates by shuangpin_keymap_hint. (host_surface.rs:315-316)
	ShuangpinKeymapHint bool `json:"shuangpin_keymap_hint"`
	// CharacterWidth is set when the host tells the runtime which character width it is in. (host_surface.rs:317-322)
	CharacterWidth bool `json:"character_width"`
	// MaintenanceShortcuts is set when the host routes the Ctrl+Shift+Alt maintenance chords. (host_surface.rs:323-336)
	MaintenanceShortcuts bool `json:"maintenance_shortcuts"`
	// FullwidthChord is set when the host reserves Option/Alt+Shift+H for the character width. (host_surface.rs:337-339)
	FullwidthChord bool `json:"fullwidth_chord"`
	// ToggleHotkeyChords is set when the host reads the three toggle hotkey chords from keybindings (only macOS). (host_surface.rs:340-344)
	ToggleHotkeyChords bool `json:"toggle_hotkey_chords"`
	// VoiceProviderSettings is set when the host runs the configured transcription provider, so its controls have something behind them. (host_surface.rs:345)
	VoiceProviderSettings bool `json:"voice_provider_settings"`
	// VoicePunctuation is set when the host applies voice_input.punctuation_mode before committing a final result. (host_surface.rs:346-348)
	VoicePunctuation bool `json:"voice_punctuation"`
	// VoiceStreamPreedit is set when the host draws the recognizer's interim text while the user is speaking. (host_surface.rs:349-354)
	VoiceStreamPreedit bool `json:"voice_stream_preedit"`
	// VoiceSpaceLockSwitch is set when the host reads voice_input.hotkey_hold_space_lock. (host_surface.rs:355-356)
	VoiceSpaceLockSwitch bool `json:"voice_space_lock_switch"`
	// VoiceCueSwitches is set when the host reads voice_input.start_sound and end_sound separately. (host_surface.rs:357-358)
	VoiceCueSwitches bool `json:"voice_cue_switches"`
	// VoiceCaptureBackends is set when the host has more than one capture backend to choose from. (host_surface.rs:359-360)
	VoiceCaptureBackends bool `json:"voice_capture_backends"`
	// EnglishSuggestions is set when the host shows read-only English completions governed by english_suggestions. (host_surface.rs:361-365)
	EnglishSuggestions bool `json:"english_suggestions"`
	// EnglishOnlineCandidates is set when the host wires online candidates for plain, dedicated and temporary English. (host_surface.rs:366-367)
	EnglishOnlineCandidates bool `json:"english_online_candidates"`
	// HelpcodeShiftEntry is set when a letter becomes a helper code because the user held Shift for it. (host_surface.rs:368-374)
	HelpcodeShiftEntry bool `json:"helpcode_shift_entry"`
	// HelpcodeTriggerKey is set when the host wires the configurable helper code trigger key through spelling-symbol routing. (host_surface.rs:375-376)
	HelpcodeTriggerKey bool `json:"helpcode_trigger_key"`
	// SkinDirectoryImport is set when a skin arrives by being picked rather than dropped into a folder. (host_surface.rs:377-382)
	SkinDirectoryImport bool `json:"skin_directory_import"`
	// CandidateSkinEditor is set when the skin page offers the skin editor tab. (host_surface.rs:383-384)
	CandidateSkinEditor bool `json:"candidate_skin_editor"`
	// FixedCandidatePageSize is the one candidate page size the host draws when it offers no choice; nil on a host that pages by the setting. (host_surface.rs:385-387)
	FixedCandidatePageSize *uint8 `json:"fixed_candidate_page_size,omitzero"`
	// MaxCandidatePageSize is the most candidates per page the host can draw and select by number key (hostplatform.Platform.MaxCandidatePageSize). (host_surface.rs:388-389)
	MaxCandidatePageSize uint8 `json:"max_candidate_page_size"`
	// FixedAICandidateLimit is the AI candidate count the host uses regardless of the preference (hostplatform.Platform.FixedAICandidateLimit); nil where the preference applies. (host_surface.rs:390-392)
	FixedAICandidateLimit *uint8 `json:"fixed_ai_candidate_limit,omitzero"`
	// FixedEffectIntensity is the typing effect intensity the host uses regardless of the preference (hostplatform.Platform.FixedEffectIntensity); nil where the preference applies. (host_surface.rs:393-395)
	FixedEffectIntensity *uint8 `json:"fixed_effect_intensity,omitzero"`
	// FixedCandidateLayout is the one candidate layout the host draws when it offers no choice; nil on a host that follows the setting. (host_surface.rs:396-398)
	FixedCandidateLayout *prefs.CandidateLayout `json:"fixed_candidate_layout,omitzero"`
	// TouchToolbarComponents is set when the touch keyboard reads touch_toolbar to choose its toolbar buttons. (host_surface.rs:399-400)
	TouchToolbarComponents bool `json:"touch_toolbar_components"`
	// TouchToolbarTools is set when the touch keyboard reads harmony_toolbar (only HarmonyOS). (host_surface.rs:401-402)
	TouchToolbarTools bool `json:"touch_toolbar_tools"`
	// TouchKeyboardHeight is set when the host changes the on-screen keyboard height by touch_keyboard_height_adjustment. (host_surface.rs:403-404)
	TouchKeyboardHeight bool `json:"touch_keyboard_height"`
	// TouchKeyboardSpacing is set when the on-screen keyboard draws key and row spacing from the preferences. (host_surface.rs:405-406)
	TouchKeyboardSpacing bool `json:"touch_keyboard_spacing"`
	// CandidateEnglishFont is set when the host applies a separate family for Latin text in the candidate panel. (host_surface.rs:407-411)
	CandidateEnglishFont bool `json:"candidate_english_font"`
	// AIProviderCredentials is set when the AI credential lives with the host's provider rather than in the settings document. (host_surface.rs:412-417)
	AIProviderCredentials bool `json:"ai_provider_credentials"`
	// AIGeneration is set when the host offers AI generation features; false only on HarmonyOS until its qualifications are in place. (host_surface.rs:418-419)
	AIGeneration bool `json:"ai_generation"`
	// CommunityContribution is set when the host offers community publishing, rating and reporting; false only on HarmonyOS until real-name verification is in place. (host_surface.rs:420-421)
	CommunityContribution bool `json:"community_contribution"`
	// InputModeHud is set when the host draws a short non-activating badge near the caret after the Chinese/English mode changes. (host_surface.rs:422-426)
	InputModeHud bool `json:"input_mode_hud"`
	// InputModeStatusItem is set when the host keeps a menu bar status item showing the input mode (only macOS). (host_surface.rs:427-428)
	InputModeStatusItem bool `json:"input_mode_status_item"`
	// ExpandCandidates is set when the host expands the horizontal candidate window into a grid by expand_candidates. (host_surface.rs:429-430)
	ExpandCandidates bool `json:"expand_candidates"`
	// SurfaceThemesFollow is set when every surface the host draws follows the colour mode instead of its own theme preference. (host_surface.rs:431-432)
	SurfaceThemesFollow bool `json:"surface_themes_follow"`
	// VocabularyReview is set when the host can run a vocabulary review session. (host_surface.rs:433-435)
	VocabularyReview bool `json:"vocabulary_review"`
	// WordbookPacks is set when the vocabulary books list word book plugins. (host_surface.rs:436-437)
	WordbookPacks bool `json:"wordbook_packs"`
	// ReadAloud is set when the host can read the English headword aloud with the system speech synthesizer; the Linux settings app fills it from whether spd-say is on PATH. (host_surface.rs:438-439)
	ReadAloud bool `json:"read_aloud"`
	// SymbolSetPacks is set when the host's symbol panel shows installed symbol set plugins. (host_surface.rs:440-441)
	SymbolSetPacks bool `json:"symbol_set_packs"`
	// ScriptPlugins is set when the settings page shows the experimental script plugin group. (host_surface.rs:442-443)
	ScriptPlugins bool `json:"script_plugins"`
	// KeySound is set when the host plays the sound packs in plugins. (host_surface.rs:444-445)
	KeySound bool `json:"key_sound"`
	// PluginTriggers is set when the host routes the / command and @ mention modes (and V). (host_surface.rs:446-447)
	PluginTriggers bool `json:"plugin_triggers"`
	// Music is set when the host streams the selected music pack while it is the active input method. (host_surface.rs:448-449)
	Music bool `json:"music"`
	// TypingEffects is set when the host draws the typing effects and combo count. (host_surface.rs:450-451)
	TypingEffects bool `json:"typing_effects"`
	// CapsLockPunctuation is set when the host reports Caps Lock to the session, so caps_lock_ascii_punctuation takes effect. (host_surface.rs:452-453)
	CapsLockPunctuation bool `json:"caps_lock_punctuation"`
	// CapsLockLanguageSwitch is set when the host implements switching Chinese/English with a single Caps Lock tap. (host_surface.rs:454-455)
	CapsLockLanguageSwitch bool `json:"caps_lock_language_switch"`
	// ShiftLetterEntrySwitch is set when the host enters quick mode only from Shift+letter on a hardware keyboard. (host_surface.rs:456-457)
	ShiftLetterEntrySwitch bool `json:"shift_letter_entry_switch"`
	// QuickPhraseCandidates is set when the host appends quick phrase codes to ordinary candidates. (host_surface.rs:458-459)
	QuickPhraseCandidates bool `json:"quick_phrase_candidates"`
	// CaretEditSuffix is set when the host offers editing the part after the composition caret (caret_edit_suffix). (host_surface.rs:460-461)
	CaretEditSuffix bool `json:"caret_edit_suffix"`
	// NextWordPrediction is set when the host shows next-word prediction (hostplatform.Platform.ShowsNextWordPrediction). (host_surface.rs:462-463)
	NextWordPrediction bool `json:"next_word_prediction"`
	// JapaneseToggleShortcut is set when the host implements Ctrl+Shift+J between Chinese and Japanese. (host_surface.rs:464-465)
	JapaneseToggleShortcut bool `json:"japanese_toggle_shortcut"`
	// TrilingualCycle is set when the host wires the Chinese/English shortcut into the Chinese, Japanese, English cycle (only macOS). (host_surface.rs:466-467)
	TrilingualCycle bool `json:"trilingual_cycle"`
	// TabPagePagingSwitches is set when the host reads navigation.tab and navigation.page_up_down and turning them off gives the keys back to the application. (host_surface.rs:468-476)
	TabPagePagingSwitches bool `json:"tab_page_paging_switches"`
	// MixedInputMinimumPrefix is set when the host reads mixed_input.minimum_prefix (hostplatform.Platform.ReadsMixedInputMinimumPrefix). (host_surface.rs:477-478)
	MixedInputMinimumPrefix bool `json:"mixed_input_minimum_prefix"`
	// OSVersion is the operating system release as the machine reports it, filled in by the host after ForPlatform; nil when not reported. (host_surface.rs:479-485)
	OSVersion *string `json:"os_version,omitzero"`
	// Arch is the CPU architecture the host was built for, as Rust names it (x86_64, aarch64), filled in at runtime; nil when not reported. (host_surface.rs:486-488)
	Arch *string `json:"arch,omitzero"`
	// KernelVersion is the kernel release (KernelRelease), filled in at runtime; nil when not read. (host_surface.rs:489-491)
	KernelVersion *string `json:"kernel_version,omitzero"`
	// DesktopSession is the desktop session (DesktopSession), filled in at runtime; nil when not read. (host_surface.rs:492-494)
	DesktopSession *string `json:"desktop_session,omitzero"`
	// InputMethodFramework is the framework MSIME actually runs on (InputMethodFrameworkFromHostStatus); nil when the host is not running or has not reported. (host_surface.rs:495-497)
	InputMethodFramework *string `json:"input_method_framework,omitzero"`
	// DeviceModel is the device model (DeviceModel), filled in at runtime; nil when not read. (host_surface.rs:498-500)
	DeviceModel *string `json:"device_model,omitzero"`
	// CandidatePanelLimit is why the desktop's candidate panel ignores the candidate font, colour and skin settings, when the running Linux host found that it does; nil otherwise. (host_surface.rs:501-503)
	CandidatePanelLimit *CandidatePanelLimit `json:"candidate_panel_limit,omitzero"`
	// InputSchemes are the input schemes this host offers; the settings page shows the others disabled. NarrowToEdition removes those the edition does not contain. (host_surface.rs:504-507)
	InputSchemes []prefs.InputScheme `json:"input_schemes"`
	// Edition is the running edition, present only when it is not full; nil (also from hosts older than editions) means full. (host_surface.rs:508-510)
	Edition *EditionInfo `json:"edition,omitzero"`
	// HelpcodeSchemas are the built-in helper code schemas the input page offers, in page order; only Android lists any, and an empty list is not written. (host_surface.rs:511-513)
	HelpcodeSchemas []string `json:"helpcode_schemas,omitempty"`
}

// hostsurfaceDefaultedMembers are the members with #[serde(default)] (host_surface.rs:301, 343, 347 and every Option and the helpcode_schemas Vec): a document may leave them out. Every other member is required, as serde_json requires it.
var hostsurfaceDefaultedMembers = map[string]bool{
	"candidate_item_geometry":   true,
	"toggle_hotkey_chords":      true,
	"voice_punctuation":         true,
	"fixed_candidate_page_size": true,
	"fixed_ai_candidate_limit":  true,
	"fixed_effect_intensity":    true,
	"fixed_candidate_layout":    true,
	"os_version":                true,
	"arch":                      true,
	"kernel_version":            true,
	"desktop_session":           true,
	"input_method_framework":    true,
	"device_model":              true,
	"candidate_panel_limit":     true,
	"edition":                   true,
	"helpcode_schemas":          true,
}

// hostsurfaceCapabilityFields is HostCapabilities without its methods, so the wire struct can embed its members.
type hostsurfaceCapabilityFields HostCapabilities

// hostsurfaceCapabilitiesWire is HostCapabilities as serde spells it: the platform first by its serde name (hostplatform.Platform has no text form of its own), then every other field in declaration order. The embedded struct tags its Platform json:"-", so the name is not claimed twice.
type hostsurfaceCapabilitiesWire struct {
	_        sjson.DenyUnknownFields
	Platform string                      `json:"platform"`
	Fields   hostsurfaceCapabilityFields `json:",embed"`
}

// MarshalJSON writes what serde_json writes for the Rust struct: declaration order, the Option fields and an empty helpcode_schemas left out. A platform outside the enum has no serde name and fails.
func (c HostCapabilities) MarshalJSON() ([]byte, error) {
	name := c.Platform.AsStr()
	if name == "" {
		return nil, fmt.Errorf("hostsurface: platform %d has no name", uint8(c.Platform))
	}
	return sjson.Marshal(hostsurfaceCapabilitiesWire{Platform: name, Fields: hostsurfaceCapabilityFields(c)})
}

// UnmarshalJSON reads what serde_json reads into the Rust struct (deny_unknown_fields): an unknown member, a missing required member, null for a member that is not an Option, or a platform or scheme name serde does not know fails. Members with #[serde(default)] that are missing take their zero value, which is the Rust default.
func (c *HostCapabilities) UnmarshalJSON(data []byte) error {
	var wire hostsurfaceCapabilitiesWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return err
	}
	if err := hostsurfaceRequireMembers(data, "platform", wire.Fields, hostsurfaceDefaultedMembers); err != nil {
		return err
	}
	platform, err := hostplatform.Parse(wire.Platform)
	if err != nil {
		return fmt.Errorf("unknown variant `%s`", wire.Platform)
	}
	*c = HostCapabilities(wire.Fields)
	c.Platform = platform
	return nil
}

// EditionInfo is the edition information the settings page needs (host_surface.rs:527-549).
type EditionInfo struct {
	_ sjson.DenyUnknownFields
	// ID is the edition id.
	ID string `json:"id"`
	// DisplayName is the edition's Chinese product name (the table's display_name.zh-Hans), for example 水杉五笔. The macOS settings page uses it to name this edition's entries in the input method menu.
	DisplayName string `json:"display_name"`
	// InputSchemes are the schemes this edition offers; a scheme not in it does not exist in this edition.
	InputSchemes []prefs.InputScheme `json:"input_schemes"`
	// DefaultScheme is this edition's default scheme, the fallback when the preferences name one it does not offer.
	DefaultScheme prefs.InputScheme `json:"default_scheme"`
	// TemporaryJapanese is whether this edition carries temporary Japanese; without it the settings page lists no switch for it and host-api keeps it off.
	TemporaryJapanese bool `json:"temporary_japanese"`
	// NeuralKeyboard is whether this edition carries the keyboard neural prediction model (sentence-model.safetensors).
	NeuralKeyboard bool `json:"neural_keyboard"`
	// OfflineGlosses is whether this edition carries the offline candidate glosses for target languages other than English.
	OfflineGlosses bool `json:"offline_glosses"`
	// Handwriting is whether this edition offers handwriting.
	Handwriting bool `json:"handwriting"`
	// WubiMixedPinyinDefault is this edition's default of Wubi mixed pinyin, which the settings page shows when the preferences document lacks it.
	WubiMixedPinyinDefault bool `json:"wubi_mixed_pinyin_default"`
}

// UnmarshalJSON reads what serde_json reads into the Rust struct (deny_unknown_fields, every member required).
func (e *EditionInfo) UnmarshalJSON(data []byte) error {
	type plain EditionInfo
	var decoded plain
	if err := sjson.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if err := hostsurfaceRequireMembers(data, "", decoded, nil); err != nil {
		return err
	}
	*e = EditionInfo(decoded)
	return nil
}

// hostsurfaceRequireMembers enforces what sjson leaves out: serde_json fails when a member without #[serde(default)] is missing, while sjson keeps the Go field as it was. fields is the decoded struct whose tagged fields are checked; extra is one more required member the struct does not carry (the wire platform). sjson.Unmarshal has already succeeded, so data is an object.
func hostsurfaceRequireMembers(data []byte, extra string, fields any, defaulted map[string]bool) error {
	var members map[string]any
	if err := sjson.Unmarshal(data, &members); err != nil {
		return err
	}
	if _, present := members[extra]; extra != "" && !present {
		return fmt.Errorf("missing field `%s`", extra)
	}
	for _, name := range hostsurfaceTaggedNames(fields) {
		if _, present := members[name]; !present && !defaulted[name] {
			return fmt.Errorf("missing field `%s`", name)
		}
	}
	return nil
}

// hostsurfaceAllInputSchemes are the base schemes plus Cantonese, Zhuyin, Vietnamese, Tibetan and Stroke, which every host offers (host_surface.rs:551-563).
var hostsurfaceAllInputSchemes = [10]prefs.InputScheme{
	prefs.InputSchemeQuanpin,
	prefs.InputSchemeShuangpin,
	prefs.InputSchemeWubi,
	prefs.InputSchemeJapanese,
	prefs.InputSchemeKorean,
	prefs.InputSchemeCantonese,
	prefs.InputSchemeZhuyin,
	prefs.InputSchemeVietnamese,
	prefs.InputSchemeTibetan,
	prefs.InputSchemeStroke,
}

// CompiledInputSchemes are the schemes this build hands the Engine (host_surface.rs:565-568): all ten on every host, because every host routes the Cantonese, Zhuyin, Vietnamese, Tibetan and Stroke keys and places the Cantonese, Zhuyin and Stroke dictionaries (Vietnamese and Tibetan need none). host-api falls back from any other scheme a preferences document names. The result is a fresh slice.
func CompiledInputSchemes() []prefs.InputScheme {
	return slices.Clone(hostsurfaceAllInputSchemes[:])
}

// OfferedInputSchemes are the schemes an edition hands the Engine (host_surface.rs:570-576): those of CompiledInputSchemes the edition offers, in the same order; full gets all of them.
func OfferedInputSchemes(e *edition.Edition) []prefs.InputScheme {
	offered := make([]prefs.InputScheme, 0, len(hostsurfaceAllInputSchemes))
	for _, scheme := range hostsurfaceAllInputSchemes {
		if e.Offers(scheme.String()) {
			offered = append(offered, scheme)
		}
	}
	return offered
}

// hostsurfaceAndroidHelpcodeSchemas are the built-in helper code schemas the Android input page lists (host_surface.rs:516-525). Zhengma is not among them: the repository has no licensed Zhengma table yet.
var hostsurfaceAndroidHelpcodeSchemas = [7]string{
	"ziranma",
	"xiaohe",
	"lantian",
	"shouyou2_0",
	"shouyouplus",
	"jiajia",
	"wubi86",
}

// hostsurfaceFactoryWubiMixedPinyin is Preferences::default().wubi_mixed_pinyin (crates/client-core/src/preferences.rs:3406), the factory default an edition without its own preference default falls back to. core/prefs has no Preferences document yet, so the value is repeated here.
const hostsurfaceFactoryWubiMixedPinyin = false

// ApplyLinuxNativeCanvas turns on what the native canvas can draw - the expanded candidates, the pinyin font size and the selection appearance - when the Linux Fcitx5 host reports it draws the candidate window that way (LinuxNativeCanvasRenderer, host_surface.rs:579-587). It does nothing on any other platform.
func (c *HostCapabilities) ApplyLinuxNativeCanvas() {
	if c.Platform != hostplatform.Linux {
		return
	}
	c.ExpandCandidates = true
	c.CandidatePreeditFont = true
	c.CandidateSelectionAppearance = true
}

// NarrowToEdition narrows the capabilities to e (host_surface.rs:966-988): it drops the schemes the edition does not contain, drops the toolbar's handwriting button for an edition without handwriting, and records the edition. For full it changes nothing, so the document is byte for byte what it was before editions existed. InputSchemes is replaced by a new slice, never filtered in place, so a copy of the struct made before the call keeps its schemes.
func (c *HostCapabilities) NarrowToEdition(e *edition.Edition) {
	if e.IsFull() {
		return
	}
	kept := make([]prefs.InputScheme, 0, len(c.InputSchemes))
	for _, scheme := range c.InputSchemes {
		if e.Offers(scheme.String()) {
			kept = append(kept, scheme)
		}
	}
	c.InputSchemes = kept
	// The handwriting panel only knows Han characters, so editions without handwriting (Japanese, Vietnamese and Tibetan) put no handwriting button on the floating toolbar.
	c.FloatingToolbarHandwriting = c.FloatingToolbarHandwriting && e.Features.Handwriting
	defaultScheme, ok := prefs.ParseInputScheme(e.DefaultScheme)
	if !ok {
		// The edition table only names InputScheme ids (edition.InputSchemeIDs); Rust fails to parse any other.
		panic("shared/contracts/editions.json names an unknown default scheme " + e.DefaultScheme)
	}
	wubiMixedPinyin := hostsurfaceFactoryWubiMixedPinyin
	if e.PreferenceDefaults.WubiMixedPinyin != nil {
		wubiMixedPinyin = *e.PreferenceDefaults.WubiMixedPinyin
	}
	c.Edition = &EditionInfo{
		ID:                     e.ID,
		DisplayName:            e.DisplayName.ZhHans,
		InputSchemes:           OfferedInputSchemes(e),
		DefaultScheme:          defaultScheme,
		TemporaryJapanese:      e.Features.TemporaryJapanese,
		NeuralKeyboard:         e.Features.NeuralKeyboard,
		OfflineGlosses:         e.Features.OfflineGlosses,
		Handwriting:            e.Features.Handwriting,
		WubiMixedPinyinDefault: wubiMixedPinyin,
	}
}

// hostsurfaceTaggedNames are the JSON names of the struct value's tagged fields, skipping those tagged "-".
func hostsurfaceTaggedNames(value any) []string {
	structType := reflect.TypeOf(value)
	names := make([]string, 0, structType.NumField())
	for i := range structType.NumField() {
		name, _, _ := strings.Cut(structType.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return names
}
