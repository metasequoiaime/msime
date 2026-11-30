//! macOS: turning typing statistics on or off reaches the running input method at once.
//!
//! The IMK process reads the statistics switch only when an input session activates; later changes arrive over a distributed notification (InputController.mm `typingStatisticsEnabledChanged:`). The Tauri command `set_typing_statistics_enabled` (apps/desktop/src-tauri/src/lib.rs) posted it after every successful `set_enabled`, and this post hook on the `typing_statistics` export does the same, so switching the statistics off stops the recording in the input method that is typing now, not at its next activation. The answer of the export is passed on unchanged.
//!
//! Only a settings app running from an application bundle posts it: the notification goes to the input method the user has installed and is typing with, so `cargo test` binaries and `msime-host-bridge`, which drive the export over temporary directories, must never change that input method's switch.

use msime_client_core::edition::Edition;
use msime_host_api::dispatch::{self, Request};
use serde::Deserialize;
use serde_json::Value;
use std::path::Path;
use std::sync::{PoisonError, RwLock};

/// The export the hook follows.
const METHOD: &str = "typing_statistics";

/// What tells the input method: `None` in a process that must not reach it.
static NOTIFIER: RwLock<Option<fn(bool)>> = RwLock::new(None);

fn set_notifier(notifier: Option<fn(bool)>) {
    *NOTIFIER.write().unwrap_or_else(PoisonError::into_inner) = notifier;
}

fn notifier() -> Option<fn(bool)> {
    *NOTIFIER.read().unwrap_or_else(PoisonError::into_inner)
}

/// Post the notification for the edition init named, else the one the running bundle declares, as the Tauri shell does; nothing when neither is known.
fn notify_input_method(enabled: bool) {
    let edition = crate::host_params()
        .and_then(|params| params.edition)
        .or_else(|| Edition::of_macos_bundle().ok());
    if let Some(edition) = edition {
        msime_host_macos::notify_typing_statistics_enabled_for(edition, enabled);
    }
}

/// Whether `executable` is the main executable of an application bundle (`<name>.app/Contents/MacOS/<executable>`).
fn is_bundle_executable(executable: &Path) -> bool {
    let Some(macos) = executable.parent() else {
        return false;
    };
    let Some(contents) = macos.parent() else {
        return false;
    };
    macos.file_name().is_some_and(|name| name == "MacOS")
        && contents.file_name().is_some_and(|name| name == "Contents")
        && contents
            .parent()
            .and_then(Path::extension)
            .is_some_and(|extension| extension == "app")
}

fn running_from_app_bundle() -> bool {
    std::env::current_exe()
        .map(|executable| std::fs::canonicalize(&executable).unwrap_or(executable))
        .is_ok_and(|executable| is_bundle_executable(&executable))
}

#[derive(Deserialize)]
struct Params {
    action: Action,
}

#[derive(Deserialize)]
struct Action {
    operation: String,
    #[serde(default)]
    enabled: Option<bool>,
}

/// The switch a call set, when it was a `set_enabled` the export carried out.
fn switched(params: &[u8], envelope: &str) -> Option<bool> {
    let params: Params = serde_json::from_slice(params).ok()?;
    if params.action.operation != "set_enabled" {
        return None;
    }
    let answer: Value = serde_json::from_str(envelope).ok()?;
    if answer.get("ok") != Some(&Value::Bool(true)) {
        return None;
    }
    params.action.enabled
}

fn after_typing_statistics(request: &Request<'_>, envelope: String) -> String {
    if let (Some(enabled), Some(notify)) = (switched(request.params, &envelope), notifier()) {
        notify(enabled);
    }
    envelope
}

/// Install the hook. Runs once, from `registry::register_all`.
pub(crate) fn register() {
    if running_from_app_bundle() {
        set_notifier(Some(notify_input_method));
    }
    dispatch::add_post_hook(METHOD, after_typing_statistics);
}

#[cfg(test)]
mod tests {
    use super::*;
    use msime_host_api::dispatch::call;
    use serde_json::json;
    use std::sync::Mutex;

    static POSTED: Mutex<Vec<bool>> = Mutex::new(Vec::new());

    fn record(enabled: bool) {
        POSTED
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .push(enabled);
    }

    fn posted() -> Vec<bool> {
        std::mem::take(&mut *POSTED.lock().unwrap_or_else(PoisonError::into_inner))
    }

    fn statistics(directory: &str, action: Value) -> Value {
        let params = json!({"directory": directory, "status": true, "action": action});
        serde_json::from_str(&call(METHOD, params.to_string().as_bytes())).expect("envelope")
    }

    #[test]
    fn a_test_process_never_reaches_the_installed_input_method() {
        let executable = std::env::current_exe().unwrap();
        assert!(!is_bundle_executable(&executable), "{executable:?}");
        assert!(is_bundle_executable(Path::new(
            "/Applications/MSIME Settings.app/Contents/MacOS/MSIME Settings"
        )));
        assert!(!is_bundle_executable(Path::new(
            "/work/target/debug/msime-host-bridge"
        )));
        assert!(!is_bundle_executable(Path::new(
            "/work/Tool.bundle/Contents/MacOS/tool"
        )));
    }

    #[test]
    fn switching_the_statistics_tells_the_input_method() {
        crate::registry::register_all();
        assert!(
            notifier().is_none(),
            "a test binary installed the real notifier"
        );
        set_notifier(Some(record));
        let state = tempfile::tempdir().unwrap();
        let directory = state.path().to_str().unwrap();

        let off = statistics(
            directory,
            json!({"operation": "set_enabled", "enabled": false}),
        );
        assert_eq!(off["ok"], true, "{off}");
        assert_eq!(off["value"]["statistics"]["enabled"], false, "{off}");
        let on = statistics(
            directory,
            json!({"operation": "set_enabled", "enabled": true}),
        );
        assert_eq!(on["ok"], true, "{on}");
        assert_eq!(posted(), vec![false, true]);

        // Reads and other writes leave the input method alone.
        assert_eq!(
            statistics(directory, json!({"operation": "load"}))["ok"],
            true
        );
        assert_eq!(
            statistics(directory, json!({"operation": "reset"}))["ok"],
            true
        );
        assert_eq!(posted(), Vec::<bool>::new());

        // A switch the export refused is not announced.
        let refused = statistics(
            "relative",
            json!({"operation": "set_enabled", "enabled": false}),
        );
        assert_eq!(refused["ok"], false, "{refused}");
        assert_eq!(posted(), Vec::<bool>::new());
        set_notifier(None);
    }
}
