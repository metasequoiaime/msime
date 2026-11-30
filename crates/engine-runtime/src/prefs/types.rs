//! 打字字段用到的偏好类型：方案与布局、各语言方案的设置、标点样式、整句联想、混输与多语言、候选选择键、模糊音、双拼与五笔键位、双拼辅助码的触发方式、触屏键盘启用的方案和辅助码设置等，连同它们的 serde 属性、默认值和 serde 辅助函数。
//!
//! 这些类型原来定义在 client-core 的 `preferences.rs`，由 P1C-06 原样搬来，触屏方案与辅助码两组由 P1C-12 搬来（derive 和 serde 属性字符串一字未改，序列化字节不变）；client-core 在自己的 `preferences` 模块里把它们原样接回，旧路径照旧可用。`Preferences` 自己的 serde 属性也要点名的辅助函数在这里是 `#[doc(hidden)] pub`，client-core 按名字导入，属性字符串保持不变。

use crate::chinese_conversion::TraditionalVariant;
use serde::{Deserialize, Serialize};
use std::collections::{BTreeMap, BTreeSet};

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum InputScheme {
    #[default]
    Quanpin,
    Shuangpin,
    Wubi,
    Japanese,
    /// Korean Hangul on the Dubeolsik layout. The Engine ordinal is 4.
    Korean,
    /// Cantonese in toneless Jyutping, read from `msime-cantonese.db`. A Chinese scheme. The Engine ordinal is 5.
    Cantonese,
    /// Bopomofo on the Dachen layout, read from `msime-zhuyin.db`. A Chinese scheme. The Engine ordinal is 6.
    Zhuyin,
    /// Vietnamese through Telex or VNI, set in `vietnamese`. The Engine ordinal is 7.
    Vietnamese,
    /// 藏文：在拉丁字母键盘上按 EWTS（扩展威利转写）输入，不用词库，也不是中文方案。Engine 序号为 8。
    Tibetan,
    /// 笔画：按横竖撇点折（h s p n z，x 为通配）笔顺输入单字，读取 `msime-stroke.db`。是中文方案。Engine 序号为 9。
    Stroke,
}

/// 候选词翻译（在线、系统、账号和 AI 翻译服务，以及只为候选词翻译查的离线词典）画在哪些候选下面。「显示英文释义」开关的离线释义不受它限制，照旧每个候选都有。
///
/// 新装和缺这个键的旧文档都是「仅当前高亮」：维护者认为每个候选都带一行译文太乱，而且只问高亮的那一个也省翻译接口的调用。读文档时不认识的值同样按「仅当前高亮」读。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum CandidateTranslationScope {
    /// 只翻译当前高亮的候选：没移动过高亮时是第一个，用方向键、Tab 或鼠标悬停移动高亮后跟着高亮走。
    #[default]
    Highlighted,
    /// 当前页每个候选都翻译，这个选项出现以前的行为。
    All,
}

impl CandidateTranslationScope {
    /// 文档和宿主请求里的写法。
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Highlighted => "highlighted",
            Self::All => "all",
        }
    }

    /// 严格解析：只认 `highlighted`、`all`，其他值为 `None`。偏好文档走宽松的反序列化。
    pub fn parse(value: &str) -> Option<Self> {
        match value {
            "highlighted" => Some(Self::Highlighted),
            "all" => Some(Self::All),
            _ => None,
        }
    }
}

impl<'de> Deserialize<'de> for CandidateTranslationScope {
    fn deserialize<D: serde::Deserializer<'de>>(deserializer: D) -> Result<Self, D::Error> {
        // 不认识的字符串按默认的「仅当前高亮」；不是字符串照样报错，和其他字段的类型错误一致。
        let value = String::deserialize(deserializer)?;
        Ok(Self::parse(&value).unwrap_or_default())
    }
}

/// Presentation layout for touch keyboard hosts. Desktop hosts preserve but ignore it.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum TouchKeyboardLayout {
    #[default]
    TwentySixKey,
    NineKey,
    Handwriting,
    /// 全拼 14 键：QWERTY 上相邻两个字母一个键（L、M 单独一键），按组消歧，与九键共用九宫格会话。只配全拼。
    FourteenKey,
    /// 九键双拼：数字键上每个音节固定两位（声母一位、韵母一位），表由 `nine_key_shuangpin_profile` 选，与九键共用九宫格会话（#6572）。引擎方案是全拼，不配别的方案。
    NineKeyShuangpin,
    /// 全拼十八键；Android 和 iOS 原生宿主创建会话时按它自动开启十八键全拼网格（host-api 的 `layout_key_grid_for`），鸿蒙宿主自己按它调用 `msime_client_set_key_grid`，其他宿主保留但忽略这个偏好。
    EighteenKey,
}

/// 触屏双拼的字母键布局；与全拼的布局独立保存，切换方案后仍保留选择。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum TouchShuangpinLayout {
    #[default]
    TwentySixKey,
    FourteenKey,
    EighteenKey,
}

impl TouchShuangpinLayout {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }
}

/// 触屏五笔的字母键布局；与全拼、双拼的布局独立保存，切换 86 / 98 码表后仍保留选择。14 键与全拼 14 键同一个键面，引擎按组展开五笔码表。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum TouchWubiLayout {
    #[default]
    TwentySixKey,
    FourteenKey,
}

impl TouchWubiLayout {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }
}

/// Stable Apple-compatible entries shown by touch-keyboard scheme pickers.
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum TouchKeyboardScheme {
    Quanpin,
    NineKey,
    Xiaohe,
    Ziranma,
    Microsoft,
    Shoudao,
    Wubi,
    JapaneseNineKey,
    Japanese,
    Handwriting,
    Korean,
    /// 粤拼 26 键: toneless Jyutping on the pinyin 26-key letters (`InputScheme::Cantonese`).
    Cantonese,
    /// 大千注音: bopomofo on the four-row Dachen keyboard, each key sending its Dachen ASCII key (`InputScheme::Zhuyin`).
    Zhuyin,
    /// 越南语 26 键: Vietnamese on the Latin 26-key letters, composed by the method in `Preferences::vietnamese` (`InputScheme::Vietnamese`).
    Vietnamese,
    /// 藏文 26 键：在拉丁 26 键字母上按 EWTS 威利转写输入藏文，字母区分大小写（`InputScheme::Tibetan`）。
    Tibetan,
    /// 笔画键盘：横竖撇点折加一个通配键，每个键发送对应的笔画字母 h s p n z 或 x（`InputScheme::Stroke`）。不论选的是 26 键还是九键布局，宿主都画这个笔画键盘。
    Stroke,
    /// 注音 9 键：数字键 1-0 各承载几个注音符号（US 6,009,444 FIG.1 的分组），声调键 ˉ ˊ ˇ ˋ ˙ 结束一个音节，与大千注音一样输出繁体（`InputScheme::Zhuyin` 配 `TouchKeyboardLayout::NineKey`）。
    ZhuyinNineKey,
    /// 全拼 14 键（`InputScheme::Quanpin` 配 `TouchKeyboardLayout::FourteenKey`）。默认不启用，由用户在「添加语言」或全拼的布局选择里打开。
    FourteenKey,
    /// 九键双拼（`InputScheme::Quanpin` 配 `TouchKeyboardLayout::NineKeyShuangpin`，表由 `nine_key_shuangpin_profile` 选）。默认不启用。
    NineKeyShuangpin,
    /// 全拼十八键（`InputScheme::Quanpin` 配 `TouchKeyboardLayout::EighteenKey`），Android、iOS 和鸿蒙的触屏键盘都有；默认不启用，由用户选择布局。
    EighteenKey,
    /// 粤语双拼 26 键：与粤拼共用词典，按选中入口显式解释同形两键码。
    CantoneseShuangpin,
}

impl TouchKeyboardScheme {
    /// Every touch scheme in picker order. Schemes are appended, never reordered.
    pub const ALL: [Self; 21] = [
        Self::Quanpin,
        Self::NineKey,
        Self::Xiaohe,
        Self::Ziranma,
        Self::Microsoft,
        Self::Shoudao,
        Self::Wubi,
        Self::JapaneseNineKey,
        Self::Japanese,
        Self::Handwriting,
        Self::Korean,
        Self::Cantonese,
        Self::Zhuyin,
        Self::Vietnamese,
        Self::Tibetan,
        Self::Stroke,
        Self::ZhuyinNineKey,
        Self::FourteenKey,
        Self::NineKeyShuangpin,
        Self::EighteenKey,
        Self::CantoneseShuangpin,
    ];

    /// 新装时键盘显示的方案：只有中文方案（拼音、双拼、五笔和手写）。日文（9 键和 26 键）、韩文、粤拼、注音（大千和 9 键）、越南文、藏文和笔画都由用户自己在「添加语言」里打开：日文词典和语言词库在 Android 上按需下载，默认不启用它们，新装用户就不会看到一个还没有词典的键盘。全拼 14 键也不默认启用：它是全拼的另一种键面，由用户在全拼的布局选择或「添加语言」里打开。
    ///
    /// 只用于新装：还没有偏好文件、状态目录也没有被以前的版本准备过的时候（见 `PreferencesStore` 读不到文件时的处理）。已有的文档没存列表时按 [`Self::LEGACY_DEFAULT_ENABLED`]，存过列表的照旧按它保存的列表。
    pub const DEFAULT_ENABLED: [Self; 8] = [
        Self::Quanpin,
        Self::NineKey,
        Self::Xiaohe,
        Self::Ziranma,
        Self::Microsoft,
        Self::Shoudao,
        Self::Wubi,
        Self::Handwriting,
    ];

    /// 默认值改成只有中文之前的默认启用列表：除粤拼、注音（大千和 9 键）、越南文、藏文和笔画以外的全部，日文（9 键和 26 键）和韩文也在里面。
    ///
    /// 以前的版本在启用列表等于这份默认值时不把 `touch_keyboard_schemes` 写进文档，所以已有文档里没有 `enabled` 就表示用户看到的是这份列表。读入这样的文档、以及以前的版本准备过却从没存过偏好的状态目录，都按这份列表，升级不会让日文和韩文键盘消失。现在的版本总是把列表写出来，不会再产生没有列表的文档。与 Android `KeyboardScheme.optIn` 之外的那些方案一致。
    pub const LEGACY_DEFAULT_ENABLED: [Self; 11] = [
        Self::Quanpin,
        Self::NineKey,
        Self::Xiaohe,
        Self::Ziranma,
        Self::Microsoft,
        Self::Shoudao,
        Self::Wubi,
        Self::JapaneseNineKey,
        Self::Japanese,
        Self::Handwriting,
        Self::Korean,
    ];
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum ChineseScheme {
    Quanpin,
    Shuangpin,
    Wubi,
    Cantonese,
    Zhuyin,
    Stroke,
}

impl ChineseScheme {
    /// `scheme` 是中文方案时对应的 `ChineseScheme`，日文、韩文、越南文等方案没有。
    pub fn of(scheme: InputScheme) -> Option<Self> {
        match scheme {
            InputScheme::Quanpin => Some(Self::Quanpin),
            InputScheme::Shuangpin => Some(Self::Shuangpin),
            InputScheme::Wubi => Some(Self::Wubi),
            InputScheme::Cantonese => Some(Self::Cantonese),
            InputScheme::Zhuyin => Some(Self::Zhuyin),
            InputScheme::Stroke => Some(Self::Stroke),
            InputScheme::Japanese
            | InputScheme::Korean
            | InputScheme::Vietnamese
            | InputScheme::Tibetan => None,
        }
    }
}

impl From<ChineseScheme> for InputScheme {
    fn from(scheme: ChineseScheme) -> Self {
        match scheme {
            ChineseScheme::Quanpin => Self::Quanpin,
            ChineseScheme::Shuangpin => Self::Shuangpin,
            ChineseScheme::Wubi => Self::Wubi,
            ChineseScheme::Cantonese => Self::Cantonese,
            ChineseScheme::Zhuyin => Self::Zhuyin,
            ChineseScheme::Stroke => Self::Stroke,
        }
    }
}

/// 韩语实体键盘布局；缺少字段时保留两套式。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum KoreanLayout {
    #[default]
    Dubeolsik,
    Romaja,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(default)]
pub struct KoreanPreferences {
    pub layout: KoreanLayout,
}

/// 桌面宿主的粤拼按什么解释：`Jyutping` 是普通粤拼，前两键不是完整音节、又能解成双拼码时自动按粤语双拼读；`Shuangpin` 从第一键起按粤语双拼两键一音节读，与粤拼同形的码（如 `oi`）也按双拼。触屏宿主不读这一项，粤语双拼在那里是独立的触屏方案（`TouchKeyboardScheme::CantoneseShuangpin`）。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum CantoneseInputMethod {
    #[default]
    Jyutping,
    Shuangpin,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(default)]
pub struct CantonesePreferences {
    pub input_method: CantoneseInputMethod,
}

impl CantonesePreferences {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }
}

/// How Vietnamese letters and tones are typed. The Engine code is the declaration order (`vietnamese_input_method`).
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum VietnameseInputMethod {
    #[default]
    Telex,
    Vni,
}

/// Where the tone mark goes in an `oa`, `oe` or `uy` syllable: modern places it on the second vowel (hoà), classic on the first (hòa). The Engine code is the declaration order (`vietnamese_tone_style`).
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum VietnameseToneStyle {
    #[default]
    Modern,
    Classic,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(default)]
pub struct VietnamesePreferences {
    pub input_method: VietnameseInputMethod,
    pub tone_style: VietnameseToneStyle,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum PunctuationLock {
    #[default]
    Follow,
    Chinese,
    English,
}

/// 中文标点下 `'` 和 `"` 键出哪种引号。`Corner` 按键对应：`'` 出「」，`"`（Shift+'）出『』。`CornerWhenTraditional` 在 `traditional_chinese_output` 打开时等于 `Corner`，否则等于 `Curly`；解析见 `crate::punctuation::punctuation_marks`。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum QuoteStyle {
    #[default]
    Curly,
    Corner,
    CornerWhenTraditional,
}

impl QuoteStyle {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }
}

/// 中文标点下 `[` `]` 键出实心【】还是空心〖〗。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum BracketStyle {
    #[default]
    Solid,
    Hollow,
}

impl BracketStyle {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum TranslationTargetLanguage {
    #[default]
    En,
    Fr,
    Ja,
    Es,
    Ru,
    De,
    Ko,
}

/// octagram `.gram` 语法模型选择：`None` 不用语法模型（默认），其余三项
/// 各对应一个按需下载的资源包（`grammar-model-<变体>`）。白霜（GPL-3.0 且
/// 构建链许可未声明）本轮不提供。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum GrammarModel {
    #[default]
    None,
    /// 万象 LTS（CC-BY-4.0），`wanxiang-lts-zh-hans.gram`。
    Wanxiang,
    /// 八股文·词级（LGPL-3.0），`zh-hans-t-essay-bgw.gram`。
    BaguwenWord,
    /// 八股文·词级紧凑（LGPL-3.0），`zh-hans-t-essay-bgw-compact.gram`。
    BaguwenCompact,
    /// 白霜/墨奇（实验，GPL-3.0 且构建链许可未声明），`zh-moqi.gram`。
    /// 收录与旧版 Windows 正式版一致，界面上标「实验」。
    Baishuang,
}

/// 整句联想的候选来源与模型重排。词网格一直默认开；逐键重排（`neural_keyboard`，整句联想「增强」）默认开，挂不挂、挂哪一档由 host-api 在每台设备上按自测速度决定（见 `.agents/notes/implemented/feature/2026-11-02-keystroke-reranker-default-on.md`）；桌面的停顿重排（`neural_desktop`）仍要自己打开，它要另下一个模型。
#[derive(Debug, Clone, Copy, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SentenceAssociationPreferences {
    #[serde(default = "enabled_by_default")]
    pub word_lattice: bool,
    /// Runs the desktop sentence model as the input runtime's settled reranker once typing pauses, when a host has installed it; the Engine never loads that model.
    #[serde(default)]
    pub neural_desktop: bool,
    /// 整句联想「增强」：把逐键重排器挂到 input runtime 上（版本带模型时）；引擎自己那层键盘模型不跟它走。默认开，缺键时按开读；host-api 只在这台设备跑得进逐键预算时才真的挂（`ffi::keyboard_reranker`），跑不进时与「标准」相同。默认改成开之前写下的文档里存着当时默认的 `false`，由 [`Preferences::settle_keyboard_reranker_default`] 在读入时一次性改过来。
    #[serde(default = "enabled_by_default")]
    pub neural_keyboard: bool,
    #[serde(default)]
    pub show_next_on_duplicate: bool,
    /// octagram `.gram` 语法模型：对应资源包装好后引擎才拿到文件路径，
    /// 选中但还没下载时等于 `None`（逐字节退回无模型基线）。
    #[serde(default)]
    pub grammar_model: GrammarModel,
    /// 搭配项标定系数（log10 域）：0 = 关闭加成。与 Windows `[association]`
    /// `sentence_collocation_weight` 同名同出厂值；不进设置页，只在
    /// preferences.json 里手调，等于出厂值时不写进文档。键缺失、类型不符或
    /// 非有限值时回出厂值（见 `deserialize_sentence_collocation_weight`）。
    #[serde(
        deserialize_with = "deserialize_sentence_collocation_weight",
        skip_serializing_if = "is_default_sentence_collocation_weight"
    )]
    pub sentence_collocation_weight: f64,
    /// 搭配上下文与词的码点长度上限/下限，对应 Windows `sentence_collocation_max_length`
    /// / `sentence_collocation_min_length`；取值口径与写入约定同 `sentence_collocation_weight`。
    #[serde(
        deserialize_with = "deserialize_sentence_collocation_max_length",
        skip_serializing_if = "is_default_sentence_collocation_max_length"
    )]
    pub sentence_collocation_max_length: i32,
    #[serde(
        deserialize_with = "deserialize_sentence_collocation_min_length",
        skip_serializing_if = "is_default_sentence_collocation_min_length"
    )]
    pub sentence_collocation_min_length: i32,
    /// 命中搭配的惩罚，对应 Windows `sentence_collocation_penalty`。
    #[serde(
        deserialize_with = "deserialize_sentence_collocation_penalty",
        skip_serializing_if = "is_default_sentence_collocation_penalty"
    )]
    pub sentence_collocation_penalty: f64,
    /// 全部窗口未命中时的常数分，对应 Windows `sentence_collocation_non_penalty`。
    #[serde(
        deserialize_with = "deserialize_sentence_collocation_non_penalty",
        skip_serializing_if = "is_default_sentence_collocation_non_penalty"
    )]
    pub sentence_collocation_non_penalty: f64,
    /// 搭配长度低于下限时的弱命中惩罚，对应 Windows `sentence_collocation_weak_penalty`。
    #[serde(
        deserialize_with = "deserialize_sentence_collocation_weak_penalty",
        skip_serializing_if = "is_default_sentence_collocation_weak_penalty"
    )]
    pub sentence_collocation_weak_penalty: f64,
    /// 句尾词的「词+$」项惩罚，对应 Windows `sentence_collocation_rear_penalty`。
    #[serde(
        deserialize_with = "deserialize_sentence_collocation_rear_penalty",
        skip_serializing_if = "is_default_sentence_collocation_rear_penalty"
    )]
    pub sentence_collocation_rear_penalty: f64,
}

impl Default for SentenceAssociationPreferences {
    fn default() -> Self {
        Self {
            word_lattice: true,
            neural_desktop: false,
            neural_keyboard: true,
            show_next_on_duplicate: false,
            grammar_model: GrammarModel::None,
            sentence_collocation_weight: SENTENCE_COLLOCATION_WEIGHT_DEFAULT,
            sentence_collocation_max_length: SENTENCE_COLLOCATION_MAX_LENGTH_DEFAULT,
            sentence_collocation_min_length: SENTENCE_COLLOCATION_MIN_LENGTH_DEFAULT,
            sentence_collocation_penalty: SENTENCE_COLLOCATION_PENALTY_DEFAULT,
            sentence_collocation_non_penalty: SENTENCE_COLLOCATION_NON_PENALTY_DEFAULT,
            sentence_collocation_weak_penalty: SENTENCE_COLLOCATION_WEAK_PENALTY_DEFAULT,
            sentence_collocation_rear_penalty: SENTENCE_COLLOCATION_REAR_PENALTY_DEFAULT,
        }
    }
}

/// octagram 搭配调参系数的出厂值：与 Windows `installer/default_config/config.default.toml`
/// 的 `[association]` 键和 `engine` 的 `GramConfig::default()` 逐项一致（万象现行
/// 6/2/-14/-6/-100/-18，weight 1.0）。
const SENTENCE_COLLOCATION_WEIGHT_DEFAULT: f64 = 1.0;

const SENTENCE_COLLOCATION_MAX_LENGTH_DEFAULT: i32 = 6;

const SENTENCE_COLLOCATION_MIN_LENGTH_DEFAULT: i32 = 2;

const SENTENCE_COLLOCATION_PENALTY_DEFAULT: f64 = -14.0;

const SENTENCE_COLLOCATION_NON_PENALTY_DEFAULT: f64 = -6.0;

const SENTENCE_COLLOCATION_WEAK_PENALTY_DEFAULT: f64 = -100.0;

const SENTENCE_COLLOCATION_REAR_PENALTY_DEFAULT: f64 = -18.0;

/// 搭配调参系数的容错读取，与 Windows `value_or(出厂值)` 同口径：键缺失走
/// `#[serde(default)]`（即 `Default` 里的出厂值），类型不符、超出目标范围或
/// 非有限值回出厂值，文档其余字段照常生效——单个手误不该让整份偏好不可读。
/// JSON 里 `1e400` 能解析出 `inf`，不挡会把非有限分带进词格打分。
fn tuned_collocation_f64<'de, D>(deserializer: D, default: f64) -> Result<f64, D::Error>
where
    D: serde::Deserializer<'de>,
{
    Ok(serde_json::Value::deserialize(deserializer)?
        .as_f64()
        .filter(|value| value.is_finite())
        .unwrap_or(default))
}

fn tuned_collocation_i32<'de, D>(deserializer: D, default: i32) -> Result<i32, D::Error>
where
    D: serde::Deserializer<'de>,
{
    Ok(serde_json::Value::deserialize(deserializer)?
        .as_i64()
        .and_then(|value| i32::try_from(value).ok())
        .unwrap_or(default))
}

fn deserialize_sentence_collocation_weight<'de, D>(d: D) -> Result<f64, D::Error>
where
    D: serde::Deserializer<'de>,
{
    tuned_collocation_f64(d, SENTENCE_COLLOCATION_WEIGHT_DEFAULT)
}

fn deserialize_sentence_collocation_max_length<'de, D>(d: D) -> Result<i32, D::Error>
where
    D: serde::Deserializer<'de>,
{
    tuned_collocation_i32(d, SENTENCE_COLLOCATION_MAX_LENGTH_DEFAULT)
}

fn deserialize_sentence_collocation_min_length<'de, D>(d: D) -> Result<i32, D::Error>
where
    D: serde::Deserializer<'de>,
{
    tuned_collocation_i32(d, SENTENCE_COLLOCATION_MIN_LENGTH_DEFAULT)
}

fn deserialize_sentence_collocation_penalty<'de, D>(d: D) -> Result<f64, D::Error>
where
    D: serde::Deserializer<'de>,
{
    tuned_collocation_f64(d, SENTENCE_COLLOCATION_PENALTY_DEFAULT)
}

fn deserialize_sentence_collocation_non_penalty<'de, D>(d: D) -> Result<f64, D::Error>
where
    D: serde::Deserializer<'de>,
{
    tuned_collocation_f64(d, SENTENCE_COLLOCATION_NON_PENALTY_DEFAULT)
}

fn deserialize_sentence_collocation_weak_penalty<'de, D>(d: D) -> Result<f64, D::Error>
where
    D: serde::Deserializer<'de>,
{
    tuned_collocation_f64(d, SENTENCE_COLLOCATION_WEAK_PENALTY_DEFAULT)
}

fn deserialize_sentence_collocation_rear_penalty<'de, D>(d: D) -> Result<f64, D::Error>
where
    D: serde::Deserializer<'de>,
{
    tuned_collocation_f64(d, SENTENCE_COLLOCATION_REAR_PENALTY_DEFAULT)
}

fn is_default_sentence_collocation_weight(value: &f64) -> bool {
    *value == SENTENCE_COLLOCATION_WEIGHT_DEFAULT
}

fn is_default_sentence_collocation_max_length(value: &i32) -> bool {
    *value == SENTENCE_COLLOCATION_MAX_LENGTH_DEFAULT
}

fn is_default_sentence_collocation_min_length(value: &i32) -> bool {
    *value == SENTENCE_COLLOCATION_MIN_LENGTH_DEFAULT
}

fn is_default_sentence_collocation_penalty(value: &f64) -> bool {
    *value == SENTENCE_COLLOCATION_PENALTY_DEFAULT
}

fn is_default_sentence_collocation_non_penalty(value: &f64) -> bool {
    *value == SENTENCE_COLLOCATION_NON_PENALTY_DEFAULT
}

fn is_default_sentence_collocation_weak_penalty(value: &f64) -> bool {
    *value == SENTENCE_COLLOCATION_WEAK_PENALTY_DEFAULT
}

fn is_default_sentence_collocation_rear_penalty(value: &f64) -> bool {
    *value == SENTENCE_COLLOCATION_REAR_PENALTY_DEFAULT
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct AiAssistantPreferences {
    #[serde(default = "source_ai_default")]
    pub enabled: bool,
    /// A missing key falls back to the same provider as a missing section, so
    /// a hand-edited `{"enabled": true}` still loads.
    #[serde(default = "default_ai_provider")]
    pub provider: String,
    #[serde(default)]
    pub model: String,
    #[serde(default)]
    pub token: String,
    #[serde(default)]
    pub tokens: BTreeMap<String, String>,
    #[serde(default)]
    pub endpoint: String,
    /// 每个提供方记住的接口地址与模型，键为提供方 id；槽位只存自定义值，空槽或缺键表示用目录默认值。设置页切提供方时按槽位回填 endpoint/model，自定义过的值不会随切换丢失（Windows `endpoint_*`/`model_*` 槽的对应物）。
    #[serde(default)]
    pub endpoints: BTreeMap<String, String>,
    #[serde(default)]
    pub models: BTreeMap<String, String>,
    /// DeepSeek 的思考强度：disabled | low | high | max，仅接口地址属于 DeepSeek 时生效；请求体按档写 `thinking.type` 与 `reasoning_effort`（client-providers 的 `chat_completion_body`）。
    #[serde(default = "default_thinking_level")]
    pub thinking: String,
    #[serde(default = "default_ai_candidate_limit")]
    pub candidate_limit: u8,
    #[serde(default)]
    pub prompt_id: String,
    #[serde(default)]
    pub prompt_custom_1: String,
    #[serde(default)]
    pub prompt_custom_2: String,
    #[serde(default)]
    pub prompt_custom_3: String,
}

fn default_ai_candidate_limit() -> u8 {
    3
}

/// `ai_assistant.thinking` 与 `voice_input.polish_thinking` 共同的出厂档位。
#[doc(hidden)]
pub fn default_thinking_level() -> String {
    "disabled".into()
}

/// Kept equal to `AiAssistantPreferences::default().provider`.
#[doc(hidden)]
pub fn default_ai_provider() -> String {
    "deepseek".into()
}

impl Default for AiAssistantPreferences {
    fn default() -> Self {
        let (endpoint, model) = if source_ai_default() {
            (SOURCE_DEEPSEEK_ENDPOINT, SOURCE_DEEPSEEK_MODEL)
        } else {
            ("", "")
        };
        Self {
            enabled: source_ai_default(),
            provider: "deepseek".into(),
            model: model.into(),
            token: String::new(),
            tokens: BTreeMap::new(),
            endpoint: endpoint.into(),
            endpoints: BTreeMap::new(),
            models: BTreeMap::new(),
            thinking: "disabled".into(),
            candidate_limit: 3,
            prompt_id: "custom_1".into(),
            prompt_custom_1: String::new(),
            prompt_custom_2: String::new(),
            prompt_custom_3: String::new(),
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum CandidateLayout {
    Horizontal,
    #[default]
    Vertical,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct LocalModePreferences {
    pub unicode: bool,
    /// Shift+T 日期时间快捷输入模式（Windows `utility.date_time_mode`，出厂开）。行内日期时间混入普通候选由 `date_time_inline` 单独开关。
    pub date_time: bool,
    /// 日期时间混进普通候选（对应 Windows `utility.date_time_candidates`）：全拼输入 `riqi`、`sj`、`xq`、`nongli` 时把当前日期、时间、星期或农历接在对应的词后面。与 `date_time`（T 模式）是两个独立开关；缺这个键的旧文档读作开——此前行内混入由 `date_time` 一并控制且默认开，保持同样的有效行为，开着时不写进文档。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub date_time_inline: bool,
    /// 日期时间混进普通候选时，第三位放一个「📅日期」入口，选中后候选窗换成这一组的全部格式（Windows `utility.date_time_menu`，出厂开）。依附 `date_time_inline`；缺这个键的旧文档读作开。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub date_time_menu: bool,
    pub quick_phrase: bool,
    pub emoji: bool,
    pub kaomoji: bool,
    pub super_jianpin: bool,
    /// 双拼组字末尾按 `/` 把整段原文改成超级简拼（#10860）。依附 `super_jianpin`，不受 `shift_letter_entry` 管；`/` 已经是万象式辅助码结束键、辅助码前导键或顿号键时不生效（`crate::jianpin_slash::super_jianpin_slash_conflict`）。出厂开，缺这个键的旧文档读作开，开着时不写进文档：https://github.com/metasequoiaime/msime/issues/10860#issuecomment-6650508273 授权按最佳体验定。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub super_jianpin_slash: bool,
    pub temporary_english: bool,
    pub temporary_japanese: bool,
    /// `V` on an empty composition: calculator, Chinese numerals and dates. Off by default, because Shift+V otherwise types a capital V.
    #[serde(default)]
    pub expression: bool,
    /// `/` on an empty composition: built-in and installed commands. Off by default, because `/` otherwise types a mark.
    #[serde(default)]
    pub command: bool,
    /// `@` on an empty composition: the local mention list. Off by default, because `@` otherwise types itself.
    #[serde(default)]
    pub mention: bool,
    /// The `@` mode also offers China's provinces, cities and counties from the Engine's built-in table, after the user's own names. Off by default, and only meaningful while `mention` is on.
    #[serde(default)]
    pub mention_places: bool,
    /// 拆字反查（`C`）：没有组字时 Shift+C，再输入字的各个部件的拼音找字。`None` 表示用户没动过开关，由宿主形态决定：触屏宿主（iOS、Android、HarmonyOS）读作开，屏幕键盘从菜单进入；桌面宿主读作关，因为打开后句首和中英混打的大写 C（C盘、C语言）会进入模式。Android 和 HarmonyOS 接实体键盘（含鸿蒙电脑）时 Shift+C 同样会进入模式，桌面的这个问题在那里仍然存在，而且这两个宿主不提供「Shift+字母」总开关，用户只能整项关掉拆字。只有用户动过开关时文档里才有这个键，缺键的文档读作 `None`，旧版本也只在这种情况下因 `deny_unknown_fields` 读不懂文档。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub chaizi: Option<bool>,
    /// 符号模式（`S`）：没有组字时 Shift+S，再输入分组码（`xl` 希腊字母、`sx` 数学、`szq` 带圈数字、`jt` 箭头）或符号名（`alpha`、`infinity`）。默认开，与 Windows 正式版的出厂配置一致；缺这个键的旧文档读作开。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub symbol: bool,
    /// 「Shift+字母进入快捷模式」总开关：关掉后没有组字时 Shift+U/T/K/E/M/J/Y/R/V/C/S 不进入快捷模式，照常打出大写字母，上面各模式自己的开关保留原值。默认开，和以前的行为一样；缺这个键的旧文档读作开。
    #[serde(default = "enabled_by_default")]
    pub shift_letter_entry: bool,
}

impl Default for LocalModePreferences {
    fn default() -> Self {
        Self {
            unicode: true,
            date_time: true,
            date_time_inline: true,
            date_time_menu: true,
            quick_phrase: true,
            emoji: true,
            kaomoji: true,
            super_jianpin: true,
            super_jianpin_slash: true,
            temporary_english: true,
            temporary_japanese: true,
            expression: false,
            command: false,
            mention: false,
            mention_places: false,
            chaizi: None,
            symbol: true,
            shift_letter_entry: true,
        }
    }
}

/// 中英混输默认的补全与英文领先门槛；26 键中更短的完整词仍可选。调低会让常见简拼被英文词抢走首选（见 `.agents/notes/implemented/feature/2026-10-12-mixed-english-leads-unsegmentable-input.md`）；不读偏好的宿主固定用它（`HostPlatform::reads_mixed_input_minimum_prefix`）。
pub const DEFAULT_MIXED_INPUT_MINIMUM_PREFIX: u8 = 5;

/// 连续多语言解码支持的语言；不依赖 Engine 或宿主的输入方案枚举。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum MultilingualLanguage {
    Chinese,
    English,
    Japanese,
}

/// 连续多语言输入的共享偏好。默认关闭，避免未完成接线的宿主改变行为。
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct MultilingualInputPreferences {
    pub enabled: bool,
    pub languages: Vec<MultilingualLanguage>,
}

impl Default for MultilingualInputPreferences {
    fn default() -> Self {
        Self {
            enabled: false,
            languages: vec![
                MultilingualLanguage::Chinese,
                MultilingualLanguage::English,
                MultilingualLanguage::Japanese,
            ],
        }
    }
}

impl MultilingualInputPreferences {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        self == &Self::default()
    }

    /// 只返回已打开且至少包含两种不同语言的集合，并按用户配置顺序去重。
    pub fn active_languages(&self) -> Vec<MultilingualLanguage> {
        if !self.enabled {
            return Vec::new();
        }
        let mut active = Vec::with_capacity(3);
        for language in &self.languages {
            if !active.contains(language) {
                active.push(*language);
            }
        }
        if active.len() >= 2 {
            active
        } else {
            Vec::new()
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct MixedInputPreferences {
    /// 候选混输总开关（Windows `utility.mixed_candidates`）：关掉后英文、emoji、颜文字、符号、日文、快捷短语和行内日期时间都不再混进普通候选，各分开关的原值保留。后加的成员，开着时不写进文档，旧版本和没有这个键的文档都按开处理。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub enabled: bool,
    pub english: bool,
    pub minimum_prefix: u8,
    /// 中文状态下首页最多展示几个英文候选（Windows `general.cn_en_mixed_input_first_page_count`，1–3）：第一行英文进优先位置之后，其余英文紧跟它继续占首页的空位，放不下的照旧接在列表末尾。后加的成员，为 1 时不写进文档，旧版本和没有这个键的文档都按 1 处理。
    #[serde(
        default = "default_first_page_count",
        skip_serializing_if = "is_default_first_page_count"
    )]
    pub first_page_count: u8,
    pub emoji: bool,
    pub kaomoji: bool,
    /// 实验选项：全拼、双拼里给整段罗马字补一个日文转换候选（ohayou → おはよう）。后加的成员，缺省为关；关着时不写进文档，旧版本和只写前四项的宿主都还能读。
    #[serde(default, skip_serializing_if = "is_false")]
    pub japanese: bool,
    /// 打拼音出符号：全拼、双拼整段打出符号的名称时（`zhengfu`、`pingfangmi`），在候选里接着那个词给出符号（± ㎡）。后加的成员，所有宿主默认开；缺这个键的旧文档读作开，只有用户关掉时才写进文档（`"symbols": false`），开着时文档逐字节不变，旧版本和只写前四项的宿主都还能读。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub symbols: bool,
    /// 快捷短语混进普通候选（Windows `utility.quick_phrase_candidates`，出厂关）：普通组字的编码精确等于某条快捷短语的编码时，短语混进普通候选：没有学习记录时落在首页最后几格（普通候选不满一页时接在它们之后），学过之后按 `quick_phrase_frequency` 学下来的位置。只对声明 `HostCapabilities::quick_phrase_candidates` 的宿主（macOS、Linux）生效，它们此前无条件混入，所以缺这个键的旧文档读作开；新装默认关，与 Windows 出厂一致，开着时不写进文档。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub quick_phrase: bool,
    /// 快捷短语参与调频（Windows `utility.quick_phrase_frequency`，出厂开）：常越过整组快捷短语选别的候选时整组后退，最多退到首页末位；选中组内短语时整组前移。默认开，与 Windows 出厂一致；只在混输打开时起作用，缺这个键的旧文档读作开。
    #[serde(default = "enabled_by_default", skip_serializing_if = "is_true")]
    pub quick_phrase_frequency: bool,
}

impl Default for MixedInputPreferences {
    fn default() -> Self {
        Self {
            enabled: true,
            english: true,
            minimum_prefix: DEFAULT_MIXED_INPUT_MINIMUM_PREFIX,
            first_page_count: DEFAULT_MIXED_INPUT_FIRST_PAGE_COUNT,
            emoji: source_mixed_emoji_default(),
            kaomoji: false,
            japanese: false,
            symbols: true,
            quick_phrase: false,
            quick_phrase_frequency: true,
        }
    }
}

/// 中文状态下首页默认展示的英文候选数（Windows `cn_en_mixed_input_first_page_count` 的出厂值）。
pub const DEFAULT_MIXED_INPUT_FIRST_PAGE_COUNT: u8 = 1;

fn default_first_page_count() -> u8 {
    DEFAULT_MIXED_INPUT_FIRST_PAGE_COUNT
}

fn is_default_first_page_count(value: &u8) -> bool {
    *value == DEFAULT_MIXED_INPUT_FIRST_PAGE_COUNT
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum FrequencyMode {
    Disabled,
    Pin,
    Halve,
    Linear,
    #[default]
    Promote,
}

impl FrequencyMode {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Disabled => "disabled",
            Self::Pin => "pin",
            Self::Halve => "halve",
            Self::Linear => "linear",
            Self::Promote => "promote",
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct FrequencyPreferences {
    pub mode: FrequencyMode,
    pub trigger_count: u8,
    pub linear_step: u8,
}

impl Default for FrequencyPreferences {
    fn default() -> Self {
        Self {
            mode: FrequencyMode::Promote,
            trigger_count: 1,
            linear_step: 1,
        }
    }
}

/// 选第二、第三个候选的那一对键。目前只有分号和单引号一种；留成枚举，是为了以后加左右 Shift 之类的键位时不必改文档格式。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum SecondThirdCandidateKeys {
    /// `;` 选第二个候选，`'` 选第三个候选。
    #[default]
    SemicolonQuote,
}

/// 缺哪个字段就取默认值，宿主的设置页只写 `enabled` 也能读。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(default)]
pub struct SecondThirdCandidatePreferences {
    pub enabled: bool,
    pub keys: SecondThirdCandidateKeys,
}

impl SecondThirdCandidatePreferences {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }

    /// 这个键选当前页从零计数的第几个候选；关闭或不在键位表里时为 `None`。
    /// 与 Windows `second_third_candidate_slot` 同一张表，键位枚举目前只有 `;`/`'` 一组。
    pub fn slot(&self, value: u8) -> Option<usize> {
        if !self.enabled {
            return None;
        }
        match self.keys {
            SecondThirdCandidateKeys::SemicolonQuote => match value {
                b';' => Some(1),
                b'\'' => Some(2),
                _ => None,
            },
        }
    }
}

/// 五笔二三候选只占用两个不同的 ASCII 标点，不改变字母组码和数字选词。
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct WubiCandidateSelectionPreferences {
    pub enabled: bool,
    pub second_key: String,
    pub third_key: String,
}

impl Default for WubiCandidateSelectionPreferences {
    fn default() -> Self {
        Self {
            enabled: false,
            second_key: ";".into(),
            third_key: "'".into(),
        }
    }
}

impl WubiCandidateSelectionPreferences {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }

    pub fn validate(&self) -> bool {
        let valid = |key: &str| key.len() == 1 && key.as_bytes()[0].is_ascii_punctuation();
        valid(&self.second_key) && valid(&self.third_key) && self.second_key != self.third_key
    }

    /// 当前页中从零计数的位置；无效文档不抢占任何字符。
    pub fn slot(&self, value: u8) -> Option<usize> {
        if !self.enabled || !self.validate() {
            return None;
        }
        if self.second_key.as_bytes() == [value] {
            Some(1)
        } else if self.third_key.as_bytes() == [value] {
            Some(2)
        } else {
            None
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct NavigationPreferences {
    pub minus_equal: bool,
    pub comma_period: bool,
    pub brackets: bool,
    pub tab: bool,
    pub page_up_down: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub mouse_wheel: bool,
    #[serde(alias = "candidate_arrow_navigation")]
    pub arrows: bool,
    /// 不带修饰键的左右方向键在横排候选窗里移动候选高亮（左是上一个、右是下一个）。高亮在首选时 ← 照旧编辑输入串，→ 在光标没到输入串末尾时照旧往末尾移，到了末尾才选下一个；高亮不在首选时左右键只移动候选。桌面候选窗竖排（`candidate_layout`）时左右键与候选方向垂直，只编辑输入串；触屏的候选栏总是横排。与 `arrows` 各自独立，默认开启（Windows `general.candidate_horizontal_arrow_navigation` 出厂为关，默认值差异已记录在案，是否对齐留待产品决策）。
    ///
    /// 判断放在 `input-runtime` 里而不是每个宿主各写一遍：宿主只把左右键当普通光标命令发下去，端点判断和高亮移动跟着 ↑/↓ 的那段代码一起走。
    #[serde(default = "enabled_by_default")]
    pub left_right: bool,
}

impl Default for NavigationPreferences {
    fn default() -> Self {
        Self {
            minus_equal: true,
            comma_period: true,
            brackets: false,
            tab: true,
            page_up_down: true,
            mouse_wheel: false,
            arrows: true,
            left_right: true,
        }
    }
}

#[doc(hidden)]
pub fn enabled_by_default() -> bool {
    true
}

/// The source's factory template turns the AI assistant on and points it at DeepSeek (`deepseek-v4-flash`); `platforms/windows/installer/config.default.toml` ships the same, but the running host reads this document, so the effective first-run value on Windows was off with no endpoint or model. macOS follows the desktop product it ports. Being on without a token sends nothing: `chat_completion_http_request` refuses to build a request until a usable key is set.
///
/// The other hosts keep the assistant off with an empty endpoint and model. A stored value is untouched either way; this answers only for a document that does not have the key yet.
fn source_ai_default() -> bool {
    cfg!(any(windows, target_os = "macos"))
}

#[doc(hidden)]
pub const SOURCE_DEEPSEEK_ENDPOINT: &str = "https://api.deepseek.com/chat/completions";

#[doc(hidden)]
pub const SOURCE_DEEPSEEK_MODEL: &str = "deepseek-v4-flash";

/// The source's `config.default.toml` ships `emoji_mixed_input = true`; Windows follows it, macOS follows the desktop product it ports, the other hosts keep `false`, and a stored value is untouched either way.
fn source_mixed_emoji_default() -> bool {
    cfg!(any(windows, target_os = "macos"))
}

/// Stable fuzzy-pinyin rule identifiers and bit assignments shared with the Engine and Apple host.
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Serialize, Deserialize)]
pub enum FuzzyPinyinRule {
    #[serde(rename = "z-zh")]
    ZZh,
    #[serde(rename = "c-ch")]
    CCh,
    #[serde(rename = "s-sh")]
    SSh,
    #[serde(rename = "n-l")]
    NL,
    #[serde(rename = "f-h")]
    FH,
    #[serde(rename = "r-l")]
    RL,
    #[serde(rename = "an-ang")]
    AnAng,
    #[serde(rename = "en-eng")]
    EnEng,
    #[serde(rename = "in-ing")]
    InIng,
    #[serde(rename = "ian-iang")]
    IanIang,
    #[serde(rename = "uan-uang")]
    UanUang,
}

impl FuzzyPinyinRule {
    fn mask(self) -> u32 {
        match self {
            Self::ZZh => 1 << 0,
            Self::CCh => 1 << 1,
            Self::SSh => 1 << 2,
            Self::NL => 1 << 3,
            Self::FH => 1 << 4,
            Self::RL => 1 << 5,
            Self::AnAng => 1 << 6,
            Self::EnEng => 1 << 7,
            Self::InIng => 1 << 8,
            Self::IanIang => 1 << 9,
            Self::UanUang => 1 << 10,
        }
    }
}

#[doc(hidden)]
pub fn is_false(value: &bool) -> bool {
    !*value
}

#[doc(hidden)]
pub fn is_default_traditional_variant(value: &TraditionalVariant) -> bool {
    *value == TraditionalVariant::default()
}

#[doc(hidden)]
pub fn is_true(value: &bool) -> bool {
    *value
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub struct FuzzyPinyinPreferences {
    #[serde(default)]
    pub enabled: bool,
    /// 读入时丢掉更新的版本加的规则，而不是让整份偏好读不了；丢掉的规则在读盘时记下、保存时接回（见 [`newer_list_values`]）。
    #[serde(default, deserialize_with = "deserialize_known_elements")]
    pub rules: BTreeSet<FuzzyPinyinRule>,
    /// Internal marker used to distinguish first enable from an intentionally
    /// empty rule selection. It is persisted but never rendered by the UI.
    #[serde(default, skip_serializing_if = "is_false")]
    pub seeded: bool,
}

impl FuzzyPinyinPreferences {
    /// Disabled fuzzy pinyin preserves the selected rules while presenting exact matching to Engine.
    pub fn active_rules(&self) -> u32 {
        if !self.enabled {
            return 0;
        }
        self.rules.iter().fold(0, |mask, rule| mask | rule.mask())
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct QuanpinPreferences {
    #[serde(default = "enabled_by_default")]
    pub autocorrect_transposition: bool,
    #[serde(default = "enabled_by_default")]
    pub autocorrect_neighbor: bool,
}

impl Default for QuanpinPreferences {
    fn default() -> Self {
        Self {
            autocorrect_transposition: true,
            autocorrect_neighbor: true,
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum ShuangpinProfile {
    #[default]
    Xiaohe,
    Ziranma,
    Shoudao,
    Microsoft,
    SmartAbc,
    /// 用户自己的键位表，见 `Preferences::shuangpin_custom_profile`。
    Custom,
}

/// 九键双拼方案（#6572）。Engine 的编码是声明顺序（`NineKeyShuangpinKind`）；内置的三个方案和它们的来源见 `.agents/notes/implemented/feature/2026-10-10-nine-key-shuangpin.md`。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum NineKeyShuangpinProfile {
    /// 米旮旯 2。
    Migala2,
    /// 米旮旯 3。
    #[default]
    Migala3,
    /// 辜氏 2 低重码。
    Gushi2Low,
    /// 用户自己的表，见 `Preferences::nine_key_shuangpin_custom_profile`。
    Custom,
}

impl NineKeyShuangpinProfile {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }
}

/// 自定义双拼方案的键位表，与 Engine 的 `ShuangpinCustomTable` 一一对应：`initials` 只放 `zh` `ch` `sh`，`finals` 放 33 个韵母，`zero_initials` 放 12 个零声母音节的两键编码；键是小写字母或 `;`，`ü` 写作 `v`。导入导出用的也是这个 JSON 形状。
///
/// 九键双拼的自定义表（`Preferences::nine_key_shuangpin_custom_profile`）用同一个形状，对应 Engine 的 `NineKeyShuangpinTable`：`initials` 放全部 23 个声母，键是数字。
#[derive(Debug, Clone, PartialEq, Eq, Default, Serialize, Deserialize)]
pub struct ShuangpinCustomProfile {
    #[serde(default)]
    pub initials: BTreeMap<String, String>,
    #[serde(default)]
    pub finals: BTreeMap<String, String>,
    #[serde(default)]
    pub zero_initials: BTreeMap<String, String>,
}

impl ShuangpinCustomProfile {
    /// 一张合法的表最多有 3 + 33 + 12 个单位；留出余量，只挡住明显不是键位表的东西。
    const MAX_UNITS_PER_PART: usize = 64;
    const MAX_UNIT_BYTES: usize = 8;
    const MAX_KEY_BYTES: usize = 4;

    pub fn is_empty(&self) -> bool {
        self.initials.is_empty() && self.finals.is_empty() && self.zero_initials.is_empty()
    }

    /// 只看大小和字符，不看键位合不合法。
    #[doc(hidden)]
    pub fn validate(&self) -> bool {
        [&self.initials, &self.finals, &self.zero_initials]
            .into_iter()
            .all(|part| {
                part.len() <= Self::MAX_UNITS_PER_PART
                    && part.iter().all(|(unit, key)| {
                        unit.len() <= Self::MAX_UNIT_BYTES
                            && key.len() <= Self::MAX_KEY_BYTES
                            && unit.bytes().all(|byte| byte.is_ascii_lowercase())
                            && key.bytes().all(|byte| byte.is_ascii_graphic())
                    })
            })
    }
}

/// 五笔码表版本。Engine 的编码是声明顺序（`wubi_profile`）。
///
/// 读盘时不认识的值（更新的版本加的码表版本）按 86 读（`settle_newer_values_on_read`），不让整份偏好读不了；设置提交仍由反序列化严格校验。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum WubiProfile {
    #[default]
    #[serde(rename = "wubi86")]
    Wubi86,
    #[serde(rename = "wubi98")]
    Wubi98,
    /// 新世纪五笔，码表 `wubixsj`。追加在末尾：序号就是 Engine 的编码 2。
    #[serde(rename = "wubixsj")]
    WubiXsj,
}

impl WubiProfile {
    /// 文档和账号设置里的写法（`wubi86`、`wubi98`、`wubixsj`）读成版本，不认识的值为 `None`。
    pub fn parse(value: &str) -> Option<Self> {
        match value {
            "wubi86" => Some(Self::Wubi86),
            "wubi98" => Some(Self::Wubi98),
            "wubixsj" => Some(Self::WubiXsj),
            _ => None,
        }
    }
}

/// 双拼辅助码的触发方式（Windows v0.11.1 `installer/default_config/config.default.toml` 的 `[helpcode]` 组）：末尾直接、末尾间接的三枚触发键、句中间接及它的三枚触发键、万象式直接及它的两枚四码结束标记。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct ShuangpinHelpcodeModes {
    /// 只在 Tab 后输入辅助码；保留其它触发方式的设置，关闭后恢复。
    pub manual_tab: bool,
    /// 末尾直接（`shuangpin_helpcode_direct`）：完整音节基座后直接接辅码，`ulpbx` 是单码、`ulpbxY` 是双码；关闭后末尾裸字母不再当辅助码，只有触发键开启的段才认。
    pub direct: bool,
    /// 末尾间接触发键：反引号段（`shuangpin_helpcode_trigger_backtick`）。
    pub trigger_backtick: bool,
    /// 末尾间接触发键：分号段（`shuangpin_helpcode_trigger_semicolon`）。
    pub trigger_semicolon: bool,
    /// 末尾间接触发键：段首大写（`shuangpin_helpcode_trigger_uppercase`）。
    pub trigger_uppercase: bool,
    /// 句中（间接）辅助码总开关（`shuangpin_mid_sentence_helpcode`）：完整音节后敲触发键，后面的字母筛这个音节上的字。
    pub mid_sentence: bool,
    /// 句中触发键：反引号（`shuangpin_mid_sentence_helpcode_backtick`）。
    pub mid_sentence_backtick: bool,
    /// 句中触发键：分号（`shuangpin_mid_sentence_helpcode_semicolon`）。
    pub mid_sentence_semicolon: bool,
    /// 句中触发键：完整音节后的大写字母（`shuangpin_mid_sentence_helpcode_uppercase`）。
    pub mid_sentence_uppercase: bool,
    /// 句中（直接）「万象式」总开关（`shuangpin_direct_helpcode`）：逐音节解析，四码单独敲时直接定字。
    pub direct_helpcode: bool,
    /// 万象式四码句中用 `/` 结束（`shuangpin_direct_helpcode_slash`）。
    pub direct_helpcode_slash: bool,
    /// 万象式四码句中用第二位辅码大写结束（`shuangpin_direct_helpcode_uppercase`）。
    pub direct_helpcode_uppercase: bool,
}

/// 默认值与 Windows v0.11.1 的出厂配置一致：末尾直接开、末尾间接的分号开，句中间接与万象式直接关。
impl Default for ShuangpinHelpcodeModes {
    fn default() -> Self {
        Self {
            manual_tab: false,
            direct: true,
            trigger_backtick: false,
            trigger_semicolon: true,
            trigger_uppercase: false,
            mid_sentence: false,
            mid_sentence_backtick: true,
            mid_sentence_semicolon: false,
            mid_sentence_uppercase: false,
            direct_helpcode: false,
            direct_helpcode_slash: true,
            direct_helpcode_uppercase: false,
        }
    }
}

impl ShuangpinHelpcodeModes {
    #[doc(hidden)]
    pub fn is_default(&self) -> bool {
        *self == Self::default()
    }

    /// 写入端归一：句中间接开着时，同一枚触发键只能归句中、不再算末尾间接；`mid_sentence` 与 `direct_helpcode` 不能同时为真，都真时按万象式直接（句中让位）。
    pub fn normalized(mut self) -> Self {
        if self.direct_helpcode {
            self.mid_sentence = false;
        }
        if self.mid_sentence {
            self.trigger_backtick &= !self.mid_sentence_backtick;
            self.trigger_semicolon &= !self.mid_sentence_semicolon;
            self.trigger_uppercase &= !self.mid_sentence_uppercase;
        }
        self
    }
}

/// 枚举列表里的一个元素：本版本认识的取值，或者别的字符串（更新的版本加的取值）。不是字符串的元素仍然报错。
#[derive(Deserialize)]
#[serde(untagged)]
enum KnownOrNewer<T> {
    Known(T),
    Newer(#[allow(dead_code)] String),
}

/// 枚举集合的宽松读法：只留本版本认识的取值，更新的版本加的名字丢掉，见 [`newer_list_values`]。
fn deserialize_known_elements<'de, D, T>(d: D) -> Result<BTreeSet<T>, D::Error>
where
    D: serde::Deserializer<'de>,
    T: Deserialize<'de> + Ord,
{
    Ok(Vec::<KnownOrNewer<T>>::deserialize(d)?
        .into_iter()
        .filter_map(|element| match element {
            KnownOrNewer::Known(value) => Some(value),
            KnownOrNewer::Newer(_) => None,
        })
        .collect())
}

/// 每页候选数的上限。数字键 1–9 选前九个，第十个由 0 键选（宿主各自按键位映射）。
pub const MAX_CANDIDATE_PAGE_SIZE: u8 = 10;

/// 触屏键盘的方案默认值要问版本的两件事：它的触屏键盘提供不提供某个方案入口，以及它提供几个输入方案。client-core 的 `Edition` 和这里的 [`crate::prefs::edition::EditionTyping`] 都实现它，[`TouchKeyboardSchemePreferences::for_edition`] 对两者给出同一份默认值。
pub trait TouchSchemeOffers {
    /// 这个版本的触屏键盘是否提供 `scheme` 这个入口（client-core `Edition::offers_touch_scheme` 的规则）。
    fn offers_touch_scheme(&self, scheme: TouchKeyboardScheme) -> bool;
    /// 这个版本提供的输入方案个数（`input_schemes` 的长度）。
    fn input_scheme_count(&self) -> usize;
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(from = "StoredTouchKeyboardSchemePreferences")]
pub struct TouchKeyboardSchemePreferences {
    pub enabled: BTreeSet<TouchKeyboardScheme>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub selected: Option<TouchKeyboardScheme>,
}

/// 文档里可能出现的方案取值：现行方案，已经退役的 `thoughtful_reply`，以及本版本不认识的名字。
///
/// 高情商回复曾是一个触屏方案，现在改为键盘工具栏上的工具，旧文档里留下的这个取值在读入时迁移掉。不认识的名字是更新的版本加的方案（这个枚举几天里就加过十八键、粤语双拼几个值），降级、从每日构建退回正式版、macOS 输入法比设置应用新时都会读到：读入时同样丢掉，而不是让整份偏好读不了、连带输入运行时起不来。丢掉的名字在读盘时记下、保存时接回列表末尾（[`newer_list_values`]），更新的版本读回去时用户启用的方案还在；退役的取值不接回。
#[doc(hidden)]
#[derive(Deserialize)]
pub enum StoredTouchKeyboardScheme {
    #[serde(rename = "thoughtful_reply")]
    RetiredThoughtfulReply,
    #[serde(untagged)]
    Current(TouchKeyboardScheme),
    #[serde(untagged)]
    Newer(#[allow(dead_code)] String),
}

impl StoredTouchKeyboardScheme {
    fn current(self) -> Option<TouchKeyboardScheme> {
        match self {
            Self::RetiredThoughtfulReply | Self::Newer(_) => None,
            Self::Current(scheme) => Some(scheme),
        }
    }

    /// 文档里的这个取值是更新的版本写下的方案名：读盘时要记下、保存时接回。
    pub fn is_newer(value: &serde_json::Value) -> bool {
        matches!(Self::deserialize(value), Ok(Self::Newer(_)))
    }
}

#[derive(Deserialize)]
struct StoredTouchKeyboardSchemePreferences {
    #[serde(default)]
    enabled: Option<Vec<StoredTouchKeyboardScheme>>,
    #[serde(default)]
    selected: Option<StoredTouchKeyboardScheme>,
}

impl From<StoredTouchKeyboardSchemePreferences> for TouchKeyboardSchemePreferences {
    fn from(stored: StoredTouchKeyboardSchemePreferences) -> Self {
        let enabled = match stored.enabled {
            // 没存列表的文档只可能出自默认值改成只有中文之前的版本，用户当时看到的是那时的默认列表。
            None => TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED
                .into_iter()
                .collect(),
            Some(stored_enabled) => {
                let stored_count = stored_enabled.len();
                let mut enabled: BTreeSet<_> = stored_enabled
                    .into_iter()
                    .filter_map(StoredTouchKeyboardScheme::current)
                    .collect();
                // 列表里只剩退役方案或本版本不认识的方案时，按各平台对空列表的约定回到全拼 26 键；原本就存成空列表的文档不在这里补，仍由 `validate` 拒绝。
                if enabled.is_empty() && stored_count > 0 {
                    enabled.insert(TouchKeyboardScheme::Quanpin);
                }
                enabled
            }
        };
        let mut preferences = Self {
            enabled,
            selected: None,
        };
        preferences.selected = match stored.selected {
            None => None,
            Some(StoredTouchKeyboardScheme::Current(scheme)) => Some(scheme),
            Some(StoredTouchKeyboardScheme::RetiredThoughtfulReply) => {
                Some(preferences.first_enabled())
            }
            // 更新的版本选中的方案本版本画不出来，当作没选；原值在读盘时记下，本版本没选别的方案就在保存时放回（见 [`newer_list_values`]）。
            Some(StoredTouchKeyboardScheme::Newer(_)) => None,
        };
        preferences
    }
}

impl Default for TouchKeyboardSchemePreferences {
    fn default() -> Self {
        Self {
            enabled: TouchKeyboardScheme::DEFAULT_ENABLED.into_iter().collect(),
            selected: None,
        }
    }
}

impl TouchKeyboardSchemePreferences {
    /// 文档里整个没有 `touch_keyboard_schemes` 时读到的值：与只缺 `enabled` 一样按 [`TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED`]。
    #[doc(hidden)]
    pub fn without_stored_list() -> Self {
        Self {
            enabled: TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED
                .into_iter()
                .collect(),
            selected: None,
        }
    }

    /// `edition` 的触屏键盘还没被用户改过时启用的方案：[`TouchKeyboardScheme::DEFAULT_ENABLED`] 里本版本提供的那些（见 `Edition::offers_touch_scheme`）。full 得到的就是 `Default`。
    ///
    /// 手写只在提供中文方案的版本里有（手写识别器只认汉字），手写入口写进偏好的 `scheme` 是本版本的默认方案，五笔版里就是五笔。
    ///
    /// 只有一个方案的版本启用这个方案的全部触屏入口：越南文和藏文在 full 里默认停用，单独成为一个版本时它们就是这个版本本身。启用的入口按 `ALL` 顺序第一个是手写时，第一个不是手写的入口同时设为选中，否则第一次打开键盘看到的是手写；现有版本里手写要么没有、要么排在本版本的方案后面，选中留空，与只取缺省集合相同。
    pub fn for_edition<E: TouchSchemeOffers + ?Sized>(edition: &E) -> Self {
        Self::for_edition_from(edition, &TouchKeyboardScheme::DEFAULT_ENABLED)
    }

    /// [`Self::for_edition`]，只是缺省集合换成以前的版本用的 [`TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED`]：以前的版本准备过、却从没存过偏好的状态目录读到的就是它，与这些用户升级前看到的键盘相同。
    #[doc(hidden)]
    pub fn legacy_for_edition<E: TouchSchemeOffers + ?Sized>(edition: &E) -> Self {
        Self::for_edition_from(edition, &TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED)
    }

    fn for_edition_from<E: TouchSchemeOffers + ?Sized>(
        edition: &E,
        defaults: &[TouchKeyboardScheme],
    ) -> Self {
        let single_scheme = edition.input_scheme_count() == 1;
        let mut preferences = Self {
            enabled: TouchKeyboardScheme::ALL
                .into_iter()
                .filter(|scheme| {
                    edition.offers_touch_scheme(*scheme)
                        && (single_scheme || defaults.contains(scheme))
                })
                .collect(),
            selected: None,
        };
        if preferences.first_enabled() == TouchKeyboardScheme::Handwriting {
            preferences.selected = preferences
                .enabled
                .iter()
                .copied()
                .find(|scheme| *scheme != TouchKeyboardScheme::Handwriting);
        }
        preferences
    }

    /// 选中的方案不可用时退回的方案：按 `ALL` 顺序第一个启用的方案，一个都没有时是全拼 26 键。
    pub fn first_enabled(&self) -> TouchKeyboardScheme {
        TouchKeyboardScheme::ALL
            .into_iter()
            .find(|scheme| self.enabled.contains(scheme))
            .unwrap_or(TouchKeyboardScheme::Quanpin)
    }
}

/// Validate and extract the file stem from a custom schema identifier.
///
/// The check deliberately mirrors Engine's boundary: the identifier must stay a single file name below `helpcodes/custom`, so path traversal and platform-specific filename separators are not accepted. client-core's `helpcode` module re-exports this and [`is_custom_schema`]; `HelpcodeSchema` reads custom table names through them.
pub fn custom_schema_stem(schema: &str) -> Option<&str> {
    let stem = schema.strip_prefix("custom/")?;
    if stem.is_empty()
        || stem.starts_with('.')
        || stem
            .chars()
            .any(|character| character.is_control() || "/\\:*?\"<>|".contains(character))
    {
        return None;
    }
    Some(stem)
}

/// Whether `schema` names a syntactically valid custom table.
pub fn is_custom_schema(schema: &str) -> bool {
    custom_schema_stem(schema).is_some()
}

#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub enum HelpcodeSchema {
    Lantian,
    #[default]
    Ziranma,
    Shouyou2,
    Shouyouplus,
    Xiaohe,
    Jiajia,
    /// 五笔 86：每个字取 86 五笔全码的前两码（`resources/helpcodes/wubi86_helpcode.txt`）。
    Wubi86,
    /// A user table under the resource set's `helpcodes/custom` directory.
    Custom(String),
}

impl HelpcodeSchema {
    pub fn as_str(&self) -> &str {
        match self {
            Self::Lantian => "lantian",
            Self::Ziranma => "ziranma",
            Self::Shouyou2 => "shouyou2_0",
            Self::Shouyouplus => "shouyouplus",
            Self::Xiaohe => "xiaohe",
            Self::Jiajia => "jiajia",
            Self::Wubi86 => "wubi86",
            Self::Custom(value) => value,
        }
    }
}

impl Serialize for HelpcodeSchema {
    fn serialize<S>(&self, serializer: S) -> Result<S::Ok, S::Error>
    where
        S: serde::Serializer,
    {
        serializer.serialize_str(self.as_str())
    }
}

impl<'de> Deserialize<'de> for HelpcodeSchema {
    fn deserialize<D>(deserializer: D) -> Result<Self, D::Error>
    where
        D: serde::Deserializer<'de>,
    {
        let value = String::deserialize(deserializer)?;
        match value.as_str() {
            "lantian" => Ok(Self::Lantian),
            "ziranma" => Ok(Self::Ziranma),
            "shouyou2_0" => Ok(Self::Shouyou2),
            "shouyouplus" => Ok(Self::Shouyouplus),
            "xiaohe" => Ok(Self::Xiaohe),
            "jiajia" => Ok(Self::Jiajia),
            "wubi86" => Ok(Self::Wubi86),
            value if is_custom_schema(value) => Ok(Self::Custom(value.into())),
            _ => Err(serde::de::Error::custom("unknown helpcode schema")),
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct HelpcodePreferences {
    /// Linux 的辅助码前导键；空串保留 Shift 加字母。
    #[serde(default)]
    pub trigger_key: String,
    /// 已有辅助码对象缺这个键时仍读作开；新建偏好的全拼默认开、双拼默认关，保留用户已有设置。
    #[serde(default = "enabled_by_default")]
    pub enabled: bool,
    pub schema: HelpcodeSchema,
    #[serde(default = "enabled_by_default")]
    pub show_in_candidate_window: bool,
    /// 一码辅助码严格排除不匹配候选；默认关闭，保持已有的一码重排行为。
    #[serde(default, skip_serializing_if = "is_false")]
    pub strict_filter: bool,
    /// 十四／十八键组码后可放下分隔符输入辅助码（引擎 `SessionOptions::grid_helpcode`）；默认关闭，关闭时不写进文档。
    #[serde(default, skip_serializing_if = "is_false")]
    pub grid: bool,
    /// 双拼专属的辅助码触发方式，对应 Windows v0.11.1 `[helpcode]` 组里 `shuangpin_helpcode_direct` 起的十一枚键；`quanpin_helpcode` 不读这一段。等于默认值时不写进文档，旧文档缺这一段时按 [`ShuangpinHelpcodeModes::default`] 处理。
    #[serde(default, skip_serializing_if = "ShuangpinHelpcodeModes::is_default")]
    pub modes: ShuangpinHelpcodeModes,
}

impl Default for HelpcodePreferences {
    fn default() -> Self {
        Self {
            enabled: true,
            schema: HelpcodeSchema::default(),
            trigger_key: String::new(),
            show_in_candidate_window: true,
            strict_filter: false,
            grid: false,
            modes: ShuangpinHelpcodeModes::default(),
        }
    }
}

#[doc(hidden)]
pub fn default_quanpin_helpcode() -> HelpcodePreferences {
    HelpcodePreferences {
        enabled: true,
        schema: HelpcodeSchema::Ziranma,
        trigger_key: String::new(),
        show_in_candidate_window: false,
        strict_filter: false,
        grid: false,
        modes: ShuangpinHelpcodeModes::default(),
    }
}

#[doc(hidden)]
pub fn default_shuangpin_helpcode() -> HelpcodePreferences {
    HelpcodePreferences {
        enabled: false,
        schema: HelpcodeSchema::Lantian,
        trigger_key: String::new(),
        show_in_candidate_window: true,
        strict_filter: false,
        grid: false,
        modes: ShuangpinHelpcodeModes::default(),
    }
}

/// The helpcode settings of the scheme `scheme`: the quanpin or shuangpin section, and for every other scheme the defaults with helpcode off. `Preferences::active_helpcode` in client-core and [`crate::prefs::typing::TypingPreferences::active_helpcode`] both call this.
pub fn active_helpcode(
    scheme: InputScheme,
    quanpin: &HelpcodePreferences,
    shuangpin: &HelpcodePreferences,
) -> HelpcodePreferences {
    match scheme {
        InputScheme::Shuangpin => shuangpin.clone(),
        InputScheme::Quanpin => quanpin.clone(),
        _ => HelpcodePreferences {
            enabled: false,
            modes: ShuangpinHelpcodeModes::default(),
            ..HelpcodePreferences::default()
        },
    }
}
