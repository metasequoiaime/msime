//! Linux data directory methods (`linux.*`): where the shared state lives, and moving it. The move is `msime_client_services::linux_data_directory`, which the Tauri shell calls too.
//!
//! - `linux.data_directory_status` (no params) -> `{path, isDefault}`: the `preferences_directory` of the runtime options this process reads, and whether it is the fixed default root.
//! - job `linux.data_directory_move {target}` -> `{path, isDefault, retainedOldData, inputMethodRestarted}`. `target` is the absolute directory the user picked. The input method is stopped first: the quiesce lease asks the IBus and Fcitx5 hosts to close their sessions and the exclusive dictionary lock keeps them closed for the whole copy; once the locators point at the copy the input method is restarted while they are still held. Errors: `data_directory_unavailable`, `data_directory_invalid`, `data_directory_not_empty`, `data_directory_busy`, `data_directory_move_failed`. The settings app holds the old paths afterwards and closes, as the Tauri window does.

use crate::linux_setup::{options_path, read_options};
use crate::registry::register_desktop;
use msime_client_services::linux_data_directory as data_directory;
use msime_client_services::linux_setup::restart_input_method;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde_json::Value;
use std::path::{Path, PathBuf};

/// The longest target path accepted.
const MAX_PATH_BYTES: usize = 16 * 1024;

fn unavailable() -> String {
    envelope_err("data_directory_unavailable", Value::Null)
}

fn status(request: &Request<'_>) -> String {
    match request.parse::<Value>() {
        Ok(Value::Null) => {}
        Ok(Value::Object(object)) if object.is_empty() => {}
        Ok(_) => return invalid_params(request.method, "takes no params"),
        Err(envelope) => return envelope,
    }
    let (Some(document), Some(default)) = (
        options_path().as_deref().and_then(read_options),
        data_directory::default_root(),
    ) else {
        return unavailable();
    };
    match data_directory::data_directory_status(&document, &default) {
        Ok(status) => serde_json::to_value(status).map_or_else(|_| unavailable(), envelope_ok),
        Err(code) => envelope_err(code, Value::Null),
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct MoveParams {
    target: String,
}

fn move_directory(request: &Request<'_>) -> String {
    let params: MoveParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    if params.target.len() > MAX_PATH_BYTES || !Path::new(&params.target).is_absolute() {
        return envelope_err("data_directory_invalid", Value::Null);
    }
    let target = PathBuf::from(params.target);
    let options = options_path();
    let (Some(document), Some(default)) = (
        options.as_deref().and_then(read_options),
        data_directory::default_root(),
    ) else {
        return unavailable();
    };
    let result = data_directory::move_data_directory(
        &document,
        options.as_deref(),
        &target,
        &default,
        data_directory::hold_hosts_for_move,
        || match restart_input_method() {
            Ok(()) => true,
            Err(error) => {
                eprintln!(
                    "msime-settings-host: data directory moved, but restarting the input method failed ({})",
                    error.code
                );
                false
            }
        },
    );
    match result {
        Ok(moved) => serde_json::to_value(moved).map_or_else(
            |_| envelope_err("data_directory_move_failed", Value::Null),
            envelope_ok,
        ),
        Err(code) => envelope_err(code, Value::Null),
    }
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    register_desktop(
        Method::new(
            "linux.data_directory_status",
            Origin::SettingsHost,
            Flags::NONE,
            status,
        )
        .without_params(),
    );
    register_desktop(
        Method::new(
            "linux.data_directory_move",
            Origin::SettingsHost,
            Flags::JOB_REQUIRED,
            move_directory,
        )
        .with_args(&[Arg::new("target", Enc::Text)]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).unwrap()
    }

    #[test]
    fn linux_data_directory_moves_only_as_a_job_and_only_to_an_absolute_target() {
        crate::registry::register_all();
        let answer = envelope(&msime_host_api::dispatch::call(
            "linux.data_directory_move",
            br#"{"target":"/tmp/nowhere"}"#,
        ));
        assert_eq!(answer["error"], "dispatch_requires_job", "{answer}");
        let request = Request {
            method: "linux.data_directory_move",
            params: br#"{"target":"relative"}"#,
            job: None,
        };
        assert_eq!(
            envelope(&move_directory(&request))["error"],
            "data_directory_invalid"
        );
        let request = Request {
            method: "linux.data_directory_move",
            params: br#"{"path":"/x"}"#,
            job: None,
        };
        assert_eq!(
            envelope(&move_directory(&request))["error"],
            "dispatch_invalid_params"
        );
    }
}
