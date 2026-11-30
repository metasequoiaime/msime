//! Linux shell methods (`linux.*`): opening URLs and directories from the settings process, and the Linux answer to `settings.host_paths`.
//!
//! `settings.host_paths` follows the Tauri shell's Linux state directory (`LinuxStateDirectory` in its `lib.rs`): `MSIME_CLIENT_STATE_DIR` when set, else the `preferences_directory` the runtime options name (the HostOptions document init was given, else `MSIME_IBUS_OPTIONS`), else, before the first-run page has prepared that file, the Tauri shell's application data directory (`$XDG_DATA_HOME/<tauri identifier>`). The account session, the settings app's own state and the skins live in that same shared state directory, and `resources` comes from the runtime options document the Tauri shell reads (the one named, else the application data directory's, else the fixed per-user locator).
//!
//! - `linux.open_directory {path}` -> null: creates the absolute directory through real directories only and opens it with `xdg-open`, as the Tauri skin folder command did (`shared/skin_directory.rs`); `storage` otherwise.
//! - `linux.open_url {url}` -> null: hands an https URL without user information to `xdg-open`, as the Tauri `open_external_url` did; `invalid_url` for anything else, `unavailable` when nothing opened it.

use crate::registry::{register_desktop, set_host_paths_resolver};
use crate::settings::HostPaths;
use crate::HostParams;
use msime_client_core::edition::Edition;
use msime_client_services::linux_runtime_options;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde_json::Value;
use std::ffi::{OsStr, OsString};
use std::io;
use std::path::{Component, Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

/// The desktop opener every Linux desktop provides, found on `PATH` as the Tauri shell found it.
const OPENER: &str = "xdg-open";
/// How long a directory opener may take: the Tauri skin folder command's deadline.
const DIRECTORY_OPEN_TIMEOUT: Duration = Duration::from_secs(3);
/// How long a URL opener is watched for an early failure before it counts as started: generic-mode `xdg-open` waits on the browser.
const URL_OPEN_CHECK: Duration = Duration::from_secs(1);
/// Longest path accepted in a request, as the exports accept.
const MAX_PATH_BYTES: usize = 16_384;
/// Longest URL handed to the opener, as the Tauri shell accepted.
const MAX_URL_BYTES: usize = 4096;
/// The runtime options file name of the Tauri shell's application data directory, one of the places it looks for the document before the per-user locator.
const OPTIONS_FILE: &str = "runtime-options.json";

/// Register this module's settings host methods and the Linux `settings.host_paths` resolver.
pub(crate) fn register() {
    set_host_paths_resolver(resolve_host_paths);
    register_desktop(
        Method::new(
            "linux.open_directory",
            Origin::SettingsHost,
            Flags::NONE,
            open_directory,
        )
        .with_args(&[Arg::new("path", Enc::Text)]),
    );
    register_desktop(
        Method::new(
            "linux.open_url",
            Origin::SettingsHost,
            Flags::NONE,
            open_url,
        )
        .with_args(&[Arg::new("url", Enc::Text)]),
    );
}

fn resolve_host_paths(params: &HostParams) -> Result<HostPaths, &'static str> {
    host_paths(params, &|key| std::env::var_os(key))
}

/// An absolute path from the environment: `Ok(None)` when unset or empty, `Err(relative)` when set to a relative path.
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

/// The edition whose directories this process uses: the one init named, else the one the package declares beside the executable, else full.
fn edition(params: &HostParams) -> &'static Edition {
    params
        .edition
        .or_else(|| Edition::of_linux_package().ok())
        .unwrap_or_else(Edition::full)
}

/// The Tauri shell's application data directory (`app_data_dir`): `$XDG_DATA_HOME/<tauri identifier>`, or `~/.local/share/<tauri identifier>` when `XDG_DATA_HOME` is unset or relative.
fn application_directory(
    params: &HostParams,
    env: &dyn Fn(&str) -> Option<OsString>,
) -> Result<PathBuf, &'static str> {
    let identity = edition(params)
        .linux()
        .ok_or("the edition has no Linux identifiers")?;
    let data_home = match env("XDG_DATA_HOME")
        .map(PathBuf::from)
        .filter(|path| path.is_absolute())
    {
        Some(directory) => directory,
        None => absolute_env(env, "HOME", "HOME is not an absolute directory")?
            .ok_or("HOME is not an absolute directory")?
            .join(".local/share"),
    };
    Ok(data_home.join(&identity.tauri_identifier))
}

/// The runtime options the state directory is read from, as the Tauri `LinuxStateDirectory` reads it: the HostOptions document init was given (`MSIME_CLIENT_HOST_OPTIONS` in the settings app), else `MSIME_IBUS_OPTIONS`.
fn named_options(params: &HostParams, env: &dyn Fn(&str) -> Option<OsString>) -> Option<PathBuf> {
    params.host_options_path.clone().or_else(|| {
        env("MSIME_IBUS_OPTIONS")
            .map(PathBuf::from)
            .filter(|path| path.is_absolute())
    })
}

/// The per-user locator every Linux frontend reads, `$XDG_CONFIG_HOME/<client directory>/runtime-options.json`.
pub(crate) fn user_locator(
    params: &HostParams,
    env: &dyn Fn(&str) -> Option<OsString>,
) -> Option<PathBuf> {
    let identity = edition(params).linux()?;
    msime_client_services::linux_setup::config_home(
        env("XDG_CONFIG_HOME").as_deref(),
        env("HOME").as_deref(),
    )
    .map(|directory| {
        directory
            .join(&identity.client_directory)
            .join(OPTIONS_FILE)
    })
}

/// The runtime options document at `path`, `None` when the file is missing (the first-run page has not prepared it yet). The errors name no path and quote no content.
fn read_options(path: &Path) -> Result<Option<Value>, &'static str> {
    match linux_runtime_options::read(path) {
        Ok(document) => Ok(Some(document)),
        Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(None),
        Err(error) if error.kind() == io::ErrorKind::InvalidData => {
            Err("Cannot parse runtime options for shared state")
        }
        Err(_) => Err("Cannot read runtime options for shared state"),
    }
}

/// An absolute path member of the runtime options document.
fn absolute_member(document: &Value, key: &str) -> Option<PathBuf> {
    let value = document.get(key)?.as_str()?;
    (value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute()).then(|| PathBuf::from(value))
}

/// The Linux `settings.host_paths` for params, with the process environment behind env.
pub(crate) fn host_paths(
    params: &HostParams,
    env: &dyn Fn(&str) -> Option<OsString>,
) -> Result<HostPaths, &'static str> {
    let state_override = absolute_env(
        env,
        "MSIME_CLIENT_STATE_DIR",
        "MSIME_CLIENT_STATE_DIR must be absolute",
    )?;
    let fallback = application_directory(params, env)?;
    let named = named_options(params, env);
    // The state directory only follows a document that was named; the document the resources come from may also be one the Tauri shell finds by itself.
    let named_document = match &named {
        Some(path) => read_options(path)?,
        None => None,
    };
    let preferences_directory = match state_override {
        Some(directory) => directory,
        None => match named_document
            .as_ref()
            .and_then(|document| document.get("preferences_directory"))
        {
            None | Some(Value::Null) => fallback.clone(),
            Some(Value::String(value)) if value.is_empty() => fallback.clone(),
            Some(Value::String(value))
                if value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute() =>
            {
                PathBuf::from(value)
            }
            _ => return Err("Runtime preferences directory must be absolute"),
        },
    };
    let document = match (named, named_document) {
        (_, Some(document)) => Some(document),
        (Some(_), None) => None,
        (None, None) => [Some(fallback.join(OPTIONS_FILE)), user_locator(params, env)]
            .into_iter()
            .flatten()
            .find_map(|path| read_options(&path).ok().flatten()),
    };
    Ok(HostPaths {
        resources: document
            .as_ref()
            .and_then(|document| absolute_member(document, "resources")),
        account_directory: preferences_directory.clone(),
        state_directory: preferences_directory.clone(),
        preferences_directory,
    })
}

/// A symbolic link only root can create, replace or remove: owned by root in a directory owned by root that neither group nor others can write, such as a distribution's `/lib -> usr/lib`; the rule `msime-path-trust` applies.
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

/// Check that path and all its existing ancestors are real directories, so nothing is created through a redirected directory (the Tauri `atomic_file::check_directory_ancestors`). Missing levels are fine: the caller is about to create them.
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

/// Run program with argument and nothing to read or print, in its own process group so a terminal's signals do not reach it, for at most timeout; true when it exited successfully in time. One still running at the deadline is killed and reaped, so a hung opener cannot stay attached to the settings.
fn run_status(program: &str, argument: &OsStr, timeout: Duration) -> bool {
    use std::os::unix::process::CommandExt;
    let Ok(mut child) = Command::new(program)
        .arg(argument)
        .process_group(0)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
    else {
        return false;
    };
    let deadline = Instant::now() + timeout;
    loop {
        match child.try_wait() {
            Ok(Some(status)) => return status.success(),
            Ok(None) if Instant::now() < deadline => std::thread::sleep(Duration::from_millis(10)),
            Ok(None) | Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return false;
            }
        }
    }
}

/// Start a launcher such as `xdg-open`, which in its generic mode runs the handler in the foreground. An early failing exit is a failure; a launcher still running after check has opened the handler, so it is left to run and reaped on its own thread instead of being killed.
fn launch(program: &str, argument: &OsStr, check: Duration) -> bool {
    let Ok(mut child) = Command::new(program)
        .arg(argument)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
    else {
        return false;
    };
    let deadline = Instant::now() + check;
    loop {
        match child.try_wait() {
            Ok(Some(status)) => return status.success(),
            Ok(None) if Instant::now() < deadline => std::thread::sleep(Duration::from_millis(10)),
            Ok(None) => {
                let _ = std::thread::Builder::new()
                    .name("msime-launcher-reaper".to_owned())
                    .spawn(move || {
                        let _ = child.wait();
                    });
                return true;
            }
            Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return false;
            }
        }
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct OpenDirectoryParams {
    path: String,
}

/// Create the directory at path and open it, with opener in place of `xdg-open`.
fn open_directory_with(path: &Path, opener: impl FnOnce(&OsStr) -> bool) -> String {
    if create_directory_and_check(path).is_err() {
        return envelope_err("storage", Value::Null);
    }
    if opener(path.as_os_str()) {
        envelope_ok(Value::Null)
    } else {
        envelope_err("storage", Value::Null)
    }
}

/// `linux.open_directory {path}`: create the absolute directory path when it is missing and open it in the file manager. `storage` when it cannot be created through real directories or the opener fails.
fn open_directory(request: &Request<'_>) -> String {
    let params: OpenDirectoryParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let path = Path::new(&params.path);
    if params.path.len() > MAX_PATH_BYTES || !path.is_absolute() {
        return invalid_params(request.method, "path must be absolute");
    }
    // Do not canonicalize: the file manager shows the path the page named.
    open_directory_with(path, |path| {
        run_status(OPENER, path, DIRECTORY_OPEN_TIMEOUT)
    })
}

/// Whether url may go to the desktop opener, by the Tauri `external_url_is_safe` rules: at most 4096 bytes of printable text without quotes, pipes, angle brackets or backslashes, `https://` followed by an authority rather than a path, and a URL the WHATWG parser accepts with the https scheme, a non-empty host and no user information. The opener receives it as one argument, never through a shell.
fn external_url_is_safe(url: &str) -> bool {
    url.len() <= MAX_URL_BYTES
        && msime_client_core::is_bounded_text(url, MAX_URL_BYTES)
        && !url.bytes().any(|byte| {
            byte <= b' ' || matches!(byte, b'"' | b'\'' | b'`' | b'|' | b'<' | b'>' | b'\\')
        })
        && url
            .strip_prefix("https://")
            .is_some_and(|rest| rest.as_bytes().first().is_some_and(|byte| *byte != b'/'))
        && url::Url::parse(url).ok().is_some_and(|parsed| {
            parsed.scheme() == "https"
                && parsed.host_str().is_some_and(|host| !host.is_empty())
                && parsed.username().is_empty()
                && parsed.password().is_none()
        })
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct OpenUrlParams {
    url: String,
}

/// Open url with opener in place of `xdg-open`.
fn open_url_with(url: &str, opener: impl FnOnce(&OsStr) -> bool) -> String {
    if !external_url_is_safe(url) {
        return envelope_err("invalid_url", Value::Null);
    }
    if opener(OsStr::new(url)) {
        envelope_ok(Value::Null)
    } else {
        envelope_err("unavailable", Value::Null)
    }
}

/// `linux.open_url {url}`: open an https web page in the user's browser. `invalid_url` for any other URL, `unavailable` when the opener fails.
fn open_url(request: &Request<'_>) -> String {
    let params: OpenUrlParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    open_url_with(&params.url, |url| launch(OPENER, url, URL_OPEN_CHECK))
}

#[cfg(test)]
mod tests {
    use super::*;
    use msime_client_core::host_surface::HostPlatform;
    use serde_json::json;
    use std::cell::RefCell;
    use std::collections::HashMap;

    fn params(host_options_path: Option<PathBuf>) -> HostParams {
        HostParams {
            platform: HostPlatform::Linux,
            edition: Some(Edition::full()),
            host_options_path,
        }
    }

    fn env(vars: &[(&str, &Path)]) -> impl Fn(&str) -> Option<OsString> {
        let vars: HashMap<String, OsString> = vars
            .iter()
            .map(|(key, value)| ((*key).to_owned(), value.as_os_str().to_owned()))
            .collect();
        move |key| vars.get(key).cloned()
    }

    fn tauri_directory(home: &Path) -> PathBuf {
        home.join(".local/share")
            .join(&Edition::full().linux().unwrap().tauri_identifier)
    }

    #[test]
    fn host_paths_follow_the_runtime_options_and_fall_back_to_the_tauri_directory() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let options = root.path().join("config/runtime-options.json");
        std::fs::create_dir_all(options.parent().unwrap()).unwrap();
        let shared = root.path().join("shared");

        // The first run: the launcher names the locator, which does not exist yet.
        let first_run =
            host_paths(&params(Some(options.clone())), &env(&[("HOME", &home)])).unwrap();
        assert_eq!(first_run.preferences_directory, tauri_directory(&home));
        assert_eq!(first_run.account_directory, tauri_directory(&home));
        assert_eq!(first_run.state_directory, tauri_directory(&home));
        assert_eq!(first_run.resources, None);

        // Prepared: the document's preferences directory is the shared state, and its resources are the Engine's.
        std::fs::write(
            &options,
            serde_json::to_vec(&json!({
                "preferences_directory": shared,
                "resources": "/usr/share/msime-client/resources",
            }))
            .unwrap(),
        )
        .unwrap();
        let prepared =
            host_paths(&params(Some(options.clone())), &env(&[("HOME", &home)])).unwrap();
        assert_eq!(prepared.preferences_directory, shared);
        assert_eq!(prepared.account_directory, shared);
        assert_eq!(prepared.state_directory, shared);
        assert_eq!(
            prepared.resources,
            Some(PathBuf::from("/usr/share/msime-client/resources"))
        );

        // XDG_DATA_HOME moves the fallback; MSIME_CLIENT_STATE_DIR replaces the state directory but not the resources.
        std::fs::write(&options, br#"{"resources":"/r"}"#).unwrap();
        let data = root.path().join("data");
        let moved = host_paths(
            &params(Some(options.clone())),
            &env(&[("HOME", &home), ("XDG_DATA_HOME", &data)]),
        )
        .unwrap();
        assert_eq!(
            moved.preferences_directory,
            data.join(&Edition::full().linux().unwrap().tauri_identifier)
        );
        let state = root.path().join("state");
        let overridden = host_paths(
            &params(Some(options.clone())),
            &env(&[("HOME", &home), ("MSIME_CLIENT_STATE_DIR", &state)]),
        )
        .unwrap();
        assert_eq!(overridden.preferences_directory, state);
        assert_eq!(overridden.resources, Some(PathBuf::from("/r")));

        // MSIME_IBUS_OPTIONS names the document when init named none.
        let ibus = host_paths(
            &params(None),
            &env(&[("HOME", &home), ("MSIME_IBUS_OPTIONS", &options)]),
        )
        .unwrap();
        assert_eq!(ibus.resources, Some(PathBuf::from("/r")));
    }

    #[test]
    fn host_paths_refuse_what_the_tauri_shell_refused() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let options = root.path().join("runtime-options.json");
        std::fs::write(&options, br#"{"preferences_directory":"relative"}"#).unwrap();
        assert_eq!(
            host_paths(&params(Some(options.clone())), &env(&[("HOME", &home)])),
            Err("Runtime preferences directory must be absolute")
        );
        std::fs::write(&options, b"{not json").unwrap();
        assert_eq!(
            host_paths(&params(Some(options.clone())), &env(&[("HOME", &home)])),
            Err("Cannot parse runtime options for shared state")
        );
        assert_eq!(
            host_paths(
                &params(None),
                &env(&[
                    ("HOME", &home),
                    ("MSIME_CLIENT_STATE_DIR", Path::new("relative"))
                ])
            ),
            Err("MSIME_CLIENT_STATE_DIR must be absolute")
        );
        assert_eq!(
            host_paths(&params(None), &env(&[])),
            Err("HOME is not an absolute directory")
        );
    }

    #[test]
    fn without_a_named_document_the_resources_come_from_the_one_the_tauri_shell_finds() {
        let root = tempfile::tempdir().unwrap();
        let home = root.path().join("home");
        let locator = home.join(".config/msime-client/runtime-options.json");
        std::fs::create_dir_all(locator.parent().unwrap()).unwrap();
        std::fs::write(
            &locator,
            br#"{"preferences_directory":"/elsewhere","resources":"/locator"}"#,
        )
        .unwrap();
        let paths = host_paths(&params(None), &env(&[("HOME", &home)])).unwrap();
        // The Tauri shell's state directory follows only a document it was given.
        assert_eq!(paths.preferences_directory, tauri_directory(&home));
        assert_eq!(paths.resources, Some(PathBuf::from("/locator")));
        let own = tauri_directory(&home).join(OPTIONS_FILE);
        std::fs::create_dir_all(own.parent().unwrap()).unwrap();
        std::fs::write(&own, br#"{"resources":"/own"}"#).unwrap();
        let paths = host_paths(&params(None), &env(&[("HOME", &home)])).unwrap();
        assert_eq!(paths.resources, Some(PathBuf::from("/own")));
    }

    #[test]
    fn open_directory_creates_the_directory_before_the_opener_runs() {
        let root = tempfile::tempdir().unwrap();
        let target = root.path().join("state & spaces/skins");
        let opened = RefCell::new(None);
        let answer = open_directory_with(&target, |path| {
            *opened.borrow_mut() = Some(PathBuf::from(path));
            Path::new(path).is_dir()
        });
        assert_eq!(answer, envelope_ok(Value::Null));
        assert_eq!(opened.into_inner(), Some(target.clone()));
        assert_eq!(
            open_directory_with(&target, |_| false),
            envelope_err("storage", Value::Null)
        );
    }

    #[test]
    fn open_directory_refuses_redirected_and_file_paths() {
        let root = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        let linked = root.path().join("linked");
        std::os::unix::fs::symlink(outside.path(), &linked).unwrap();
        let file = root.path().join("file");
        std::fs::write(&file, b"").unwrap();
        for path in [linked.join("skins"), file.join("skins"), file.clone()] {
            assert_eq!(
                open_directory_with(&path, |_| panic!("the opener must not run")),
                envelope_err("storage", Value::Null),
                "{}",
                path.display()
            );
        }
        assert!(!outside.path().join("skins").exists());
        let request = Request {
            method: "linux.open_directory",
            params: br#"{"path":"relative"}"#,
            job: None,
        };
        let answer: Value = serde_json::from_str(&open_directory(&request)).unwrap();
        assert_eq!(answer["error"], "dispatch_invalid_params");
    }

    #[test]
    fn only_https_urls_without_user_information_reach_the_opener() {
        for url in [
            "https://msime.app/",
            "https://msime.app",
            "https://msime.app:8443/feedback?title=a%20b&body=c#top",
            "https://[::1]:8443/path",
            "https://例子.测试/路径",
        ] {
            assert!(external_url_is_safe(url), "{url}");
            let seen = RefCell::new(None);
            assert_eq!(
                open_url_with(url, |argument| {
                    *seen.borrow_mut() = Some(argument.to_owned());
                    true
                }),
                envelope_ok(Value::Null)
            );
            assert_eq!(seen.into_inner(), Some(OsString::from(url)));
        }
        for url in [
            "http://msime.app/",
            "file:///etc/passwd",
            "mailto:someone@example.com",
            "https:///path",
            "https://user:pass@msime.app/",
            "https://msime.app/a b",
            "https://msime.app/\"",
            "https://msime.app/`id`",
            "https://msime.app:99999/",
            "https://:443/",
            "https://a%zz^b/",
            "https://[::1]8443/",
            "https://[::1/",
            "https://msime.app:80x/",
            "-https://msime.app/",
            "",
        ] {
            assert!(!external_url_is_safe(url), "{url}");
            assert_eq!(
                open_url_with(url, |_| panic!("the opener must not run for {url}")),
                envelope_err("invalid_url", Value::Null)
            );
        }
        assert!(!external_url_is_safe(&format!(
            "https://msime.app/{}",
            "a".repeat(MAX_URL_BYTES)
        )));
        assert_eq!(
            open_url_with("https://msime.app/", |_| false),
            envelope_err("unavailable", Value::Null)
        );
    }

    #[test]
    fn the_openers_report_how_the_program_ended() {
        assert!(run_status(
            "/bin/true",
            OsStr::new("x"),
            Duration::from_secs(5)
        ));
        assert!(!run_status(
            "/bin/false",
            OsStr::new("x"),
            Duration::from_secs(5)
        ));
        assert!(!run_status(
            "/bin/sleep",
            OsStr::new("5"),
            Duration::from_millis(50)
        ));
        assert!(!run_status(
            "/nonexistent/opener",
            OsStr::new("x"),
            Duration::from_secs(1)
        ));
        assert!(launch(
            "/bin/sleep",
            OsStr::new("1"),
            Duration::from_millis(50)
        ));
        assert!(!launch(
            "/bin/false",
            OsStr::new("x"),
            Duration::from_secs(5)
        ));
        assert!(!launch(
            "/nonexistent/opener",
            OsStr::new("x"),
            Duration::from_secs(1)
        ));
    }
}
