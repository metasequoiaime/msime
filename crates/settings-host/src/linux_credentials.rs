//! Linux provider credentials methods (`linux.*`), backed by the credentials file in `msime-client-providers`.
//!
//! On Linux the AI, Tencent Cloud and voice credentials live in the user's provider services' owner-only files under `$XDG_CONFIG_HOME/msime-client`, not in the shared preferences (see `msime_client_providers::credentials_file`, which the Tauri shell's commands call too). These methods are the NSGo settings app's way to them:
//!
//! - `linux.provider_credentials_status` → the status: which providers have a credential and what each is bound to, never a secret.
//! - `linux.save_ai_credential {provider, endpoint, model, token?}` and `linux.clear_ai_credential {provider}` → the status.
//! - `linux.save_tencent_credential {secret_id?, secret_key?, region}` and `linux.clear_tencent_credential` → the status.
//! - `linux.save_voice_credential {kind, provider, endpoint, model, token?, app_key?, resource_id, auth_mode}` and `linux.clear_voice_credential {kind, provider}` → `{status, serviceUpdated}`.
//!
//! An absent secret keeps the stored one, so a rebinding or a region change needs no key. Failures answer the file module's codes (`provider_credentials_*`), which the page maps to its messages. Secrets travel into this process and never back: no answer carries one.

use crate::registry::register_desktop;
use msime_client_providers::credentials_file::{self, CredentialError, VoiceCredential, VoiceKind};
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::path::Path;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct SaveAi {
    provider: String,
    endpoint: String,
    model: String,
    #[serde(default)]
    token: Option<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ClearAi {
    provider: String,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct SaveTencent {
    #[serde(default)]
    secret_id: Option<String>,
    #[serde(default)]
    secret_key: Option<String>,
    region: String,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct SaveVoice {
    kind: String,
    provider: String,
    endpoint: String,
    model: String,
    #[serde(default)]
    token: Option<String>,
    #[serde(default)]
    app_key: Option<String>,
    resource_id: String,
    auth_mode: String,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ClearVoice {
    kind: String,
    provider: String,
}

/// The envelope of `operation` run in the user's credentials directory.
fn in_directory<T: Serialize>(
    operation: impl FnOnce(&Path) -> Result<T, CredentialError>,
) -> String {
    let result = credentials_file::config_directory().and_then(|directory| operation(&directory));
    match result {
        Ok(value) => match serde_json::to_value(value) {
            Ok(value) => envelope_ok(value),
            Err(_) => envelope_err(CredentialError::Storage.code(), Value::Null),
        },
        Err(error) => envelope_err(error.code(), Value::Null),
    }
}

fn status(_request: &Request<'_>) -> String {
    in_directory(credentials_file::status_in)
}

fn save_ai(request: &Request<'_>) -> String {
    let params: SaveAi = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    in_directory(|directory| {
        credentials_file::save_ai_in(
            directory,
            &params.provider,
            &params.endpoint,
            &params.model,
            params.token.as_deref(),
        )?;
        credentials_file::status_in(directory)
    })
}

fn clear_ai(request: &Request<'_>) -> String {
    let params: ClearAi = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    in_directory(|directory| {
        credentials_file::clear_ai_in(directory, &params.provider)?;
        credentials_file::status_in(directory)
    })
}

fn save_tencent(request: &Request<'_>) -> String {
    let params: SaveTencent = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    in_directory(|directory| {
        credentials_file::save_tencent_in(
            directory,
            params.secret_id.as_deref(),
            params.secret_key.as_deref(),
            &params.region,
        )?;
        credentials_file::status_in(directory)
    })
}

fn clear_tencent(_request: &Request<'_>) -> String {
    in_directory(|directory| {
        credentials_file::clear_tencent_in(directory)?;
        credentials_file::status_in(directory)
    })
}

fn save_voice(request: &Request<'_>) -> String {
    let params: SaveVoice = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    in_directory(|directory| {
        credentials_file::save_voice_and_enable(
            directory,
            &VoiceCredential {
                kind: VoiceKind::parse(&params.kind)?,
                provider: &params.provider,
                endpoint: &params.endpoint,
                model: &params.model,
                token: params.token.as_deref(),
                app_key: params.app_key.as_deref(),
                resource_id: &params.resource_id,
                auth_mode: &params.auth_mode,
            },
        )
    })
}

fn clear_voice(request: &Request<'_>) -> String {
    let params: ClearVoice = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    in_directory(|directory| {
        credentials_file::clear_voice_and_report(
            directory,
            VoiceKind::parse(&params.kind)?,
            &params.provider,
        )
    })
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    let method = |name: &'static str, handler: fn(&Request<'_>) -> String| {
        Method::new(name, Origin::SettingsHost, Flags::NONE, handler)
    };
    register_desktop(method("linux.provider_credentials_status", status).without_params());
    register_desktop(method("linux.save_ai_credential", save_ai).with_args(&[
        Arg::new("provider", Enc::Text),
        Arg::new("endpoint", Enc::Text),
        Arg::new("model", Enc::Text),
        Arg::new("token", Enc::OptText),
    ]));
    register_desktop(
        method("linux.clear_ai_credential", clear_ai).with_args(&[Arg::new("provider", Enc::Text)]),
    );
    register_desktop(
        method("linux.save_tencent_credential", save_tencent).with_args(&[
            Arg::new("secret_id", Enc::OptText),
            Arg::new("secret_key", Enc::OptText),
            Arg::new("region", Enc::Text),
        ]),
    );
    register_desktop(method("linux.clear_tencent_credential", clear_tencent).without_params());
    register_desktop(
        method("linux.save_voice_credential", save_voice).with_args(&[
            Arg::new("kind", Enc::Text),
            Arg::new("provider", Enc::Text),
            Arg::new("endpoint", Enc::Text),
            Arg::new("model", Enc::Text),
            Arg::new("token", Enc::OptText),
            Arg::new("app_key", Enc::OptText),
            Arg::new("resource_id", Enc::Text),
            Arg::new("auth_mode", Enc::Text),
        ]),
    );
    register_desktop(
        method("linux.clear_voice_credential", clear_voice)
            .with_args(&[Arg::new("kind", Enc::Text), Arg::new("provider", Enc::Text)]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).expect("envelope is JSON")
    }

    fn request<'a>(method: &'a str, params: &'a [u8]) -> Request<'a> {
        Request {
            method,
            params,
            job: None,
        }
    }

    /// The credentials directory is the environment's, so the tests that touch it run one at a time.
    static ENVIRONMENT: std::sync::Mutex<()> = std::sync::Mutex::new(());

    #[test]
    fn saves_through_the_file_module_and_never_answers_a_secret() {
        let _guard = ENVIRONMENT
            .lock()
            .unwrap_or_else(|poison| poison.into_inner());
        let home = tempfile::tempdir().unwrap();
        std::env::set_var("XDG_CONFIG_HOME", home.path());
        let saved = envelope(&save_ai(&request(
            "linux.save_ai_credential",
            br#"{"provider":"deepseek","endpoint":"https://api.deepseek.com/chat/completions","model":"deepseek-chat","token":"sk-synthetic"}"#,
        )));
        assert_eq!(saved["ok"], true, "{saved}");
        assert_eq!(saved["value"]["ai"][0]["provider"], "deepseek");
        assert!(!saved.to_string().contains("sk-synthetic"));
        let directory = credentials_file::config_directory().unwrap();
        let file = std::fs::read_dir(&directory)
            .unwrap()
            .map(|entry| entry.unwrap().path())
            .find(|path| {
                path.file_name()
                    .is_some_and(|name| name == "ai-provider.json")
            })
            .unwrap();
        assert_eq!(
            std::fs::metadata(&file).unwrap().permissions().mode() & 0o777,
            0o600
        );

        let tencent = envelope(&save_tencent(&request(
            "linux.save_tencent_credential",
            br#"{"secret_id":"AKIDsynthetic","secret_key":"synthetic-key","region":"ap-shanghai"}"#,
        )));
        assert_eq!(tencent["value"]["tencent"]["region"], "ap-shanghai");
        assert!(!tencent.to_string().contains("synthetic-key"));
        let missing = envelope(&clear_ai(&request(
            "linux.clear_ai_credential",
            br#"{"provider":"deepseek"}"#,
        )));
        assert_eq!(missing["value"]["ai"], serde_json::json!([]));
        let refused = envelope(&save_tencent(&request(
            "linux.save_tencent_credential",
            br#"{"secret_key":"<placeholder>","region":"ap-shanghai"}"#,
        )));
        assert_eq!(refused["error"], "provider_credentials_invalid_secret");
        let status = envelope(&super::status(&request(
            "linux.provider_credentials_status",
            b"null",
        )));
        assert_eq!(status["value"]["tencentInvalid"], false);
        std::env::remove_var("XDG_CONFIG_HOME");
    }

    #[test]
    fn refuses_unknown_members_and_kinds() {
        let _guard = ENVIRONMENT
            .lock()
            .unwrap_or_else(|poison| poison.into_inner());
        let extra = envelope(&clear_ai(&request(
            "linux.clear_ai_credential",
            br#"{"provider":"deepseek","token":"x"}"#,
        )));
        assert_eq!(extra["error"], "dispatch_invalid_params");
        let home = tempfile::tempdir().unwrap();
        std::env::set_var("XDG_CONFIG_HOME", home.path());
        let kind = envelope(&clear_voice(&request(
            "linux.clear_voice_credential",
            br#"{"kind":"speech","provider":"openai"}"#,
        )));
        assert_eq!(kind["error"], "provider_credentials_invalid_provider");
        std::env::set_var("XDG_CONFIG_HOME", "relative");
        let location = envelope(&super::status(&request(
            "linux.provider_credentials_status",
            b"null",
        )));
        assert_eq!(location["error"], "provider_credentials_location");
        std::env::remove_var("XDG_CONFIG_HOME");
    }
}
