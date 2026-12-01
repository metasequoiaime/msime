//! 选中文字造词（#11949）：桌面宿主读到应用里选中的文字后，把它交给这里，得到添加个人词条窗口要预填的种类、编码和词。只读码表和主词库，不写任何东西；编码可能有歧义（多音字、五笔全码分叉），所以只是建议，用户在窗口里改完再走原来的保存路径。

use msime_client_core::preferences::{InputScheme, Preferences, WubiProfile};
use msime_client_services::dictionary::{
    english_code_is_well_formed, is_han_character, pinyin_code_is_well_formed,
    wubi_code_is_well_formed,
};
use serde_json::json;

use super::Kind;

/// 选中文字作为一个词最多几个字。再长就不是词了，多半是误选了一段话；宿主收到这个回答时不打开窗口。
pub(crate) const MAX_SELECTION_CHARACTERS: usize = 32;

/// 选中的文字为空（或只有空白）。
const SELECTION_EMPTY: &str = "selection empty";
/// 选中的文字不能当成一个词：跨行、带控制字符或超过 [`MAX_SELECTION_CHARACTERS`] 个字；请求里的文字过长时也是这个回答。
pub(crate) const SELECTION_UNSUPPORTED: &str = "selection unsupported";

/// 选中文字收成要加的词：去掉两端空白；空的、跨行的、带控制字符的或过长的不收。
fn selection_word(text: &str) -> Result<&str, &'static str> {
    let word = text.trim();
    if word.is_empty() {
        return Err(SELECTION_EMPTY);
    }
    if word.chars().any(char::is_control) || word.chars().count() > MAX_SELECTION_CHARACTERS {
        return Err(SELECTION_UNSUPPORTED);
    }
    Ok(word)
}

/// 这个词该加进哪一类个人词条：全是英文字母（可带 `-`、`'`）的加成英文词；其余的按当前方案，五笔方案按所选的五笔版本，粤语方案加成粤拼词（粤语方案只读粤拼个人词库，加成拼音词它查不到），别的方案都加成拼音词。
pub(crate) fn selection_kind(word: &str, scheme: InputScheme, profile: WubiProfile) -> Kind {
    if english_code_is_well_formed(word) && word.bytes().any(|byte| byte.is_ascii_alphabetic()) {
        return Kind::English;
    }
    match (scheme, profile) {
        (InputScheme::Wubi, WubiProfile::Wubi86) => Kind::Wubi,
        (InputScheme::Wubi, WubiProfile::Wubi98) => Kind::Wubi98,
        (InputScheme::Wubi, WubiProfile::WubiXsj) => Kind::Wubixsj,
        (InputScheme::Cantonese, _) => Kind::Cantonese,
        _ => Kind::Pinyin,
    }
}

fn engine_wubi_profile(kind: Kind) -> Option<msime_engine::WubiProfileKind> {
    match kind {
        Kind::Wubi => Some(msime_engine::WubiProfileKind::Wubi86),
        Kind::Wubi98 => Some(msime_engine::WubiProfileKind::Wubi98),
        Kind::Wubixsj => Some(msime_engine::WubiProfileKind::WubiXsj),
        _ => None,
    }
}

/// 回答 `{kind, key, value}`：`value` 是收好的词，`key` 是建议的编码，查不到可靠的编码时是空串，由用户在窗口里填；粤拼词没有可靠的逐字粤拼来源，编码总是空串。选中的文字收不成一个词（没选、跨行、过长）时 `value` 和 `key` 都是空串，`kind` 仍按方案给，宿主照样打开空白的添加窗口，让按下快捷键总有回应。`scheme` 是宿主当前所在的方案，缺省时用偏好里的方案。
pub(crate) fn selection_entry_json(
    preferences: &Preferences,
    options: &msime_engine::host::EngineOptions,
    text: &str,
    scheme: Option<InputScheme>,
) -> serde_json::Value {
    let word = selection_word(text).unwrap_or_default();
    let kind = selection_kind(
        word,
        scheme.unwrap_or(preferences.scheme),
        preferences.wubi_profile,
    );
    let all_han = word.chars().all(is_han_character);
    let key = match kind {
        Kind::English => word.to_ascii_lowercase(),
        Kind::Pinyin if all_han => {
            let key = msime_engine::host::hanzi_to_pinyin(options, word);
            if pinyin_code_is_well_formed(&key, false) {
                key
            } else {
                String::new()
            }
        }
        Kind::Wubi | Kind::Wubi98 | Kind::Wubixsj if all_han => engine_wubi_profile(kind)
            .and_then(|profile| msime_engine::host::wubi_suggested_code(options, word, profile))
            .filter(|code| wubi_code_is_well_formed(code))
            .unwrap_or_default(),
        _ => String::new(),
    };
    json!({ "kind": kind, "key": key, "value": word })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn selection_word_trims_and_refuses_what_is_not_one_word() {
        assert_eq!(selection_word("  你好\u{3000}"), Ok("你好"));
        assert_eq!(selection_word(""), Err(SELECTION_EMPTY));
        assert_eq!(selection_word(" \t\n "), Err(SELECTION_EMPTY));
        assert_eq!(selection_word("你好\n世界"), Err(SELECTION_UNSUPPORTED));
        assert_eq!(selection_word("你\u{7}好"), Err(SELECTION_UNSUPPORTED));
        let longest = "字".repeat(MAX_SELECTION_CHARACTERS);
        assert_eq!(selection_word(&longest), Ok(longest.as_str()));
        assert_eq!(
            selection_word(&format!("{longest}字")),
            Err(SELECTION_UNSUPPORTED)
        );
    }

    #[test]
    fn selection_kind_follows_the_scheme_and_wubi_profile() {
        use InputScheme::*;
        let kind = |word, scheme, profile| selection_kind(word, scheme, profile);
        assert!(kind("水杉", Wubi, WubiProfile::Wubi86) == Kind::Wubi);
        assert!(kind("水杉", Wubi, WubiProfile::Wubi98) == Kind::Wubi98);
        assert!(kind("水杉", Wubi, WubiProfile::WubiXsj) == Kind::Wubixsj);
        for scheme in [Quanpin, Shuangpin, Japanese] {
            assert!(kind("水杉", scheme, WubiProfile::Wubi86) == Kind::Pinyin);
        }
        // 粤语方案只读粤拼个人词库，五笔版本的偏好不影响它。
        assert!(kind("水杉", Cantonese, WubiProfile::Wubi86) == Kind::Cantonese);
        assert!(kind("水杉", Cantonese, WubiProfile::Wubi98) == Kind::Cantonese);
        assert!(kind("e-mail", Cantonese, WubiProfile::Wubi86) == Kind::English);
        assert!(kind("don't", Wubi, WubiProfile::Wubi86) == Kind::English);
        assert!(kind("e-mail", Quanpin, WubiProfile::Wubi86) == Kind::English);
        // 不全是字母的，或只有符号的，不当英文词。
        assert!(kind("T恤", Wubi, WubiProfile::Wubi86) == Kind::Wubi);
        assert!(kind("--", Quanpin, WubiProfile::Wubi86) == Kind::Pinyin);
        assert!(kind("hello world", Quanpin, WubiProfile::Wubi86) == Kind::Pinyin);
    }
}
