//! ABI 1.27：给 Go 读音编排器提供 Engine 所有的读音片段。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::pronunciation::database_beside;

const REQUEST_LIMIT: usize = 262_144;
const RESOURCES_LIMIT: usize = 4_096;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    queries: Vec<Query>,
    #[serde(default)]
    supplementary_resources: Option<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Query {
    language: String,
    terms: Vec<String>,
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
        return Err(Failure::invalid("invalid pronunciation lookup buffer"));
    }
    unsafe { input_str(pointer, length, name) }
}

fn query(request: Request, resources: &str) -> Outcome<serde_json::Value> {
    if request.queries.len() > 7 {
        return Err(Failure::invalid("too many pronunciation lookup queries"));
    }
    let resources = Path::new(resources);
    if !resources.is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    let supplementary = request.supplementary_resources.as_deref().map(Path::new);
    if supplementary.is_some_and(|path| !path.is_absolute()) {
        return Err(Failure::invalid(
            "supplementary resources path must be absolute",
        ));
    }
    let mut answers = Vec::with_capacity(request.queries.len());
    for query in request.queries {
        if !msime_engine::host::PHONETIC_LANGUAGES.contains(&query.language.as_str())
            || query.terms.len() > 16_384
            || query.terms.iter().any(|term| {
                term.is_empty() || term.len() > 40 || term.chars().any(char::is_control)
            })
        {
            return Err(Failure::invalid("invalid pronunciation lookup query"));
        }
        let directory = if query.language == "en" {
            "pronunciations"
        } else {
            "target-pronunciations"
        };
        let name = if query.language == "en" {
            "en-phonetic.db".to_owned()
        } else {
            format!("{}-phonetic.db", query.language)
        };
        let readings = database_beside(resources, supplementary, directory, &name)
            .and_then(|database| database.to_str().map(str::to_owned))
            .and_then(|database| {
                let result = if query.language == "en" {
                    msime_engine::host::english_phonetics(&database, &query.terms)
                } else {
                    msime_engine::host::phonetics(&database, &query.language, &query.terms)
                };
                result.ok()
            })
            .unwrap_or_else(|| vec![String::new(); query.terms.len()]);
        answers.push(json!({"language": query.language, "readings": readings}));
    }
    Ok(json!({"queries": answers}))
}

/// ABI 1.27 起。只读查询 Engine 所有的读音数据库，供 Go 完成释义解析和结果编排。
///
/// # Safety
/// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_pronunciation_lookup(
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
