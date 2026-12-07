//! ABI 1.12：Engine 的汉字导入拼音预览。

use serde::Serialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::MSIME_ENGINE_FAILED;

const TEXT_LIMIT: usize = 1_048_576;
const RESOURCES_LIMIT: usize = 4_096;
const MAX_LINES: usize = 1_000;

#[derive(Serialize)]
struct Entry {
    kind: &'static str,
    key: String,
    value: String,
    weight: i64,
}

fn failed(message: String) -> Failure {
    Failure::new(MSIME_ENGINE_FAILED, message)
}

fn is_han(character: char) -> bool {
    matches!(character as u32, 0x3400..=0x4DBF | 0x4E00..=0x9FFF | 0xF900..=0xFAFF | 0x20000..=0x2FA1F)
}

pub(crate) fn pinyin_lookup(words: &[String], resources: &str) -> Outcome<Vec<String>> {
    if !Path::new(resources).is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    let options = msime_engine::host::read_only_layout_options_for(
        resources,
        resources,
        resources,
        msime_engine::SchemeSet::ALL,
    )
    .map_err(|error| failed(error.to_string()))?;
    Ok(words
        .iter()
        .map(|word| msime_engine::host::hanzi_to_pinyin(&options, word))
        .collect())
}

fn execute(text: &str, resources: &str) -> Outcome<serde_json::Value> {
    if !Path::new(resources).is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    if text.is_empty()
        || text.len() > TEXT_LIMIT
        || text.contains('\0')
        || text
            .chars()
            .any(|character| character.is_control() && !matches!(character, '\n' | '\r'))
    {
        return Err(Failure::invalid("invalid dictionary import"));
    }
    let mut words = Vec::new();
    for line in text.lines() {
        let word = line.trim();
        if word.is_empty() || word.starts_with('#') {
            continue;
        }
        if words.len() >= MAX_LINES || word.len() > 1024 || !word.chars().all(is_han) {
            return Err(Failure::invalid("invalid dictionary import"));
        }
        words.push(word.to_owned());
    }
    if words.is_empty() {
        return Err(Failure::invalid("invalid dictionary import"));
    }
    let keys = pinyin_lookup(&words, resources)?;
    let mut entries = Vec::new();
    for (word, key) in words.into_iter().zip(keys) {
        if key.is_empty() || key.len() > 256 {
            return Err(failed("dictionary pinyin unavailable".into()));
        }
        entries.push(Entry {
            kind: "pinyin",
            key,
            value: word,
            weight: 10_000,
        });
    }
    Ok(json!({"entries": entries}))
}

/// ABI 1.12 起。使用 Engine 的只读主词库把纯汉字文本转成可导入的拼音词条。
///
/// # Safety
/// 非空的 `text`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_hans_entries(
    text: *const c_char,
    text_length: usize,
    resources: *const c_char,
    resources_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        if text.is_null() || resources.is_null() {
            return Err(Failure::null("request"));
        }
        if text_length > TEXT_LIMIT || resources_length > RESOURCES_LIMIT {
            return Err(Failure::invalid("invalid dictionary buffer"));
        }
        let text = unsafe { input_str(text, text_length, "text") }?;
        let resources = unsafe { input_str(resources, resources_length, "resources") }?;
        let value = execute(text, resources)?;
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn validates_the_read_only_import_boundary() {
        assert!(execute("", "/synthetic/resources").is_err());
        assert!(execute("你好", "relative/resources").is_err());
    }
}
