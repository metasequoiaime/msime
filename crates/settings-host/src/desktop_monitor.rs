//! The desktop resident duties the Tauri settings shell performed while its process lived (`platform/desktop/desktop_preferences_monitor.rs` and its loop in `start_desktop_preferences_monitor`), run while the NSGo settings app is open instead:
//!
//! - `desktop.monitor_start {preferences_directory?}` -> `{preferences_directory, global_voice}` starts one background monitor over the shared preferences, the directory `settings.host_paths` resolves unless the params name one. Every round it waits (750 ms on macOS; on Linux until the history's directory changes, at most that long; on Windows until the Server signals a history change, at most that long), records a new pasteboard text on macOS while the clipboard history is on, keeps the history within `clipboard_history_limit`, and emits `clipboard_history.changed {directory}` when the visible history changed. Clipboard contents never cross the event channel. On macOS it also keeps the installed input method's global voice background item in step with `voice_input.enabled` and `voice_input.hotkey_global`, exactly as the Tauri shell does, but only when this process owns the installed host (`global_voice` says whether it does). Starting it again for the same directory keeps the running monitor; for another directory it replaces it.
//! - `desktop.monitor_stop` -> `{stopped}` ends the monitor and waits for its thread; `stopped` says whether one was running.
//!
//! Preference revisions are not reported here: `events.watch` already emits `preferences.changed` for the pages. The work itself is `msime_client_services::desktop_monitor`, which the Tauri shell runs too. Linux clipboard capture stays with the resident capture service and the Tauri shell (`clipboard_history.rs`), Windows capture with the Server.

use crate::registry::register_desktop;
use msime_client_core::clipboard::{ClipboardHistoryStore, DEFAULT_CLIPBOARD_HISTORY_LIMIT};
use msime_client_core::preferences::PreferencesStore;
#[cfg(target_os = "macos")]
use msime_client_services::desktop_monitor::{record_clipboard_change, ClipboardSnapshot};
use msime_client_services::desktop_monitor::{
    ConfigureGlobalVoice, Monitor, CLIPBOARD_HISTORY_FILE, POLL_INTERVAL,
};
use msime_host_api::dispatch::{
    emit_event, envelope_err, envelope_ok, invalid_params, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde_json::{json, Value};
use std::path::{Path, PathBuf};
use std::sync::mpsc::{self, Receiver, Sender};
use std::sync::{Mutex, MutexGuard, OnceLock, PoisonError};
use std::thread::JoinHandle;
use std::time::Duration;

/// The event a monitor emits when the visible clipboard history changed.
const CLIPBOARD_HISTORY_CHANGED: &str = "clipboard_history.changed";
/// Longest path accepted in a request, as the exports accept.
const MAX_PATH_BYTES: usize = 16_384;

/// Register this module's settings host methods.
pub(crate) fn register() {
    register_desktop(
        Method::new(
            "desktop.monitor_start",
            Origin::SettingsHost,
            Flags::NONE,
            monitor_start,
        )
        .with_args(&[Arg::new("preferences_directory", Enc::OptText)]),
    );
    register_desktop(
        Method::new(
            "desktop.monitor_stop",
            Origin::SettingsHost,
            Flags::NONE,
            monitor_stop,
        )
        .without_params(),
    );
}

/// Where a monitor reads from and what it may do there, beyond its directory.
struct Sources {
    /// How long one round waits at most.
    interval: Duration,
    /// Reads the pasteboard, its text only when asked.
    #[cfg(target_os = "macos")]
    pasteboard: fn(bool) -> Option<ClipboardSnapshot>,
    /// Configures the installed global voice background item; `None` leaves it alone.
    configure_global_voice: Option<ConfigureGlobalVoice>,
}

/// A monitor thread and what ends it.
struct Running {
    directory: PathBuf,
    global_voice: bool,
    stop: Sender<()>,
    thread: JoinHandle<()>,
}

impl Running {
    fn answer(&self) -> Value {
        json!({
            "preferences_directory": self.directory.to_string_lossy(),
            "global_voice": self.global_voice,
        })
    }

    /// End the thread and wait for it: at most one round.
    fn stop(self) {
        drop(self.stop);
        let _ = self.thread.join();
    }
}

/// Start a monitor over directory with sources.
fn spawn(directory: PathBuf, sources: Sources) -> std::io::Result<Running> {
    let (stop, stopped) = mpsc::channel();
    let global_voice = sources.configure_global_voice.is_some();
    let thread = {
        let directory = directory.clone();
        std::thread::Builder::new()
            .name("msime-settings-monitor".to_owned())
            .spawn(move || run(&directory, sources, &stopped))?
    };
    Ok(Running {
        directory,
        global_voice,
        stop,
        thread,
    })
}

/// Whether the clipboard history is switched on; an unreadable document counts as off.
#[cfg(target_os = "macos")]
fn clipboard_enabled(store: &PreferencesStore) -> bool {
    store
        .load()
        .map(|snapshot| snapshot.preferences.clipboard_history)
        .unwrap_or(false)
}

/// Wait for the next round, at most interval; true when the monitor is to stop. On Linux the wait ends early when the directory of the history at history_path changes.
fn wait(stopped: &Receiver<()>, interval: Duration, history_path: &Path) -> bool {
    #[cfg(target_os = "linux")]
    {
        msime_client_services::desktop_monitor::wait_for_filesystem_change(history_path, interval);
        !matches!(stopped.try_recv(), Err(mpsc::TryRecvError::Empty))
    }
    #[cfg(target_os = "windows")]
    {
        let _ = history_path;
        // The native Server signals after a successful bounded store update; the timeout keeps preferences and writes from other tools visible when the event is unavailable.
        msime_host_windows::wait_for_clipboard_history_change(interval);
        !matches!(stopped.try_recv(), Err(mpsc::TryRecvError::Empty))
    }
    #[cfg(not(any(target_os = "linux", target_os = "windows")))]
    {
        let _ = history_path;
        !matches!(
            stopped.recv_timeout(interval),
            Err(mpsc::RecvTimeoutError::Timeout)
        )
    }
}

/// The monitor thread: the loop of the Tauri shell's `start_desktop_preferences_monitor`, with `clipboard_history.changed` for its `clipboard-history-changed`.
fn run(directory: &Path, sources: Sources, stopped: &Receiver<()>) {
    let store = PreferencesStore::new(directory);
    let history_path = directory.join(CLIPBOARD_HISTORY_FILE);
    let limit = store
        .load()
        .map(|snapshot| snapshot.preferences.clipboard_history_limit)
        .unwrap_or(DEFAULT_CLIPBOARD_HISTORY_LIMIT);
    let mut history = ClipboardHistoryStore::open_with_limit(&history_path, limit);
    let _ = history.load();
    let history = Mutex::new(history);
    let mut monitor = Monitor::new(&store);
    if let Some(configure) = sources.configure_global_voice {
        monitor.manage_global_voice(move |enabled| configure(enabled));
    }
    // A copy made before the monitor started is not news.
    #[cfg(target_os = "macos")]
    let mut last_change_count =
        (sources.pasteboard)(clipboard_enabled(&store)).map(|snapshot| snapshot.change_count);
    let event = json!({ "directory": directory.to_string_lossy() });
    loop {
        if wait(stopped, sources.interval, &history_path) {
            return;
        }
        #[cfg(target_os = "macos")]
        {
            let enabled = clipboard_enabled(&store);
            if let Some(snapshot) = (sources.pasteboard)(enabled) {
                record_clipboard_change(
                    snapshot,
                    &mut last_change_count,
                    enabled,
                    &store,
                    &history,
                );
            }
        }
        let Some(changes) = monitor.poll(&store, &history) else {
            continue;
        };
        if let Some(category) = changes.global_voice_error {
            eprintln!("MSIME global voice setup: {category}");
        }
        if changes.clipboard_history_changed {
            emit_event(CLIPBOARD_HISTORY_CHANGED, event.clone());
        }
    }
}

/// The running monitor of this process.
fn running() -> MutexGuard<'static, Option<Running>> {
    static RUNNING: OnceLock<Mutex<Option<Running>>> = OnceLock::new();
    RUNNING
        .get_or_init(|| Mutex::new(None))
        .lock()
        .unwrap_or_else(PoisonError::into_inner)
}

/// Start the process's monitor over directory, keeping one already running there with the same say over the global voice item.
fn start(directory: PathBuf, sources: Sources) -> std::io::Result<Value> {
    let mut running = running();
    if let Some(current) = running.as_ref() {
        if current.directory == directory
            && current.global_voice == sources.configure_global_voice.is_some()
            && !current.thread.is_finished()
        {
            return Ok(current.answer());
        }
    }
    if let Some(previous) = running.take() {
        previous.stop();
    }
    let started = spawn(directory, sources)?;
    let answer = started.answer();
    *running = Some(started);
    Ok(answer)
}

/// The macOS pasteboard through the native reader.
#[cfg(target_os = "macos")]
fn read_pasteboard(include_text: bool) -> Option<ClipboardSnapshot> {
    msime_host_macos::clipboard_snapshot(include_text).map(|snapshot| ClipboardSnapshot {
        change_count: snapshot.change_count,
        text: snapshot.text,
    })
}

/// How this process may configure the installed global voice item: on macOS when it owns the installed host, never elsewhere.
fn global_voice_configuration(explicit_directory: bool) -> Option<ConfigureGlobalVoice> {
    #[cfg(target_os = "macos")]
    {
        // An explicitly named directory is a development or test run.
        if explicit_directory {
            return None;
        }
        let params = crate::host_params()?;
        let executable = std::env::current_exe().ok();
        let identity = macos_owner::owned_identity(
            &params,
            &|key| std::env::var_os(key),
            executable.as_deref(),
        )?;
        Some(std::sync::Arc::new(move |enabled| {
            msime_host_macos::global_voice::configure_global_voice(identity, enabled)
        }))
    }
    #[cfg(not(target_os = "macos"))]
    {
        let _ = explicit_directory;
        None
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct StartParams {
    #[serde(default)]
    preferences_directory: Option<String>,
}

/// `desktop.monitor_start {preferences_directory?}`.
fn monitor_start(request: &Request<'_>) -> String {
    // An object or nothing: serde would also read a struct from an array.
    let explicit = match request.parse::<Value>() {
        Ok(Value::Null) => None,
        Ok(object @ Value::Object(_)) => match serde_json::from_value::<StartParams>(object) {
            Ok(params) => params.preferences_directory,
            Err(error) => return invalid_params(request.method, &error.to_string()),
        },
        Ok(_) => return invalid_params(request.method, "params must be an object"),
        Err(envelope) => return envelope,
    };
    let directory = match &explicit {
        Some(value) if value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute() => {
            PathBuf::from(value)
        }
        Some(_) => return invalid_params(request.method, "preferences_directory must be absolute"),
        None => match resolve_preferences_directory() {
            Ok(directory) => directory,
            Err(detail) => return envelope_err("monitor_unavailable", json!({ "detail": detail })),
        },
    };
    let sources = Sources {
        interval: POLL_INTERVAL,
        #[cfg(target_os = "macos")]
        pasteboard: read_pasteboard,
        configure_global_voice: global_voice_configuration(explicit.is_some()),
    };
    match start(directory, sources) {
        Ok(answer) => envelope_ok(answer),
        Err(_) => envelope_err(
            "monitor_unavailable",
            json!({"detail": "the monitor thread cannot be started"}),
        ),
    }
}

/// The preferences directory `settings.host_paths` answers.
fn resolve_preferences_directory() -> Result<PathBuf, &'static str> {
    let params = crate::host_params().ok_or("the settings host is not initialized")?;
    let resolve =
        crate::registry::host_paths_resolver().unwrap_or(crate::settings::default_host_paths);
    resolve(&params).map(|paths| paths.preferences_directory)
}

/// `desktop.monitor_stop`.
fn monitor_stop(request: &Request<'_>) -> String {
    match request.parse::<Value>() {
        Ok(Value::Null) => {}
        Ok(Value::Object(object)) if object.is_empty() => {}
        _ => return invalid_params(request.method, "monitor_stop takes no params"),
    }
    let previous = running().take();
    let stopped = previous.is_some();
    if let Some(previous) = previous {
        previous.stop();
    }
    envelope_ok(json!({ "stopped": stopped }))
}

/// When the NSGo settings app owns the installed input method's global voice item, by the rule the Tauri shell applies to itself (`global_voice_setup::owns_installed_host`) and the input method's helper applies to its caller (`MSIMEGlobalVoiceInstalledHost`): a packaged app, no option or state override, the standard locator of its edition. The NSGo app is always launched by the input method with `MSIME_CLIENT_HOST_OPTIONS`, so that variable may name the standard locator, which is what an input method menu launch passes.
#[cfg(target_os = "macos")]
mod macos_owner {
    use crate::HostParams;
    use msime_client_core::edition::{Edition, MacosIdentity};
    use serde_json::Value;
    use std::ffi::OsString;
    use std::io::Read;
    use std::path::{Path, PathBuf};

    /// Largest HostOptions document read for its edition.
    const MAX_HOST_OPTIONS_BYTES: u64 = 1024 * 1024;

    /// Whether executable is the executable of a packaged app (`<name>.app/Contents/MacOS/<executable>`), as opposed to a build product or a test binary.
    pub(super) fn is_packaged_executable(executable: &Path) -> bool {
        let Some(macos) = executable.parent() else {
            return false;
        };
        macos.file_name() == Some("MacOS".as_ref())
            && macos
                .parent()
                .filter(|contents| contents.file_name() == Some("Contents".as_ref()))
                .and_then(Path::parent)
                .and_then(Path::extension)
                == Some("app".as_ref())
    }

    fn read_document(path: &Path) -> Option<Value> {
        let mut text = Vec::new();
        std::fs::File::open(path)
            .ok()?
            .take(MAX_HOST_OPTIONS_BYTES)
            .read_to_end(&mut text)
            .ok()?;
        serde_json::from_slice(&text).ok()
    }

    /// Whether a and b name the same file, through symbolic links where both exist (the helper compares resolved paths too).
    fn same_file(a: &Path, b: &Path) -> bool {
        match (std::fs::canonicalize(a), std::fs::canonicalize(b)) {
            (Ok(a), Ok(b)) => a == b,
            _ => a == b,
        }
    }

    /// The edition's identity when this process owns its installed host, reading the environment through env and judging executable.
    pub(super) fn owned_identity(
        params: &HostParams,
        env: &dyn Fn(&str) -> Option<OsString>,
        executable: Option<&Path>,
    ) -> Option<&'static MacosIdentity> {
        if !executable.is_some_and(is_packaged_executable) {
            return None;
        }
        if env("MSIME_IBUS_OPTIONS").is_some() || env("MSIME_CLIENT_STATE_DIR").is_some() {
            return None;
        }
        let edition = params
            .edition
            .or_else(|| {
                params
                    .host_options_path
                    .as_deref()
                    .and_then(read_document)
                    .and_then(|document| Edition::of_host_options(&document))
            })
            .unwrap_or_else(Edition::full);
        let identity = edition.macos()?;
        let home = PathBuf::from(env("HOME")?);
        if !home.is_absolute() {
            return None;
        }
        let locator = home
            .join("Library/Application Support")
            .join(&identity.settings_bundle_id)
            .join("runtime-options.json");
        let launched = env("MSIME_CLIENT_HOST_OPTIONS").map(PathBuf::from);
        for options in [params.host_options_path.as_deref(), launched.as_deref()]
            .into_iter()
            .flatten()
        {
            if !same_file(options, &locator) {
                return None;
            }
        }
        Some(identity)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::Arc;
    use std::time::Instant;

    /// Serializes the tests that use the process's one monitor.
    fn exclusive() -> MutexGuard<'static, ()> {
        static LOCK: Mutex<()> = Mutex::new(());
        LOCK.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn platform_name() -> &'static str {
        if cfg!(target_os = "macos") {
            "macos"
        } else if cfg!(target_os = "windows") {
            "windows"
        } else {
            "linux"
        }
    }

    fn call(method: &str, params: Value) -> Value {
        let answer: Value = serde_json::from_str(&crate::init(
            json!({"platform": platform_name()}).to_string().as_bytes(),
        ))
        .unwrap();
        assert_eq!(answer["ok"], true, "{answer}");
        serde_json::from_str(&msime_host_api::dispatch::call(
            method,
            params.to_string().as_bytes(),
        ))
        .unwrap()
    }

    /// Wait until a `clipboard_history.changed` for directory arrives after seq after; returns the seq to continue from.
    fn wait_for_history_event(directory: &Path, mut after: u64) -> Option<u64> {
        let deadline = Instant::now() + Duration::from_secs(10);
        let wanted = directory.to_string_lossy().into_owned();
        while Instant::now() < deadline {
            let answer = call(
                "events.poll",
                json!({"after": after, "max": 256, "wait_ms": 200}),
            );
            assert_eq!(answer["ok"], true, "{answer}");
            let value = &answer["value"];
            for event in value["events"].as_array().unwrap() {
                if event["type"] == CLIPBOARD_HISTORY_CHANGED
                    && event["data"]["directory"] == wanted.as_str()
                {
                    assert_eq!(event["data"].as_object().unwrap().len(), 1);
                    return Some(event["seq"].as_u64().unwrap());
                }
            }
            after = value["next"].as_u64().unwrap();
        }
        None
    }

    fn save(
        store: &PreferencesStore,
        change: impl FnOnce(&mut msime_client_core::preferences::Preferences),
    ) {
        let current = store.load().unwrap();
        let mut preferences = current.preferences;
        change(&mut preferences);
        store.save(current.revision, preferences).unwrap();
    }

    fn quick_sources(configure_global_voice: Option<ConfigureGlobalVoice>) -> Sources {
        Sources {
            interval: Duration::from_millis(20),
            #[cfg(target_os = "macos")]
            pasteboard: fake_pasteboard::read,
            configure_global_voice,
        }
    }

    #[cfg(target_os = "macos")]
    mod fake_pasteboard {
        use super::*;

        static STATE: Mutex<(i64, Option<String>)> = Mutex::new((0, None));

        pub(super) fn read(include_text: bool) -> Option<ClipboardSnapshot> {
            let state = STATE.lock().unwrap_or_else(PoisonError::into_inner);
            Some(ClipboardSnapshot {
                change_count: state.0,
                text: if include_text { state.1.clone() } else { None },
            })
        }

        pub(super) fn copy(text: &str) {
            let mut state = STATE.lock().unwrap_or_else(PoisonError::into_inner);
            state.0 += 1;
            state.1 = Some(text.to_owned());
        }
    }

    #[cfg(target_os = "macos")]
    fn entries(directory: &Path) -> Vec<String> {
        let mut history =
            ClipboardHistoryStore::open_with_limit(directory.join(CLIPBOARD_HISTORY_FILE), 1000);
        history.load().unwrap();
        history
            .entries()
            .iter()
            .map(|entry| entry.text.clone())
            .collect()
    }

    fn wait_until(mut done: impl FnMut() -> bool) -> bool {
        let deadline = Instant::now() + Duration::from_secs(10);
        while Instant::now() < deadline {
            if done() {
                return true;
            }
            std::thread::sleep(Duration::from_millis(10));
        }
        done()
    }

    #[test]
    fn monitor_start_and_stop_through_the_dispatcher() {
        let _exclusive = exclusive();
        let root = tempfile::tempdir().unwrap();
        let directory = root.path().to_path_buf();
        let started = call(
            "desktop.monitor_start",
            json!({"preferences_directory": directory.to_string_lossy()}),
        );
        assert_eq!(started["ok"], true, "{started}");
        assert_eq!(
            started["value"]["preferences_directory"],
            directory.to_string_lossy().as_ref()
        );
        assert_eq!(started["value"]["global_voice"], false);
        // The first round reports the history it has not seen yet.
        assert!(wait_for_history_event(&directory, 0).is_some());

        let again = call(
            "desktop.monitor_start",
            json!({"preferences_directory": directory.to_string_lossy()}),
        );
        assert_eq!(again, started);
        assert_eq!(
            call("desktop.monitor_stop", Value::Null)["value"]["stopped"],
            true
        );
        assert_eq!(
            call("desktop.monitor_stop", json!({}))["value"]["stopped"],
            false
        );
    }

    #[test]
    fn monitor_start_refuses_what_it_cannot_serve() {
        let _exclusive = exclusive();
        for params in [
            json!({"preferences_directory": "relative/state"}),
            json!({"preferences_directory": 3}),
            json!({"unknown": true}),
            json!([]),
        ] {
            let answer = call("desktop.monitor_start", params.clone());
            assert_eq!(answer["error"], "dispatch_invalid_params", "{params}");
        }
        assert_eq!(
            call("desktop.monitor_stop", json!({"unexpected": 1}))["error"],
            "dispatch_invalid_params"
        );
        // Without params the monitor resolves the user's real directories, which no test may touch, so only the resolution failure before init is checked here.
        assert!(running().is_none());
    }

    #[test]
    fn monitor_restarts_for_another_directory() {
        let _exclusive = exclusive();
        let first = tempfile::tempdir().unwrap();
        let second = tempfile::tempdir().unwrap();
        start(first.path().to_path_buf(), quick_sources(None)).unwrap();
        let answer = start(second.path().to_path_buf(), quick_sources(None)).unwrap();
        assert_eq!(
            answer["preferences_directory"],
            second.path().to_string_lossy().as_ref()
        );
        assert_eq!(
            running().as_ref().unwrap().directory,
            second.path().to_path_buf()
        );
        assert!(wait_for_history_event(second.path(), 0).is_some());
        assert_eq!(
            call("desktop.monitor_stop", Value::Null)["value"]["stopped"],
            true
        );
    }

    #[test]
    fn monitor_reports_history_written_by_others_and_switching_it_off() {
        let root = tempfile::tempdir().unwrap();
        let directory = root.path().to_path_buf();
        let store = PreferencesStore::new(&directory);
        save(&store, |preferences| preferences.clipboard_history = true);
        let monitor = spawn(directory.clone(), quick_sources(None)).unwrap();
        let after = wait_for_history_event(&directory, 0).unwrap();
        // The input method host captured a copy into the shared history.
        assert!(store
            .capture_clipboard_text("synthetic-host-capture".into())
            .unwrap());
        let after = wait_for_history_event(&directory, after).unwrap();
        save(&store, |preferences| preferences.clipboard_history = false);
        assert!(wait_for_history_event(&directory, after).is_some());
        monitor.stop();
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn monitor_records_pasteboard_copies_within_the_limit_only_while_on() {
        let root = tempfile::tempdir().unwrap();
        let directory = root.path().to_path_buf();
        let store = PreferencesStore::new(&directory);
        fake_pasteboard::copy("synthetic-before-start");
        save(&store, |preferences| {
            preferences.clipboard_history = true;
            preferences.clipboard_history_limit = 50;
        });
        let monitor = spawn(directory.clone(), quick_sources(None)).unwrap();
        std::thread::sleep(Duration::from_millis(100));
        assert!(
            entries(&directory).is_empty(),
            "a copy made before the monitor started is not news"
        );

        fake_pasteboard::copy("synthetic-copy");
        assert!(wait_until(|| entries(&directory) == ["synthetic-copy"]));

        for index in 0..55 {
            fake_pasteboard::copy(&format!("synthetic-copy-{index}"));
            let expected = format!("synthetic-copy-{index}");
            assert!(wait_until(|| entries(&directory).first() == Some(&expected)));
        }
        let kept = entries(&directory);
        assert_eq!(kept.len(), 50);
        assert_eq!(kept[0], "synthetic-copy-54");

        save(&store, |preferences| preferences.clipboard_history = false);
        std::thread::sleep(Duration::from_millis(100));
        fake_pasteboard::copy("synthetic-while-off");
        std::thread::sleep(Duration::from_millis(200));
        assert!(!entries(&directory)
            .iter()
            .any(|text| text == "synthetic-while-off"));
        monitor.stop();
    }

    #[test]
    fn monitor_configures_global_voice_when_the_voice_preferences_change() {
        let root = tempfile::tempdir().unwrap();
        let directory = root.path().to_path_buf();
        let store = PreferencesStore::new(&directory);
        let calls = Arc::new(Mutex::new(Vec::new()));
        let recorded = Arc::clone(&calls);
        let configure: ConfigureGlobalVoice = Arc::new(move |enabled| {
            recorded.lock().unwrap().push(enabled);
            Ok(())
        });
        let monitor = spawn(directory.clone(), quick_sources(Some(configure))).unwrap();
        assert!(monitor.global_voice);
        std::thread::sleep(Duration::from_millis(100));
        assert!(
            calls.lock().unwrap().is_empty(),
            "a first look that finds it off leaves the system alone"
        );

        save(&store, |preferences| preferences.voice_input.enabled = true);
        std::thread::sleep(Duration::from_millis(100));
        assert!(calls.lock().unwrap().is_empty());
        save(&store, |preferences| {
            preferences.voice_input.hotkey_global = true
        });
        assert!(wait_until(|| *calls.lock().unwrap() == [true]));
        save(&store, |preferences| {
            preferences.voice_input.enabled = false
        });
        assert!(wait_until(|| *calls.lock().unwrap() == [true, false]));
        monitor.stop();
    }

    #[test]
    fn monitor_without_global_voice_never_configures() {
        let root = tempfile::tempdir().unwrap();
        let directory = root.path().to_path_buf();
        let store = PreferencesStore::new(&directory);
        save(&store, |preferences| {
            preferences.voice_input.enabled = true;
            preferences.voice_input.hotkey_global = true;
        });
        let monitor = spawn(directory.clone(), quick_sources(None)).unwrap();
        assert!(!monitor.global_voice);
        monitor.stop();
        // An explicit directory never manages the installed host, and a test binary is no packaged app.
        assert!(global_voice_configuration(true).is_none());
        assert!(global_voice_configuration(false).is_none());
    }

    #[cfg(target_os = "macos")]
    mod owner {
        use super::super::macos_owner::{is_packaged_executable, owned_identity};
        use crate::HostParams;
        use msime_client_core::edition::Edition;
        use msime_client_core::host_surface::HostPlatform;
        use std::ffi::OsString;
        use std::path::{Path, PathBuf};

        const HOME: &str = "/Users/someone";
        const PACKAGED: &str =
            "/Applications/MSIME Settings.app/Contents/MacOS/msime-settings-nsgo";

        fn locator() -> PathBuf {
            Path::new(HOME)
                .join("Library/Application Support")
                .join(&Edition::full().macos().unwrap().settings_bundle_id)
                .join("runtime-options.json")
        }

        fn params(options: Option<PathBuf>) -> HostParams {
            HostParams {
                platform: HostPlatform::Macos,
                edition: Some(Edition::full()),
                host_options_path: options,
            }
        }

        fn env_with(pairs: Vec<(&'static str, OsString)>) -> impl Fn(&str) -> Option<OsString> {
            move |key| {
                pairs
                    .iter()
                    .find(|(name, _)| *name == key)
                    .map(|(_, value)| value.clone())
            }
        }

        fn launched_from_the_input_method() -> Vec<(&'static str, OsString)> {
            vec![
                ("HOME", OsString::from(HOME)),
                ("MSIME_CLIENT_HOST_OPTIONS", locator().into_os_string()),
            ]
        }

        #[test]
        fn monitor_owns_the_installed_host_only_for_a_packaged_standard_launch() {
            let env = env_with(launched_from_the_input_method());
            let identity =
                owned_identity(&params(Some(locator())), &env, Some(Path::new(PACKAGED)));
            assert_eq!(identity, Edition::full().macos());
            // No HostOptions at all resolves the same standard locator.
            let bare = env_with(vec![("HOME", OsString::from(HOME))]);
            assert!(owned_identity(&params(None), &bare, Some(Path::new(PACKAGED))).is_some());
        }

        #[test]
        fn monitor_never_owns_the_installed_host_for_isolated_runs() {
            let env = env_with(launched_from_the_input_method());
            let standard = params(Some(locator()));
            for executable in [
                None,
                Some("/work/target/debug/msime-host-bridge"),
                Some("/work/target/debug/deps/msime_settings_host-0123"),
                Some("/work/out/MSIME.app/Contents/Resources/msime-settings-nsgo"),
            ] {
                assert!(
                    owned_identity(&standard, &env, executable.map(Path::new)).is_none(),
                    "{executable:?}"
                );
            }
            let other = PathBuf::from("/work/dev/runtime-options.json");
            assert!(owned_identity(
                &params(Some(other.clone())),
                &env,
                Some(Path::new(PACKAGED))
            )
            .is_none());
            let mut overridden = launched_from_the_input_method();
            overridden[1].1 = other.into_os_string();
            assert!(
                owned_identity(&standard, &env_with(overridden), Some(Path::new(PACKAGED)))
                    .is_none()
            );
            for variable in ["MSIME_IBUS_OPTIONS", "MSIME_CLIENT_STATE_DIR"] {
                let mut pairs = launched_from_the_input_method();
                pairs.push((variable, OsString::from("/work/dev")));
                assert!(
                    owned_identity(&standard, &env_with(pairs), Some(Path::new(PACKAGED)))
                        .is_none(),
                    "{variable}"
                );
            }
            let relative_home = env_with(vec![("HOME", OsString::from("relative"))]);
            assert!(
                owned_identity(&params(None), &relative_home, Some(Path::new(PACKAGED))).is_none()
            );
            assert!(owned_identity(
                &params(None),
                &env_with(Vec::new()),
                Some(Path::new(PACKAGED))
            )
            .is_none());
        }

        #[test]
        fn monitor_recognizes_packaged_executables() {
            assert!(is_packaged_executable(Path::new(PACKAGED)));
            assert!(!is_packaged_executable(Path::new(
                "/Applications/MSIME Settings.app/Contents/Frameworks/x"
            )));
            assert!(!is_packaged_executable(Path::new(
                "/Applications/Contents/MacOS/x"
            )));
            assert!(!is_packaged_executable(Path::new("x")));
        }
    }
}
