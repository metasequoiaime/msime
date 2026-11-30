//! The part of the desktop preferences monitor that does not depend on Tauri: recording a pasteboard change into the clipboard history, keeping the cached history within `clipboard_history_limit`, noticing new preference revisions and history contents, and keeping the macOS global voice background item in step with `voice_input`. The Tauri shell runs it while its process lives (`desktop_preferences_monitor.rs`); the settings host runs the same code while the NSGo settings app is open (`desktop.monitor_start`).
//!
//! Input capture itself stays in the input method hosts. What is read from the pasteboard here is only ever written to the history when the user switched the history on, and clipboard contents never leave this module in an event: callers only learn that the history changed.

use msime_client_core::clipboard::{ClipboardHistoryEntry, ClipboardHistoryStore};
use msime_client_core::preferences::{Preferences, PreferencesSnapshot, PreferencesStore};
#[cfg(target_os = "linux")]
use std::mem::MaybeUninit;
#[cfg(target_os = "linux")]
use std::path::Path;
use std::sync::mpsc::{self, Receiver, TryRecvError};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

/// How long a desktop monitor waits between two looks, as the Tauri shell has always polled.
pub const POLL_INTERVAL: Duration = Duration::from_millis(750);

/// The clipboard history document in a preferences directory, the file `PreferencesStore::capture_clipboard_text` writes.
pub const CLIPBOARD_HISTORY_FILE: &str = "clipboard_history.json";

/// What a native pasteboard reader reported: the pasteboard's change count, and its text when the reader was asked for text and the change carries any. A reader reports a change it must not record (concealed, transient or password-manager content) or one without text as a new count with no text.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ClipboardSnapshot {
    pub change_count: i64,
    pub text: Option<String>,
}

/// Record one pasteboard reading into the history. A change count already seen is ignored, so a reading repeated between two copies adds nothing; with the history switched off only the count is remembered; text equal to the newest entry is not written again. The capture runs under the preferences lock (`capture_clipboard_text`), so switching the history off cannot race the write.
pub fn record_clipboard_change(
    snapshot: ClipboardSnapshot,
    last_change_count: &mut Option<i64>,
    enabled: bool,
    preferences: &PreferencesStore,
    history: &Mutex<ClipboardHistoryStore>,
) {
    if *last_change_count == Some(snapshot.change_count) {
        return;
    }
    *last_change_count = Some(snapshot.change_count);
    if !enabled {
        return;
    }
    let Some(text) = snapshot.text else { return };
    let already_current = history
        .lock()
        .ok()
        .and_then(|mut history| {
            history.load().ok()?;
            Some(
                history
                    .entries()
                    .first()
                    .is_some_and(|entry| entry.text == text),
            )
        })
        .unwrap_or(false);
    if already_current {
        return;
    }
    let _ = preferences.capture_clipboard_text(text);
    if let Ok(mut history) = history.lock() {
        let _ = history.load();
    }
}

/// Wait for a filesystem notification about the clipboard history at path, so a Linux monitor does not depend on a fixed polling interval: the IBus host has its own GIO monitor, but the settings process runs separately and must observe writes made by that host (or by the standalone capture service) too.
///
/// Watching the parent directory keeps atomic replacement and delete/recreate writes visible. Any event is sufficient: `Monitor::poll` still compares the loaded revision and history contents before reporting a change. If inotify is unavailable, the bounded timeout remains as the portable fallback. Returns whether an event arrived before the timeout.
#[cfg(target_os = "linux")]
pub fn wait_for_filesystem_change(path: &Path, timeout: Duration) -> bool {
    use rustix::fs::inotify;
    use rustix::io::Errno;

    let Some(parent) = path.parent() else {
        std::thread::sleep(timeout);
        return false;
    };
    let Ok(inotify) = inotify::init(inotify::CreateFlags::CLOEXEC | inotify::CreateFlags::NONBLOCK)
    else {
        std::thread::sleep(timeout);
        return false;
    };
    if inotify::add_watch(
        &inotify,
        parent,
        inotify::WatchFlags::ATTRIB
            | inotify::WatchFlags::CLOSE_WRITE
            | inotify::WatchFlags::CREATE
            | inotify::WatchFlags::DELETE
            | inotify::WatchFlags::MOVED_FROM
            | inotify::WatchFlags::MOVED_TO,
    )
    .is_err()
    {
        std::thread::sleep(timeout);
        return false;
    }

    let deadline = Instant::now() + timeout;
    let mut buffer = [MaybeUninit::uninit(); 4096];
    let mut reader = inotify::Reader::new(inotify, &mut buffer);
    loop {
        match reader.next() {
            Ok(_) => return true,
            Err(Errno::AGAIN) => {}
            Err(_) => return false,
        }
        let Some(remaining) = deadline.checked_duration_since(Instant::now()) else {
            return false;
        };
        std::thread::sleep(remaining.min(Duration::from_millis(50)));
    }
}

/// Whether the preferences ask for the macOS global voice background item: voice input on, with its shortcut working in every app.
pub fn global_voice_requested(preferences: &Preferences) -> bool {
    preferences.voice_input.hotkey_global && preferences.voice_input.enabled
}

/// The retry state of the global voice configuration: what the preferences want, what was last applied successfully, and the backoff after failures.
struct GlobalVoiceSetup {
    managed: bool,
    desired: Option<bool>,
    applied: Option<bool>,
    failures: u32,
    retry_at: Duration,
}

impl GlobalVoiceSetup {
    fn new(managed: bool) -> Self {
        Self {
            managed,
            desired: None,
            applied: None,
            failures: 0,
            retry_at: Duration::ZERO,
        }
    }

    fn observe(&mut self, enabled: bool) {
        if self.desired != Some(enabled) {
            // A first look that finds it off leaves the system alone; once an enable was attempted, turning it off must withdraw whatever may have been registered.
            if self.desired.is_none() && !enabled {
                self.applied = Some(false);
            }
            self.desired = Some(enabled);
            self.failures = 0;
            self.retry_at = Duration::ZERO;
        }
    }

    fn due(&self, now: Duration) -> bool {
        self.managed && self.applied != self.desired && now >= self.retry_at
    }

    fn complete(
        &mut self,
        enabled: bool,
        now: Duration,
        result: Result<(), String>,
    ) -> Result<(), String> {
        match result {
            Ok(()) => {
                self.applied = Some(enabled);
                self.failures = 0;
                Ok(())
            }
            Err(error) => {
                self.applied = None;
                // A failure of an older target does not delay a newer one already queued, above all not a disable.
                if self.desired == Some(enabled) {
                    self.failures = self.failures.saturating_add(1);
                    self.retry_at =
                        now + Duration::from_secs((1u64 << self.failures.min(6)).min(60));
                }
                Err(error)
            }
        }
    }

    #[cfg(test)]
    fn poll(
        &mut self,
        enabled: bool,
        now: Duration,
        mut configure: impl FnMut(bool) -> Result<(), String>,
    ) -> Result<(), String> {
        if !self.managed {
            return Ok(());
        }
        self.observe(enabled);
        if !self.due(now) {
            return Ok(());
        }
        self.complete(enabled, now, configure(enabled))
    }
}

/// Runs the global voice configuration on its own thread, one at a time, so a slow helper never stalls the clipboard polling. A worker that does not manage the installed host never configures anything.
pub struct GlobalVoiceSetupWorker {
    setup: GlobalVoiceSetup,
    pending: Option<(bool, Receiver<Result<(), String>>)>,
}

impl GlobalVoiceSetupWorker {
    pub fn new(managed: bool) -> Self {
        Self {
            setup: GlobalVoiceSetup::new(managed),
            pending: None,
        }
    }

    /// Look at what the preferences want (enabled) at now since the monitor started: collect a finished configuration, then start the next one when it is due. Returns the error of a configuration that finished failing.
    pub fn poll(
        &mut self,
        enabled: bool,
        now: Duration,
        configure: impl FnOnce(bool) -> Result<(), String> + Send + 'static,
    ) -> Result<(), String> {
        if !self.setup.managed {
            return Ok(());
        }
        self.setup.observe(enabled);
        let mut completed = Ok(());
        if let Some((attempt, receiver)) = self.pending.take() {
            let result = match receiver.try_recv() {
                Ok(result) => result,
                Err(TryRecvError::Empty) => {
                    self.pending = Some((attempt, receiver));
                    return Ok(());
                }
                Err(TryRecvError::Disconnected) => Err("background_setup_worker_failed".into()),
            };
            completed = self.setup.complete(attempt, now, result);
        }
        if self.setup.due(now) {
            let (sender, receiver) = mpsc::channel();
            match std::thread::Builder::new()
                .name("msime-global-voice-setup".into())
                .spawn(move || {
                    let _ = sender.send(configure(enabled));
                }) {
                Ok(_) => self.pending = Some((enabled, receiver)),
                Err(_) => {
                    return self.setup.complete(
                        enabled,
                        now,
                        Err("background_setup_worker_failed".into()),
                    )
                }
            }
        }
        completed
    }
}

/// Configures the global voice background item: true registers it, false withdraws it. Errors are short categories without paths.
pub type ConfigureGlobalVoice = Arc<dyn Fn(bool) -> Result<(), String> + Send + Sync>;

/// What one `Monitor::poll` found.
#[derive(Debug)]
pub struct Changes {
    /// The preferences this look read.
    pub snapshot: PreferencesSnapshot,
    /// The revision differs from the last one seen.
    pub preferences_changed: bool,
    /// The visible history differs from the last one seen: other entries, or it was switched off and so shows none.
    pub clipboard_history_changed: bool,
    /// The global voice configuration that finished in this look failed, with its category.
    pub global_voice_error: Option<String>,
}

/// One shared polling state for all desktop shells.
pub struct Monitor {
    revision: Option<u64>,
    history: Option<Vec<ClipboardHistoryEntry>>,
    global_voice: GlobalVoiceSetupWorker,
    configure_global_voice: Option<ConfigureGlobalVoice>,
    started: Instant,
}

impl Monitor {
    /// A monitor that starts from the revision store has now, so the first look reports no preference change; it reports the history once, as it has seen none yet. It manages no global voice item until `manage_global_voice`.
    pub fn new(store: &PreferencesStore) -> Self {
        Self {
            revision: store.load().ok().map(|snapshot| snapshot.revision),
            history: None,
            global_voice: GlobalVoiceSetupWorker::new(false),
            configure_global_voice: None,
            started: Instant::now(),
        }
    }

    /// Keep the installed host's global voice background item in step with the preferences through configure. Only a process that owns the installed host may call this: isolated development runs and test directories must never touch it.
    pub fn manage_global_voice(
        &mut self,
        configure: impl Fn(bool) -> Result<(), String> + Send + Sync + 'static,
    ) {
        self.global_voice = GlobalVoiceSetupWorker::new(true);
        self.configure_global_voice = Some(Arc::new(configure));
    }

    /// Whether this monitor manages the global voice background item.
    pub fn manages_global_voice(&self) -> bool {
        self.configure_global_voice.is_some()
    }

    /// The last revision seen.
    pub fn revision(&self) -> Option<u64> {
        self.revision
    }

    /// The last history seen, empty while the history is switched off; `None` before the first successful look.
    pub fn history(&self) -> Option<&[ClipboardHistoryEntry]> {
        self.history.as_deref()
    }

    /// Look once: apply the global voice preference, bound the history by `clipboard_history_limit`, and say what changed since the last look. `None` when the preferences cannot be read, which keeps everything last seen, so a corrupt document reports nothing until it is repaired.
    pub fn poll(
        &mut self,
        store: &PreferencesStore,
        history: &Mutex<ClipboardHistoryStore>,
    ) -> Option<Changes> {
        let snapshot = store.load().ok()?;
        let global_voice_error = match &self.configure_global_voice {
            Some(configure) => {
                let configure = Arc::clone(configure);
                self.global_voice
                    .poll(
                        global_voice_requested(&snapshot.preferences),
                        self.started.elapsed(),
                        move |enabled| configure(enabled),
                    )
                    .err()
            }
            None => None,
        };

        if let Ok(mut history) = history.lock() {
            history.set_limit(snapshot.preferences.clipboard_history_limit);
        }
        let entries = if snapshot.preferences.clipboard_history {
            history
                .lock()
                .ok()
                .and_then(|mut history| history.load().ok().map(|_| history.entries().to_vec()))
        } else {
            Some(Vec::new())
        };
        let mut clipboard_history_changed = false;
        if let Some(entries) = entries {
            if self.history.as_ref() != Some(&entries) {
                self.history = Some(entries);
                clipboard_history_changed = true;
            }
        }
        let preferences_changed = self.revision != Some(snapshot.revision);
        if preferences_changed {
            self.revision = Some(snapshot.revision);
        }
        Some(Changes {
            snapshot,
            preferences_changed,
            clipboard_history_changed,
            global_voice_error,
        })
    }
}

#[cfg(all(test, target_os = "linux"))]
mod inotify_tests {
    use super::wait_for_filesystem_change;
    use std::fs;
    use std::thread;
    use std::time::Duration;

    #[test]
    fn desktop_monitor_observes_atomic_history_replacement() {
        let root = tempfile::tempdir().unwrap();
        let history = root.path().join("clipboard_history.json");
        let writer = history.clone();
        thread::spawn(move || {
            thread::sleep(Duration::from_millis(25));
            let temporary = writer.with_extension("next");
            fs::write(&temporary, b"[]").unwrap();
            fs::rename(temporary, writer).unwrap();
        });
        assert!(wait_for_filesystem_change(
            &history,
            Duration::from_millis(500)
        ));
    }

    #[test]
    fn desktop_monitor_keeps_the_bounded_timeout_without_events() {
        let root = tempfile::tempdir().unwrap();
        let started = std::time::Instant::now();
        assert!(!wait_for_filesystem_change(
            &root.path().join("clipboard_history.json"),
            Duration::from_millis(25)
        ));
        assert!(started.elapsed() >= Duration::from_millis(20));
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::atomic::{AtomicUsize, Ordering};

    fn history_at(root: &std::path::Path) -> Mutex<ClipboardHistoryStore> {
        Mutex::new(ClipboardHistoryStore::open(
            root.join(CLIPBOARD_HISTORY_FILE),
        ))
    }

    fn enable_history(store: &PreferencesStore, limit: usize) -> PreferencesSnapshot {
        let initial = store.load().unwrap();
        let mut preferences = initial.preferences;
        preferences.clipboard_history = true;
        preferences.clipboard_history_limit = limit;
        store.save(initial.revision, preferences).unwrap()
    }

    fn reading(change_count: i64, text: Option<&str>) -> ClipboardSnapshot {
        ClipboardSnapshot {
            change_count,
            text: text.map(str::to_owned),
        }
    }

    #[test]
    fn desktop_monitor_reports_external_revisions_once_and_keeps_the_last_through_corruption() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let writer = PreferencesStore::new(root.path());
        let history = history_at(root.path());
        let mut monitor = Monitor::new(&store);
        assert!(!monitor.poll(&store, &history).unwrap().preferences_changed);

        let initial = writer.load().unwrap();
        let mut preferences = initial.preferences;
        preferences.candidate_page_size = 7;
        let saved = writer.save(initial.revision, preferences).unwrap();
        let changes = monitor.poll(&store, &history).unwrap();
        assert!(changes.preferences_changed);
        assert_eq!(changes.snapshot.revision, saved.revision);
        assert_eq!(changes.snapshot.preferences.candidate_page_size, 7);
        assert!(!monitor.poll(&store, &history).unwrap().preferences_changed);

        let path = root.path().join("preferences.json");
        let valid = std::fs::read(&path).unwrap();
        std::fs::write(&path, "synthetic-corrupt-preferences").unwrap();
        assert!(monitor.poll(&store, &history).is_none());
        assert_eq!(monitor.revision(), Some(saved.revision));
        assert_eq!(
            std::fs::read_to_string(&path).unwrap(),
            "synthetic-corrupt-preferences"
        );
        std::fs::write(&path, valid).unwrap();
        let mut preferences = saved.preferences;
        preferences.candidate_page_size = 9;
        let repaired = writer.save(saved.revision, preferences).unwrap();
        let changes = monitor.poll(&store, &history).unwrap();
        assert!(changes.preferences_changed);
        assert_eq!(changes.snapshot.revision, repaired.revision);
    }

    #[test]
    fn desktop_monitor_reports_history_changes_and_clears_its_cache_when_switched_off() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let enabled = enable_history(&store, 50);
        let path = root.path().join(CLIPBOARD_HISTORY_FILE);
        let history = history_at(root.path());
        let mut monitor = Monitor::new(&store);
        assert!(monitor.history().is_none());
        assert!(
            monitor
                .poll(&store, &history)
                .unwrap()
                .clipboard_history_changed
        );
        assert!(store
            .capture_clipboard_text("synthetic-clipboard-text".into())
            .unwrap());
        assert!(
            monitor
                .poll(&store, &history)
                .unwrap()
                .clipboard_history_changed
        );
        assert_eq!(monitor.history().unwrap().len(), 1);
        assert_eq!(
            monitor.history().unwrap()[0].text,
            "synthetic-clipboard-text"
        );
        assert!(
            !monitor
                .poll(&store, &history)
                .unwrap()
                .clipboard_history_changed
        );
        // An unreadable history keeps what was last seen instead of reporting it emptied.
        std::fs::write(&path, "synthetic-corrupt-history").unwrap();
        assert!(
            !monitor
                .poll(&store, &history)
                .unwrap()
                .clipboard_history_changed
        );
        assert_eq!(monitor.history().unwrap().len(), 1);
        let mut preferences = enabled.preferences;
        preferences.clipboard_history = false;
        store.save(enabled.revision, preferences).unwrap();
        assert!(
            monitor
                .poll(&store, &history)
                .unwrap()
                .clipboard_history_changed
        );
        assert!(monitor.history().unwrap().is_empty());
    }

    #[test]
    fn desktop_monitor_bounds_the_history_by_the_limit_preference() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let enabled = enable_history(&store, 100);
        for index in 0..60 {
            assert!(store
                .capture_clipboard_text(format!("synthetic-entry-{index}"))
                .unwrap());
        }
        let history = history_at(root.path());
        let mut monitor = Monitor::new(&store);
        monitor.poll(&store, &history).unwrap();
        assert_eq!(monitor.history().unwrap().len(), 60);

        let mut preferences = enabled.preferences;
        preferences.clipboard_history_limit = 50;
        let limited = store.save(enabled.revision, preferences).unwrap();
        let changes = monitor.poll(&store, &history).unwrap();
        assert!(changes.clipboard_history_changed);
        assert_eq!(history.lock().unwrap().limit(), 50);
        let shown = monitor.history().unwrap();
        assert_eq!(shown.len(), 50);
        assert_eq!(shown[0].text, "synthetic-entry-59");

        // A capture under the lower limit writes a history that keeps only that many.
        let mut last_change_count = None;
        record_clipboard_change(
            reading(1, Some("synthetic-newest")),
            &mut last_change_count,
            limited.preferences.clipboard_history,
            &store,
            &history,
        );
        let mut reread =
            ClipboardHistoryStore::open_with_limit(root.path().join(CLIPBOARD_HISTORY_FILE), 1000);
        reread.load().unwrap();
        assert_eq!(reread.entries().len(), 50);
        assert_eq!(reread.entries()[0].text, "synthetic-newest");
    }

    #[test]
    fn desktop_monitor_clipboard_changes_are_bounded_by_change_count_and_history_state() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        enable_history(&store, 50);
        let history = history_at(root.path());
        let mut last_change_count = None;
        record_clipboard_change(
            reading(1, Some("synthetic-external")),
            &mut last_change_count,
            true,
            &store,
            &history,
        );
        let first = history.lock().unwrap().entries().to_vec();
        assert_eq!(first.len(), 1);
        assert_eq!(first[0].text, "synthetic-external");
        record_clipboard_change(
            reading(1, Some("synthetic-ignored")),
            &mut last_change_count,
            true,
            &store,
            &history,
        );
        assert_eq!(history.lock().unwrap().entries(), first.as_slice());
        record_clipboard_change(
            reading(2, Some("synthetic-external")),
            &mut last_change_count,
            true,
            &store,
            &history,
        );
        assert_eq!(history.lock().unwrap().entries(), first.as_slice());
        // The native reader reports excluded (concealed, transient, password-manager) or text-less changes as a new count with no text.
        record_clipboard_change(
            reading(5, None),
            &mut last_change_count,
            true,
            &store,
            &history,
        );
        assert_eq!(history.lock().unwrap().entries(), first.as_slice());
        assert_eq!(last_change_count, Some(5));
        record_clipboard_change(
            reading(3, Some("synthetic-second")),
            &mut last_change_count,
            false,
            &store,
            &history,
        );
        assert_eq!(history.lock().unwrap().entries(), first.as_slice());
        assert_eq!(last_change_count, Some(3));
    }

    #[test]
    fn desktop_monitor_never_records_while_the_history_preference_is_off() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let history = history_at(root.path());
        let mut last_change_count = None;
        // The caller believes it is on, but the preference says off: the capture refuses under the preferences lock.
        record_clipboard_change(
            reading(1, Some("synthetic-private")),
            &mut last_change_count,
            true,
            &store,
            &history,
        );
        assert!(history.lock().unwrap().entries().is_empty());
        assert!(!root.path().join(CLIPBOARD_HISTORY_FILE).exists());
    }

    #[test]
    fn desktop_monitor_global_voice_follows_both_voice_preferences() {
        let mut preferences = Preferences::default();
        for (enabled, global, requested) in [
            (false, false, false),
            (true, false, false),
            (false, true, false),
            (true, true, true),
        ] {
            preferences.voice_input.enabled = enabled;
            preferences.voice_input.hotkey_global = global;
            assert_eq!(global_voice_requested(&preferences), requested);
        }
    }

    fn wait_until(mut done: impl FnMut() -> bool) -> bool {
        let deadline = Instant::now() + Duration::from_secs(3);
        while Instant::now() < deadline {
            if done() {
                return true;
            }
            std::thread::sleep(Duration::from_millis(5));
        }
        done()
    }

    #[test]
    fn desktop_monitor_configures_global_voice_only_when_managed_and_on_change() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let history = history_at(root.path());

        let mut unmanaged = Monitor::new(&store);
        assert!(!unmanaged.manages_global_voice());
        let initial = store.load().unwrap();
        let mut preferences = initial.preferences.clone();
        preferences.voice_input.enabled = true;
        preferences.voice_input.hotkey_global = true;
        let on = store.save(initial.revision, preferences).unwrap();
        assert!(unmanaged
            .poll(&store, &history)
            .unwrap()
            .global_voice_error
            .is_none());

        let calls = Arc::new(Mutex::new(Vec::new()));
        let mut monitor = Monitor::new(&store);
        let recorded = Arc::clone(&calls);
        monitor.manage_global_voice(move |enabled| {
            recorded.lock().unwrap().push(enabled);
            Ok(())
        });
        assert!(monitor.manages_global_voice());
        assert!(wait_until(|| {
            monitor.poll(&store, &history).unwrap();
            calls.lock().unwrap().len() == 1
        }));
        for _ in 0..5 {
            monitor.poll(&store, &history).unwrap();
            std::thread::sleep(Duration::from_millis(5));
        }
        assert_eq!(*calls.lock().unwrap(), vec![true]);

        let mut preferences = on.preferences;
        preferences.voice_input.hotkey_global = false;
        store.save(on.revision, preferences).unwrap();
        assert!(wait_until(|| {
            monitor.poll(&store, &history).unwrap();
            calls.lock().unwrap().len() == 2
        }));
        assert_eq!(*calls.lock().unwrap(), vec![true, false]);
    }

    #[test]
    fn desktop_monitor_reports_a_failed_global_voice_configuration() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let history = history_at(root.path());
        let initial = store.load().unwrap();
        let mut preferences = initial.preferences;
        preferences.voice_input.enabled = true;
        preferences.voice_input.hotkey_global = true;
        store.save(initial.revision, preferences).unwrap();
        let attempts = Arc::new(AtomicUsize::new(0));
        let counted = Arc::clone(&attempts);
        let mut monitor = Monitor::new(&store);
        monitor.manage_global_voice(move |_| {
            counted.fetch_add(1, Ordering::SeqCst);
            Err("input_method_missing".into())
        });
        let mut failure = None;
        assert!(wait_until(|| {
            failure = monitor.poll(&store, &history).unwrap().global_voice_error;
            failure.is_some()
        }));
        assert_eq!(failure.as_deref(), Some("input_method_missing"));
        // The backoff holds the retry back.
        for _ in 0..5 {
            monitor.poll(&store, &history).unwrap();
        }
        assert_eq!(attempts.load(Ordering::SeqCst), 1);
    }

    #[test]
    fn desktop_monitor_isolated_setups_never_manage_the_installed_service() {
        for managed in [false, true] {
            let mut setup = GlobalVoiceSetup::new(managed);
            let mut calls = 0;
            setup
                .poll(true, Duration::ZERO, |_| {
                    calls += 1;
                    Ok(())
                })
                .unwrap();
            assert_eq!(calls, usize::from(managed));
        }
    }

    #[test]
    fn desktop_monitor_failures_retry_after_backoff_and_only_success_is_cached() {
        let mut setup = GlobalVoiceSetup::new(true);
        assert!(setup
            .poll(true, Duration::ZERO, |_| Err("synthetic".into()))
            .is_err());
        setup
            .poll(true, Duration::from_secs(1), |_| {
                panic!("no restart during the backoff")
            })
            .unwrap();
        let mut calls = 0;
        setup
            .poll(true, Duration::from_secs(2), |_| {
                calls += 1;
                Ok(())
            })
            .unwrap();
        setup
            .poll(true, Duration::from_secs(70), |_| {
                panic!("no second registration after success")
            })
            .unwrap();
        assert_eq!(calls, 1);
    }

    #[test]
    fn desktop_monitor_disable_after_failed_enable_is_not_lost_or_delayed() {
        let mut setup = GlobalVoiceSetup::new(true);
        setup
            .poll(false, Duration::ZERO, |_| {
                panic!("a first look that finds it off leaves the system alone")
            })
            .unwrap();
        assert!(setup
            .poll(true, Duration::ZERO, |_| Err("synthetic".into()))
            .is_err());
        let mut disabled = false;
        setup
            .poll(false, Duration::ZERO, |enabled| {
                disabled = !enabled;
                Ok(())
            })
            .unwrap();
        assert!(disabled);
    }

    #[test]
    fn desktop_monitor_persistent_failure_is_rate_limited_but_recovers_after_installation() {
        let mut setup = GlobalVoiceSetup::new(true);
        let mut calls = 0;
        for second in 0..600 {
            let _ = setup.poll(true, Duration::from_secs(second), |_| {
                calls += 1;
                Err("synthetic".into())
            });
        }
        assert!(calls < 16);
        setup
            .poll(true, Duration::from_secs(660), |_| Ok(()))
            .unwrap();
        setup
            .poll(true, Duration::from_secs(720), |_| {
                panic!("no second registration after recovery")
            })
            .unwrap();
    }

    #[test]
    fn desktop_monitor_blocked_setup_does_not_block_polling_and_latest_disable_runs_after_it() {
        let mut worker = GlobalVoiceSetupWorker::new(true);
        let (started, start) = mpsc::channel();
        let (release, wait) = mpsc::channel();
        worker
            .poll(true, Duration::ZERO, move |enabled| {
                started.send(enabled).unwrap();
                wait.recv_timeout(Duration::from_secs(3)).unwrap();
                Ok(())
            })
            .unwrap();
        assert!(start.recv_timeout(Duration::from_secs(1)).unwrap());
        let began = Instant::now();
        for _ in 0..5 {
            worker
                .poll(false, Duration::ZERO, |_| {
                    panic!("no concurrent configuration while one is running")
                })
                .unwrap();
        }
        assert!(began.elapsed() < Duration::from_secs(1));
        assert_eq!(worker.setup.applied, None);
        release.send(()).unwrap();
        let (disabled, observed) = mpsc::channel();
        let deadline = Instant::now() + Duration::from_secs(2);
        while worker.setup.applied != Some(false) && Instant::now() < deadline {
            let disabled = disabled.clone();
            worker
                .poll(false, Duration::from_secs(1), move |enabled| {
                    disabled.send(enabled).unwrap();
                    Ok(())
                })
                .unwrap();
            std::thread::sleep(Duration::from_millis(2));
        }
        assert!(!observed.recv_timeout(Duration::from_secs(1)).unwrap());
        assert_eq!(worker.setup.applied, Some(false));
        assert!(observed.try_recv().is_err());
    }

    #[test]
    fn desktop_monitor_worker_failure_does_not_cache_success_and_retry_keeps_backoff() {
        let mut worker = GlobalVoiceSetupWorker::new(true);
        worker
            .poll(true, Duration::ZERO, |_| Err("synthetic".into()))
            .unwrap();
        let deadline = Instant::now() + Duration::from_secs(2);
        let mut failure = None;
        while Instant::now() < deadline {
            if let Err(error) = worker.poll(true, Duration::ZERO, |_| {
                panic!("the failed result has not been collected yet")
            }) {
                failure = Some(error);
                break;
            }
            std::thread::sleep(Duration::from_millis(2));
        }
        assert_eq!(failure.as_deref(), Some("synthetic"));
        assert_eq!(worker.setup.applied, None);
        worker
            .poll(true, Duration::from_secs(1), |_| {
                panic!("no retry during the backoff")
            })
            .unwrap();
        worker
            .poll(true, Duration::from_secs(2), |_| Ok(()))
            .unwrap();
        let deadline = Instant::now() + Duration::from_secs(2);
        while worker.setup.applied != Some(true) && Instant::now() < deadline {
            worker
                .poll(true, Duration::from_secs(2), |_| {
                    panic!("success runs only once")
                })
                .unwrap();
            std::thread::sleep(Duration::from_millis(2));
        }
        assert_eq!(worker.setup.applied, Some(true));
        worker
            .poll(true, Duration::from_secs(100), |_| {
                panic!("already applied, nothing more to start")
            })
            .unwrap();
    }

    #[test]
    fn desktop_monitor_stale_failed_enable_does_not_delay_disable() {
        let mut worker = GlobalVoiceSetupWorker::new(true);
        let (release, wait) = mpsc::channel();
        worker
            .poll(true, Duration::ZERO, move |_| {
                wait.recv_timeout(Duration::from_secs(3)).unwrap();
                Err("synthetic".into())
            })
            .unwrap();
        worker
            .poll(false, Duration::ZERO, |_| {
                panic!("no concurrent configuration")
            })
            .unwrap();
        release.send(()).unwrap();
        let deadline = Instant::now() + Duration::from_secs(2);
        while worker.setup.applied != Some(false) && Instant::now() < deadline {
            let _ = worker.poll(false, Duration::ZERO, |enabled| {
                assert!(!enabled);
                Ok(())
            });
            std::thread::sleep(Duration::from_millis(2));
        }
        assert_eq!(worker.setup.applied, Some(false));
    }

    #[test]
    fn desktop_monitor_isolated_worker_never_starts_a_configuration() {
        let mut worker = GlobalVoiceSetupWorker::new(false);
        worker
            .poll(true, Duration::ZERO, |_| {
                panic!("an isolated setup never manages the installed host")
            })
            .unwrap();
        assert!(worker.pending.is_none());
    }

    #[test]
    fn desktop_monitor_pending_setup_coalesces_back_to_its_original_value() {
        let mut worker = GlobalVoiceSetupWorker::new(true);
        let (release, wait) = mpsc::channel();
        worker
            .poll(true, Duration::ZERO, move |_| {
                wait.recv_timeout(Duration::from_secs(3)).unwrap();
                Ok(())
            })
            .unwrap();
        worker
            .poll(false, Duration::ZERO, |_| panic!("no concurrent disable"))
            .unwrap();
        worker
            .poll(true, Duration::ZERO, |_| panic!("no concurrent re-enable"))
            .unwrap();
        release.send(()).unwrap();
        let deadline = Instant::now() + Duration::from_secs(2);
        while worker.setup.applied != Some(true) && Instant::now() < deadline {
            worker
                .poll(true, Duration::ZERO, |_| {
                    panic!("the earlier result already meets the latest target")
                })
                .unwrap();
            std::thread::sleep(Duration::from_millis(2));
        }
        assert_eq!(worker.setup.applied, Some(true));
        assert!(worker.pending.is_none());
    }
}
