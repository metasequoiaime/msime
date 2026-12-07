//! ABI 1.8：Engine 所有的离线读音查询。

use serde::Deserialize;
use serde_json::json;
use std::collections::HashMap;
use std::ffi::c_char;
use std::path::{Path, PathBuf};

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::{MSIME_ENGINE_FAILED, MSIME_ENGINE_INVALID_ARGUMENT};

const REQUEST_LIMIT: usize = 262_144;
const RESOURCES_LIMIT: usize = 4_096;
const MAX_WORDS: usize = 4;
const MAX_WORD_BYTES: usize = 40;
const MAX_TARGET_TERM_CHARS: usize = 40;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    generation: u64,
    items: Vec<Item>,
    #[serde(default)]
    supplementary_resources: Option<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Item {
    text: String,
    language: String,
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
        return Err(Failure::invalid("invalid pronunciation buffer"));
    }
    // 调用方保证这段长度范围可读。
    unsafe { input_str(pointer, length, name) }
}

pub(crate) fn database_beside(
    resources: &Path,
    supplementary: Option<&Path>,
    directory: &str,
    name: &str,
) -> Option<PathBuf> {
    [
        resources
            .parent()
            .map(|root| root.join(directory).join(name)),
        supplementary.map(|root| root.join(directory).join(name)),
    ]
    .into_iter()
    .flatten()
    .find(|path| path.is_file())
}

fn target_term(text: &str) -> Option<String> {
    let first = text
        .split([';', '；', ',', '，', '、', '/', '?', '？'])
        .next()
        .unwrap_or_default();
    let mut plain = String::with_capacity(first.len());
    let mut depth = 0usize;
    for character in first.chars() {
        match character {
            '(' | '（' => depth += 1,
            ')' | '）' => depth = depth.checked_sub(1)?,
            _ if depth == 0 => plain.push(character),
            _ => {}
        }
    }
    if depth != 0 {
        return None;
    }
    let term = plain.split_whitespace().collect::<Vec<_>>().join(" ");
    (!term.is_empty() && term.chars().count() <= MAX_TARGET_TERM_CHARS).then_some(term)
}

fn english_words(text: &str) -> Option<Vec<String>> {
    let first = text
        .split([';', '；', ',', '，', '/', '?', '？'])
        .next()
        .unwrap_or_default();
    let mut plain = String::with_capacity(first.len());
    let mut depth = 0usize;
    for character in first.chars() {
        match character {
            '(' | '（' => depth += 1,
            ')' | '）' => depth = depth.checked_sub(1)?,
            _ if depth == 0 => plain.push(character),
            _ => {}
        }
    }
    if depth != 0 {
        return None;
    }
    let mut words = plain
        .split_whitespace()
        .map(str::to_ascii_lowercase)
        .collect::<Vec<_>>();
    if words.len() > 1 && matches!(words[0].as_str(), "to" | "a" | "an" | "the") {
        words.remove(0);
    }
    let usable = |word: &String| {
        !word.is_empty()
            && word.len() <= MAX_WORD_BYTES
            && word.starts_with(|character: char| character.is_ascii_alphabetic())
            && word.ends_with(|character: char| character.is_ascii_alphabetic())
            && word
                .chars()
                .all(|character| character.is_ascii_alphabetic() || matches!(character, '-' | '\''))
    };
    (!words.is_empty() && words.len() <= MAX_WORDS && words.iter().all(usable)).then_some(words)
}

fn english_readings(database: &str, texts: &[String]) -> Result<Vec<String>, String> {
    let terms = texts
        .iter()
        .map(|text| english_words(text))
        .collect::<Vec<_>>();
    let mut unique = terms
        .iter()
        .flatten()
        .flatten()
        .cloned()
        .collect::<Vec<_>>();
    unique.sort();
    unique.dedup();
    let phonetics = msime_engine::host::english_phonetics(database, &unique)
        .map_err(|_| "pronunciation dictionary unavailable".to_owned())?;
    if phonetics.len() != unique.len() {
        return Err("pronunciation dictionary response mismatch".into());
    }
    let known = unique
        .iter()
        .zip(&phonetics)
        .filter(|(_, phonetic)| !phonetic.is_empty())
        .map(|(word, phonetic)| (word.clone(), phonetic.clone()))
        .collect::<HashMap<_, _>>();
    Ok(terms
        .into_iter()
        .map(|words| {
            words
                .and_then(|words| {
                    words
                        .iter()
                        .map(|word| known.get(word))
                        .collect::<Option<Vec<_>>>()
                })
                .map(|parts| {
                    format!(
                        "/{}/",
                        parts
                            .into_iter()
                            .map(String::as_str)
                            .collect::<Vec<_>>()
                            .join(" ")
                    )
                })
                .unwrap_or_default()
        })
        .collect())
}

fn target_readings(
    database: &str,
    language: &str,
    texts: &[String],
) -> Result<Vec<String>, String> {
    let terms = texts
        .iter()
        .map(|text| target_term(text))
        .collect::<Vec<_>>();
    let mut unique = terms
        .iter()
        .flatten()
        .flat_map(|term| [term.clone(), term.to_lowercase()])
        .collect::<Vec<_>>();
    unique.sort();
    unique.dedup();
    let readings = msime_engine::host::phonetics(database, language, &unique)
        .map_err(|_| "pronunciation dictionary unavailable".to_owned())?;
    if readings.len() != unique.len() {
        return Err("pronunciation dictionary response mismatch".into());
    }
    let known = unique
        .iter()
        .zip(&readings)
        .filter(|(_, reading)| !reading.is_empty())
        .map(|(term, reading)| (term.clone(), reading.clone()))
        .collect::<HashMap<_, _>>();
    Ok(terms
        .into_iter()
        .map(|term| {
            term.and_then(|term| {
                known
                    .get(&term)
                    .or_else(|| known.get(&term.to_lowercase()))
                    .cloned()
            })
            .unwrap_or_default()
        })
        .collect())
}

fn query(request: Request, resources: &str) -> Outcome<serde_json::Value> {
    if request.items.len() > 4096
        || request.items.iter().any(|item| {
            item.text.is_empty()
                || item.text.len() > 4096
                || item.text.chars().any(char::is_control)
        })
    {
        return Err(Failure::invalid("pronunciation entries exceed limits"));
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
    if request
        .items
        .iter()
        .any(|item| !msime_engine::host::PHONETIC_LANGUAGES.contains(&item.language.as_str()))
    {
        return Err(Failure::invalid("invalid pronunciation request"));
    }
    let mut readings = vec![String::new(); request.items.len()];
    for language in msime_engine::host::PHONETIC_LANGUAGES {
        let positions = request
            .items
            .iter()
            .enumerate()
            .filter(|(_, item)| item.language == language)
            .map(|(position, _)| position)
            .collect::<Vec<_>>();
        if positions.is_empty() {
            continue;
        }
        let directory = if language == "en" {
            "pronunciations"
        } else {
            "target-pronunciations"
        };
        let name = if language == "en" {
            "en-phonetic.db".to_owned()
        } else {
            format!("{language}-phonetic.db")
        };
        let Some(database) = database_beside(resources, supplementary, directory, &name) else {
            continue;
        };
        let Some(database) = database.to_str() else {
            continue;
        };
        let texts = positions
            .iter()
            .map(|&position| request.items[position].text.clone())
            .collect::<Vec<_>>();
        let answers = if language == "en" {
            english_readings(database, &texts)
        } else {
            target_readings(database, language, &texts)
        };
        let Ok(answers) = answers else { continue };
        for (position, answer) in positions.into_iter().zip(answers) {
            readings[position] = answer;
        }
    }
    let pronunciations = request
        .items
        .into_iter()
        .zip(readings)
        .filter(|(_, pronunciation)| !pronunciation.is_empty())
        .map(|(item, pronunciation)| json!({"text": item.text, "language": item.language, "pronunciation": pronunciation}))
        .collect::<Vec<_>>();
    Ok(json!({"generation": request.generation, "pronunciations": pronunciations}))
}

/// ABI 1.8 起。读取 Engine 资源目录旁的英文与多语言读音表，查询请求沿用 `pronunciation_request` 的 JSON 形状。
///
/// # Safety
/// `request` 与 `resources` 指向各自长度的可读 UTF-8 字节，`output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_pronunciation(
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
        let request_text = unsafe { input(request, request_length, REQUEST_LIMIT, "request") }?;
        let resources =
            unsafe { input(resources, resources_length, RESOURCES_LIMIT, "resources") }?;
        let request: Request = serde_json::from_str(request_text)
            .map_err(|error| Failure::new(MSIME_ENGINE_INVALID_ARGUMENT, error.to_string()))?;
        let value = query(request, resources)?;
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
