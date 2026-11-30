//! macOS shell methods (`macos.*`) and the macOS answer to `settings.host_paths`.
//!
//! `settings.host_paths` follows the Tauri shell's launch resolution (`platform/macos/macos_launch.rs`) and account store (`platform/macos/macos_account.rs`): the HostOptions document is the one the launcher passed, else the standard locator `runtime-options.json` in the settings bundle's Application Support directory; `MSIME_CLIENT_STATE_DIR` replaces the preferences directory, a document without one means that Application Support directory, and the account session lives there too. Two steps of the Tauri resolution are left to the input method and the Tauri shell, because they write: preparing a default document when the locator is missing, and moving a document to the installed dictionary generation.
//!
//! The opener methods answer what the Tauri commands of the same names answered: `macos.open_directory` creates the directory first (`shared/skin_directory.rs`) and fails with `storage`, `macos.open_input_source_settings` opens 键盘 → 输入法 in System Settings and fails with `unavailable`.

use crate::registry::{register_desktop, set_host_paths_resolver};
use crate::settings::HostPaths;
use crate::HostParams;
use msime_client_core::edition::Edition;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde_json::Value;
use std::ffi::{OsStr, OsString};
use std::io::{self, Read};
use std::path::{Component, Path, PathBuf};
use std::process::{Command, Stdio};

/// LaunchServices' command-line front end, by absolute path so `PATH` cannot redirect it.
const OPEN_TOOL: &str = "/usr/bin/open";
/// System Settings' 键盘 pane, whose 输入法 section lists and adds input sources.
const KEYBOARD_SETTINGS_URL: &str =
    "x-apple.systempreferences:com.apple.Keyboard-Settings.extension";
/// The standard locator's file name in the settings bundle's Application Support directory.
const LOCATOR_FILE: &str = "runtime-options.json";
/// Largest HostOptions document read, as the Tauri shell reads it.
const MAX_OPTIONS_BYTES: u64 = 1024 * 1024;
/// Longest path accepted in a request, as the exports accept.
const MAX_PATH_BYTES: usize = 16_384;

/// Register this module's settings host methods and the macOS `settings.host_paths` resolver.
pub(crate) fn register() {
    set_host_paths_resolver(resolve_host_paths);
    register_desktop(
        Method::new(
            "macos.open_directory",
            Origin::SettingsHost,
            Flags::NONE,
            open_directory,
        )
        .with_args(&[Arg::new("path", Enc::Text)]),
    );
    register_desktop(
        Method::new(
            "macos.open_input_source_settings",
            Origin::SettingsHost,
            Flags::NONE,
            open_input_source_settings,
        )
        .without_params(),
    );
}

fn resolve_host_paths(params: &HostParams) -> Result<HostPaths, &'static str> {
    host_paths(params, &|key| std::env::var_os(key))
}

/// An absolute directory from the environment; `Err` when it is set but relative.
fn absolute_env(
    env: &dyn Fn(&str) -> Option<OsString>,
    key: &str,
    relative: &'static str,
) -> Result<Option<PathBuf>, &'static str> {
    match env(key) {
        None => Ok(None),
        Some(value) if value.is_empty() => Ok(None),
        Some(value) if Path::new(&value).is_absolute() => Ok(Some(PathBuf::from(value))),
        Some(_) => Err(relative),
    }
}

/// `~/Library/Application Support/<settings bundle id>` of edition: the Tauri shell's application data directory, which holds the standard locator and the account session.
fn application_directory(home: &Path, edition: &Edition) -> Result<PathBuf, &'static str> {
    Ok(home.join("Library/Application Support").join(
        &edition
            .macos()
            .ok_or("the edition has no macOS identifiers")?
            .settings_bundle_id,
    ))
}

/// The macOS `settings.host_paths` for params, with the process environment behind env.
fn host_paths(
    params: &HostParams,
    env: &dyn Fn(&str) -> Option<OsString>,
) -> Result<HostPaths, &'static str> {
    let home = absolute_env(env, "HOME", "HOME is not an absolute directory")?
        .ok_or("HOME is not an absolute directory")?;
    let state_override = absolute_env(
        env,
        "MSIME_CLIENT_STATE_DIR",
        "Runtime preferences directory must be an absolute path",
    )?;
    // Before the document is read only init can name the edition; the full edition's locator otherwise, as an app without an edition declaration is full.
    let options_path = match &params.host_options_path {
        Some(path) => path.clone(),
        None => application_directory(&home, params.edition.unwrap_or_else(Edition::full))?
            .join(LOCATOR_FILE),
    };
    let document = read_options(&options_path, params.host_options_path.is_none())?;
    let edition = params
        .edition
        .or_else(|| Edition::of_host_options(&document))
        .ok_or("the HostOptions document names an unknown edition")?;
    let application_directory = application_directory(&home, edition)?;
    let preferences_directory = match state_override {
        Some(directory) => directory,
        None => match document.get("preferences_directory") {
            None | Some(Value::Null) => application_directory.clone(),
            Some(Value::String(value)) if value.is_empty() => application_directory.clone(),
            Some(Value::String(value))
                if value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute() =>
            {
                PathBuf::from(value)
            }
            _ => return Err("Runtime preferences directory must be an absolute path"),
        },
    };
    let resources = document
        .get("resources")
        .and_then(Value::as_str)
        .filter(|value| value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute())
        .map(PathBuf::from);
    Ok(HostPaths {
        preferences_directory,
        // The Tauri shell's `app_data_dir`, where `macos_account::setup` keeps `account-session.json` beside the locator, in the layout the input method's Swift backend shares.
        account_directory: application_directory.clone(),
        resources,
        // The Tauri shell's own state (`app_local_data_dir`, the same directory on macOS).
        state_directory: application_directory,
    })
}

/// The HostOptions document at path as a JSON object, read the way the Tauri shell reads it: no symbolic link in its directory or at the file itself, at most 1 MiB. `locator` says the path is the standard locator, which is missing until the input method or the Tauri settings have prepared it. The errors name no path and quote no content.
fn read_options(path: &Path, locator: bool) -> Result<Value, &'static str> {
    if !path.is_absolute() {
        return Err("HostOptions path must be absolute");
    }
    let parent = path
        .parent()
        .ok_or("Cannot read prepared HostOptions JSON")?;
    check_directory_ancestors(parent).map_err(|_| "Cannot read prepared HostOptions JSON")?;
    match std::fs::symlink_metadata(path) {
        Ok(metadata) if metadata.file_type().is_symlink() || !metadata.is_file() => {
            return Err("Cannot read prepared HostOptions JSON")
        }
        Ok(_) => {}
        Err(error) if error.kind() == io::ErrorKind::NotFound && locator => {
            return Err("no HostOptions document yet: open the settings from the input method once")
        }
        Err(_) => return Err("Cannot read prepared HostOptions JSON"),
    }
    let mut bytes = Vec::new();
    std::fs::File::open(path)
        .and_then(|file| file.take(MAX_OPTIONS_BYTES + 1).read_to_end(&mut bytes))
        .map_err(|_| "Cannot read prepared HostOptions JSON")?;
    if bytes.len() as u64 > MAX_OPTIONS_BYTES {
        return Err("Prepared HostOptions JSON exceeds size limit");
    }
    let document: Value =
        serde_json::from_slice(&bytes).map_err(|_| "Cannot parse prepared HostOptions JSON")?;
    if !document.is_object() {
        return Err("Prepared HostOptions JSON must be an object");
    }
    Ok(document)
}

/// A symbolic link only root can create, replace or remove: owned by root in a directory owned by root that neither group nor others can write. On macOS these are the system's own aliases (`/var`, `/tmp`, `/etc` into `/private`), which every temporary and per-user cache path passes through; the same rule `msime-path-trust` applies to Linux.
fn is_root_only_link(path: &Path) -> bool {
    use std::os::unix::fs::MetadataExt;
    let Some(parent) = path.parent() else {
        return false;
    };
    let link = std::fs::symlink_metadata(path)
        .is_ok_and(|metadata| metadata.file_type().is_symlink() && metadata.uid() == 0);
    let parent = std::fs::metadata(parent).is_ok_and(|metadata| {
        metadata.is_dir() && metadata.uid() == 0 && metadata.mode() & 0o022 == 0
    });
    link && parent
}

/// Check that path and all its existing ancestors are real directories, so nothing is read or created through a redirected directory (the Tauri `atomic_file::check_directory_ancestors`). Missing levels are fine: the caller is about to create them.
fn check_directory_ancestors(path: &Path) -> io::Result<()> {
    let mut current = PathBuf::new();
    for component in path.components() {
        current.push(component.as_os_str());
        if !matches!(component, Component::Normal(_)) {
            continue;
        }
        match std::fs::symlink_metadata(&current) {
            Ok(metadata) if metadata.file_type().is_symlink() => {
                if !is_root_only_link(&current) {
                    return Err(io::Error::new(
                        io::ErrorKind::InvalidInput,
                        "directory has a symbolic-link ancestor",
                    ));
                }
            }
            Ok(metadata) if !metadata.is_dir() => {
                return Err(io::Error::new(
                    io::ErrorKind::NotADirectory,
                    "directory parent is not a directory",
                ));
            }
            Ok(_) => {}
            Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(()),
            Err(error) => return Err(error),
        }
    }
    Ok(())
}

/// Create path when it and its existing ancestors are real directories, then check it is one (the Tauri `atomic_file::create_directory_and_check`).
fn create_directory_and_check(path: &Path) -> io::Result<()> {
    check_directory_ancestors(path)?;
    std::fs::create_dir_all(path)?;
    let metadata = std::fs::symlink_metadata(path)?;
    if metadata.file_type().is_symlink() || !metadata.is_dir() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "directory is not a real directory",
        ));
    }
    Ok(())
}

/// Run `open` on target with nothing to read or print; true when it succeeded.
fn launch(target: &OsStr) -> io::Result<bool> {
    Command::new(OPEN_TOOL)
        .arg(target)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status()
        .map(|status| status.success())
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct OpenDirectoryParams {
    path: String,
}

/// Create the directory at path and show it in the Finder, with opener in place of `open`.
fn open_directory_with(path: &Path, opener: impl FnOnce(&OsStr) -> io::Result<bool>) -> String {
    if create_directory_and_check(path).is_err() {
        return envelope_err("storage", Value::Null);
    }
    match opener(path.as_os_str()) {
        Ok(true) => envelope_ok(Value::Null),
        _ => envelope_err("storage", Value::Null),
    }
}

/// `macos.open_directory {path}`: create the absolute directory path when it is missing and show it in the Finder. `storage` when it cannot be created through real directories or the Finder does not open it.
fn open_directory(request: &Request<'_>) -> String {
    let params: OpenDirectoryParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let path = Path::new(&params.path);
    if params.path.len() > MAX_PATH_BYTES || !path.is_absolute() {
        return invalid_params(request.method, "path must be absolute");
    }
    // Do not canonicalize: the Finder shows the path the page named.
    open_directory_with(path, launch)
}

/// Open System Settings on 键盘 with opener in place of `open`.
fn open_input_source_settings_with(opener: impl FnOnce(&OsStr) -> io::Result<bool>) -> String {
    match opener(OsStr::new(KEYBOARD_SETTINGS_URL)) {
        Ok(true) => envelope_ok(Value::Null),
        _ => envelope_err("unavailable", Value::Null),
    }
}

/// `macos.open_input_source_settings`: open System Settings on 键盘, where 输入法 adds and removes input sources. `unavailable` when it does not open.
fn open_input_source_settings(request: &Request<'_>) -> String {
    match request.parse::<Value>() {
        Ok(Value::Null) => {}
        Ok(Value::Object(object)) if object.is_empty() => {}
        _ => return invalid_params(request.method, "open_input_source_settings takes no params"),
    }
    open_input_source_settings_with(launch)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;
    use std::cell::RefCell;

    fn params(host_options_path: Option<PathBuf>, edition: Option<&'static Edition>) -> HostParams {
        HostParams {
            platform: msime_client_core::host_surface::HostPlatform::Macos,
            edition,
            host_options_path,
        }
    }

    fn environment(home: &Path, state: Option<&Path>) -> impl Fn(&str) -> Option<OsString> {
        let home = home.as_os_str().to_owned();
        let state = state.map(|state| state.as_os_str().to_owned());
        move |key| match key {
            "HOME" => Some(home.clone()),
            "MSIME_CLIENT_STATE_DIR" => state.clone(),
            _ => None,
        }
    }

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).unwrap()
    }

    fn support(home: &Path, edition: &Edition) -> PathBuf {
        home.join("Library/Application Support")
            .join(&edition.macos().unwrap().settings_bundle_id)
    }

    #[test]
    fn the_launcher_s_document_names_the_preferences_and_resources() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let options = root.path().join("共享 配置/runtime-options.json");
        std::fs::create_dir_all(options.parent().unwrap()).unwrap();
        let state = root.path().join("state");
        std::fs::write(
            &options,
            json!({"preferences_directory": state, "resources": root.path().join("resources")})
                .to_string(),
        )
        .unwrap();
        let paths = host_paths(&params(Some(options), None), &environment(&home, None)).unwrap();
        let full = support(&home, Edition::full());
        assert_eq!(paths.preferences_directory, state);
        assert_eq!(paths.resources, Some(root.path().join("resources")));
        assert_eq!(paths.account_directory, full);
        assert_eq!(paths.state_directory, full);
        assert!(!home.exists(), "resolving creates nothing");
    }

    #[test]
    fn without_a_launcher_document_the_standard_locator_is_read() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let full = support(&home, Edition::full());
        let locator = full.join(LOCATOR_FILE);
        let detail = host_paths(&params(None, None), &environment(&home, None)).unwrap_err();
        assert!(detail.contains("no HostOptions document"), "{detail}");
        assert!(!home.exists(), "a missing locator is not prepared here");
        std::fs::create_dir_all(&full).unwrap();
        // The Tauri shell's document without a preferences directory keeps the preferences beside the locator.
        std::fs::write(&locator, json!({"api_version": 1}).to_string()).unwrap();
        let paths = host_paths(&params(None, None), &environment(&home, None)).unwrap();
        assert_eq!(paths.preferences_directory, full);
        assert_eq!(paths.resources, None);
        for empty in [json!(null), json!("")] {
            std::fs::write(
                &locator,
                json!({"preferences_directory": empty}).to_string(),
            )
            .unwrap();
            let paths = host_paths(&params(None, None), &environment(&home, None)).unwrap();
            assert_eq!(paths.preferences_directory, full);
        }
    }

    #[test]
    fn the_edition_picks_the_locator_and_the_account_directory() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let wubi = Edition::by_id("wubi").unwrap();
        let directory = support(&home, wubi);
        std::fs::create_dir_all(&directory).unwrap();
        std::fs::write(
            directory.join(LOCATOR_FILE),
            json!({"edition": "wubi"}).to_string(),
        )
        .unwrap();
        let paths = host_paths(&params(None, Some(wubi)), &environment(&home, None)).unwrap();
        assert_eq!(paths.account_directory, directory);
        assert_eq!(paths.preferences_directory, directory);
        assert_ne!(directory, support(&home, Edition::full()));
        // Without an edition from init, the document's edition decides where the account lives.
        let options = root.path().join("runtime-options.json");
        std::fs::write(
            &options,
            json!({"edition": "wubi", "preferences_directory": root.path().join("state")})
                .to_string(),
        )
        .unwrap();
        let paths = host_paths(
            &params(Some(options.clone()), None),
            &environment(&home, None),
        )
        .unwrap();
        assert_eq!(paths.account_directory, directory);
        std::fs::write(&options, json!({"edition": "no-such-edition"}).to_string()).unwrap();
        assert!(host_paths(&params(Some(options), None), &environment(&home, None)).is_err());
    }

    #[test]
    fn the_state_override_replaces_the_preferences_directory_only() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let options = root.path().join("runtime-options.json");
        std::fs::write(
            &options,
            json!({"preferences_directory": root.path().join("native")}).to_string(),
        )
        .unwrap();
        let state = root.path().join("explicit-state");
        let paths = host_paths(
            &params(Some(options.clone()), None),
            &environment(&home, Some(&state)),
        )
        .unwrap();
        assert_eq!(paths.preferences_directory, state);
        assert_eq!(paths.account_directory, support(&home, Edition::full()));
        assert_eq!(
            host_paths(
                &params(Some(options), None),
                &environment(&home, Some(Path::new("relative")))
            )
            .unwrap_err(),
            "Runtime preferences directory must be an absolute path"
        );
    }

    #[test]
    fn bad_documents_and_environments_never_resolve() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let options = root.path().join("runtime-options.json");
        for bytes in [
            "synthetic-private-config".to_owned(),
            "[]".into(),
            json!({"preferences_directory": "relative"}).to_string(),
            json!({"preferences_directory": 42}).to_string(),
            "x".repeat(MAX_OPTIONS_BYTES as usize + 1),
        ] {
            std::fs::write(&options, &bytes).unwrap();
            let detail = host_paths(
                &params(Some(options.clone()), None),
                &environment(&home, None),
            )
            .unwrap_err();
            assert!(!detail.contains("synthetic-private-config"));
            assert!(!detail.contains(&*root.path().to_string_lossy()));
        }
        let missing = root.path().join("missing.json");
        assert_eq!(
            host_paths(&params(Some(missing), None), &environment(&home, None)).unwrap_err(),
            "Cannot read prepared HostOptions JSON"
        );
        std::fs::write(&options, "{}").unwrap();
        let relative_home = |key: &str| (key == "HOME").then(|| OsString::from("home"));
        assert!(host_paths(&params(Some(options.clone()), None), &relative_home).is_err());
        assert!(host_paths(&params(Some(options), None), &|_| None).is_err());
    }

    #[test]
    fn symbolic_links_to_the_document_are_refused() {
        use std::os::unix::fs::symlink;
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let outside = root.path().join("outside.json");
        std::fs::write(
            &outside,
            json!({"preferences_directory": root.path().join("outside-state")}).to_string(),
        )
        .unwrap();
        let full = support(&home, Edition::full());
        std::fs::create_dir_all(&full).unwrap();
        symlink(&outside, full.join(LOCATOR_FILE)).unwrap();
        assert!(host_paths(&params(None, None), &environment(&home, None)).is_err());
        let linked = root.path().join("linked");
        symlink(root.path(), &linked).unwrap();
        assert!(host_paths(
            &params(Some(linked.join("outside.json")), None),
            &environment(&home, None)
        )
        .is_err());
        assert!(host_paths(&params(Some(outside), None), &environment(&home, None)).is_ok());
    }

    #[test]
    fn open_directory_creates_the_directory_before_the_finder_opens_it() {
        let root = tempfile::tempdir().unwrap();
        let directory = root.path().join("synthetic state & spaces/skins");
        let opened = RefCell::new(None);
        let answer = envelope(&open_directory_with(&directory, |target| {
            *opened.borrow_mut() = Some(PathBuf::from(target));
            Ok(true)
        }));
        assert_eq!(answer["ok"], true, "{answer}");
        assert!(directory.is_dir());
        assert_eq!(opened.into_inner(), Some(directory.clone()));
        std::fs::write(directory.join("kept"), "kept").unwrap();
        assert_eq!(
            envelope(&open_directory_with(&directory, |_| Ok(true)))["ok"],
            true
        );
        assert_eq!(std::fs::read(directory.join("kept")).unwrap(), b"kept");
        for failure in [Ok(false), Err(io::Error::other("no opener"))] {
            assert_eq!(
                envelope(&open_directory_with(&directory, |_| failure))["error"],
                "storage"
            );
        }
    }

    #[test]
    fn open_directory_refuses_redirected_and_file_paths() {
        use std::os::unix::fs::symlink;
        let root = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        let linked = root.path().join("redirect");
        symlink(outside.path(), &linked).unwrap();
        let file = root.path().join("file");
        std::fs::write(&file, "").unwrap();
        for path in [
            linked.join("skins"),
            linked.clone(),
            file.join("child"),
            file,
        ] {
            let answer = envelope(&open_directory_with(&path, |_| {
                panic!("nothing is opened for a refused path")
            }));
            assert_eq!(answer["error"], "storage", "{}", path.display());
        }
        assert!(!outside.path().join("skins").exists());
    }

    #[test]
    fn open_input_source_settings_opens_the_keyboard_pane() {
        let opened = RefCell::new(None);
        let answer = envelope(&open_input_source_settings_with(|target| {
            *opened.borrow_mut() = Some(target.to_owned());
            Ok(true)
        }));
        assert_eq!(answer["ok"], true);
        assert_eq!(
            opened.into_inner(),
            Some(OsString::from(KEYBOARD_SETTINGS_URL))
        );
        assert_eq!(
            envelope(&open_input_source_settings_with(|_| Ok(false)))["error"],
            "unavailable"
        );
    }

    #[test]
    fn the_methods_check_their_params_before_opening_anything() {
        let call = |method: &str, params: Value| {
            crate::init(json!({"platform": "macos"}).to_string().as_bytes());
            envelope(&msime_host_api::dispatch::call(
                method,
                params.to_string().as_bytes(),
            ))
        };
        for params in [
            json!({"path": "relative/skins"}),
            json!({"path": ""}),
            json!({"path": "/x", "extra": 1}),
            json!({}),
            json!(null),
        ] {
            assert_eq!(
                call("macos.open_directory", params.clone())["error"],
                "dispatch_invalid_params",
                "{params}"
            );
        }
        assert_eq!(
            call("macos.open_input_source_settings", json!({"x": 1}))["error"],
            "dispatch_invalid_params"
        );
        let described = call("dispatch.describe", Value::Null);
        let methods = described["value"]["methods"].as_array().unwrap();
        let find = |name: &str| {
            methods
                .iter()
                .find(|method| method["name"] == name)
                .cloned()
        };
        let open = find("macos.open_directory").unwrap();
        assert_eq!(open["shape"], "multi");
        assert_eq!(open["args"], json!([{"name": "path", "enc": "text"}]));
        assert_eq!(
            find("macos.open_input_source_settings").unwrap()["shape"],
            "void"
        );
    }
}
