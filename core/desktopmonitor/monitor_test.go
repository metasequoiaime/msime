package desktopmonitor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/clipboard/history"
	"msime/core/prefs"
)

// The tests of desktop_monitor.rs:406-976, one Go test each, named after the Rust test.

func historyAt(root string) *history.Store {
	return history.Open(filepath.Join(root, ClipboardHistoryFile))
}

func enableHistory(t *testing.T, store *prefs.PreferencesStore, limit uint) prefs.PreferencesSnapshot {
	t.Helper()
	initial, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := initial.Preferences
	p.ClipboardHistory = true
	p.ClipboardHistoryLimit = limit
	saved, err := store.Save(initial.Revision, p)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func reading(changeCount int64, text string, hasText bool) ClipboardSnapshot {
	return ClipboardSnapshot{ChangeCount: changeCount, Text: text, HasText: hasText}
}

func mustPoll(t *testing.T, m *Monitor, store *prefs.PreferencesStore, hist *history.Store) Changes {
	t.Helper()
	changes, ok := m.Poll(store, hist)
	if !ok {
		t.Fatal("poll read no preferences")
	}
	return changes
}

func texts(entries []history.Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Text)
	}
	return out
}

func TestDesktopMonitorReportsExternalRevisionsOnceAndKeepsTheLastThroughCorruption(t *testing.T) {
	root := t.TempDir()
	store := prefs.NewPreferencesStore(root)
	writer := prefs.NewPreferencesStore(root)
	hist := historyAt(root)
	monitor := New(store)
	if mustPoll(t, monitor, store, hist).PreferencesChanged {
		t.Fatal("the first look reported a preference change")
	}

	initial, err := writer.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := initial.Preferences
	p.CandidatePageSize = 7
	saved, err := writer.Save(initial.Revision, p)
	if err != nil {
		t.Fatal(err)
	}
	changes := mustPoll(t, monitor, store, hist)
	if !changes.PreferencesChanged || changes.Snapshot.Revision != saved.Revision || changes.Snapshot.Preferences.CandidatePageSize != 7 {
		t.Fatalf("after the save: %+v", changes.Snapshot)
	}
	if mustPoll(t, monitor, store, hist).PreferencesChanged {
		t.Fatal("the same revision was reported twice")
	}

	path := filepath.Join(root, "preferences.json")
	valid, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("synthetic-corrupt-preferences"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := monitor.Poll(store, hist); ok {
		t.Fatal("a corrupt document was read")
	}
	if revision, ok := monitor.Revision(); !ok || revision != saved.Revision {
		t.Fatalf("revision %d %v, want %d", revision, ok, saved.Revision)
	}
	if got, _ := os.ReadFile(path); string(got) != "synthetic-corrupt-preferences" {
		t.Fatalf("the monitor touched the corrupt document: %q", got)
	}
	if err := os.WriteFile(path, valid, 0o600); err != nil {
		t.Fatal(err)
	}
	p = saved.Preferences
	p.CandidatePageSize = 9
	repaired, err := writer.Save(saved.Revision, p)
	if err != nil {
		t.Fatal(err)
	}
	changes = mustPoll(t, monitor, store, hist)
	if !changes.PreferencesChanged || changes.Snapshot.Revision != repaired.Revision {
		t.Fatalf("after the repair: %v %d, want %d", changes.PreferencesChanged, changes.Snapshot.Revision, repaired.Revision)
	}
}

func TestDesktopMonitorReportsHistoryChangesAndClearsItsCacheWhenSwitchedOff(t *testing.T) {
	root := t.TempDir()
	store := prefs.NewPreferencesStore(root)
	enabled := enableHistory(t, store, 50)
	path := filepath.Join(root, ClipboardHistoryFile)
	hist := historyAt(root)
	monitor := New(store)
	if _, ok := monitor.History(); ok {
		t.Fatal("a history before the first look")
	}
	if !mustPoll(t, monitor, store, hist).ClipboardHistoryChanged {
		t.Fatal("the first look did not report the history")
	}
	if captured, err := store.CaptureClipboardText("synthetic-clipboard-text"); err != nil || !captured {
		t.Fatalf("capture: %v %v", captured, err)
	}
	if !mustPoll(t, monitor, store, hist).ClipboardHistoryChanged {
		t.Fatal("the capture was not reported")
	}
	if shown, _ := monitor.History(); !slices.Equal(texts(shown), []string{"synthetic-clipboard-text"}) {
		t.Fatalf("history %q", texts(shown))
	}
	if mustPoll(t, monitor, store, hist).ClipboardHistoryChanged {
		t.Fatal("an unchanged history was reported")
	}
	// An unreadable history keeps what was last seen instead of reporting it emptied.
	if err := os.WriteFile(path, []byte("synthetic-corrupt-history"), 0o600); err != nil {
		t.Fatal(err)
	}
	if mustPoll(t, monitor, store, hist).ClipboardHistoryChanged {
		t.Fatal("an unreadable history was reported")
	}
	if shown, _ := monitor.History(); len(shown) != 1 {
		t.Fatalf("history %q", texts(shown))
	}
	p := enabled.Preferences
	p.ClipboardHistory = false
	if _, err := store.Save(enabled.Revision, p); err != nil {
		t.Fatal(err)
	}
	if !mustPoll(t, monitor, store, hist).ClipboardHistoryChanged {
		t.Fatal("switching the history off was not reported")
	}
	if shown, ok := monitor.History(); !ok || len(shown) != 0 {
		t.Fatalf("history %q %v after switching it off", texts(shown), ok)
	}
}

func TestDesktopMonitorBoundsTheHistoryByTheLimitPreference(t *testing.T) {
	root := t.TempDir()
	store := prefs.NewPreferencesStore(root)
	enabled := enableHistory(t, store, 100)
	for index := range 60 {
		if captured, err := store.CaptureClipboardText(fmt.Sprintf("synthetic-entry-%d", index)); err != nil || !captured {
			t.Fatalf("capture %d: %v %v", index, captured, err)
		}
	}
	hist := historyAt(root)
	monitor := New(store)
	mustPoll(t, monitor, store, hist)
	if shown, _ := monitor.History(); len(shown) != 60 {
		t.Fatalf("%d entries, want 60", len(shown))
	}

	p := enabled.Preferences
	p.ClipboardHistoryLimit = 50
	limited, err := store.Save(enabled.Revision, p)
	if err != nil {
		t.Fatal(err)
	}
	if !mustPoll(t, monitor, store, hist).ClipboardHistoryChanged {
		t.Fatal("the lower limit was not reported")
	}
	if hist.Limit() != 50 {
		t.Fatalf("limit %d, want 50", hist.Limit())
	}
	shown, _ := monitor.History()
	if len(shown) != 50 || shown[0].Text != "synthetic-entry-59" {
		t.Fatalf("%d entries starting %q", len(shown), shown[0].Text)
	}

	// A capture under the lower limit writes a history that keeps only that many.
	var last LastChangeCount
	RecordClipboardChange(reading(1, "synthetic-newest", true), &last, limited.Preferences.ClipboardHistory, store, hist)
	reread := history.OpenWithLimit(filepath.Join(root, ClipboardHistoryFile), 1000)
	if err := reread.Load(); err != nil {
		t.Fatal(err)
	}
	if entries := reread.Entries(); len(entries) != 50 || entries[0].Text != "synthetic-newest" {
		t.Fatalf("%d entries starting %q", len(entries), entries[0].Text)
	}
}

func TestDesktopMonitorClipboardChangesAreBoundedByChangeCountAndHistoryState(t *testing.T) {
	root := t.TempDir()
	store := prefs.NewPreferencesStore(root)
	enableHistory(t, store, 50)
	hist := historyAt(root)
	var last LastChangeCount
	RecordClipboardChange(reading(1, "synthetic-external", true), &last, true, store, hist)
	first := slices.Clone(hist.Entries())
	if !slices.Equal(texts(first), []string{"synthetic-external"}) {
		t.Fatalf("history %q", texts(first))
	}
	same := func(step string) {
		t.Helper()
		if !entriesEqual(hist.Entries(), first) {
			t.Fatalf("%s: history %q", step, texts(hist.Entries()))
		}
	}
	RecordClipboardChange(reading(1, "synthetic-ignored", true), &last, true, store, hist)
	same("a count already seen")
	RecordClipboardChange(reading(2, "synthetic-external", true), &last, true, store, hist)
	same("the newest text again")
	// The native reader reports excluded (concealed, transient, password-manager) or text-less changes as a new count with no text.
	RecordClipboardChange(reading(5, "", false), &last, true, store, hist)
	same("no text")
	if last != (LastChangeCount{Count: 5, Seen: true}) {
		t.Fatalf("last %+v, want 5", last)
	}
	RecordClipboardChange(reading(3, "synthetic-second", true), &last, false, store, hist)
	same("switched off")
	if last != (LastChangeCount{Count: 3, Seen: true}) {
		t.Fatalf("last %+v, want 3", last)
	}
}

func TestDesktopMonitorNeverRecordsWhileTheHistoryPreferenceIsOff(t *testing.T) {
	root := t.TempDir()
	store := prefs.NewPreferencesStore(root)
	hist := historyAt(root)
	var last LastChangeCount
	// The caller believes it is on, but the preference says off: the capture refuses under the preferences lock.
	RecordClipboardChange(reading(1, "synthetic-private", true), &last, true, store, hist)
	if len(hist.Entries()) != 0 {
		t.Fatalf("history %q", texts(hist.Entries()))
	}
	if _, err := os.Stat(filepath.Join(root, ClipboardHistoryFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the history file exists: %v", err)
	}
}

func TestDesktopMonitorGlobalVoiceFollowsBothVoicePreferences(t *testing.T) {
	p := prefs.DefaultPreferences()
	for _, c := range []struct{ enabled, global, requested bool }{
		{false, false, false},
		{true, false, false},
		{false, true, false},
		{true, true, true},
	} {
		p.VoiceInput.Enabled = c.enabled
		p.VoiceInput.HotkeyGlobal = c.global
		if got := GlobalVoiceRequested(&p); got != c.requested {
			t.Errorf("enabled %v global %v: %v", c.enabled, c.global, got)
		}
	}
}

// waitUntil is wait_until (desktop_monitor.rs:653-662): done polled every 5 ms for three seconds.
func waitUntil(done func() bool) bool {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if done() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return done()
}

// recorder collects the targets a configuration was asked for, from the worker goroutines.
type recorder struct {
	mu    sync.Mutex
	calls []bool
}

func (r *recorder) configure(enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, enabled)
	return nil
}

func (r *recorder) got() []bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

func TestDesktopMonitorConfiguresGlobalVoiceOnlyWhenManagedAndOnChange(t *testing.T) {
	root := t.TempDir()
	store := prefs.NewPreferencesStore(root)
	hist := historyAt(root)

	unmanaged := New(store)
	if unmanaged.ManagesGlobalVoice() {
		t.Fatal("a new monitor manages the global voice item")
	}
	initial, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := initial.Preferences
	p.VoiceInput.Enabled = true
	p.VoiceInput.HotkeyGlobal = true
	on, err := store.Save(initial.Revision, p)
	if err != nil {
		t.Fatal(err)
	}
	if mustPoll(t, unmanaged, store, hist).GlobalVoiceError != nil {
		t.Fatal("an unmanaged monitor reported a configuration error")
	}

	calls := &recorder{}
	monitor := New(store)
	monitor.ManageGlobalVoice(calls.configure)
	if !monitor.ManagesGlobalVoice() {
		t.Fatal("ManageGlobalVoice did not take")
	}
	if !waitUntil(func() bool {
		mustPoll(t, monitor, store, hist)
		return len(calls.got()) == 1
	}) {
		t.Fatalf("calls %v", calls.got())
	}
	for range 5 {
		mustPoll(t, monitor, store, hist)
		time.Sleep(5 * time.Millisecond)
	}
	if got := calls.got(); !slices.Equal(got, []bool{true}) {
		t.Fatalf("calls %v, want [true]", got)
	}

	p = on.Preferences
	p.VoiceInput.HotkeyGlobal = false
	if _, err := store.Save(on.Revision, p); err != nil {
		t.Fatal(err)
	}
	if !waitUntil(func() bool {
		mustPoll(t, monitor, store, hist)
		return len(calls.got()) == 2
	}) {
		t.Fatalf("calls %v", calls.got())
	}
	if got := calls.got(); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("calls %v, want [true false]", got)
	}
}

func TestDesktopMonitorReportsAFailedGlobalVoiceConfiguration(t *testing.T) {
	root := t.TempDir()
	store := prefs.NewPreferencesStore(root)
	hist := historyAt(root)
	initial, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := initial.Preferences
	p.VoiceInput.Enabled = true
	p.VoiceInput.HotkeyGlobal = true
	if _, err := store.Save(initial.Revision, p); err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int64
	monitor := New(store)
	monitor.ManageGlobalVoice(func(bool) error {
		attempts.Add(1)
		return errors.New("input_method_missing")
	})
	var failure error
	if !waitUntil(func() bool {
		failure = mustPoll(t, monitor, store, hist).GlobalVoiceError
		return failure != nil
	}) {
		t.Fatal("no failure was reported")
	}
	if failure.Error() != "input_method_missing" {
		t.Fatalf("failure %v", failure)
	}
	// The backoff holds the retry back.
	for range 5 {
		mustPoll(t, monitor, store, hist)
	}
	if n := attempts.Load(); n != 1 {
		t.Fatalf("%d attempts, want 1", n)
	}
}

func TestDesktopMonitorIsolatedSetupsNeverManageTheInstalledService(t *testing.T) {
	for _, managed := range []bool{false, true} {
		setup := newGlobalVoiceSetup(managed)
		calls := 0
		if err := setup.poll(true, 0, func(bool) error {
			calls++
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		want := 0
		if managed {
			want = 1
		}
		if calls != want {
			t.Errorf("managed %v: %d calls", managed, calls)
		}
	}
}

// never is a configuration a test does not expect to run.
func never(t *testing.T, why string) func(bool) error {
	return func(bool) error {
		t.Error(why)
		return nil
	}
}

var errSynthetic = errors.New("synthetic")

func failing(bool) error { return errSynthetic }

func TestDesktopMonitorFailuresRetryAfterBackoffAndOnlySuccessIsCached(t *testing.T) {
	setup := newGlobalVoiceSetup(true)
	if setup.poll(true, 0, failing) == nil {
		t.Fatal("the failure was not returned")
	}
	if err := setup.poll(true, time.Second, never(t, "no restart during the backoff")); err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err := setup.poll(true, 2*time.Second, func(bool) error {
		calls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := setup.poll(true, 70*time.Second, never(t, "no second registration after success")); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("%d calls", calls)
	}
}

func TestDesktopMonitorDisableAfterFailedEnableIsNotLostOrDelayed(t *testing.T) {
	setup := newGlobalVoiceSetup(true)
	if err := setup.poll(false, 0, never(t, "a first look that finds it off leaves the system alone")); err != nil {
		t.Fatal(err)
	}
	if setup.poll(true, 0, failing) == nil {
		t.Fatal("the failure was not returned")
	}
	disabled := false
	if err := setup.poll(false, 0, func(enabled bool) error {
		disabled = !enabled
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !disabled {
		t.Fatal("the disable did not run")
	}
}

func TestDesktopMonitorPersistentFailureIsRateLimitedButRecoversAfterInstallation(t *testing.T) {
	setup := newGlobalVoiceSetup(true)
	calls := 0
	for second := range 600 {
		_ = setup.poll(true, time.Duration(second)*time.Second, func(bool) error {
			calls++
			return errSynthetic
		})
	}
	if calls >= 16 {
		t.Fatalf("%d calls in ten minutes", calls)
	}
	if err := setup.poll(true, 660*time.Second, func(bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := setup.poll(true, 720*time.Second, never(t, "no second registration after recovery")); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopMonitorBlockedSetupDoesNotBlockPollingAndLatestDisableRunsAfterIt(t *testing.T) {
	worker := NewGlobalVoiceSetupWorker(true)
	started := make(chan bool, 1)
	release := make(chan struct{})
	if err := worker.Poll(true, 0, func(enabled bool) error {
		started <- enabled
		select {
		case <-release:
		case <-time.After(3 * time.Second):
			t.Error("never released")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case enabled := <-started:
		if !enabled {
			t.Fatal("the enable started as a disable")
		}
	case <-time.After(time.Second):
		t.Fatal("the configuration did not start")
	}
	began := time.Now()
	for range 5 {
		if err := worker.Poll(false, 0, never(t, "no concurrent configuration while one is running")); err != nil {
			t.Fatal(err)
		}
	}
	if time.Since(began) >= time.Second {
		t.Fatal("polling waited for the running configuration")
	}
	if worker.setup.applied.set {
		t.Fatalf("applied %+v while the configuration runs", worker.setup.applied)
	}
	close(release)
	observed := make(chan bool, 16)
	deadline := time.Now().Add(2 * time.Second)
	for worker.setup.applied != some(false) && time.Now().Before(deadline) {
		if err := worker.Poll(false, time.Second, func(enabled bool) error {
			observed <- enabled
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	select {
	case enabled := <-observed:
		if enabled {
			t.Fatal("the latest target was an enable")
		}
	case <-time.After(time.Second):
		t.Fatal("the disable did not run")
	}
	if worker.setup.applied != some(false) {
		t.Fatalf("applied %+v", worker.setup.applied)
	}
	select {
	case enabled := <-observed:
		t.Fatalf("a second configuration ran: %v", enabled)
	default:
	}
}

func TestDesktopMonitorWorkerFailureDoesNotCacheSuccessAndRetryKeepsBackoff(t *testing.T) {
	worker := NewGlobalVoiceSetupWorker(true)
	if err := worker.Poll(true, 0, failing); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var failure error
	for time.Now().Before(deadline) {
		if err := worker.Poll(true, 0, never(t, "the failed result has not been collected yet")); err != nil {
			failure = err
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !errors.Is(failure, errSynthetic) {
		t.Fatalf("failure %v", failure)
	}
	if worker.setup.applied.set {
		t.Fatalf("applied %+v after a failure", worker.setup.applied)
	}
	if err := worker.Poll(true, time.Second, never(t, "no retry during the backoff")); err != nil {
		t.Fatal(err)
	}
	if err := worker.Poll(true, 2*time.Second, func(bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for worker.setup.applied != some(true) && time.Now().Before(deadline) {
		if err := worker.Poll(true, 2*time.Second, never(t, "success runs only once")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if worker.setup.applied != some(true) {
		t.Fatalf("applied %+v", worker.setup.applied)
	}
	if err := worker.Poll(true, 100*time.Second, never(t, "already applied, nothing more to start")); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopMonitorStaleFailedEnableDoesNotDelayDisable(t *testing.T) {
	worker := NewGlobalVoiceSetupWorker(true)
	release := make(chan struct{})
	if err := worker.Poll(true, 0, func(bool) error {
		select {
		case <-release:
		case <-time.After(3 * time.Second):
			t.Error("never released")
		}
		return errSynthetic
	}); err != nil {
		t.Fatal(err)
	}
	if err := worker.Poll(false, 0, never(t, "no concurrent configuration")); err != nil {
		t.Fatal(err)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for worker.setup.applied != some(false) && time.Now().Before(deadline) {
		_ = worker.Poll(false, 0, func(enabled bool) error {
			if enabled {
				t.Error("the stale enable was retried")
			}
			return nil
		})
		time.Sleep(2 * time.Millisecond)
	}
	if worker.setup.applied != some(false) {
		t.Fatalf("applied %+v", worker.setup.applied)
	}
}

func TestDesktopMonitorIsolatedWorkerNeverStartsAConfiguration(t *testing.T) {
	worker := NewGlobalVoiceSetupWorker(false)
	if err := worker.Poll(true, 0, never(t, "an isolated setup never manages the installed host")); err != nil {
		t.Fatal(err)
	}
	if worker.pending != nil {
		t.Fatal("a configuration is pending")
	}
}

func TestDesktopMonitorPendingSetupCoalescesBackToItsOriginalValue(t *testing.T) {
	worker := NewGlobalVoiceSetupWorker(true)
	release := make(chan struct{})
	if err := worker.Poll(true, 0, func(bool) error {
		select {
		case <-release:
		case <-time.After(3 * time.Second):
			t.Error("never released")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := worker.Poll(false, 0, never(t, "no concurrent disable")); err != nil {
		t.Fatal(err)
	}
	if err := worker.Poll(true, 0, never(t, "no concurrent re-enable")); err != nil {
		t.Fatal(err)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for worker.setup.applied != some(true) && time.Now().Before(deadline) {
		if err := worker.Poll(true, 0, never(t, "the earlier result already meets the latest target")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if worker.setup.applied != some(true) {
		t.Fatalf("applied %+v", worker.setup.applied)
	}
	if worker.pending != nil {
		t.Fatal("a configuration is still pending")
	}
}

// TestDesktopMonitorWorkerReportsAPanickingConfiguration is the Go form of the Disconnected arm of GlobalVoiceSetupWorker::poll (desktop_monitor.rs:232): a configuration that panics reports background_setup_worker_failed instead of taking the process down.
func TestDesktopMonitorWorkerReportsAPanickingConfiguration(t *testing.T) {
	worker := NewGlobalVoiceSetupWorker(true)
	if err := worker.Poll(true, 0, func(bool) error { panic("synthetic") }); err != nil {
		t.Fatal(err)
	}
	var failure error
	waitUntil(func() bool {
		failure = worker.Poll(true, 0, never(t, "no retry before the failure is collected"))
		return failure != nil
	})
	if failure == nil || failure.Error() != "background_setup_worker_failed" {
		t.Fatalf("failure %v", failure)
	}
}
