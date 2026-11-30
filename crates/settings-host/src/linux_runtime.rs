//! Linux runtime options methods (`linux.*`) and the post hooks that keep `runtime-options.json` in step with saved preferences.
//!
//! The IBus and Fcitx5 hosts read the preferences and the installed skin catalog only from the runtime options document, so every method of this process that writes either republishes it, as the Tauri shell did after the same writes (`sync_runtime_options`, `publish_candidate_skin_catalog`). The file work is `msime_client_services::linux_runtime_options`, which the Tauri shell calls too.
//!
//! - `settings.save_preferences` is [`save_preferences`]: the save, the publish, and the rollback of a save whose document the hosts could not read (`runtime_options_too_large`), in the Tauri order.
//! - Post hooks publish the preferences `save_preferences`, `restore_default_preferences`, `import_settings`, `recover_preferences`, `repair_preferences` and `account` `preferences_apply` wrote; a publish that fails turns the call's answer into its error (`storage` or `runtime_options_too_large`), as the Tauri commands answered. A repair that leaves clipboard history off clears the stored history, as the Tauri `recover_preferences` did.
//! - Post hooks republish the skin catalog after `skin_import`, `skin_delete`, `community_skin_install`, `candidate_skin_editor` `create`, the `community` operations that change installed skins (`candidate_skin_install`, `candidate_skin_add_preview`, `candidate_skin_add_license`, `candidate_skin_sync`) and the `skin.catalog` rescan, as the Tauri shell rescanned after each.
//!
//! Only writes to this process's own preferences directory (`settings.host_paths`) are published, into the runtime options the Tauri shell wrote: `MSIME_IBUS_OPTIONS`, else the HostOptions document init was given, else, when no `MSIME_CLIENT_STATE_DIR` replaces the state directory, the document the Tauri shell finds by itself. A preferences directory of someone else's (a test's, or a page's explicit one) is not what the hosts run with.

use crate::settings::HostPaths;
use crate::HostParams;
use msime_client_core::preferences::{Preferences, PreferencesError, PreferencesStore};
use msime_client_services::linux_runtime_options::{
    self as runtime_options, RuntimeOptionsError, SyncedSaveError,
};
use msime_client_services::skin::catalog;
use msime_host_api::dispatch::{self, envelope_err, envelope_ok, Request, U53};
use serde::Deserialize;
use serde_json::Value;
use std::ffi::OsString;
use std::path::{Path, PathBuf};
use std::sync::{Mutex, PoisonError};

/// The largest preferences snapshot a save accepts, as `msime_client_save_preferences` accepts.
const MAX_SNAPSHOT_BYTES: usize = 1 << 20;
/// Longest directory accepted, as the exports accept.
const MAX_PATH_BYTES: usize = 16_384;

/// One writer of the runtime options at a time in this process: jobs run on several workers, and each publish rewrites the whole document.
static PUBLISHING: Mutex<()> = Mutex::new(());

/// Register this module's post hooks.
pub(crate) fn register() {
    for method in [
        "save_preferences",
        "restore_default_preferences",
        "import_settings",
        "account",
    ] {
        dispatch::add_post_hook(method, publish_written_snapshot);
    }
    for method in ["recover_preferences", "repair_preferences"] {
        dispatch::add_post_hook(method, publish_recovered_snapshot);
    }
    for method in [
        "skin_import",
        "skin_delete",
        "community_skin_install",
        "candidate_skin_editor",
        "community",
        "skin.catalog",
    ] {
        dispatch::add_post_hook(method, republish_skin_catalog);
    }
}

/// Where this process publishes: the runtime options file, the preferences directory whose saves it carries, and the skins directory whose catalog goes beside them.
#[derive(Debug, PartialEq, Eq)]
struct Target {
    options: PathBuf,
    preferences_directory: PathBuf,
    skins: PathBuf,
}

/// The target for params and host paths, with the process environment behind env; `None` when there is no runtime options file to publish into.
fn target_for(
    params: &HostParams,
    paths: &HostPaths,
    env: &dyn Fn(&str) -> Option<OsString>,
) -> Option<Target> {
    let state_override = env("MSIME_CLIENT_STATE_DIR").is_some_and(|value| !value.is_empty());
    let options = env("MSIME_IBUS_OPTIONS")
        .map(PathBuf::from)
        .filter(|path| path.is_absolute())
        .or_else(|| params.host_options_path.clone())
        .or_else(|| {
            // Without a named document the Tauri shell publishes into the one it found by itself; a state directory of its own (a development or test launch) must not publish into the user's.
            (!state_override)
                .then(|| {
                    [
                        Some(paths.state_directory.join("runtime-options.json")),
                        crate::linux_shell::user_locator(params, env),
                    ]
                    .into_iter()
                    .flatten()
                    .find(|path| path.is_file())
                })
                .flatten()
        })?;
    Some(Target {
        options,
        preferences_directory: paths.preferences_directory.clone(),
        skins: paths.state_directory.join("skins"),
    })
}

/// This process's target, when init has run and its host paths resolve.
fn target() -> Option<Target> {
    let params = crate::host_params()?;
    let env = |key: &str| std::env::var_os(key);
    let paths = crate::linux_shell::host_paths(&params, &env).ok()?;
    target_for(&params, &paths, &env)
}

/// The target when `directory` is its preferences directory.
fn target_of(directory: &Path) -> Option<Target> {
    target().filter(|target| target.preferences_directory == directory)
}

/// Publish preferences into the target's runtime options, with the catalog of its skins directory.
fn publish(target: &Target, preferences: &Preferences) -> Result<(), RuntimeOptionsError> {
    let _writing = PUBLISHING.lock().unwrap_or_else(PoisonError::into_inner);
    let catalog = catalog::scan(&target.skins);
    runtime_options::sync(
        &target.options,
        Some((&target.skins, &catalog)),
        preferences,
    )
    .map(|_| ())
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct SaveParams {
    directory: String,
    expected_revision: U53,
    snapshot: Value,
}

/// The snapshot `save_preferences` takes: strict, as `msime_client_save_preferences` parses it.
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Submitted {
    format_version: u32,
    #[allow(dead_code)]
    revision: u64,
    preferences: Value,
}

fn failure(message: impl AsRef<str>) -> String {
    envelope_err(message.as_ref(), Value::Null)
}

/// The submitted preferences, or the envelope `msime_client_save_preferences` answers for them.
fn submitted_preferences(snapshot: Value) -> Result<Preferences, String> {
    if !serde_json::to_vec(&snapshot).is_ok_and(|bytes| bytes.len() <= MAX_SNAPSHOT_BYTES) {
        return Err(failure("invalid preferences save buffer"));
    }
    let snapshot: Submitted =
        serde_json::from_value(snapshot).map_err(|_| failure("invalid preferences snapshot"))?;
    if snapshot.format_version != 1 {
        return Err(failure("unsupported preferences format"));
    }
    Preferences::from_submission(snapshot.preferences).map_err(|error| match error {
        PreferencesError::Json(_) => failure("invalid preferences snapshot"),
        other => failure(other.to_string()),
    })
}

/// `settings.save_preferences {directory, expected_revision, snapshot}` on Linux: `save_preferences`, then the preferences go to the runtime options the hosts read, before a disabled clipboard history is cleared. A document the hosts could not read rolls the save back and answers `runtime_options_too_large`; any other publish failure answers `storage` with the save kept, as the Tauri settings save did. A save to a directory other than this process's preferences is `save_preferences` itself.
pub(crate) fn save_preferences(request: &Request<'_>) -> String {
    let Ok(params) = request.parse::<SaveParams>() else {
        return dispatch::call("save_preferences", request.params);
    };
    let directory = Path::new(&params.directory);
    let target = (params.directory.len() <= MAX_PATH_BYTES && directory.is_absolute())
        .then(|| target_of(directory))
        .flatten();
    let Some(target) = target else {
        return dispatch::call("save_preferences", request.params);
    };
    save_to(&target, params.expected_revision.0, params.snapshot)
}

fn save_to(target: &Target, expected_revision: u64, snapshot: Value) -> String {
    let preferences = match submitted_preferences(snapshot) {
        Ok(preferences) => preferences,
        Err(envelope) => return envelope,
    };
    let store = PreferencesStore::new(&target.preferences_directory);
    match runtime_options::save_synced(&store, expected_revision, preferences, |saved| {
        publish(target, saved)
    }) {
        Ok(snapshot) => match serde_json::to_value(snapshot) {
            Ok(value) => envelope_ok(value),
            Err(error) => failure(error.to_string()),
        },
        Err(SyncedSaveError::Preferences(error)) => failure(error.to_string()),
        Err(SyncedSaveError::RuntimeOptions(error)) => failure(error.code()),
    }
}

/// The value of a successful envelope, `None` for a failure.
fn ok_value(envelope: &str) -> Option<Value> {
    let mut envelope: Value = serde_json::from_str(envelope).ok()?;
    (envelope["ok"] == Value::Bool(true)).then(|| envelope["value"].take())
}

/// The preferences directory a preference-writing call wrote: `directory` of the save, restore and import params, the string params of the repairs, `action.preferences_directory` of `account` `preferences_apply`. `None` for an `account` call that writes no preferences.
fn written_directory(method: &str, params: &Value) -> Option<PathBuf> {
    let directory = match method {
        "account" => {
            let action = params.get("action")?;
            if action.get("operation")?.as_str()? != "preferences_apply" {
                return None;
            }
            action.get("preferences_directory")?
        }
        "recover_preferences" | "repair_preferences" => params,
        _ => params.get("directory")?,
    }
    .as_str()?;
    (directory.len() <= MAX_PATH_BYTES && Path::new(directory).is_absolute())
        .then(|| PathBuf::from(directory))
}

/// Publish the preferences of a snapshot value, and answer with envelope, or with the publish's error when it failed.
fn publish_snapshot(target: &Target, snapshot: Option<&Value>, envelope: String) -> String {
    let Some(preferences) = snapshot
        .and_then(|snapshot| snapshot.get("preferences"))
        .and_then(|preferences| serde_json::from_value::<Preferences>(preferences.clone()).ok())
    else {
        return envelope;
    };
    match publish(target, &preferences) {
        Ok(()) => envelope,
        Err(error) => failure(error.code()),
    }
}

/// Post hook of the methods whose value is the saved snapshot.
fn publish_written_snapshot(request: &Request<'_>, envelope: String) -> String {
    let Some(value) = ok_value(&envelope) else {
        return envelope;
    };
    let Ok(params) = serde_json::from_slice::<Value>(request.params) else {
        return envelope;
    };
    let Some(target) = written_directory(request.method, &params).and_then(|d| target_of(&d))
    else {
        return envelope;
    };
    publish_snapshot(&target, Some(&value), envelope)
}

/// Post hook of the repairs, whose value is `{recovered, snapshot, ...}`: publish, then clear a clipboard history the repaired document leaves off, as the Tauri `recover_preferences` did. A failed clear answers with the store's error.
fn publish_recovered_snapshot(request: &Request<'_>, envelope: String) -> String {
    let Some(value) = ok_value(&envelope) else {
        return envelope;
    };
    let Ok(params) = serde_json::from_slice::<Value>(request.params) else {
        return envelope;
    };
    let Some(target) = written_directory(request.method, &params).and_then(|d| target_of(&d))
    else {
        return envelope;
    };
    let published = publish_snapshot(&target, value.get("snapshot"), envelope);
    let history_off = value
        .pointer("/snapshot/preferences/clipboard_history")
        .and_then(Value::as_bool)
        == Some(false);
    if history_off {
        if let Err(error) =
            PreferencesStore::new(&target.preferences_directory).clear_disabled_clipboard_history()
        {
            return failure(error.to_string());
        }
    }
    published
}

/// Whether a successful call of method with params may have changed the installed skins.
fn changes_skins(method: &str, params: &Value) -> bool {
    match method {
        "candidate_skin_editor" => {
            params.get("operation").and_then(Value::as_str) == Some("create")
        }
        "community" => matches!(
            params.pointer("/action/operation").and_then(Value::as_str),
            Some(
                "candidate_skin_install"
                    | "candidate_skin_add_preview"
                    | "candidate_skin_add_license"
                    | "candidate_skin_sync"
            )
        ),
        _ => true,
    }
}

/// Post hook of the methods that change the installed skins: republish this process's skin catalog. Publishing is best effort, as the Tauri rescan's was: a damaged or unwritable runtime options file must not cost the page the answer it just got.
fn republish_skin_catalog(request: &Request<'_>, envelope: String) -> String {
    if ok_value(&envelope).is_none() {
        return envelope;
    }
    let params = serde_json::from_slice::<Value>(request.params).unwrap_or(Value::Null);
    if !changes_skins(request.method, &params) {
        return envelope;
    }
    if let Some(target) = target() {
        let _writing = PUBLISHING.lock().unwrap_or_else(PoisonError::into_inner);
        let _ = runtime_options::publish_skin_catalog(
            &target.options,
            &target.skins,
            &catalog::scan(&target.skins),
        );
    }
    envelope
}

#[cfg(test)]
mod tests {
    use super::*;
    use msime_client_core::edition::Edition;
    use msime_client_core::host_surface::HostPlatform;
    use serde_json::json;
    use std::collections::HashMap;

    fn env(vars: &[(&str, &Path)]) -> impl Fn(&str) -> Option<OsString> {
        let vars: HashMap<String, OsString> = vars
            .iter()
            .map(|(key, value)| ((*key).to_owned(), value.as_os_str().to_owned()))
            .collect();
        move |key| vars.get(key).cloned()
    }

    fn params(host_options_path: Option<PathBuf>) -> HostParams {
        HostParams {
            platform: HostPlatform::Linux,
            edition: Some(Edition::full()),
            host_options_path,
        }
    }

    fn paths(state: &Path) -> HostPaths {
        HostPaths {
            preferences_directory: state.to_path_buf(),
            account_directory: state.to_path_buf(),
            resources: None,
            state_directory: state.to_path_buf(),
        }
    }

    fn write_skin(skins: &Path, id: &str) {
        let package = skins.join(id);
        std::fs::create_dir_all(&package).unwrap();
        std::fs::write(
            package.join("skin.toml"),
            format!("schema_version = 1\nid = '{id}'\nname = 'Sample'\nversion = '1.0'\nbase = 'paper'\n[supports]\nlayouts = ['horizontal']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n[candidate.light]\nsurface = '#fff0f5'\n"),
        )
        .unwrap();
    }

    #[test]
    fn the_target_is_the_named_runtime_options_and_never_the_users_for_a_state_override() {
        let root = tempfile::tempdir().unwrap();
        let state = root.path().join("state");
        let named = root.path().join("named.json");
        let ibus = root.path().join("ibus.json");
        let home = root.path().join("home");
        let locator = home.join(".config/msime-client/runtime-options.json");
        std::fs::create_dir_all(locator.parent().unwrap()).unwrap();
        std::fs::write(&locator, b"{}").unwrap();

        let target = target_for(
            &params(Some(named.clone())),
            &paths(&state),
            &env(&[("HOME", &home)]),
        )
        .unwrap();
        assert_eq!(
            target,
            Target {
                options: named.clone(),
                preferences_directory: state.clone(),
                skins: state.join("skins"),
            }
        );
        // MSIME_IBUS_OPTIONS wins, as the Tauri runtime path does.
        let target = target_for(
            &params(Some(named.clone())),
            &paths(&state),
            &env(&[("HOME", &home), ("MSIME_IBUS_OPTIONS", &ibus)]),
        )
        .unwrap();
        assert_eq!(target.options, ibus);
        // Unnamed: the document the Tauri shell finds, unless a state override says this is not the user's state.
        let target = target_for(&params(None), &paths(&state), &env(&[("HOME", &home)])).unwrap();
        assert_eq!(target.options, locator);
        assert_eq!(
            target_for(
                &params(None),
                &paths(&state),
                &env(&[("HOME", &home), ("MSIME_CLIENT_STATE_DIR", &state)])
            ),
            None
        );
    }

    #[test]
    fn the_written_directory_comes_from_each_methods_own_params() {
        assert_eq!(
            written_directory(
                "save_preferences",
                &json!({"directory": "/s", "expected_revision": 1, "snapshot": {}})
            ),
            Some(PathBuf::from("/s"))
        );
        assert_eq!(
            written_directory(
                "import_settings",
                &json!({"directory": "/s", "expected_revision": 1, "document": ""})
            ),
            Some(PathBuf::from("/s"))
        );
        assert_eq!(
            written_directory("repair_preferences", &json!("/s")),
            Some(PathBuf::from("/s"))
        );
        assert_eq!(
            written_directory(
                "account",
                &json!({"directory": "/a", "action": {"operation": "preferences_apply", "preferences_directory": "/s", "user_id": "u", "preferences": {}}})
            ),
            Some(PathBuf::from("/s"))
        );
        assert_eq!(
            written_directory(
                "account",
                &json!({"directory": "/a", "action": {"operation": "status"}})
            ),
            None
        );
        assert_eq!(
            written_directory(
                "restore_default_preferences",
                &json!({"directory": "relative"})
            ),
            None
        );
    }

    #[test]
    fn only_skin_writes_republish_the_catalog() {
        assert!(changes_skins("skin_import", &json!({})));
        assert!(changes_skins(
            "skin.catalog",
            &json!({"directory": "/s/skins"})
        ));
        assert!(changes_skins(
            "candidate_skin_editor",
            &json!({"operation": "create"})
        ));
        assert!(!changes_skins(
            "candidate_skin_editor",
            &json!({"operation": "check"})
        ));
        assert!(changes_skins(
            "community",
            &json!({"action": {"operation": "candidate_skin_sync"}})
        ));
        assert!(!changes_skins(
            "community",
            &json!({"action": {"operation": "candidate_skin_list"}})
        ));
    }

    #[test]
    fn a_save_publishes_its_preferences_and_one_the_hosts_could_not_read_rolls_back() {
        let root = tempfile::tempdir().unwrap();
        let state = root.path().join("state");
        let options = root.path().join("runtime-options.json");
        std::fs::write(
            &options,
            br#"{"api_version":1,"resources":"/resources","preferences":{}}"#,
        )
        .unwrap();
        write_skin(&state.join("skins"), "sakura");
        let target = Target {
            options: options.clone(),
            preferences_directory: state.clone(),
            skins: state.join("skins"),
        };
        let store = PreferencesStore::new(&state);
        let current = store.load().unwrap();
        let mut preferences = serde_json::to_value(&current.preferences).unwrap();
        preferences["candidate_page_size"] = json!(9);
        let snapshot =
            json!({"format_version": 1, "revision": current.revision, "preferences": preferences});
        let answer: Value =
            serde_json::from_str(&save_to(&target, current.revision, snapshot)).unwrap();
        assert_eq!(answer["ok"], true, "{answer}");
        let published: Value = serde_json::from_slice(&std::fs::read(&options).unwrap()).unwrap();
        assert_eq!(published["preferences"]["candidate_page_size"], 9);
        assert_eq!(published["resources"], "/resources");
        assert_eq!(
            published["candidate_skin_catalog"]["packages"][0]["id"],
            "sakura"
        );

        let saved = store.load().unwrap();
        let before = std::fs::read(&options).unwrap();
        let mut oversized = serde_json::to_value(&saved.preferences).unwrap();
        oversized["voice_input"]["polish_prompt_custom_1"] = json!("润色".repeat(4000));
        let snapshot =
            json!({"format_version": 1, "revision": saved.revision, "preferences": oversized});
        assert_eq!(
            save_to(&target, saved.revision, snapshot),
            envelope_err("runtime_options_too_large", Value::Null)
        );
        assert_eq!(std::fs::read(&options).unwrap(), before);
        assert_eq!(store.load().unwrap().preferences, saved.preferences);

        // The answers the export gives for a snapshot it refuses.
        assert_eq!(
            save_to(
                &target,
                saved.revision,
                json!({"format_version": 2, "revision": 0, "preferences": {}})
            ),
            envelope_err("unsupported preferences format", Value::Null)
        );
        assert_eq!(
            save_to(
                &target,
                saved.revision,
                json!({"format_version": 1, "preferences": {}})
            ),
            envelope_err("invalid preferences snapshot", Value::Null)
        );
        let stale: Value = serde_json::from_str(&save_to(
            &target,
            0,
            json!({"format_version": 1, "revision": 0, "preferences": serde_json::to_value(&saved.preferences).unwrap()}),
        ))
        .unwrap();
        assert_eq!(stale["error"], PreferencesError::Conflict.to_string());
    }

    #[test]
    fn a_post_hook_answers_with_the_publish_failure() {
        let root = tempfile::tempdir().unwrap();
        let state = root.path().join("state");
        let target = Target {
            options: root.path().join("missing/runtime-options.json"),
            preferences_directory: state.clone(),
            skins: state.join("skins"),
        };
        let envelope = envelope_ok(
            json!({"format_version": 1, "revision": 2, "preferences": Preferences::default()}),
        );
        let value = ok_value(&envelope).unwrap();
        assert_eq!(
            publish_snapshot(&target, Some(&value), envelope.clone()),
            envelope_err("storage", Value::Null)
        );
        // A value without preferences is left as it is.
        assert_eq!(publish_snapshot(&target, None, envelope.clone()), envelope);
        assert_eq!(ok_value(&envelope_err("conflict", Value::Null)), None);
    }
}
