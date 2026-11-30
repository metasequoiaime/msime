//! Rust 对照测试用的桌面设置宿主，由 `msime-host-bridge` 静态链接。

mod registry;
mod settings;

#[cfg(target_os = "macos")]
mod macos_apps;
#[cfg(target_os = "macos")]
mod macos_input;
#[cfg(target_os = "macos")]
mod macos_quiesce;
#[cfg(target_os = "macos")]
mod macos_shell;
#[cfg(target_os = "macos")]
mod macos_translation;
#[cfg(target_os = "macos")]
mod macos_typing_statistics;

// Its resolution and openers take their environment as arguments, so its tests run on every host.
#[cfg(any(windows, test))]
mod windows_shell;

#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
mod linux_credentials;
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
mod linux_data_directory;
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
mod linux_dictionary;
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
mod linux_runtime;
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
mod linux_setup;
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
mod linux_shell;

mod desktop_monitor;
mod desktop_voice;

use msime_client_core::edition::Edition;
use msime_client_core::host_surface::HostPlatform;
use msime_host_api::dispatch;
use serde::Deserialize;
use serde_json::json;
use std::path::{Path, PathBuf};
use std::sync::{OnceLock, PoisonError, RwLock};

/// 对照测试的 `dispatch.describe` 设置宿主版本。
const SETTINGS_HOST_ABI: i32 = 1;

/// What the settings app told init about the process it runs in.
#[derive(Clone, Debug)]
pub struct HostParams {
    pub platform: HostPlatform,
    /// The edition the app was packaged for; `None` when init named none.
    pub edition: Option<&'static Edition>,
    /// The HostOptions document the launcher passed (`MSIME_CLIENT_HOST_OPTIONS`), absolute.
    pub host_options_path: Option<PathBuf>,
}

fn params_slot() -> &'static RwLock<Option<HostParams>> {
    static PARAMS: OnceLock<RwLock<Option<HostParams>>> = OnceLock::new();
    PARAMS.get_or_init(|| RwLock::new(None))
}

/// The params of the last successful init; `None` before init.
pub fn host_params() -> Option<HostParams> {
    params_slot()
        .read()
        .unwrap_or_else(PoisonError::into_inner)
        .clone()
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct InitRequest {
    platform: String,
    #[serde(default)]
    edition: Option<String>,
    #[serde(default)]
    host_options_path: Option<String>,
}

/// The platform this library was built for; init refuses any other.
fn compiled_platform() -> Option<HostPlatform> {
    if cfg!(target_os = "macos") {
        Some(HostPlatform::Macos)
    } else if cfg!(target_os = "windows") {
        Some(HostPlatform::Windows)
    } else if cfg!(all(target_os = "linux", not(target_env = "ohos"))) {
        Some(HostPlatform::Linux)
    } else {
        None
    }
}

/// Init in Rust terms: validate the request, record it, and register the desktop methods once. Returns the envelope.
pub fn init(request: &[u8]) -> String {
    dispatch::catch(|| {
        let request: InitRequest = match serde_json::from_slice(request) {
            Ok(request) => request,
            Err(error) => {
                return dispatch::invalid_params("settings_host.init", &error.to_string())
            }
        };
        let Ok(platform) = HostPlatform::parse(&request.platform) else {
            return dispatch::invalid_params("settings_host.init", "unknown platform");
        };
        if Some(platform) != compiled_platform() {
            return dispatch::invalid_params(
                "settings_host.init",
                "platform is not the one this library was built for",
            );
        }
        let edition = match request.edition.as_deref() {
            None => None,
            Some(id) => match Edition::by_id(id) {
                Some(edition) => Some(edition),
                None => return dispatch::invalid_params("settings_host.init", "unknown edition"),
            },
        };
        let host_options_path = match request.host_options_path {
            None => None,
            Some(path) if Path::new(&path).is_absolute() => Some(PathBuf::from(path)),
            Some(_) => {
                return dispatch::invalid_params(
                    "settings_host.init",
                    "host_options_path must be absolute",
                );
            }
        };
        *params_slot()
            .write()
            .unwrap_or_else(PoisonError::into_inner) = Some(HostParams {
            platform,
            edition,
            host_options_path,
        });
        // The release date this library's build script resolved (build.rs), for support.app_info.
        dispatch::set_release_date(env!("MSIME_APP_RELEASE_DATE"));
        dispatch::ensure_initialized();
        registry::register_all();
        dispatch::set_settings_host(SETTINGS_HOST_ABI as u32, &request.platform);
        dispatch::envelope_ok(json!({
            "settings_host": SETTINGS_HOST_ABI,
            "platform": request.platform,
        }))
    })
}

#[cfg(test)]
mod tests;
