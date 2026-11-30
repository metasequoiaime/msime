//! macOS: the dictionary methods that write wake the input method as soon as the quiesce lease is up.
//!
//! `dictionary.settings` and `dictionary.sync` (host-api `dispatch/ext/dictionary.rs`) already write the quiesce lease beside the dictionary lock before an edit, an import, a reset or an interactive sync, and wait until the input hosts have let go. The IMK process notices the lease on its own timer; the Tauri settings shell also told it at once over a distributed notification (`msime_host_macos::quiesce_input_sessions`) when the lease first went up, so a write does not wait for that timer. These overrides do the same, with the same params, answers and codes as the host-api methods they replace. Posting the notification needs no main thread.

use crate::registry::register_desktop;
use msime_host_api::dispatch::{
    dictionary_settings_announcing, dictionary_sync_announcing, Flags, Method, Origin, Request,
    DICTIONARY_SETTINGS_ARGS, DICTIONARY_SYNC_ARGS,
};

/// Wake IMK: called once the lease is written, never before, since IMK only lets go while a live lease asks it to.
fn wake_input_method() {
    msime_host_macos::quiesce_input_sessions();
}

fn settings(request: &Request<'_>) -> String {
    dictionary_settings_announcing(request, wake_input_method)
}

fn sync(request: &Request<'_>) -> String {
    dictionary_sync_announcing(request, wake_input_method)
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    register_desktop(
        Method::new(
            "dictionary.settings",
            Origin::SettingsHost,
            Flags::JOB_ALLOWED,
            settings,
        )
        .with_args(DICTIONARY_SETTINGS_ARGS),
    );
    register_desktop(
        Method::new(
            "dictionary.sync",
            Origin::SettingsHost,
            Flags::JOB_ALLOWED,
            sync,
        )
        .with_args(DICTIONARY_SYNC_ARGS),
    );
}

#[cfg(test)]
mod tests {
    use msime_host_api::dispatch::call;
    use serde_json::{json, Value};

    fn answer(method: &str, params: Value) -> Value {
        serde_json::from_str(&call(method, params.to_string().as_bytes())).expect("envelope")
    }

    #[test]
    fn the_overrides_answer_as_the_methods_they_replace() {
        crate::registry::register_all();
        let state = tempfile::tempdir().unwrap();
        let missing = state.path().join("missing.json");
        // Read actions need no release, so nothing is announced; the answer is the host-api method's.
        let listed = answer(
            "dictionary.settings",
            json!({"host_options": missing.to_str().unwrap(), "action": {"operation": "list", "offset": 0, "limit": 100}}),
        );
        assert_eq!(listed["error"], "storage", "{listed}");
        let relative = answer(
            "dictionary.settings",
            json!({"host_options": "relative.json", "action": {"operation": "list"}}),
        );
        assert_eq!(relative["error"], "dispatch_invalid_params", "{relative}");
        let status = answer(
            "dictionary.sync",
            json!({"host_options": missing.to_str().unwrap(), "account_directory": state.path().to_str().unwrap(), "action": {"operation": "status"}}),
        );
        assert_eq!(status["error"], "storage", "{status}");
        let described: Value = answer("dispatch.describe", Value::Null);
        let methods = described["value"]["methods"].as_array().unwrap();
        for name in ["dictionary.settings", "dictionary.sync"] {
            let method = methods.iter().find(|m| m["name"] == name).unwrap();
            assert_eq!(method["job"], "allowed", "{name}");
            assert_eq!(
                method["args"][0],
                json!({"name": "host_options", "enc": "text"})
            );
        }
    }
}
