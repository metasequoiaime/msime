//! The public option and snapshot values of `Session` (`include/metasequoia/session.h`). Shared by the session, the nine-key session, the host facade and the golden harness.

use std::path::PathBuf;

use crate::helpcode::SharedKeymap;
use crate::paths::RuntimePaths;
use crate::punctuation::PunctuationMarks;
use crate::types::{
    CandidateSource, CommandTableEntry, EnglishInputOptions, FrequencyAdjustmentOptions,
    FuzzyPinyinOptions, LocalInputMode, LocalModeOptions, MentionEntry, MixedExpressiveOptions,
    PluginCommand, QuickPhraseEntry, SchemeSet, SchemeType, SentenceAssociationOptions,
    ShuangpinCustomTable, ShuangpinHelpcodeModes, ShuangpinProfileKind, TextConversion, WordItem,
    WubiInputOptions, DEFAULT_FIRST_PAGE_ROWS,
};
use crate::vietnamese::{InputMethod as VietnameseInputMethod, ToneStyle as VietnameseToneStyle};

/// Everything a session is built with. `learning_undo` is gone with the feature.
#[derive(Debug, Clone, PartialEq)]
pub struct SessionOptions {
    pub paths: RuntimePaths,
    pub scheme: SchemeType,
    /// 会话允许运行的方案，缺省全部。`scheme` 和之后的 `switch_scheme` 都必须在其中；只为其中的方案构造 provider（见 [`SchemeSet`]）。
    pub enabled_schemes: SchemeSet,
    pub shuangpin_profile: ShuangpinProfileKind,
    /// `shuangpin_profile` 为 `Custom` 时的键位表。没有它或它不合法时，会话里有双拼就建不起来（`INVALID_CUSTOM_SHUANGPIN_PROFILE`），没有双拼就按小鹤；内置方案不读它。
    pub shuangpin_custom_profile: Option<ShuangpinCustomTable>,
    /// Shuangpin preedit shows the typed keys rather than the decoded quanpin.
    pub shuangpin_preedit_uses_raw: bool,
    /// 双拼预编辑显示原始按键（`shuangpin_preedit_uses_raw` 为真）时，按音节在按键之间插 `'`（自然码 `nimf` 显示为 `ni'mf`），不展开成全拼。`shuangpin_preedit_uses_raw` 为假时不读它。
    pub shuangpin_preedit_separated: bool,
    /// How the Vietnamese scheme spells marks: Telex letters or VNI digits.
    pub vietnamese_input_method: VietnameseInputMethod,
    /// Where the Vietnamese scheme puts the tone on `oa`, `oe` and `uy`.
    pub vietnamese_tone_style: VietnameseToneStyle,
    /// 韩语实体键盘布局，缺省两套式。
    pub korean_layout: crate::KoreanLayout,
    /// Where `msime-cantonese.db` is; empty when the host has none. Read only when Cantonese is activated, which fails without it.
    pub cantonese_dictionary: PathBuf,
    /// 独立粤语双拼入口强制按两键码解释，普通粤拼入口仍按现有规则自动识别。
    pub force_cantonese_shuangpin: bool,
    /// 粤拼候选上屏前经过的转换；`None` 照词库原样输出（繁体）。宿主在用户选了粤拼输出简体时传入繁转简，转换后同一读音段里字面相同的候选只留第一条。
    pub cantonese_output_conversion: Option<TextConversion>,
    /// Where `msime-zhuyin.db` is; empty when the host has none. Read only when Zhuyin is activated, which fails without it.
    pub zhuyin_dictionary: PathBuf,
    /// Where `msime-stroke.db` is; empty when the host has none. Read only when Stroke is activated, which fails without it.
    pub stroke_dictionary: PathBuf,
    /// `msime-japanese.dat` 的位置；为空时读资源目录里的那份。文件缺失时日文只给假名行。
    pub japanese_dictionary: PathBuf,
    pub helpcode_schema: String,
    /// 辅助码前导标点；None 保留现有 Shift 加字母。
    pub helpcode_trigger_key: Option<u8>,
    /// 宿主给的辅助码表；有它时直接装上它，不再按 `helpcode_schema` 读表（名字仍然要合法）。`Session::set_helpcode_table` 可以实时替换。
    pub helpcode_table: Option<SharedKeymap>,
    /// 内置辅助码表缺失时使用的随包资源根目录。
    pub helpcode_fallback_resources: Option<PathBuf>,
    /// 用户自己的辅助码表所在的根目录（宿主的状态根）：`custom/<stem>` 先读这里的 `helpcodes/custom`，没有时再读资源目录里的。只认绝对路径。
    pub custom_helpcode_root: Option<PathBuf>,
    /// `autocorrect_type` bits; 0 keeps the user's spelling. Either of transposition and neighbor also enables missing and extra letters, and on inputs of three or more complete syllables offers a sentence that reads one syllable as a typo. Committing the raw letters while a correction is offered turns correction off for that exact input.
    pub autocorrect_types: u32,
    pub helpcode: bool,
    /// 一码辅助码严格筛选，默认关闭以保持原有重排行为。
    pub strict_quanpin_helpcode: bool,
    /// 辅助码命中时原首选退到命中组末尾（偏好 `<族>_helpcode.demote_first`）；默认关闭，筛选和重排保持原有相对顺序。
    pub helpcode_demote_first: bool,
    /// 全拼组字后按反引号进入部件辅助段，用部件全拼筛当前候选（#11804）：拼音完整、光标在末尾、不在本地模式和专用英文里时，反引号记进输入串，后面的字母按部件全拼筛末字，退格可以删回去；上屏、学词和云候选只用反引号前的拼音。不依赖 `helpcode` 和辅助码表。默认关，关着时反引号照旧是标点。
    pub component_filter_backtick: bool,
    /// 双拼辅助码的触发方式（Windows `[helpcode]` 组的双拼专属键）；只在双拼方案下生效。
    pub shuangpin_helpcode_modes: ShuangpinHelpcodeModes,
    /// 十四／十八键组码后可以放下分隔符输入辅助码（[`crate::Session::grid_helpcode`]），默认关；还要 `helpcode` 开着、码表非空。
    pub grid_helpcode: bool,
    /// 全拼九键的精确拼写模式。
    pub precise_nine_key: bool,
    pub chinese_punctuation: bool,
    pub paired_punctuation: bool,
    /// 0 follows the mode, 1 forces Chinese, 2 forces ASCII.
    pub punctuation_lock: i32,
    /// 中文标点下引号键和方头括号键出哪一组字，缺省是弯引号、实心括号。
    pub punctuation_marks: PunctuationMarks,
    pub learning: bool,
    /// 回车（`Command::CommitRaw`）原样上屏时学英文词的总开关，缺省开。只开它时只学专用英文里打的词（参照实现的会话行为）；还要学别的原样上屏，再开 `learn_typed_spellings_on_enter`。方案集合不要求 `msime-english.db`（`SchemeSet::requires_english_dictionary`）、代次里也没有它时什么也不学。
    pub learn_english_on_enter: bool,
    /// 回车原样上屏时，专用英文之外也把上屏的字母学成英文词（msime 产品的策略，Windows `input.enter_learns_english_word`）：临时模式里原样上屏的字母（去掉入口字母；临时日文的词前面加 `R`），以及全拼、双拼里拼不成完整音节的拼音。九宫格组字（九键是数字，14 键是首选）、整句改字、生成文本的本地模式（计算、指令、名单）和网址都不学。要 `learn_english_on_enter` 也开着才生效。学不进去时上屏照旧，结果带 `ENGLISH_WORD_NOT_LEARNED` 诊断。缺省关：引擎库的回车只在专用英文里学词，msime 自己的宿主打开它。`Command::CommitRawWithoutLearning` 不受它影响。
    pub learn_typed_spellings_on_enter: bool,
    /// Hand back every whole-sentence reading instead of only the best. A host that sets this must reorder and crop them itself.
    pub sentence_alternatives: bool,
    /// 宿主的每页候选数（`candidate_page_size`）：全长组的精确同音词够这么多行就不再并入更长的补全词。0 到请求里会归一成 1。
    pub first_page_rows: usize,
    /// 只出单字：中文方案的候选去掉含汉字的词和整句、只留单个汉字（见 [`SchemeType::filters_to_single_characters`]），选一个字后剩下的拼写接着组字。
    pub single_character_only: bool,
    /// 移动光标后编辑光标后的部分（默认关）：全拼、双拼的组字光标停在中间时，光标前的原文固定为它当前的最佳转换，候选是光标后那段原文的候选，首选前面接上固定的部分；选中一条只消耗它的音节，固定部分和已选部分一起留到组字结束。规则见 `session/caret_edit.rs`。
    pub caret_edit_suffix: bool,
    pub fuzzy_pinyin: FuzzyPinyinOptions,
    pub frequency: FrequencyAdjustmentOptions,
    pub local_modes: LocalModeOptions,
    /// 候选混输总开关（Windows `utility.mixed_candidates`）：关掉后英文、emoji、颜文字、符号、日文混输行、行内日期时间和快捷短语都不再混进普通候选；各分成员（`english.mixed_candidates`、`expressive.*`、`local_modes.*`）原值保留，重新打开即恢复。本地模式本身（T、K、M 等）不受影响。
    pub mixed_candidates: bool,
    pub english: EnglishInputOptions,
    pub expressive: MixedExpressiveOptions,
    /// 日文混输（实验选项，默认关）：全拼、双拼组字时，整段输入像日文罗马字就混进一行日文转换（来源 `MixedJapanese`），见 `ImeSession::mixed_japanese_conversion`。需要会话带日文（`enabled_schemes` 含 `JapaneseRomaji`）和日文模型；开着时建会话就在后台预热模型。
    pub japanese_mixing: bool,
    /// 连续多语言输入所选的语言；默认空集合关闭，少于两种不生成混合行。
    pub multilingual_languages: Vec<crate::multilingual::Language>,
    pub wubi: WubiInputOptions,
    /// Learn word sequences and pick pairs; also needs `learning`.
    pub personal_context: bool,
    /// 上屏后联想；独立于整句候选，默认关闭。
    pub next_word_prediction: bool,
    pub sentence_association: SentenceAssociationOptions,
    /// Committed text the neural sentence models condition on; `Session::set_rescoring_context` updates it live.
    pub rescoring_context: String,
    /// The `/` mode's commands beyond the built-in ones; `Session::set_command_table` replaces it live.
    pub command_table: Vec<CommandTableEntry>,
    /// 脚本插件在 `/` 模式里的指令（只在桌面非空）；`Session::set_plugin_commands` 可以实时替换。
    pub plugin_commands: Vec<PluginCommand>,
    /// The `@` mode's names and places; `Session::set_mention_entries` replaces it live.
    pub mention_entries: Vec<MentionEntry>,
    /// K 模式在数据库行之后追加的宿主短语；`Session::set_quick_phrase_table` 可以实时替换。
    pub quick_phrase_table: Vec<QuickPhraseEntry>,
    /// 普通候选是否追加编码匹配的快捷短语。仅 macOS 桌面宿主打开；其他宿主保留独立 K 模式。
    pub quick_phrase_candidates: bool,
    /// 快捷短语参与调频：追加进普通候选的整组短语有自己的槽位（`quick_phrase_slots` 日志表），越过它选普通候选让整组后退（最多退到首页末位），选中组内短语让整组前移。关掉时组固定在默认位置（首页最后几格，普通候选不满一页时接在它们之后，见 `default_quick_phrase_slot`），槽位记录保留但不读。
    pub quick_phrase_frequency: bool,
    /// 用户选择把混输的快捷短语组放在普通候选最前面。
    pub quick_phrase_first: bool,
    /// 宿主会把候选转成繁体输出：拆字（`C`）行按转换后的字形去重，免得一屏出现两个相同的繁体字。
    pub chaizi_traditional_output: bool,
}

impl SessionOptions {
    /// 引擎库唯一的一套默认值，建在给定路径上。大部分沿用参照实现（session.h:12-54）：全拼、小鹤、学习开、个人上下文开、中文标点和成对标点开、频率按 `FrequencyAdjustmentOptions::default()`，回车只在专用英文里学英文词（`learn_typed_spellings_on_enter` 关）。与参照实现不同的只有辅助码：默认关，表名默认 `wubi86`。随仓库的七张辅助码表里只有 `wubi86` 写明了来源与许可（`resources/helpcodes/NOTICE-wubi86.md`），参照实现默认的 `lantian` 和产品默认的 `ziranma` 都没有再分发授权（`resources/helpcodes/NOTICE.md`），引擎库默认不读它们；要辅助码的嵌入方自己打开并选表。
    ///
    /// 产品不靠这套默认值：host 门面（`host::options::session_options`）逐字段给出产品取值，golden 基准在 `tests/golden_support` 里按参照实现补回辅助码。
    pub fn new(paths: RuntimePaths) -> Self {
        Self {
            paths,
            scheme: SchemeType::Quanpin,
            enabled_schemes: SchemeSet::ALL,
            shuangpin_profile: ShuangpinProfileKind::Xiaohe,
            shuangpin_custom_profile: None,
            shuangpin_preedit_uses_raw: true,
            shuangpin_preedit_separated: false,
            vietnamese_input_method: VietnameseInputMethod::Telex,
            vietnamese_tone_style: VietnameseToneStyle::Modern,
            korean_layout: crate::KoreanLayout::Dubeolsik,
            cantonese_dictionary: PathBuf::new(),
            force_cantonese_shuangpin: false,
            cantonese_output_conversion: None,
            zhuyin_dictionary: PathBuf::new(),
            stroke_dictionary: PathBuf::new(),
            japanese_dictionary: PathBuf::new(),
            helpcode_schema: "wubi86".to_owned(),
            helpcode_trigger_key: None,
            helpcode_table: None,
            helpcode_fallback_resources: None,
            custom_helpcode_root: None,
            autocorrect_types: 0,
            helpcode: false,
            strict_quanpin_helpcode: false,
            helpcode_demote_first: false,
            component_filter_backtick: false,
            shuangpin_helpcode_modes: ShuangpinHelpcodeModes::default(),
            grid_helpcode: false,
            precise_nine_key: false,
            chinese_punctuation: true,
            paired_punctuation: true,
            punctuation_lock: 0,
            punctuation_marks: PunctuationMarks::default(),
            learning: true,
            learn_english_on_enter: true,
            learn_typed_spellings_on_enter: false,
            sentence_alternatives: false,
            first_page_rows: DEFAULT_FIRST_PAGE_ROWS,
            single_character_only: false,
            caret_edit_suffix: false,
            fuzzy_pinyin: FuzzyPinyinOptions::default(),
            frequency: FrequencyAdjustmentOptions::default(),
            local_modes: LocalModeOptions::default(),
            mixed_candidates: true,
            english: EnglishInputOptions::default(),
            expressive: MixedExpressiveOptions::default(),
            japanese_mixing: false,
            multilingual_languages: Vec::new(),
            wubi: WubiInputOptions::default(),
            personal_context: true,
            next_word_prediction: false,
            sentence_association: SentenceAssociationOptions::default(),
            rescoring_context: String::new(),
            command_table: Vec::new(),
            plugin_commands: Vec::new(),
            mention_entries: Vec::new(),
            quick_phrase_table: Vec::new(),
            quick_phrase_candidates: false,
            quick_phrase_frequency: true,
            quick_phrase_first: false,
            chaizi_traditional_output: false,
        }
    }
}

/// 显式辅助码前导键（`SessionOptions::helpcode_trigger_key`）在组字里的显示位置。前导键只是会话里的状态，不进 `editing_text`，宿主画按键原文时按这里把它插回去，用户才看得见自己已经进了辅助码（#10731）。
#[derive(Debug, Clone, Copy, PartialEq, Eq, serde::Serialize)]
pub struct HelpcodeTrigger {
    /// 前导键本身，ASCII 标点。
    pub key: char,
    /// 插在 `editing_text` 的第几个字节之前；后面是已经输入的辅助码（0 或 1 位）。
    pub position: usize,
}

/// A value copy of the composition; safe to hand to another thread. `candidate_sources`, `candidate_annotations` and `candidate_answers_key` are aligned with `candidates`.
#[derive(Debug, Clone, PartialEq, Default)]
pub struct SessionSnapshot {
    /// 非组字的上屏后联想，只接受显式选择，不由空格、回车或失焦提交。
    pub prediction: bool,
    pub scheme: SchemeType,
    pub local_mode: LocalInputMode,
    /// The non-letter characters `character` takes in this state: the active local mode's `spelling_symbols` (拆字按光标处列出部件分隔符 `'` 和微软双拼的韵母 `;`), or while nothing is composed the keys that open the `/` and `@` modes. A host or runtime that would send one of these as punctuation sends it as a character instead.
    pub spelling_symbols: String,
    pub preedit: String,
    pub raw_segmentation: String,
    pub normalized_segmentation: String,
    pub candidates: Vec<WordItem>,
    pub dedicated_english: bool,
    /// The ASCII source text; `caret_position` is a byte offset into it.
    pub editing_text: String,
    pub caret_position: usize,
    /// 前导键在等辅助码（还没输或只输了一位）时它在 `editing_text` 里的位置，否则为 `None`。显示快照的 `preedit` 已经把它紧挨着插在辅助码前面（`ni;`、全拼 `ni';F`），只插不删；`editing_text` 和光标不含它，前导键只在光标位于末尾时生效，所以光标总在它后面。
    pub helpcode_trigger: Option<HelpcodeTrigger>,
    pub nine_key_spellings: Vec<String>,
    /// 九键组字时的读音行：首选候选覆盖的数字显示成它的拼音，其余数字接着按音节切出拼音（`xi'an`、`yi'c`），全拼网格上切不开的那一键显示成这个键上的一个字母（`ni'hao's's`）。全拼九键在拼音组字期间非空、不含数字，去掉 `'` 后一位对一个已按的键：首选是英文词时是这个词的字母，首选给不出读音（模糊音行、emoji、日期时间行）或没有候选时是已按的键切出的拼写，数字全部锁定时是锁定的拼写。双拼网格切不成对的数字仍原样显示，首选给不出读音时为空；英文专用模式为空。只用于显示，`preedit` 仍是数字。
    pub nine_key_reading: String,
    /// 九宫格候选只留单字（`set_nine_key_filter`）。
    pub nine_key_single_character: bool,
    /// 九宫格候选按笔画筛选时所选的笔顺前缀（`hspnz`），否则为空。
    pub nine_key_strokes: String,
    /// 这次组字能用网格辅助码（[`crate::Session::grid_helpcode`]）：十四／十八键拼音组码、开关和码表都在。
    pub grid_helpcode_available: bool,
    /// 放下分隔符后宿主画在读音后面的辅助码，如 `|Q[ER]`；没有分隔符时为空。不进预编辑，不上屏。
    pub grid_helpcode_display: String,
    /// 至少有一槽辅助码、候选是筛过的：宿主和 runtime 不能再跨行重排。只有分隔符时为假。
    pub grid_helpcode_constrained: bool,
    /// The candidates came from the wubi mixed-pinyin fallback, not the wubi table.
    pub answered_by_pinyin_fallback: bool,
    pub wubi_unique_four_code: bool,
    pub shuangpin_profile: String,
    pub candidate_sources: Vec<CandidateSource>,
    /// 当前唯一的连续混合行所携带的语言边界；没有该行时为空，不随普通候选重排而错位。
    pub multilingual_conversion: Option<crate::multilingual::Conversion>,
    /// Helpcodes or correction hints.
    pub candidate_annotations: Vec<String>,
    /// Whether each candidate answers the whole key rather than a prefix of it or a completion past it.
    pub candidate_answers_key: Vec<bool>,
    /// 与 `candidates` 同序：九宫格标出的窄裁决点（`ordering::CONTEST_*`），runtime 的键盘模型只在首行带标记时于同种标记的行之间改首选。一行都没有标记时为空。
    pub candidate_contest: Vec<u8>,
    /// The scheme's openable candidate list is showing (the Korean Hanja list). Hosts read this instead of inferring it from the scheme and a non-empty list.
    pub candidate_list_open: bool,
    /// 整句改字时改好的整句，否则为空。宿主在它非空时把它画在行内代替拼音。
    pub conversion: String,
    /// 整句改字的光标和光标处那一段，按 `conversion` 的字（Unicode 标量）计：光标在第 `.0` 个字之前，`.0..1` 是候选所替换的那一段；光标在句末时两者都等于字数。不在改字时为 `(0, 0)`。
    pub conversion_focus: (usize, usize),
    /// 光标后编辑（`SessionOptions::caret_edit_suffix`）正在生效：候选是光标后那段的，首选前面接着 `caret_edit_prefix`。宿主据此显示模式提示。
    pub caret_edit_suffix: bool,
    /// 光标后编辑里首选前面固定的那段文字（已经交出去的部分加上光标前那段的最佳转换）。`candidates` 仍是光标后那段的行，首选显示为这段文字接上 `candidates[0].word`，宿主可以把这几个字画淡；选中首选时上屏的是光标前那段的转换接上这一行。模式不生效时为空。
    pub caret_edit_prefix: String,
}
