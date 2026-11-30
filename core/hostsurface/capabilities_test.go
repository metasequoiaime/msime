package hostsurface

import (
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
)

// hostsurfacePlatforms are every HostPlatform variant, in declaration order.
var hostsurfacePlatforms = []hostplatform.Platform{hostplatform.Windows, hostplatform.MacOS, hostplatform.Linux, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony}

// hostsurfaceCheck fails the test with what when cond is false, Rust's assert!.
func hostsurfaceCheck(t *testing.T, cond bool, what string) {
	t.Helper()
	if !cond {
		t.Fatalf("assertion failed: %s", what)
	}
}

// hostsurfaceDocument is the capabilities as serde_json::to_value gives them, an object of any values.
func hostsurfaceDocument(t *testing.T, capabilities HostCapabilities) map[string]any {
	t.Helper()
	text, err := sjson.Marshal(capabilities)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := sjson.Unmarshal(text, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

// tests.rs:184-547
func TestHostsurfaceCapabilitiesDescribeEachHost(t *testing.T) {
	check := func(cond bool, what string) { t.Helper(); hostsurfaceCheck(t, cond, what) }
	linux := ForPlatform(hostplatform.Linux)
	check(!linux.MobileSettings, "!linux.mobile_settings")
	check(linux.RestartInputMethod, "linux.restart_input_method")
	check(linux.IMEModeScope, "linux.ime_mode_scope")
	check(linux.PanelWindows, "linux.panel_windows")
	check(linux.CandidateSkinEditor, "linux.candidate_skin_editor")
	check(linux.ModeSwitchShortcuts, "linux.mode_switch_shortcuts")
	check(linux.FloatingToolbar && linux.FloatingToolbarAppearance && linux.FloatingToolbarComponents, "linux floating toolbar")
	check(linux.FloatingToolbarHandwriting && linux.FloatingToolbarVoice && linux.FloatingToolbarInputScheme, "linux toolbar buttons")
	check(!linux.FloatingToolbarIdleBehavior, "!linux.floating_toolbar_idle_behavior")
	check(linux.PanelShortcuts, "linux.panel_shortcuts")
	check(linux.NumberRowSelection, "linux.number_row_selection")
	check(linux.VoiceCaptureDevices, "linux.voice_capture_devices")
	check(linux.CandidateFontControls, "linux.candidate_font_controls")
	check(linux.CandidateWindowScale, "linux.candidate_window_scale")
	check(!linux.CandidatePreeditFont, "!linux.candidate_preedit_font")
	check(linux.CandidateRowColors, "linux.candidate_row_colors")
	check(!linux.CandidateSelectionAppearance, "!linux.candidate_selection_appearance")
	check(!linux.CandidateBorderColor, "!linux.candidate_border_color")
	// IBus owns the candidate list's placement, so the host cannot pin it.
	check(!linux.CandidateFollowCursor, "!linux.candidate_follow_cursor")
	check(linux.ShuangpinPreedit, "linux.shuangpin_preedit")
	// The AI token is the provider's; every other host holds the token itself and must keep asking.
	check(linux.AIProviderCredentials, "linux.ai_provider_credentials")
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.MacOS, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).AIProviderCredentials, platform.AsStr()+" !ai_provider_credentials")
	}

	windows := ForPlatform(hostplatform.Windows)
	check(!windows.NumberRowSelection, "!windows.number_row_selection")
	check(windows.RestartInputMethod, "windows.restart_input_method")
	check(windows.IMEModeScope, "windows.ime_mode_scope")
	check(windows.PanelWindows, "windows.panel_windows")
	check(!windows.HelpcodeShiftEntry, "!windows.helpcode_shift_entry")
	check(!windows.SkinDirectoryImport, "!windows.skin_directory_import")
	check(windows.CandidateSkinEditor, "windows.candidate_skin_editor")
	check(windows.ModeSwitchShortcuts, "windows.mode_switch_shortcuts")
	check(windows.FloatingToolbar && windows.FloatingToolbarAppearance && windows.FloatingToolbarComponents, "windows floating toolbar")
	check(windows.FloatingToolbarHandwriting && windows.FloatingToolbarVoice && windows.FloatingToolbarInputScheme, "windows toolbar buttons")
	check(!windows.FloatingToolbarIdleBehavior, "!windows.floating_toolbar_idle_behavior")
	check(windows.CandidateFontControls, "windows.candidate_font_controls")
	check(windows.CandidatePreeditFont, "windows.candidate_preedit_font")
	check(windows.CandidateRowColors, "windows.candidate_row_colors")
	check(windows.CandidateSelectionAppearance, "windows.candidate_selection_appearance")
	check(!windows.CandidateBorderColor, "!windows.candidate_border_color")
	check(windows.CandidateFollowCursor, "windows.candidate_follow_cursor")
	macos := ForPlatform(hostplatform.MacOS)
	check(macos.RestartInputMethod, "macos.restart_input_method")
	check(macos.IMEModeScope, "macos.ime_mode_scope")
	check(macos.VoiceCaptureDevices, "macos.voice_capture_devices")
	check(macos.CandidateSkinEditor, "macos.candidate_skin_editor")
	check(macos.FloatingToolbar && macos.FloatingToolbarAppearance && macos.FloatingToolbarComponents, "macos floating toolbar")
	check(macos.FloatingToolbarIdleBehavior, "macos.floating_toolbar_idle_behavior")
	check(macos.FuzzyPinyin, "macos.fuzzy_pinyin")
	check(macos.CandidateFontControls, "macos.candidate_font_controls")
	check(macos.CandidateRowColors, "macos.candidate_row_colors")
	check(macos.CandidateSelectionAppearance, "macos.candidate_selection_appearance")
	// Desktop hosts follow the theme for the number and border colours, and every surface but the candidate window follows the colour mode.
	for _, platform := range []hostplatform.Platform{hostplatform.MacOS, hostplatform.Windows, hostplatform.Linux, hostplatform.Harmony} {
		host := ForPlatform(platform)
		check(!host.CandidateNumberColor && !host.CandidateBorderColor, platform.AsStr()+" colour slots")
		check(host.SurfaceThemesFollow, platform.AsStr()+" surface_themes_follow")
	}
	// The Android and iOS keyboards still read both slots and each surface's own theme.
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.IOS} {
		host := ForPlatform(platform)
		check(host.CandidateNumberColor && host.CandidateBorderColor, platform.AsStr()+" colour slots")
		check(!host.SurfaceThemesFollow, platform.AsStr()+" !surface_themes_follow")
	}
	check(macos.CandidateFollowCursor, "macos.candidate_follow_cursor")
	check(macos.PanelShortcuts, "macos.panel_shortcuts")
	check(macos.AppLogo && windows.AppLogo && linux.AppLogo, "desktop app_logo")
	check(macos.TraditionalChineseVariants && linux.TraditionalChineseVariants, "traditional_chinese_variants")
	check(ForPlatform(hostplatform.Android).TraditionalChineseVariants, "android.traditional_chinese_variants")
	check(!windows.TraditionalChineseVariants, "!windows.traditional_chinese_variants")
	// Only the hosts that report Caps Lock offer English punctuation under it, and the same two put quick phrase codes into candidates.
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		host := ForPlatform(platform)
		check(!host.CapsLockPunctuation && !host.QuickPhraseCandidates, platform.AsStr()+" caps lock punctuation")
	}
	check(macos.CapsLockPunctuation && macos.QuickPhraseCandidates, "macos caps lock punctuation")
	check(linux.CapsLockPunctuation && linux.QuickPhraseCandidates, "linux caps lock punctuation")
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.Linux, hostplatform.MacOS} {
		check(ForPlatform(platform).CaretEditSuffix, platform.AsStr()+" caret_edit_suffix")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).CaretEditSuffix, platform.AsStr()+" !caret_edit_suffix")
	}
	// Next-word prediction is wired on all six hosts.
	for _, platform := range hostsurfacePlatforms {
		check(ForPlatform(platform).NextWordPrediction, platform.AsStr()+" next_word_prediction")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.Linux, hostplatform.MacOS} {
		host := ForPlatform(platform)
		check(host.CapsLockLanguageSwitch && host.ShiftLetterEntrySwitch, platform.AsStr()+" caps lock switch")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		host := ForPlatform(platform)
		check(!host.CapsLockLanguageSwitch && !host.ShiftLetterEntrySwitch, platform.AsStr()+" !caps lock switch")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.Linux} {
		check(ForPlatform(platform).JapaneseToggleShortcut, platform.AsStr()+" japanese_toggle_shortcut")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.MacOS, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).JapaneseToggleShortcut, platform.AsStr()+" !japanese_toggle_shortcut")
	}
	check(ForPlatform(hostplatform.MacOS).TrilingualCycle, "macos.trilingual_cycle")
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.Linux, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).TrilingualCycle, platform.AsStr()+" !trilingual_cycle")
	}
	check(macos.InputModeHud && windows.InputModeHud && linux.InputModeHud, "desktop input_mode_hud")
	check(macos.AppInputModeRules && windows.AppInputModeRules && linux.AppInputModeRules, "desktop app_input_mode_rules")
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.Harmony, hostplatform.IOS} {
		check(!ForPlatform(platform).AppInputModeRules, platform.AsStr()+" !app_input_mode_rules")
	}
	check(macos.VimModeApps && windows.VimModeApps, "vim_mode_apps")
	for _, platform := range []hostplatform.Platform{hostplatform.Linux, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).VimModeApps, platform.AsStr()+" !vim_mode_apps")
	}
	check(!ForPlatform(hostplatform.Android).InputModeHud, "!android.input_mode_hud")
	check(!ForPlatform(hostplatform.IOS).InputModeHud, "!ios.input_mode_hud")
	check(macos.InputModeStatusItem, "macos.input_mode_status_item")
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.Linux, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).InputModeStatusItem, platform.AsStr()+" !input_mode_status_item")
	}
	check(macos.ExpandCandidates, "macos.expand_candidates")
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.Linux, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).ExpandCandidates, platform.AsStr()+" !expand_candidates")
	}
	// Mobile hosts draw no toolbar at all.
	android := ForPlatform(hostplatform.Android)
	check(android.MobileSettings, "android.mobile_settings")
	check(!android.CandidateSkinEditor, "!android.candidate_skin_editor")
	check(android.IMEModeScope, "android.ime_mode_scope")
	check(!android.FloatingToolbar && !android.FloatingToolbarAppearance && !android.FloatingToolbarComponents, "android floating toolbar")
	check(android.CandidateFontControls && android.CandidateRowColors && android.CandidateSelectionAppearance && android.CandidateBorderColor, "android candidate appearance")
	ios := ForPlatform(hostplatform.IOS)
	check(ios.MobileSettings && ios.FuzzyPinyin && ios.TypingStatistics && !ios.PanelWindows, "ios basics")
	check(ios.CandidateFontControls && ios.CandidateEnglishFont && ios.CandidatePreeditFont, "ios fonts")
	check(ios.CandidateRowColors && ios.CandidateSelectionAppearance && ios.CandidateBorderColor, "ios colours")
	check(ios.ShuangpinPreedit && ios.HelpcodeShiftEntry, "ios shuangpin and helpcode")
	check(ios.SkinDirectoryImport, "ios.skin_directory_import")
	check(!ios.CandidateSkinEditor, "!ios.candidate_skin_editor")
	// The strip pages in nines and is always a horizontal row, whatever the shared document says.
	check(ios.FixedCandidatePageSize != nil && *ios.FixedCandidatePageSize == 9, "ios.fixed_candidate_page_size == Some(9)")
	check(ios.MaxCandidatePageSize == 9, "ios.max_candidate_page_size == 9")
	check(ios.FixedCandidateLayout != nil && *ios.FixedCandidateLayout == prefs.CandidateLayoutHorizontal, "ios.fixed_candidate_layout == Some(Horizontal)")
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.MacOS, hostplatform.Linux, hostplatform.Android, hostplatform.Harmony} {
		other := ForPlatform(platform)
		check(other.FixedCandidatePageSize == nil, platform.AsStr()+" fixed_candidate_page_size == None")
		// The tenth candidate is selected by the 0 key, so only the hosts that wired it get ten.
		want := uint8(9)
		if platform == hostplatform.MacOS || platform == hostplatform.Linux || platform == hostplatform.Android {
			want = 10
		}
		check(other.MaxCandidatePageSize == want, platform.AsStr()+" max_candidate_page_size")
		check(other.FixedCandidateLayout == nil, platform.AsStr()+" fixed_candidate_layout == None")
		check(other.TouchToolbarComponents == (platform == hostplatform.Android), platform.AsStr()+" touch_toolbar_components")
		check(other.TouchToolbarTools == (platform == hostplatform.Harmony), platform.AsStr()+" touch_toolbar_tools")
	}
	check(ios.TouchToolbarComponents && !ios.TouchToolbarTools, "ios touch toolbar")
	check(windows.PanelShortcuts && windows.ModeSwitchShortcuts && windows.SystemFonts, "windows shortcuts and fonts")
	check(!android.PanelWindows && !android.WindowChrome, "android windows")
	// Typing statistics were previously gated on a user-agent match.
	check(android.TypingStatistics && windows.TypingStatistics && macos.TypingStatistics, "typing_statistics")
	check(macos.ModeSwitchShortcuts && macos.VoiceCaptureDevices, "macos shortcuts and capture devices")
	check(linux.FuzzyPinyin && android.FuzzyPinyin && android.ModeSwitchShortcuts && windows.FuzzyPinyin, "fuzzy pinyin and shortcuts")
	// Read aloud: Linux depends on spd-say, which the settings app fills in.
	for _, tc := range []struct {
		platform hostplatform.Platform
		reads    bool
	}{
		{hostplatform.MacOS, true}, {hostplatform.Windows, true}, {hostplatform.Linux, false}, {hostplatform.Android, true}, {hostplatform.IOS, true}, {hostplatform.Harmony, true},
	} {
		check(ForPlatform(tc.platform).ReadAloud == tc.reads, tc.platform.AsStr()+" read_aloud")
	}
}

// tests.rs:549-560
func TestHostsurfaceCapabilitiesRoundTripAndRejectUnknownKeys(t *testing.T) {
	capabilities := ForPlatform(hostplatform.MacOS)
	text, err := sjson.Marshal(capabilities)
	if err != nil {
		t.Fatal(err)
	}
	var back HostCapabilities
	if err := sjson.Unmarshal(text, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, capabilities) {
		t.Fatalf("round trip changed the capabilities:\n%+v\n%+v", back, capabilities)
	}
	document := hostsurfaceDocument(t, capabilities)
	document["unexpected"] = true
	extended, err := sjson.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := sjson.Unmarshal(extended, &back); err == nil {
		t.Fatal("an unknown key was accepted")
	}
	// serde requires every member without #[serde(default)] and rejects null where there is no Option; the defaulted members may be left out.
	for _, tc := range []struct {
		member string
		value  any
		remove bool
		ok     bool
	}{
		{member: "platform", remove: true},
		{member: "korean_romaja", remove: true},
		{member: "input_schemes", remove: true},
		{member: "max_candidate_page_size", remove: true},
		{member: "candidate_item_geometry", remove: true, ok: true},
		{member: "toggle_hotkey_chords", remove: true, ok: true},
		{member: "voice_punctuation", remove: true, ok: true},
		{member: "fixed_ai_candidate_limit", remove: true, ok: true},
		{member: "korean_romaja", value: nil},
		{member: "fixed_ai_candidate_limit", value: nil, ok: true},
		{member: "platform", value: "MacOS"},
		{member: "input_schemes", value: []any{"quanpin", "pinyin"}},
		{member: "candidate_panel_limit", value: "kimpanel", ok: true},
		{member: "candidate_panel_limit", value: "newer"},
	} {
		document := hostsurfaceDocument(t, capabilities)
		if tc.remove {
			delete(document, tc.member)
		} else {
			document[tc.member] = tc.value
		}
		text, err := sjson.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		var decoded HostCapabilities
		if err := sjson.Unmarshal(text, &decoded); (err == nil) != tc.ok {
			t.Fatalf("%+v: got %v", tc, err)
		}
	}
	// A defaulted bool left out reads as false even when the target held true.
	document = hostsurfaceDocument(t, capabilities)
	delete(document, "candidate_item_geometry")
	text, err = sjson.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	target := ForPlatform(hostplatform.MacOS)
	if err := sjson.Unmarshal(text, &target); err != nil || target.CandidateItemGeometry {
		t.Fatalf("candidate_item_geometry: %v, %v", target.CandidateItemGeometry, err)
	}
}

// tests.rs:562-585
func TestHostsurfaceEveryHostOffersCantoneseZhuyinVietnameseTibetanAndStroke(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		schemes := ForPlatform(platform).InputSchemes
		if len(schemes) != 10 {
			t.Fatalf("%v: %v", platform, schemes)
		}
		for _, scheme := range []prefs.InputScheme{prefs.InputSchemeCantonese, prefs.InputSchemeZhuyin, prefs.InputSchemeVietnamese, prefs.InputSchemeTibetan, prefs.InputSchemeStroke} {
			if !slices.Contains(schemes, scheme) {
				t.Fatalf("%v lacks %v", platform, scheme)
			}
		}
	}
}

// tests.rs:587-609; the Rust test picks the platform by cfg!(target_os), this one by runtime.GOOS. HarmonyOS has no GOOS.
func TestHostsurfaceABuildCompilesTheSchemesItsPlatformOffers(t *testing.T) {
	platform := hostplatform.Windows
	switch runtime.GOOS {
	case "darwin":
		platform = hostplatform.MacOS
	case "android":
		platform = hostplatform.Android
	case "ios":
		platform = hostplatform.IOS
	case "linux":
		platform = hostplatform.Linux
	}
	if got, want := CompiledInputSchemes(), ForPlatform(platform).InputSchemes; !slices.Equal(got, want) {
		t.Fatalf("compiled %v, offered %v", got, want)
	}
	// Each call returns its own slice.
	compiled := CompiledInputSchemes()
	compiled[0] = prefs.InputSchemeStroke
	if CompiledInputSchemes()[0] != prefs.InputSchemeQuanpin {
		t.Fatal("CompiledInputSchemes shares its slice")
	}
}

// tests.rs:627-768
func TestHostsurfaceHarmonyGroupsWithMobileHostsAndClaimsNothingUnwritten(t *testing.T) {
	check := func(cond bool, what string) { t.Helper(); hostsurfaceCheck(t, cond, what) }
	check(!hostplatform.Harmony.IsDesktop(), "!harmony.is_desktop")
	harmony := ForPlatform(hostplatform.Harmony)
	check(harmony.MobileSettings && !harmony.PanelWindows && !harmony.WindowChrome, "harmony windows")
	check(harmony.SystemFonts, "harmony.system_fonts")
	check(harmony.CandidateEnglishFont, "harmony.candidate_english_font")
	check(harmony.EnglishSuggestions, "harmony.english_suggestions")
	check(harmony.ShuangpinPreedit, "harmony.shuangpin_preedit")
	check(!harmony.VoiceCommitMode, "!harmony.voice_commit_mode")
	for _, platform := range hostsurfacePlatforms {
		check(ForPlatform(platform).ShuangpinPreedit, platform.AsStr()+" shuangpin_preedit")
		check(ForPlatform(platform).CharacterWidth, platform.AsStr()+" character_width")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.MacOS, hostplatform.Windows, hostplatform.Linux} {
		check(ForPlatform(platform).ShuangpinKeymapHint, platform.AsStr()+" shuangpin_keymap_hint")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).ShuangpinKeymapHint, platform.AsStr()+" !shuangpin_keymap_hint")
	}
	check(!ForPlatform(hostplatform.IOS).EnglishSuggestions, "!ios.english_suggestions")
	check(!ForPlatform(hostplatform.Windows).EnglishSuggestions, "!windows.english_suggestions")
	check(ForPlatform(hostplatform.Linux).CandidateEnglishFont, "linux.candidate_english_font")
	// Android and iOS run the configured provider but draw no interim text.
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.IOS} {
		check(!ForPlatform(platform).VoiceStreamPreedit, platform.AsStr()+" !voice_stream_preedit")
		check(ForPlatform(platform).VoiceProviderSettings, platform.AsStr()+" voice_provider_settings")
	}
	check(ForPlatform(hostplatform.Android).MaintenanceShortcuts, "android.maintenance_shortcuts")
	check(ForPlatform(hostplatform.Windows).MaintenanceShortcuts, "windows.maintenance_shortcuts")
	check(!ForPlatform(hostplatform.IOS).MaintenanceShortcuts, "!ios.maintenance_shortcuts")
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.MacOS, hostplatform.Windows} {
		check(ForPlatform(platform).FullwidthChord, platform.AsStr()+" fullwidth_chord")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Linux, hostplatform.IOS, hostplatform.Harmony} {
		check(!ForPlatform(platform).FullwidthChord, platform.AsStr()+" !fullwidth_chord")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.MacOS, hostplatform.Linux, hostplatform.Harmony} {
		check(ForPlatform(platform).VoiceStreamPreedit, platform.AsStr()+" voice_stream_preedit")
	}
	check(harmony.VoicePunctuation, "harmony.voice_punctuation")
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.MacOS, hostplatform.Linux, hostplatform.Android, hostplatform.IOS} {
		check(!ForPlatform(platform).VoicePunctuation, platform.AsStr()+" !voice_punctuation")
	}
	check(harmony.FloatingToolbar && harmony.FloatingToolbarAppearance && harmony.FloatingToolbarComponents, "harmony floating toolbar")
	check(!harmony.RestartInputMethod, "!harmony.restart_input_method")
	check(harmony.IMEModeScope && harmony.FuzzyPinyin && harmony.ModeSwitchShortcuts && harmony.PanelShortcuts, "harmony input")
	check(harmony.HelpcodeShiftEntry && harmony.SkinDirectoryImport, "harmony helpcode and skins")
	check(!harmony.CandidateSkinEditor, "!harmony.candidate_skin_editor")
	check(harmony.NumberRowSelection && harmony.VoiceCaptureDevices, "harmony keys and capture")
	check(harmony.CandidateFontControls && harmony.CandidateRowColors && harmony.CandidateSelectionAppearance, "harmony candidate appearance")
	check(!harmony.CandidateBorderColor, "!harmony.candidate_border_color")
	check(harmony.CandidateFollowCursor && harmony.InputModeHud && harmony.TypingStatistics, "harmony panel")
}

// tests.rs:770-801
func TestHostsurfaceLinuxNativeCanvasRendererReadsTheFcitx5Report(t *testing.T) {
	// platforms/linux candidate_panel_status_document("fcitx5", None, true) writes exactly this line.
	native := "{\"host\":\"fcitx5\",\"limit\":null,\"renderer\":\"native_canvas\"}\n"
	if !LinuxNativeCanvasRenderer(native) {
		t.Fatal("native canvas not read")
	}
	if _, ok := CandidatePanelLimitFromHostStatus(native); ok {
		t.Fatal("a null limit read as a limit")
	}
	for _, document := range []string{
		`{"host":"fcitx5","limit":null}`,
		`{"host":"fcitx5","limit":null,"renderer":"classicui"}`,
		`{"host":"ibus","limit":"ibus_panel","renderer":7}`,
		"not json",
		"",
	} {
		if LinuxNativeCanvasRenderer(document) {
			t.Fatalf("%q read as the native canvas", document)
		}
	}
	linux := ForPlatform(hostplatform.Linux)
	hostsurfaceCheck(t, !linux.ExpandCandidates && !linux.CandidatePreeditFont && !linux.CandidateSelectionAppearance, "linux before")
	linux.ApplyLinuxNativeCanvas()
	hostsurfaceCheck(t, linux.ExpandCandidates && linux.CandidatePreeditFont && linux.CandidateSelectionAppearance, "linux after")
	windows := ForPlatform(hostplatform.Windows)
	before := ForPlatform(hostplatform.Windows)
	windows.ApplyLinuxNativeCanvas()
	if !reflect.DeepEqual(windows, before) {
		t.Fatal("ApplyLinuxNativeCanvas changed Windows")
	}
}

// tests.rs:803-867
func TestHostsurfaceCandidatePanelLimitReadsOnlyWhatTheHostReported(t *testing.T) {
	for _, tc := range []struct {
		document string
		want     CandidatePanelLimit
	}{
		{`{"host":"ibus","limit":"gnome_shell"}`, PanelLimitGnomeShell},
		{`{"host":"fcitx5","limit":"fcitx_theme"}`, PanelLimitFcitxTheme},
		{`{"host":"fcitx5","limit":"kimpanel"}`, PanelLimitKimpanel},
		// platforms/linux candidate_panel_status_document("ibus", IbusPanel) writes exactly this line.
		{"{\"host\":\"ibus\",\"limit\":\"ibus_panel\"}\n", PanelLimitIbusPanel},
		// serde_json::from_value also reads a unit variant's externally tagged map form.
		{`{"host":"ibus","limit":{"kimpanel":null}}`, PanelLimitKimpanel},
	} {
		if got, ok := CandidatePanelLimitFromHostStatus(tc.document); !ok || got != tc.want {
			t.Fatalf("%q: got %v, %v", tc.document, got, ok)
		}
	}
	for _, document := range []string{
		`{"host":"fcitx5","limit":null}`,
		`{"host":"ibus"}`,
		`{"host":"ibus","limit":"something_newer"}`,
		`{"host":"ibus","limit":{"kimpanel":1}}`,
		`["limit"]`,
		"not json",
		"",
	} {
		if got, ok := CandidatePanelLimitFromHostStatus(document); ok {
			t.Fatalf("%q: read %v", document, got)
		}
	}
	if path, ok := CandidatePanelStatusFile("/run/user/1000"); runtime.GOOS != "windows" && (!ok || path != "/run/user/1000/msime-client/candidate-panel.json") {
		t.Fatalf("status file: %q, %v", path, ok)
	}
	if path, ok := CandidatePanelStatusFile("/run/user/1000/"); runtime.GOOS != "windows" && (!ok || path != "/run/user/1000/msime-client/candidate-panel.json") {
		t.Fatalf("status file below a trailing separator: %q, %v", path, ok)
	}
	for _, directory := range []string{"relative", ""} {
		if path, ok := CandidatePanelStatusFile(directory); ok {
			t.Fatalf("%q: %q", directory, path)
		}
	}
	linux := ForPlatform(hostplatform.Linux)
	for _, tc := range []struct {
		limit CandidatePanelLimit
		name  string
	}{{PanelLimitGnomeShell, "gnome_shell"}, {PanelLimitIbusPanel, "ibus_panel"}} {
		limit := tc.limit
		linux.CandidatePanelLimit = &limit
		document := hostsurfaceDocument(t, linux)
		if document["candidate_panel_limit"] != tc.name {
			t.Fatalf("candidate_panel_limit = %v", document["candidate_panel_limit"])
		}
		text, err := sjson.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		var back HostCapabilities
		if err := sjson.Unmarshal(text, &back); err != nil || !reflect.DeepEqual(back, linux) {
			t.Fatalf("round trip: %v", err)
		}
	}
	if _, present := hostsurfaceDocument(t, ForPlatform(hostplatform.Linux))["candidate_panel_limit"]; present {
		t.Fatal("candidate_panel_limit written without a limit")
	}
}

// tests.rs:869-882
func TestHostsurfaceVoiceCommitModeIsOfferedOnlyWhereAHostChoosesBetweenPaths(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		want := platform == hostplatform.Windows || platform == hostplatform.MacOS
		hostsurfaceCheck(t, ForPlatform(platform).VoiceCommitMode == want, platform.AsStr()+" voice_commit_mode")
	}
}

// tests.rs:884-897
func TestHostsurfaceOnlyHarmonyWithholdsAIGeneration(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		hostsurfaceCheck(t, ForPlatform(platform).AIGeneration == (platform != hostplatform.Harmony), platform.AsStr()+" ai_generation")
	}
}

// tests.rs:899-912
func TestHostsurfaceOnlyHarmonyWithholdsCommunityContribution(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		hostsurfaceCheck(t, ForPlatform(platform).CommunityContribution == (platform != hostplatform.Harmony), platform.AsStr()+" community_contribution")
	}
}

// tests.rs:914-936
func TestHostsurfaceOnlyMobileReadsSpaceLockAndCueSplitAndOnlyLinuxPicksCaptureBackend(t *testing.T) {
	for _, tc := range []struct {
		platform                  hostplatform.Platform
		spaceLock, cues, backends bool
	}{
		{hostplatform.MacOS, false, false, false},
		{hostplatform.Windows, false, false, false},
		{hostplatform.Linux, false, false, true},
		{hostplatform.Harmony, false, false, false},
		{hostplatform.Android, true, true, true},
		{hostplatform.IOS, true, true, true},
	} {
		capabilities := ForPlatform(tc.platform)
		if capabilities.VoiceSpaceLockSwitch != tc.spaceLock || capabilities.VoiceCueSwitches != tc.cues || capabilities.VoiceCaptureBackends != tc.backends {
			t.Fatalf("%v: %v %v %v", tc.platform, capabilities.VoiceSpaceLockSwitch, capabilities.VoiceCueSwitches, capabilities.VoiceCaptureBackends)
		}
	}
}

// hostsurfaceBuiltinHelpcodeSchemas are the ids HelpcodeSchema's Deserialize accepts besides custom tables (crates/engine-runtime/src/prefs/types.rs:1522-1566). core/prefs has no HelpcodeSchema yet, so the plugin surface test checks the Android list against these.
var hostsurfaceBuiltinHelpcodeSchemas = []string{"lantian", "ziranma", "shouyou2_0", "shouyouplus", "xiaohe", "jiajia", "wubi86"}

// tests.rs:938-1009
func TestHostsurfacePluginSurfacesAreClaimedOnlyByTheHostsThatWireThem(t *testing.T) {
	for _, platform := range []hostplatform.Platform{hostplatform.Windows, hostplatform.MacOS, hostplatform.Linux} {
		c := ForPlatform(platform)
		hostsurfaceCheck(t, c.KeySound && c.PluginTriggers && c.Music && c.TypingEffects, platform.AsStr()+" plugin surfaces")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.IOS, hostplatform.Harmony} {
		c := ForPlatform(platform)
		hostsurfaceCheck(t, c.KeySound == (platform == hostplatform.Android), platform.AsStr()+" key_sound")
		hostsurfaceCheck(t, !c.PluginTriggers && !c.Music, platform.AsStr()+" triggers and music")
		hostsurfaceCheck(t, c.TypingEffects == (platform == hostplatform.Harmony), platform.AsStr()+" typing_effects")
	}
	// Only Android lists built-in helper code schemas, without Zhengma, and every one is a HelpcodeSchema id, Wubi 86 included.
	android := ForPlatform(hostplatform.Android)
	hostsurfaceCheck(t, slices.Contains(android.HelpcodeSchemas, "ziranma"), "android lists ziranma")
	hostsurfaceCheck(t, !slices.Contains(android.HelpcodeSchemas, "zhengma"), "android does not list zhengma")
	hostsurfaceCheck(t, slices.Contains(android.HelpcodeSchemas, "wubi86"), "android lists wubi86")
	for _, schema := range android.HelpcodeSchemas {
		hostsurfaceCheck(t, slices.Contains(hostsurfaceBuiltinHelpcodeSchemas, schema), schema+" is a HelpcodeSchema")
	}
	if _, present := hostsurfaceDocument(t, ForPlatform(hostplatform.Windows))["helpcode_schemas"]; present {
		t.Fatal("helpcode_schemas written for Windows")
	}
	claimed := ForPlatform(hostplatform.Windows)
	claimed.KeySound = true
	text, err := sjson.Marshal(claimed)
	if err != nil {
		t.Fatal(err)
	}
	var back HostCapabilities
	if err := sjson.Unmarshal(text, &back); err != nil || !back.KeySound {
		t.Fatalf("key_sound: %v, %v", back.KeySound, err)
	}
}

// tests.rs:1011-1028
func TestHostsurfaceCandidateWindowStyleIsOfferedWhereTheHostDrawsTheCard(t *testing.T) {
	for _, tc := range []struct {
		platform                hostplatform.Platform
		scale, opacity, corners bool
	}{
		{hostplatform.Windows, true, true, true},
		{hostplatform.MacOS, true, true, true},
		{hostplatform.Linux, true, true, true},
		{hostplatform.Harmony, false, true, true},
		{hostplatform.Android, true, false, false},
		{hostplatform.IOS, true, false, false},
	} {
		c := ForPlatform(tc.platform)
		if c.CandidateWindowScale != tc.scale || c.CandidateWindowOpacity != tc.opacity || c.CandidateCornerRadius != tc.corners {
			t.Fatalf("%v: %v %v %v", tc.platform, c.CandidateWindowScale, c.CandidateWindowOpacity, c.CandidateCornerRadius)
		}
	}
}

// hostsurfaceDefaultMixedInputMinimumPrefix is DEFAULT_MIXED_INPUT_MINIMUM_PREFIX (crates/engine-runtime/src/prefs/types.rs:750), the MixedInputPreferences default (types.rs:841); core/prefs does not carry the section yet.
const hostsurfaceDefaultMixedInputMinimumPrefix = 5

// tests.rs:1030-1058; the last Rust assertion compares two preference defaults that core/prefs does not port yet, so it is checked against the Rust source values recorded in hostsurfaceDefaultMixedInputMinimumPrefix.
func TestHostsurfaceHostsFixTheTabPagePagingKeysAndTheMixedInputPrefix(t *testing.T) {
	for _, tc := range []struct {
		platform                 hostplatform.Platform
		readsPaging, readsPrefix bool
	}{
		{hostplatform.Windows, false, false},
		{hostplatform.MacOS, false, false},
		{hostplatform.Linux, true, false},
		{hostplatform.Harmony, false, true},
		{hostplatform.Android, true, true},
		{hostplatform.IOS, true, true},
	} {
		host := ForPlatform(tc.platform)
		hostsurfaceCheck(t, host.TabPagePagingSwitches == tc.readsPaging, tc.platform.AsStr()+" tab_page_paging_switches")
		hostsurfaceCheck(t, host.MixedInputMinimumPrefix == tc.readsPrefix, tc.platform.AsStr()+" mixed_input_minimum_prefix")
		hostsurfaceCheck(t, tc.platform.ReadsMixedInputMinimumPrefix() == tc.readsPrefix, tc.platform.AsStr()+" reads_mixed_input_minimum_prefix")
	}
	hostsurfaceCheck(t, hostsurfaceDefaultMixedInputMinimumPrefix == 5, "DEFAULT_MIXED_INPUT_MINIMUM_PREFIX")
}

// tests.rs:1060-1077
func TestHostsurfaceOnlyMacosAndLinuxOfferTheCandidatePadding(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		want := platform == hostplatform.MacOS || platform == hostplatform.Linux
		hostsurfaceCheck(t, ForPlatform(platform).CandidatePadding == want, platform.AsStr()+" candidate_padding")
	}
}

// tests.rs:1079-1094
func TestHostsurfaceOnlyMacosOffersCandidateItemGeometry(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		hostsurfaceCheck(t, ForPlatform(platform).CandidateItemGeometry == (platform == hostplatform.MacOS), platform.AsStr()+" candidate_item_geometry")
	}
}

// tests.rs:1096-1119
func TestHostsurfaceTouchKeyboardGeometryIsOfferedWhereTheKeyboardAppliesIt(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		c := ForPlatform(platform)
		hostsurfaceCheck(t, c.TouchKeyboardHeight == !(platform == hostplatform.MacOS || platform == hostplatform.Linux), platform.AsStr()+" touch_keyboard_height")
		hostsurfaceCheck(t, c.TouchKeyboardSpacing == (platform != hostplatform.MacOS), platform.AsStr()+" touch_keyboard_spacing")
	}
}

// tests.rs:1121-1143
func TestHostsurfaceFullOffersEveryCompiledSchemeAndLeavesTheCapabilitiesAlone(t *testing.T) {
	full := edition.Full()
	if !slices.Equal(OfferedInputSchemes(full), CompiledInputSchemes()) {
		t.Fatalf("full offers %v", OfferedInputSchemes(full))
	}
	for _, platform := range hostsurfacePlatforms {
		before := ForPlatform(platform)
		after := ForPlatform(platform)
		after.NarrowToEdition(full)
		if !reflect.DeepEqual(after, before) {
			t.Fatalf("%v: full changed the capabilities", platform)
		}
		// full's document has no edition key, byte for byte what it was before editions existed.
		if _, present := hostsurfaceDocument(t, after)["edition"]; present {
			t.Fatalf("%v: edition written for full", platform)
		}
	}
}

// tests.rs:1145-1202
func TestHostsurfaceANarrowerEditionDropsItsMissingSchemesAndSaysWhichEditionItIs(t *testing.T) {
	wubi := edition.ByID("wubi")
	if wubi == nil {
		t.Fatal("no wubi edition")
	}
	if got := OfferedInputSchemes(wubi); !slices.Equal(got, []prefs.InputScheme{prefs.InputSchemeWubi}) {
		t.Fatalf("wubi offers %v", got)
	}
	capabilities := ForPlatform(hostplatform.MacOS)
	before := capabilities
	capabilities.NarrowToEdition(wubi)
	if !slices.Equal(capabilities.InputSchemes, []prefs.InputScheme{prefs.InputSchemeWubi}) {
		t.Fatalf("input_schemes %v", capabilities.InputSchemes)
	}
	// A copy taken before narrowing keeps its schemes.
	if len(before.InputSchemes) != 10 {
		t.Fatalf("narrowing changed a copy: %v", before.InputSchemes)
	}
	want := &EditionInfo{
		ID:                     "wubi",
		DisplayName:            "水杉五笔",
		InputSchemes:           []prefs.InputScheme{prefs.InputSchemeWubi},
		DefaultScheme:          prefs.InputSchemeWubi,
		TemporaryJapanese:      false,
		NeuralKeyboard:         false,
		OfflineGlosses:         true,
		Handwriting:            true,
		WubiMixedPinyinDefault: true,
	}
	if !reflect.DeepEqual(capabilities.Edition, want) {
		t.Fatalf("edition %+v", capabilities.Edition)
	}
	text, err := sjson.Marshal(capabilities)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]jsontext.Value
	if err := sjson.Unmarshal(text, &document); err != nil {
		t.Fatal(err)
	}
	// serde_json::json! builds a sorted map; the struct itself writes declaration order, which is this.
	const wantEdition = `{"id":"wubi","display_name":"水杉五笔","input_schemes":["wubi"],"default_scheme":"wubi","temporary_japanese":false,"neural_keyboard":false,"offline_glosses":true,"handwriting":true,"wubi_mixed_pinyin_default":true}`
	if string(document["edition"]) != wantEdition {
		t.Fatalf("edition document %s", document["edition"])
	}
	var back HostCapabilities
	if err := sjson.Unmarshal(text, &back); err != nil || !reflect.DeepEqual(back, capabilities) {
		t.Fatalf("round trip: %v", err)
	}
	// EditionInfo requires every member and rejects unknown ones.
	for _, bad := range []string{
		`{"id":"wubi","display_name":"水杉五笔","input_schemes":["wubi"],"default_scheme":"wubi","temporary_japanese":false,"neural_keyboard":false,"offline_glosses":true,"handwriting":true}`,
		`{"id":"wubi","display_name":"水杉五笔","input_schemes":["wubi"],"default_scheme":"wubi","temporary_japanese":false,"neural_keyboard":false,"offline_glosses":true,"handwriting":true,"wubi_mixed_pinyin_default":true,"extra":1}`,
	} {
		var info EditionInfo
		if err := sjson.Unmarshal([]byte(bad), &info); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}

	// A scheme the host removed at runtime (shuangpin here) is not added back by narrowing; the edition still lists all of its own schemes.
	pinyin := edition.ByID("pinyin")
	if pinyin == nil {
		t.Fatal("no pinyin edition")
	}
	linux := ForPlatform(hostplatform.Linux)
	linux.InputSchemes = slices.DeleteFunc(linux.InputSchemes, func(scheme prefs.InputScheme) bool { return scheme == prefs.InputSchemeShuangpin })
	linux.NarrowToEdition(pinyin)
	if !slices.Equal(linux.InputSchemes, []prefs.InputScheme{prefs.InputSchemeQuanpin}) {
		t.Fatalf("pinyin input_schemes %v", linux.InputSchemes)
	}
	if linux.Edition == nil || !slices.Equal(linux.Edition.InputSchemes, []prefs.InputScheme{prefs.InputSchemeQuanpin, prefs.InputSchemeShuangpin}) {
		t.Fatalf("pinyin edition %+v", linux.Edition)
	}
	hostsurfaceCheck(t, linux.Edition.TemporaryJapanese, "pinyin temporary_japanese")
	hostsurfaceCheck(t, !linux.Edition.WubiMixedPinyinDefault, "pinyin !wubi_mixed_pinyin_default")
}

// tests.rs:1204-1233
func TestHostsurfaceEditionsWithoutAChineseSchemeOfferNoHandwritingOrOfflineGlosses(t *testing.T) {
	for _, id := range []string{"japanese", "vietnamese", "tibetan"} {
		e := edition.ByID(id)
		if e == nil {
			t.Fatalf("no %s edition", id)
		}
		capabilities := ForPlatform(hostplatform.MacOS)
		hostsurfaceCheck(t, capabilities.FloatingToolbarHandwriting, id+" macos handwriting before")
		capabilities.NarrowToEdition(e)
		hostsurfaceCheck(t, !capabilities.FloatingToolbarHandwriting, id+" macos handwriting after")
		// The Windows toolbar drops the handwriting switch too; voice and the scheme switch stay.
		windows := ForPlatform(hostplatform.Windows)
		hostsurfaceCheck(t, windows.FloatingToolbarHandwriting, id+" windows handwriting before")
		windows.NarrowToEdition(e)
		hostsurfaceCheck(t, !windows.FloatingToolbarHandwriting, id+" windows handwriting after")
		hostsurfaceCheck(t, windows.FloatingToolbarVoice && windows.FloatingToolbarInputScheme, id+" windows voice and scheme")
		hostsurfaceCheck(t, capabilities.Edition != nil && !capabilities.Edition.Handwriting && !capabilities.Edition.OfflineGlosses, id+" edition features")
	}
	for _, id := range []string{"pinyin", "wubi"} {
		capabilities := ForPlatform(hostplatform.MacOS)
		capabilities.NarrowToEdition(edition.ByID(id))
		hostsurfaceCheck(t, capabilities.FloatingToolbarHandwriting, id+" handwriting")
		hostsurfaceCheck(t, capabilities.Edition != nil && capabilities.Edition.Handwriting && capabilities.Edition.OfflineGlosses, id+" edition features")
	}
}

// hostsurfaceDefaultAICandidateLimit and hostsurfaceDefaultEffectIntensity are AiAssistantPreferences::default().candidate_limit (crates/engine-runtime/src/prefs/types.rs:664) and PluginPreferences::default().effect_intensity (crates/client-core/src/preferences.rs:2361); core/prefs does not carry those sections yet.
const (
	hostsurfaceDefaultAICandidateLimit = 3
	hostsurfaceDefaultEffectIntensity  = 50
)

// tests.rs:1235-1283
func TestHostsurfaceFixedAICandidateLimitAndEffectIntensitySitAtTheirDefaults(t *testing.T) {
	for _, platform := range []hostplatform.Platform{hostplatform.MacOS, hostplatform.Windows, hostplatform.Linux, hostplatform.Harmony} {
		host := ForPlatform(platform)
		hostsurfaceCheck(t, host.FixedAICandidateLimit != nil && *host.FixedAICandidateLimit == hostsurfaceDefaultAICandidateLimit, platform.AsStr()+" fixed_ai_candidate_limit")
		hostsurfaceCheck(t, hostsurfaceDocument(t, host)["fixed_ai_candidate_limit"] == uint64(3), platform.AsStr()+" fixed_ai_candidate_limit json")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.MacOS, hostplatform.Windows, hostplatform.Harmony} {
		host := ForPlatform(platform)
		hostsurfaceCheck(t, host.FixedEffectIntensity != nil && *host.FixedEffectIntensity == hostsurfaceDefaultEffectIntensity, platform.AsStr()+" fixed_effect_intensity")
		hostsurfaceCheck(t, hostsurfaceDocument(t, host)["fixed_effect_intensity"] == uint64(50), platform.AsStr()+" fixed_effect_intensity json")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Android, hostplatform.IOS} {
		host := ForPlatform(platform)
		_, fixed := platform.FixedAICandidateLimit()
		_, present := hostsurfaceDocument(t, host)["fixed_ai_candidate_limit"]
		hostsurfaceCheck(t, host.FixedAICandidateLimit == nil && !fixed && !present, platform.AsStr()+" follows the AI candidate limit")
	}
	for _, platform := range []hostplatform.Platform{hostplatform.Linux, hostplatform.Android, hostplatform.IOS} {
		host := ForPlatform(platform)
		_, fixed := platform.FixedEffectIntensity()
		_, present := hostsurfaceDocument(t, host)["fixed_effect_intensity"]
		hostsurfaceCheck(t, host.FixedEffectIntensity == nil && !fixed && !present, platform.AsStr()+" follows the effect intensity")
	}
}

// tests.rs:1285-1300
func TestHostsurfaceEnglishOnlineCapabilityOnlyNamesAHostWithTheInputPath(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		hostsurfaceCheck(t, ForPlatform(platform).EnglishOnlineCandidates == (platform == hostplatform.MacOS), platform.AsStr()+" english_online_candidates")
	}
}

// tests.rs:1302-1321
func TestHostsurfaceCustomHelpcodeTriggerIsOfferedByHostsThatRouteSpellingSymbols(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		want := platform == hostplatform.Linux || platform == hostplatform.Harmony || platform == hostplatform.MacOS
		hostsurfaceCheck(t, ForPlatform(platform).HelpcodeTriggerKey == want, platform.AsStr()+" helpcode_trigger_key")
	}
}
