//! The global voice background item of the installed input method: a settings process never listens for the shortcut itself, it only asks the installed input method that declares the capability to register or withdraw its LaunchAgent (`--configure-global-voice enable|disable`). Moved here from the Tauri shell's `macos_input_source`, so the Tauri shell and the settings host of the NSGo settings app run the same code.
//!
//! Only a process that owns the installed host may call `configure_global_voice`: isolated development runs, test directories and runs with overridden HostOptions must never touch it. Each caller decides that before it starts managing the item.

use msime_client_core::edition::MacosIdentity;
use std::io;
use std::path::{Component, Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::time::{Duration, Instant};

/// The input method directory shared by all users; writing there needs the system Installer's administrator authorization.
pub const SYSTEM_INPUT_METHODS: &str = "/Library/Input Methods";

/// The LaunchAgent an input method that can serve global voice ships, relative to its bundle.
pub const GLOBAL_VOICE_AGENT: &str = "Contents/Library/LaunchAgents/app.msime.global-voice.plist";

/// The native helper has ten seconds each for registering and for launching; the parent keeps five more to wind down.
pub const BACKGROUND_SETUP_TIMEOUT: Duration = Duration::from_secs(25);

/// The environment that tells a launched input method it runs with overridden options or state, which makes its helper refuse to manage the installed host.
const OVERRIDE_VARIABLES: [&str; 3] = [
    "MSIME_CLIENT_HOST_OPTIONS",
    "MSIME_IBUS_OPTIONS",
    "MSIME_CLIENT_STATE_DIR",
];

/// Why the installed input method bundle cannot be located.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum InstalledBundleError {
    /// `HOME` is unset or not absolute.
    HomeUnavailable,
    /// A candidate is a symbolic link or not a directory, or a directory above it is redirected.
    InvalidBundle,
    /// A candidate could not be inspected.
    Io,
}

/// `~/Library/Input Methods`.
fn home_input_methods() -> Result<PathBuf, InstalledBundleError> {
    let home = std::env::var_os("HOME").ok_or(InstalledBundleError::HomeUnavailable)?;
    let home = PathBuf::from(home);
    if !home.is_absolute() {
        return Err(InstalledBundleError::HomeUnavailable);
    }
    Ok(home.join("Library/Input Methods"))
}

/// The installed bundle of identity's input method: the user installation when there is one, else the system installation, else where a user installation would go.
pub fn installed_bundle_path(identity: &MacosIdentity) -> Result<PathBuf, InstalledBundleError> {
    installed_bundle_path_in(
        &home_input_methods()?,
        Path::new(SYSTEM_INPUT_METHODS),
        &identity.input_method_bundle_name(),
    )
}

/// `installed_bundle_path` over the given user and system input method directories, for bundle_name (`水杉输入法.app`). A user installation stays preferred when both exist; a candidate that is a symbolic link or not a directory, or sits under a redirected directory, is refused rather than skipped.
pub fn installed_bundle_path_in(
    user_input_methods: &Path,
    system_input_methods: &Path,
    bundle_name: &str,
) -> Result<PathBuf, InstalledBundleError> {
    let user = user_input_methods.join(bundle_name);
    let system = system_input_methods.join(bundle_name);
    for bundle in [&user, &system] {
        let parent = bundle.parent().ok_or(InstalledBundleError::InvalidBundle)?;
        check_directory_ancestors(parent).map_err(|_| InstalledBundleError::InvalidBundle)?;
        match std::fs::symlink_metadata(bundle) {
            Ok(metadata) if metadata.is_dir() && !metadata.file_type().is_symlink() => {
                return Ok(bundle.to_path_buf());
            }
            Ok(_) => return Err(InstalledBundleError::InvalidBundle),
            Err(error) if error.kind() == io::ErrorKind::NotFound => {}
            Err(_) => return Err(InstalledBundleError::Io),
        }
    }
    Ok(user)
}

/// Register (enabled) or withdraw the installed input method's global voice background item and wait for its helper, at most `BACKGROUND_SETUP_TIMEOUT`. Errors are categories without paths: `input_method_missing` when no installation can be located, `input_method_update_required` when the installed one predates the capability, `input_method_start_failed`, `background_setup_failed` and `background_setup_timeout`.
///
/// The helper runs without this process's option and state overrides: the caller has established that it owns the installed host (for the NSGo settings app, that the HostOptions it was handed are the standard locator), and an inherited override would make the helper refuse.
pub fn configure_global_voice(identity: &MacosIdentity, enabled: bool) -> Result<(), String> {
    let bundle = installed_bundle_path(identity).map_err(|_| "input_method_missing")?;
    configure_global_voice_at(&bundle, &identity.input_method_name, enabled)
}

/// `configure_global_voice` for the bundle at bundle with the executable named executable.
fn configure_global_voice_at(bundle: &Path, executable: &str, enabled: bool) -> Result<(), String> {
    if !bundle.join(GLOBAL_VOICE_AGENT).is_file() {
        return Err("input_method_update_required".into());
    }
    let mut command = Command::new(bundle.join("Contents/MacOS").join(executable));
    command
        .args([
            "--configure-global-voice",
            if enabled { "enable" } else { "disable" },
        ])
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null());
    for variable in OVERRIDE_VARIABLES {
        command.env_remove(variable);
    }
    let child = command.spawn().map_err(|_| "input_method_start_failed")?;
    wait_for_background_setup(child, BACKGROUND_SETUP_TIMEOUT)
}

/// Wait for the helper child within budget: `Ok` when it exits successfully, `background_setup_failed` when it fails or cannot be waited for, `background_setup_timeout` after the budget. A child that is given up on is killed and reaped.
pub fn wait_for_background_setup(mut child: Child, budget: Duration) -> Result<(), String> {
    let deadline = Instant::now() + budget;
    loop {
        match child.try_wait() {
            Ok(Some(status)) => {
                return if status.success() {
                    Ok(())
                } else {
                    Err("background_setup_failed".into())
                }
            }
            Ok(None) => {}
            Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return Err("background_setup_failed".into());
            }
        }
        if Instant::now() >= deadline {
            let _ = child.kill();
            let _ = child.wait();
            return Err("background_setup_timeout".into());
        }
        std::thread::sleep(
            deadline
                .saturating_duration_since(Instant::now())
                .min(Duration::from_millis(50)),
        );
    }
}

/// The symbolic links macOS itself places on every path to temporary and per-user storage, each with the only target it is trusted to have (the `msime-path-trust` list for macOS).
const SYSTEM_ALIASES: [(&str, &str); 2] = [("/tmp", "/private/tmp"), ("/var", "/private/var")];

/// Whether path is one of the system's own links and points where it should.
fn is_trusted_system_alias(path: &Path) -> bool {
    let Some((_, expected)) = SYSTEM_ALIASES
        .iter()
        .find(|(alias, _)| path == Path::new(alias))
    else {
        return false;
    };
    std::fs::read_link(path).is_ok_and(|target| {
        let parent = path.parent().unwrap_or_else(|| Path::new("/"));
        normalize_lexical(&parent.join(target)) == Path::new(expected)
    })
}

/// path with `.` and `..` resolved without touching the file system.
fn normalize_lexical(path: &Path) -> PathBuf {
    let mut normalized = PathBuf::new();
    for component in path.components() {
        match component {
            Component::CurDir => {}
            Component::ParentDir => {
                normalized.pop();
            }
            other => normalized.push(other.as_os_str()),
        }
    }
    normalized
}

/// Check that path and all its existing ancestors are real directories, so nothing is looked up through a redirected directory (the Tauri `atomic_file::check_directory_ancestors`). Missing levels are fine.
fn check_directory_ancestors(path: &Path) -> io::Result<()> {
    let mut current = PathBuf::new();
    for component in path.components() {
        current.push(component.as_os_str());
        match std::fs::symlink_metadata(&current) {
            Ok(metadata) if metadata.file_type().is_symlink() => {
                if !is_trusted_system_alias(&current) {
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

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;
    use std::os::unix::fs::PermissionsExt;

    const BUNDLE: &str = "SyntheticInputMethod.app";
    const EXECUTABLE: &str = "SyntheticInputMethod";

    fn directories(root: &Path) -> (PathBuf, PathBuf) {
        (
            root.join("user/Library/Input Methods"),
            root.join("system/Library/Input Methods"),
        )
    }

    #[test]
    fn global_voice_lookup_prefers_the_user_installation() {
        let root = tempfile::tempdir().unwrap();
        let (user, system) = directories(root.path());
        fs::create_dir_all(user.join(BUNDLE)).unwrap();
        fs::create_dir_all(system.join(BUNDLE)).unwrap();
        assert_eq!(
            installed_bundle_path_in(&user, &system, BUNDLE).unwrap(),
            user.join(BUNDLE)
        );
    }

    #[test]
    fn global_voice_lookup_selects_the_system_installation_without_creating_a_user_copy() {
        let root = tempfile::tempdir().unwrap();
        let (user, system) = directories(root.path());
        fs::create_dir_all(system.join(BUNDLE)).unwrap();
        assert_eq!(
            installed_bundle_path_in(&user, &system, BUNDLE).unwrap(),
            system.join(BUNDLE)
        );
        assert!(!user.exists());
    }

    #[test]
    fn global_voice_lookup_defaults_to_the_user_location() {
        let root = tempfile::tempdir().unwrap();
        let (user, system) = directories(root.path());
        assert_eq!(
            installed_bundle_path_in(&user, &system, BUNDLE).unwrap(),
            user.join(BUNDLE)
        );
        assert!(!user.exists() && !system.exists());
    }

    #[test]
    fn global_voice_lookup_refuses_symbolic_links() {
        let root = tempfile::tempdir().unwrap();
        let (user, system) = directories(root.path());
        let elsewhere = root.path().join("elsewhere");
        fs::create_dir_all(elsewhere.join(BUNDLE)).unwrap();
        fs::create_dir_all(&user).unwrap();
        std::os::unix::fs::symlink(elsewhere.join(BUNDLE), user.join(BUNDLE)).unwrap();
        assert_eq!(
            installed_bundle_path_in(&user, &system, BUNDLE),
            Err(InstalledBundleError::InvalidBundle)
        );

        let redirected = root.path().join("redirected/Library");
        fs::create_dir_all(&redirected).unwrap();
        std::os::unix::fs::symlink(&elsewhere, redirected.join("Input Methods")).unwrap();
        assert_eq!(
            installed_bundle_path_in(&redirected.join("Input Methods"), &system, BUNDLE),
            Err(InstalledBundleError::InvalidBundle)
        );

        let file_bundle_root = root.path().join("files");
        fs::create_dir_all(&file_bundle_root).unwrap();
        fs::write(file_bundle_root.join(BUNDLE), b"synthetic").unwrap();
        assert_eq!(
            installed_bundle_path_in(&file_bundle_root, &system, BUNDLE),
            Err(InstalledBundleError::InvalidBundle)
        );
    }

    #[test]
    fn global_voice_system_aliases_are_trusted_only_with_their_targets() {
        assert!(is_trusted_system_alias(Path::new("/var")));
        assert!(is_trusted_system_alias(Path::new("/tmp")));
        assert!(!is_trusted_system_alias(Path::new("/private/var")));
        let root = tempfile::tempdir().unwrap();
        let link = root.path().join("var");
        std::os::unix::fs::symlink("/private/var", &link).unwrap();
        assert!(!is_trusted_system_alias(&link));
        // The temporary directory lives under /var, which must not count as a redirection.
        assert!(check_directory_ancestors(root.path()).is_ok());
    }

    /// A bundle whose executable records its arguments and the override variables it inherited, then exits with status.
    fn synthetic_bundle(root: &Path, agent: bool, status: i32) -> (PathBuf, PathBuf) {
        let bundle = root.join(BUNDLE);
        let macos = bundle.join("Contents/MacOS");
        fs::create_dir_all(&macos).unwrap();
        if agent {
            let agent = bundle.join(GLOBAL_VOICE_AGENT);
            fs::create_dir_all(agent.parent().unwrap()).unwrap();
            fs::write(&agent, b"synthetic").unwrap();
        }
        let record = root.join("record");
        let script = format!(
            "#!/bin/sh\nprintf '%s %s|%s|%s|%s\\n' \"$1\" \"$2\" \"${{MSIME_CLIENT_HOST_OPTIONS-unset}}\" \"${{MSIME_IBUS_OPTIONS-unset}}\" \"${{MSIME_CLIENT_STATE_DIR-unset}}\" >> '{}'\nexit {status}\n",
            record.display()
        );
        let executable = macos.join(EXECUTABLE);
        fs::write(&executable, script).unwrap();
        fs::set_permissions(&executable, fs::Permissions::from_mode(0o755)).unwrap();
        (bundle, record)
    }

    #[test]
    fn global_voice_configuration_asks_the_bundle_helper_without_overrides() {
        let root = tempfile::tempdir().unwrap();
        let (bundle, record) = synthetic_bundle(root.path(), true, 0);
        assert_eq!(configure_global_voice_at(&bundle, EXECUTABLE, true), Ok(()));
        assert_eq!(
            configure_global_voice_at(&bundle, EXECUTABLE, false),
            Ok(())
        );
        assert_eq!(
            fs::read_to_string(&record).unwrap(),
            "--configure-global-voice enable|unset|unset|unset\n--configure-global-voice disable|unset|unset|unset\n"
        );
    }

    #[test]
    fn global_voice_configuration_reports_categories() {
        let root = tempfile::tempdir().unwrap();
        let (old, record) = synthetic_bundle(&root.path().join("old"), false, 0);
        assert_eq!(
            configure_global_voice_at(&old, EXECUTABLE, true),
            Err("input_method_update_required".into())
        );
        assert!(!record.exists());
        let (failing, _) = synthetic_bundle(&root.path().join("failing"), true, 3);
        assert_eq!(
            configure_global_voice_at(&failing, EXECUTABLE, true),
            Err("background_setup_failed".into())
        );
        let missing = root.path().join("missing");
        fs::create_dir_all(missing.join("Contents/Library/LaunchAgents")).unwrap();
        fs::write(missing.join(GLOBAL_VOICE_AGENT), b"synthetic").unwrap();
        assert_eq!(
            configure_global_voice_at(&missing, EXECUTABLE, true),
            Err("input_method_start_failed".into())
        );
    }

    #[test]
    fn global_voice_helper_wait_accepts_two_phases_and_reaps_a_timed_out_child() {
        let child = Command::new("/bin/sh")
            .args(["-c", "/bin/sleep 0.02; /bin/sleep 0.02"])
            .spawn()
            .unwrap();
        assert!(wait_for_background_setup(child, BACKGROUND_SETUP_TIMEOUT).is_ok());
        let child = Command::new("/bin/sh")
            .args(["-c", "exit 3"])
            .spawn()
            .unwrap();
        assert_eq!(
            wait_for_background_setup(child, Duration::from_secs(2)),
            Err("background_setup_failed".into())
        );
        let child = Command::new("/bin/sleep").arg("5").spawn().unwrap();
        let pid = child.id();
        let began = Instant::now();
        assert_eq!(
            wait_for_background_setup(child, Duration::from_millis(20)),
            Err("background_setup_timeout".into())
        );
        assert!(began.elapsed() < Duration::from_secs(2));
        assert!(!Command::new("/bin/kill")
            .args(["-0", &pid.to_string()])
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status()
            .unwrap()
            .success());
    }
}
