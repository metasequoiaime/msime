//! ABI 1.13：Engine 的只读五笔查码。

use serde::Serialize;
use serde_json::json;
use std::ffi::c_char;

use crate::abi::{guard, input_str, write_owned, Failure};
use crate::library::runtime_paths;
use crate::MSIME_ENGINE_FAILED;

const TEXT_LIMIT: usize = 4 * 1024;

#[derive(Serialize)]
struct TextCodes {
    text: String,
    wubi86: Vec<String>,
    wubi98: Vec<String>,
    wubixsj: Vec<String>,
}

fn text_codes(value: msime_engine::host::WubiTextCodes) -> TextCodes {
    TextCodes {
        text: value.text,
        wubi86: value.wubi86,
        wubi98: value.wubi98,
        wubixsj: value.wubixsj,
    }
}

/// ABI 1.13 起。使用 Engine 当前资源和代次读取五笔码表，返回 `wubi_codes` 的结果 JSON。
///
/// # Safety
/// `paths` 按 `struct_size` 约定可读，`text` 指向 `text_length` 个 UTF-8 字节，`output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_wubi_codes(
    paths: *const crate::abi::msime_engine_paths,
    text: *const c_char,
    text_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        if text_length > TEXT_LIMIT {
            return Err(Failure::invalid("invalid wubi lookup"));
        }
        // SAFETY: 由调用方契约保证指针和长度可读。
        let text = if text.is_null() {
            if text_length != 0 {
                return Err(Failure::null("text"));
            }
            ""
        } else {
            unsafe { input_str(text, text_length, "text") }?
        };
        if text.contains('\0') || text.chars().any(char::is_control) {
            return Err(Failure::invalid("invalid wubi lookup"));
        }
        // SAFETY: 由调用方契约保证 paths 的 struct_size 和字段可读。
        let paths = unsafe { runtime_paths(paths) }?;
        let resources = paths
            .resources
            .to_str()
            .ok_or_else(|| Failure::invalid("the resources path is not UTF-8"))?;
        let user_data = paths
            .user_data
            .to_str()
            .ok_or_else(|| Failure::invalid("the user data path is not UTF-8"))?;
        let cache = paths
            .cache
            .to_str()
            .ok_or_else(|| Failure::invalid("the cache path is not UTF-8"))?;
        let options = msime_engine::host::read_only_layout_options_for(
            resources,
            user_data,
            cache,
            msime_engine::SchemeSet::ALL,
        )
        .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        let lookup = msime_engine::host::wubi_code_lookup(&options, text);
        let value = json!({
            "phrase": lookup.phrase.map(text_codes),
            "characters": lookup.characters.into_iter().map(text_codes).collect::<Vec<_>>(),
            "truncated": lookup.truncated,
        });
        let encoded = serde_json::to_string(&value)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        // SAFETY: output 已检查非空，调用方负责通过 msime_engine_string_free 释放。
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
