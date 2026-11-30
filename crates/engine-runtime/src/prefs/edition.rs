//! 版本（edition）里与打字有关的子集：版本 id、默认方案、提供的输入方案、四个功能开关和版本默认值。
//!
//! 版本表 `shared/contracts/editions.json` 在编译期嵌入，与 client-core 的 `edition` 模块读的是同一份文件；这里只解析打字要用的字段，资源、产品名和各平台的身份标识仍只由 client-core 解析。两边对每个版本给出相同的答案，由 host-api 的 `typing_preferences` 测试逐版本核对。

use crate::prefs::types::{InputScheme, TouchKeyboardScheme, TouchSchemeOffers};
use serde::Deserialize;
use std::sync::OnceLock;

const EDITIONS_JSON: &str = include_str!("../../../../shared/contracts/editions.json");

/// 本模块认识的版本表格式版本，与 client-core 的相同。
const SCHEMA_VERSION: u32 = 1;

/// 交给 Engine 的方案的固定顺序，与 client-core `host_surface` 的 `ALL_INPUT_SCHEMES` 相同。
const ALL_INPUT_SCHEMES: [InputScheme; 10] = [
    InputScheme::Quanpin,
    InputScheme::Shuangpin,
    InputScheme::Wubi,
    InputScheme::Japanese,
    InputScheme::Korean,
    InputScheme::Cantonese,
    InputScheme::Zhuyin,
    InputScheme::Vietnamese,
    InputScheme::Tibetan,
    InputScheme::Stroke,
];

/// 一个版本里与打字有关的部分。
#[derive(Debug, Clone, PartialEq, Eq, Deserialize)]
pub struct EditionTyping {
    /// 版本 id，例如 `full`、`pinyin`、`wubi`。
    pub id: String,
    /// 本版本提供的输入方案，按版本表的顺序。
    pub input_schemes: Vec<InputScheme>,
    /// 默认方案，也是偏好里的方案不在 `input_schemes` 里时的回退值。
    pub default_scheme: InputScheme,
    /// 叠加在出厂偏好之上的版本默认值。
    pub preference_defaults: EditionPreferenceDefaults,
    /// 本版本是否提供这些可选功能。
    pub features: EditionFeatures,
}

/// 版本默认值。`None` 表示沿用出厂值。与 client-core 一样拒绝未知字段：拼错的键如果被静默忽略，这个版本就会带着错误的默认值发出去。
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct EditionPreferenceDefaults {
    /// 五笔混拼的默认值。
    #[serde(default)]
    pub wubi_mixed_pinyin: Option<bool>,
}

/// 版本提供的可选功能。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize)]
pub struct EditionFeatures {
    /// 临时日文。
    pub temporary_japanese: bool,
    /// 神经网络整句重排。
    pub neural_keyboard: bool,
    /// 非英文目标语言的离线候选释义。
    pub offline_glosses: bool,
    /// 手写输入。
    pub handwriting: bool,
}

#[derive(Deserialize)]
struct EditionTable {
    schema_version: u32,
    editions: Vec<EditionTyping>,
}

fn editions() -> &'static [EditionTyping] {
    static EDITIONS: OnceLock<Vec<EditionTyping>> = OnceLock::new();
    EDITIONS.get_or_init(|| {
        let table: EditionTable =
            serde_json::from_str(EDITIONS_JSON).expect("shared/contracts/editions.json is valid");
        assert_eq!(
            table.schema_version, SCHEMA_VERSION,
            "shared/contracts/editions.json schema_version"
        );
        table.editions
    })
}

impl EditionTyping {
    /// full 版本的 id。
    pub const FULL_ID: &'static str = "full";

    /// 全部版本，按版本表的顺序，第一个是 full。
    pub fn all() -> &'static [EditionTyping] {
        editions()
    }

    /// 按 id 查找版本；版本表里没有这个 id 时返回 `None`。
    pub fn by_id(id: &str) -> Option<&'static EditionTyping> {
        editions().iter().find(|edition| edition.id == id)
    }

    /// full 版本，即现有产品本身。
    pub fn full() -> &'static EditionTyping {
        Self::by_id(Self::FULL_ID).expect("shared/contracts/editions.json defines the full edition")
    }

    /// 本版本是否提供这个方案。
    pub fn offers(&self, scheme: InputScheme) -> bool {
        self.input_schemes.contains(&scheme)
    }

    /// 本版本交给 Engine 的方案：固定顺序里本版本提供的那些，与 client-core `host_surface::offered_input_schemes` 相同。
    pub fn offered_input_schemes(&self) -> Vec<InputScheme> {
        ALL_INPUT_SCHEMES
            .into_iter()
            .filter(|scheme| self.offers(*scheme))
            .collect()
    }
}

/// 与 client-core `Edition::offers_touch_scheme` 同一条规则：入口背后的输入方案在本版本里时提供；手写不属于任何输入方案，由 `features.handwriting` 决定。
impl TouchSchemeOffers for EditionTyping {
    fn offers_touch_scheme(&self, scheme: TouchKeyboardScheme) -> bool {
        let input = match scheme {
            TouchKeyboardScheme::Handwriting => return self.features.handwriting,
            TouchKeyboardScheme::Quanpin
            | TouchKeyboardScheme::NineKey
            | TouchKeyboardScheme::FourteenKey
            | TouchKeyboardScheme::EighteenKey
            | TouchKeyboardScheme::NineKeyShuangpin => InputScheme::Quanpin,
            TouchKeyboardScheme::Xiaohe
            | TouchKeyboardScheme::Ziranma
            | TouchKeyboardScheme::Microsoft
            | TouchKeyboardScheme::Shoudao => InputScheme::Shuangpin,
            TouchKeyboardScheme::Wubi => InputScheme::Wubi,
            TouchKeyboardScheme::JapaneseNineKey | TouchKeyboardScheme::Japanese => {
                InputScheme::Japanese
            }
            TouchKeyboardScheme::Korean => InputScheme::Korean,
            TouchKeyboardScheme::Cantonese | TouchKeyboardScheme::CantoneseShuangpin => {
                InputScheme::Cantonese
            }
            TouchKeyboardScheme::Zhuyin | TouchKeyboardScheme::ZhuyinNineKey => InputScheme::Zhuyin,
            TouchKeyboardScheme::Vietnamese => InputScheme::Vietnamese,
            TouchKeyboardScheme::Tibetan => InputScheme::Tibetan,
            TouchKeyboardScheme::Stroke => InputScheme::Stroke,
        };
        self.offers(input)
    }

    fn input_scheme_count(&self) -> usize {
        self.input_schemes.len()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_edition_table_parses_with_full_first() {
        let all = EditionTyping::all();
        assert_eq!(all[0].id, EditionTyping::FULL_ID);
        assert_eq!(
            EditionTyping::full().offered_input_schemes(),
            ALL_INPUT_SCHEMES
        );
        for edition in all {
            assert!(edition.offers(edition.default_scheme), "{}", edition.id);
            assert_eq!(EditionTyping::by_id(&edition.id), Some(edition));
        }
        assert_eq!(EditionTyping::by_id("no-such-edition"), None);
    }
}
