//! 有状态 E2E codec 的正式边界；传输、凭据和密钥串持久化属于宿主。

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::MSIME_ENGINE_FAILED;
#[cfg(not(feature = "clipboard-codec"))]
use crate::MSIME_ENGINE_UNSUPPORTED;
use std::ffi::c_char;

unsafe fn input<'a>(request: *const c_char, len: usize, limit: usize) -> Outcome<&'a str> {
    if request.is_null() {
        return Err(Failure::null("request"));
    }
    if len > limit {
        return Err(Failure::invalid("e2e request exceeds byte limit"));
    }
    // SAFETY: 调用方保证 request 的可读范围。
    unsafe { input_str(request, len, "request") }
}

fn drive(request: &str) -> Outcome<serde_json::Value> {
    #[cfg(feature = "clipboard-codec")]
    {
        msime_engine_runtime::codec::e2e_drive_json(request.as_bytes()).map_err(|error| {
            if error == "secure random source unavailable" {
                Failure::new(MSIME_ENGINE_FAILED, error)
            } else {
                Failure::invalid(error)
            }
        })
    }
    #[cfg(not(feature = "clipboard-codec"))]
    {
        let _ = request;
        Err(Failure::new(
            MSIME_ENGINE_UNSUPPORTED,
            "clipboard codec is unavailable",
        ))
    }
}

/// ABI 1.3 起。执行云剪贴板或输入习惯同步驱动的一步，输入沿用旧宿主的 `{start,keystore?,device_name?,domain?}` 或 `{resume,response,domain?}`，输出为 `{request,state,keystore}`、`{done,keystore}` 或 `{error,keystore}`。domain 缺省为 clipboard，也接受 learning；不联网、不读写文件。输入最多 16 MiB，容纳 2 MiB HTTP 正文经 JSON 转义后的最坏六倍膨胀和驱动状态；宿主仍须单独遵守 HTTP 正文上限。非法请求为 INVALID_ARGUMENT，随机源失败为 FAILED，未编入 clipboard-codec 为 UNSUPPORTED。输出含私钥状态，仅可在受信进程内存中持有，用 msime_engine_string_free 释放；失败不改输出。
///
/// # Safety
/// request 指向 len 个可读字节；json 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_e2e_drive(
    request: *const c_char,
    len: usize,
    json: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        // SAFETY: 调用方保证请求缓冲区的可读范围。
        let request = unsafe { input(request, len, 16 * 1024 * 1024) }?;
        let value = drive(request)?;
        let encoded = serde_json::to_string(&value)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        // SAFETY: 上面核对过输出非空，调用方保证可写。
        unsafe { write_owned(json, encoded) };
        Ok(())
    })
}

#[cfg(feature = "clipboard-codec")]
fn keystore(request: &str) -> Outcome<serde_json::Value> {
    use msime_engine_runtime::codec::{clipboard_e2e, learning_e2e};
    use serde::Deserialize;

    #[derive(Default, Deserialize)]
    #[serde(rename_all = "snake_case")]
    enum Domain {
        #[default]
        Clipboard,
        Learning,
    }

    #[derive(Deserialize)]
    #[serde(tag = "op", rename_all = "snake_case", deny_unknown_fields)]
    enum Operation {
        Valid {
            #[serde(default)]
            domain: Domain,
            value: String,
        },
        OtherIdentity {
            #[serde(default)]
            domain: Domain,
            value: String,
            stored: Option<String>,
        },
    }
    let operation: Operation =
        serde_json::from_str(request).map_err(|error| Failure::invalid(error.to_string()))?;
    Ok(match operation {
        Operation::Valid { domain, value } => serde_json::json!(match domain {
            Domain::Clipboard => clipboard_e2e::Keystore::parse(&value).is_some(),
            Domain::Learning => learning_e2e::Keystore::parse(&value).is_some(),
        }),
        Operation::OtherIdentity {
            domain,
            value,
            stored,
        } => serde_json::json!(match domain {
            Domain::Clipboard => clipboard_e2e::Keystore::other_identity(stored, &value),
            Domain::Learning => learning_e2e::Keystore::other_identity(stored, &value),
        }),
    })
}

#[cfg(not(feature = "clipboard-codec"))]
fn keystore(_: &str) -> Outcome<serde_json::Value> {
    Err(Failure::new(
        MSIME_ENGINE_UNSUPPORTED,
        "clipboard codec is unavailable",
    ))
}

/// ABI 1.3 起。检查不透明密钥串：`{op:"valid",domain?,value}` 返回布尔值，`{op:"other_identity",domain?,value,stored?}` 返回冲突的原 stored 字符串或 null，与 Rust 驱动的身份比较共用实现。domain 缺省为 clipboard，也接受 learning；输入最多 64 KiB，不生成密钥、不返回解码私钥、不做 I/O。非法结构为 INVALID_ARGUMENT，未编入 clipboard-codec 为 UNSUPPORTED；输出用 msime_engine_string_free 释放，失败不改输出。
///
/// # Safety
/// request 指向 len 个可读字节；json 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_e2e_keystore(
    request: *const c_char,
    len: usize,
    json: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        // SAFETY: 调用方保证请求缓冲区的可读范围。
        let request = unsafe { input(request, len, 64 * 1024) }?;
        let value = keystore(request)?;
        let encoded = serde_json::to_string(&value)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        // SAFETY: 上面核对过输出非空，调用方保证可写。
        unsafe { write_owned(json, encoded) };
        Ok(())
    })
}

#[cfg(test)]
#[path = "e2e_tests.rs"]
mod tests;
