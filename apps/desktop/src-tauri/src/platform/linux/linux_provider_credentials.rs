//! Linux provider credential files, for the Tauri settings page.
//!
//! The files, their validation and the voice socket unit live in `msime_client_providers::credentials_file`, shared with the NSGo settings app's `linux.*` methods in `msime-settings-host`; these commands only move the blocking work off the async runtime and turn its error into the page's error code. The page only learns which providers have a credential and the endpoint and model each one is bound to; secrets travel from the webview into this process and never back.

use msime_client_providers::credentials_file::{
    self, CredentialError, ProviderCredentialStatus, VoiceCredential, VoiceKind, VoiceSaveResponse,
};
use std::path::Path;

/// Enable the voice socket unit; see `credentials_file::enable_voice_service`. The local speech models enable it too once a model is installed.
pub(crate) fn enable_voice_service() -> bool {
    credentials_file::enable_voice_service()
}

async fn run<T, F>(operation: F) -> Result<T, crate::CommandError>
where
    T: Send + 'static,
    F: FnOnce(&Path) -> Result<T, CredentialError> + Send + 'static,
{
    tauri::async_runtime::spawn_blocking(move || {
        let directory = credentials_file::config_directory()?;
        operation(&directory)
    })
    .await
    .map_err(|_| crate::CommandError {
        code: "provider_credentials_storage",
    })?
    .map_err(|error| crate::CommandError { code: error.code() })
}

#[tauri::command]
pub async fn provider_credentials_status() -> Result<ProviderCredentialStatus, crate::CommandError>
{
    run(credentials_file::status_in).await
}

#[tauri::command]
pub async fn save_ai_provider_credential(
    provider: String,
    endpoint: String,
    model: String,
    token: Option<String>,
) -> Result<ProviderCredentialStatus, crate::CommandError> {
    run(move |directory| {
        credentials_file::save_ai_in(directory, &provider, &endpoint, &model, token.as_deref())?;
        credentials_file::status_in(directory)
    })
    .await
}

#[tauri::command]
pub async fn clear_ai_provider_credential(
    provider: String,
) -> Result<ProviderCredentialStatus, crate::CommandError> {
    run(move |directory| {
        credentials_file::clear_ai_in(directory, &provider)?;
        credentials_file::status_in(directory)
    })
    .await
}

#[tauri::command]
pub async fn save_tencent_provider_credential(
    secret_id: Option<String>,
    secret_key: Option<String>,
    region: String,
) -> Result<ProviderCredentialStatus, crate::CommandError> {
    run(move |directory| {
        credentials_file::save_tencent_in(
            directory,
            secret_id.as_deref(),
            secret_key.as_deref(),
            &region,
        )?;
        credentials_file::status_in(directory)
    })
    .await
}

#[tauri::command]
pub async fn clear_tencent_provider_credential(
) -> Result<ProviderCredentialStatus, crate::CommandError> {
    run(|directory| {
        credentials_file::clear_tencent_in(directory)?;
        credentials_file::status_in(directory)
    })
    .await
}

#[tauri::command]
#[allow(clippy::too_many_arguments)]
pub async fn save_voice_provider_credential(
    kind: String,
    provider: String,
    endpoint: String,
    model: String,
    token: Option<String>,
    app_key: Option<String>,
    resource_id: String,
    auth_mode: String,
) -> Result<VoiceSaveResponse, crate::CommandError> {
    run(move |directory| {
        credentials_file::save_voice_and_enable(
            directory,
            &VoiceCredential {
                kind: VoiceKind::parse(&kind)?,
                provider: &provider,
                endpoint: &endpoint,
                model: &model,
                token: token.as_deref(),
                app_key: app_key.as_deref(),
                resource_id: &resource_id,
                auth_mode: &auth_mode,
            },
        )
    })
    .await
}

#[tauri::command]
pub async fn clear_voice_provider_credential(
    kind: String,
    provider: String,
) -> Result<VoiceSaveResponse, crate::CommandError> {
    run(move |directory| {
        credentials_file::clear_voice_and_report(directory, VoiceKind::parse(&kind)?, &provider)
    })
    .await
}
