package prefs

import (
	"msime/core/base/pathtrust"
	"msime/core/clipboard/history"
)

// The clipboard history entry points that obey the shared clipboard_history switch: PreferencesStore::capture_clipboard_text and clear_disabled_clipboard_history (crates/client-core/src/preferences.rs:4780-4799) and clear_disabled_clipboard_history_at (preferences/clipboard_retention.rs:6-21), over core/clipboard/history. The lock order is the preferences lock, then the history's writer lock, never the other way round, as for a save and the desktop capture: a switch turned off cannot race a later write.
//
// Persisted state: inventory entries preferences (<state_root>/preferences.json, read only, under the exclusive lock of <state_root>/preferences.lock) and clipboard-history-desktop (<state_root>/clipboard_history.json and its .lock sidecar, written by history.Store.Push and removed by history.Store.Clear) or, for ClearDisabledClipboardHistoryAt with a mobile path, clipboard-history-mobile.

// clipboardHistoryName is the desktop history file in the state directory.
const clipboardHistoryName = "clipboard_history.json"

// CaptureClipboardText is PreferencesStore::capture_clipboard_text (preferences.rs:4780-4794): text is recorded in the directory's clipboard_history.json (history.Store.Push, at the clipboard_history_limit of the preferences) only while the preferences turn the history on, under the preferences lock. It reports whether the text was recorded: false when the history is off, the text is not acceptable or the history is full of pinned entries. A preferences document that cannot be read and a history that cannot be read or written are errors, and the history file is left as it was.
func (s *PreferencesStore) CaptureClipboardText(text string) (bool, error) {
	guard, err := s.lock()
	if err != nil {
		return false, err
	}
	defer guard.Release()
	snapshot, err := s.readLocked()
	if err != nil {
		return false, err
	}
	if !snapshot.Preferences.ClipboardHistory {
		return false, nil
	}
	// Validate keeps the limit one of history.Limits.
	store := history.OpenWithLimit(pathtrust.Join(s.Directory(), clipboardHistoryName), int(snapshot.Preferences.ClipboardHistoryLimit))
	captured, err := store.Push(text)
	if err != nil {
		return false, &PreferencesError{Kind: PreferencesIo, Err: err}
	}
	return captured, nil
}

// ClearDisabledClipboardHistory is PreferencesStore::clear_disabled_clipboard_history (preferences.rs:4795-4799): ClearDisabledClipboardHistoryAt the directory's own clipboard_history.json.
func (s *PreferencesStore) ClearDisabledClipboardHistory() error {
	_, err := s.ClearDisabledClipboardHistoryAt(pathtrust.Join(s.Directory(), clipboardHistoryName))
	return err
}

// ClearDisabledClipboardHistoryAt is PreferencesStore::clear_disabled_clipboard_history_at (clipboard_retention.rs:6-21): the history at historyPath is cleared (history.Store.Clear: the file removed, its lock sidecar and category catalog kept) only while the preferences still turn the history off, checked under the preferences lock, so a late "off" snapshot cannot delete what was recorded after the history was turned on again. The host names its own history file: a mobile host's preferences directory may be apart from the history directories of the main and the guest mode. It reports whether it cleared; a preferences document that cannot be read is an error and the history stays.
func (s *PreferencesStore) ClearDisabledClipboardHistoryAt(historyPath string) (bool, error) {
	guard, err := s.lock()
	if err != nil {
		return false, err
	}
	defer guard.Release()
	snapshot, err := s.readLocked()
	if err != nil {
		return false, err
	}
	if snapshot.Preferences.ClipboardHistory {
		return false, nil
	}
	if err := history.Open(historyPath).Clear(); err != nil {
		return false, &PreferencesError{Kind: PreferencesIo, Err: err}
	}
	return true, nil
}
