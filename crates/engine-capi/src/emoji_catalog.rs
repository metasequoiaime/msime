//! ABI 1.6：Engine 所有的本地表情、颜文字和符号目录查询。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::{MSIME_ENGINE_FAILED, MSIME_ENGINE_UNSUPPORTED};

fn failed(message: String) -> Failure {
    Failure::new(MSIME_ENGINE_FAILED, message)
}

const QUERY_LIMIT: usize = 16_384;
const RESOURCES_LIMIT: usize = 4_096;

#[derive(Deserialize)]
struct PanelQuery {
    #[serde(default)]
    search: String,
    #[serde(default)]
    category: String,
    #[serde(default = "default_limit")]
    limit: u8,
}

fn default_limit() -> u8 {
    48
}

#[derive(Deserialize)]
struct CatalogQuery {
    #[serde(flatten)]
    panel: PanelQuery,
    #[serde(default)]
    offset: usize,
    #[serde(default)]
    group: String,
    #[serde(default)]
    list_groups: bool,
    #[serde(default)]
    list_symbol_groups: bool,
    #[serde(default)]
    parent: String,
    #[serde(default)]
    cursor: bool,
    #[serde(default)]
    list_plugin_symbol_groups: bool,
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
        return Err(Failure::invalid("emoji catalog request is too large"));
    }
    // 调用方保证这段长度范围可读。
    unsafe { input_str(pointer, length, name) }
}

fn catalog(query: CatalogQuery, resources: &str) -> Outcome<serde_json::Value> {
    let path = Path::new(resources);
    if !path.is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    if query.panel.limit == 0 {
        return Err(Failure::invalid("invalid emoji page"));
    }
    if query.list_plugin_symbol_groups {
        return Err(Failure::new(
            MSIME_ENGINE_UNSUPPORTED,
            "plugin symbol groups belong to the host",
        ));
    }
    if query.list_groups {
        let groups = msime_engine::host::emoji_catalog_groups(resources, &query.panel.category)
            .map_err(|_| failed("local emoji catalog unavailable".to_owned()))?;
        return Ok(json!({"groups": groups}));
    }
    if query.list_symbol_groups {
        let groups = msime_engine::host::emoji_symbol_groups(resources)
            .map_err(|_| failed("local emoji catalog unavailable".to_owned()))?;
        return Ok(json!({
            "symbol_groups": groups
                .into_iter()
                .map(|group| json!({"parent": group.parent, "title": group.title}))
                .collect::<Vec<_>>(),
        }));
    }
    if !query.parent.is_empty() && query.panel.category != "symbols" {
        return Err(Failure::invalid("parent filter requires symbols catalog"));
    }
    let page = if query.cursor {
        msime_engine::host::emoji_catalog_slice(
            resources,
            &query.panel.search,
            &query.panel.category,
            &query.group,
            query.offset,
            u16::from(query.panel.limit),
            &query.parent,
        )
        .map_err(|_| failed("local emoji catalog unavailable".to_owned()))?
    } else {
        let items = msime_engine::host::emoji_catalog_filtered_page(
            resources,
            &query.panel.search,
            &query.panel.category,
            &query.group,
            query.offset,
            u16::from(query.panel.limit),
            &query.parent,
        )
        .map_err(|_| failed("local emoji catalog unavailable".to_owned()))?;
        return Ok(json!({
            "items": items
                .into_iter()
                .map(|item| json!({"text": item.text, "annotation": item.annotation, "group": item.group}))
                .collect::<Vec<_>>(),
        }));
    };
    Ok(json!({
        "items": page
            .items
            .into_iter()
            .map(|item| json!({"text": item.text, "annotation": item.annotation, "group": item.group}))
            .collect::<Vec<_>>(),
        "next_offset": page.next_offset,
        "complete": page.complete,
    }))
}

/// ABI 1.6 起。读取 Engine 资源目录中的本地表情、颜文字和符号目录。请求沿用 `emoji_catalog_request` 的 JSON 形状，插件组请求返回 UNSUPPORTED，由宿主读取插件目录。输出是未包 envelope 的 JSON value，由 `msime_engine_string_free` 释放。
///
/// # Safety
/// `query` 与 `resources` 指向各自长度的可读 UTF-8 字节，`output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_emoji_catalog(
    query: *const c_char,
    query_length: usize,
    resources: *const c_char,
    resources_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        // 调用方保证本次调用期间两个缓冲区均可读。
        let query_text = unsafe { input(query, query_length, QUERY_LIMIT, "query") }?;
        let resources =
            unsafe { input(resources, resources_length, RESOURCES_LIMIT, "resources") }?;
        let query: CatalogQuery = serde_json::from_str(query_text)
            .map_err(|error| Failure::invalid(error.to_string()))?;
        let value = catalog(query, resources)?;
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        // 上面已经检查输出指针，交回的字符串是有效 UTF-8。
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
