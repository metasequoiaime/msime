//! The library the NSGo desktop settings app loads (macOS, Windows, Linux): the generic dispatcher of `msime-host-api` behind four C entry points, plus the `settings.*` and platform methods only the desktop settings process needs.
//!
//! The app binds exactly these four names, never re-exported symbols of the rlib inside: `msime_settings_host_abi`, `msime_settings_host_init`, `msime_settings_host_call` and `msime_settings_host_string_free`. It calls init once before anything else, then `dispatch.describe` through call.

// The workspace denies unsafe code; this crate is a C ABI the settings app loads, so every pointer it accepts crosses a boundary the compiler cannot check.
#![allow(unsafe_code)]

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
use serde_json::{json, Value};
use std::ffi::{c_char, CString};
use std::path::{Path, PathBuf};
use std::sync::{OnceLock, PoisonError, RwLock};

/// The version of these four entry points.
pub const SETTINGS_HOST_ABI: i32 = 1;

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

/// # Safety
/// `pointer` is null with a zero `length`, or points to `length` readable bytes.
unsafe fn bytes<'a>(pointer: *const u8, length: usize) -> Option<&'a [u8]> {
    if length == 0 {
        Some(&[])
    } else if pointer.is_null() {
        None
    } else {
        // SAFETY: guaranteed by the caller.
        Some(unsafe { std::slice::from_raw_parts(pointer, length) })
    }
}

fn into_c(envelope: String) -> *mut c_char {
    // JSON escapes embedded NUL bytes.
    CString::new(envelope)
        .unwrap_or_else(|_| {
            CString::new(dispatch::envelope_err(
                "internal runtime failure",
                Value::Null,
            ))
            .expect("JSON contains no NUL")
        })
        .into_raw()
}

/// The version of these entry points: 1.
#[no_mangle]
pub extern "C" fn msime_settings_host_abi() -> i32 {
    SETTINGS_HOST_ABI
}

/// Initialize the settings host: `{platform, edition?, host_options_path?}` as UTF-8 JSON. Returns an envelope freed with `msime_settings_host_string_free`. Call it before anything else; calling it again replaces the params.
///
/// # Safety
/// `json` points to `length` readable bytes, or is null with a zero length.
#[no_mangle]
pub unsafe extern "C" fn msime_settings_host_init(json: *const u8, length: usize) -> *mut c_char {
    // SAFETY: guaranteed by the documented caller contract.
    let envelope = match unsafe { bytes(json, length) } {
        Some(request) => init(request),
        None => dispatch::invalid_params("settings_host.init", "request pointer is null"),
    };
    into_c(envelope)
}

/// `msime_client_call` of host-api: the same method names, params and envelopes.
///
/// # Safety
/// As `msime_client_call`: `method` points to `method_length` readable bytes; `params` to `params_length` readable bytes, or is null with a zero length.
#[no_mangle]
pub unsafe extern "C" fn msime_settings_host_call(
    method: *const u8,
    method_length: usize,
    params: *const u8,
    params_length: usize,
) -> *mut c_char {
    // SAFETY: forwarded under the same caller contract.
    unsafe { dispatch::msime_client_call(method, method_length, params, params_length) }
}

/// Release a string returned by `msime_settings_host_init` or `msime_settings_host_call`.
///
/// # Safety
/// `value` is null or a still-owned pointer returned by this library.
#[no_mangle]
pub unsafe extern "C" fn msime_settings_host_string_free(value: *mut c_char) {
    // SAFETY: forwarded under the same caller contract.
    unsafe { msime_host_api::msime_client_string_free(value) }
}

#[cfg(test)]
mod tests;
