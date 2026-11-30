//! macOS input source methods (`macos.*`): which modes of this input method the user has in the system's input source list, and the shuangpin key map switch the input method kept in its own defaults before it became a shared preference. Both only read: the installed bundle answers `--enabled-input-modes` (it asks TIS and writes nothing), and `defaults read` / `defaults export` ask cfprefsd. They also feed `settings.oobe_status` whether the input method is enabled.
//!
//! Ported from the Tauri settings' `macos_input_source.rs` (`enabled_input_modes`, `input_source_enabled`) and `lib.rs` (`load_macos_shuangpin_keymap`), with the edition taken from what init named instead of the Tauri bundle.

use crate::registry::{register_desktop, set_system_input_probe, SystemInputStatus};
use msime_client_core::edition::{Edition, MacosIdentity};
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Flags, Method, Origin, Request,
};
use serde_json::Value;
use std::io::{Read, Write};
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

/// The input methods every user shares.
const SYSTEM_INPUT_METHODS: &str = "/Library/Input Methods";
/// How long the installed input method may take to answer a probe.
const PROBE_TIMEOUT: Duration = Duration::from_secs(5);
/// `--enabled-input-modes` prints a dozen identifiers of under a hundred bytes.
const ENABLED_MODES_PROBE_MAX_BYTES: usize = 16 * 1024;
/// Largest exported preference domain read.
const MAX_INPUT_SOURCE_PREFERENCES_BYTES: usize = 1024 * 1024;
/// Largest Info.plist read while checking the installed bundle.
const MAX_INFO_PLIST_BYTES: u64 = 1024 * 1024;
/// Largest answer of `defaults read` for one boolean.
const MAX_DEFAULTS_VALUE_BYTES: usize = 1024;
/// Largest HostOptions document read.
const MAX_HOST_OPTIONS_BYTES: u64 = 1024 * 1024;
/// The input method's own defaults key the shuangpin key map switch lived under before the shared preference `shuangpin_keymap_hint`.
const SHUANGPIN_KEYMAP_DEFAULTS_KEY: &str = "MSIMEClientShuangpinKeymap";

/// The preference lists macOS records enabled input sources in: current releases keep third-party input methods in `com.apple.inputsources`, older ones in the HIToolbox list.
const ENABLED_INPUT_SOURCE_LISTS: [(&str, &str); 2] = [
    (
        "com.apple.inputsources",
        "AppleEnabledThirdPartyInputSources",
    ),
    ("com.apple.HIToolbox", "AppleEnabledInputSources"),
];

/// The edition the settings speak for: the one init named, else the HostOptions document's, else full.
fn edition() -> &'static Edition {
    edition_from(crate::host_params())
}

/// `edition` for the given init params (`None` before init).
fn edition_from(params: Option<crate::HostParams>) -> &'static Edition {
    if let Some(edition) = params.as_ref().and_then(|params| params.edition) {
        return edition;
    }
    params
        .and_then(|params| params.host_options_path)
        .and_then(|path| read_host_options(&path))
        .and_then(|document| Edition::of_host_options(&document))
        .unwrap_or_else(Edition::full)
}

fn read_host_options(path: &Path) -> Option<Value> {
    let mut text = Vec::new();
    std::fs::File::open(path)
        .ok()?
        .take(MAX_HOST_OPTIONS_BYTES)
        .read_to_end(&mut text)
        .ok()?;
    serde_json::from_slice(&text).ok()
}

fn identity() -> Option<&'static MacosIdentity> {
    edition().macos()
}

/// Read a child's standard output up to `maximum` bytes; `None` when it is longer, unreadable or the child fails.
fn bounded_child_output(child: &mut std::process::Child, maximum: usize) -> Option<Vec<u8>> {
    let stdout = child.stdout.take()?;
    let mut bytes = Vec::with_capacity(maximum.min(8 * 1024));
    let read = stdout
        .take((maximum.saturating_add(1)) as u64)
        .read_to_end(&mut bytes);
    let oversized = bytes.len() > maximum;
    if read.is_err() || oversized {
        let _ = child.kill();
    }
    let status = child.wait().ok()?;
    if read.is_err() || oversized || !status.success() {
        return None;
    }
    Some(bytes)
}

fn bounded_command_output(command: &mut Command, maximum: usize) -> Option<Vec<u8>> {
    let mut child = command
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    bounded_child_output(&mut child, maximum)
}

/// The installed input method bundle of this edition: the user's copy first, then the system one, as the input method itself is found. A symlink or a file in its place counts as none.
fn installed_bundle(identity: &MacosIdentity) -> Option<PathBuf> {
    let name = identity.input_method_bundle_name();
    let user = std::env::var_os("HOME")
        .map(PathBuf::from)
        .filter(|home| home.is_absolute())
        .map(|home| home.join("Library/Input Methods").join(&name));
    let system = Path::new(SYSTEM_INPUT_METHODS).join(&name);
    user.into_iter()
        .chain(std::iter::once(system))
        .find(|bundle| {
            std::fs::symlink_metadata(bundle)
                .is_ok_and(|metadata| metadata.is_dir() && !metadata.file_type().is_symlink())
        })
}

/// The bundle's executable, when the bundle is this edition's input method: a real executable and an Info.plist naming its bundle id.
fn bundle_executable(bundle: &Path, identity: &MacosIdentity) -> Option<PathBuf> {
    let info = bundle.join("Contents/Info.plist");
    let executable = bundle
        .join("Contents/MacOS")
        .join(&identity.input_method_name);
    for path in [&info, &executable] {
        let metadata = std::fs::symlink_metadata(path).ok()?;
        if !metadata.is_file() {
            return None;
        }
    }
    let mut plist = Vec::new();
    std::fs::File::open(&info)
        .ok()?
        .take(MAX_INFO_PLIST_BYTES)
        .read_to_end(&mut plist)
        .ok()?;
    String::from_utf8_lossy(&plist)
        .contains(&identity.input_method_bundle_id)
        .then_some(executable)
}

/// Run `executable argument` and return its output when it exits successfully within `timeout`. The output is smaller than a pipe buffer, so the child never blocks writing it before it exits.
fn probe_output(
    executable: &Path,
    argument: &str,
    timeout: Duration,
    maximum: usize,
) -> Option<Vec<u8>> {
    let mut child = Command::new(executable)
        .arg(argument)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let deadline = Instant::now() + timeout;
    loop {
        match child.try_wait() {
            Ok(Some(_)) => return bounded_child_output(&mut child, maximum),
            Ok(None) if Instant::now() < deadline => std::thread::sleep(Duration::from_millis(20)),
            Ok(None) | Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return None;
            }
        }
    }
}

/// One identifier a line; only this input method's modes, which start with its bundle id and a dot.
fn enabled_modes_from_probe_output(output: &[u8], bundle_id: &str) -> Option<Vec<String>> {
    let prefix = format!("{bundle_id}.");
    Some(
        std::str::from_utf8(output)
            .ok()?
            .lines()
            .map(str::trim)
            .filter(|line| line.starts_with(&prefix))
            .map(str::to_owned)
            .collect(),
    )
}

/// The modes of this input method in one input source list's JSON, such as `app.msime.inputmethod.MetasequoiaIME.Cantonese`.
fn enabled_modes_in_input_source_list(json: &[u8], bundle_id: &str) -> Option<Vec<String>> {
    let list: Value = serde_json::from_slice(json).ok()?;
    Some(
        list.as_array()?
            .iter()
            .filter(|entry| entry.get("Bundle ID").and_then(Value::as_str) == Some(bundle_id))
            .filter_map(|entry| entry.get("Input Mode")?.as_str().map(str::to_owned))
            .collect(),
    )
}

/// Whether one input source list's JSON has this input method at all.
fn enabled_in_input_source_list(json: &[u8], bundle_id: &str) -> Option<bool> {
    let list: Value = serde_json::from_slice(json).ok()?;
    Some(
        list.as_array()?
            .iter()
            .any(|entry| entry.get("Bundle ID").and_then(Value::as_str) == Some(bundle_id)),
    )
}

/// One list of a preference domain as JSON, through `defaults export` (cfprefsd, which is current where the plist file lags) and `plutil`.
fn preference_list_json(domain: &str, key: &str) -> Option<Vec<u8>> {
    let exported = bounded_command_output(
        Command::new("/usr/bin/defaults").args(["export", domain, "-"]),
        MAX_INPUT_SOURCE_PREFERENCES_BYTES,
    )?;
    let mut plutil = Command::new("/usr/bin/plutil")
        .args(["-extract", key, "json", "-o", "-", "-"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    plutil.stdin.take()?.write_all(&exported).ok()?;
    bounded_child_output(&mut plutil, MAX_INPUT_SOURCE_PREFERENCES_BYTES)
}

/// Sorted and without duplicates; `None` stays `None`.
fn normalized(modes: Option<Vec<String>>) -> Option<Vec<String>> {
    let mut modes = modes?;
    modes.sort();
    modes.dedup();
    Some(modes)
}

/// The enabled modes of this input method. The installed bundle is asked first: the preference lists only record the modes a user added by hand, while the ones enabled with the input method show as a single entry without `Input Mode`. Only when it cannot answer (not installed, too old for the argument, too slow) do the lists count; `None` when neither can be read.
fn enabled_input_modes(identity: &MacosIdentity) -> Option<Vec<String>> {
    let from_bundle = installed_bundle(identity)
        .and_then(|bundle| bundle_executable(&bundle, identity))
        .and_then(|executable| {
            probe_output(
                &executable,
                "--enabled-input-modes",
                PROBE_TIMEOUT,
                ENABLED_MODES_PROBE_MAX_BYTES,
            )
        })
        .and_then(|output| {
            enabled_modes_from_probe_output(&output, &identity.input_method_bundle_id)
        });
    normalized(from_bundle.or_else(|| {
        ENABLED_INPUT_SOURCE_LISTS
            .iter()
            .filter_map(|(domain, key)| {
                enabled_modes_in_input_source_list(
                    &preference_list_json(domain, key)?,
                    &identity.input_method_bundle_id,
                )
            })
            .reduce(|mut all, modes| {
                all.extend(modes);
                all
            })
    }))
}

/// Enabled when any list has this input method; `None` only when no list could be read.
fn enabled_in_any_list(lists: impl IntoIterator<Item = Option<bool>>) -> Option<bool> {
    lists
        .into_iter()
        .flatten()
        .reduce(|any, enabled| any || enabled)
}

/// Whether the user has this input method in the system's input source list, for `settings.oobe_status`.
fn system_input_status() -> SystemInputStatus {
    let enabled = identity().and_then(|identity| {
        enabled_in_any_list(ENABLED_INPUT_SOURCE_LISTS.iter().map(|(domain, key)| {
            enabled_in_input_source_list(
                &preference_list_json(domain, key)?,
                &identity.input_method_bundle_id,
            )
        }))
    });
    SystemInputStatus {
        enabled,
        current: None,
    }
}

/// The value `defaults read` printed for a boolean; an unset key reads as false, as `boolForKey:` does in the input method.
fn defaults_boolean(output: Option<&[u8]>) -> Option<bool> {
    let Some(output) = output else {
        return Some(false);
    };
    match String::from_utf8_lossy(output).trim() {
        "1" | "true" | "TRUE" | "YES" => Some(true),
        "0" | "false" | "FALSE" | "NO" => Some(false),
        _ => None,
    }
}

fn no_params(request: &Request<'_>) -> Result<(), String> {
    match request.parse::<Value>() {
        Ok(Value::Null) => Ok(()),
        Ok(Value::Object(object)) if object.is_empty() => Ok(()),
        _ => Err(invalid_params(request.method, "takes no params")),
    }
}

/// `macos.enabled_input_modes` → the full identifiers of this input method's modes in the input source list, sorted, or null when no list can be read.
fn enabled_input_modes_method(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    let Some(identity) = identity() else {
        return envelope_ok(Value::Null);
    };
    match enabled_input_modes(identity) {
        Some(modes) => envelope_ok(Value::from(modes)),
        None => envelope_ok(Value::Null),
    }
}

/// `macos.shuangpin_keymap_legacy` → the shuangpin key map switch the input method kept in its own defaults (`MSIMEClientShuangpinKeymap`), which it still follows while the shared preferences have no `shuangpin_keymap_hint`. Fails `unavailable` when `defaults` cannot run or prints something that is not a boolean.
fn shuangpin_keymap_legacy(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    let Some(identity) = identity() else {
        return envelope_err("unavailable", Value::Null);
    };
    let child = Command::new("/usr/bin/defaults")
        .args([
            "read",
            identity.input_method_bundle_id.as_str(),
            SHUANGPIN_KEYMAP_DEFAULTS_KEY,
        ])
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn();
    let Ok(mut child) = child else {
        return envelope_err("unavailable", Value::Null);
    };
    let output = bounded_child_output(&mut child, MAX_DEFAULTS_VALUE_BYTES);
    match defaults_boolean(output.as_deref()) {
        Some(value) => envelope_ok(Value::Bool(value)),
        None => envelope_err("unavailable", Value::Null),
    }
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    register_desktop(
        Method::new(
            "macos.enabled_input_modes",
            Origin::SettingsHost,
            Flags::NONE,
            enabled_input_modes_method,
        )
        .without_params(),
    );
    register_desktop(
        Method::new(
            "macos.shuangpin_keymap_legacy",
            Origin::SettingsHost,
            Flags::NONE,
            shuangpin_keymap_legacy,
        )
        .without_params(),
    );
    set_system_input_probe(system_input_status);
}

#[cfg(test)]
mod tests {
    use super::*;

    /// The editions that ship on macOS, each with its identifiers (`shared/contracts/editions.json`).
    fn macos_editions() -> Vec<(&'static Edition, &'static MacosIdentity)> {
        let editions: Vec<_> = Edition::all()
            .iter()
            .filter_map(|edition| Some((edition, edition.macos()?)))
            .collect();
        assert!(
            editions.len() > 1,
            "the edition table has several macOS editions"
        );
        editions
    }

    fn params(
        edition: Option<&'static Edition>,
        host_options_path: Option<PathBuf>,
    ) -> crate::HostParams {
        crate::HostParams {
            platform: msime_client_core::host_surface::HostPlatform::Macos,
            edition,
            host_options_path,
        }
    }

    #[test]
    fn each_edition_is_taken_from_init_then_from_host_options() {
        assert!(edition_from(None).is_full());
        assert!(edition_from(Some(params(None, None))).is_full());
        let root = tempfile::tempdir().unwrap();
        let unreadable = root.path().join("missing.json");
        assert!(edition_from(Some(params(None, Some(unreadable)))).is_full());
        for (edition, identity) in macos_editions() {
            let options = root.path().join(format!("{}.json", edition.id));
            let document = if edition.is_full() {
                serde_json::json!({})
            } else {
                serde_json::json!({ Edition::HOST_OPTIONS_KEY: edition.id })
            };
            std::fs::write(&options, document.to_string()).unwrap();
            assert_eq!(
                edition_from(Some(params(Some(edition), None))).macos(),
                Some(identity),
                "{}",
                edition.id
            );
            assert_eq!(
                edition_from(Some(params(None, Some(options.clone())))).macos(),
                Some(identity),
                "{}",
                edition.id
            );
            // init names the edition the app was packaged for, which wins over whatever the HostOptions document says.
            for (other, _) in macos_editions() {
                assert_eq!(
                    edition_from(Some(params(Some(other), Some(options.clone())))).id,
                    other.id
                );
            }
        }
    }

    #[test]
    fn the_probe_keeps_only_each_editions_own_modes() {
        let editions = macos_editions();
        let mut output = String::from("com.apple.keylayout.US\n");
        for (_, identity) in &editions {
            let id = &identity.input_method_bundle_id;
            output.push_str(&format!("{id}.Cantonese\n  {id}.Hans  \n{id}Other\n"));
        }
        for (edition, identity) in &editions {
            let id = &identity.input_method_bundle_id;
            assert_eq!(
                enabled_modes_from_probe_output(output.as_bytes(), id),
                Some(vec![format!("{id}.Cantonese"), format!("{id}.Hans")]),
                "{}",
                edition.id
            );
            assert_eq!(enabled_modes_from_probe_output(&[0xff, 0xfe], id), None);
        }
    }

    #[test]
    fn the_lists_name_each_editions_modes_and_presence() {
        let editions = macos_editions();
        let mut entries =
            vec![serde_json::json!({"Bundle ID": "com.other", "Input Mode": "com.other.Mode"})];
        for (_, identity) in &editions {
            let id = &identity.input_method_bundle_id;
            entries.push(
                serde_json::json!({"Bundle ID": id, "InputSourceKind": "Keyboard Input Method"}),
            );
            entries
                .push(serde_json::json!({"Bundle ID": id, "Input Mode": format!("{id}.Zhuyin")}));
        }
        let list = Value::from(entries.clone()).to_string();
        for (edition, identity) in &editions {
            let id = &identity.input_method_bundle_id;
            assert_eq!(
                enabled_modes_in_input_source_list(list.as_bytes(), id),
                Some(vec![format!("{id}.Zhuyin")]),
                "{}",
                edition.id
            );
            assert_eq!(
                enabled_in_input_source_list(list.as_bytes(), id),
                Some(true)
            );
            // Another edition installed beside this one does not make this one enabled.
            let others: Vec<Value> = entries
                .iter()
                .filter(|entry| entry["Bundle ID"] != id.as_str())
                .cloned()
                .collect();
            assert_eq!(
                others.len(),
                entries.len() - 2,
                "{} shares a bundle id",
                edition.id
            );
            let others = Value::from(others).to_string();
            assert_eq!(
                enabled_in_input_source_list(others.as_bytes(), id),
                Some(false)
            );
            assert_eq!(
                enabled_modes_in_input_source_list(others.as_bytes(), id),
                Some(Vec::new())
            );
            assert_eq!(enabled_in_input_source_list(b"[]", id), Some(false));
            assert_eq!(enabled_in_input_source_list(b"{}", id), None);
        }
        assert_eq!(
            normalized(Some(vec!["b".into(), "a".into(), "b".into()])),
            Some(vec!["a".to_owned(), "b".to_owned()])
        );
    }

    #[test]
    fn any_readable_list_decides_whether_it_is_enabled() {
        assert_eq!(enabled_in_any_list([None, None]), None);
        assert_eq!(enabled_in_any_list([Some(false), None]), Some(false));
        assert_eq!(enabled_in_any_list([Some(false), Some(true)]), Some(true));
    }

    #[test]
    fn an_unset_key_reads_as_off() {
        assert_eq!(defaults_boolean(None), Some(false));
        assert_eq!(defaults_boolean(Some(b"1\n")), Some(true));
        assert_eq!(defaults_boolean(Some(b"0\n")), Some(false));
        assert_eq!(defaults_boolean(Some(b"maybe")), None);
    }

    #[test]
    fn a_bundle_must_name_this_editions_input_method() {
        let editions = macos_editions();
        for (edition, identity) in &editions {
            let root = tempfile::tempdir().unwrap();
            let bundle = root.path().join(identity.input_method_bundle_name());
            let executable = bundle
                .join("Contents/MacOS")
                .join(&identity.input_method_name);
            std::fs::create_dir_all(bundle.join("Contents/MacOS")).unwrap();
            std::fs::write(&executable, b"x").unwrap();
            std::fs::write(
                bundle.join("Contents/Info.plist"),
                "CFBundleIdentifier=other",
            )
            .unwrap();
            assert_eq!(bundle_executable(&bundle, identity), None, "{}", edition.id);
            for (other, other_identity) in &editions {
                std::fs::write(
                    bundle.join("Contents/Info.plist"),
                    format!(
                        "CFBundleIdentifier={}",
                        other_identity.input_method_bundle_id
                    ),
                )
                .unwrap();
                let expected = (other.id == edition.id).then(|| executable.clone());
                assert_eq!(
                    bundle_executable(&bundle, identity),
                    expected,
                    "{} bundle declaring {}",
                    edition.id,
                    other.id
                );
            }
        }
    }

    #[test]
    fn the_methods_take_no_params() {
        crate::registry::register_all();
        let answer: Value = serde_json::from_str(&msime_host_api::dispatch::call(
            "macos.shuangpin_keymap_legacy",
            br#"{"x":1}"#,
        ))
        .unwrap();
        assert_eq!(answer["error"], "dispatch_invalid_params", "{answer}");
        let answer: Value = serde_json::from_str(&msime_host_api::dispatch::call(
            "macos.enabled_input_modes",
            br#"[1]"#,
        ))
        .unwrap();
        assert_eq!(answer["error"], "dispatch_invalid_params", "{answer}");
    }
}
