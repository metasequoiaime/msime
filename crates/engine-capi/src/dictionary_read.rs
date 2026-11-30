//! ABI 1.19：词库读取原语；业务筛选、来源标签与导出文本由 Go 持有。

use std::ffi::c_char;
use std::path::Path;

use msime_engine::host::dictionary_lookup::ResourceDictionaryKind;
use serde::{Deserialize, Serialize};

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::dictionary_request::{kind, kind_name, scheme};
use crate::{MSIME_ENGINE_BUSY, MSIME_ENGINE_FAILED, MSIME_ENGINE_STORAGE};

const DOCUMENT_LIMIT: usize = 64 * 1024;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
pub(super) struct Paths {
    resources: String,
    user_data: String,
    cache: String,
    dictionaries: String,
    enabled_schemes: Vec<String>,
    #[serde(default)]
    japanese_dictionary: String,
    #[serde(default)]
    cantonese_dictionary: String,
    #[serde(default)]
    zhuyin_dictionary: String,
    #[serde(default)]
    stroke_dictionary: String,
    #[serde(default)]
    wubi_dictionary: String,
}

#[derive(Deserialize)]
#[serde(tag = "operation", rename_all = "snake_case", deny_unknown_fields)]
enum Request {
    Personal {
        kind: Option<String>,
        offset: usize,
        limit: usize,
    },
    Table {
        kind: String,
        query: String,
        offset: usize,
        limit: usize,
    },
    Export {
        kind: String,
        offset: usize,
        limit: usize,
    },
    ExportAll {
        include_learned_pinyin: bool,
        offset: usize,
        limit: usize,
    },
    Resource {
        kind: String,
        query: String,
        offset: usize,
        limit: usize,
    },
}

#[derive(Serialize)]
struct Row {
    kind: String,
    key: String,
    value: String,
    weight: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    user_inserted: Option<bool>,
}

#[derive(Serialize)]
struct Page {
    entries: Vec<Row>,
    has_more: bool,
    available: bool,
}

fn personal_row(entry: msime_engine::PersonalDictionaryEntry, user_inserted: Option<bool>) -> Row {
    Row {
        kind: kind_name(entry.kind).into(),
        key: entry.key,
        value: entry.value,
        weight: entry.weight,
        user_inserted,
    }
}

pub(super) fn options(paths: Paths) -> Outcome<msime_engine::host::EngineOptions> {
    let schemes = paths
        .enabled_schemes
        .iter()
        .map(|name| scheme(name).ok_or_else(|| Failure::invalid("unknown enabled scheme")))
        .collect::<Result<Vec<_>, _>>()?;
    if schemes.is_empty() {
        return Err(Failure::invalid("enabled_schemes must not be empty"));
    }
    let mut options = msime_engine::host::dictionary_read_options_for(
        &paths.resources,
        &paths.user_data,
        &paths.cache,
        &paths.dictionaries,
        msime_engine::SchemeSet::of(&schemes),
    );
    options.japanese_dictionary = paths.japanese_dictionary;
    options.cantonese_dictionary = paths.cantonese_dictionary;
    options.zhuyin_dictionary = paths.zhuyin_dictionary;
    options.stroke_dictionary = paths.stroke_dictionary;
    options.wubi_dictionary = paths.wubi_dictionary;
    Ok(options)
}

fn read(paths: Paths, request: Request) -> Outcome<Page> {
    let options = options(paths)?;
    let failed = |_| Failure::new(MSIME_ENGINE_FAILED, "dictionary read rejected");
    let _access = msime_engine::DictionaryAccess::try_session(
        Path::new(&options.user_data),
        Path::new(&options.dictionaries),
    )
    .map_err(|_| Failure::new(MSIME_ENGINE_STORAGE, "dictionary access unavailable"))?
    .ok_or_else(|| Failure::new(MSIME_ENGINE_BUSY, "dictionary maintenance busy"))?;
    let parse_kind =
        |name: &str| kind(name).ok_or_else(|| Failure::invalid("unknown dictionary kind"));
    match request {
        Request::Personal {
            kind: name,
            offset,
            limit,
        } => {
            let page = match name.as_deref() {
                Some(name) => msime_engine::host::dictionary_entries_for_kind(
                    &options,
                    parse_kind(name)?,
                    offset,
                    limit,
                ),
                None => msime_engine::host::dictionary_entries(&options, offset, limit),
            }
            .map_err(failed)?;
            Ok(Page {
                entries: page
                    .entries
                    .into_iter()
                    .map(|row| personal_row(row, Some(true)))
                    .collect(),
                has_more: page.has_more,
                available: true,
            })
        }
        Request::Table {
            kind: name,
            query,
            offset,
            limit,
        } => {
            let page = msime_engine::host::dictionary_table_entries(
                &options,
                parse_kind(&name)?,
                &query,
                offset,
                limit,
            )
            .map_err(failed)?;
            Ok(Page {
                entries: page
                    .entries
                    .into_iter()
                    .map(|row| personal_row(row.entry, Some(row.user_inserted)))
                    .collect(),
                has_more: page.has_more,
                available: true,
            })
        }
        Request::Export {
            kind: name,
            offset,
            limit,
        } => {
            let page = msime_engine::host::dictionary_export_entries_for_kind(
                &options,
                parse_kind(&name)?,
                offset,
                limit,
            )
            .map_err(failed)?;
            Ok(Page {
                entries: page
                    .entries
                    .into_iter()
                    .map(|row| personal_row(row, None))
                    .collect(),
                has_more: page.has_more,
                available: true,
            })
        }
        Request::ExportAll {
            include_learned_pinyin,
            offset,
            limit,
        } => {
            let page = msime_engine::host::dictionary_export_entries(
                &options,
                offset,
                limit,
                include_learned_pinyin,
            )
            .map_err(failed)?;
            Ok(Page {
                entries: page
                    .entries
                    .into_iter()
                    .map(|row| personal_row(row, None))
                    .collect(),
                has_more: page.has_more,
                available: true,
            })
        }
        Request::Resource {
            kind: name,
            query,
            offset,
            limit,
        } => {
            let resource = match name.as_str() {
                "japanese" => ResourceDictionaryKind::Japanese,
                "cantonese" => ResourceDictionaryKind::Cantonese,
                "zhuyin" => ResourceDictionaryKind::Zhuyin,
                "stroke" => ResourceDictionaryKind::Stroke,
                "korean_hanja" => ResourceDictionaryKind::KoreanHanja,
                _ => return Err(Failure::invalid("unknown resource dictionary kind")),
            };
            let page = msime_engine::host::dictionary_lookup::dictionary_resource_entries(
                &options, resource, &query, offset, limit,
            )
            .map_err(failed)?;
            Ok(Page {
                entries: page
                    .entries
                    .into_iter()
                    .map(|row| Row {
                        kind: name.clone(),
                        key: row.key,
                        value: row.value,
                        weight: row.weight,
                        user_inserted: Some(false),
                    })
                    .collect(),
                has_more: page.has_more,
                available: page.available,
            })
        }
    }
}

/// ABI 1.19 起。读取个人、码表、导出或语言资源的一页，不执行宿主列表筛选或文本导出。
/// 返回原语行、`has_more`、`available`；能判定来源的原语另含 `user_inserted`，导出不伪造来源。
/// 输出用 `msime_engine_string_free` 释放。
/// 路径与请求各至多 64 KiB，每次读取持有共享租约。分页边界沿用各 Engine 原语。
/// ABI 1.20 起追加 `export_all`，带 `include_learned_pinyin`，沿用全库顺序分页且不输出来源。
///
/// # Safety
/// 输入指针指向指定长度的 UTF-8 字节，`output` 可写一个指针；失败不修改输出。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_read(
    paths_json: *const c_char,
    paths_length: usize,
    request_json: *const c_char,
    request_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() || paths_json.is_null() || request_json.is_null() {
            return Err(Failure::null("dictionary read"));
        }
        if paths_length > DOCUMENT_LIMIT || request_length > DOCUMENT_LIMIT {
            return Err(Failure::invalid("invalid dictionary read buffer"));
        }
        let paths_text = unsafe { input_str(paths_json, paths_length, "paths") }?;
        let request_text = unsafe { input_str(request_json, request_length, "request") }?;
        let paths: Paths = serde_json::from_str(paths_text)
            .map_err(|_| Failure::invalid("invalid dictionary paths"))?;
        let request: Request = serde_json::from_str(request_text)
            .map_err(|_| Failure::invalid("invalid dictionary read request"))?;
        let page = read(paths, request)?;
        let encoded = serde_json::to_string(&page)
            .map_err(|_| Failure::new(MSIME_ENGINE_FAILED, "dictionary response unavailable"))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::{MSIME_ENGINE_INVALID_ARGUMENT, MSIME_ENGINE_NULL};

    #[test]
    fn malformed_buffers_and_requests_leave_the_output_untouched() {
        let paths = br#"{"resources":"/synthetic/resources","user_data":"/synthetic/user","cache":"/synthetic/cache","dictionaries":"/synthetic/dictionaries","enabled_schemes":["quanpin"]}"#;
        let sentinel = std::ptr::dangling_mut::<c_char>();
        let mut output = sentinel;
        for request in [
            "{",
            r#"{"operation":"future","offset":0,"limit":10}"#,
            r#"{"operation":"personal","offset":0}"#,
            r#"{"operation":"personal","offset":0,"offset":0,"limit":10}"#,
            r#"{"operation":"personal","offset":0,"limit":10,"query":"x"}"#,
            r#"{"operation":"table","kind":"pinyin","query":null,"offset":0,"limit":10}"#,
            r#"{"operation":"export_all","offset":0,"limit":10}"#,
            r#"{"operation":"export_all","include_learned_pinyin":null,"offset":0,"limit":10}"#,
            r#"{"operation":"export_all","include_learned_pinyin":false,"kind":"pinyin","offset":0,"limit":10}"#,
        ] {
            let status = unsafe {
                msime_engine_dictionary_read(
                    paths.as_ptr().cast(),
                    paths.len(),
                    request.as_ptr().cast(),
                    request.len(),
                    &mut output,
                )
            };
            assert_eq!(status, MSIME_ENGINE_INVALID_ARGUMENT);
            assert_eq!(output, sentinel);
        }
        let status = unsafe {
            msime_engine_dictionary_read(
                paths.as_ptr().cast(),
                DOCUMENT_LIMIT + 1,
                paths.as_ptr().cast(),
                0,
                &mut output,
            )
        };
        assert_eq!(status, MSIME_ENGINE_INVALID_ARGUMENT);
        assert_eq!(output, sentinel);
        let status = unsafe {
            msime_engine_dictionary_read(std::ptr::null(), 0, paths.as_ptr().cast(), 0, &mut output)
        };
        assert_eq!(status, MSIME_ENGINE_NULL);
        assert_eq!(output, sentinel);
        let invalid_utf8 = [0xffu8];
        let status = unsafe {
            msime_engine_dictionary_read(
                invalid_utf8.as_ptr().cast(),
                1,
                paths.as_ptr().cast(),
                0,
                &mut output,
            )
        };
        assert_eq!(status, MSIME_ENGINE_INVALID_ARGUMENT);
        assert_eq!(output, sentinel);
    }
}
