package prefs

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The repair and restore tests of crates/client-core/src/preferences/tests.rs: recover, recover_malformed and restore_defaults. The backup naming and the symbolic link refusal of write_backup are tested at the file layer (internal/docfile).

// recoverTestBackups is corrupt_backups (tests.rs:8363-8376): the backups in directory, sorted.
func recoverTestBackups(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var backups []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "preferences.json.corrupt-") {
			backups = append(backups, filepath.Join(directory, entry.Name()))
		}
	}
	slices.Sort(backups)
	return backups
}

// recoverTestExpect is expect_recovered (tests.rs:8378-8387).
func recoverTestExpect(t *testing.T, outcome RecoveryOutcome, err error) RecoveryOutcome {
	t.Helper()
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if !outcome.Recovered {
		t.Fatal("expected a recovery")
	}
	return outcome
}

// recoverTestDamage writes preferences into the document of a saved snapshot with the given members replaced, as the Rust tests edit serde_json::to_value(&saved).
func recoverTestDamage(t *testing.T, s *PreferencesStore, saved PreferencesSnapshot, edit func(document map[string]any)) map[string]any {
	t.Helper()
	document := storeTestTree(t, saved)
	edit(document)
	storeTestWrite(t, s.Path(), storeTestCompact(t, document))
	return document
}

func TestRecoverBacksUpTruncatedJSONAndWritesDefaults(t *testing.T) {
	// rust: preferences/tests.rs::recover_backs_up_truncated_json_and_writes_defaults
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	damaged := []byte(`{"format_version":1,"revision":4,"preferences":{"scheme":`)
	storeTestWrite(t, store.Path(), damaged)
	_, err := store.Load()
	storeTestKind(t, err, PreferencesJSON, "damaged load")

	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if recovered.Salvaged {
		t.Error("nothing could be salvaged from truncated JSON")
	}
	if got := storeTestRead(t, recovered.BackupPath); !bytes.Equal(got, damaged) {
		t.Errorf("backup %q", got)
	}
	if filepath.Dir(recovered.BackupPath) != dir {
		t.Errorf("backup %s is not beside the document", recovered.BackupPath)
	}
	stamp, ok := strings.CutPrefix(filepath.Base(recovered.BackupPath), "preferences.json.corrupt-")
	if !ok || len(stamp) != 15 || stamp[8] != '-' {
		t.Fatalf("backup name %s", recovered.BackupPath)
	}
	for index, digit := range []byte(stamp) {
		if index != 8 && (digit < '0' || digit > '9') {
			t.Errorf("backup stamp %s", stamp)
		}
	}
	storeTestSamePreferences(t, recovered.Snapshot.Preferences, DefaultPreferences(), "recovered")
	// The revision could not be read, so it restarts above anything a host counted to.
	if recovered.Snapshot.Revision <= 1_000_000_000 {
		t.Errorf("revision %d", recovered.Snapshot.Revision)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), recovered.Snapshot, "reload")
	// The repaired document saves like any other.
	storeTestSave(t, store, recovered.Snapshot.Revision, DefaultPreferences())
}

func TestRecoverTreatsAnEmptyDocumentAsDamaged(t *testing.T) {
	// rust: preferences/tests.rs::recover_treats_an_empty_document_as_damaged
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	storeTestWrite(t, store.Path(), nil)
	outcome, err := store.RecoverMalformed()
	recovered := recoverTestExpect(t, outcome, err)
	if recovered.Salvaged {
		t.Error("an empty document salvaged something")
	}
	if got := storeTestRead(t, recovered.BackupPath); len(got) != 0 {
		t.Errorf("backup %q", got)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), recovered.Snapshot, "reload")
}

func TestRecoverDropsOnlyTheUnknownAndIllTypedFields(t *testing.T) {
	// rust: preferences/tests.rs::recover_drops_only_the_unknown_and_ill_typed_fields
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	preferences := DefaultPreferences()
	preferences.Scheme = InputSchemeWubi
	preferences.CandidatePageSize = 7
	preferences.CandidateFontSize = 22
	preferences.ClipboardHistory = true
	preferences.AiAssistant.Token = "synthetic-ai-token"
	saved := storeTestSave(t, store, 0, preferences)
	recoverTestDamage(t, store, saved, func(document map[string]any) {
		object := document["preferences"].(map[string]any)
		object["from_a_newer_build"] = true
		object["learning"] = "yes"
	})
	if _, err := store.Load(); err == nil {
		t.Fatal("the damaged document loaded")
	}

	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if !recovered.Salvaged {
		t.Error("nothing salvaged")
	}
	if recovered.Snapshot.Revision != saved.Revision+1 {
		t.Errorf("revision %d, want %d", recovered.Snapshot.Revision, saved.Revision+1)
	}
	expected := saved.Preferences
	expected.Learning = DefaultPreferences().Learning
	storeTestSamePreferences(t, recovered.Snapshot.Preferences, expected, "recovered")
	storeTestSameSnapshot(t, storeTestLoad(t, store), recovered.Snapshot, "reload")
}

func TestRecoverKeepsACredentialBesideABadSibling(t *testing.T) {
	// rust: preferences/tests.rs::recover_keeps_a_credential_beside_a_bad_sibling
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	preferences := DefaultPreferences()
	preferences.CustomTranslation.Endpoint = "https://translate.example/api"
	preferences.CustomTranslation.APIKey = "synthetic-translation-key"
	preferences.TencentTmt.SecretID = "SyntheticId"
	saved := storeTestSave(t, store, 0, preferences)
	recoverTestDamage(t, store, saved, func(document map[string]any) {
		object := document["preferences"].(map[string]any)
		object["custom_translation"].(map[string]any)["enabled"] = "sometimes"
		object["tencent_tmt"].(map[string]any)["region"] = "not a region!"
	})

	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if !recovered.Salvaged {
		t.Error("nothing salvaged")
	}
	translation := recovered.Snapshot.Preferences.CustomTranslation
	if translation.APIKey != "synthetic-translation-key" || translation.Endpoint != "https://translate.example/api" {
		t.Errorf("custom translation %+v", translation)
	}
	if translation.Enabled != DefaultPreferences().CustomTranslation.Enabled {
		t.Errorf("custom translation enabled %v", translation.Enabled)
	}
	tencent := recovered.Snapshot.Preferences.TencentTmt
	if tencent.SecretID != "SyntheticId" || tencent.Region != DefaultPreferences().TencentTmt.Region {
		t.Errorf("tencent %+v", tencent)
	}
}

func TestRecoverHandlesAFutureFormatButMalformedScopeLeavesIt(t *testing.T) {
	// rust: preferences/tests.rs::recover_handles_a_future_format_but_malformed_scope_leaves_it
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	preferences := DefaultPreferences()
	preferences.CandidatePageSize = 6
	saved := storeTestSave(t, store, 0, preferences)
	document := recoverTestDamage(t, store, saved, func(document map[string]any) {
		document["format_version"] = uint64(2)
	})
	written := storeTestCompact(t, document)

	// The automatic path refuses a well-formed document from a newer build.
	_, err := store.RecoverMalformed()
	storeTestKind(t, err, PreferencesUnsupportedFormat, "recover malformed")
	if got := storeTestRead(t, store.Path()); !bytes.Equal(got, written) {
		t.Error("the newer document was changed")
	}
	if backups := recoverTestBackups(t, dir); len(backups) != 0 {
		t.Errorf("backups %v", backups)
	}

	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if !recovered.Salvaged {
		t.Error("nothing salvaged")
	}
	if got := storeTestRead(t, recovered.BackupPath); !bytes.Equal(got, written) {
		t.Error("the backup is not the newer document")
	}
	if recovered.Snapshot.FormatVersion != 1 || recovered.Snapshot.Revision != saved.Revision+1 || recovered.Snapshot.Preferences.CandidatePageSize != 6 {
		t.Errorf("recovered %d/%d page size %d", recovered.Snapshot.FormatVersion, recovered.Snapshot.Revision, recovered.Snapshot.Preferences.CandidatePageSize)
	}
}

func TestRecoverIsNotNeededForValidMissingOrRepairedDocuments(t *testing.T) {
	// rust: preferences/tests.rs::recover_is_not_needed_for_valid_missing_or_repaired_documents
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	outcome, err := store.Recover()
	if err != nil || outcome.Recovered {
		t.Fatalf("missing document: %+v %v", outcome, err)
	}
	storeTestSameSnapshot(t, outcome.Snapshot, DefaultPreferencesSnapshot(), "missing document")
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Error("recovering a missing document wrote one")
	}

	saved := storeTestSave(t, store, 0, DefaultPreferences())
	before := storeTestRead(t, store.Path())
	outcome, err = store.Recover()
	if err != nil || outcome.Recovered {
		t.Fatalf("valid document: %+v %v", outcome, err)
	}
	storeTestSameSnapshot(t, outcome.Snapshot, saved, "valid document")
	if !bytes.Equal(storeTestRead(t, store.Path()), before) {
		t.Error("recovering a valid document rewrote it")
	}
	if backups := recoverTestBackups(t, dir); len(backups) != 0 {
		t.Errorf("backups %v", backups)
	}

	storeTestWrite(t, store.Path(), []byte("{"))
	outcome, err = store.Recover()
	repaired := recoverTestExpect(t, outcome, err)
	outcome, err = store.Recover()
	if err != nil || outcome.Recovered {
		t.Fatalf("repaired document: %+v %v", outcome, err)
	}
	storeTestSameSnapshot(t, outcome.Snapshot, repaired.Snapshot, "repaired document")
	if backups := recoverTestBackups(t, dir); len(backups) != 1 {
		t.Errorf("backups %v", backups)
	}
}

func TestRecoverSuffixesABackupNameThatIsTaken(t *testing.T) {
	// rust: preferences/tests.rs::recover_suffixes_a_backup_name_that_is_taken
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	stamp := time.Unix(1_700_000_000, 0)
	var names []string
	for _, contents := range []string{"first", "second", "third"} {
		path, err := store.file.WriteBackup([]byte(contents), stamp)
		if err != nil {
			t.Fatal(err)
		}
		if got := storeTestRead(t, path); string(got) != contents {
			t.Errorf("backup %q, want %q", got, contents)
		}
		names = append(names, filepath.Base(path))
	}
	if names[1] != names[0]+"-1" || names[2] != names[0]+"-2" {
		t.Errorf("backup names %q", names)
	}
	// 完整恢复保留既有备份，并备份本次损坏内容。
	storeTestWrite(t, store.Path(), []byte("damaged"))
	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if got := storeTestRead(t, recovered.BackupPath); string(got) != "damaged" {
		t.Errorf("backup %q", got)
	}
	if backups := recoverTestBackups(t, dir); len(backups) != 4 {
		t.Errorf("backups %v", backups)
	}
}

func TestRecoverLeavesTheOriginalWhenTheBackupCannotBeWritten(t *testing.T) {
	// rust: preferences/tests.rs::recover_leaves_the_original_when_the_backup_cannot_be_written
	if runtime.GOOS == "windows" {
		// #[cfg(unix)] in Rust: directory permission bits do not stop writes on Windows.
		return
	}
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	damaged := []byte(`{"format_version":`)
	storeTestWrite(t, store.Path(), damaged)
	// Create the lock file while the directory is still writable.
	if _, err := store.Load(); err == nil {
		t.Fatal("the damaged document loaded")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if probe, err := os.OpenFile(filepath.Join(dir, "probe"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err == nil {
		// Running with privileges that ignore directory permissions; nothing to observe.
		probe.Close()
		return
	}
	_, err := store.Recover()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	storeTestKind(t, err, PreferencesIo, "recover in a read-only directory")
	if got := storeTestRead(t, store.Path()); !bytes.Equal(got, damaged) {
		t.Errorf("document %q", got)
	}
	if backups := recoverTestBackups(t, dir); len(backups) != 0 {
		t.Errorf("backups %v", backups)
	}
}

func TestRecoverKeepsWhatANewerVersionWrote(t *testing.T) {
	// rust: preferences/tests.rs::recover_keeps_what_a_newer_version_wrote
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	document := storeTestTree(t, DefaultPreferences())
	document["future_setting"] = map[string]any{"level": uint64(3)}
	document["korean"].(map[string]any)["future_option"] = true
	document["touch_keyboard_schemes"] = map[string]any{"enabled": []any{"nine_key", "future_scheme"}, "selected": "nine_key"}
	document["candidate_layout"] = "future_value"
	unknownTestWriteDocument(t, store, document)
	if _, err := store.Load(); err == nil {
		t.Fatal("the damaged document loaded")
	}
	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if recovered.Snapshot.Revision != 6 {
		t.Errorf("revision %d", recovered.Snapshot.Revision)
	}
	written := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(written, "preferences", "future_setting"), map[string]any{"level": uint64(3)}, "future_setting")
	storeTestSameTree(t, storeTestMember(written, "preferences", "korean", "future_option"), true, "korean.future_option")
	storeTestSameTree(t, storeTestMember(written, "preferences", "touch_keyboard_schemes", "enabled"), []any{"nine_key", "future_scheme"}, "touch_keyboard_schemes.enabled")
	storeTestSameTree(t, storeTestMember(written, "preferences", "candidate_layout"), storeTestMember(storeTestTree(t, DefaultPreferences()), "candidate_layout"), "candidate_layout")
	storeTestSameSnapshot(t, storeTestLoad(t, store), recovered.Snapshot, "reload")
}

func TestRecoverSmartPunctuationMigratesOnlyALegacyDocument(t *testing.T) {
	// rust: preferences/tests.rs::smart_punctuation_recovery_migrates_only_a_legacy_document
	flipped := preferencesSmartPunctuationWasOffByDefault()
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	legacy := migrateTestSmartPunctuationLegacyDocument(t)
	legacy["preferences"].(map[string]any)["learning"] = "yes"
	storeTestWrite(t, store.Path(), storeTestCompact(t, legacy))
	if _, err := store.Load(); err == nil {
		t.Fatal("the damaged document loaded")
	}
	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	got := recovered.Snapshot.Preferences
	if !recovered.Salvaged || got.SmartPunctuation != flipped || got.SmartPunctuationDirectLetter != flipped || !got.SmartPunctuationMigrated {
		t.Errorf("salvaged %v smart punctuation %v direct letter %v migrated %v", recovered.Salvaged, got.SmartPunctuation, got.SmartPunctuationDirectLetter, got.SmartPunctuationMigrated)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), recovered.Snapshot, "reload")

	current := storeTestTree(t, DefaultPreferencesSnapshot())
	current["preferences"].(map[string]any)["smart_punctuation"] = false
	current["preferences"].(map[string]any)["learning"] = "yes"
	storeTestWrite(t, store.Path(), storeTestCompact(t, current))
	outcome, err = store.Recover()
	if recovered := recoverTestExpect(t, outcome, err); recovered.Snapshot.Preferences.SmartPunctuation {
		t.Error("a current document's off was migrated")
	}
}

func TestRecoverTranslationAIMigratesALegacyDocument(t *testing.T) {
	// rust: preferences/tests.rs::translation_ai_recovery_migrates_a_legacy_document
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	legacy := migrateTestImplicitAITranslationLegacyDocument(t)
	legacy["preferences"].(map[string]any)["learning"] = "yes"
	storeTestWrite(t, store.Path(), storeTestCompact(t, legacy))
	if _, err := store.Load(); err == nil {
		t.Fatal("the damaged document loaded")
	}
	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	got := recovered.Snapshot.Preferences
	if !recovered.Salvaged || got.TranslationAI != preferencesTranslationAIWasImplicit() || !got.TranslationAIMigrated {
		t.Errorf("salvaged %v translation_ai %v migrated %v", recovered.Salvaged, got.TranslationAI, got.TranslationAIMigrated)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), recovered.Snapshot, "reload")
}

func TestRecoverKeyboardRerankerMigratesALegacyDocument(t *testing.T) {
	// rust: preferences/tests.rs::keyboard_reranker_recovery_migrates_a_legacy_document
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	legacy := migrateTestKeyboardRerankerLegacyDocument(t)
	legacy["preferences"].(map[string]any)["learning"] = "yes"
	storeTestWrite(t, store.Path(), storeTestCompact(t, legacy))
	if _, err := store.Load(); err == nil {
		t.Fatal("the damaged document loaded")
	}
	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	got := recovered.Snapshot.Preferences
	if !recovered.Salvaged || !got.SentenceAssociation.NeuralKeyboard || !got.KeyboardRerankerMigrated {
		t.Errorf("salvaged %v neural keyboard %v migrated %v", recovered.Salvaged, got.SentenceAssociation.NeuralKeyboard, got.KeyboardRerankerMigrated)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), recovered.Snapshot, "reload")
}

func TestRecoverWubiEditionRestoresAndRecoversToItsOwnDefaults(t *testing.T) {
	// rust: preferences/tests.rs::wubi_edition_restores_and_recovers_to_its_own_defaults
	// 此处验证存储层。
	wubi := preferencesTestEdition(t, "wubi")
	dir := t.TempDir()
	store := NewPreferencesStoreForEdition(dir, wubi)
	storeTestWrite(t, store.Path(), []byte(`{"format_version":1,"revision":4,"preferences":{"scheme":`))
	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if recovered.Salvaged {
		t.Error("truncated JSON salvaged something")
	}
	storeTestSamePreferences(t, recovered.Snapshot.Preferences, PreferencesForEdition(wubi), "truncated")

	// What can be kept is kept; the rest takes the wubi edition's defaults.
	storeTestWrite(t, store.Path(), []byte(`{"format_version":1,"revision":9,"preferences":{"candidate_page_size":6,"unknown_field":1}}`))
	outcome, err = store.Recover()
	recovered = recoverTestExpect(t, outcome, err)
	got := recovered.Snapshot.Preferences
	if !recovered.Salvaged || got.CandidatePageSize != 6 || got.Scheme != InputSchemeWubi || !got.WubiMixedPinyin {
		t.Errorf("salvaged %v page size %d scheme %v mixed %v", recovered.Salvaged, got.CandidatePageSize, got.Scheme, got.WubiMixedPinyin)
	}
}

func TestRecoverRestoringDefaultsInTheStoreIsOneCompareAndSwap(t *testing.T) {
	// rust: preferences/tests.rs::restoring_defaults_in_the_store_is_one_compare_and_swap
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	edited := DefaultPreferences()
	edited.CandidatePageSize = 7
	edited.VoiceInput.ASRToken = "fixture-asr-token"
	edited.FuzzyPinyin.Seeded = true
	saved := storeTestSave(t, store, 0, edited)
	_, err := store.RestoreDefaults(saved.Revision + 1)
	storeTestKind(t, err, PreferencesConflict, "stale restore")
	storeTestSameSnapshot(t, storeTestLoad(t, store), saved, "after the stale restore")
	restored, err := store.RestoreDefaults(saved.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Revision != saved.Revision+1 || restored.Preferences.CandidatePageSize != 6 || restored.Preferences.VoiceInput.ASRToken != "fixture-asr-token" || !restored.Preferences.FuzzyPinyin.Seeded {
		t.Errorf("restored %d page size %d token %q seeded %v", restored.Revision, restored.Preferences.CandidatePageSize, restored.Preferences.VoiceInput.ASRToken, restored.Preferences.FuzzyPinyin.Seeded)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), restored, "reload")
}
