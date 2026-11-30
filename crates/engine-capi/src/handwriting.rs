//! ABI 1.9：Engine 的离线单字手写识别。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::MSIME_ENGINE_FAILED;

const REQUEST_LIMIT: usize = 262_144;
const MODEL_LIMIT: usize = 4_096;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    strokes: Vec<Vec<Point>>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Point {
    x: f32,
    y: f32,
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
        return Err(Failure::invalid("handwriting request is too large"));
    }
    unsafe { input_str(pointer, length, name) }
}

fn recognize(request: Request, model: &str) -> Outcome<serde_json::Value> {
    if model.is_empty() || !Path::new(model).is_absolute() {
        return Err(Failure::invalid("invalid handwriting model"));
    }
    if request.strokes.len() > 64
        || request.strokes.iter().any(|stroke| {
            stroke.is_empty()
                || stroke.len() > 512
                || stroke.iter().any(|point| {
                    !point.x.is_finite()
                        || !point.y.is_finite()
                        || point.x < 0.0
                        || point.y < 0.0
                        || point.x > 420.0
                        || point.y > 420.0
                })
        })
    {
        return Err(Failure::invalid("invalid handwriting stroke"));
    }
    let strokes = request
        .strokes
        .into_iter()
        .map(|stroke| stroke.into_iter().map(|point| (point.x, point.y)).collect())
        .collect::<Vec<Vec<(f32, f32)>>>();
    let candidates = msime_engine::handwriting_recognize(model, &strokes, 420.0, 420.0)
        .map_err(|error| failed(error.to_string()))?;
    Ok(json!({"candidates": candidates}))
}

/// ABI 1.9 起。对一组 420×420 画布上的笔画执行单字识别。多字分格由宿主保留。
///
/// # Safety
/// 两个输入指针分别指向对应长度的可读 UTF-8 字节，`output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_handwriting_local(
    request: *const c_char,
    request_length: usize,
    model: *const c_char,
    model_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        let request_text = unsafe { input(request, request_length, REQUEST_LIMIT, "request") }?;
        let model = unsafe { input(model, model_length, MODEL_LIMIT, "model") }?;
        let request: Request = serde_json::from_str(request_text)
            .map_err(|error| Failure::invalid(error.to_string()))?;
        let value = recognize(request, model)?;
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
