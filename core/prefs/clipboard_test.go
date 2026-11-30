package prefs

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/clipboard/history"
)

// The clipboard tests of crates/client-core/src/preferences/tests.rs: capture_clipboard_text obeying the shared switch, and clear_disabled_clipboard_history_at clearing only while the switch is off.

// clipboardTestEntries reads the history file as the history store reads it.
func clipboardTestEntries(t *testing.T, path string) []history.Entry {
	t.Helper()
	store := history.Open(path)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	return store.Entries()
}

func clipboardTestCapture(t *testing.T, s *PreferencesStore, text string) bool {
	t.Helper()
	captured, err := s.CaptureClipboardText(text)
	if err != nil {
		t.Fatalf("capture %q: %v", text, err)
	}
	return captured
}

func TestClipboardCaptureObeysSharedEnablementAndPreservesCorruptHistory(t *testing.T) {
	// rust: preferences/tests.rs::capture_obeys_shared_enablement_and_preserves_corrupt_history
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	file := filepath.Join(dir, "clipboard_history.json")
	preferences := DefaultPreferences()
	preferences.ClipboardHistory = false
	disabled := storeTestSave(t, store, 0, preferences)
	if clipboardTestCapture(t, store, "synthetic disabled") {
		t.Error("captured while off")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("a history was written while off")
	}
	preferences = disabled.Preferences
	preferences.ClipboardHistory = true
	enabled := storeTestSave(t, store, disabled.Revision, preferences)
	if !clipboardTestCapture(t, store, "synthetic first") {
		t.Error("not captured while on")
	}
	if clipboardTestCapture(t, store, "synthetic\x00invalid") {
		t.Error("captured an invalid text")
	}
	if entries := clipboardTestEntries(t, file); len(entries) != 1 || entries[0].Text != "synthetic first" {
		t.Errorf("entries %+v", entries)
	}
	preferences = enabled.Preferences
	preferences.ClipboardHistory = false
	disabled = storeTestSave(t, store, enabled.Revision, preferences)
	if clipboardTestCapture(t, store, "synthetic stopped") {
		t.Error("captured after turning off")
	}
	if entries := clipboardTestEntries(t, file); len(entries) != 1 || entries[0].Text != "synthetic first" {
		t.Errorf("entries %+v", entries)
	}
	storeTestWrite(t, file, []byte("broken synthetic document"))
	preferences = disabled.Preferences
	preferences.ClipboardHistory = true
	storeTestSave(t, store, disabled.Revision, preferences)
	_, err := store.CaptureClipboardText("synthetic rejected")
	storeTestKind(t, err, PreferencesIo, "capture into a broken history")
	if got := storeTestRead(t, file); string(got) != "broken synthetic document" {
		t.Errorf("history %q", got)
	}
}

func TestClipboardClearOnlyWhileTheSwitchIsOff(t *testing.T) {
	// clear_disabled_clipboard_history_at (clipboard_retention.rs:6-21): it clears only while the preferences still turn the history off, keeps the history when the preferences cannot be read, and reports whether it cleared.
	dir := t.TempDir()
	store := NewPreferencesStore(dir)
	file := filepath.Join(dir, "clipboard_history.json")
	preferences := DefaultPreferences()
	preferences.ClipboardHistory = true
	enabled := storeTestSave(t, store, 0, preferences)
	if !clipboardTestCapture(t, store, "synthetic kept") {
		t.Fatal("not captured")
	}
	if cleared, err := store.ClearDisabledClipboardHistoryAt(file); err != nil || cleared {
		t.Errorf("cleared while on: %v %v", cleared, err)
	}
	if len(clipboardTestEntries(t, file)) != 1 {
		t.Error("the history changed while on")
	}
	preferences = enabled.Preferences
	preferences.ClipboardHistory = false
	storeTestSave(t, store, enabled.Revision, preferences)
	if err := store.ClearDisabledClipboardHistory(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("the history was not removed")
	}
	if _, err := os.Stat(file + ".lock"); err != nil {
		t.Errorf("the lock sidecar was removed: %v", err)
	}
	// A mobile host names its own history file apart from the preferences directory.
	mobile := filepath.Join(t.TempDir(), "MSIME", "clipboard_history.json")
	if err := os.MkdirAll(filepath.Dir(mobile), 0o700); err != nil {
		t.Fatal(err)
	}
	storeTestWrite(t, mobile, []byte(`["synthetic mobile"]`))
	if cleared, err := store.ClearDisabledClipboardHistoryAt(mobile); err != nil || !cleared {
		t.Errorf("mobile: %v %v", cleared, err)
	}
	if _, err := os.Stat(mobile); !os.IsNotExist(err) {
		t.Error("the mobile history was not removed")
	}
	// Preferences that cannot be read keep the history.
	storeTestWrite(t, mobile, []byte(`["synthetic mobile"]`))
	storeTestWrite(t, store.Path(), []byte("{synthetic-truncated"))
	if _, err := store.ClearDisabledClipboardHistoryAt(mobile); err == nil {
		t.Error("cleared with unreadable preferences")
	}
	if got := storeTestRead(t, mobile); string(got) != `["synthetic mobile"]` {
		t.Errorf("mobile history %q", got)
	}
}
