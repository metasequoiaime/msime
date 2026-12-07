//! ABI 1.10：Engine 的中文候选英文拆词释义。

use serde::Deserialize;
use serde_json::json;
use std::collections::{HashMap, HashSet};
use std::ffi::c_char;
use std::path::Path;

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::MSIME_ENGINE_FAILED;

const REQUEST_LIMIT: usize = 65_536;
const RESOURCES_LIMIT: usize = 4_096;
const MAX_WORD_CHARS: usize = 8;
const MAX_PIECES: usize = 8;
const MAX_CANDIDATE_CHARS: usize = 32;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    generation: u64,
    texts: Vec<String>,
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
        return Err(Failure::invalid("gloss breakdown buffer is too large"));
    }
    unsafe { input_str(pointer, length, name) }
}

fn learner_phrase(piece: &str) -> Option<&'static str> {
    Some(match piece {
        "他" => "he",
        "哪" => "which",
        "哪儿" => "where",
        "哪里" => "where",
        "谁" => "who",
        "什么" => "what",
        "怎么" => "how",
        "为什么" => "why",
        "多少" => "how many",
        "那个" => "that",
        "这样" => "like this",
        "那样" => "like that",
        "个" => "(measure word)",
        "是" => "to be",
        "去" => "to go",
        "来" => "to come",
        "有" => "to have",
        "没有" => "not have",
        "做" => "to do",
        "看" => "to look",
        "说" => "to say",
        "想" => "to want",
        "要" => "to want",
        "会" => "can",
        "能" => "can",
        "给" => "to give",
        "让" => "to let",
        "在" => "at",
        "到" => "to arrive",
        "用" => "to use",
        "吃" => "to eat",
        "喝" => "to drink",
        "爱" => "to love",
        "走" => "to walk",
        "回" => "to return",
        "进" => "to enter",
        "买" => "to buy",
        "卖" => "to sell",
        "找" => "to look for",
        "学" => "to study",
        "打" => "to hit",
        "开" => "to open",
        "关" => "to close",
        "住" => "to live",
        "坐" => "to sit",
        "站" => "to stand",
        "听" => "to listen",
        "写" => "to write",
        "读" => "to read",
        "玩" => "to play",
        "睡" => "to sleep",
        "起" => "to get up",
        "穿" => "to wear",
        "带" => "to bring",
        "等" => "to wait",
        "帮" => "to help",
        "问" => "to ask",
        "告诉" => "to tell",
        "觉得" => "to feel",
        "准备" => "to prepare",
        "不" => "not",
        "都" => "all",
        "太" => "too",
        "就" => "then",
        "才" => "only then",
        "又" => "again",
        "真" => "really",
        "刚" => "just",
        "别" => "do not",
        "一起" => "together",
        "一直" => "always",
        "一定" => "definitely",
        "可能" => "maybe",
        "应该" => "should",
        "正在" => "(in progress)",
        "比较" => "rather",
        "特别" => "especially",
        "突然" => "suddenly",
        "和" => "and",
        "跟" => "with",
        "对" => "to / correct",
        "把" => "(object marker)",
        "被" => "(passive marker)",
        "比" => "than",
        "为" => "for",
        "关于" => "about",
        "像" => "like",
        "离" => "from",
        "当" => "when",
        "的" => "(possessive)",
        "了" => "(completed)",
        "着" => "(ongoing)",
        "过" => "(experienced)",
        "得" => "(complement)",
        "地" => "(adverbial)",
        "吗" => "(question)",
        "呢" => "(question)",
        "吧" => "(suggestion)",
        "东西" => "thing",
        "事" => "matter",
        "事情" => "matter",
        "地方" => "place",
        "办法" => "way",
        "意思" => "meaning",
        "人" => "person",
        "家" => "home",
        "天" => "day",
        "日" => "day",
        "月" => "month",
        "上" => "on",
        "前" => "before",
        "后" => "after",
        "中" => "middle",
        "晚" => "late",
        "坏" => "bad",
        "快" => "fast",
        _ => return None,
    })
}

fn is_han(character: char) -> bool {
    matches!(character as u32, 0x3400..=0x4DBF | 0x4E00..=0x9FFF | 0xF900..=0xFAFF | 0x20000..=0x2FA1F)
}

fn first_phrase(gloss: &str) -> String {
    let phrase = gloss
        .split(';')
        .next()
        .unwrap_or_default()
        .split(',')
        .next()
        .unwrap_or_default()
        .trim();
    let mut plain = String::with_capacity(phrase.len());
    let mut depth: usize = 0;
    for character in phrase.chars() {
        match character {
            '(' => depth += 1,
            ')' => depth = depth.saturating_sub(1),
            _ if depth == 0 => plain.push(character),
            _ => {}
        }
    }
    let plain = plain.split_whitespace().collect::<Vec<_>>().join(" ");
    if plain.is_empty() {
        phrase.to_owned()
    } else {
        plain
    }
}

fn eligible(text: &str) -> bool {
    (2..=MAX_CANDIDATE_CHARS).contains(&text.chars().count()) && text.chars().all(is_han)
}

fn pieces_to_ask(texts: &[String]) -> Vec<String> {
    let mut asked = Vec::new();
    let mut seen = HashSet::new();
    for text in texts {
        let chars = text.chars().collect::<Vec<_>>();
        for start in 0..chars.len() {
            for length in 1..=MAX_WORD_CHARS.min(chars.len() - start) {
                let piece = chars[start..start + length].iter().collect::<String>();
                if seen.insert(piece.clone()) {
                    asked.push(piece);
                }
            }
        }
    }
    asked
}

pub(crate) fn known_pieces(resources: &Path, pieces: &[String]) -> Option<HashMap<String, String>> {
    let paths = ["character-glosses", "word-glosses"].map(|directory| {
        resources
            .parent()
            .map(|parent| parent.join(directory).join("zh-en.db"))
    });
    if paths
        .iter()
        .all(|path| path.as_ref().is_none_or(|path| !path.is_file()))
    {
        return None;
    }
    let lookup = |path: &Option<std::path::PathBuf>, asked: &[String]| -> Vec<(String, String)> {
        let Some(path) = path.as_ref().and_then(|path| path.to_str()) else {
            return Vec::new();
        };
        let candidates = asked
            .iter()
            .map(|piece| (piece.clone(), 0_u8))
            .collect::<Vec<_>>();
        msime_engine::host::candidate_target_glosses(path, "en", &candidates)
            .map(|found| {
                asked
                    .iter()
                    .cloned()
                    .zip(found)
                    .filter(|(_, gloss)| !gloss.is_empty())
                    .collect()
            })
            .unwrap_or_default()
    };
    let singles = pieces
        .iter()
        .filter(|piece| piece.chars().count() == 1)
        .cloned()
        .collect::<Vec<_>>();
    let mut known = lookup(&paths[0], &singles)
        .into_iter()
        .collect::<HashMap<_, _>>();
    for (piece, gloss) in lookup(&paths[1], &pieces) {
        known.entry(piece).or_insert(gloss);
    }
    Some(known)
}

fn render(text: &str, known: &HashMap<String, String>) -> Option<String> {
    let chars = text.chars().collect::<Vec<_>>();
    let mut pieces = Vec::new();
    let mut start = 0;
    while start < chars.len() {
        let found = (1..=MAX_WORD_CHARS.min(chars.len() - start))
            .rev()
            .find_map(|length| {
                let piece = chars[start..start + length].iter().collect::<String>();
                let gloss = learner_phrase(&piece)
                    .map(str::to_owned)
                    .or_else(|| known.get(&piece).map(|gloss| first_phrase(gloss)))?;
                Some((length, piece, gloss))
            });
        match found {
            Some((length, piece, gloss)) => {
                pieces.push((piece, Some(gloss)));
                start += length;
            }
            None => {
                pieces.push((chars[start].to_string(), None));
                start += 1;
            }
        }
    }
    let glossed = pieces
        .iter()
        .filter(|(_, gloss)| gloss.as_deref().is_some_and(|gloss| !gloss.is_empty()))
        .count();
    if glossed < 2 || pieces.len() > MAX_PIECES {
        return None;
    }
    Some(
        pieces
            .into_iter()
            .map(|(piece, gloss)| match gloss {
                Some(gloss) if !gloss.is_empty() => format!("{piece} {gloss}"),
                _ => piece,
            })
            .collect::<Vec<_>>()
            .join(" · "),
    )
}

fn query(request: Request, resources: &str) -> Outcome<serde_json::Value> {
    if request.texts.len() > 64
        || request
            .texts
            .iter()
            .any(|text| text.is_empty() || text.len() > 4096 || text.chars().any(char::is_control))
    {
        return Err(Failure::invalid("breakdown entries exceed limits"));
    }
    let resources = Path::new(resources);
    if !resources.is_absolute() {
        return Err(Failure::invalid("resources path must be absolute"));
    }
    let texts = request
        .texts
        .into_iter()
        .filter(|text| eligible(text))
        .collect::<Vec<_>>();
    let pieces = pieces_to_ask(&texts);
    let breakdowns = known_pieces(resources, &pieces)
        .map(|known| {
            texts
                .iter()
                .filter_map(|text| {
                    render(text, &known)
                        .map(|breakdown| json!({"text": text, "breakdown": breakdown}))
                })
                .collect::<Vec<_>>()
        })
        .unwrap_or_default();
    Ok(json!({"generation": request.generation, "breakdowns": breakdowns}))
}

/// ABI 1.10 起。读取资源旁的中英文拆词表并生成候选的英文逐词释义。
///
/// # Safety
/// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_gloss_breakdown(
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
        let encoded = serde_json::to_string(&value).map_err(|error| failed(error.to_string()))?;
        unsafe { write_owned(output, encoded) };
        Ok(())
    })
}
