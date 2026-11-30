//! ABI 1.11：Engine 私有已学习释义的查询与写入。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::MSIME_ENGINE_FAILED;

const REQUEST_LIMIT: usize = 65_536;
const MAX_ITEMS: usize = 10;
const MAX_SOURCE_CHARS: usize = 256;

#[derive(Clone, Copy, Deserialize, PartialEq)]
#[serde(rename_all = "snake_case")]
enum Direction {
    EnglishToChinese,
    ChineseToEnglish,
}

#[derive(Deserialize, PartialEq)]
#[serde(rename_all = "snake_case")]
enum Action {
    Lookup,
    Remember,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Item {
    text: String,
    direction: Direction,
    translation: Option<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    directory: String,
    target_language: String,
    generation: u64,
    action: Action,
    items: Vec<Item>,
}

fn failed(message: String) -> Failure {
    Failure::new(MSIME_ENGINE_FAILED, message)
}

fn supported_language(value: &str) -> bool {
    matches!(value, "zh" | "en" | "fr" | "ja" | "es" | "ru" | "de" | "ko")
}

fn valid_source(value: &str) -> bool {
    !value.is_empty()
        && value.chars().count() <= MAX_SOURCE_CHARS
        && msime_engine_runtime::text::is_bounded_text(value, 160)
}

fn english(value: &str) -> bool {
    let mut letter = false;
    for character in value.chars() {
        if character.is_ascii_alphabetic() {
            letter = true;
        } else if !matches!(character, ' ' | '-' | '\'') {
            return false;
        }
    }
    letter
}

fn chinese(value: &str) -> bool {
    let mut han = false;
    for character in value.chars() {
        if matches!(character, '\u{200D}' | '\u{FE0E}' | '\u{FE0F}' | '\u{20E3}')
            || ('\u{2600}'..='\u{27BF}').contains(&character)
            || ('\u{1F000}'..='\u{1FAFF}').contains(&character)
            || ('\u{1F1E6}'..='\u{1F1FF}').contains(&character)
        {
            return false;
        }
        han = han
            || matches!(character as u32, 0x3400..=0x4DBF | 0x4E00..=0x9FFF | 0xF900..=0xFAFF | 0x20000..=0x2CEAF | 0x3007);
    }
    han
}

fn format_gloss(text: &str) -> Option<String> {
    let mut output = String::with_capacity(text.len());
    let mut pending = false;
    for character in text.chars() {
        if matches!(character, ' ' | '\t' | '\r' | '\n') {
            pending = !output.is_empty();
            continue;
        }
        if character.is_control() {
            return None;
        }
        if pending {
            output.push(' ');
            pending = false;
        }
        output.push(character);
    }
    (!output.is_empty()).then_some(output)
}

fn execute(request: Request) -> Outcome<serde_json::Value> {
    let directory = Path::new(&request.directory);
    if !msime_engine_runtime::text::is_bounded_text(&request.directory, 4096)
        || !directory.is_absolute()
        || directory.parent().is_none()
        || request.target_language == "zh"
        || !supported_language(&request.target_language)
        || request.items.len() > MAX_ITEMS
        || request.items.iter().any(|item| {
            !valid_source(&item.text)
                || match request.action {
                    Action::Lookup => item.translation.is_some(),
                    Action::Remember => item
                        .translation
                        .as_ref()
                        .is_some_and(|text| text.len() > 4096),
                }
        })
    {
        return Err(Failure::invalid("invalid learned translation parameters"));
    }
    if request.target_language != "en" {
        return Ok(json!({"generation": request.generation, "translations": [], "saved": 0}));
    }
    let mut translations = Vec::new();
    let mut saved = 0;
    for item in request.items {
        let is_chinese = item.direction == Direction::ChineseToEnglish;
        let eligible = if is_chinese {
            chinese(&item.text)
        } else {
            english(&item.text)
        };
        if !eligible {
            continue;
        }
        let key = if is_chinese {
            item.text.clone()
        } else {
            item.text.to_ascii_lowercase()
        };
        match request.action {
            Action::Lookup => {
                let mut keys = vec![key];
                if is_chinese {
                    let simplified = msime_engine_runtime::chinese_conversion::traditional_to_simplified_characters(&item.text);
                    if simplified != item.text {
                        keys.push(simplified);
                    }
                }
                for key in keys {
                    let found = msime_engine::host::candidate_glosses_with_user(
                        "",
                        &request.directory,
                        &[(key, if is_chinese { 0 } else { 4 })],
                    )
                    .ok()
                    .and_then(|values| values.into_iter().next())
                    .filter(|text| !text.is_empty());
                    if let Some(translation) = found {
                        translations.push(json!({"text": item.text, "translation": translation}));
                        break;
                    }
                }
            }
            Action::Remember => {
                let Some(gloss) = format_gloss(item.translation.as_deref().unwrap_or_default())
                else {
                    continue;
                };
                if gloss.chars().count() > 32 || gloss.eq_ignore_ascii_case(&key) {
                    continue;
                }
                if !msime_engine::host::save_candidate_gloss(
                    &request.directory,
                    is_chinese,
                    &key,
                    &gloss,
                ) {
                    return Err(failed("learned translation storage unavailable".into()));
                }
                saved += 1;
            }
        }
    }
    Ok(json!({"generation": request.generation, "translations": translations, "saved": saved}))
}

/// ABI 1.11 起。查询或写入 Engine 所有的私有已学习释义。
///
/// # Safety
/// 非空的 `request` 指向 `length` 个可读 UTF-8 字节，非空的 `output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_learned_translation(
    request: *const c_char,
    length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        if request.is_null() {
            return Err(Failure::null("request"));
        }
        if length > REQUEST_LIMIT {
            return Err(Failure::invalid("learned translation buffer is too large"));
        }
        let request = unsafe { input_str(request, length, "request") }?;
        let request: Request =
            serde_json::from_str(request).map_err(|error| Failure::invalid(error.to_string()))?;
        let value = execute(request)?;
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn target_gate_returns_an_empty_result_after_validation() {
        let request = serde_json::from_value(json!({
            "directory": "/synthetic/user",
            "target_language": "fr",
            "generation": 7,
            "action": "lookup",
            "items": []
        }))
        .unwrap();
        assert_eq!(
            execute(request).unwrap(),
            json!({"generation": 7, "translations": [], "saved": 0})
        );
    }

    #[test]
    fn remember_and_lookup_use_the_engine_owned_gloss_store() {
        let root = tempfile::tempdir().unwrap();
        let remember = serde_json::from_value(json!({
            "directory": root.path(),
            "target_language": "en",
            "generation": 3,
            "action": "remember",
            "items": [{"text": "测试", "direction": "chinese_to_english", "translation": "test"}]
        }))
        .unwrap();
        assert_eq!(execute(remember).unwrap()["saved"], 1);
        let lookup = serde_json::from_value(json!({
            "directory": root.path(),
            "target_language": "en",
            "generation": 3,
            "action": "lookup",
            "items": [{"text": "测试", "direction": "chinese_to_english"}]
        }))
        .unwrap();
        assert_eq!(
            execute(lookup).unwrap()["translations"],
            json!([{"text": "测试", "translation": "test"}])
        );
    }
}
