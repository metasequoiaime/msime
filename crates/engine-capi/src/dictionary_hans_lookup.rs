//! ABI 1.27：给 Go 汉字导入编排器提供主词库拼音。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;

use crate::abi::{Failure, Outcome, guard, input_str, write_owned};
use crate::dictionary_hans::pinyin_lookup;

const REQUEST_LIMIT: usize = 1_048_576;
const RESOURCES_LIMIT: usize = 4_096;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    words: Vec<String>,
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
        return Err(Failure::invalid("invalid dictionary lookup buffer"));
    }
    unsafe { input_str(pointer, length, name) }
}

/// ABI 1.27 起。读取 Engine 主词库中一批汉字词条的拼音，Go 负责导入文本和结果编排。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_hans_lookup(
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
        let request = unsafe { input(request, request_length, REQUEST_LIMIT, "request") }?;
        let resources =
            unsafe { input(resources, resources_length, RESOURCES_LIMIT, "resources") }?;
        let request: Request =
            serde_json::from_str(request).map_err(|error| Failure::invalid(error.to_string()))?;
        if request.words.len() > 1_000
            || request
                .words
                .iter()
                .any(|word| word.is_empty() || word.len() > 1_024)
        {
            return Err(Failure::invalid("invalid dictionary lookup request"));
        }
        let values = pinyin_lookup(&request.words, resources)?;
        let encoded = serde_json::to_string(&json!({"keys": values}))
            .map_err(|error| Failure::new(crate::MSIME_ENGINE_FAILED, error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
