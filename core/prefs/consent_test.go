package prefs

import (
	"bytes"
	"fmt"
	"os"
	"sync"
	"testing"
)

// The reporting consent tests of crates/client-core/src/preferences/tests.rs (usage_reporting_defaults_on_and_survives_a_save through reporting_consent_concurrent_initializers_share_one_epoch).

func consentTestEnsure(t *testing.T, s *PreferencesStore) *UsageReportingConsent {
	t.Helper()
	consent, err := s.UsageReportingConsent()
	if err != nil {
		t.Fatal(err)
	}
	return consent
}

func consentTestSame(a, b *UsageReportingConsent) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

func TestConsentUsageReportingDefaultsOnAndSurvivesASave(t *testing.T) {
	// rust: preferences/tests.rs::usage_reporting_defaults_on_and_survives_a_save
	defaults := DefaultPreferences()
	if !defaults.UsageReporting {
		t.Fatal("usage reporting is off by default")
	}
	serialized := storeTestTree(t, defaults)
	if serialized["usage_reporting"] != true {
		t.Errorf("usage_reporting %v", serialized["usage_reporting"])
	}
	if _, present := serialized["telemetry_enabled"]; present {
		t.Error("telemetry_enabled is written")
	}
	// A missing key reads as on.
	delete(serialized, "usage_reporting")
	if !storeTestMustFromTree(t, serialized).UsageReporting {
		t.Error("a missing usage_reporting reads as off")
	}
	off := defaults
	off.UsageReporting = false
	if storeTestTree(t, off)["usage_reporting"] != false {
		t.Error("off is not written as false")
	}
	serialized["usage_reporting"] = "yes"
	if _, err := storeTestFromTree(serialized); err == nil {
		t.Error("a string usage_reporting reads")
	}

	store := NewPreferencesStore(t.TempDir())
	if err := off.Validate(); err != nil {
		t.Fatal(err)
	}
	saved := storeTestSave(t, store, 0, off)
	if saved.Preferences.UsageReporting || storeTestLoad(t, store).Preferences.UsageReporting {
		t.Error("off did not survive the save")
	}
}

func TestConsentIsInitializedOnceAndSurvivesANewStore(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_is_initialized_once_and_survives_a_new_store
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	legacy := storeTestLoad(t, store)
	if !legacy.Preferences.UsageReporting || legacy.Preferences.UsageReportingConsent != nil {
		t.Fatalf("missing document: reporting %v consent %v", legacy.Preferences.UsageReporting, legacy.Preferences.UsageReportingConsent)
	}
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Fatal("Load wrote a document")
	}

	consent := consentTestEnsure(t, store)
	saved := storeTestLoad(t, store)
	if consent == nil || saved.Revision != 1 || !consentTestSame(saved.Preferences.UsageReportingConsent, consent) || consent.SinceUnixMS == 0 {
		t.Fatalf("initialized %+v, saved revision %d consent %+v", consent, saved.Revision, saved.Preferences.UsageReportingConsent)
	}
	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	reopened := NewPreferencesStore(dir)
	if again := consentTestEnsure(t, reopened); !consentTestSame(again, consent) {
		t.Errorf("reopened consent %+v", again)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, reopened), saved, "reopened")
	if after, err := os.Stat(store.Path()); err != nil || !after.ModTime().Equal(info.ModTime()) {
		t.Errorf("the document was written again: %v", err)
	}
}

func TestConsentSurvivesUnrelatedAndOldClientSaves(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_survives_unrelated_and_old_client_saves
	store := NewPreferencesStore(t.TempDir())
	consent := consentTestEnsure(t, store)
	current := storeTestLoad(t, store)
	edited := current.Preferences
	edited.CandidatePageSize = 9
	edited.UsageReportingConsent = nil
	saved := storeTestSave(t, store, current.Revision, edited)
	if !consentTestSame(saved.Preferences.UsageReportingConsent, consent) {
		t.Errorf("unrelated save: consent %+v", saved.Preferences.UsageReportingConsent)
	}
	oldClient := saved.Preferences
	oldClient.UsageReportingConsent = nil
	storeTestSameSnapshot(t, storeTestSave(t, store, saved.Revision, oldClient), saved, "old client save")
}

func TestConsentSurvivesAndroidLayoutMigrationWithoutInitializingHistory(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_survives_android_layout_migration_without_initializing_history
	for _, c := range []struct{ enabled, initialize bool }{{false, false}, {true, false}, {true, true}} {
		context := fmt.Sprintf("%+v", c)
		dir := t.TempDir()
		store := NewPreferencesStore(dir)
		preferences := DefaultPreferences()
		preferences.UsageReporting = c.enabled
		storeTestSave(t, store, 0, preferences)
		if c.initialize {
			consentTestEnsure(t, store)
		}
		before := storeTestLoad(t, store)
		migrated, err := store.MigrateAndroidKeyLayout(before.Revision, true, true, nil, nil, TouchNineKeySwipeOff)
		if err != nil {
			t.Fatal(err)
		}
		if migrated.Preferences.TouchTwentySixKeyStyle != TouchTwentySixKeyLongSpace || !migrated.Preferences.TouchNumberRow || migrated.Preferences.UsageReporting != c.enabled {
			t.Errorf("%s: style %v number row %v reporting %v", context, migrated.Preferences.TouchTwentySixKeyStyle, migrated.Preferences.TouchNumberRow, migrated.Preferences.UsageReporting)
		}
		if !consentTestSame(migrated.Preferences.UsageReportingConsent, before.Preferences.UsageReportingConsent) {
			t.Errorf("%s: consent %+v, before %+v", context, migrated.Preferences.UsageReportingConsent, before.Preferences.UsageReportingConsent)
		}
		storeTestSameSnapshot(t, storeTestLoad(t, NewPreferencesStore(dir)), migrated, context)
	}
}

func TestConsentRotatesAcrossAnUnobservedDisableEnable(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_rotates_across_an_unobserved_disable_enable
	store := NewPreferencesStore(t.TempDir())
	first := consentTestEnsure(t, store)
	current := storeTestLoad(t, store)
	edited := current.Preferences
	edited.UsageReporting = false
	disabled := storeTestSave(t, store, current.Revision, edited)
	if disabled.Preferences.UsageReportingConsent != nil || consentTestEnsure(t, store) != nil {
		t.Fatal("off kept a consent")
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), disabled, "disabled")

	// Another process that did not see the switch go off submits the old epoch on purpose; the store must not revive it.
	edited.UsageReporting = true
	edited.UsageReportingConsent = first
	enabled := storeTestSave(t, store, disabled.Revision, edited)
	second := enabled.Preferences.UsageReportingConsent
	if second == nil || second.Epoch == first.Epoch {
		t.Fatalf("second consent %+v", second)
	}
	if got := consentTestEnsure(t, store); !consentTestSame(got, second) {
		t.Errorf("ensure %+v", got)
	}
	_, err := store.Save(current.Revision, enabled.Preferences)
	storeTestKind(t, err, PreferencesConflict, "stale save")
	if got := consentTestEnsure(t, store); !consentTestSame(got, second) {
		t.Errorf("ensure after the conflict %+v", got)
	}
}

func TestConsentPollingReusesUnchangedBytesAndSeesWithdrawal(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_polling_reuses_unchanged_bytes_and_sees_withdrawal
	store := NewPreferencesStore(t.TempDir())
	// Starting the history rewrites the file, so the result keeps no bytes and the next call decodes again.
	initialized, err := store.UsageReportingConsentReusing(nil)
	if err != nil {
		t.Fatal(err)
	}
	consent := initialized.Consent
	if consent == nil || initialized.present {
		t.Fatalf("initialized %+v", initialized)
	}
	settled, err := store.UsageReportingConsentReusing(initialized)
	if err != nil {
		t.Fatal(err)
	}
	if !consentTestSame(settled.Consent, consent) || !settled.present {
		t.Fatalf("settled %+v", settled)
	}
	revision := storeTestLoad(t, store).Revision
	reused, err := store.UsageReportingConsentReusing(settled)
	if err != nil {
		t.Fatal(err)
	}
	if reused != settled || !consentTestSame(reused.Consent, consent) || !bytes.Equal(reused.bytes, settled.bytes) {
		t.Errorf("reused %+v", reused)
	}
	if storeTestLoad(t, store).Revision != revision {
		t.Error("polling wrote the document")
	}

	current := storeTestLoad(t, store)
	edited := current.Preferences
	edited.UsageReporting = false
	storeTestSave(t, store, current.Revision, edited)
	withdrawn, err := store.UsageReportingConsentReusing(reused)
	if err != nil || withdrawn.Consent != nil {
		t.Errorf("withdrawn %+v %v", withdrawn, err)
	}
	if consentTestEnsure(t, store) != nil {
		t.Error("a consent after the withdrawal")
	}
}

func TestConsentCannotBeSuppliedByAClient(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_cannot_be_supplied_by_a_client
	store := NewPreferencesStore(t.TempDir())
	epoch, err := ParseUsageReportingEpoch("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatal(err)
	}
	forged := UsageReportingConsent{Epoch: epoch, SinceUnixMS: 1}
	preferences := DefaultPreferences()
	preferences.UsageReportingConsent = &forged
	saved := storeTestSave(t, store, 0, preferences)
	if saved.Preferences.UsageReportingConsent != nil {
		t.Errorf("saved consent %+v", saved.Preferences.UsageReportingConsent)
	}
	actual := consentTestEnsure(t, store)
	if actual == nil || actual.Epoch == forged.Epoch || actual.SinceUnixMS == forged.SinceUnixMS {
		t.Errorf("actual consent %+v", actual)
	}
	current := storeTestLoad(t, store)
	edited := current.Preferences
	edited.UsageReportingConsent = &forged
	storeTestSameSnapshot(t, storeTestSave(t, store, current.Revision, edited), current, "forged save")
}

func TestConsentRejectsDamagedMetadataWithoutLosingSettings(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_rejects_damaged_metadata_without_losing_settings
	const epoch = "11111111-1111-4111-8111-111111111111"
	invalid := []any{
		nil,
		true,
		"synthetic",
		map[string]any{},
		map[string]any{"epoch": "not-a-uuid", "since_unix_ms": uint64(1)},
		map[string]any{"epoch": "00000000-0000-0000-0000-000000000000", "since_unix_ms": uint64(1)},
		map[string]any{"epoch": epoch, "since_unix_ms": uint64(0)},
		map[string]any{"epoch": epoch, "since_unix_ms": int64(-1)},
		map[string]any{"epoch": epoch, "since_unix_ms": "1"},
		map[string]any{"epoch": epoch, "since_unix_ms": ^uint64(0)},
		map[string]any{"epoch": epoch, "since_unix_ms": uint64(1), "future": true},
	}
	for _, enabled := range []bool{false, true} {
		for _, metadata := range invalid {
			context := fmt.Sprintf("enabled %v metadata %v", enabled, metadata)
			store := NewPreferencesStore(t.TempDir())
			document := storeTestTree(t, DefaultPreferencesSnapshot())
			document["revision"] = uint64(10)
			preferences := document["preferences"].(map[string]any)
			preferences["candidate_page_size"] = uint64(9)
			preferences["usage_reporting"] = enabled
			preferences["usage_reporting_consent"] = metadata
			storeTestWrite(t, store.Path(), storeTestCompact(t, document))
			loaded := storeTestLoad(t, store)
			if loaded.Preferences.CandidatePageSize != 9 || loaded.Preferences.UsageReporting != enabled || loaded.Preferences.UsageReportingConsent != nil {
				t.Errorf("%s: loaded page size %d reporting %v consent %+v", context, loaded.Preferences.CandidatePageSize, loaded.Preferences.UsageReporting, loaded.Preferences.UsageReportingConsent)
			}
			if got := consentTestEnsure(t, store); (got != nil) != enabled {
				t.Errorf("%s: ensured %+v", context, got)
			}
			saved := storeTestLoad(t, store)
			want := uint64(10)
			if enabled {
				want = 11
			}
			if saved.Revision != want || saved.Preferences.CandidatePageSize != 9 {
				t.Errorf("%s: revision %d page size %d", context, saved.Revision, saved.Preferences.CandidatePageSize)
			}
		}
	}
}

func TestConsentDoesNotReplaceUnreadablePreferences(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_does_not_replace_unreadable_preferences
	store := NewPreferencesStore(t.TempDir())
	damaged := []byte("{synthetic-truncated")
	storeTestWrite(t, store.Path(), damaged)
	if _, err := store.UsageReportingConsent(); err == nil {
		t.Error("a consent from an unreadable document")
	}
	if !bytes.Equal(storeTestRead(t, store.Path()), damaged) {
		t.Error("the unreadable document changed")
	}
}

func TestConsentRecoveryStartsANewHistory(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_recovery_starts_a_new_history
	store := NewPreferencesStore(t.TempDir())
	first := consentTestEnsure(t, store)
	document := storeTestTree(t, storeTestLoad(t, store))
	preferences := document["preferences"].(map[string]any)
	preferences["candidate_page_size"] = "synthetic-damaged"
	preferences["synthetic_future_setting"] = map[string]any{"enabled": true}
	storeTestWrite(t, store.Path(), storeTestCompact(t, document))
	// The input path may salvage what it can read, but the consent read still refuses a damaged document.
	if loaded := runtimeTestLoad(t, store); loaded.LoadError == nil {
		t.Error("the runtime read reported no error")
	}
	if _, err := store.UsageReportingConsent(); err == nil {
		t.Error("a consent from a damaged document")
	}
	outcome, err := store.Recover()
	recovered := recoverTestExpect(t, outcome, err)
	if !recovered.Snapshot.Preferences.UsageReporting || recovered.Snapshot.Preferences.UsageReportingConsent != nil {
		t.Errorf("recovered reporting %v consent %+v", recovered.Snapshot.Preferences.UsageReporting, recovered.Snapshot.Preferences.UsageReportingConsent)
	}
	second := consentTestEnsure(t, store)
	if second == nil || second.Epoch == first.Epoch {
		t.Errorf("second consent %+v", second)
	}
	persisted := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(persisted, "preferences", "synthetic_future_setting"), map[string]any{"enabled": true}, "synthetic_future_setting")
}

func TestConsentRestoreDefaultsFollowsTheActualSwitchTransition(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_restore_defaults_follows_the_actual_switch_transition
	store := NewPreferencesStore(t.TempDir())
	first := consentTestEnsure(t, store)
	current := storeTestLoad(t, store)
	restored, err := store.RestoreDefaults(current.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if !consentTestSame(restored.Preferences.UsageReportingConsent, first) {
		t.Errorf("restored consent %+v", restored.Preferences.UsageReportingConsent)
	}
	disabled := restored.Preferences
	disabled.UsageReporting = false
	saved := storeTestSave(t, store, restored.Revision, disabled)
	reopened, err := store.RestoreDefaults(saved.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.Preferences.UsageReporting || reopened.Preferences.UsageReportingConsent == nil || consentTestSame(reopened.Preferences.UsageReportingConsent, first) {
		t.Errorf("reopened reporting %v consent %+v", reopened.Preferences.UsageReporting, reopened.Preferences.UsageReportingConsent)
	}
}

func TestConsentInitializationKeepsUnknownPreferences(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_initialization_keeps_unknown_preferences
	store := NewPreferencesStore(t.TempDir())
	document := storeTestTree(t, DefaultPreferencesSnapshot())
	document["revision"] = uint64(3)
	document["preferences"].(map[string]any)["synthetic_future_setting"] = map[string]any{"enabled": true}
	storeTestWrite(t, store.Path(), storeTestCompact(t, document))
	if consentTestEnsure(t, store) == nil {
		t.Fatal("no consent")
	}
	saved := storeTestParse(t, storeTestRead(t, store.Path()))
	storeTestSameTree(t, storeTestMember(saved, "revision"), uint64(4), "revision")
	storeTestSameTree(t, storeTestMember(saved, "preferences", "synthetic_future_setting"), map[string]any{"enabled": true}, "synthetic_future_setting")
}

func TestConsentConcurrentInitializersShareOneEpoch(t *testing.T) {
	// rust: preferences/tests.rs::reporting_consent_concurrent_initializers_share_one_epoch
	dir := t.TempDir()
	const workers = 8
	results := make([]*UsageReportingConsent, workers)
	errs := make([]error, workers)
	var start, done sync.WaitGroup
	start.Add(workers)
	for index := range workers {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Done()
			start.Wait()
			results[index], errs[index] = NewPreferencesStore(dir).UsageReportingConsent()
		}()
	}
	done.Wait()
	for index := range workers {
		if errs[index] != nil {
			t.Fatal(errs[index])
		}
		if results[index] == nil || !consentTestSame(results[index], results[0]) {
			t.Errorf("worker %d: %+v, worker 0: %+v", index, results[index], results[0])
		}
	}
	if revision := storeTestLoad(t, NewPreferencesStore(dir)).Revision; revision != 1 {
		t.Errorf("revision %d", revision)
	}
}

func TestConsentWithConsentRunsUnderTheLockWithoutInitializing(t *testing.T) {
	// with_usage_reporting_consent (preferences.rs:4666-4676): the switch and the stored consent, no history started, a read failure returned.
	store := NewPreferencesStore(t.TempDir())
	called := false
	if err := store.WithUsageReportingConsent(func(enabled bool, consent *UsageReportingConsent) {
		called = true
		if !enabled || consent != nil {
			t.Errorf("enabled %v consent %+v", enabled, consent)
		}
	}); err != nil || !called {
		t.Fatalf("%v called %v", err, called)
	}
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Error("the history was started")
	}
	storeTestWrite(t, store.Path(), []byte("{synthetic-truncated"))
	if err := store.WithUsageReportingConsent(func(bool, *UsageReportingConsent) { t.Error("ran on an unreadable document") }); err == nil {
		t.Error("no error for an unreadable document")
	}
}
