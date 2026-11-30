package authority

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/storage"
	"msime/core/prefs"
)

// authorityTestSource gives a core/prefs store the two consent entry points of Source until P2-37 adds them to PreferencesStore itself; then the tests pass the store directly. UsageReportingConsent starts the history the way the store does when the switch turns on (saveLocked, core/prefs/store.go:302-325): a save with the switch off and one with it on, instead of usage_reporting_consent's single save with initialize_reporting (preferences.rs:4623-4661). Only the revision differs, which the authority never reads. Neither entry point holds the exclusive preferences lock across the read and the operation, which no test here observes.
type authorityTestSource struct {
	store *prefs.PreferencesStore
}

func authorityNewTestSource(directory string) authorityTestSource {
	return authorityTestSource{store: prefs.NewPreferencesStore(directory)}
}

func (s authorityTestSource) Directory() string { return s.store.Directory() }

func (s authorityTestSource) UsageReportingConsent() (*prefs.UsageReportingConsent, error) {
	current, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	if !current.Preferences.UsageReporting {
		return nil, nil
	}
	if current.Preferences.UsageReportingConsent != nil {
		return current.Preferences.UsageReportingConsent, nil
	}
	off := current.Preferences
	off.UsageReporting = false
	saved, err := s.store.Save(current.Revision, off)
	if err != nil {
		return nil, err
	}
	saved, err = s.store.Save(saved.Revision, current.Preferences)
	if err != nil {
		return nil, err
	}
	return saved.Preferences.UsageReportingConsent, nil
}

func (s authorityTestSource) WithUsageReportingConsent(operation func(bool, *prefs.UsageReportingConsent)) error {
	current, err := s.store.Load()
	if err != nil {
		return err
	}
	operation(current.Preferences.UsageReporting, current.Preferences.UsageReportingConsent)
	return nil
}

// authorityEnabledOf is enabled (reporting_authority.rs:252-257), curried so that a call's two results can be passed straight on.
func authorityEnabledOf(t *testing.T) func(Authorization, error) prefs.UsageReportingConsent {
	return func(status Authorization, err error) prefs.UsageReportingConsent {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if status.Kind != AuthorizationEnabled {
			t.Fatalf("expected enabled, got %+v", status)
		}
		return status.Consent
	}
}

// authoritySaveSwitch is save_switch (reporting_authority.rs:259-264).
func authoritySaveSwitch(t *testing.T, source authorityTestSource, value bool) {
	t.Helper()
	current, err := source.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	preferences := current.Preferences
	preferences.UsageReporting = value
	if _, err := source.store.Save(current.Revision, preferences); err != nil {
		t.Fatal(err)
	}
}

// authorityCurrent is with_current(|value| value).
func authorityCurrent(a *Authority) (Authorization, error) {
	var current Authorization
	err := a.WithCurrent(func(value Authorization) { current = value })
	return current, err
}

func authorityExpect(t *testing.T, got Authorization, err error, kind AuthorizationKind) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != kind {
		t.Fatalf("got %+v, want kind %d", got, kind)
	}
}

func authorityReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func authorityWriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func authorityRemove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func authorityExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestAuthorityFirstPolicyDenialDoesNotPreventLaterInitialization(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_first_policy_denial_does_not_prevent_later_initialization
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	status, err := authority.PublishFrom(source, false, "policy")
	authorityExpect(t, status, err, AuthorizationDisabled)
	path := filepath.Join(source.Directory(), "preferences.json")
	if authorityExists(path) {
		t.Fatal("a denied policy wrote the source")
	}
	first := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy"))
	if _, err := authority.PublishFrom(source, false, "policy"); err != nil {
		t.Fatal(err)
	}
	saved := authorityReadFile(t, path)
	authorityRemove(t, path)
	status, err = authority.PublishFrom(source, true, "policy")
	authorityExpect(t, status, err, AuthorizationSuspended)
	if authorityExists(path) {
		t.Fatal("a suspended publication recreated the source")
	}
	authorityWriteFile(t, path, saved)
	if again := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy")); again.Epoch == first.Epoch {
		t.Fatal("the restored source inherited the old epoch")
	}
}

func TestAuthorityPreservesRestartAndDetectsUnobservedSourceCycle(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_preserves_restart_and_detects_unobserved_source_cycle
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	first := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy-one"))
	restarted := New(authority.Directory())
	if got := authorityEnabledOf(t)(authorityCurrent(restarted)); got != first {
		t.Fatalf("restart read %+v, want %+v", got, first)
	}
	if got := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy-one")); got != first {
		t.Fatalf("republication gave %+v, want %+v", got, first)
	}
	authoritySaveSwitch(t, source, false)
	authoritySaveSwitch(t, source, true)
	second := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy-one"))
	if first.Epoch == second.Epoch {
		t.Fatal("an unobserved off and on cycle kept the epoch")
	}
	if second.SinceUnixMS < first.SinceUnixMS {
		t.Fatalf("second consent begins at %d, before %d", second.SinceUnixMS, first.SinceUnixMS)
	}
}

func TestAuthorityPolicyRevokeAndRegrantChangesEpochWithoutChangingSwitch(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_policy_revoke_and_regrant_changes_epoch_without_changing_switch
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	first := authorityEnabledOf(t)(authority.PublishFrom(source, true, "same-policy"))
	status, err := authority.PublishFrom(source, false, "same-policy")
	authorityExpect(t, status, err, AuthorizationDisabled)
	second := authorityEnabledOf(t)(authority.PublishFrom(source, true, "same-policy"))
	if first.Epoch == second.Epoch {
		t.Fatal("a regrant kept the revoked epoch")
	}
	current, err := source.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !current.Preferences.UsageReporting {
		t.Fatal("the policy changed the switch")
	}
	third := authorityEnabledOf(t)(authority.PublishFrom(source, true, "new-policy"))
	if second.Epoch == third.Epoch {
		t.Fatal("a new policy kept the epoch")
	}
}

func TestAuthorityUnreadableSourceSuspendsWithoutGrantingOrLosingIdentity(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_unreadable_source_suspends_without_granting_or_losing_identity
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	first := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy"))
	path := filepath.Join(source.Directory(), "preferences.json")
	original := authorityReadFile(t, path)
	authorityWriteFile(t, path, []byte("broken"))
	status, err := authority.PublishFrom(source, true, "policy")
	authorityExpect(t, status, err, AuthorizationSuspended)
	status, err = authorityCurrent(authority)
	authorityExpect(t, status, err, AuthorizationSuspended)
	authorityRemove(t, path)
	status, err = authority.PublishFrom(source, true, "policy")
	authorityExpect(t, status, err, AuthorizationSuspended)
	if authorityExists(path) {
		t.Fatal("a suspended publication recreated the source")
	}
	authorityWriteFile(t, path, original)
	if got := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy")); got != first {
		t.Fatalf("recovery gave %+v, want %+v", got, first)
	}
	authorityWriteFile(t, path, []byte("broken"))
	status, err = authority.PublishFrom(source, false, "policy")
	authorityExpect(t, status, err, AuthorizationDisabled)
}

func TestAuthorityPolicyChangeDuringPauseCannotRestoreAnOldGrant(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_policy_change_during_pause_cannot_restore_an_old_grant
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	first := authorityEnabledOf(t)(authority.PublishFrom(source, true, "first-policy"))
	path := filepath.Join(source.Directory(), "preferences.json")
	saved := authorityReadFile(t, path)
	authorityWriteFile(t, path, []byte("broken"))
	if _, err := authority.PublishFrom(source, true, "second-policy"); err != nil {
		t.Fatal(err)
	}
	authorityWriteFile(t, path, saved)
	if got := authorityEnabledOf(t)(authority.PublishFrom(source, true, "first-policy")); got.Epoch == first.Epoch {
		t.Fatal("the old grant came back after a policy change")
	}
}

func TestAuthorityBusyMissingAndCorruptRemainErrors(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_busy_missing_and_corrupt_remain_errors
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	if _, err := authorityCurrent(authority); err == nil {
		t.Fatal("a missing authority was read")
	} else if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing authority: %v", err)
	}
	if authorityExists(authority.Directory()) {
		t.Fatal("a reader created the directory")
	}
	if _, err := authority.PublishFrom(source, true, "policy"); err != nil {
		t.Fatal(err)
	}
	lockFile, err := storage.OpenPrivateLockFile(filepath.Join(authority.Directory(), authorityLockName))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authorityCurrent(authority); !errors.Is(err, ErrBusy) {
		t.Fatalf("busy authority: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	authorityWriteFile(t, filepath.Join(authority.Directory(), authorityDocumentName), []byte("{}"))
	if _, err := authorityCurrent(authority); !errors.Is(err, ErrInvalid) {
		t.Fatalf("corrupt authority: %v", err)
	}
	// Only publishing a valid source explicitly rebuilds it; a receiver never repairs or grants itself.
	if _, err := authority.PublishFrom(source, true, "policy"); err != nil {
		t.Fatal(err)
	}
	status, err := authorityCurrent(authority)
	authorityExpect(t, status, err, AuthorizationEnabled)
}

func TestAuthorityReadOperationSerializesPublication(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_read_operation_serializes_publication
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	if _, err := authority.PublishFrom(source, true, "policy"); err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	finished := make(chan error, 1)
	err := authority.WithCurrent(func(Authorization) {
		go func() {
			close(entered)
			_, err := authority.PublishFrom(source, false, "policy")
			finished <- err
		}()
		<-entered
		select {
		case err := <-finished:
			t.Errorf("publication finished while the read was running: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("publication did not finish after the read")
	}
	status, err := authorityCurrent(authority)
	authorityExpect(t, status, err, AuthorizationDisabled)
}
