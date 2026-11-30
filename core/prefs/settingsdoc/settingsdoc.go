// Package settingsdoc is the settings file (crates/client-core/src/settings_document.rs): the shared preferences exported into a JSON file the user keeps, or imported from one, to carry the settings to another computer or across a reinstall. No account and no sign-in are involved.
//
// The file is {"format": "app.msime.client.preferences", "version": 1, "preferences": {...}}, where preferences is the preferences object of the shared preferences document without the parts that belong to this machine only (LocalSections). The macOS native settings window exports a different file (app.msime.client.settings, the Apple cloud sync key-value pairs); its content does not match, so its format name differs too, and import recognizes it and says so.
//
// Import writes nothing: it turns the file into a complete Preferences and hands it to the caller, which saves it by compare-and-swap on the revision (prefs.PreferencesStore.Save), the same path every change in the settings window takes. Export only builds the text; the host writes it where the user chose (persisted-state inventory: in-memory-serialization, settings_document.rs:80).
package settingsdoc

import (
	"bytes"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
)

// Format is FORMAT (settings_document.rs:11-12), the format name of the settings file.
const Format = "app.msime.client.preferences"

// Version is VERSION (settings_document.rs:13-14), the version written. It is also the highest version read: a newer one may carry settings this version does not know, so the file is refused as coming from a newer msime.
const Version uint64 = 1

// MaxDocumentBytes is MAX_DOCUMENT_BYTES (settings_document.rs:15-16), the size limit of a settings file, the same as the preferences document's (custom skin photos are in it too).
const MaxDocumentBytes = 1 << 20

// settingsdocMacosNativeFormat is MACOS_NATIVE_FORMAT (settings_document.rs:17-18), the format name the macOS native settings window's "Export Settings…" writes; its content is the Apple cloud sync key-value pairs, not the shared preferences.
const settingsdocMacosNativeFormat = "app.msime.client.settings"

// LocalSections is LOCAL_SECTIONS (settings_document.rs:20-45): the preferences that belong to this machine and do not travel with a settings file. The voice, AI assistant and translation services as whole sections (they hold service keys, the address, model and key only make sense together, and the local voice model path only holds on this computer), the diagnostic log switch, the usage reporting choice and its consent, the clipboard history switch and limit, English online candidates, the cloud clipboard relay, the cloud clipboard WebDAV folder, the dictionary sync WebDAV folder, the cloud candidate provider (its address, headers and templates may hold credentials), the network proxy (often an intranet host and port) and the update channel (joining beta or nightly is a choice for this one computer). Export leaves them out; import keeps this machine's values.
//
// The clipboard history switch stays with the machine for two reasons: recording what this computer copies is this machine's privacy choice, and it is off by default, so most files have it off; if it travelled with the file, importing would turn off this machine's history, and turning it off clears the stored history for good.
var LocalSections = [18]string{
	"voice_input",
	"ai_assistant",
	"custom_translation",
	"tencent_tmt",
	"aliyun_translation",
	"niutrans",
	"diagnostic_log",
	"usage_reporting",
	"usage_reporting_consent",
	"clipboard_history",
	"clipboard_history_limit",
	"cloud_clipboard_relay",
	"cloud_clipboard_webdav",
	// The dictionary sync folder's address, account and application password, for the same reason as the cloud clipboard folder.
	"dictionary_sync_webdav",
	"cloud_candidate_provider",
	"english_online_candidates",
	// A proxy address is often an intranet host and port that only holds on this machine's network.
	"network",
	// Joining beta or nightly only holds for this one computer.
	"update_channel",
}

// Error is SettingsDocumentError (settings_document.rs:47-66).
type Error uint8

const (
	// NotSettingsDocument: not JSON, or not an msime settings file.
	NotSettingsDocument Error = iota
	// MacosNativeDocument: a file the macOS native settings window exported.
	MacosNativeDocument
	// Unsupported: a settings file, but of a newer version, or with settings this version cannot read or values that do not validate.
	Unsupported
)

// Code is SettingsDocumentError::code (settings_document.rs:57-66), the error code the hosts pass between them.
func (e Error) Code() string {
	switch e {
	case NotSettingsDocument:
		return "settings_document_invalid"
	case MacosNativeDocument:
		return "settings_document_macos"
	default:
		return "settings_document_unsupported"
	}
}

func (e Error) Error() string { return e.Code() }

// ExportDocument is export_document (settings_document.rs:68-81): preferences as the content of a settings file, pretty-printed so a user opening it or comparing the files of two computers can read it. Like the serde_json::Value Rust builds, every object has its keys sorted.
func ExportDocument(preferences prefs.Preferences) (string, error) {
	object, err := prefs.SettingsdocTree(preferences)
	if err != nil {
		return "", err
	}
	for _, section := range LocalSections {
		delete(object, section)
	}
	document := map[string]any{
		"format":      Format,
		"version":     Version,
		"preferences": object,
	}
	text, err := sjson.MarshalPretty(document)
	if err != nil {
		return "", err
	}
	return string(text), nil
}

// ImportDocument is import_document (settings_document.rs:83-143): the settings file data turned into the preferences to save. The file's settings override current, LocalSections keep current's values, fuzzy_pinyin.seeded only goes from false to true (seeded here, marked seeded in the file, or fuzzy pinyin on in the file), and so do smart_punctuation_migrated, translation_ai_migrated and keyboard_reranker_migrated. A scheme from the file that this edition does not offer keeps this machine's scheme (the rule account sync applies to downloads, edition::filter_downloaded_account_settings), and an edition with a single scheme never takes the scheme from the file. The error is always an Error.
func ImportDocument(data []byte, current prefs.Preferences, e *edition.Edition) (prefs.Preferences, error) {
	if len(data) > MaxDocumentBytes {
		return prefs.Preferences{}, NotSettingsDocument
	}
	// A user may open the file in Notepad and save it back; the byte order mark of "UTF-8 with BOM" is not part of the content.
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	var document any
	if err := sjson.Unmarshal(data, &document); err != nil {
		return prefs.Preferences{}, NotSettingsDocument
	}
	root, _ := document.(map[string]any)
	format, isString := root["format"].(string)
	if isString && format == settingsdocMacosNativeFormat {
		return prefs.Preferences{}, MacosNativeDocument
	}
	if !isString || format != Format {
		return prefs.Preferences{}, NotSettingsDocument
	}
	// Value::as_u64 answers only for a non-negative integer, which sjson reads as uint64; 1.0 is a float and not a version.
	if version, ok := root["version"].(uint64); !ok || version < 1 || version > Version {
		return prefs.Preferences{}, Unsupported
	}
	imported, ok := root["preferences"].(map[string]any)
	if !ok {
		return prefs.Preferences{}, Unsupported
	}
	local, err := prefs.SettingsdocTree(current)
	if err != nil {
		return prefs.Preferences{}, Unsupported
	}
	for _, section := range LocalSections {
		delete(imported, section)
		if value, ok := local[section]; ok {
			imported[section] = value
		}
	}
	// The Preferences reader tolerates unknown members and values a newer version added to the enabled lists (an older version must read a newer one's document), but import does not: a setting this version does not know means the file comes from a newer version, and importing only the known part would silently drop the rest, so the whole file is refused. Unknown actions in the text edit panel order do not count: the order only places the buttons, and a newer version that reads the order back appends the dropped actions at the end.
	preferences, newer, err := prefs.SettingsdocDecodeStrict(imported)
	if err != nil || newer {
		return prefs.Preferences{}, Unsupported
	}
	// Record that the one-time seeding was done; the file must not let this machine seed again rules the user turned off. When the file marks it seeded (written with the file on export) or has fuzzy pinyin on, the rules were decided on the other computer (an intentionally empty selection included), so it is marked seeded and this machine's first enable no longer overwrites them with every rule (PreferencesStore.Save, the Windows settings window and the shared settings page all seed by this marker on the first enable).
	preferences.FuzzyPinyin.Seeded = current.FuzzyPinyin.Seeded || preferences.FuzzyPinyin.Seeded || preferences.FuzzyPinyin.Enabled
	// The one-time smart punctuation migration marker only goes from false to true. The file's smart punctuation is imported as written and not migrated again: it is the user's own choice to override this machine, and a false in an old file may have been turned off on purpose on Linux or a phone; the two cannot be told apart.
	preferences.SmartPunctuationMigrated = current.SmartPunctuationMigrated || preferences.SmartPunctuationMigrated
	// The same for the AI translation migration marker: the file's translation service choice is imported as written and not migrated again.
	preferences.TranslationAIMigrated = current.TranslationAIMigrated || preferences.TranslationAIMigrated
	// The same for the marker of the sentence-level "enhanced" default: the file's neural_keyboard is imported as written and not migrated again.
	preferences.KeyboardRerankerMigrated = current.KeyboardRerankerMigrated || preferences.KeyboardRerankerMigrated
	settingsdocNarrowToEdition(&preferences, current, e)
	if preferences.Validate() != nil {
		return prefs.Preferences{}, Unsupported
	}
	return preferences, nil
}

// settingsdocNarrowToEdition is narrow_to_edition (settings_document.rs:145-164).
func settingsdocNarrowToEdition(preferences *prefs.Preferences, current prefs.Preferences, e *edition.Edition) {
	singleScheme := len(e.InputSchemes) <= 1
	if singleScheme || !e.Offers(preferences.Scheme.String()) {
		preferences.Scheme = current.Scheme
		preferences.LastChineseScheme = settingsdocCloneChinese(current.LastChineseScheme)
	}
	if last := preferences.LastChineseScheme; last != nil && !e.Offers(last.InputScheme().String()) {
		if kept := current.LastChineseScheme; kept != nil && e.Offers(kept.InputScheme().String()) {
			preferences.LastChineseScheme = settingsdocCloneChinese(kept)
		} else {
			preferences.LastChineseScheme = settingsdocChineseOfDefault(e)
		}
	}
	// The touch keyboard scheme list is narrowed per edition; an edition other than full does not take it from another edition's file.
	if !e.IsFull() {
		schemes := current.TouchKeyboardSchemes
		if selected := schemes.Selected; selected != nil {
			copied := *selected
			schemes.Selected = &copied
		}
		preferences.TouchKeyboardSchemes = schemes
	}
}

// settingsdocChineseOfDefault is ChineseScheme::of(edition.default_scheme): nil when the edition's default scheme is not a Chinese one. The edition table's default schemes are checked when it is parsed, so an unknown one cannot occur; it reads as nil too.
func settingsdocChineseOfDefault(e *edition.Edition) *prefs.ChineseScheme {
	scheme, ok := prefs.ParseInputScheme(e.DefaultScheme)
	if !ok {
		return nil
	}
	chinese, ok := prefs.ChineseSchemeOf(scheme)
	if !ok {
		return nil
	}
	return &chinese
}

func settingsdocCloneChinese(scheme *prefs.ChineseScheme) *prefs.ChineseScheme {
	if scheme == nil {
		return nil
	}
	copied := *scheme
	return &copied
}
