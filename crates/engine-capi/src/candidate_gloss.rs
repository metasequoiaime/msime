//! ABI 1.28：Engine 持有候选释义词典，返回与候选位置对应的离线释义。

use serde::Deserialize;
use serde_json::json;
use std::ffi::c_char;
use std::path::{Path, PathBuf};

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::MSIME_ENGINE_FAILED;

const REQUEST_LIMIT: usize = 262_144;
const RESOURCES_LIMIT: usize = 4_096;
const PATH_LIMIT: usize = 4_096;
const CANDIDATE_LIMIT: usize = 4_096;
const TEXT_LIMIT: usize = 4_096;
const RESPONSE_LIMIT: usize = 900_000;
const OFFLINE_LANGUAGES: [&str; 6] = ["fr", "ja", "es", "ru", "de", "ko"];

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    generation: u64,
    #[serde(default)]
    user_data: Option<String>,
    #[serde(default)]
    target_language: Option<String>,
    #[serde(default)]
    state_root: Option<String>,
    candidates: Vec<Candidate>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Candidate {
    text: String,
    source: u8,
}

fn valid_path(path: Option<&str>, name: &'static str) -> Outcome<()> {
    if let Some(path) = path {
        if !path.is_empty() && (path.len() > PATH_LIMIT || !Path::new(path).is_absolute()) {
            return Err(Failure::invalid(format!("{name} path must be absolute")));
        }
    }
    Ok(())
}

fn offline_database(
    resources: &Path,
    state_root: Option<&Path>,
    language: &str,
) -> Option<PathBuf> {
    let name = format!("zh-{language}.db");
    let beside = resources.parent()?.join("offline-glosses").join(&name);
    if beside.is_file() {
        return Some(beside);
    }
    let state = state_root?;
    let installed = state
        .join("resource-packs")
        .join("offline-glosses")
        .join(name);
    installed.is_file().then_some(installed)
}

fn traditional_retry_inputs(
    candidates: &[(String, u8)],
    glosses: &[String],
) -> (Vec<(String, u8)>, Vec<usize>) {
    let mut retry = Vec::new();
    let mut indexes = Vec::new();
    for (index, ((text, source), gloss)) in candidates.iter().zip(glosses).enumerate() {
        if !gloss.is_empty() {
            continue;
        }
        let simplified =
            msime_engine_runtime::chinese_conversion::traditional_to_simplified_characters(text);
        if simplified != *text {
            retry.push((simplified, *source));
            indexes.push(index);
        }
    }
    (retry, indexes)
}

fn source_gets_no_gloss(source: u8) -> bool {
    matches!(source, 6 | 7 | 13 | 14 | 15 | 16 | 18)
}

fn lookup(
    resources: &Path,
    user_data: &str,
    state_root: Option<&Path>,
    target_language: Option<&str>,
    candidates: &[(String, u8)],
) -> Outcome<Vec<String>> {
    match target_language {
        None | Some("en") => msime_engine::host::candidate_glosses_with_user(
            resources
                .to_str()
                .ok_or_else(|| Failure::invalid("resources path is not UTF-8"))?,
            user_data,
            candidates,
        )
        .map_err(|_| {
            Failure::new(
                MSIME_ENGINE_FAILED,
                "candidate gloss dictionary unavailable",
            )
        }),
        Some(language) if OFFLINE_LANGUAGES.contains(&language) => {
            let Some(database) = offline_database(resources, state_root, language) else {
                return Ok(vec![String::new(); candidates.len()]);
            };
            let database = database.to_str().ok_or_else(|| {
                Failure::new(
                    MSIME_ENGINE_FAILED,
                    "candidate gloss dictionary unavailable",
                )
            })?;
            msime_engine::host::candidate_target_glosses(database, language, candidates).map_err(
                |_| {
                    Failure::new(
                        MSIME_ENGINE_FAILED,
                        "candidate gloss dictionary unavailable",
                    )
                },
            )
        }
        Some(_) => Err(Failure::invalid("invalid candidate gloss language")),
    }
}

fn query(request: Request, resources: &str) -> Outcome<serde_json::Value> {
    if request.candidates.len() > CANDIDATE_LIMIT
        || request.candidates.iter().any(|candidate| {
            candidate.text.is_empty()
                || candidate.text.len() > TEXT_LIMIT
                || candidate.text.chars().any(char::is_control)
        })
    {
        return Err(Failure::invalid("candidate gloss entries exceed limits"));
    }
    valid_path(request.user_data.as_deref(), "user data")?;
    valid_path(request.state_root.as_deref(), "state root")?;
    let resources_path = Path::new(resources);
    if !resources_path.is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    if let Some(language) = request.target_language.as_deref() {
        if language == "zh" || !OFFLINE_LANGUAGES.contains(&language) && language != "en" {
            return Err(Failure::invalid("invalid candidate gloss language"));
        }
    }
    let candidates = request
        .candidates
        .into_iter()
        .map(|candidate| (candidate.text, candidate.source))
        .collect::<Vec<_>>();
    let user_data = request
        .user_data
        .as_deref()
        .filter(|path| !path.is_empty())
        .unwrap_or("");
    let state_root = request
        .state_root
        .as_deref()
        .filter(|path| !path.is_empty())
        .map(Path::new);
    let lookup_once = |items: &[(String, u8)]| {
        lookup(
            resources_path,
            user_data,
            state_root,
            request.target_language.as_deref(),
            items,
        )
    };
    let mut glosses = lookup_once(&candidates)?;
    if glosses.len() != candidates.len() {
        return Err(Failure::new(
            MSIME_ENGINE_FAILED,
            "candidate gloss response mismatch",
        ));
    }
    for (candidate, gloss) in candidates.iter().zip(&mut glosses) {
        if source_gets_no_gloss(candidate.1) {
            gloss.clear();
        }
    }
    let (retry, indexes) = traditional_retry_inputs(&candidates, &glosses);
    if !retry.is_empty() {
        let found = lookup_once(&retry)?;
        if found.len() == retry.len() {
            for (index, gloss) in indexes.into_iter().zip(found) {
                glosses[index] = gloss;
            }
        }
    }
    for (candidate, gloss) in candidates.iter().zip(&mut glosses) {
        if source_gets_no_gloss(candidate.1) {
            gloss.clear();
        }
    }
    let mut translations = Vec::new();
    let mut response_size = 32usize;
    for ((text, _), gloss) in candidates.into_iter().zip(glosses) {
        if gloss.is_empty() {
            continue;
        }
        response_size = response_size
            .checked_add(text.len())
            .and_then(|size| size.checked_add(gloss.len()))
            .ok_or_else(|| Failure::invalid("candidate gloss response exceeds limits"))?;
        if gloss.len() > TEXT_LIMIT || response_size > RESPONSE_LIMIT {
            return Err(Failure::invalid("candidate gloss response exceeds limits"));
        }
        translations.push(json!({"text": text, "translation": gloss}));
    }
    Ok(json!({"generation": request.generation, "translations": translations}))
}

/// ABI 1.28 起。读取 Engine 所有者持有的候选释义词典并返回位置安全的结果。
///
/// # Safety
/// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_candidate_gloss(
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
        if request.is_null() || resources.is_null() {
            return Err(Failure::null("request or resources"));
        }
        if request_length > REQUEST_LIMIT || resources_length > RESOURCES_LIMIT {
            return Err(Failure::invalid("candidate gloss buffer is too large"));
        }
        let request = unsafe { input_str(request, request_length, "request")? };
        let resources = unsafe { input_str(resources, resources_length, "resources")? };
        let request: Request =
            serde_json::from_str(request).map_err(|error| Failure::invalid(error.to_string()))?;
        let value = query(request, resources)?;
        let encoded = serde_json::to_string(&value)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use rusqlite::Connection;

    #[test]
    fn candidate_gloss_keeps_positions_and_filters_special_sources() {
        let root = tempfile::tempdir().expect("temporary directory");
        let resources = root.path().join("resources");
        std::fs::create_dir_all(&resources).expect("resources directory");
        let database = resources.join("msime-english.db");
        let connection = Connection::open(database).expect("English database");
        connection
            .execute_batch(
                "CREATE TABLE english_words(word TEXT,display TEXT,weight INTEGER);
                 CREATE TABLE en_zh_glosses(english TEXT PRIMARY KEY,chinese_gloss TEXT);
                 CREATE TABLE zh_en_glosses(chinese TEXT PRIMARY KEY,english_gloss TEXT);
                 INSERT INTO zh_en_glosses VALUES('你好','hello');",
            )
            .expect("English schema");
        let request = Request {
            generation: 7,
            user_data: None,
            target_language: None,
            state_root: None,
            candidates: vec![
                Candidate {
                    text: "你好".into(),
                    source: 0,
                },
                Candidate {
                    text: "🙂".into(),
                    source: 6,
                },
            ],
        };
        let value = query(request, resources.to_str().expect("UTF-8 path")).expect("query");
        assert_eq!(value["generation"], 7);
        assert_eq!(value["translations"][0]["text"], "你好");
        assert_eq!(value["translations"][0]["translation"], "hello");
        assert_eq!(value["translations"].as_array().unwrap().len(), 1);
    }
}
