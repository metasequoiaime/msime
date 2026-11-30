//go:build darwin

package macos

import (
	"slices"
	"strings"

	"msime/core/edition"
)

// DownloadableDefaultsKey is the defaults key the input method's Swift backend writes the downloadable on-device translation pairs under (macos_translation.rs:13-14).
const DownloadableDefaultsKey = "MSIMEOnDeviceTranslationDownloadableLanguages"

// LanguageSettingsURL is the System Settings pane of 语言与地区, where translation languages are downloaded; System Settings has no URL for the sheet itself (macos_translation.rs:16-18).
const LanguageSettingsURL = "x-apple.systempreferences:com.apple.Localization-Settings.extension"

// The translation methods run defaults and open by name, found on PATH, as Command::new("defaults") and Command::new("open") do (macos_translation.rs:60-71, 88-100), where the other macOS methods name /usr/bin.
const (
	TranslationDefaultsTool = "defaults"
	TranslationOpenTool     = "open"
)

// translationLanguages are the languages every translation provider accepts, msime_client_core::translation::is_supported_translation_language (crates/client-core/src/translation.rs:127-129).
var translationLanguages = []string{"zh", "en", "fr", "ja", "es", "ru", "de", "ko"}

// ParseDownloadable is the choosable target languages in the defaults value, in order and once each: anything else in it is not the settings page's to report (macos_translation.rs:43-56).
func ParseDownloadable(value string) []string {
	codes := make([]string, 0, 7)
	for _, code := range strings.Split(strings.TrimSpace(value), ",") {
		code = strings.TrimSpace(code)
		if code != "zh" && slices.Contains(translationLanguages, code) && !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	return codes
}

// OnDeviceTranslationLanguages is the target codes whose Simplified Chinese pair the input method found downloadable but not yet downloaded (macos_translation.rs:58-81): defaults read of DownloadableDefaultsKey in the input method's domain. False when defaults cannot run; a key defaults cannot read is none, as the input method removes it once every pair it listed is downloaded and never writes it before it first asks.
func OnDeviceTranslationLanguages(identity *edition.MacosIdentity, run Runner) ([]string, bool) {
	output, result := run(Command{Path: TranslationDefaultsTool, Args: []string{"read", identity.InputMethodBundleID, DownloadableDefaultsKey}, Output: true})
	switch result {
	case RunNotStarted:
		return nil, false
	case RunFailed:
		return []string{}, true
	}
	return ParseDownloadable(strings.ToValidUTF8(string(output), "�")), true
}
