//! ABI 1.27：给 Go 拆词器提供 Engine 所有的释义片段。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{Failure, Outcome, guard, input_str, write_owned};
use crate::gloss_breakdown::known_pieces;

const REQUEST_LIMIT: usize = 65_536;
const RESOURCES_LIMIT: usize = 4_096;
const MAX_PIECES: usize = 4_096;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    pieces: Vec<String>,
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
        return Err(Failure::invalid("gloss lookup buffer is too large"));
    }
    unsafe { input_str(pointer, length, name) }
}

fn query(request: Request, resources: &str) -> Outcome<serde_json::Value> {
    if request.pieces.len() > MAX_PIECES
        || request.pieces.iter().any(|piece| {
            piece.is_empty() || piece.chars().count() > 8 || piece.chars().any(char::is_control)
        })
    {
        return Err(Failure::invalid("gloss lookup pieces exceed limits"));
    }
    let resources = Path::new(resources);
    if !resources.is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    let known = known_pieces(resources, &request.pieces).unwrap_or_default();
    let pieces = request
        .pieces
        .into_iter()
        .filter_map(|text| {
            known
                .get(&text)
                .map(|gloss| json!({"text": text, "gloss": gloss}))
        })
        .collect::<Vec<_>>();
    Ok(json!({"pieces": pieces}))
}

/// ABI 1.27 起。只读查询资源旁的英文释义片段，供 Go 完成拆词和结果编排。
/// Engine 仍是两张释义 SQLite 表的唯一所有者，输入是已去重的片段列表。
///
/// # Safety
/// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_gloss_lookup(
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
        let value = query(request, resources)?;
        let encoded = serde_json::to_string(&value)
            .map_err(|error| Failure::new(crate::MSIME_ENGINE_FAILED, error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
