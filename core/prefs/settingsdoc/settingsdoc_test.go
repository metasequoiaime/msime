package settingsdoc

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
)

// The tests of settings_document.rs (mod tests, :166-641), one Go test per Rust #[test], named after it. The markers say "Port of" rather than the "// rust:" form, which scripts/check-go-prefs-test-port.py reserves for its own inventory of preference test files.

// settingsdocTestWithEveryCredential is with_every_credential (settings_document.rs:171-182): every credential slot filled with a distinct synthetic secret.
func settingsdocTestWithEveryCredential(preferences prefs.Preferences) prefs.Preferences {
	for index, slot := range preferences.CredentialSlots() {
		secret := fmt.Sprintf("synthetic-secret-%d", index)
		switch {
		case slot.Text != nil:
			*slot.Text = secret
		case slot.Map != nil:
			if *slot.Map == nil {
				*slot.Map = map[string]string{}
			}
			(*slot.Map)["synthetic"] = secret
		}
	}
	return preferences
}

// settingsdocTestExport exports preferences, failing the test when it cannot.
func settingsdocTestExport(t *testing.T, preferences prefs.Preferences) string {
	t.Helper()
	text, err := ExportDocument(preferences)
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}
	return text
}

// settingsdocTestParse reads text as a serde_json::Value would hold it.
func settingsdocTestParse(t *testing.T, text string) map[string]any {
	t.Helper()
	var document map[string]any
	if err := sjson.Unmarshal([]byte(text), &document); err != nil {
		t.Fatalf("Unmarshal(%s): %v", text, err)
	}
	return document
}

// settingsdocTestText writes a document tree as serde_json::to_string (and Value::to_string) writes it.
func settingsdocTestText(t *testing.T, document any) string {
	t.Helper()
	text, err := sjson.Marshal(document)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return string(text)
}

// settingsdocTestPreferences is document["preferences"] as an object.
func settingsdocTestPreferences(t *testing.T, document map[string]any) map[string]any {
	t.Helper()
	object, ok := document["preferences"].(map[string]any)
	if !ok {
		t.Fatalf("preferences is not an object: %#v", document["preferences"])
	}
	return object
}

// settingsdocTestImport imports text, failing the test on an error.
func settingsdocTestImport(t *testing.T, text string, current prefs.Preferences, e *edition.Edition) prefs.Preferences {
	t.Helper()
	imported, err := ImportDocument([]byte(text), current, e)
	if err != nil {
		t.Fatalf("ImportDocument: %v", err)
	}
	return imported
}

// settingsdocTestSame 检查导入结果的 JSON 编码一致；存储层的免写比较另外按 Rust PartialEq 处理浮点数正负零。
func settingsdocTestSame(t *testing.T, what string, got, want any) {
	t.Helper()
	gotText, err := sjson.Marshal(got)
	if err != nil {
		t.Fatalf("%s: Marshal: %v", what, err)
	}
	wantText, err := sjson.Marshal(want)
	if err != nil {
		t.Fatalf("%s: Marshal: %v", what, err)
	}
	if !bytes.Equal(gotText, wantText) {
		t.Errorf("%s:\n got %s\nwant %s", what, gotText, wantText)
	}
}

// settingsdocTestRefused fails the test unless importing text gives want.
func settingsdocTestRefused(t *testing.T, what string, data []byte, current prefs.Preferences, e *edition.Edition, want Error) {
	t.Helper()
	_, err := ImportDocument(data, current, e)
	var got Error
	if !errors.As(err, &got) || got != want {
		t.Errorf("%s: ImportDocument error %v, want %v", what, err, want)
	}
}

// settingsdocTestStore is a PreferencesStore over a fresh temporary state directory.
func settingsdocTestStore(t *testing.T) *prefs.PreferencesStore {
	t.Helper()
	return prefs.NewPreferencesStore(t.TempDir())
}

// settingsdocTestSave saves through the store's compare-and-swap, failing the test on an error.
func settingsdocTestSave(t *testing.T, store *prefs.PreferencesStore, revision uint64, preferences prefs.Preferences) prefs.PreferencesSnapshot {
	t.Helper()
	saved, err := store.Save(revision, preferences)
	if err != nil {
		t.Fatalf("Save(%d): %v", revision, err)
	}
	return saved
}

func TestSettingsdocExportNeverWritesACredentialOrALocalSection(t *testing.T) {
	// Port of settings_document.rs::export_never_writes_a_credential_or_a_local_section
	preferences := settingsdocTestWithEveryCredential(prefs.DefaultPreferences())
	text := settingsdocTestExport(t, preferences)
	if strings.Contains(text, "synthetic-secret") {
		t.Fatalf("export holds a credential: %s", text)
	}
	document := settingsdocTestParse(t, text)
	if document["format"] != Format {
		t.Errorf("format %#v, want %s", document["format"], Format)
	}
	if document["version"] != Version {
		t.Errorf("version %#v, want %d", document["version"], Version)
	}
	object := settingsdocTestPreferences(t, document)
	for _, section := range LocalSections {
		if _, ok := object[section]; ok {
			t.Errorf("export holds the local section %s", section)
		}
	}
}

func TestSettingsdocARoundTripKeepsSharedSettingsAndThisMachineSLocalOnes(t *testing.T) {
	// Port of settings_document.rs::a_round_trip_keeps_shared_settings_and_this_machine_s_local_ones
	exported := prefs.DefaultPreferences()
	exported.CandidatePageSize = 9
	exported.ChinesePunctuation = !exported.ChinesePunctuation
	exported.Scheme = prefs.InputSchemeShuangpin
	exported.UsageReporting = false
	exported.ClipboardHistory = false
	exported.VoiceInput.ASRModelPath = "/elsewhere/model"
	// The local recognition pause and stop sensitivity (#10310) are tuned to this machine's microphone and surroundings and do not travel with the file either.
	exported.VoiceInput.PauseMillis = 800
	exported.VoiceInput.StopSensitivity = 90
	text := settingsdocTestExport(t, exported)
	if strings.Contains(text, "pause_millis") || strings.Contains(text, "stop_sensitivity") {
		t.Fatalf("export holds the voice pause settings: %s", text)
	}

	current := prefs.DefaultPreferences()
	current.VoiceInput.ASRToken = "synthetic-local-token"
	current.AiAssistant.Token = "synthetic-local-token"
	current.UsageReporting = true
	current.ClipboardHistory = true
	current.VoiceInput.ASRModelPath = "/here/model"
	current.VoiceInput.PauseMillis = 4000
	current.VoiceInput.StopSensitivity = 20
	current.FuzzyPinyin.Seeded = true
	imported := settingsdocTestImport(t, text, current, edition.Full())

	if imported.CandidatePageSize != 9 {
		t.Errorf("candidate_page_size %d, want 9", imported.CandidatePageSize)
	}
	if imported.ChinesePunctuation != exported.ChinesePunctuation {
		t.Errorf("chinese_punctuation %v, want %v", imported.ChinesePunctuation, exported.ChinesePunctuation)
	}
	if imported.Scheme != prefs.InputSchemeShuangpin {
		t.Errorf("scheme %v, want shuangpin", imported.Scheme)
	}
	if !imported.UsageReporting {
		t.Error("usage_reporting off, want this machine's on")
	}
	if !imported.ClipboardHistory {
		t.Error("clipboard_history off, want this machine's on")
	}
	settingsdocTestSame(t, "voice_input", imported.VoiceInput, current.VoiceInput)
	settingsdocTestSame(t, "ai_assistant", imported.AiAssistant, current.AiAssistant)
	settingsdocTestSame(t, "custom_translation", imported.CustomTranslation, current.CustomTranslation)
	settingsdocTestSame(t, "tencent_tmt", imported.TencentTmt, current.TencentTmt)
	settingsdocTestSame(t, "niutrans", imported.Niutrans, current.Niutrans)
	settingsdocTestSame(t, "diagnostic_log", imported.DiagnosticLog, current.DiagnosticLog)
	if !imported.FuzzyPinyin.Seeded {
		t.Error("fuzzy_pinyin.seeded cleared")
	}
}

// A file exported before the default changed has no smart punctuation migration marker. Import takes the file's value (off stays off) and keeps this machine's marker, so reading the document later does not turn the imported "off" on as an old default.
func TestSettingsdocAnOldFileKeepsItsSmartPunctuationAndThisMachineSMarker(t *testing.T) {
	// Port of settings_document.rs::an_old_file_keeps_its_smart_punctuation_and_this_machine_s_marker
	document := settingsdocTestParse(t, settingsdocTestExport(t, prefs.DefaultPreferences()))
	object := settingsdocTestPreferences(t, document)
	if object["smart_punctuation_migrated"] != true {
		t.Fatalf("smart_punctuation_migrated %#v, want true", object["smart_punctuation_migrated"])
	}
	delete(object, "smart_punctuation_migrated")
	object["smart_punctuation"] = false
	text := settingsdocTestText(t, document)

	imported := settingsdocTestImport(t, text, prefs.DefaultPreferences(), edition.Full())
	if imported.SmartPunctuation {
		t.Error("smart_punctuation on, want the file's off")
	}
	if !imported.SmartPunctuationMigrated {
		t.Error("smart_punctuation_migrated cleared")
	}
}

// A file exported before the choice became explicit has no AI translation migration marker. Import takes the file's value and keeps this machine's marker, so reading the document later does not rewrite the imported translation service by the old rule.
func TestSettingsdocAnOldFileKeepsItsTranslationServiceAndThisMachineSMarker(t *testing.T) {
	// Port of settings_document.rs::an_old_file_keeps_its_translation_service_and_this_machine_s_marker
	document := settingsdocTestParse(t, settingsdocTestExport(t, prefs.DefaultPreferences()))
	object := settingsdocTestPreferences(t, document)
	if object["translation_ai_migrated"] != true {
		t.Fatalf("translation_ai_migrated %#v, want true", object["translation_ai_migrated"])
	}
	delete(object, "translation_ai_migrated")
	text := settingsdocTestText(t, document)

	imported := settingsdocTestImport(t, text, prefs.DefaultPreferences(), edition.Full())
	if imported.TranslationAI {
		t.Error("translation_ai on, want the file's off")
	}
	if !imported.TranslationAIMigrated {
		t.Error("translation_ai_migrated cleared")
	}
}

// A file exported before the sentence level default became "enhanced" has no migration marker and neural_keyboard is the then-default false. Import takes the file's value ("standard") and keeps this machine's marker, so reading the document later does not turn it into "enhanced" again.
func TestSettingsdocAnOldFileKeepsItsSentenceLevelAndThisMachineSMarker(t *testing.T) {
	// Port of settings_document.rs::an_old_file_keeps_its_sentence_level_and_this_machine_s_marker
	document := settingsdocTestParse(t, settingsdocTestExport(t, prefs.DefaultPreferences()))
	object := settingsdocTestPreferences(t, document)
	if object["keyboard_reranker_migrated"] != true {
		t.Fatalf("keyboard_reranker_migrated %#v, want true", object["keyboard_reranker_migrated"])
	}
	delete(object, "keyboard_reranker_migrated")
	association, ok := object["sentence_association"].(map[string]any)
	if !ok {
		t.Fatalf("sentence_association is not an object: %#v", object["sentence_association"])
	}
	association["neural_keyboard"] = false
	text := settingsdocTestText(t, document)

	imported := settingsdocTestImport(t, text, prefs.DefaultPreferences(), edition.Full())
	if imported.SentenceAssociation.NeuralKeyboard {
		t.Error("neural_keyboard on, want the file's off")
	}
	if !imported.KeyboardRerankerMigrated {
		t.Error("keyboard_reranker_migrated cleared")
	}
}

func TestSettingsdocALocalSectionWrittenIntoTheFileByHandIsIgnored(t *testing.T) {
	// Port of settings_document.rs::a_local_section_written_into_the_file_by_hand_is_ignored
	document := settingsdocTestParse(t, settingsdocTestExport(t, prefs.DefaultPreferences()))
	object := settingsdocTestPreferences(t, document)
	object["usage_reporting"] = false
	object["ai_assistant"] = map[string]any{"token": "planted"}
	current := prefs.DefaultPreferences()
	imported := settingsdocTestImport(t, settingsdocTestText(t, document), current, edition.Full())
	if imported.UsageReporting != current.UsageReporting {
		t.Errorf("usage_reporting %v, want this machine's %v", imported.UsageReporting, current.UsageReporting)
	}
	settingsdocTestSame(t, "ai_assistant", imported.AiAssistant, current.AiAssistant)
}

func TestSettingsdocReportingConsentHistoryCannotLeaveOrEnterViaASettingsFile(t *testing.T) {
	// Port of settings_document.rs::reporting_consent_history_cannot_leave_or_enter_via_a_settings_file
	store := settingsdocTestStore(t)
	// Rust gets the consent from PreferencesStore::usage_reporting_consent, which starts the history while reporting is on without one; that reader belongs to P2-37 and is not in this layer's base, so the history is started here the way the store starts it when reporting is turned on (prefs.PreferencesStore.Save), which leaves the same kind of document behind.
	off := prefs.DefaultPreferences()
	off.UsageReporting = false
	saved := settingsdocTestSave(t, store, 0, off)
	on := saved.Preferences
	on.UsageReporting = true
	settingsdocTestSave(t, store, saved.Revision, on)
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	current := loaded.Preferences
	consent := current.UsageReportingConsent
	if consent == nil {
		t.Fatal("no reporting consent after turning reporting on")
	}
	text := settingsdocTestExport(t, current)
	if strings.Contains(text, "usage_reporting_consent") {
		t.Fatalf("export holds the consent: %s", text)
	}
	if strings.Contains(text, consent.Epoch.String()) {
		t.Fatalf("export holds the consent epoch: %s", text)
	}
	document := settingsdocTestParse(t, text)
	settingsdocTestPreferences(t, document)["usage_reporting_consent"] = map[string]any{
		"epoch": "11111111-1111-4111-8111-111111111111", "since_unix_ms": uint64(1),
	}
	imported := settingsdocTestImport(t, settingsdocTestText(t, document), current, edition.Full())
	if imported.UsageReportingConsent == nil || *imported.UsageReportingConsent != *consent {
		t.Errorf("usage_reporting_consent %+v, want this machine's %+v", imported.UsageReportingConsent, *consent)
	}
}

// The update channel belongs to this machine: export leaves it out, a channel written into the file by hand is ignored, and this machine's channel stays after import.
func TestSettingsdocTheUpdateChannelStaysOnThisMachine(t *testing.T) {
	// Port of settings_document.rs::the_update_channel_stays_on_this_machine
	exported := prefs.DefaultPreferences()
	exported.UpdateChannel = prefs.UpdateChannelNightly
	document := settingsdocTestParse(t, settingsdocTestExport(t, exported))
	object := settingsdocTestPreferences(t, document)
	if _, ok := object["update_channel"]; ok {
		t.Fatal("export holds update_channel")
	}

	object["update_channel"] = "nightly"
	current := prefs.DefaultPreferences()
	current.UpdateChannel = prefs.UpdateChannelBeta
	text := settingsdocTestText(t, document)
	if imported := settingsdocTestImport(t, text, current, edition.Full()); imported.UpdateChannel != prefs.UpdateChannelBeta {
		t.Errorf("update_channel %v, want beta", imported.UpdateChannel)
	}
	if imported := settingsdocTestImport(t, text, prefs.DefaultPreferences(), edition.Full()); imported.UpdateChannel != prefs.UpdateChannelStable {
		t.Errorf("update_channel %v, want stable", imported.UpdateChannel)
	}
}

// The relay's address and token belong to this machine: export leaves them out, one written into the file by hand is ignored, and the relay configured here stays as it is after import.
func TestSettingsdocTheCloudClipboardRelayStaysOnThisMachine(t *testing.T) {
	// Port of settings_document.rs::the_cloud_clipboard_relay_stays_on_this_machine
	exported := prefs.DefaultPreferences()
	exported.CloudClipboardRelay.URL = "https://relay.example.test/msime"
	exported.CloudClipboardRelay.Token = "synthetic-relay-token-exported"
	text := settingsdocTestExport(t, exported)
	if strings.Contains(text, "relay.example.test") || strings.Contains(text, "synthetic-relay-token") {
		t.Fatalf("export holds the relay: %s", text)
	}

	document := settingsdocTestParse(t, text)
	settingsdocTestPreferences(t, document)["cloud_clipboard_relay"] = map[string]any{
		"url":   "https://planted.example.test",
		"token": "synthetic-relay-token-planted",
	}
	current := prefs.DefaultPreferences()
	current.CloudClipboardRelay.URL = "https://own.example.test"
	current.CloudClipboardRelay.Token = "synthetic-relay-token-current"
	planted := settingsdocTestText(t, document)
	imported := settingsdocTestImport(t, planted, current, edition.Full())
	if imported.CloudClipboardRelay != current.CloudClipboardRelay {
		t.Errorf("cloud_clipboard_relay %+v, want %+v", imported.CloudClipboardRelay, current.CloudClipboardRelay)
	}

	// Without a relay configured here, the file's one is not brought in either.
	imported = settingsdocTestImport(t, planted, prefs.DefaultPreferences(), edition.Full())
	if imported.CloudClipboardRelay.IsConfigured() {
		t.Errorf("cloud_clipboard_relay %+v configured from the file", imported.CloudClipboardRelay)
	}
}

// The WebDAV folder's address, account and application password belong to this machine as well.
func TestSettingsdocTheCloudClipboardWebdavStaysOnThisMachine(t *testing.T) {
	// Port of settings_document.rs::the_cloud_clipboard_webdav_stays_on_this_machine
	exported := prefs.DefaultPreferences()
	exported.CloudClipboardWebDav.URL = "https://dav.example.test/msime"
	exported.CloudClipboardWebDav.Username = "synthetic-exported@example.test"
	exported.CloudClipboardWebDav.Password = "synthetic-exported-password"
	text := settingsdocTestExport(t, exported)
	if strings.Contains(text, "dav.example.test") || strings.Contains(text, "synthetic-exported") {
		t.Fatalf("export holds the WebDAV folder: %s", text)
	}

	document := settingsdocTestParse(t, text)
	settingsdocTestPreferences(t, document)["cloud_clipboard_webdav"] = map[string]any{
		"url":      "https://planted.example.test",
		"username": "planted@example.test",
		"password": "synthetic-planted-password",
	}
	current := prefs.DefaultPreferences()
	current.CloudClipboardWebDav.URL = "https://own.example.test"
	current.CloudClipboardWebDav.Username = "own@example.test"
	current.CloudClipboardWebDav.Password = "synthetic-own-password"
	planted := settingsdocTestText(t, document)
	imported := settingsdocTestImport(t, planted, current, edition.Full())
	if imported.CloudClipboardWebDav != current.CloudClipboardWebDav {
		t.Errorf("cloud_clipboard_webdav %+v, want %+v", imported.CloudClipboardWebDav, current.CloudClipboardWebDav)
	}
	imported = settingsdocTestImport(t, planted, prefs.DefaultPreferences(), edition.Full())
	if imported.CloudClipboardWebDav.IsConfigured() {
		t.Errorf("cloud_clipboard_webdav %+v configured from the file", imported.CloudClipboardWebDav)
	}
}

func TestSettingsdocTheDictionarySyncWebdavStaysOnThisMachine(t *testing.T) {
	// Port of settings_document.rs::the_dictionary_sync_webdav_stays_on_this_machine
	exported := prefs.DefaultPreferences()
	exported.DictionarySyncWebDav.URL = "https://dav.example.test/msime"
	exported.DictionarySyncWebDav.Username = "synthetic-exported@example.test"
	exported.DictionarySyncWebDav.Password = "synthetic-exported-password"
	text := settingsdocTestExport(t, exported)
	if strings.Contains(text, "dav.example.test") || strings.Contains(text, "synthetic-exported") {
		t.Fatalf("export holds the dictionary sync folder: %s", text)
	}

	document := settingsdocTestParse(t, text)
	settingsdocTestPreferences(t, document)["dictionary_sync_webdav"] = map[string]any{
		"url":      "https://planted.example.test",
		"username": "planted@example.test",
		"password": "synthetic-planted-password",
	}
	current := prefs.DefaultPreferences()
	current.DictionarySyncWebDav.URL = "https://own.example.test"
	current.DictionarySyncWebDav.Username = "own@example.test"
	current.DictionarySyncWebDav.Password = "synthetic-own-password"
	imported := settingsdocTestImport(t, settingsdocTestText(t, document), current, edition.Full())
	if imported.DictionarySyncWebDav != current.DictionarySyncWebDav {
		t.Errorf("dictionary_sync_webdav %+v, want %+v", imported.DictionarySyncWebDav, current.DictionarySyncWebDav)
	}
}

func TestSettingsdocFilesThatAreNotOursAreToldApart(t *testing.T) {
	// Port of settings_document.rs::files_that_are_not_ours_are_told_apart
	current := prefs.DefaultPreferences()
	full := edition.Full()
	settingsdocTestRefused(t, "not json", []byte("not json"), current, full, NotSettingsDocument)
	settingsdocTestRefused(t, "another format", []byte(`{"format":"something.else","version":1}`), current, full, NotSettingsDocument)
	settingsdocTestRefused(t, "the macOS native format", []byte(`{"format":"app.msime.client.settings","version":1,"settings":{}}`), current, full, MacosNativeDocument)
	withBOM := append([]byte("\xEF\xBB\xBF"), settingsdocTestExport(t, current)...)
	imported, err := ImportDocument(withBOM, current, full)
	if err != nil {
		t.Fatalf("ImportDocument with a byte order mark: %v", err)
	}
	settingsdocTestSame(t, "with a byte order mark", imported, current)
	oversized := bytes.Repeat([]byte(" "), MaxDocumentBytes+1)
	settingsdocTestRefused(t, "oversized", oversized, current, full, NotSettingsDocument)
}

func TestSettingsdocANewerOrDamagedDocumentIsRefusedRatherThanPartlyApplied(t *testing.T) {
	// Port of settings_document.rs::a_newer_or_damaged_document_is_refused_rather_than_partly_applied
	current := prefs.DefaultPreferences()
	full := edition.Full()
	document := settingsdocTestParse(t, settingsdocTestExport(t, prefs.DefaultPreferences()))
	document["version"] = Version + 1
	settingsdocTestRefused(t, "a newer version", []byte(settingsdocTestText(t, document)), current, full, Unsupported)
	document["version"] = Version
	object := settingsdocTestPreferences(t, document)
	object["a_setting_from_the_future"] = true
	settingsdocTestRefused(t, "an unknown setting", []byte(settingsdocTestText(t, document)), current, full, Unsupported)
	delete(object, "a_setting_from_the_future")
	object["candidate_page_size"] = uint64(200)
	settingsdocTestRefused(t, "an invalid value", []byte(settingsdocTestText(t, document)), current, full, Unsupported)
	object["candidate_page_size"] = uint64(5)
	// Touch schemes and fuzzy rules a newer version enabled: importing only the known ones would silently drop them, so the whole file is refused.
	for _, newer := range []struct {
		section, member string
		value           []any
	}{
		{"touch_keyboard_schemes", "enabled", []any{"quanpin", "future_scheme"}},
		{"fuzzy_pinyin", "rules", []any{"z-zh", "future-rule"}},
	} {
		newerDocument := settingsdocTestParse(t, settingsdocTestText(t, document))
		section, ok := settingsdocTestPreferences(t, newerDocument)[newer.section].(map[string]any)
		if !ok {
			t.Fatalf("%s is not an object", newer.section)
		}
		if _, ok := section[newer.member]; !ok {
			t.Fatalf("%s.%s is missing", newer.section, newer.member)
		}
		section[newer.member] = newer.value
		settingsdocTestRefused(t, "/preferences/"+newer.section+"/"+newer.member, []byte(settingsdocTestText(t, newerDocument)), current, full, Unsupported)
	}
}

// An action a newer version added to the text edit panel order only places the buttons: import drops it and takes the rest as usual; repeated and missing actions are arranged into a complete order as well.
func TestSettingsdocATextEditOrderFromANewerVersionIsImportedWithoutItsUnknownAction(t *testing.T) {
	// Port of settings_document.rs::a_text_edit_order_from_a_newer_version_is_imported_without_its_unknown_action
	current := prefs.DefaultPreferences()
	exported := prefs.DefaultPreferences()
	exported.CandidatePageSize = 7
	document := settingsdocTestParse(t, settingsdocTestExport(t, exported))
	settingsdocTestPreferences(t, document)["touch_text_edit_button_order"] = []any{"delete", "select_word", "copy", "copy"}
	imported := settingsdocTestImport(t, settingsdocTestText(t, document), current, edition.Full())
	if imported.CandidatePageSize != 7 {
		t.Errorf("candidate_page_size %d, want 7", imported.CandidatePageSize)
	}
	want := prefs.TextEditButtonOrder{prefs.TextEditDelete, prefs.TextEditCopy, prefs.TextEditPaste, prefs.TextEditSelectAll, prefs.TextEditCut, prefs.TextEditSpace, prefs.TextEditNumberPad, prefs.TextEditSelectLine}
	if !slices.Equal(imported.TouchTextEditButtonOrder, want) {
		t.Errorf("touch_text_edit_button_order %v, want %v", imported.TouchTextEditButtonOrder, want)
	}
	if len(imported.TouchTextEditButtonOrder) != len(prefs.DefaultTextEditButtonOrder()) {
		t.Errorf("touch_text_edit_button_order has %d actions, want %d", len(imported.TouchTextEditButtonOrder), len(prefs.DefaultTextEditButtonOrder()))
	}
}

// Importing a file with fuzzy pinyin on, on a computer that never turned it on, still gives the file's rules after saving; the first-enable seed does not overwrite them with every rule.
func TestSettingsdocImportedFuzzyRulesSurviveTheFirstEnableSeed(t *testing.T) {
	// Port of settings_document.rs::imported_fuzzy_rules_survive_the_first_enable_seed
	zzh := prefs.FuzzyPinyinRulesOf(prefs.FuzzyZZh)
	exported := prefs.DefaultPreferences()
	exported.FuzzyPinyin.Enabled = true
	exported.FuzzyPinyin.Rules = zzh
	text := settingsdocTestExport(t, exported)

	store := settingsdocTestStore(t)
	current := settingsdocTestSave(t, store, 0, prefs.DefaultPreferences())
	if current.Preferences.FuzzyPinyin.Seeded {
		t.Fatal("a fresh store's fuzzy pinyin is seeded")
	}
	imported := settingsdocTestImport(t, text, current.Preferences, edition.Full())
	saved := settingsdocTestSave(t, store, current.Revision, imported)
	if !saved.Preferences.FuzzyPinyin.Enabled || !saved.Preferences.FuzzyPinyin.Seeded {
		t.Errorf("fuzzy_pinyin %+v, want enabled and seeded", saved.Preferences.FuzzyPinyin)
	}
	if saved.Preferences.FuzzyPinyin.Rules != zzh {
		t.Errorf("fuzzy_pinyin.rules %v, want %v", saved.Preferences.FuzzyPinyin.Rules.Rules(), zzh.Rules())
	}

	// A file from a computer that never seeded, with fuzzy pinyin off, does not mark this machine; its first enable later still seeds once by the usual rule.
	disabled := exported
	disabled.FuzzyPinyin.Enabled = false
	imported = settingsdocTestImport(t, settingsdocTestExport(t, disabled), prefs.DefaultPreferences(), edition.Full())
	if imported.FuzzyPinyin.Seeded {
		t.Error("fuzzy_pinyin.seeded set from a file that never seeded")
	}

	// Seeded on another computer, rules picked (all cleared included) and fuzzy pinyin turned off again: the exported file carries the seeded marker, and the first enable after import still gives the file's rules.
	for _, rules := range []prefs.FuzzyPinyinRuleSet{zzh, 0} {
		chosen := prefs.DefaultPreferences()
		chosen.FuzzyPinyin.Seeded = true
		chosen.FuzzyPinyin.Rules = rules
		text := settingsdocTestExport(t, chosen)

		store := settingsdocTestStore(t)
		current := settingsdocTestSave(t, store, 0, prefs.DefaultPreferences())
		imported := settingsdocTestImport(t, text, current.Preferences, edition.Full())
		if !imported.FuzzyPinyin.Seeded {
			t.Errorf("rules %v: fuzzy_pinyin.seeded not carried over", rules.Rules())
		}
		saved := settingsdocTestSave(t, store, current.Revision, imported)
		enabled := saved.Preferences
		enabled.FuzzyPinyin.Enabled = true
		enabled = settingsdocTestSave(t, store, saved.Revision, enabled).Preferences
		if enabled.FuzzyPinyin.Rules != chosen.FuzzyPinyin.Rules {
			t.Errorf("fuzzy_pinyin.rules %v after the first enable, want %v", enabled.FuzzyPinyin.Rules.Rules(), chosen.FuzzyPinyin.Rules.Rules())
		}
	}
}

func TestSettingsdocASchemeThisEditionDoesNotOfferKeepsTheLocalOne(t *testing.T) {
	// Port of settings_document.rs::a_scheme_this_edition_does_not_offer_keeps_the_local_one
	wubi := edition.ByID("wubi")
	if wubi == nil {
		t.Fatal("no wubi edition")
	}
	exported := prefs.DefaultPreferences()
	exported.Scheme = prefs.InputSchemeQuanpin
	quanpin := prefs.ChineseSchemeQuanpin
	exported.LastChineseScheme = &quanpin
	exported.CandidatePageSize = 7
	text := settingsdocTestExport(t, exported)
	current := prefs.PreferencesForEdition(wubi)
	imported := settingsdocTestImport(t, text, current, wubi)
	if imported.Scheme != current.Scheme {
		t.Errorf("scheme %v, want %v", imported.Scheme, current.Scheme)
	}
	settingsdocTestSame(t, "last_chinese_scheme", imported.LastChineseScheme, current.LastChineseScheme)
	settingsdocTestSame(t, "touch_keyboard_schemes", imported.TouchKeyboardSchemes, current.TouchKeyboardSchemes)
	if imported.CandidatePageSize != 7 {
		t.Errorf("candidate_page_size %d, want 7", imported.CandidatePageSize)
	}
}
