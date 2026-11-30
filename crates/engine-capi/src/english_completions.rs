//! ABI 1.7：Engine 所有的本地英文补全与纠错查询。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::{MSIME_ENGINE_FAILED, MSIME_ENGINE_INVALID_ARGUMENT};

const REQUEST_LIMIT: usize = 16_384;
const RESOURCES_LIMIT: usize = 4_096;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    prefix: String,
    limit: u8,
    #[serde(default)]
    correction: bool,
    #[serde(default)]
    completions: bool,
}

fn failed(message: String) -> Failure {
    Failure::new(MSIME_ENGINE_FAILED, message)
}

unsafe fn input<'a>(
    pointer: *const c_char,
    length: usize,
    limit: usize,
    name: &'static str,
) -> Outcome<&'a str> {
    if pointer.is_null() {
        return Err(Failure::null(name));
    }
    if length > limit {
        return Err(Failure::invalid("English completion buffer is too large"));
    }
    // 调用方保证这段长度范围可读。
    unsafe { input_str(pointer, length, name) }
}

fn query(request: Request, resources: &str) -> Outcome<serde_json::Value> {
    if request.completions && !request.correction {
        return Err(Failure::invalid("invalid English completion request"));
    }
    if !(1..=32).contains(&request.limit)
        || request.prefix.is_empty()
        || request.prefix.len() > 128
        || !request
            .prefix
            .bytes()
            .all(|byte| byte.is_ascii_alphabetic() || (request.correction && byte == b'\''))
    {
        return Err(Failure::invalid("invalid English completion prefix"));
    }
    if !Path::new(resources).is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    let limit = usize::from(request.limit);
    if request.completions {
        let (items, corrected) =
            msime_engine::host::english_correction_display(resources, &request.prefix, limit)
                .map_err(|_| failed("English completion dictionary unavailable".to_owned()))?;
        return Ok(json!({"prefix": request.prefix, "items": items, "corrected": corrected}));
    }
    let items = if request.correction {
        msime_engine::host::english_corrections(resources, &request.prefix)
            .map(|items| items.into_iter().take(limit).collect())
    } else {
        msime_engine::host::english_completions(resources, &request.prefix, limit)
    }
    .map_err(|_| failed("English completion dictionary unavailable".to_owned()))?;
    Ok(json!({"prefix": request.prefix, "items": items}))
}

/// ABI 1.7 起。读取 Engine 的英文补全与纠错词库。请求沿用 `english_completions_request` 的 JSON 形状，输出是未包 envelope 的 JSON value。
///
/// # Safety
/// `request` 与 `resources` 指向各自长度的可读 UTF-8 字节，`output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_english_completions(
    request: *const c_char,
    request_length: usize,
    resources: *const c_char,
    resources_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        // 调用方保证本次调用期间两个缓冲区均可读。
        let request_text = unsafe { input(request, request_length, REQUEST_LIMIT, "request") }?;
        let resources =
            unsafe { input(resources, resources_length, RESOURCES_LIMIT, "resources") }?;
        let request: Request = serde_json::from_str(request_text)
            .map_err(|error| Failure::new(MSIME_ENGINE_INVALID_ARGUMENT, error.to_string()))?;
        let value = query(request, resources)?;
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        // 上面已经检查输出指针，交回的字符串是有效 UTF-8。
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
