package runtimeopts

import (
	"errors"

	"msime/core/prefs"
)

// SyncedStore is what SaveSynced needs of the preferences store: *prefs.PreferencesStore once it has ClearDisabledClipboardHistory (the Go port of PreferencesStore::clear_disabled_clipboard_history, preferences.rs:4795-4799 and preferences/clipboard_retention.rs:10-20, which P2-37 adds to core/prefs).
type SyncedStore interface {
	Load() (prefs.PreferencesSnapshot, error)
	Save(expectedRevision uint64, preferences prefs.Preferences) (prefs.PreferencesSnapshot, error)
	// ClearDisabledClipboardHistory clears the stored clipboard history only while the stored preferences keep it off, under the preferences lock and then the history's.
	ClearDisabledClipboardHistory() error
}

// The preferences store is the SyncedStore the hosts pass.
var _ SyncedStore = (*prefs.PreferencesStore)(nil)

// SyncedSaveError is SyncedSaveError (linux_runtime_options.rs:147-154): why SaveSynced failed.
type SyncedSaveError struct {
	// RuntimeOptions is false when loading or saving the preferences failed and nothing was published (SyncedSaveError::Preferences), and true when the preferences were saved but publishing them failed (SyncedSaveError::RuntimeOptions). On ErrTooLarge the save was rolled back.
	RuntimeOptions bool
	Err            error
}

func (e *SyncedSaveError) Error() string { return e.Err.Error() }

func (e *SyncedSaveError) Unwrap() error { return e.Err }

// SaveSynced is save_synced (:156-182): preferences saved under compare-and-swap on expectedRevision and published with publish (the caller's Sync), as the settings save does on Linux.
//
// A document the Linux hosts could not read is refused, and so is the save that produced it: the store goes back to the preferences the hosts still run with, so the error is the whole outcome rather than a store and a runtime options file that disagree. A concurrent writer wins over the rollback. Publishing comes before clearing a disabled clipboard history, so a save refused here has not already deleted the history its restored preferences keep enabled; the clear runs whatever the publish's outcome, because any other failure leaves history disabled in the store and its captured history must not outlive that, and it re-reads the store, so after a rollback that restored history it keeps the file.
func SaveSynced(store SyncedStore, expectedRevision uint64, preferences prefs.Preferences, publish func(prefs.Preferences) error) (prefs.PreferencesSnapshot, error) {
	previous, err := store.Load()
	if err != nil {
		return prefs.PreferencesSnapshot{}, &SyncedSaveError{Err: err}
	}
	snapshot, err := store.Save(expectedRevision, preferences)
	if err != nil {
		return prefs.PreferencesSnapshot{}, &SyncedSaveError{Err: err}
	}
	published := publish(snapshot.Preferences)
	if errors.Is(published, ErrTooLarge) {
		// The rollback's own failure (a concurrent writer moved the revision) is ignored, as in Rust.
		_, _ = store.Save(snapshot.Revision, previous.Preferences)
	}
	if !snapshot.Preferences.ClipboardHistory {
		if err := store.ClearDisabledClipboardHistory(); err != nil {
			return prefs.PreferencesSnapshot{}, &SyncedSaveError{Err: err}
		}
	}
	if published != nil {
		return prefs.PreferencesSnapshot{}, &SyncedSaveError{RuntimeOptions: true, Err: published}
	}
	return snapshot, nil
}
