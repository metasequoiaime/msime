//! 原生设置页的三个 JSON 入口：读偏好、字段级补丁写偏好、控件规则。请求和响应都是 JSON，形状适合放进 `msime_rust_client` 函数表的 `msime_rust_client_json_entry`。
use super::with_bounded_bytes;
use crate::*;
use msime_client_core::host_surface::HostPlatform;
use msime_client_core::preferences::controls::{settings_controls, SettingsHost};
use msime_client_core::preferences::{InputScheme, PreferencesError};

/// 只带目录的请求最多这么大，与其他偏好入口对目录的上限相同，多出的是 JSON 外壳和模式列表。
const DIRECTORY_REQUEST_LIMIT: usize = 32 * 1024;

fn preferences_directory(value: &str) -> Result<&str, String> {
    if super::absolute_path(value) {
        Ok(value)
    } else {
        Err("preferences directory must be absolute".into())
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct LoadRequest {
    preferences_directory: String,
}

fn load_json(bytes: &[u8]) -> Result<Value, String> {
    let request: LoadRequest =
        serde_json::from_slice(bytes).map_err(|_| "invalid preferences load request")?;
    super::host::load_preferences_document(preferences_directory(&request.preferences_directory)?)
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct PatchRequest {
    preferences_directory: String,
    expected_revision: u64,
    patch: Value,
    #[serde(default)]
    preserve_quanpin_autocorrect: bool,
}

fn patch(bytes: &[u8]) -> Result<Value, String> {
    let request: PatchRequest =
        serde_json::from_slice(bytes).map_err(|_| "invalid preferences patch request")?;
    let store = PreferencesStore::new(preferences_directory(&request.preferences_directory)?);
    let saved = if request.preserve_quanpin_autocorrect {
        store.apply_quanpin_autocorrect_patch(request.expected_revision, &request.patch)
    } else {
        store.apply_patch(request.expected_revision, &request.patch)
    }
    .map_err(|error| match error {
        PreferencesError::Conflict => "conflict".to_owned(),
        other => other.to_string(),
    })?;
    // 与 msime_client_save_preferences 相同：关掉剪贴板历史的那次写入同时清空已存的历史。
    if !saved.preferences.clipboard_history {
        store
            .clear_disabled_clipboard_history()
            .map_err(|e| e.to_string())?;
    }
    serde_json::to_value(saved).map_err(|e| e.to_string())
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ControlsRequest {
    preferences_directory: String,
    platform: HostPlatform,
    enabled_input_modes: Vec<InputScheme>,
}

fn controls(bytes: &[u8]) -> Result<Value, String> {
    let request: ControlsRequest =
        serde_json::from_slice(bytes).map_err(|_| "invalid settings controls request")?;
    let store = PreferencesStore::new(preferences_directory(&request.preferences_directory)?);
    let snapshot = store.load().map_err(|e| e.to_string())?;
    let view = settings_controls(
        &snapshot.preferences,
        &SettingsHost {
            platform: request.platform,
            edition: store.edition(),
            enabled_input_modes: &request.enabled_input_modes,
        },
    );
    let mut value = serde_json::to_value(view).map_err(|e| e.to_string())?;
    value["revision"] = snapshot.revision.into();
    Ok(value)
}

/// 读偏好目录里的当前快照，JSON 请求 `{preferences_directory}`；与 `msime_client_load_preferences` 读法相同。
/// # Safety
/// `request` 指向 `length` 个可读字节，空指针被拒绝；响应用 `msime_client_string_free` 释放。
#[no_mangle]
pub unsafe extern "C" fn msime_client_preferences_load_json(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            DIRECTORY_REQUEST_LIMIT,
            "invalid preferences load request",
            load_json,
        )
    })
}

/// 在偏好锁内按修订号应用一个字段级补丁，见 `PreferencesStore::apply_patch`。
/// # Safety
/// `request` 指向 `length` 个可读字节，空指针被拒绝；响应用 `msime_client_string_free` 释放。
#[no_mangle]
pub unsafe extern "C" fn msime_client_preferences_patch(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            PREFERENCES_DOCUMENT_LIMIT,
            "invalid preferences patch request",
            patch,
        )
    })
}

/// 原生设置页各行的显示与可用状态，见 `msime_client_core::preferences::controls`。
/// # Safety
/// `request` 指向 `length` 个可读字节，空指针被拒绝；响应用 `msime_client_string_free` 释放。
#[no_mangle]
pub unsafe extern "C" fn msime_client_settings_controls(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            DIRECTORY_REQUEST_LIMIT,
            "invalid settings controls request",
            controls,
        )
    })
}

// 测试单独放在 tests.rs：platforms/macos/tests/settings/preference_coverage.py 跳过名为 tests.rs 的文件，测试里写到的偏好名不会被当成宿主在读它。
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct QuanpinAutocorrectRequest {
    quanpin: msime_client_core::preferences::QuanpinPreferences,
    edit: Option<QuanpinAutocorrectEdit>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct QuanpinAutocorrectEdit {
    key: String,
    enabled: bool,
}

/// 读取全拼纠错的有效值，并为宿主的现有按修订号保存流程构造局部修改。
/// # Safety
/// `request` 指向 `length` 个可读字节，响应用 `msime_client_string_free` 释放。
#[no_mangle]
pub unsafe extern "C" fn msime_client_quanpin_autocorrect(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    use msime_client_core::preferences::quanpin_autocorrect::{effective_values, update};

    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            2048,
            "invalid quanpin autocorrect request",
            |bytes| {
                let request: QuanpinAutocorrectRequest = serde_json::from_slice(bytes)
                    .map_err(|_| "invalid quanpin autocorrect request")?;
                let patch = request
                    .edit
                    .map(|edit| update(&request.quanpin, &edit.key, edit.enabled))
                    .transpose()
                    .map_err(|error| error.to_string())?
                    .unwrap_or_default();
                Ok(json!({"effective": effective_values(&request.quanpin), "patch": patch}))
            },
        )
    })
}

#[cfg(test)]
mod tests;
