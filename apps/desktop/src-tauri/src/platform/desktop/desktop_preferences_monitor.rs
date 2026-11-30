//! The Tauri shell's side of the desktop preferences monitor: the polling itself lives in `msime_client_services::desktop_monitor`, which the settings host of the NSGo settings app runs too; this module turns what it finds into the shell's `clipboard-history-changed` and `preferences-changed` events.

use msime_client_core::clipboard::ClipboardHistoryStore;
use msime_client_core::preferences::PreferencesStore;
use msime_client_services::desktop_monitor;
#[cfg(target_os = "linux")]
use std::path::Path;
use std::sync::Mutex;
#[cfg(target_os = "linux")]
use std::time::Duration;
use tauri::{AppHandle, Emitter, Runtime};

#[cfg(target_os = "macos")]
pub(crate) fn record_macos_clipboard_change(
    snapshot: msime_host_macos::ClipboardSnapshot,
    last_change_count: &mut Option<i64>,
    enabled: bool,
    preferences: &PreferencesStore,
    history: &Mutex<ClipboardHistoryStore>,
) {
    desktop_monitor::record_clipboard_change(
        desktop_monitor::ClipboardSnapshot {
            change_count: snapshot.change_count,
            text: snapshot.text,
        },
        last_change_count,
        enabled,
        preferences,
        history,
    );
}

/// See `msime_client_services::desktop_monitor::wait_for_filesystem_change`.
#[cfg(target_os = "linux")]
pub(crate) fn wait_for_filesystem_change(path: &Path, timeout: Duration) -> bool {
    desktop_monitor::wait_for_filesystem_change(path, timeout)
}

/// One shared polling state for all desktop shells. Input capture remains in the host.
pub(crate) struct Monitor(desktop_monitor::Monitor);

impl Monitor {
    pub(crate) fn new(store: &PreferencesStore) -> Self {
        Self(desktop_monitor::Monitor::new(store))
    }

    #[cfg(target_os = "macos")]
    pub(crate) fn manage_installed_voice_host(&mut self, managed: bool) {
        if managed {
            self.0.manage_global_voice(
                crate::platform::macos::macos_input_source::configure_global_voice,
            );
        }
    }

    pub(crate) fn poll<R: Runtime>(
        &mut self,
        app: &AppHandle<R>,
        store: &PreferencesStore,
        history: &Mutex<ClipboardHistoryStore>,
    ) {
        let Some(changes) = self.0.poll(store, history) else {
            return;
        };
        if let Some(category) = changes.global_voice_error {
            eprintln!("MSIME global voice setup: {category}");
        }
        if changes.clipboard_history_changed {
            // Clipboard contents never cross the event channel.
            let _ = app.emit("clipboard-history-changed", ());
        }
        if changes.preferences_changed {
            let _ = app.emit("preferences-changed", changes.snapshot);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::Value;
    use std::sync::mpsc;
    use tauri::Listener;

    #[test]
    fn external_preferences_notify_once_and_corrupt_files_preserve_the_last_revision() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let writer = PreferencesStore::new(root.path());
        let history = Mutex::new(ClipboardHistoryStore::open(
            root.path().join("clipboard_history.json"),
        ));
        let app = tauri::test::mock_builder()
            .build(tauri::test::mock_context(tauri::test::noop_assets()))
            .unwrap();
        let (send, received) = mpsc::channel::<Value>();
        app.listen("preferences-changed", move |event| {
            send.send(serde_json::from_str(event.payload()).unwrap())
                .unwrap();
        });
        let mut monitor = Monitor::new(&store);
        monitor.poll(app.handle(), &store, &history);
        assert!(received.try_recv().is_err());
        let initial = writer.load().unwrap();
        let mut preferences = initial.preferences;
        preferences.candidate_page_size = 7;
        let saved = writer.save(initial.revision, preferences).unwrap();
        monitor.poll(app.handle(), &store, &history);
        let event = received.try_recv().unwrap();
        assert_eq!(event["revision"], saved.revision);
        assert_eq!(event["preferences"]["candidate_page_size"], 7);
        monitor.poll(app.handle(), &store, &history);
        assert!(received.try_recv().is_err());

        let path = root.path().join("preferences.json");
        let valid = std::fs::read(&path).unwrap();
        std::fs::write(&path, "synthetic-corrupt-preferences").unwrap();
        monitor.poll(app.handle(), &store, &history);
        assert!(received.try_recv().is_err());
        assert_eq!(monitor.0.revision(), Some(saved.revision));
        assert_eq!(
            std::fs::read_to_string(&path).unwrap(),
            "synthetic-corrupt-preferences"
        );
        std::fs::write(&path, valid).unwrap();
        let mut preferences = saved.preferences;
        preferences.candidate_page_size = 9;
        let repaired = writer.save(saved.revision, preferences).unwrap();
        monitor.poll(app.handle(), &store, &history);
        assert_eq!(received.try_recv().unwrap()["revision"], repaired.revision);
    }

    #[test]
    fn native_clipboard_changes_only_emit_invalidation_and_disable_clears_cached_text() {
        let root = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(root.path());
        let initial = store.load().unwrap();
        let mut preferences = initial.preferences;
        preferences.clipboard_history = true;
        let enabled = store.save(initial.revision, preferences).unwrap();
        let path = root.path().join("clipboard_history.json");
        let history = Mutex::new(ClipboardHistoryStore::open(&path));
        let app = tauri::test::mock_builder()
            .build(tauri::test::mock_context(tauri::test::noop_assets()))
            .unwrap();
        let (send, received) = mpsc::channel::<Value>();
        app.listen("clipboard-history-changed", move |event| {
            send.send(serde_json::from_str(event.payload()).unwrap())
                .unwrap();
        });
        let mut monitor = Monitor::new(&store);
        monitor.poll(app.handle(), &store, &history);
        assert_eq!(received.try_recv().unwrap(), Value::Null);
        assert!(store
            .capture_clipboard_text("synthetic-clipboard-text".into())
            .unwrap());
        monitor.poll(app.handle(), &store, &history);
        assert_eq!(received.try_recv().unwrap(), Value::Null);
        assert_eq!(monitor.0.history().unwrap().len(), 1);
        assert_eq!(
            monitor.0.history().unwrap()[0].text,
            "synthetic-clipboard-text"
        );
        monitor.poll(app.handle(), &store, &history);
        assert!(received.try_recv().is_err());
        std::fs::write(&path, "synthetic-corrupt-history").unwrap();
        monitor.poll(app.handle(), &store, &history);
        assert!(received.try_recv().is_err());
        let mut preferences = enabled.preferences;
        preferences.clipboard_history = false;
        store.save(enabled.revision, preferences).unwrap();
        monitor.poll(app.handle(), &store, &history);
        assert_eq!(received.try_recv().unwrap(), Value::Null);
        assert!(monitor.0.history().unwrap().is_empty());
    }
}
