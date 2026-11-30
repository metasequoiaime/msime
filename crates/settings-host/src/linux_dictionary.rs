//! Linux dictionary methods (`linux.*`).
//!
//! - `linux.read_aloud {text}` -> null: the 背单词 card's speaker, as the Tauri `read_aloud` command made it speak. The WebKitGTK of some distributions has no speech synthesis, so the settings run speech-dispatcher's own `spd-say` instead of linking a speech library; `settings.host_capabilities` reports `read_aloud` only while it is on `PATH`, and the page hides the speaker otherwise. Only the part the shared layer reads as English is spoken (`vocabulary::read_aloud`), and the call returns once `spd-say` started, without waiting for it to finish. Failures: `read_aloud_not_english` (nothing to read), `read_aloud_unavailable` (no `spd-say`), `read_aloud_failed` (it would not start).
//!
//! Dictionary writes need nothing Linux-specific here: `dictionary.settings` and `dictionary.sync` hold the IBus and Fcitx5 hosts off through the quiesce lease of `msime_client_services::dictionary::quiesce`, the same lease the Tauri shell put up, which both hosts watch on their timers.

use crate::registry::register_desktop;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde_json::Value;
use std::ffi::OsStr;
use std::path::{Path, PathBuf};

/// speech-dispatcher's command line.
const PROGRAM: &str = "spd-say";

/// The longest text accepted; the shared layer reads at most 64 characters of it anyway.
const MAX_TEXT_BYTES: usize = 64 * 1024;

/// The first executable `spd-say` in `path` (a `PATH` value). Only absolute directories count: an empty or relative entry names the current directory, which the settings app cannot trust.
fn program_on_path(path: Option<&OsStr>) -> Option<PathBuf> {
    std::env::split_paths(path?)
        .filter(|directory| directory.is_absolute())
        .map(|directory| directory.join(PROGRAM))
        .find(|candidate| is_executable(candidate))
}

fn is_executable(path: &Path) -> bool {
    use std::os::unix::fs::PermissionsExt;
    std::fs::metadata(path)
        .is_ok_and(|metadata| metadata.is_file() && metadata.permissions().mode() & 0o111 != 0)
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ReadAloudParams {
    text: String,
}

/// Why `text` cannot be spoken through `program`, or the arguments to run it with.
fn speech(text: &str, program: Option<PathBuf>) -> Result<(PathBuf, Vec<String>), &'static str> {
    use msime_client_services::vocabulary::read_aloud::read_aloud_text;
    let text = read_aloud_text(text, "").ok_or("read_aloud_not_english")?;
    let program = program.ok_or("read_aloud_unavailable")?;
    Ok((program, vec!["-l".into(), "en".into(), text]))
}

fn read_aloud(request: &Request<'_>) -> String {
    let params: ReadAloudParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    if params.text.len() > MAX_TEXT_BYTES {
        return msime_host_api::dispatch::invalid_params(request.method, "text is too long");
    }
    let (program, arguments) = match speech(
        &params.text,
        program_on_path(std::env::var_os("PATH").as_deref()),
    ) {
        Ok(command) => command,
        Err(code) => return envelope_err(code, Value::Null),
    };
    let child = std::process::Command::new(program)
        .args(arguments)
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::null())
        .stderr(std::process::Stdio::null())
        .spawn();
    match child {
        Ok(mut child) => {
            // Reaped on a thread of its own, so the call returns while it speaks.
            std::thread::spawn(move || {
                let _ = child.wait();
            });
            envelope_ok(Value::Null)
        }
        Err(_) => envelope_err("read_aloud_failed", Value::Null),
    }
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    register_desktop(
        Method::new(
            "linux.read_aloud",
            Origin::SettingsHost,
            Flags::NONE,
            read_aloud,
        )
        .with_args(&[Arg::new("text", Enc::Text)]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

    #[test]
    fn spd_say_is_found_only_in_absolute_directories_and_only_when_executable() {
        let root = tempfile::tempdir().unwrap();
        let bin = root.path().join("bin");
        std::fs::create_dir(&bin).unwrap();
        let path = std::env::join_paths([Path::new("relative"), root.path(), &bin]).unwrap();
        assert_eq!(program_on_path(Some(&path)), None);
        let program = bin.join(PROGRAM);
        std::fs::write(&program, "#!/bin/sh\n").unwrap();
        std::fs::set_permissions(&program, std::fs::Permissions::from_mode(0o644)).unwrap();
        assert_eq!(program_on_path(Some(&path)), None, "not executable");
        std::fs::set_permissions(&program, std::fs::Permissions::from_mode(0o755)).unwrap();
        assert_eq!(program_on_path(Some(&path)), Some(program));
        assert_eq!(program_on_path(None), None);
    }

    #[test]
    fn only_english_is_read_and_only_with_spd_say() {
        let program = PathBuf::from("/usr/bin/spd-say");
        assert_eq!(
            speech("面试", Some(program.clone())),
            Err("read_aloud_not_english")
        );
        assert_eq!(speech("interview", None), Err("read_aloud_unavailable"));
        assert_eq!(
            speech("  interview ", Some(program.clone())),
            Ok((program, vec!["-l".into(), "en".into(), "interview".into()]))
        );
    }

    #[test]
    fn is_described_with_one_text_argument() {
        crate::registry::register_all();
        let answer: Value = serde_json::from_str(&msime_host_api::dispatch::call(
            "linux.read_aloud",
            r#"{"text":"面试"}"#.as_bytes(),
        ))
        .unwrap();
        assert_eq!(answer["error"], "read_aloud_not_english", "{answer}");
        let refused: Value = serde_json::from_str(&msime_host_api::dispatch::call(
            "linux.read_aloud",
            br#"{"word":"x"}"#,
        ))
        .unwrap();
        assert_eq!(refused["error"], "dispatch_invalid_params", "{refused}");
    }
}
