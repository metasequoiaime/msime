//! ABI 1.14：Engine 词库只读请求的最小列表路径。

use serde::{Deserialize, Serialize};
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::{
    MSIME_ENGINE_BUSY, MSIME_ENGINE_FAILED, MSIME_ENGINE_STORAGE, MSIME_ENGINE_UNSUPPORTED,
};

const REQUEST_LIMIT: usize = 64 * 1024;
const PATHS_LIMIT: usize = 64 * 1024;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct PathsRequest {
    resources: String,
    user_data: String,
    cache: String,
    dictionaries: String,
    enabled_schemes: Vec<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    operation: String,
    #[serde(default)]
    offset: usize,
    limit: usize,
    #[serde(default)]
    kind: Option<String>,
    #[serde(default)]
    query: String,
    #[serde(default)]
    user_only: bool,
}

#[derive(Serialize)]
struct Entry {
    kind: &'static str,
    key: String,
    value: String,
    weight: i64,
}

fn invalid(message: impl Into<String>) -> Failure {
    Failure::invalid(message.into())
}

fn failed(message: impl Into<String>) -> Failure {
    Failure::new(MSIME_ENGINE_FAILED, message.into())
}

pub(super) fn scheme(name: &str) -> Option<msime_engine::SchemeType> {
    Some(match name {
        "quanpin" => msime_engine::SchemeType::Quanpin,
        "shuangpin" => msime_engine::SchemeType::Shuangpin,
        "wubi" => msime_engine::SchemeType::Wubi,
        "japanese" => msime_engine::SchemeType::JapaneseRomaji,
        "korean" => msime_engine::SchemeType::Korean,
        "cantonese" => msime_engine::SchemeType::Cantonese,
        "zhuyin" => msime_engine::SchemeType::Zhuyin,
        "vietnamese" => msime_engine::SchemeType::Vietnamese,
        "tibetan" => msime_engine::SchemeType::Tibetan,
        "stroke" => msime_engine::SchemeType::Stroke,
        _ => return None,
    })
}

pub(super) fn kind(name: &str) -> Option<msime_engine::PersonalDictionaryKind> {
    Some(match name {
        "pinyin" => msime_engine::PersonalDictionaryKind::Pinyin,
        "wubi" => msime_engine::PersonalDictionaryKind::Wubi,
        "quick_phrase" => msime_engine::PersonalDictionaryKind::QuickPhrase,
        "english" => msime_engine::PersonalDictionaryKind::English,
        "wubi98" => msime_engine::PersonalDictionaryKind::Wubi98,
        "cantonese" => msime_engine::PersonalDictionaryKind::Cantonese,
        "wubixsj" => msime_engine::PersonalDictionaryKind::WubiXsj,
        _ => return None,
    })
}

pub(super) fn kind_name(kind: msime_engine::PersonalDictionaryKind) -> &'static str {
    match kind {
        msime_engine::PersonalDictionaryKind::Pinyin => "pinyin",
        msime_engine::PersonalDictionaryKind::Wubi => "wubi",
        msime_engine::PersonalDictionaryKind::QuickPhrase => "quick_phrase",
        msime_engine::PersonalDictionaryKind::English => "english",
        msime_engine::PersonalDictionaryKind::Wubi98 => "wubi98",
        msime_engine::PersonalDictionaryKind::Cantonese => "cantonese",
        msime_engine::PersonalDictionaryKind::WubiXsj => "wubixsj",
        _ => "unknown",
    }
}

fn execute(paths: PathsRequest, request: Request) -> Outcome<serde_json::Value> {
    if request.operation != "list" {
        return Err(Failure::new(
            MSIME_ENGINE_UNSUPPORTED,
            "dictionary operation is not implemented",
        ));
    }
    if request.limit == 0 || request.limit > 1_000 || request.offset > 1_000_000 {
        return Err(invalid("invalid dictionary page"));
    }
    if !request.query.is_empty() || request.user_only {
        return Err(Failure::new(
            MSIME_ENGINE_UNSUPPORTED,
            "dictionary list filter is not implemented",
        ));
    }
    let schemes = paths
        .enabled_schemes
        .iter()
        .map(|name| scheme(name).ok_or_else(|| invalid("unknown enabled scheme")))
        .collect::<Result<Vec<_>, _>>()?;
    if schemes.is_empty() {
        return Err(invalid("enabled_schemes must not be empty"));
    }
    let options = msime_engine::host::dictionary_options_for(
        &paths.resources,
        &paths.user_data,
        &paths.cache,
        &paths.dictionaries,
        msime_engine::SchemeSet::of(&schemes),
    )
    .map_err(|error| failed(error.to_string()))?;
    let _access = msime_engine::DictionaryAccess::try_session(
        Path::new(&options.user_data),
        Path::new(&options.dictionaries),
    )
    .map_err(|error| Failure::new(MSIME_ENGINE_STORAGE, error.to_string()))?
    .ok_or_else(|| Failure::new(MSIME_ENGINE_BUSY, "dictionary maintenance busy"))?;
    let page = match request.kind.as_deref() {
        Some(name) => {
            let kind = kind(name).ok_or_else(|| invalid("unknown dictionary kind"))?;
            msime_engine::host::dictionary_entries_for_kind(
                &options,
                kind,
                request.offset,
                request.limit,
            )
        }
        None => msime_engine::host::dictionary_entries(&options, request.offset, request.limit),
    }
    .map_err(|error| failed(error.to_string()))?;
    let entries = page
        .entries
        .into_iter()
        .map(|entry| Entry {
            kind: kind_name(entry.kind),
            key: entry.key,
            value: entry.value,
            weight: entry.weight,
        })
        .collect::<Vec<_>>();
    Ok(json!({"entries": entries, "has_more": page.has_more}))
}

/// ABI 1.14 起。按启用方案和代次读取词库列表，当前支持无查询筛选的 `list`。
///
/// # Safety
/// `paths_json`、`request_json` 指向指定长度的 UTF-8 字节，`output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_request(
    paths_json: *const c_char,
    paths_length: usize,
    request_json: *const c_char,
    request_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        if paths_json.is_null() || request_json.is_null() {
            return Err(Failure::null("request"));
        }
        if paths_length > PATHS_LIMIT || request_length > REQUEST_LIMIT {
            return Err(invalid("invalid dictionary request"));
        }
        let paths_text = unsafe { input_str(paths_json, paths_length, "paths") }?;
        let request_text = unsafe { input_str(request_json, request_length, "request") }?;
        let paths: PathsRequest =
            serde_json::from_str(paths_text).map_err(|_| invalid("invalid dictionary paths"))?;
        let request: Request = serde_json::from_str(request_text)
            .map_err(|_| invalid("invalid dictionary request"))?;
        let value = execute(paths, request)?;
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn paths() -> PathsRequest {
        PathsRequest {
            resources: "/synthetic/resources".into(),
            user_data: "/synthetic/user".into(),
            cache: "/synthetic/cache".into(),
            dictionaries: "/synthetic/dictionaries".into(),
            enabled_schemes: vec!["quanpin".into()],
        }
    }

    #[test]
    fn unsupported_filters_do_not_fall_back_to_an_unfiltered_page() {
        let error = execute(
            paths(),
            Request {
                operation: "list".into(),
                offset: 0,
                limit: 10,
                kind: None,
                query: "ni".into(),
                user_only: false,
            },
        )
        .unwrap_err();
        assert_eq!(error.code, MSIME_ENGINE_UNSUPPORTED);
    }

    #[test]
    fn unknown_operations_are_explicitly_unsupported() {
        let error = execute(
            paths(),
            Request {
                operation: "export".into(),
                offset: 0,
                limit: 10,
                kind: None,
                query: String::new(),
                user_only: false,
            },
        )
        .unwrap_err();
        assert_eq!(error.code, MSIME_ENGINE_UNSUPPORTED);
    }
}
