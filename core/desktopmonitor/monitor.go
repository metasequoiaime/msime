// Package desktopmonitor is the Go port of crates/client-services/src/desktop_monitor.rs, the part of the desktop preferences monitor that does not depend on a shell: recording a pasteboard change into the clipboard history, keeping the cached history within clipboard_history_limit, noticing new preference revisions and history contents, and keeping the macOS global voice background item in step with voice_input (desktop_monitor.rs:1-3). core/svc's desktop_monitor area runs it while the settings app is open (desktop.monitor_start).
//
// Input capture itself stays in the input method hosts. What is read from the pasteboard here is only ever written to the history when the user switched the history on, and clipboard contents never leave this package in an event: callers only learn that the history changed.
//
// Persisted state: inventory entries preferences (<state_root>/preferences.json, read through prefs.PreferencesStore.Load) and clipboard-history-desktop (<state_root>/clipboard_history.json, read through history.Store.Load and written only through prefs.PreferencesStore.CaptureClipboardText, under the preferences lock and then the history's writer lock).
package desktopmonitor

import (
	"errors"
	"time"

	"msime/core/clipboard/history"
	"msime/core/prefs"
)

// PollInterval is how long a desktop monitor waits between two looks, as the Tauri shell has always polled (POLL_INTERVAL, desktop_monitor.rs:15-16).
const PollInterval = 750 * time.Millisecond

// ClipboardHistoryFile is the clipboard history document in a preferences directory, the file prefs.PreferencesStore.CaptureClipboardText writes (CLIPBOARD_HISTORY_FILE, desktop_monitor.rs:18-19).
const ClipboardHistoryFile = "clipboard_history.json"

// ClipboardSnapshot is what a native pasteboard reader reported: the pasteboard's change count, and its text when the reader was asked for text and the change carries any (desktop_monitor.rs:21-26). A reader reports a change it must not record (concealed, transient or password-manager content) or one without text as a new count with no text.
type ClipboardSnapshot struct {
	ChangeCount int64
	// Text is the text when HasText is set.
	Text    string
	HasText bool
}

// LastChangeCount is the pasteboard change count a monitor last saw; Seen is false before the first one (Option<i64> in Rust).
type LastChangeCount struct {
	Count int64
	Seen  bool
}

// RecordClipboardChange records one pasteboard reading into the history (record_clipboard_change, desktop_monitor.rs:28-64). A change count already seen is ignored, so a reading repeated between two copies adds nothing; with the history switched off only the count is remembered; text equal to the newest entry is not written again. The capture runs under the preferences lock (CaptureClipboardText), so switching the history off cannot race the write. hist is the monitor's own view of the history, reloaded after a capture.
func RecordClipboardChange(snapshot ClipboardSnapshot, last *LastChangeCount, enabled bool, store *prefs.PreferencesStore, hist *history.Store) {
	if last.Seen && last.Count == snapshot.ChangeCount {
		return
	}
	*last = LastChangeCount{Count: snapshot.ChangeCount, Seen: true}
	if !enabled || !snapshot.HasText {
		return
	}
	text := snapshot.Text
	if hist.Load() == nil {
		if entries := hist.Entries(); len(entries) > 0 && entries[0].Text == text {
			return
		}
	}
	_, _ = store.CaptureClipboardText(text)
	_ = hist.Load()
}

// GlobalVoiceRequested reports whether the preferences ask for the macOS global voice background item: voice input on, with its shortcut working in every app (global_voice_requested, desktop_monitor.rs:115-118).
func GlobalVoiceRequested(p *prefs.Preferences) bool {
	return p.VoiceInput.HotkeyGlobal && p.VoiceInput.Enabled
}

// optionalBool is Option<bool>.
type optionalBool struct {
	value, set bool
}

func some(v bool) optionalBool { return optionalBool{value: v, set: true} }

// globalVoiceSetup is the retry state of the global voice configuration: what the preferences want, what was last applied successfully, and the backoff after failures (GlobalVoiceSetup, desktop_monitor.rs:120-197).
type globalVoiceSetup struct {
	managed  bool
	desired  optionalBool
	applied  optionalBool
	failures uint32
	retryAt  time.Duration
}

func newGlobalVoiceSetup(managed bool) globalVoiceSetup {
	return globalVoiceSetup{managed: managed}
}

func (s *globalVoiceSetup) observe(enabled bool) {
	if s.desired != some(enabled) {
		// A first look that finds it off leaves the system alone; once an enable was attempted, turning it off must withdraw whatever may have been registered.
		if !s.desired.set && !enabled {
			s.applied = some(false)
		}
		s.desired = some(enabled)
		s.failures = 0
		s.retryAt = 0
	}
}

func (s *globalVoiceSetup) due(now time.Duration) bool {
	return s.managed && s.applied != s.desired && now >= s.retryAt
}

func (s *globalVoiceSetup) complete(enabled bool, now time.Duration, result error) error {
	if result == nil {
		s.applied = some(enabled)
		s.failures = 0
		return nil
	}
	s.applied = optionalBool{}
	// A failure of an older target does not delay a newer one already queued, above all not a disable.
	if s.desired == some(enabled) {
		if s.failures < ^uint32(0) {
			s.failures++
		}
		s.retryAt = now + time.Duration(min(uint64(1)<<min(s.failures, 6), 60))*time.Second
	}
	return result
}

// poll is GlobalVoiceSetup::poll, the synchronous form the tests drive (desktop_monitor.rs:181-196).
func (s *globalVoiceSetup) poll(enabled bool, now time.Duration, configure func(bool) error) error {
	if !s.managed {
		return nil
	}
	s.observe(enabled)
	if !s.due(now) {
		return nil
	}
	return s.complete(enabled, now, configure(enabled))
}

// errWorkerFailed is the category of a configuration whose goroutine ended without a result (a panic), as a Rust worker thread that panicked or could not be spawned reports it (desktop_monitor.rs:232, :248).
var errWorkerFailed = errors.New("background_setup_worker_failed")

// globalVoicePending is a configuration running on its goroutine: the target it applies and where its result arrives.
type globalVoicePending struct {
	enabled bool
	result  <-chan error
}

// GlobalVoiceSetupWorker runs the global voice configuration on a goroutine of its own, one at a time, so a slow helper never stalls the clipboard polling (GlobalVoiceSetupWorker, desktop_monitor.rs:199-255). A worker that does not manage the installed host never configures anything. It is not safe for concurrent use.
type GlobalVoiceSetupWorker struct {
	setup   globalVoiceSetup
	pending *globalVoicePending
}

// NewGlobalVoiceSetupWorker returns a worker that configures the installed host only when managed.
func NewGlobalVoiceSetupWorker(managed bool) *GlobalVoiceSetupWorker {
	return &GlobalVoiceSetupWorker{setup: newGlobalVoiceSetup(managed)}
}

// Poll looks at what the preferences want (enabled) at now since the monitor started: it collects a finished configuration, then starts the next one when it is due. It returns the error of a configuration that finished failing.
func (w *GlobalVoiceSetupWorker) Poll(enabled bool, now time.Duration, configure func(bool) error) error {
	if !w.setup.managed {
		return nil
	}
	w.setup.observe(enabled)
	var completed error
	if pending := w.pending; pending != nil {
		select {
		case result := <-pending.result:
			w.pending = nil
			completed = w.setup.complete(pending.enabled, now, result)
		default:
			return nil
		}
	}
	if w.setup.due(now) {
		result := make(chan error, 1)
		go func() {
			err := errWorkerFailed
			defer func() {
				_ = recover()
				result <- err
			}()
			err = configure(enabled)
		}()
		w.pending = &globalVoicePending{enabled: enabled, result: result}
	}
	return completed
}

// ConfigureGlobalVoice configures the global voice background item: true registers it, false withdraws it. Errors are short categories without paths (desktop_monitor.rs:257-258).
type ConfigureGlobalVoice func(enabled bool) error

// Changes is what one Monitor.Poll found (desktop_monitor.rs:260-271).
type Changes struct {
	// Snapshot is the preferences this look read.
	Snapshot prefs.PreferencesSnapshot
	// PreferencesChanged: the revision differs from the last one seen.
	PreferencesChanged bool
	// ClipboardHistoryChanged: the visible history differs from the last one seen, other entries, or it was switched off and so shows none.
	ClipboardHistoryChanged bool
	// GlobalVoiceError is the category of the global voice configuration that finished failing in this look; nil when none did.
	GlobalVoiceError error
}

// Monitor is the polling state all desktop shells share (Monitor, desktop_monitor.rs:273-368). It is not safe for concurrent use.
type Monitor struct {
	revision    uint64
	hasRevision bool
	history     []history.Entry
	hasHistory  bool
	globalVoice *GlobalVoiceSetupWorker
	configure   ConfigureGlobalVoice
	elapsed     func() time.Duration
}

// New returns a monitor that starts from the revision store has now, so the first look reports no preference change; it reports the history once, as it has seen none yet. It manages no global voice item until ManageGlobalVoice (Monitor::new, desktop_monitor.rs:283-292).
func New(store *prefs.PreferencesStore) *Monitor {
	started := time.Now()
	return NewWithClock(store, func() time.Duration { return time.Since(started) })
}

// NewWithClock is New with elapsed telling the time since the monitor started, which paces the global voice retries.
func NewWithClock(store *prefs.PreferencesStore, elapsed func() time.Duration) *Monitor {
	m := &Monitor{globalVoice: NewGlobalVoiceSetupWorker(false), elapsed: elapsed}
	if snapshot, err := store.Load(); err == nil {
		m.revision, m.hasRevision = snapshot.Revision, true
	}
	return m
}

// ManageGlobalVoice keeps the installed host's global voice background item in step with the preferences through configure. Only a process that owns the installed host may call this: isolated development runs and test directories must never touch it (desktop_monitor.rs:294-301).
func (m *Monitor) ManageGlobalVoice(configure ConfigureGlobalVoice) {
	m.globalVoice = NewGlobalVoiceSetupWorker(true)
	m.configure = configure
}

// ManagesGlobalVoice reports whether this monitor manages the global voice background item.
func (m *Monitor) ManagesGlobalVoice() bool { return m.configure != nil }

// Revision is the last revision seen; false before one was.
func (m *Monitor) Revision() (uint64, bool) { return m.revision, m.hasRevision }

// History is the last history seen, empty while the history is switched off; false before the first successful look. The caller must not modify it.
func (m *Monitor) History() ([]history.Entry, bool) { return m.history, m.hasHistory }

// Poll looks once: it applies the global voice preference, bounds hist by clipboard_history_limit, and says what changed since the last look. False when the preferences cannot be read, which keeps everything last seen, so a corrupt document reports nothing until it is repaired (Monitor::poll, desktop_monitor.rs:318-367).
func (m *Monitor) Poll(store *prefs.PreferencesStore, hist *history.Store) (Changes, bool) {
	snapshot, err := store.Load()
	if err != nil {
		return Changes{}, false
	}
	var globalVoiceError error
	if configure := m.configure; configure != nil {
		globalVoiceError = m.globalVoice.Poll(GlobalVoiceRequested(&snapshot.Preferences), m.elapsed(), configure)
	}

	hist.SetLimit(int(snapshot.Preferences.ClipboardHistoryLimit))
	var entries []history.Entry
	loaded := true
	if snapshot.Preferences.ClipboardHistory {
		if hist.Load() == nil {
			entries = hist.Entries()
		} else {
			loaded = false
		}
	}
	changes := Changes{Snapshot: snapshot, GlobalVoiceError: globalVoiceError}
	if loaded && (!m.hasHistory || !entriesEqual(m.history, entries)) {
		m.history = append([]history.Entry{}, entries...)
		m.hasHistory = true
		changes.ClipboardHistoryChanged = true
	}
	if !m.hasRevision || m.revision != snapshot.Revision {
		m.revision, m.hasRevision = snapshot.Revision, true
		changes.PreferencesChanged = true
	}
	return changes, true
}

// entriesEqual compares two histories as Vec<ClipboardHistoryEntry>'s PartialEq does: entry by entry, the category by value.
func entriesEqual(a, b []history.Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Text != y.Text || x.TimestampMs != y.TimestampMs || x.Pinned != y.Pinned {
			return false
		}
		if (x.CategoryID == nil) != (y.CategoryID == nil) || (x.CategoryID != nil && *x.CategoryID != *y.CategoryID) {
			return false
		}
	}
	return true
}
