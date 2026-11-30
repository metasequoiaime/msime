//! 偏好到 [`EngineOptions`] 的换算，只读打字子集 [`TypingPreferences`] 和版本的打字子集 [`EditionTyping`]。
//!
//! 路径（状态目录下已下载的词库、资源包、辅助码回退目录）由宿主解析好再交进来：读 client-providers、client-services 或状态目录布局的代码留在 host-api。建会话走 [`engine_options`]，偏好变更后在空闲时重建走 [`rebuild_options`]。

use crate::chinese_conversion::cantonese_to_simplified;
use crate::platform::{compiled_platform, Platform};
use crate::prefs::edition::EditionTyping;
use crate::prefs::types::{
    BracketStyle, CandidateLayout, CantoneseInputMethod, GrammarModel, HelpcodePreferences,
    InputScheme, KoreanLayout, KoreanPreferences, LocalModePreferences, MultilingualLanguage,
    NineKeyShuangpinProfile, PunctuationLock, SentenceAssociationPreferences,
    ShuangpinCustomProfile, ShuangpinHelpcodeModes, ShuangpinProfile, TouchKeyboardLayout,
    TouchKeyboardScheme, TouchShuangpinLayout, TouchWubiLayout, VietnameseInputMethod,
    VietnamesePreferences, VietnameseToneStyle, WubiProfile, DEFAULT_MIXED_INPUT_MINIMUM_PREFIX,
};
use crate::prefs::typing::TypingPreferences;
use crate::punctuation::QuoteMarks;
use msime_engine::host::EngineOptions;
use msime_engine::{
    resolve_eighteen_key_shuangpin, resolve_fourteen_key_shuangpin, resolve_nine_key_shuangpin,
    validate_shuangpin_custom_profile, KeyGrid, NineKeyShuangpinKind, NineKeyShuangpinTable,
    SchemeSet, SchemeType, ShuangpinCustomTable, ShuangpinProfileKind, TextConversion,
};
use std::path::Path;

// ---- 平台的答案 ----

/// 这个宿主是不是桌面宿主（macOS、Windows、Linux），与 client-core 的 `HostPlatform::is_desktop` 相同（host-api 的测试逐平台核对）。
pub fn is_desktop(platform: Platform) -> bool {
    matches!(
        platform,
        Platform::Windows | Platform::Macos | Platform::Linux
    )
}

/// 这个宿主是否读偏好里的中英混输触发字符数：只有触屏宿主（Android、iOS、HarmonyOS）读。与 client-core 的 `HostPlatform::reads_mixed_input_minimum_prefix` 相同（host-api 的测试逐平台核对）。
pub fn reads_mixed_input_minimum_prefix(platform: Platform) -> bool {
    matches!(
        platform,
        Platform::Android | Platform::Ios | Platform::Harmony
    )
}

/// 这个宿主固定使用的 AI 联想候选数量，`None` 表示按偏好：桌面三家和鸿蒙固定为 3。与 client-core 的 `HostPlatform::fixed_ai_candidate_limit` 相同（host-api 的测试逐平台核对）。
pub fn fixed_ai_candidate_limit(platform: Platform) -> Option<u8> {
    matches!(
        platform,
        Platform::Macos | Platform::Windows | Platform::Linux | Platform::Harmony
    )
    .then_some(3)
}

/// 会话实际用的每页候选数：偏好或宿主覆盖的值，按本库编译到的平台能排的上限截断（`Platform::max_candidate_page_size`）。共享文档在别的设备上存了 10 时，只排得下九个的宿主仍拿到 9。
pub fn host_page_size(requested: u8) -> u8 {
    requested.min(compiled_platform().max_candidate_page_size())
}

/// 会话的候选窗是否竖排：桌面宿主按 `candidate_layout` 画候选窗，触屏宿主的候选栏总是横排，不读这一项（它的缺省是竖排，照读会让外接键盘的左右键不再选词）。
pub fn host_vertical_candidates(layout: CandidateLayout) -> bool {
    is_desktop(compiled_platform()) && layout == CandidateLayout::Vertical
}

/// 会话实际用的中英混输触发字符数：本库编译到的平台不读这一项时（macOS、Windows 和 Linux 三个桌面宿主，[`reads_mixed_input_minimum_prefix`]）固定为默认值，文档里存的数不起作用，设置页也不再给出这一行。
pub fn host_english_minimum_prefix(stored: u8) -> u8 {
    english_minimum_prefix_for(compiled_platform(), stored)
}

pub fn english_minimum_prefix_for(platform: Platform, stored: u8) -> u8 {
    if reads_mixed_input_minimum_prefix(platform) {
        stored
    } else {
        DEFAULT_MIXED_INPUT_MINIMUM_PREFIX
    }
}

/// 粤拼会话是否从第一键起按粤语双拼解释。桌面宿主（macOS、Windows、Linux）只读自己的 `cantonese.input_method`，触屏宿主只读当前触屏方案是不是 `cantonese_shuangpin`：从 iOS 同步过来的触屏方案不会把桌面的粤拼改成双拼，桌面的选择也不改触屏键盘。
pub fn force_cantonese_shuangpin(scheme: InputScheme, preferences: &TypingPreferences) -> bool {
    force_cantonese_shuangpin_for(compiled_platform(), scheme, preferences)
}

pub fn force_cantonese_shuangpin_for(
    platform: Platform,
    scheme: InputScheme,
    preferences: &TypingPreferences,
) -> bool {
    scheme == InputScheme::Cantonese
        && if is_desktop(platform) {
            preferences.cantonese.input_method == CantoneseInputMethod::Shuangpin
        } else {
            preferences.touch_keyboard_schemes.selected
                == Some(TouchKeyboardScheme::CantoneseShuangpin)
        }
}

/// 会话实际用的 AI 联想候选数量：本库编译到的平台固定了这个数（[`fixed_ai_candidate_limit`]，macOS、Windows、Linux、鸿蒙）时用固定值，不读偏好里存的值；否则用偏好。座位配置、在线查询和请求描述都从这里取，`chat_completion_http_request` 要求请求和配置里的数量一致。
pub fn host_ai_candidate_limit(stored: u8) -> u8 {
    fixed_ai_candidate_limit(compiled_platform()).unwrap_or(stored)
}

// ---- 本地模式与各项开关 ----

/// 本地模式由偏好开关，但它们读的词典是不可变的运行时资源。可选资源不在时，触发键不能被吞掉：在资源齐全之前，Engine 看到的这个模式必须是关的。
///
/// 版本不提供的功能同样当作资源不在：五笔版的资源锁不带日文词典和键盘神经模型，临时日文、日文混输和键盘神经联想无论偏好怎么写都是关的。资源目录按版本的锁校验，本来就放不进日文词典，这里再按版本表关一次，是为了状态目录里留有下载来的日文资源包时也不会打开它。
/// 偏好里拆字开关的取值：用户没动过时按宿主形态决定（见 `LocalModePreferences::chaizi`）——触屏宿主读作开（屏幕键盘从菜单进入），桌面宿主读作关（打开后句首和中英混打的大写 C 会进入模式）。Windows v0.11.1 的 `radical_mode` 出厂为开，与本仓桌面缺省不同，差异已记录，是否对齐留待产品决策。
pub const TOUCH_KEYBOARD_HOST: bool = cfg!(any(
    target_os = "android",
    target_os = "ios",
    target_env = "ohos"
));

pub fn chaizi_enabled(preferences: &LocalModePreferences) -> bool {
    preferences.chaizi.unwrap_or(TOUCH_KEYBOARD_HOST)
}

/// 「移动光标后编辑光标后的部分」只在三个桌面宿主上交给 Engine：偏好随同步到达手机时，触屏宿主没有设置入口、也不画模式提示，所以那里一律按关。
pub const CARET_EDIT_SUFFIX_HOST: bool = cfg!(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
));

pub fn caret_edit_suffix_applies(preferences: &TypingPreferences) -> bool {
    CARET_EDIT_SUFFIX_HOST && preferences.caret_edit_suffix
}

/// 上屏后联想只在接好了显示和按键的宿主上交给 Engine（`Platform::shows_next_word_prediction`）：别的宿主收到联想会把它当成组字，数字、空格或回车可能把用户没选的词上屏。偏好随同步到达这些宿主时一律按关。
pub fn next_word_prediction_applies(preferences: &TypingPreferences) -> bool {
    compiled_platform().shows_next_word_prediction() && preferences.next_word_prediction
}

/// 粤拼候选的输出转换：用户在粤拼下选了简体（`cantonese_simplified_output`）时交给 Engine 繁转简，转换和去重都在 Engine 里做完，视图的 `script_conversion` 对粤拼仍为 false，宿主不再转换。
pub fn cantonese_output_conversion(preferences: &TypingPreferences) -> Option<TextConversion> {
    preferences
        .cantonese_simplified_output
        .then_some(TextConversion(cantonese_to_simplified))
}

pub fn multilingual_languages_for(
    preferences: &TypingPreferences,
    edition: &EditionTyping,
    has_japanese_model: bool,
) -> Vec<msime_engine::multilingual::Language> {
    // 连续多语言解码仅接在全拼；五笔混拼不等于提供全拼输入方案。
    if !edition.offers(InputScheme::Quanpin) {
        return Vec::new();
    }
    let languages = preferences
        .multilingual_input
        .active_languages()
        .into_iter()
        .filter_map(|language| match language {
            MultilingualLanguage::Chinese => Some(msime_engine::multilingual::Language::Chinese),
            MultilingualLanguage::English => Some(msime_engine::multilingual::Language::English),
            MultilingualLanguage::Japanese
                if has_japanese_model && edition.features.temporary_japanese =>
            {
                Some(msime_engine::multilingual::Language::Japanese)
            }
            MultilingualLanguage::Japanese => None,
        })
        .collect::<Vec<_>>();
    if languages.len() >= 2 {
        languages
    } else {
        Vec::new()
    }
}

pub fn japanese_model_available(options: &EngineOptions) -> bool {
    if options.japanese_dictionary.is_empty() {
        Path::new(&options.resources)
            .join("msime-japanese.dat")
            .is_file()
    } else {
        Path::new(&options.japanese_dictionary).is_file()
    }
}

pub fn apply_local_mode_resource_gates(options: &mut EngineOptions, edition: &EditionTyping) {
    let resources = std::path::Path::new(&options.resources);
    let has_emoji_catalog = resources.join("msime-others.db").is_file();
    let has_english_dictionary = resources.join("msime-english.db").is_file();
    // 下载的日文词典写在 `japanese_dictionary` 里；为空时 Engine 读资源目录里的那份。
    let has_japanese_model = if options.japanese_dictionary.is_empty() {
        resources.join("msime-japanese.dat").is_file()
    } else {
        Path::new(&options.japanese_dictionary).is_file()
    };
    options.local_emoji &= has_emoji_catalog;
    options.local_kaomoji &= has_emoji_catalog;
    options.local_temporary_english &= has_english_dictionary;
    options.local_temporary_japanese &= has_japanese_model && edition.features.temporary_japanese;
    // 日文混输和临时日文读同一份模型、同一个日文 provider（会话方案集里有 `JapaneseRomaji` 才建），门槛也一样；模型不在时只剩假名，不算转换。
    options.mixed_japanese &= has_japanese_model && edition.features.temporary_japanese;
    options.multilingual_languages.retain(|language| {
        *language != msime_engine::multilingual::Language::Japanese
            || (has_japanese_model && edition.features.temporary_japanese)
    });
    if options.multilingual_languages.len() < 2 {
        options.multilingual_languages.clear();
    }
    // 引擎里的键盘模型读的是同一份随版本资源锁走的模型；宿主不打开它（见 `engine_sentence_association`），不带模型的版本更不交给 Engine。
    options.sentence_association.neural_keyboard &= edition.features.neural_keyboard;
}

/// 整句联想「增强」挂不挂 runtime 的逐键重排器：偏好打开、且本版本带键盘模型。它只管 runtime 这一层，引擎里的键盘模型不跟这个开关走，见 `engine_sentence_association`。
pub fn keyboard_reranker_enabled(
    preferences: &SentenceAssociationPreferences,
    edition: &EditionTyping,
) -> bool {
    preferences.neural_keyboard && edition.features.neural_keyboard
}

pub fn punctuation_lock_code(lock: PunctuationLock) -> u8 {
    match lock {
        PunctuationLock::Follow => 0,
        PunctuationLock::Chinese => 1,
        PunctuationLock::English => 2,
    }
}

/// The Engine's sentence association switches. Neither model switch reaches it: the desktop one gates the runtime's settled reranker (`Runtime::set_settled_rerank_enabled`), the only place that model runs, and the keyboard one (整句联想「增强」) mounts the runtime's per-keystroke reranker (`keyboard_reranker_enabled`), so the Engine's own keyboard-model rerank stays off.
///
/// `collocation_model` 是选中的语法模型装好后的文件路径，由宿主在状态目录的资源包里找；选中但没装（或包装在别处的 state_root 下没发布）时为空，引擎逐字节退回无模型基线。
pub fn engine_sentence_association(
    preferences: &SentenceAssociationPreferences,
    collocation_model: std::path::PathBuf,
) -> msime_engine::SentenceAssociationOptions {
    msime_engine::SentenceAssociationOptions {
        word_lattice: preferences.word_lattice,
        // 引擎自己那层键盘模型（九键跨切分重排、全拼和双拼词库内重排）不跟「增强」打开：在 runtime 的逐键重排之外它几乎不加分，却让按键延迟和内存再涨一截，取舍见 .agents/notes/implemented/feature/2026-10-29-enhanced-runtime-reranker-only.md。它留给直接构造 `EngineOptions` 的评测和实验（`convert_eval`）。
        neural_keyboard: false,
        show_next_on_duplicate: preferences.show_next_on_duplicate,
        collocation_model,
        collocation_rerank: !matches!(preferences.grammar_model, GrammarModel::None),
        // 搭配调参系数逐字段透传；偏好层已把非法值回退到出厂值。
        collocation_weight: preferences.sentence_collocation_weight,
        collocation_grammar: msime_engine::octagram::GramConfig {
            collocation_max_length: preferences.sentence_collocation_max_length,
            collocation_min_length: preferences.sentence_collocation_min_length,
            collocation_penalty: preferences.sentence_collocation_penalty,
            non_collocation_penalty: preferences.sentence_collocation_non_penalty,
            weak_collocation_penalty: preferences.sentence_collocation_weak_penalty,
            rear_penalty: preferences.sentence_collocation_rear_penalty,
        },
    }
}

/// 引擎的引号与方头括号样式，从偏好解析（`corner_when_traditional` 在那里按繁体开关定下）。View 报告的是同一个解析结果。
pub fn apply_punctuation_marks(options: &mut EngineOptions, preferences: &TypingPreferences) {
    let marks = preferences.punctuation_marks();
    options.corner_quotes = marks.quotes == QuoteMarks::Corner;
    options.hollow_brackets = marks.brackets == BracketStyle::Hollow;
    options.enumeration_comma_backslash = marks.enumeration_comma_backslash;
    options.enumeration_comma_slash = marks.enumeration_comma_slash;
}

/// The switch the Engine is handed. Windows turns the punctuation switch on whenever punctuation is locked to Chinese, while the Engine drops Chinese punctuation whenever its switch is off, so a lock to Chinese has to carry the switch with it.
pub fn engine_chinese_punctuation(enabled: bool, lock: u8) -> bool {
    enabled || lock == 1
}

// ---- 双拼、五笔、方案代码 ----

pub fn profile_code(profile: ShuangpinProfile) -> u8 {
    match profile {
        ShuangpinProfile::Xiaohe => 0,
        ShuangpinProfile::Ziranma => 1,
        ShuangpinProfile::Shoudao => 2,
        ShuangpinProfile::Microsoft => 3,
        ShuangpinProfile::SmartAbc => 5,
        ShuangpinProfile::Custom => 4,
    }
}

/// 偏好里的自定义双拼表换成 Engine 的表。
pub fn engine_shuangpin_custom_table(profile: &ShuangpinCustomProfile) -> ShuangpinCustomTable {
    let pairs = |part: &std::collections::BTreeMap<String, String>| {
        part.iter()
            .map(|(unit, key)| (unit.clone(), key.clone()))
            .collect()
    };
    ShuangpinCustomTable {
        initials: pairs(&profile.initials),
        finals: pairs(&profile.finals),
        zero_initials: pairs(&profile.zero_initials),
    }
}

/// 把双拼方案写进 Engine 选项。选的是自定义方案时先让 Engine 校验用户的表：表是空的或不合法时按小鹤运行，返回原因，免得一张写坏的表让 Engine 建不起来、整个输入法停在旧会话上。
pub fn apply_shuangpin_profile(
    options: &mut EngineOptions,
    preferences: &TypingPreferences,
) -> Option<String> {
    options.shuangpin_custom_profile = None;
    options.shuangpin_profile = profile_code(preferences.shuangpin_profile);
    if preferences.shuangpin_profile != ShuangpinProfile::Custom {
        return None;
    }
    // 与 host-api 的 `validate_custom_shuangpin_profile` 同一个判定。
    match validate_shuangpin_custom_profile(&engine_shuangpin_custom_table(
        &preferences.shuangpin_custom_profile,
    ))
    .map_err(|error| error.to_string())
    {
        Ok(()) => {
            options.shuangpin_custom_profile = Some(engine_shuangpin_custom_table(
                &preferences.shuangpin_custom_profile,
            ));
            None
        }
        Err(error) => {
            options.shuangpin_profile = profile_code(ShuangpinProfile::Xiaohe);
            Some(format!(
                "Custom shuangpin profile unusable because {error}; using Xiaohe."
            ))
        }
    }
}

/// 按与实体双拼相同的方案和非法表回退派生触屏 14 键。
pub fn fourteen_key_shuangpin_grid(preferences: &TypingPreferences) -> KeyGrid {
    let kind = ShuangpinProfileKind::from_u8(profile_code(preferences.shuangpin_profile))
        .expect("偏好双拼方案均有对应的引擎方案");
    let custom = (preferences.shuangpin_profile == ShuangpinProfile::Custom)
        .then(|| engine_shuangpin_custom_table(&preferences.shuangpin_custom_profile));
    let table = resolve_fourteen_key_shuangpin(kind, custom.as_ref()).unwrap_or_else(|_| {
        resolve_fourteen_key_shuangpin(ShuangpinProfileKind::Xiaohe, None)
            .expect("内置小鹤方案可派生 14 键表")
    });
    KeyGrid::FourteenKeyShuangpin(table)
}

/// 按与实体双拼相同的方案和非法表回退派生触屏 18 键。
pub fn eighteen_key_shuangpin_grid(preferences: &TypingPreferences) -> KeyGrid {
    let kind = ShuangpinProfileKind::from_u8(profile_code(preferences.shuangpin_profile))
        .expect("偏好双拼方案均有对应的引擎方案");
    let custom = (preferences.shuangpin_profile == ShuangpinProfile::Custom)
        .then(|| engine_shuangpin_custom_table(&preferences.shuangpin_custom_profile));
    let table = resolve_eighteen_key_shuangpin(kind, custom.as_ref()).unwrap_or_else(|_| {
        resolve_eighteen_key_shuangpin(ShuangpinProfileKind::Xiaohe, None)
            .expect("内置小鹤方案可派生 18 键表")
    });
    KeyGrid::EighteenKeyShuangpin(table)
}

/// 偏好里的九键双拼方案对应的 Engine 方案。
pub fn nine_key_shuangpin_kind(profile: NineKeyShuangpinProfile) -> NineKeyShuangpinKind {
    match profile {
        NineKeyShuangpinProfile::Migala2 => NineKeyShuangpinKind::Migala2,
        NineKeyShuangpinProfile::Migala3 => NineKeyShuangpinKind::Migala3,
        NineKeyShuangpinProfile::Gushi2Low => NineKeyShuangpinKind::Gushi2Low,
        NineKeyShuangpinProfile::Custom => NineKeyShuangpinKind::Custom,
    }
}

/// 偏好里的九键双拼表（与 26 键的自定义表同形）换成 Engine 的表。
pub fn engine_nine_key_shuangpin_table(profile: &ShuangpinCustomProfile) -> NineKeyShuangpinTable {
    let pairs = |part: &std::collections::BTreeMap<String, String>| {
        part.iter()
            .map(|(unit, key)| (unit.clone(), key.clone()))
            .collect()
    };
    NineKeyShuangpinTable {
        initials: pairs(&profile.initials),
        finals: pairs(&profile.finals),
        zero_initials: pairs(&profile.zero_initials),
    }
}

/// 偏好里的九键双拼网格。选了 `custom` 而表不能用时按默认的内置方案运行，同时返回原因，免得一张写坏的表让九键双拼打不了字。
pub fn nine_key_shuangpin_grid(preferences: &TypingPreferences) -> (KeyGrid, Option<String>) {
    let kind = nine_key_shuangpin_kind(preferences.nine_key_shuangpin_profile);
    let custom = engine_nine_key_shuangpin_table(&preferences.nine_key_shuangpin_custom_profile);
    match resolve_nine_key_shuangpin(kind, Some(&custom)) {
        Ok(table) => (KeyGrid::NineKeyShuangpin(table), None),
        Err(error) => {
            let fallback = nine_key_shuangpin_kind(NineKeyShuangpinProfile::default());
            let table =
                resolve_nine_key_shuangpin(fallback, None).expect("内置的九键双拼表一定合法");
            (
                KeyGrid::NineKeyShuangpin(table),
                Some(format!(
                    "Nine-key shuangpin table unusable because {error}; using {}.",
                    fallback.name()
                )),
            )
        }
    }
}

pub fn wubi_profile_code(profile: WubiProfile) -> u8 {
    match profile {
        WubiProfile::Wubi86 => 0,
        WubiProfile::Wubi98 => 1,
        WubiProfile::WubiXsj => 2,
    }
}

/// 交给 Engine 的 `enabled_schemes`：本版本提供的方案，版本带临时日文时再加上它要切到的日文方案。full 提供全部方案，得到的就是 [`SchemeSet::ALL`]，Engine 照旧构造全部 provider。
pub fn engine_schemes(edition: &EditionTyping) -> SchemeSet {
    let offered = edition
        .offered_input_schemes()
        .into_iter()
        .filter_map(|scheme| SchemeType::from_u8(scheme_code(scheme)))
        .fold(SchemeSet::EMPTY, SchemeSet::with);
    if edition.features.temporary_japanese {
        offered.with(SchemeType::JapaneseRomaji)
    } else {
        offered
    }
}

pub fn scheme_code(scheme: InputScheme) -> u8 {
    match scheme {
        InputScheme::Quanpin => 0,
        InputScheme::Shuangpin => 1,
        InputScheme::Wubi => 2,
        InputScheme::Japanese => 3,
        InputScheme::Korean => 4,
        InputScheme::Cantonese => 5,
        InputScheme::Zhuyin => 6,
        InputScheme::Vietnamese => 7,
        InputScheme::Tibetan => 8,
        InputScheme::Stroke => 9,
    }
}

pub fn vietnamese_input_method_code(vietnamese: VietnamesePreferences) -> u8 {
    match vietnamese.input_method {
        VietnameseInputMethod::Telex => 0,
        VietnameseInputMethod::Vni => 1,
    }
}

pub fn korean_layout_code(korean: KoreanPreferences, supported: bool) -> u8 {
    u8::from(supported && korean.layout == KoreanLayout::Romaja)
}

pub fn vietnamese_tone_style_code(vietnamese: VietnamesePreferences) -> u8 {
    match vietnamese.tone_style {
        VietnameseToneStyle::Modern => 0,
        VietnameseToneStyle::Classic => 1,
    }
}

// ---- 方案的词库与回退 ----

/// The Cantonese, Zhuyin and Stroke dictionaries a host has installed. Each is its own artifact rather than part of the shared resource set, so any of them may be missing. 宿主在状态目录和随包目录里找它们（host-api 的 `LanguageDictionariesHost::resolve`）。
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct LanguageDictionaries {
    pub cantonese: Option<std::path::PathBuf>,
    pub zhuyin: Option<std::path::PathBuf>,
    pub stroke: Option<std::path::PathBuf>,
    /// 五笔码表不在：资源目录不带 `msime-wubi.db`（本平台的发布包可以不带它），也没有下载的那份，见 [`wubi_dictionary_missing`]。缺省为假，五笔照常可用。
    pub wubi_missing: bool,
}

impl LanguageDictionaries {
    /// The dictionaries an Engine was configured with, where an empty path means none. `on_demand` 是本平台发布包可以不内置的资源文件组（client-core 的 `resources::on_demand_artifacts`，宿主交进来）。
    pub fn of_engine_options(options: &EngineOptions, on_demand: &[&[&str]]) -> Self {
        let named = |path: &str| (!path.is_empty()).then(|| std::path::PathBuf::from(path));
        LanguageDictionaries {
            cantonese: named(&options.cantonese_dictionary),
            zhuyin: named(&options.zhuyin_dictionary),
            stroke: named(&options.stroke_dictionary),
            wubi_missing: wubi_dictionary_missing(
                Path::new(&options.resources),
                &options.wubi_dictionary,
                on_demand,
            ),
        }
    }

    pub fn is_empty(&self) -> bool {
        self.cantonese.is_none() && self.zhuyin.is_none() && self.stroke.is_none()
    }

    /// Whether `scheme` can run with these dictionaries: Cantonese, Zhuyin and Stroke need their own, 五笔要有码表（随包或下载的 `msime-wubi.db`）, every other scheme reads only the shared resources.
    pub fn serve(&self, scheme: InputScheme) -> bool {
        match scheme {
            InputScheme::Cantonese => self.cantonese.is_some(),
            InputScheme::Zhuyin => self.zhuyin.is_some(),
            InputScheme::Stroke => self.stroke.is_some(),
            InputScheme::Wubi => !self.wubi_missing,
            _ => true,
        }
    }
}

/// 五笔方案此时有没有码表可读：本平台的发布包可以不带 `msime-wubi.db`（`on_demand`），资源目录里没有它，宿主也没有交来下载的那份（`wubi_dictionary` 为空）。
pub fn wubi_dictionary_missing(
    resources: &Path,
    wubi_dictionary: &str,
    on_demand: &[&[&str]],
) -> bool {
    let name = msime_engine::assets::WUBI_DICTIONARY;
    on_demand.iter().any(|group| group.contains(&name))
        && wubi_dictionary.is_empty()
        && !resources.join(name).is_file()
}

/// 按 `preferences` 交给 Engine 的方案，以及没用偏好里那个方案时的原因。本构建或本版本不提供的方案、没装词库的粤拼、注音和笔画，都回退到上一次的中文方案（它能跑时），否则回退到 `default`，所以别的宿主写下的文档不会让这个宿主没有能用的方案。偏好本身不改：词库装好后，下一个会话就跑用户选的方案。
///
/// `supported` 是运行中版本提供的方案（`offered_input_schemes`），`default` 是该版本的默认方案；full 分别是全部十个方案和全拼。所以在五笔版里，即使同步下来的偏好写着全拼，Engine 跑的也是五笔。
pub fn effective_scheme(
    preferences: &TypingPreferences,
    supported: &[InputScheme],
    dictionaries: &LanguageDictionaries,
    default: InputScheme,
) -> (InputScheme, Option<String>) {
    let usable = |scheme: InputScheme| supported.contains(&scheme) && dictionaries.serve(scheme);
    let preferred = preferences.scheme;
    if usable(preferred) {
        return (preferred, None);
    }
    let reason = if supported.contains(&preferred) {
        "its dictionary is not installed"
    } else {
        "this host does not offer it"
    };
    let fallback = preferences
        .last_chinese_scheme
        .map(InputScheme::from)
        .filter(|scheme| usable(*scheme))
        .unwrap_or(default);
    (
        fallback,
        Some(format!(
            "Input scheme {preferred:?} unavailable because {reason}; using {fallback:?}."
        )),
    )
}

/// 偏好里的双拼辅助码触发方式 → 引擎侧同名字段；写入端已归一，这里对消费端再归一一次兜底。
pub fn shuangpin_helpcode_modes(
    modes: ShuangpinHelpcodeModes,
) -> msime_engine::ShuangpinHelpcodeModes {
    let modes = modes.normalized();
    msime_engine::ShuangpinHelpcodeModes {
        // 目前只有 macOS 宿主把 Tab 送入字符接口；其它宿主保留原触发方式。
        manual_tab: cfg!(target_os = "macos") && modes.manual_tab,
        direct: modes.direct,
        trigger_backtick: modes.trigger_backtick,
        trigger_semicolon: modes.trigger_semicolon,
        trigger_uppercase: modes.trigger_uppercase,
        mid_sentence: modes.mid_sentence,
        mid_sentence_backtick: modes.mid_sentence_backtick,
        mid_sentence_semicolon: modes.mid_sentence_semicolon,
        mid_sentence_uppercase: modes.mid_sentence_uppercase,
        direct_helpcode: modes.direct_helpcode,
        direct_helpcode_slash: modes.direct_helpcode_slash,
        direct_helpcode_uppercase: modes.direct_helpcode_uppercase,
    }
}

/// The helpcode settings for the scheme actually run, which differs from `TypingPreferences::active_helpcode` only when `effective_scheme` fell back.
pub fn helpcode_for_scheme(
    preferences: &TypingPreferences,
    scheme: InputScheme,
) -> HelpcodePreferences {
    if scheme == preferences.scheme {
        preferences.active_helpcode()
    } else {
        TypingPreferences {
            scheme,
            ..preferences.clone()
        }
        .active_helpcode()
    }
}

// ---- 组码网格 ----

/// 只看偏好时，运行 `scheme` 的会话以哪种组码网格开始（宿主的 `msime_client_set_key_grid` 和 `msime_client_set_nine_key_mode` 仍可覆盖，但覆盖只对设下它时的方案有效）。Android 和 iOS 双拼看独立的 `touch_shuangpin_layout`，14 键和 18 键按当前 26 键方案派生；其他宿主保留但忽略这个偏好。Android 和 iOS 五笔看独立的 `touch_wubi_layout`，14 键与全拼 14 键同一种网格；鸿蒙的五笔 14 键由宿主自己按偏好调用 `msime_client_set_key_grid`。全拼看 `touch_keyboard_layout`：九键是九键，14 键是 14 键，18 键只在 Android 和 iOS 上开启（鸿蒙的全拼 18 键由宿主自己按偏好调用 `msime_client_set_key_grid`，其他宿主还没有对应键面），九键双拼按 `nine_key_shuangpin_profile` 取表（自定义表不能用时按默认的内置方案）。注音只有九键，还要选了「注音 9 键」触屏方案，这个方案只有 Android 键盘会写：`touch_keyboard_layout` 是所有方案共用的一个字段，桌面宿主为全拼九宫格设它（Linux 的九键开关），那里的注音会话必须留在大千键位，不能继承九宫格。
pub fn layout_key_grid(
    scheme: Option<SchemeType>,
    preferences: &TypingPreferences,
) -> Option<KeyGrid> {
    layout_key_grid_for(compiled_platform(), scheme, preferences)
}

pub fn layout_key_grid_for(
    platform: Platform,
    scheme: Option<SchemeType>,
    preferences: &TypingPreferences,
) -> Option<KeyGrid> {
    if matches!(platform, Platform::Android | Platform::Ios)
        && scheme == Some(SchemeType::Shuangpin)
        && preferences.touch_keyboard_layout != TouchKeyboardLayout::Handwriting
    {
        match preferences.touch_shuangpin_layout {
            TouchShuangpinLayout::FourteenKey => {
                return Some(fourteen_key_shuangpin_grid(preferences))
            }
            TouchShuangpinLayout::EighteenKey => {
                return Some(eighteen_key_shuangpin_grid(preferences))
            }
            TouchShuangpinLayout::TwentySixKey => {}
        }
    }
    // 五笔 14 键与全拼 14 键同一个键面，引擎按组展开码表；手写布局不画字母键。
    if scheme == Some(SchemeType::Wubi) {
        return (matches!(platform, Platform::Android | Platform::Ios)
            && preferences.touch_wubi_layout == TouchWubiLayout::FourteenKey
            && preferences.touch_keyboard_layout != TouchKeyboardLayout::Handwriting)
            .then_some(KeyGrid::FourteenKey);
    }
    match (preferences.touch_keyboard_layout, scheme) {
        (TouchKeyboardLayout::NineKey, Some(SchemeType::Quanpin)) => Some(KeyGrid::NineKey),
        (TouchKeyboardLayout::FourteenKey, Some(SchemeType::Quanpin)) => Some(KeyGrid::FourteenKey),
        (TouchKeyboardLayout::EighteenKey, Some(SchemeType::Quanpin))
            if matches!(platform, Platform::Android | Platform::Ios) =>
        {
            Some(KeyGrid::EighteenKey)
        }
        (TouchKeyboardLayout::NineKeyShuangpin, Some(SchemeType::Quanpin)) => {
            Some(nine_key_shuangpin_grid(preferences).0)
        }
        (TouchKeyboardLayout::NineKey, Some(SchemeType::Zhuyin)) => {
            let schemes = &preferences.touch_keyboard_schemes;
            // 用户改了启用列表时 Android 可能清掉 `selected`，所以启用了「注音 9 键」而没有选中项时也算。
            let zhuyin_nine_key = schemes.selected == Some(TouchKeyboardScheme::ZhuyinNineKey)
                || (schemes.selected.is_none()
                    && schemes
                        .enabled
                        .contains(&TouchKeyboardScheme::ZhuyinNineKey));
            zhuyin_nine_key.then_some(KeyGrid::NineKey)
        }
        _ => None,
    }
}

// ---- 换算本身 ----

/// 换算除偏好之外要的东西，都由宿主备好。
pub struct OptionInputs<'a> {
    /// 要应用的偏好的打字子集。
    pub preferences: &'a TypingPreferences,
    /// 运行中的版本。
    pub edition: &'a EditionTyping,
    /// 这个会话能用的粤拼、注音、笔画词库和五笔码表，决定方案回退（[`effective_scheme`]）。
    pub dictionaries: &'a LanguageDictionaries,
    /// 选中的语法模型装好后的文件路径，没有时为空（见 [`engine_sentence_association`]）。
    pub collocation_model: std::path::PathBuf,
    /// 宿主声明能把快捷短语混进普通候选（HostOptions 的 `quick_phrase_candidates`）。
    pub quick_phrase_candidates: bool,
    /// 宿主接好了韩文罗马字键盘（HostOptions 的 `korean_romaja`）。
    pub korean_romaja: bool,
}

/// 建会话时由宿主解析好的路径。
pub struct EnginePaths {
    pub resources: String,
    pub user_data: String,
    pub cache: String,
    pub dictionaries: String,
    /// 内置辅助码表的只读回退根目录（`EngineOptions::helpcode_fallback_resources`）。
    pub helpcode_fallback_resources: Option<String>,
    /// 用户自己的辅助码表所在的状态根（`EngineOptions::custom_helpcode_root`）。
    pub custom_helpcode_root: Option<String>,
    pub cantonese_dictionary: String,
    pub zhuyin_dictionary: String,
    pub stroke_dictionary: String,
    pub japanese_dictionary: String,
    pub wubi_dictionary: String,
    /// 下载的日文词典或资源目录里的 `msime-japanese.dat` 是一个文件，决定多语言解码带不带日文。
    pub has_japanese_model: bool,
}

/// 建会话时的 EngineOptions：每个字段从偏好或宿主解析好的路径来。方案回退的原因建会话时没有地方带，丢掉；自定义双拼表不能用时按小鹤建起来就够了，之后的偏好变更会在诊断里报告原因（[`rebuild_options`]）。
pub fn engine_options(paths: EnginePaths, inputs: &OptionInputs<'_>) -> EngineOptions {
    let preferences = inputs.preferences;
    let edition = inputs.edition;
    // Session creation has no diagnostic to carry the reason; the fallback itself is what matters here.
    let (scheme, _) = effective_scheme(
        preferences,
        &edition.offered_input_schemes(),
        inputs.dictionaries,
        edition.default_scheme,
    );
    let helpcode = helpcode_for_scheme(preferences, scheme);
    let mut options = EngineOptions {
        resources: paths.resources,
        user_data: paths.user_data,
        cache: paths.cache,
        dictionaries: paths.dictionaries,
        // 词库维护类操作也走这里：`HostOptions` 没有 `page_size_override`，只能用偏好值。
        first_page_rows: usize::from(host_page_size(preferences.candidate_page_size)),
        scheme: scheme_code(scheme),
        enabled_schemes: engine_schemes(edition),
        shuangpin_profile: profile_code(preferences.shuangpin_profile),
        shuangpin_custom_profile: None,
        shuangpin_preedit_uses_raw: preferences.shuangpin_preedit_uses_raw,
        shuangpin_preedit_separated: preferences.shuangpin_preedit_separated,
        force_cantonese_shuangpin: force_cantonese_shuangpin(scheme, preferences),
        cantonese_output_conversion: cantonese_output_conversion(preferences),
        single_character_only: preferences.single_character_only,
        caret_edit_suffix: caret_edit_suffix_applies(preferences),
        learning: preferences.learning,
        learn_english_on_enter: preferences.enter_learns_english_word,
        next_word_prediction: next_word_prediction_applies(preferences),
        autocorrect_transposition: preferences.quanpin.autocorrect_transposition,
        autocorrect_neighbor: preferences.quanpin.autocorrect_neighbor,
        fuzzy_pinyin_rules: preferences.fuzzy_pinyin.active_rules(),
        wubi_mixed_pinyin: preferences.wubi_mixed_pinyin,
        wubi_z_wildcard: preferences.wubi_z_wildcard,
        wubi_profile: wubi_profile_code(preferences.wubi_profile),
        wubi_reverse_code: preferences.wubi_code_hint,
        frequency_mode: preferences.frequency.mode.as_str().into(),
        frequency_trigger_count: preferences.frequency.trigger_count,
        frequency_linear_step: preferences.frequency.linear_step,
        mixed_candidates: preferences.mixed_input.enabled,
        mixed_english: preferences.mixed_input.english,
        english_minimum_prefix: host_english_minimum_prefix(preferences.mixed_input.minimum_prefix),
        english_first_page_count: preferences.mixed_input.first_page_count,
        mixed_emoji: preferences.mixed_input.emoji,
        mixed_kaomoji: preferences.mixed_input.kaomoji,
        mixed_symbols: preferences.mixed_input.symbols,
        mixed_japanese: preferences.mixed_input.japanese,
        multilingual_languages: multilingual_languages_for(
            preferences,
            edition,
            paths.has_japanese_model,
        ),
        local_unicode: preferences.local_modes.unicode,
        local_date_time: preferences.local_modes.date_time,
        local_date_time_inline: preferences.local_modes.date_time_inline,
        local_date_time_menu: preferences.local_modes.date_time_menu,
        local_quick_phrase: preferences.local_modes.quick_phrase,
        local_emoji: preferences.local_modes.emoji,
        local_kaomoji: preferences.local_modes.kaomoji,
        local_super_jianpin: preferences.local_modes.super_jianpin,
        local_super_jianpin_slash: preferences.local_modes.super_jianpin_slash,
        local_temporary_english: preferences.local_modes.temporary_english,
        local_temporary_japanese: preferences.local_modes.temporary_japanese,
        local_expression: preferences.local_modes.expression,
        local_command: preferences.local_modes.command,
        local_mention: preferences.local_modes.mention,
        local_chaizi: chaizi_enabled(&preferences.local_modes),
        local_symbol: preferences.local_modes.symbol,
        local_shift_letter_entry: preferences.local_modes.shift_letter_entry,
        chaizi_traditional_output: preferences.traditional_chinese_output,
        command_table: Vec::new(),
        plugin_commands: Vec::new(),
        mention_entries: Vec::new(),
        quick_phrase_table: Vec::new(),
        // 宿主声明能力、用户在设置里打开，两个条件都满足才把快捷短语混进普通候选；`mixed_input.quick_phrase` 缺键的旧文档读作开，保住 macOS/Linux 升级前的行为。
        quick_phrase_candidates: inputs.quick_phrase_candidates
            && preferences.mixed_input.quick_phrase,
        quick_phrase_frequency: preferences.mixed_input.quick_phrase_frequency,
        helpcode_table: None,
        helpcode_fallback_resources: paths.helpcode_fallback_resources,
        // 用户自己的辅助码表放在状态根下（client-core 的 `helpcode::user_helpcode_root`），`resources` 是安装包或词库代次，升级会换掉它。
        custom_helpcode_root: paths.custom_helpcode_root,
        sentence_association: engine_sentence_association(
            &preferences.sentence_association,
            inputs.collocation_model.clone(),
        ),
        rescoring_context: String::new(),
        sentence_alternatives: true,
        vietnamese_input_method: vietnamese_input_method_code(preferences.vietnamese),
        vietnamese_tone_style: vietnamese_tone_style_code(preferences.vietnamese),
        korean_layout: korean_layout_code(preferences.korean, inputs.korean_romaja),
        cantonese_dictionary: paths.cantonese_dictionary,
        zhuyin_dictionary: paths.zhuyin_dictionary,
        stroke_dictionary: paths.stroke_dictionary,
        japanese_dictionary: paths.japanese_dictionary,
        wubi_dictionary: paths.wubi_dictionary,
        helpcode: helpcode.enabled,
        strict_quanpin_helpcode: helpcode.strict_filter,
        show_helpcode: helpcode.show_in_candidate_window,
        // 双拼专属的触发方式；其它方案给默认值，引擎只在双拼下读它。手改出互斥组合的文档在消费端再归一一次，与 `PreferencesStore::save` 的写入端归一一致。
        shuangpin_helpcode_modes: shuangpin_helpcode_modes(helpcode.modes),
        grid_helpcode: helpcode.grid,
        helpcode_schema: helpcode.schema.as_str().into(),
        helpcode_trigger_key: helpcode.trigger_key.bytes().next(),
        chinese_punctuation: engine_chinese_punctuation(
            preferences.chinese_punctuation,
            punctuation_lock_code(preferences.punctuation_lock),
        ),
        paired_punctuation: preferences.paired_punctuation,
        punctuation_lock: punctuation_lock_code(preferences.punctuation_lock),
        corner_quotes: false,
        hollow_brackets: false,
        enumeration_comma_backslash: true,
        enumeration_comma_slash: false,
    };
    apply_punctuation_marks(&mut options, preferences);
    // 建会话没有地方带原因，表不能用时按小鹤建起来就够了；之后的偏好变更会在诊断里报告原因。
    let _ = apply_shuangpin_profile(&mut options, preferences);
    apply_local_mode_resource_gates(&mut options, edition);
    options
}

/// 偏好变更后在空闲时重建 Engine 用的 EngineOptions：在 `options`（会话当前的选项，路径和插件表都在里面）上换掉偏好决定的每一项，返回新选项、没用偏好里那个方案（或自定义双拼表）时的原因，以及 `plugin_tables` 的结果。
///
/// `plugin_tables` 是宿主给插件表打戳并按需重读的那一步：它在辅助码设置定下之后、整句联想和资源门槛之前，看到的是这一刻做到一半的选项（戳要看当前方案的辅助码是否打开、选了哪个辅助码表包）。`page_size_override` 是宿主覆盖的每页候选数；`read_only_state` 的会话不学习。
pub fn rebuild_options<T>(
    mut options: EngineOptions,
    inputs: &OptionInputs<'_>,
    page_size_override: Option<u8>,
    read_only_state: bool,
    plugin_tables: impl FnOnce(&mut EngineOptions) -> T,
) -> (EngineOptions, Option<String>, T) {
    let preferences = inputs.preferences;
    let edition = inputs.edition;
    let (scheme, scheme_fallback) = effective_scheme(
        preferences,
        &edition.offered_input_schemes(),
        inputs.dictionaries,
        edition.default_scheme,
    );
    options.scheme = scheme_code(scheme);
    options.vietnamese_input_method = vietnamese_input_method_code(preferences.vietnamese);
    options.vietnamese_tone_style = vietnamese_tone_style_code(preferences.vietnamese);
    options.korean_layout = korean_layout_code(preferences.korean, inputs.korean_romaja);
    let profile_fallback = apply_shuangpin_profile(&mut options, preferences);
    // 自定义双拼表不能用的原因只在真的跑双拼时才值得报告。
    let fallback =
        scheme_fallback.or(profile_fallback.filter(|_| scheme == InputScheme::Shuangpin));
    options.shuangpin_preedit_uses_raw = preferences.shuangpin_preedit_uses_raw;
    options.shuangpin_preedit_separated = preferences.shuangpin_preedit_separated;
    options.force_cantonese_shuangpin = force_cantonese_shuangpin(scheme, preferences);
    options.cantonese_output_conversion = cantonese_output_conversion(preferences);
    options.single_character_only = preferences.single_character_only;
    options.caret_edit_suffix = caret_edit_suffix_applies(preferences);
    options.learning = preferences.learning && !read_only_state;
    options.next_word_prediction = next_word_prediction_applies(preferences);
    options.learn_english_on_enter = preferences.enter_learns_english_word && !read_only_state;
    options.autocorrect_transposition = preferences.quanpin.autocorrect_transposition;
    options.autocorrect_neighbor = preferences.quanpin.autocorrect_neighbor;
    options.fuzzy_pinyin_rules = preferences.fuzzy_pinyin.active_rules();
    options.wubi_mixed_pinyin = preferences.wubi_mixed_pinyin;
    options.wubi_z_wildcard = preferences.wubi_z_wildcard;
    options.wubi_profile = wubi_profile_code(preferences.wubi_profile);
    // 「候选显示剩余编码」关掉时，引擎也不再给五笔候选附完整码，宿主退回显示注释时就看不到编码（#10790）。
    options.wubi_reverse_code = preferences.wubi_code_hint;
    options.frequency_mode = preferences.frequency.mode.as_str().into();
    options.frequency_trigger_count = preferences.frequency.trigger_count;
    options.frequency_linear_step = preferences.frequency.linear_step;
    options.mixed_candidates = preferences.mixed_input.enabled;
    options.mixed_english = preferences.mixed_input.english;
    options.english_minimum_prefix =
        host_english_minimum_prefix(preferences.mixed_input.minimum_prefix);
    options.english_first_page_count = preferences.mixed_input.first_page_count;
    options.mixed_emoji = preferences.mixed_input.emoji;
    options.mixed_kaomoji = preferences.mixed_input.kaomoji;
    options.mixed_symbols = preferences.mixed_input.symbols;
    options.mixed_japanese = preferences.mixed_input.japanese;
    options.multilingual_languages =
        multilingual_languages_for(preferences, edition, japanese_model_available(&options));
    options.quick_phrase_candidates =
        inputs.quick_phrase_candidates && preferences.mixed_input.quick_phrase;
    options.quick_phrase_frequency = preferences.mixed_input.quick_phrase_frequency;
    options.local_unicode = preferences.local_modes.unicode;
    options.local_date_time = preferences.local_modes.date_time;
    options.local_date_time_inline = preferences.local_modes.date_time_inline;
    options.local_date_time_menu = preferences.local_modes.date_time_menu;
    options.local_quick_phrase = preferences.local_modes.quick_phrase;
    options.local_emoji = preferences.local_modes.emoji;
    options.local_kaomoji = preferences.local_modes.kaomoji;
    options.local_super_jianpin = preferences.local_modes.super_jianpin;
    options.local_super_jianpin_slash = preferences.local_modes.super_jianpin_slash;
    options.local_temporary_english = preferences.local_modes.temporary_english;
    options.local_temporary_japanese = preferences.local_modes.temporary_japanese;
    options.local_expression = preferences.local_modes.expression;
    options.local_command = preferences.local_modes.command;
    options.local_mention = preferences.local_modes.mention;
    options.local_chaizi = chaizi_enabled(&preferences.local_modes);
    options.local_symbol = preferences.local_modes.symbol;
    options.local_shift_letter_entry = preferences.local_modes.shift_letter_entry;
    // 繁体输出开着时拆字行按繁体字形去重；改这个偏好同样会让 Engine 在空闲时重建。
    options.chaizi_traditional_output = preferences.traditional_chinese_output;
    // 先定下辅助码设置：插件表的戳要看当前方案的辅助码是否打开、选了哪个辅助码表包。
    let helpcode = helpcode_for_scheme(preferences, scheme);
    options.helpcode = helpcode.enabled;
    options.strict_quanpin_helpcode = helpcode.strict_filter;
    options.grid_helpcode = helpcode.grid;
    options.show_helpcode = helpcode.show_in_candidate_window;
    options.helpcode_schema = helpcode.schema.as_str().into();
    options.helpcode_trigger_key = helpcode.trigger_key.bytes().next();
    options.shuangpin_helpcode_modes = shuangpin_helpcode_modes(helpcode.modes);
    let tables = plugin_tables(&mut options);
    options.sentence_association = engine_sentence_association(
        &preferences.sentence_association,
        inputs.collocation_model.clone(),
    );
    // 引擎按宿主的每页候选数决定全长组要不要并入补全词；和交给 runtime 的值同源。
    let page_size = host_page_size(page_size_override.unwrap_or(preferences.candidate_page_size));
    options.first_page_rows = usize::from(page_size);
    // Unconditional, because `Runtime::demote_runner_up_readings` (`ordering::runner_up_order_pinned`) runs whether or not a model is attached: the host keeps only the leading whole-sentence readings on the first page and moves the rest behind the list. Asking for the rest only ever gives it more to choose from, and even with no model the engine's own pick among them is better than the one it makes when it searches without alternatives.
    options.sentence_alternatives = true;
    apply_local_mode_resource_gates(&mut options, edition);
    options.paired_punctuation = preferences.paired_punctuation;
    options.punctuation_lock = punctuation_lock_code(preferences.punctuation_lock);
    options.chinese_punctuation =
        engine_chinese_punctuation(preferences.chinese_punctuation, options.punctuation_lock);
    // 繁体输出开关一变，`corner_when_traditional` 解析出的样式也跟着变；两者都是偏好，都会在空闲时走到这里重建。
    apply_punctuation_marks(&mut options, preferences);
    (options, fallback, tables)
}
