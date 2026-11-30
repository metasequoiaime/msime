package hostsurface

import (
	"slices"

	"msime/core/base/hostplatform"
	"msime/core/prefs"
)

// hostsurfaceIn reports whether platform is one of the listed ones, Rust's matches!(platform, A | B | ...).
func hostsurfaceIn(platform hostplatform.Platform, platforms ...hostplatform.Platform) bool {
	return slices.Contains(platforms, platform)
}

// hostsurfaceSome is Rust's Some(value) for an Option<u8>.
func hostsurfaceSome(value uint8) *uint8 { return &value }

// ForPlatform is HostCapabilities::for_platform (host_surface.rs:589-964): the capabilities as they stand today for each shipped host. Slices that add a capability to a host flip its flag there and here, and every consumer follows. The reasons for each value are the comments on the Rust match arms; they are summarised here only where the value is not plain from the platform list. A platform outside the enum gets the values a platform matching no list gets, and MarshalJSON refuses it.
func ForPlatform(platform hostplatform.Platform) HostCapabilities {
	const (
		windows = hostplatform.Windows
		macos   = hostplatform.MacOS
		linux   = hostplatform.Linux
		android = hostplatform.Android
		ios     = hostplatform.IOS
		harmony = hostplatform.Harmony
	)
	in := func(platforms ...hostplatform.Platform) bool { return hostsurfaceIn(platform, platforms...) }
	desktop := platform.IsDesktop()

	var fixedCandidatePageSize *uint8
	var fixedCandidateLayout *prefs.CandidateLayout
	if platform == ios {
		// The iOS strip pages in nines and is always a horizontal row, whatever the shared document says.
		fixedCandidatePageSize = hostsurfaceSome(9)
		layout := prefs.CandidateLayoutHorizontal
		fixedCandidateLayout = &layout
	}
	var fixedAICandidateLimit, fixedEffectIntensity *uint8
	if limit, ok := platform.FixedAICandidateLimit(); ok {
		fixedAICandidateLimit = hostsurfaceSome(limit)
	}
	if intensity, ok := platform.FixedEffectIntensity(); ok {
		fixedEffectIntensity = hostsurfaceSome(intensity)
	}
	var helpcodeSchemas []string
	if platform == android {
		helpcodeSchemas = slices.Clone(hostsurfaceAndroidHelpcodeSchemas[:])
	}

	return HostCapabilities{
		Platform:       platform,
		MobileSettings: !desktop,
		KoreanRomaja:   desktop,
		// Linux restarts IBus; Windows asks the supervised native Server over its auxiliary pipe; macOS starts a fresh bundle instance with --reregister-input-source.
		RestartInputMethod: in(windows, linux, macos),
		PanelWindows:       desktop,
		// The HarmonyOS keyboard learns the editor's application from the editor attribute's bundle name, so it keeps a per-application map too.
		IMEModeScope:      in(linux, windows, macos, android, harmony),
		AppInputModeRules: desktop,
		VimModeApps:       in(macos, windows),
		TypingStatistics:  true,
		FuzzyPinyin:       in(windows, linux, macos, android, ios, harmony),
		SystemFonts:       desktop || platform == harmony,
		WindowChrome:      desktop,
		// A HarmonyOS 2in1 draws one from the input method's own status-bar panel.
		FloatingToolbar:              desktop || platform == harmony,
		FloatingToolbarAppearance:    in(windows, macos, harmony, linux),
		FloatingToolbarComponents:    desktop || platform == harmony,
		FloatingToolbarHandwriting:   in(macos, windows, linux),
		FloatingToolbarVoice:         in(macos, windows, linux),
		FloatingToolbarInputScheme:   in(macos, windows, linux),
		FloatingToolbarIdleBehavior:  platform == macos,
		ModeSwitchShortcuts:          in(linux, windows, macos, android, harmony),
		PanelShortcuts:               in(linux, windows, macos, harmony),
		NumberRowSelection:           in(linux, android, harmony),
		VoiceCaptureDevices:          in(linux, windows, macos, harmony),
		CandidateFontControls:        true,
		CandidatePageNumber:          in(linux, macos, windows, android),
		AppLogo:                      in(macos, windows, linux),
		TraditionalChineseVariants:   in(linux, macos, android),
		CandidatePreeditFont:         in(windows, macos, harmony, android, ios),
		CandidateRowColors:           in(windows, macos, linux, harmony, android, ios),
		CandidateSelectionAppearance: in(windows, macos, harmony, android, ios),
		// Desktop hosts follow the theme and skin for the border and number colours; only the Android and iOS strips read the user's colours.
		CandidateBorderColor: in(android, ios),
		CandidateNumberColor: in(android, ios),
		// HarmonyOS declares the scale from its settings bridge by form factor, not by platform.
		CandidateWindowScale:   in(windows, macos, linux, android, ios),
		CandidateWindowOpacity: in(windows, macos, harmony, linux),
		CandidateCornerRadius:  in(windows, macos, linux, harmony),
		CandidatePadding:       in(macos, linux),
		CandidateItemGeometry:  platform == macos,
		CandidateFollowCursor:  in(windows, macos, harmony),
		InputModeHud:           in(macos, harmony, linux, windows),
		InputModeStatusItem:    platform == macos,
		// Linux expands the grid only on the Fcitx5 native canvas, reported at runtime (ApplyLinuxNativeCanvas).
		ExpandCandidates:    platform == macos,
		SurfaceThemesFollow: !in(android, ios),
		VoiceCommitMode:     in(windows, macos),
		ShuangpinPreedit:    true,
		ShuangpinKeymapHint: in(macos, windows, linux),
		CharacterWidth:      true,
		// Harmony reaches this through its form-factor projection of panel_windows.
		MaintenanceShortcuts:    desktop || platform == android,
		FullwidthChord:          in(macos, android, windows),
		ToggleHotkeyChords:      platform == macos,
		VoiceProviderSettings:   true,
		VoicePunctuation:        platform == harmony,
		VoiceStreamPreedit:      !in(android, ios),
		VoiceSpaceLockSwitch:    in(android, ios),
		VoiceCueSwitches:        in(android, ios),
		VoiceCaptureBackends:    !in(macos, windows, harmony),
		EnglishSuggestions:      in(android, harmony),
		EnglishOnlineCandidates: platform == macos,
		HelpcodeTriggerKey:      in(linux, harmony, macos),
		HelpcodeShiftEntry:      in(android, harmony, ios),
		// The skin folder is inside the sandbox on HarmonyOS and in the App Group container on iOS, so the skin is picked and copied in instead.
		SkinDirectoryImport:    in(harmony, ios),
		CandidateSkinEditor:    desktop,
		FixedCandidatePageSize: fixedCandidatePageSize,
		MaxCandidatePageSize:   platform.MaxCandidatePageSize(),
		FixedAICandidateLimit:  fixedAICandidateLimit,
		FixedEffectIntensity:   fixedEffectIntensity,
		FixedCandidateLayout:   fixedCandidateLayout,
		TouchToolbarComponents: in(ios, android),
		TouchToolbarTools:      platform == harmony,
		TouchKeyboardHeight:    in(windows, android, ios, harmony),
		TouchKeyboardSpacing:   platform != macos,
		// Linux keeps AI credentials in the provider service's owner-only configuration file; every other host holds the token itself.
		AIProviderCredentials: platform == linux,
		// HarmonyOS withholds AI generation until it holds the qualifications (the keyboard-side gate is AiGenerationGate.ts) and community contribution until real-name verification is in place (CommunityContributionGate.ts).
		AIGeneration:          platform != harmony,
		CommunityContribution: platform != harmony,
		CandidateEnglishFont:  true,
		VocabularyReview:      true,
		WordbookPacks:         desktop,
		// The Linux settings app fills this from whether spd-say is on PATH.
		ReadAloud:              platform != linux,
		SymbolSetPacks:         desktop,
		ScriptPlugins:          desktop,
		KeySound:               desktop || platform == android,
		PluginTriggers:         desktop,
		Music:                  desktop,
		TypingEffects:          desktop || platform == harmony,
		CapsLockPunctuation:    in(macos, linux),
		CapsLockLanguageSwitch: desktop,
		ShiftLetterEntrySwitch: desktop,
		QuickPhraseCandidates:  in(macos, linux),
		CaretEditSuffix:        desktop,
		NextWordPrediction:     platform.ShowsNextWordPrediction(),
		JapaneseToggleShortcut: in(windows, linux),
		TrilingualCycle:        platform == macos,
		// macOS, Windows and HarmonyOS fix both paging key groups on.
		TabPagePagingSwitches:   !in(macos, windows, harmony),
		MixedInputMinimumPrefix: platform.ReadsMixedInputMinimumPrefix(),
		// Every host routes the Cantonese, Zhuyin, Vietnamese, Tibetan and Stroke keys and ships the dictionaries Cantonese, Zhuyin and Stroke need.
		InputSchemes:    CompiledInputSchemes(),
		HelpcodeSchemas: helpcodeSchemas,
	}
}
