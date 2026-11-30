//! Windows shell methods (`windows.*`) and the Windows answer to `settings.host_paths`.
//!
//! `settings.host_paths` follows the state resolution the WinUI settings window (`platforms/windows/settings/SettingsStateDirectory.h`) and the Tauri shell (`windows_server_state_directory`, `windows_server_preferences_directory`) share. The HostOptions document is the one the Server passed (`MSIME_CLIENT_HOST_OPTIONS`, which init records), else `runtime-options.json` in the Server's state directory (`msime_host_windows::server_state_directory`: the edition's data directory variable, the installer's `DataDir`, `%LOCALAPPDATA%\<state_directory>`). The preferences directory is `MSIME_CLIENT_STATE_DIR` when the Server injected one, else the document's absolute `preferences_directory`, else the directory holding the document, the Server's state root. The account session lives in `%LOCALAPPDATA%\<user_data_directory>\account`, where the Server registers the anonymous account and the Tauri shell keeps the session (`platform/windows/windows_account.rs`). The edition is the one init named, else the document's, else the one the package beside this executable declares.
//!
//! The methods answer what the Tauri commands of the same names answered on Windows: `windows.open_directory` creates the directory first (`shared/skin_directory.rs`) and fails with `storage`; `windows.restart_input_method` writes `RestartServer` to this edition's Server Aux pipe (`restart_input_method_blocking`) and fails with `unavailable`. `windows.shell_context` gives the settings app the launch context the WinUI window passes to the surfaces it opens (`launch_context` in `settings/main.cpp`): the state root, the HostOptions document and the resources beside the Server.

// The tests run on every host: the resolution and the openers take their environment as arguments. Outside Windows only the tests reach them.
#![cfg_attr(not(windows), allow(dead_code))]

use crate::registry::{register_desktop, set_host_paths_resolver};
use crate::settings::HostPaths;
use crate::HostParams;
use msime_client_core::edition::Edition;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::ffi::OsString;
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};
use std::time::Duration;

/// The HostOptions document's file name in the Server's state directory.
const OPTIONS_FILE: &str = "runtime-options.json";
/// Largest HostOptions document read, as the Tauri shell reads it (`RUNTIME_OPTIONS_READ_LIMIT`).
const MAX_OPTIONS_BYTES: u64 = 2 << 20;
/// Longest path accepted in a request, as the exports accept.
const MAX_PATH_BYTES: usize = 16_384;
/// The Server's Aux pipe without the `\\.\pipe\` prefix and the edition suffix: `FANY_IME_AUX_NAMED_PIPE` of `shared/contracts/windows_ipc.h`, the `PIPE_BASE_NAME` of `msime_client_services::dictionary::quiesce::server`, which only Windows builds compile.
const AUX_PIPE_BASE_NAME: &str = "FanyImeAuxNamedPipe";
/// The verb the Server's Aux listener restarts on (`src/ipc/AuxListener.cpp`).
const RESTART_VERB: &str = "RestartServer";
/// How often the restart tries to reach the pipe, and how long it waits between tries, as the Tauri shell does.
const RESTART_ATTEMPTS: usize = 5;
const RESTART_RETRY_DELAY: Duration = Duration::from_millis(20);

/// Register this module's settings host methods and the Windows `settings.host_paths` resolver.
pub(crate) fn register() {
    set_host_paths_resolver(resolve_host_paths);
    register_desktop(
        Method::new(
            "windows.shell_context",
            Origin::SettingsHost,
            Flags::NONE,
            shell_context,
        )
        .without_params(),
    );
    register_desktop(
        Method::new(
            "windows.open_directory",
            Origin::SettingsHost,
            Flags::NONE,
            open_directory,
        )
        .with_args(&[Arg::new("path", Enc::Text)]),
    );
    register_desktop(
        Method::new(
            "windows.restart_input_method",
            Origin::SettingsHost,
            Flags::JOB_ALLOWED,
            restart_input_method,
        )
        .without_params(),
    );
}

/// What the resolution reads from the process: environment variables, the Server's state directory and the package's edition declaration. Tests replace all three.
struct Environment<'a> {
    var: &'a dyn Fn(&str) -> Option<OsString>,
    server_state_directory: &'a dyn Fn() -> Option<PathBuf>,
    package_edition: &'a dyn Fn() -> Result<&'static Edition, &'static str>,
}

#[cfg(windows)]
fn server_state_directory() -> Option<PathBuf> {
    msime_host_windows::server_state_directory()
}

/// Only the tests reach the resolution outside Windows, and they bring their own.
#[cfg(not(windows))]
fn server_state_directory() -> Option<PathBuf> {
    None
}

fn var_os(key: &str) -> Option<OsString> {
    std::env::var_os(key)
}

fn package_edition() -> Result<&'static Edition, &'static str> {
    Edition::of_windows_package()
}

fn process_environment() -> Environment<'static> {
    Environment {
        var: &var_os,
        server_state_directory: &server_state_directory,
        package_edition: &package_edition,
    }
}

/// The Windows state the settings app works on, resolved once per call.
#[derive(Debug)]
struct Resolution {
    /// The HostOptions document that was read, absolute.
    options_path: PathBuf,
    /// The document itself, a JSON object.
    document: Value,
    edition: &'static Edition,
    /// The state root: the shared preferences and everything else the Server keeps.
    preferences_directory: PathBuf,
}

/// An absolute directory from the environment; `Err` when it is set but relative.
fn absolute_env(
    environment: &Environment<'_>,
    key: &str,
    relative: &'static str,
) -> Result<Option<PathBuf>, &'static str> {
    match (environment.var)(key) {
        None => Ok(None),
        Some(value) if value.is_empty() => Ok(None),
        Some(value) if Path::new(&value).is_absolute() => Ok(Some(PathBuf::from(value))),
        Some(_) => Err(relative),
    }
}

/// An absolute path member of the document, `None` when it is missing, empty or relative, as the WinUI window and the Tauri shell ignore a relative `preferences_directory`.
fn absolute_member(document: &Value, key: &str) -> Option<PathBuf> {
    document
        .get(key)
        .and_then(Value::as_str)
        .filter(|value| value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute())
        .map(PathBuf::from)
}

fn resolve(params: &HostParams, environment: &Environment<'_>) -> Result<Resolution, &'static str> {
    let state_override = absolute_env(
        environment,
        "MSIME_CLIENT_STATE_DIR",
        "MSIME_CLIENT_STATE_DIR must be absolute",
    )?;
    let (options_path, located) = match &params.host_options_path {
        Some(path) => (path.clone(), false),
        None => (
            (environment.server_state_directory)()
                .filter(|directory| directory.is_absolute())
                .ok_or("no HostOptions document yet: open the settings from the input method once")?
                .join(OPTIONS_FILE),
            true,
        ),
    };
    let document = read_options(&options_path, located)?;
    let edition = match params.edition {
        Some(edition) => edition,
        None if document.get(Edition::HOST_OPTIONS_KEY).is_some() => {
            Edition::of_host_options(&document)
                .ok_or("the HostOptions document names an unknown edition")?
        }
        None => (environment.package_edition)()?,
    };
    let preferences_directory = match state_override {
        Some(directory) => directory,
        None => match absolute_member(&document, "preferences_directory") {
            Some(directory) => directory,
            None => options_path
                .parent()
                .filter(|parent| parent.is_absolute())
                .ok_or("the HostOptions document has no directory")?
                .to_path_buf(),
        },
    };
    Ok(Resolution {
        options_path,
        document,
        edition,
        preferences_directory,
    })
}

/// The per-user directory of the account session for edition, under `%LOCALAPPDATA%`.
fn account_directory(
    environment: &Environment<'_>,
    edition: &Edition,
) -> Result<PathBuf, &'static str> {
    let local = absolute_env(
        environment,
        "LOCALAPPDATA",
        "LOCALAPPDATA is not an absolute directory",
    )?
    .ok_or("LOCALAPPDATA is not an absolute directory")?;
    Ok(local
        .join(
            &edition
                .windows()
                .ok_or("the edition has no Windows identifiers")?
                .user_data_directory,
        )
        .join("account"))
}

fn host_paths(
    params: &HostParams,
    environment: &Environment<'_>,
) -> Result<HostPaths, &'static str> {
    let resolution = resolve(params, environment)?;
    Ok(HostPaths {
        account_directory: account_directory(environment, resolution.edition)?,
        resources: absolute_member(&resolution.document, "resources"),
        // The WinUI window and the Tauri shell keep their own state in the Server's state root too (typing statistics, the clipboard history, skins).
        state_directory: resolution.preferences_directory.clone(),
        preferences_directory: resolution.preferences_directory,
    })
}

fn resolve_host_paths(params: &HostParams) -> Result<HostPaths, &'static str> {
    host_paths(params, &process_environment())
}

/// Check that path and all its existing ancestors are real directories, so nothing is read or created through a symbolic link or a junction (the Tauri `atomic_file::check_directory_ancestors`; Windows has no system aliases to trust). Missing levels are fine: the caller is about to create them.
fn check_directory_ancestors(path: &Path) -> io::Result<()> {
    let mut current = PathBuf::new();
    for component in path.components() {
        current.push(component.as_os_str());
        if !matches!(component, std::path::Component::Normal(_)) {
            continue;
        }
        match std::fs::symlink_metadata(&current) {
            Ok(metadata) if metadata.file_type().is_symlink() => {
                return Err(io::Error::new(
                    io::ErrorKind::InvalidInput,
                    "directory has a symbolic-link ancestor",
                ));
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

/// The HostOptions document at path as a JSON object, read the way the Tauri shell reads it (`read_runtime_options_bytes`): no symbolic link in its directory or at the file itself, at most 2 MiB. `located` says the path is the Server's standard document, which is missing until the Server has prepared its state. The errors name no path and quote no content.
fn read_options(path: &Path, located: bool) -> Result<Value, &'static str> {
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
        Err(error) if error.kind() == io::ErrorKind::NotFound && located => {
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

/// The params of a method that takes none: null or an empty object.
fn no_params(request: &Request<'_>) -> Result<(), String> {
    match request.parse::<Value>() {
        Ok(Value::Null) => Ok(()),
        Ok(Value::Object(object)) if object.is_empty() => Ok(()),
        _ => Err(invalid_params(request.method, "takes no params")),
    }
}

/// `windows.shell_context`' value: what a surface the settings app opens needs to work on the same state.
#[derive(Debug, PartialEq, Eq, Serialize)]
struct ShellContext {
    /// `MSIME_CLIENT_STATE_DIR` for the surface.
    state_root: PathBuf,
    /// `MSIME_CLIENT_HOST_OPTIONS` for the surface.
    host_options: PathBuf,
    /// The Engine resources, which the Server keeps in `resources` beside itself; `None` when the document names none.
    resources: Option<PathBuf>,
}

fn shell_context_with(params: Option<HostParams>, environment: &Environment<'_>) -> String {
    let Some(params) = params else {
        return envelope_err(
            "host_paths_unavailable",
            json!({"detail": "the settings host is not initialized"}),
        );
    };
    match resolve(&params, environment) {
        Ok(resolution) => {
            let context = ShellContext {
                resources: absolute_member(&resolution.document, "resources"),
                state_root: resolution.preferences_directory,
                host_options: resolution.options_path,
            };
            match serde_json::to_value(context) {
                Ok(value) => envelope_ok(value),
                Err(_) => envelope_err("storage", Value::Null),
            }
        }
        Err(detail) => envelope_err("host_paths_unavailable", json!({ "detail": detail })),
    }
}

/// `windows.shell_context` -> `{state_root, host_options, resources}`: the launch context the WinUI settings window hands the panel host and itself, from the same resolution as `settings.host_paths`. `host_paths_unavailable {detail}` before init or when the state cannot be resolved.
fn shell_context(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    shell_context_with(crate::host_params(), &process_environment())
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

/// Show directory in Explorer. The shell call runs on a thread of its own, as the Tauri shell does, so it never inherits a dispatcher worker's COM apartment.
#[cfg(windows)]
fn shell_open_directory(directory: &Path) -> bool {
    let directory = directory.to_path_buf();
    std::thread::spawn(move || msime_host_windows::open_directory(&directory))
        .join()
        .unwrap_or(false)
}

/// Outside Windows there is no Explorer; only the tests reach this module there, with their own opener.
#[cfg(not(windows))]
fn shell_open_directory(_: &Path) -> bool {
    false
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct OpenDirectoryParams {
    path: String,
}

/// Create the directory at path and show it, with opener in place of Explorer.
fn open_directory_with(path: &Path, opener: impl FnOnce(&Path) -> bool) -> String {
    if create_directory_and_check(path).is_err() {
        return envelope_err("storage", Value::Null);
    }
    // Do not canonicalize: that adds the verbatim prefix, which is for file system calls and not for Explorer's navigation.
    let Ok(directory) = std::path::absolute(path) else {
        return envelope_err("storage", Value::Null);
    };
    if opener(&directory) {
        envelope_ok(Value::Null)
    } else {
        envelope_err("storage", Value::Null)
    }
}

/// `windows.open_directory {path}`: create the absolute directory path when it is missing and show it in Explorer. `storage` when it cannot be created through real directories or Explorer does not open it.
fn open_directory(request: &Request<'_>) -> String {
    let params: OpenDirectoryParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let path = Path::new(&params.path);
    if params.path.len() > MAX_PATH_BYTES || !path.is_absolute() {
        return invalid_params(request.method, "path must be absolute");
    }
    open_directory_with(path, shell_open_directory)
}

/// The edition whose Server the settings app speaks to: the one the state resolves to, else the package's.
fn restart_edition(
    params: Option<HostParams>,
    environment: &Environment<'_>,
) -> Option<&'static Edition> {
    params
        .and_then(|params| resolve(&params, environment).ok())
        .map(|resolution| resolution.edition)
        .or_else(|| (environment.package_edition)().ok())
}

/// Write `RestartServer` as UTF-16LE without a terminator to the Aux pipe of edition's Server, with open in place of opening the pipe for writing. The Server answers nothing and restarts through its watchdog; the pipe is retried briefly, as the Tauri shell does, because a Server between two clients has no instance listening.
fn restart_with<W: Write>(
    edition: Option<&'static Edition>,
    mut open: impl FnMut(&str) -> io::Result<W>,
    sleep: impl Fn(Duration),
) -> String {
    let Some(pipe) = edition
        .and_then(Edition::windows)
        .map(|identity| identity.pipe_name(AUX_PIPE_BASE_NAME))
    else {
        return envelope_err("unavailable", Value::Null);
    };
    let payload: Vec<u8> = RESTART_VERB
        .encode_utf16()
        .flat_map(u16::to_le_bytes)
        .collect();
    for attempt in 0..RESTART_ATTEMPTS {
        match open(&pipe) {
            Ok(mut writer) => {
                return match writer.write_all(&payload) {
                    Ok(()) => envelope_ok(Value::Null),
                    Err(_) => envelope_err("unavailable", Value::Null),
                };
            }
            Err(_) if attempt + 1 < RESTART_ATTEMPTS => sleep(RESTART_RETRY_DELAY),
            Err(_) => break,
        }
    }
    envelope_err("unavailable", Value::Null)
}

/// `windows.restart_input_method`: ask this edition's Server to restart, which its watchdog does. `unavailable` when no Server is listening or the edition has no Windows identity.
fn restart_input_method(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    restart_with(
        restart_edition(crate::host_params(), &process_environment()),
        |pipe| std::fs::OpenOptions::new().write(true).open(pipe),
        std::thread::sleep,
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use msime_client_core::host_surface::HostPlatform;
    use std::cell::RefCell;

    fn params(host_options_path: Option<PathBuf>, edition: Option<&'static Edition>) -> HostParams {
        HostParams {
            platform: HostPlatform::Windows,
            edition,
            host_options_path,
        }
    }

    /// A temporary directory by its real path: on macOS the temporary directory sits behind the `/var` alias, which this module, written for Windows, refuses as a link.
    fn scratch() -> (tempfile::TempDir, PathBuf) {
        let directory = tempfile::tempdir().unwrap();
        let real = std::fs::canonicalize(directory.path()).unwrap();
        (directory, real)
    }

    struct Fixture {
        vars: Vec<(&'static str, OsString)>,
        server: Option<PathBuf>,
        package: Result<&'static Edition, &'static str>,
    }

    impl Fixture {
        fn new(local: &Path) -> Fixture {
            Fixture {
                vars: vec![("LOCALAPPDATA", local.as_os_str().to_owned())],
                server: None,
                package: Ok(Edition::full()),
            }
        }

        fn with_var(mut self, key: &'static str, value: impl Into<OsString>) -> Fixture {
            self.vars.push((key, value.into()));
            self
        }

        fn with_server(mut self, directory: &Path) -> Fixture {
            self.server = Some(directory.to_path_buf());
            self
        }

        fn run<T>(&self, f: impl FnOnce(&Environment<'_>) -> T) -> T {
            let var = |key: &str| {
                self.vars
                    .iter()
                    .find(|(name, _)| *name == key)
                    .map(|(_, value)| value.clone())
            };
            let server = || self.server.clone();
            let package = || self.package;
            f(&Environment {
                var: &var,
                server_state_directory: &server,
                package_edition: &package,
            })
        }
    }

    fn write(path: &Path, document: Value) {
        std::fs::create_dir_all(path.parent().unwrap()).unwrap();
        std::fs::write(path, document.to_string()).unwrap();
    }

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).unwrap()
    }

    fn edition(id: &str) -> &'static Edition {
        Edition::by_id(id).unwrap()
    }

    fn account(local: &Path, edition: &Edition) -> PathBuf {
        local
            .join(&edition.windows().unwrap().user_data_directory)
            .join("account")
    }

    #[test]
    fn the_server_s_launch_names_the_state_root_and_the_resources() {
        let (_guard, root) = scratch();
        let local = root.join("AppData/Local");
        let state = root.join("数据 目录");
        let options = state.join(OPTIONS_FILE);
        let resources = root.join("server/resources");
        write(
            &options,
            json!({"resources": resources, "preferences_directory": root.join("elsewhere")}),
        );
        let fixture = Fixture::new(&local).with_var("MSIME_CLIENT_STATE_DIR", state.as_os_str());
        let paths = fixture
            .run(|environment| host_paths(&params(Some(options.clone()), None), environment))
            .unwrap();
        assert_eq!(
            paths,
            HostPaths {
                preferences_directory: state.clone(),
                account_directory: account(&local, Edition::full()),
                resources: Some(resources.clone()),
                state_directory: state.clone(),
            }
        );
        let context = envelope(&fixture.run(|environment| {
            shell_context_with(Some(params(Some(options.clone()), None)), environment)
        }));
        assert_eq!(
            context["value"],
            json!({"state_root": state, "host_options": options, "resources": resources})
        );
    }

    #[test]
    fn without_the_server_s_variables_the_document_decides() {
        let (_guard, root) = scratch();
        let local = root.join("Local");
        let server = root.join("MSIME-Client");
        let options = server.join(OPTIONS_FILE);
        let configured = root.join("configured");
        write(&options, json!({"preferences_directory": configured}));
        let fixture = Fixture::new(&local).with_server(&server);
        // A standalone launch (the Start menu) reads the Server's own document; its preferences_directory is the state root.
        let paths = fixture
            .run(|environment| host_paths(&params(None, None), environment))
            .unwrap();
        assert_eq!(paths.preferences_directory, configured);
        assert_eq!(paths.state_directory, configured);
        assert_eq!(paths.resources, None);
        // Without one, or with a relative one, the state root is the directory holding the document, as the WinUI window falls back to the Server's state directory.
        for document in [
            json!({}),
            json!({"preferences_directory": null}),
            json!({"preferences_directory": ""}),
            json!({"preferences_directory": "relative\\state"}),
            json!({"preferences_directory": 7}),
        ] {
            write(&options, document.clone());
            let paths = fixture
                .run(|environment| host_paths(&params(None, None), environment))
                .unwrap();
            assert_eq!(paths.preferences_directory, server, "{document}");
        }
        // The document init named wins over the located one.
        let named = root.join("named/runtime-options.json");
        write(&named, json!({}));
        let paths = fixture
            .run(|environment| host_paths(&params(Some(named.clone()), None), environment))
            .unwrap();
        assert_eq!(paths.preferences_directory, named.parent().unwrap());
    }

    #[test]
    fn the_edition_picks_the_account_directory() {
        let (_guard, root) = scratch();
        let local = root.join("Local");
        let options = root.join("state").join(OPTIONS_FILE);
        let mut fixture = Fixture::new(&local);
        let resolve_account = |fixture: &Fixture, init: Option<&'static Edition>| {
            fixture
                .run(|environment| host_paths(&params(Some(options.clone()), init), environment))
                .map(|paths| paths.account_directory)
        };
        // The document's edition, when it names one.
        write(&options, json!({"edition": "wubi"}));
        assert_eq!(
            resolve_account(&fixture, None).unwrap(),
            account(&local, edition("wubi"))
        );
        // init's edition wins over the document's.
        assert_eq!(
            resolve_account(&fixture, Some(edition("pinyin"))).unwrap(),
            account(&local, edition("pinyin"))
        );
        // A document without one is the package's, the edition declared beside the executable.
        write(&options, json!({}));
        fixture.package = Ok(edition("japanese"));
        assert_eq!(
            resolve_account(&fixture, None).unwrap(),
            account(&local, edition("japanese"))
        );
        fixture.package = Err("the package declares an edition this build does not know");
        assert!(resolve_account(&fixture, None).is_err());
        // An edition the build does not know is refused, never taken for full.
        write(&options, json!({"edition": "nonexistent"}));
        assert!(resolve_account(&fixture, None).is_err());
        write(&options, json!({"edition": 3}));
        assert!(resolve_account(&fixture, None).is_err());
    }

    #[test]
    fn bad_documents_and_environments_never_resolve() {
        let (_guard, root) = scratch();
        let local = root.join("Local");
        let options = root.join("state").join(OPTIONS_FILE);
        write(&options, json!({}));
        let resolve_with = |fixture: &Fixture, init: Option<PathBuf>| {
            fixture.run(|environment| host_paths(&params(init, None), environment))
        };
        // No document named and no Server state: the Server has not prepared anything yet.
        let fixture = Fixture::new(&local);
        assert_eq!(
            resolve_with(&fixture, None).unwrap_err(),
            "no HostOptions document yet: open the settings from the input method once"
        );
        // The Server's state directory exists but holds no document yet.
        let fixture = Fixture::new(&local).with_server(&root.join("empty"));
        assert_eq!(
            resolve_with(&fixture, None).unwrap_err(),
            "no HostOptions document yet: open the settings from the input method once"
        );
        // A named document that is missing is an error of its own.
        let fixture = Fixture::new(&local);
        assert_eq!(
            resolve_with(&fixture, Some(root.join("missing.json"))).unwrap_err(),
            "Cannot read prepared HostOptions JSON"
        );
        for (bytes, detail) in [
            (
                b"[]".to_vec(),
                "Prepared HostOptions JSON must be an object",
            ),
            (b"{".to_vec(), "Cannot parse prepared HostOptions JSON"),
            (
                vec![b' '; MAX_OPTIONS_BYTES as usize + 1],
                "Prepared HostOptions JSON exceeds size limit",
            ),
        ] {
            std::fs::write(&options, bytes).unwrap();
            assert_eq!(
                resolve_with(&fixture, Some(options.clone())).unwrap_err(),
                detail
            );
        }
        write(&options, json!({}));
        // A relative state override is refused rather than resolved against the working directory.
        let fixture = Fixture::new(&local).with_var("MSIME_CLIENT_STATE_DIR", "relative");
        assert_eq!(
            resolve_with(&fixture, Some(options.clone())).unwrap_err(),
            "MSIME_CLIENT_STATE_DIR must be absolute"
        );
        // An empty one is unset.
        let fixture = Fixture::new(&local).with_var("MSIME_CLIENT_STATE_DIR", "");
        assert!(resolve_with(&fixture, Some(options.clone())).is_ok());
        // The account directory needs an absolute LOCALAPPDATA.
        let mut fixture = Fixture::new(&local);
        fixture.vars = vec![("LOCALAPPDATA", OsString::from("relative"))];
        assert_eq!(
            resolve_with(&fixture, Some(options.clone())).unwrap_err(),
            "LOCALAPPDATA is not an absolute directory"
        );
        fixture.vars.clear();
        assert_eq!(
            resolve_with(&fixture, Some(options.clone())).unwrap_err(),
            "LOCALAPPDATA is not an absolute directory"
        );
        // Before init there is nothing to resolve from.
        assert_eq!(
            envelope(
                &Fixture::new(&local).run(|environment| shell_context_with(None, environment))
            )["error"],
            "host_paths_unavailable"
        );
        let context = envelope(&Fixture::new(&local).run(|environment| {
            shell_context_with(
                Some(params(Some(root.join("missing.json")), None)),
                environment,
            )
        }));
        assert_eq!(context["error"], "host_paths_unavailable");
        assert_eq!(context["detail"], "Cannot read prepared HostOptions JSON");
    }

    #[cfg(unix)]
    #[test]
    fn links_to_the_document_or_its_directory_are_refused() {
        let (_guard, root) = scratch();
        let local = root.join("Local");
        let real = root.join("real");
        let options = real.join(OPTIONS_FILE);
        write(&options, json!({}));
        let link = root.join("link");
        std::os::unix::fs::symlink(&real, &link).unwrap();
        let file_link = root.join("file-link.json");
        std::os::unix::fs::symlink(&options, &file_link).unwrap();
        let fixture = Fixture::new(&local);
        for path in [link.join(OPTIONS_FILE), file_link] {
            assert_eq!(
                fixture
                    .run(|environment| host_paths(&params(Some(path.clone()), None), environment))
                    .unwrap_err(),
                "Cannot read prepared HostOptions JSON",
                "{}",
                path.display()
            );
        }
    }

    #[test]
    fn open_directory_creates_the_directory_before_explorer_opens_it() {
        let (_guard, root) = scratch();
        let directory = root.join("skins 皮肤").join("custom");
        let opened = RefCell::new(None);
        let answer = envelope(&open_directory_with(&directory, |path| {
            assert!(path.is_dir());
            *opened.borrow_mut() = Some(path.to_path_buf());
            true
        }));
        assert_eq!(answer, json!({"ok": true, "value": null}));
        assert_eq!(opened.into_inner(), Some(directory.clone()));
        std::fs::write(directory.join("marker"), b"kept").unwrap();
        // An existing directory is opened as it is, its files kept; an opener that fails is storage.
        assert_eq!(
            envelope(&open_directory_with(&directory, |_| true))["ok"],
            true
        );
        assert_eq!(std::fs::read(directory.join("marker")).unwrap(), b"kept");
        assert_eq!(
            envelope(&open_directory_with(&directory, |_| false))["error"],
            "storage"
        );
    }

    #[test]
    fn open_directory_refuses_files_and_links_without_opening() {
        let (_guard, root) = scratch();
        let file = root.join("file");
        std::fs::write(&file, b"synthetic").unwrap();
        // Creating a link on Windows takes a privilege a test cannot count on, so links are checked where any user can make one.
        #[cfg_attr(not(unix), allow(unused_mut))]
        let mut refused = vec![file.clone(), file.join("below")];
        #[cfg(unix)]
        {
            let outside = root.join("outside");
            std::fs::create_dir_all(&outside).unwrap();
            let link = root.join("redirect");
            std::os::unix::fs::symlink(&outside, &link).unwrap();
            refused.push(link.clone());
            refused.push(link.join("skins"));
        }
        for path in refused {
            let answer = envelope(&open_directory_with(&path, |_| {
                panic!("must not open {}", path.display())
            }));
            assert_eq!(answer["error"], "storage", "{}", path.display());
        }
        assert_eq!(std::fs::read(&file).unwrap(), b"synthetic");
        assert!(!root.join("outside/skins").exists());
    }

    #[test]
    fn restart_writes_the_verb_to_this_edition_s_pipe() {
        let written = RefCell::new(Vec::new());
        struct Sink<'a>(&'a RefCell<Vec<u8>>);
        impl Write for Sink<'_> {
            fn write(&mut self, bytes: &[u8]) -> io::Result<usize> {
                self.0.borrow_mut().extend_from_slice(bytes);
                Ok(bytes.len())
            }
            fn flush(&mut self) -> io::Result<()> {
                Ok(())
            }
        }
        let opened = RefCell::new(Vec::new());
        let answer = envelope(&restart_with(
            Some(edition("wubi")),
            |pipe| {
                opened.borrow_mut().push(pipe.to_owned());
                Ok(Sink(&written))
            },
            |_| panic!("no retry needed"),
        ));
        assert_eq!(answer, json!({"ok": true, "value": null}));
        assert_eq!(
            opened.into_inner(),
            vec![r"\\.\pipe\FanyImeAuxNamedPipe.wubi".to_owned()]
        );
        let expected: Vec<u8> = "RestartServer"
            .encode_utf16()
            .flat_map(u16::to_le_bytes)
            .collect();
        assert_eq!(written.into_inner(), expected);
    }

    #[test]
    fn restart_retries_briefly_and_then_reports_unavailable() {
        let attempts = RefCell::new(0);
        let sleeps = RefCell::new(Vec::new());
        let answer = envelope(&restart_with(
            Some(Edition::full()),
            |_| -> io::Result<Vec<u8>> {
                *attempts.borrow_mut() += 1;
                Err(io::Error::from(io::ErrorKind::NotFound))
            },
            |delay| sleeps.borrow_mut().push(delay),
        ));
        assert_eq!(answer["error"], "unavailable");
        assert_eq!(attempts.into_inner(), RESTART_ATTEMPTS);
        assert_eq!(
            sleeps.into_inner(),
            vec![RESTART_RETRY_DELAY; RESTART_ATTEMPTS - 1]
        );
        // A pipe that appears on a later try is written to.
        let attempts = RefCell::new(0);
        let answer = envelope(&restart_with(
            Some(Edition::full()),
            |_| {
                *attempts.borrow_mut() += 1;
                if *attempts.borrow() < 3 {
                    Err(io::Error::from(io::ErrorKind::NotFound))
                } else {
                    Ok(Vec::new())
                }
            },
            |_| {},
        ));
        assert_eq!(answer["ok"], true);
        // Without an edition there is no pipe to name.
        assert_eq!(
            envelope(&restart_with(
                None,
                |_| -> io::Result<Vec<u8>> { panic!("no pipe to open") },
                |_| {},
            ))["error"],
            "unavailable"
        );
    }

    #[test]
    fn restart_speaks_to_the_edition_the_state_resolves_to() {
        let (_guard, root) = scratch();
        let local = root.join("Local");
        let options = root.join("state").join(OPTIONS_FILE);
        write(&options, json!({"edition": "tibetan"}));
        let fixture = Fixture::new(&local);
        assert_eq!(
            fixture.run(|environment| restart_edition(
                Some(params(Some(options.clone()), None)),
                environment
            )),
            Some(edition("tibetan"))
        );
        // Before init, or when the state does not resolve, the package's edition.
        assert_eq!(
            fixture.run(|environment| restart_edition(None, environment)),
            Some(Edition::full())
        );
    }

    #[test]
    fn the_methods_check_their_params() {
        let request = |method: &'static str, params: &'static [u8]| Request {
            method,
            params,
            job: None,
        };
        for params in [
            br#"{"path":"relative\\skins"}"#.as_slice(),
            br#"{"path":""}"#,
            br#"{"path":"/x","extra":1}"#,
            b"{}",
            b"null",
        ] {
            assert_eq!(
                envelope(&open_directory(&request("windows.open_directory", params)))["error"],
                "dispatch_invalid_params",
                "{}",
                String::from_utf8_lossy(params)
            );
        }
        for method in ["windows.shell_context", "windows.restart_input_method"] {
            let handler: fn(&Request<'_>) -> String = match method {
                "windows.shell_context" => shell_context,
                _ => restart_input_method,
            };
            assert_eq!(
                envelope(&handler(&request(method, br#"{"x":1}"#)))["error"],
                "dispatch_invalid_params"
            );
            assert_eq!(
                envelope(&handler(&request(method, b"[]")))["error"],
                "dispatch_invalid_params"
            );
        }
    }
}
