//! Linux setup methods (`linux.*`): first-run setup and the dictionary update through the packaged `msime-linux-setup`, with `linux_setup.stage {stage}` and `linux_setup.output {line, error}` events on the job, the manual download list, the input method framework's own settings and a restart of the input method. The work is `msime_client_services::linux_setup`, which the Tauri shell calls too; this module parses params and turns its callbacks into events.
//!
//! - `linux.setup_status` (no params) -> `{prepared, stateDirectory, directoryOccupied, setupAvailable, dictionaryOutdated, registration, notes}` for the runtime options this process reads: the HostOptions document init named, else the fixed per-user locator.
//! - job `linux.run_setup {download, cloud_candidates}` -> the same status after the setup, with `registration` and `notes`; `setup_unavailable`, `setup_directory_exists`, `setup_running`, `setup_failed`, `setup_timeout`.
//! - job `linux.run_dictionary_update` (no params) -> the status after `--update --download`, once the runtime resources check out again (`resources_not_ready` otherwise).
//! - `linux.dictionary_downloads` (no params) -> `{directory, artifacts:[{name, url, mirrorUrl, size, sha256}]}` from `--list-downloads --json`.
//! - `linux.open_fcitx5_configtool`, `linux.open_input_method_settings` (no params) -> null, or `configtool_unavailable`.
//! - `linux.restart_input_method` (no params) -> null, or `restart_failed`.
//!
//! Registering installs the system input probe `settings.oobe_status` reports (`--status --json`).

use crate::registry::{register_desktop, set_system_input_probe, SystemInputStatus};
use msime_client_services::linux_setup::{self as setup, LinuxSetupError, SetupLine};
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::io::Read;
use std::path::{Path, PathBuf};
use std::sync::atomic::AtomicBool;

/// The stage event of a running setup or update: `{stage}`, one of `msime_client_services::linux_setup::STAGES`.
pub(crate) const STAGE_EVENT: &str = "linux_setup.stage";
/// A line the setup printed for people: `{line, error}`, `error` when it came on stderr.
pub(crate) const OUTPUT_EVENT: &str = "linux_setup.output";
/// The largest runtime options document read back for the readiness check, as the Tauri shell reads it.
const MAX_OPTIONS_BYTES: u64 = 1024 * 1024;

/// One setup or update at a time in this process, as in the Tauri window.
static RUNNING: AtomicBool = AtomicBool::new(false);

/// The runtime options this process reads: the HostOptions document init named, else the fixed per-user locator the Tauri shell falls back to.
pub(crate) fn options_path() -> Option<PathBuf> {
    crate::host_params()
        .and_then(|params| params.host_options_path)
        .or_else(setup::user_runtime_options)
}

/// The runtime options document at `path`, as the Tauri shell's `RuntimeOptionsState::snapshot` reads it: bounded, an object, without the skin catalog the Linux hosts drop before their own calls.
pub(crate) fn read_options(path: &Path) -> Option<Value> {
    let mut bytes = Vec::new();
    std::fs::File::open(path)
        .ok()?
        .take(MAX_OPTIONS_BYTES + 1)
        .read_to_end(&mut bytes)
        .ok()?;
    if bytes.len() as u64 > MAX_OPTIONS_BYTES {
        return None;
    }
    let mut document: Value = serde_json::from_slice(&bytes).ok()?;
    document.as_object_mut()?.remove("candidate_skin_catalog");
    Some(document)
}

fn answer<T: Serialize>(result: Result<T, LinuxSetupError>) -> String {
    match result.map(serde_json::to_value) {
        Ok(Ok(value)) => envelope_ok(value),
        Ok(Err(_)) => envelope_err("setup_failed", Value::Null),
        Err(error) => envelope_err(error.code, Value::Null),
    }
}

/// The params of a method that takes none: null or an empty object.
fn no_params(request: &Request<'_>) -> Result<(), String> {
    match request.parse::<Value>()? {
        Value::Null => Ok(()),
        Value::Object(object) if object.is_empty() => Ok(()),
        _ => Err(invalid_params(request.method, "takes no params")),
    }
}

fn setup_status(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    answer(Ok(setup::setup_status(options_path().as_deref())))
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct SetupParams {
    #[serde(default)]
    download: bool,
    #[serde(default)]
    cloud_candidates: bool,
}

/// The event callbacks of a job: stages and output lines go out tagged with it.
fn emitters<'a>(
    request: &'a Request<'a>,
) -> Option<(
    impl Fn(&'static str) + Sync + 'a,
    impl Fn(SetupLine) + Sync + 'a,
)> {
    let job = request.job?;
    Some((
        move |stage: &'static str| job.emit(STAGE_EVENT, json!({ "stage": stage })),
        move |line: SetupLine| {
            job.emit(
                OUTPUT_EVENT,
                json!({ "line": line.text, "error": line.error }),
            )
        },
    ))
}

fn run_setup(request: &Request<'_>) -> String {
    let params: SetupParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let Some((on_stage, on_output)) = emitters(request) else {
        return invalid_params(request.method, "runs as a job");
    };
    answer(setup::run_first_setup(
        &RUNNING,
        options_path().as_deref(),
        params.download,
        params.cloud_candidates,
        &on_stage,
        &on_output,
    ))
}

fn run_dictionary_update(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    let Some((on_stage, on_output)) = emitters(request) else {
        return invalid_params(request.method, "runs as a job");
    };
    let options = options_path();
    answer(setup::run_dictionary_update(
        &RUNNING,
        options.as_deref(),
        &on_stage,
        &on_output,
        || {
            options
                .as_deref()
                .and_then(read_options)
                .is_some_and(|document| msime_host_api::runtime_resources_ready(&document))
        },
    ))
}

fn dictionary_downloads(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    answer(setup::dictionary_downloads())
}

fn open_fcitx5_configtool(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    answer(setup::open_fcitx5_configtool())
}

fn open_input_method_settings(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    answer(setup::open_input_method_settings())
}

fn restart_input_method(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    answer(setup::restart_input_method())
}

fn system_input_probe() -> SystemInputStatus {
    let (enabled, current) = setup::input_method_status();
    SystemInputStatus { enabled, current }
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    let method = |name: &str, flags: Flags, handler: fn(&Request<'_>) -> String| {
        Method::new(name, Origin::SettingsHost, flags, handler).without_params()
    };
    register_desktop(method("linux.setup_status", Flags::NONE, setup_status));
    register_desktop(
        Method::new(
            "linux.run_setup",
            Origin::SettingsHost,
            Flags::JOB_REQUIRED,
            run_setup,
        )
        .with_args(&[
            Arg::new("download", Enc::Bool),
            Arg::new("cloud_candidates", Enc::Bool),
        ]),
    );
    register_desktop(method(
        "linux.run_dictionary_update",
        Flags::JOB_REQUIRED,
        run_dictionary_update,
    ));
    register_desktop(method(
        "linux.dictionary_downloads",
        Flags::JOB_ALLOWED,
        dictionary_downloads,
    ));
    register_desktop(method(
        "linux.open_fcitx5_configtool",
        Flags::NONE,
        open_fcitx5_configtool,
    ));
    register_desktop(method(
        "linux.open_input_method_settings",
        Flags::JOB_ALLOWED,
        open_input_method_settings,
    ));
    register_desktop(method(
        "linux.restart_input_method",
        Flags::JOB_ALLOWED,
        restart_input_method,
    ));
    set_system_input_probe(system_input_probe);
}

#[cfg(test)]
mod tests {
    use super::*;

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).unwrap()
    }

    #[test]
    fn linux_setup_methods_refuse_params_they_do_not_take_and_run_setup_only_as_a_job() {
        crate::registry::register_all();
        for method in [
            "linux.setup_status",
            "linux.run_dictionary_update",
            "linux.dictionary_downloads",
            "linux.open_fcitx5_configtool",
            "linux.open_input_method_settings",
            "linux.restart_input_method",
        ] {
            let answer = envelope(&msime_host_api::dispatch::call(method, br#"{"x":1}"#));
            assert_eq!(
                answer["error"], "dispatch_invalid_params",
                "{method}: {answer}"
            );
        }
        let answer = envelope(&msime_host_api::dispatch::call(
            "linux.run_setup",
            br#"{"download":false,"cloud_candidates":false}"#,
        ));
        assert_eq!(answer["error"], "dispatch_requires_job", "{answer}");
        let answer = envelope(&msime_host_api::dispatch::call(
            "linux.run_dictionary_update",
            b"null",
        ));
        assert_eq!(answer["error"], "dispatch_requires_job", "{answer}");
    }

    #[test]
    fn linux_setup_status_reports_the_runtime_options_of_this_process() {
        crate::registry::register_all();
        let answer = envelope(&msime_host_api::dispatch::call(
            "linux.setup_status",
            b"null",
        ));
        assert_eq!(answer["ok"], true, "{answer}");
        for key in [
            "prepared",
            "stateDirectory",
            "directoryOccupied",
            "setupAvailable",
            "dictionaryOutdated",
            "registration",
            "notes",
        ] {
            assert!(answer["value"].get(key).is_some(), "{key}: {answer}");
        }
    }

    #[test]
    fn linux_setup_options_are_read_back_without_the_skin_catalog_and_within_the_bound() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("runtime-options.json");
        std::fs::write(
            &path,
            br#"{"resources":"/r","candidate_skin_catalog":{"packages":[]}}"#,
        )
        .unwrap();
        assert_eq!(read_options(&path), Some(json!({"resources": "/r"})));
        std::fs::write(&path, b"[]").unwrap();
        assert_eq!(read_options(&path), None);
        std::fs::write(&path, vec![b' '; (MAX_OPTIONS_BYTES + 1) as usize]).unwrap();
        assert_eq!(read_options(&path), None);
        assert_eq!(read_options(&directory.path().join("missing.json")), None);
    }
}
