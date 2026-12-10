// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

//! 水杉输入法引擎的 C ABI：把核心层 `msime_engine::Session` 包成带版本的 C 函数，符号一律以 `msime_engine_` 开头，头文件是 cbindgen 生成并提交的 `include/msime_engine.h`。
//!
//! 设计与取舍见 `.agents/notes/implemented/architecture/2026-10-29-engine-capi.md`，给 C 采用方的用法（生命周期、按键路由、线程、内存、要带的数据文件、许可证）见 crate 的 README。这里只包核心层，不包 `host` 门面，也不扩展 host-api。

// 工作区禁止 unsafe；这个 crate 就是 C 采用方链接的边界，收进来的每个指针、长度和句柄都是编译器查不到的约定。豁免写在这里而不是退出工作区的 lint 表，和其他 FFI crate 一样，免得以后工作区加的 lint 悄悄漏掉这里。
#![allow(unsafe_code)]
// 类型名与 C 头文件里的一致（`msime_engine_str`），cbindgen 原样导出。
#![allow(non_camel_case_types)]

mod abi;
mod build_info;
mod candidate_gloss;
mod dictionary_hans;
mod dictionary_hans_lookup;
mod dictionary_mutation;
mod dictionary_read;
mod dictionary_request;
mod dictionary_state;
mod e2e;
mod emoji_catalog;
mod english_completions;
mod gloss_breakdown;
mod gloss_lookup;
mod handwriting;
mod host_support;
mod input;
mod learned_translation;
mod library;
mod online;
mod options;
mod pronunciation;
mod pronunciation_lookup;
mod rerank;
mod script_health;
mod script_validation;
mod scripts;
mod session;
mod spool;
mod support;
mod tables;
#[cfg(test)]
mod tests;
mod wubi_codes;

pub use abi::{
    msime_engine_candidate, msime_engine_dictionary_writer, msime_engine_field, msime_engine_input,
    msime_engine_input_candidate_data, msime_engine_input_result, msime_engine_input_view_data,
    msime_engine_key_event, msime_engine_lease, msime_engine_paths, msime_engine_result,
    msime_engine_script_storage, msime_engine_settled_result, msime_engine_state,
    msime_engine_storage_read, msime_engine_storage_write, msime_engine_str,
};
pub use build_info::*;
pub use candidate_gloss::*;
pub use dictionary_hans::*;
pub use dictionary_hans_lookup::*;
pub use dictionary_mutation::*;
pub use dictionary_read::*;
pub use dictionary_request::*;
pub use dictionary_state::*;
pub use e2e::*;
pub use emoji_catalog::*;
pub use english_completions::*;
pub use gloss_breakdown::*;
pub use gloss_lookup::*;
pub use pronunciation::*;
pub use pronunciation_lookup::*;
// ABI 1.2 的八个模块由各自的工作包填进函数（文件头写着是哪个包）；填之前模块是空的，空模块的 glob 导出会被 rustc 报成 unused import，所以每一行都允许它。填进函数之后这个 allow 不再起作用，也不必删。
pub use handwriting::*;
#[allow(unused_imports)]
pub use host_support::*;
#[allow(unused_imports)]
pub use input::*;
pub use learned_translation::*;
pub use library::*;
#[allow(unused_imports)]
pub use online::*;
#[allow(unused_imports)]
pub use rerank::*;
pub use script_health::*;
pub use script_validation::*;
#[allow(unused_imports)]
pub use scripts::*;
pub use session::*;
#[allow(unused_imports)]
pub use spool::*;
#[allow(unused_imports)]
pub use support::*;
#[allow(unused_imports)]
pub use tables::*;
pub use wubi_codes::*;

// ---- 版本 ----

/// ABI 主版本。同一个主版本内只追加函数、常量和结构体尾部的字段，不改已有的含义；Linux 的 SONAME 带的就是它（`libmsime_engine.so.1`）。
pub const MSIME_ENGINE_ABI_MAJOR: u32 = 1;
/// ABI 次版本，每次追加加一。调用方可以按 `msime_engine_abi_version()` 判断运行时的库有没有某个后加的函数。
pub const MSIME_ENGINE_ABI_MINOR: u32 = 29;

// ---- 返回码 ----
//
// 除了 `msime_engine_abi_version`、`msime_engine_version`、`msime_engine_last_error` 和 `msime_engine_string_free`，每个函数都返回 `int32_t` 状态码。非零时 `msime_engine_last_error()` 给出说明文字。编号冻结，只追加；1、2、3、6 与引擎的 `ErrorCode` 共用一个空间。

/// 成功。
pub const MSIME_ENGINE_OK: i32 = 0;
/// 参数不合法：选项 JSON 有未知键或取值不对、索引越界、不是 UTF-8、`struct_size` 比 1.0 的布局还小等。
pub const MSIME_ENGINE_INVALID_ARGUMENT: i32 = 1;
/// 引擎没能完成操作（例如换到一个没有词库的方案）。
pub const MSIME_ENGINE_FAILED: i32 = 2;
/// SQLite 或文件系统出错。
pub const MSIME_ENGINE_STORAGE: i32 = 3;
/// 这个库不认识的选项编号、模型种类或标志位。
pub const MSIME_ENGINE_UNSUPPORTED: i32 = 4;
/// 传入的 `revision` 不是会话当前的候选修订号：候选已经变了，先重新 `msime_engine_state_get`。
pub const MSIME_ENGINE_STALE: i32 = 5;
/// 会话正被另一个线程调用（同一会话的调用不能并发），或者词库正被别的会话、别的进程占着（维护要等所有会话关掉）。什么也没做，稍后重试。
pub const MSIME_ENGINE_BUSY: i32 = 6;
/// 之前的某次调用在库里 panic 了，会话已作废，只能 `msime_engine_session_free`。进程级函数 panic 时也返回它，但不作废任何东西。
pub const MSIME_ENGINE_PANIC: i32 = 7;
/// 必需的指针参数是 NULL。
pub const MSIME_ENGINE_NULL: i32 = 8;
/// ABI 1.2 起：输入句柄（`msime_engine_input`）绑定创建它的线程，从别的线程调用它的任何函数（包括 `msime_engine_input_free`）都返回这个码，句柄原样不动。
pub const MSIME_ENGINE_WRONG_THREAD: i32 = 9;

const _: () = {
    use msime_engine::ErrorCode;
    assert!(ErrorCode::InvalidArgument.value() == MSIME_ENGINE_INVALID_ARGUMENT as u32);
    assert!(ErrorCode::Failed.value() == MSIME_ENGINE_FAILED as u32);
    assert!(ErrorCode::Storage.value() == MSIME_ENGINE_STORAGE as u32);
    assert!(ErrorCode::Busy.value() == MSIME_ENGINE_BUSY as u32);
};

// ---- 方案（`SchemeType` 的序号，冻结） ----

pub const MSIME_ENGINE_SCHEME_QUANPIN: u32 = 0;
pub const MSIME_ENGINE_SCHEME_SHUANGPIN: u32 = 1;
pub const MSIME_ENGINE_SCHEME_WUBI: u32 = 2;
pub const MSIME_ENGINE_SCHEME_JAPANESE: u32 = 3;
pub const MSIME_ENGINE_SCHEME_KOREAN: u32 = 4;
pub const MSIME_ENGINE_SCHEME_CANTONESE: u32 = 5;
pub const MSIME_ENGINE_SCHEME_ZHUYIN: u32 = 6;
pub const MSIME_ENGINE_SCHEME_VIETNAMESE: u32 = 7;
pub const MSIME_ENGINE_SCHEME_TIBETAN: u32 = 8;
pub const MSIME_ENGINE_SCHEME_STROKE: u32 = 9;

// ---- 命令（核心层 `Command` 的序号，冻结；与 host-api 的命令编号不同） ----

pub const MSIME_ENGINE_COMMAND_BACKSPACE: u32 = 0;
/// 上屏首选（引擎顺序的第 0 行）。宿主自己高亮了别的行时用 `msime_engine_select`。
pub const MSIME_ENGINE_COMMAND_COMMIT_CANDIDATE: u32 = 1;
/// 上屏按键原文（回车）。专用英文里打的词学进英文词库；选项 `english.learn_typed_spellings_on_enter` 打开时，临时英文的字母和拼不成音节的拼音也学。
pub const MSIME_ENGINE_COMMAND_COMMIT_RAW: u32 = 2;
/// 丢弃组字（Esc）。越南文和藏文的第一次只把显示切回按键原文，再发一次才丢弃；开着可打开的候选列表（韩文汉字）时第一次只关列表。
pub const MSIME_ENGINE_COMMAND_CANCEL: u32 = 3;
pub const MSIME_ENGINE_COMMAND_MOVE_LEFT: u32 = 4;
pub const MSIME_ENGINE_COMMAND_MOVE_RIGHT: u32 = 5;
pub const MSIME_ENGINE_COMMAND_MOVE_HOME: u32 = 6;
pub const MSIME_ENGINE_COMMAND_MOVE_END: u32 = 7;
pub const MSIME_ENGINE_COMMAND_DELETE_FORWARD: u32 = 8;
/// 只用于日文：切换假名写法。
pub const MSIME_ENGINE_COMMAND_CYCLE_KANA_VARIANT: u32 = 9;
/// 只用于日文：上屏假名读音。
pub const MSIME_ENGINE_COMMAND_COMMIT_READING: u32 = 10;
/// 打开或关闭当前方案可打开的候选列表：韩文当前音节的汉字、注音整句的其他转换。
pub const MSIME_ENGINE_COMMAND_OPEN_CANDIDATE_LIST: u32 = 11;
/// 整句改字的光标左移一个字；进不了改字时与 `MOVE_LEFT` 相同。
pub const MSIME_ENGINE_COMMAND_CONVERSION_LEFT: u32 = 12;
/// 整句改字的光标右移一个字；不在改字里时与 `MOVE_RIGHT` 相同。
pub const MSIME_ENGINE_COMMAND_CONVERSION_RIGHT: u32 = 13;
/// ABI 1.1 起：与 `COMMIT_RAW` 上屏同样的原文，但不学英文词（例如宿主的 Shift+回车）。1.0 的库对它返回 `MSIME_ENGINE_UNSUPPORTED`。
pub const MSIME_ENGINE_COMMAND_COMMIT_RAW_WITHOUT_LEARNING: u32 = 14;

// ---- 候选来源（`CandidateSource` 的序号，冻结） ----
//
// 不进 ABI 的能力（云与 AI 候选、插件、联系人、多语言）的来源也保留编号，这个 ABI 不会产生它们；10 从未发布过。

pub const MSIME_ENGINE_SOURCE_DATABASE: u32 = 0;
pub const MSIME_ENGINE_SOURCE_USER_DATABASE: u32 = 1;
pub const MSIME_ENGINE_SOURCE_CLOUD_SUGGESTION: u32 = 2;
pub const MSIME_ENGINE_SOURCE_AI_SUGGESTION: u32 = 3;
pub const MSIME_ENGINE_SOURCE_ENGLISH_DICTIONARY: u32 = 4;
pub const MSIME_ENGINE_SOURCE_QUICK_PHRASE: u32 = 5;
/// emoji 行，也用于打拼音出符号的符号行：选中时整段上屏，不学习。
pub const MSIME_ENGINE_SOURCE_EMOJI: u32 = 6;
pub const MSIME_ENGINE_SOURCE_KAOMOJI: u32 = 7;
/// 词格解出的整句。
pub const MSIME_ENGINE_SOURCE_GENERATED: u32 = 8;
/// 解码器给不出词时的原文或兜底行。
pub const MSIME_ENGINE_SOURCE_FALLBACK: u32 = 9;
pub const MSIME_ENGINE_SOURCE_NEURAL_KEYBOARD: u32 = 11;
pub const MSIME_ENGINE_SOURCE_AI_PENDING: u32 = 12;
pub const MSIME_ENGINE_SOURCE_MIXED_JAPANESE: u32 = 13;
pub const MSIME_ENGINE_SOURCE_PLUGIN: u32 = 14;
pub const MSIME_ENGINE_SOURCE_CLOUD_PENDING: u32 = 15;
pub const MSIME_ENGINE_SOURCE_CONTACT: u32 = 16;
pub const MSIME_ENGINE_SOURCE_COLLOCATION: u32 = 17;
pub const MSIME_ENGINE_SOURCE_MULTILINGUAL: u32 = 18;

// ---- 本地模式（`msime_engine_state::local_mode`，冻结） ----

pub const MSIME_ENGINE_LOCAL_MODE_NONE: u32 = 0;
pub const MSIME_ENGINE_LOCAL_MODE_UNICODE: u32 = 1;
pub const MSIME_ENGINE_LOCAL_MODE_DATE_TIME: u32 = 2;
pub const MSIME_ENGINE_LOCAL_MODE_QUICK_PHRASE: u32 = 3;
pub const MSIME_ENGINE_LOCAL_MODE_EMOJI: u32 = 4;
pub const MSIME_ENGINE_LOCAL_MODE_KAOMOJI: u32 = 5;
pub const MSIME_ENGINE_LOCAL_MODE_SUPER_JIANPIN: u32 = 6;
pub const MSIME_ENGINE_LOCAL_MODE_TEMPORARY_ENGLISH: u32 = 7;
pub const MSIME_ENGINE_LOCAL_MODE_TEMPORARY_JAPANESE: u32 = 8;
pub const MSIME_ENGINE_LOCAL_MODE_EXPRESSION: u32 = 9;
pub const MSIME_ENGINE_LOCAL_MODE_COMMAND: u32 = 10;
pub const MSIME_ENGINE_LOCAL_MODE_MENTION: u32 = 11;
pub const MSIME_ENGINE_LOCAL_MODE_URL: u32 = 12;
pub const MSIME_ENGINE_LOCAL_MODE_CHAIZI: u32 = 13;
pub const MSIME_ENGINE_LOCAL_MODE_SYMBOL: u32 = 14;

// ---- 标志位 ----

/// `msime_engine_key_char` 的 `flags`：这是单独按下的 Shift 加字母（大写字母开本地模式的入口）。
pub const MSIME_ENGINE_KEY_SHIFT_ONLY: u32 = 1 << 0;

/// `msime_engine_state::flags`：候选是上屏后的联想，只接受显式选择，空格、回车不上屏它们。
pub const MSIME_ENGINE_STATE_PREDICTION: u32 = 1 << 0;
/// `msime_engine_state::flags`：专用英文模式开着。
pub const MSIME_ENGINE_STATE_DEDICATED_ENGLISH: u32 = 1 << 1;
/// `msime_engine_state::flags`：方案可打开的候选列表（韩文汉字）正开着。
pub const MSIME_ENGINE_STATE_CANDIDATE_LIST_OPEN: u32 = 1 << 2;
/// `msime_engine_state::flags`：此刻的 `'` 是分隔符（单位与目标之间、`/fy` 的词之间），要按字符交给 `msime_engine_key_char`，不能当标点结束组字。
pub const MSIME_ENGINE_STATE_TAKES_SEPARATOR: u32 = 1 << 3;

/// `msime_engine_candidate::flags`：按模糊音读出的行。
pub const MSIME_ENGINE_CANDIDATE_FUZZY: u32 = 1 << 0;
/// `msime_engine_candidate::flags`：这一行回答的是整段输入，不是它的前缀或更长的补全。
pub const MSIME_ENGINE_CANDIDATE_ANSWERS_KEY: u32 = 1 << 1;
/// `msime_engine_candidate::flags`：整句联想解出的整句。
pub const MSIME_ENGINE_CANDIDATE_SENTENCE: u32 = 1 << 2;

/// `msime_engine_select_edge` 的 `edge`：上屏这一行的第一个汉字。
pub const MSIME_ENGINE_EDGE_FIRST_HAN: u32 = 0;
/// `msime_engine_select_edge` 的 `edge`：上屏这一行的最后一个汉字。
pub const MSIME_ENGINE_EDGE_LAST_HAN: u32 = 1;

/// `msime_engine_flush_learning` 的 `flags`：写完之后停掉后台写线程并等它结束。卸载库或退出进程前用；之后会话照常可用，下一次学习重新起线程。
pub const MSIME_ENGINE_FLUSH_STOP_THREAD: u32 = 1 << 0;

/// `msime_engine_user_dict_list` 的 `flags`：同时列出随包多字词被学习或编辑过的拼音权重。
pub const MSIME_ENGINE_USER_DICT_INCLUDE_LEARNED: u32 = 1 << 0;

/// `msime_engine_preload_model` 的 `kind`：`msime-japanese.dat`。
pub const MSIME_ENGINE_MODEL_JAPANESE: u32 = 1;

/// `msime_engine_set_caret` 的 `caret_byte` 取这个值（或任何负数）时光标回到末尾。
pub const MSIME_ENGINE_CARET_END: i64 = -1;

// ---- 会话选项编号（`msime_engine_set_int` / `msime_engine_set_string`） ----

/// 整数：中文标点开关，0 或 1。
pub const MSIME_ENGINE_OPTION_CHINESE_PUNCT: u32 = 1;
/// 整数：成对标点开关，0 或 1。
pub const MSIME_ENGINE_OPTION_PAIRED_PUNCT: u32 = 2;
/// 整数：标点锁，0 跟随模式、1 强制中文、2 强制 ASCII。
pub const MSIME_ENGINE_OPTION_PUNCT_LOCK: u32 = 3;
/// 整数：专用英文模式，0 或 1；只在模式真的改变时丢弃组字。
pub const MSIME_ENGINE_OPTION_DEDICATED_ENGLISH: u32 = 4;
/// 整数：辅助码开关（全拼和双拼一起），0 或 1。
pub const MSIME_ENGINE_OPTION_HELPCODE_ENABLED: u32 = 5;
/// 字符串：辅助码表名，例如 `wubi86`；读不到表时 `MSIME_ENGINE_FAILED`。
pub const MSIME_ENGINE_OPTION_HELPCODE_SCHEMA: u32 = 6;
/// 整数：个人上下文学习（词序与搭配），0 或 1；关掉时也结束当前上下文。
pub const MSIME_ENGINE_OPTION_PERSONAL_CONTEXT: u32 = 7;
/// 整数：宿主的即时隐私门禁，0 时清掉上屏后联想、之后不再给出，选项 `next_word_prediction` 本身不变。
pub const MSIME_ENGINE_OPTION_PREDICTION_ALLOWED: u32 = 8;
/// 整数：宿主每页的候选数（1 到 255）；决定全长组的同音词够多少行就不再并入更长的补全词。
pub const MSIME_ENGINE_OPTION_FIRST_PAGE_ROWS: u32 = 9;
/// 字符串：整句模型参照的已上屏文字（只看最后 64 个字），宿主在光标前文字变化时交来。
pub const MSIME_ENGINE_OPTION_RESCORING_CONTEXT: u32 = 10;
/// 整数，ABI 1.1 起：调频方式，`MSIME_ENGINE_FREQUENCY_*`，与选项 `frequency.mode` 相同。从下一次选择起按新方式学，已经学下的排序照旧生效，眼前的候选不重排。
pub const MSIME_ENGINE_OPTION_FREQUENCY_MODE: u32 = 11;
/// 整数，ABI 1.1 起：同一个词要被选中几次才挪位（1 到 10），与选项 `frequency.trigger_count` 相同。
pub const MSIME_ENGINE_OPTION_FREQUENCY_TRIGGER_COUNT: u32 = 12;
/// 整数，ABI 1.1 起：`MSIME_ENGINE_FREQUENCY_LINEAR` 每次前移几位（1 到 10），与选项 `frequency.linear_step` 相同。
pub const MSIME_ENGINE_OPTION_FREQUENCY_LINEAR_STEP: u32 = 13;
/// 整数，ABI 1.1 起：五笔拼音混输（码表没有时按全拼出字），0 或 1，与选项 `wubi.mixed_pinyin` 相同；五笔组字中切换时立即按新设置重查候选。
pub const MSIME_ENGINE_OPTION_WUBI_MIXED_PINYIN: u32 = 14;

// ---- 调频方式（`MSIME_ENGINE_OPTION_FREQUENCY_MODE` 的取值，ABI 1.1 起，冻结） ----

/// 不调频：选词不改变以后的排序（缺省）。
pub const MSIME_ENGINE_FREQUENCY_DISABLED: u32 = 0;
/// 选中的词直接排到首位。
pub const MSIME_ENGINE_FREQUENCY_PIN: u32 = 1;
/// 选中的词挪到原位置的一半处：下标 n 挪到 n/2（下标从 0 数）。
pub const MSIME_ENGINE_FREQUENCY_HALVE: u32 = 2;
/// 选中的词前移 `linear_step` 位。
pub const MSIME_ENGINE_FREQUENCY_LINEAR: u32 = 3;
/// 选中的词前移一位；下标大于 4 的直接挪到下标 4（第 5 位）。
pub const MSIME_ENGINE_FREQUENCY_PROMOTE: u32 = 4;

// ======== ABI 1.2：输入句柄与进程级支撑（函数清单与约定见 README 的「ABI 1.2」一节） ========
//
// 这一组的编号跟着宿主层 `crates/host-api/include/msime_client.h` 的同名概念走，引用的行号就是对应的 `msime_client_*` 契约；与上面 v1 核心层会话的编号是两套，互不通用（例如 `MSIME_ENGINE_INPUT_COMMAND_*` 不是 `MSIME_ENGINE_COMMAND_*`）。编号冻结，只追加。

// ---- 按键种类（`msime_engine_key_event::kind`） ----

/// 字符键，同 `msime_client_character`（msime_client.h:927）：`codepoint` 是 Unicode 标量，`modifiers` 可带 `MSIME_ENGINE_INPUT_KEY_SHIFT`。
pub const MSIME_ENGINE_INPUT_KEY_CHAR: u32 = 0;
/// 标点键，同 `msime_client_punctuation`（msime_client.h:935）；`context_before` 非零时同 `msime_client_punctuation_with_context`（msime_client.h:939），是光标前的那个 Unicode 标量。
pub const MSIME_ENGINE_INPUT_KEY_PUNCT: u32 = 1;
/// 结束高亮的组字后原样上屏 ASCII 标点，同 `msime_client_punctuation_ascii`（msime_client.h:951）。
pub const MSIME_ENGINE_INPUT_KEY_PUNCT_ASCII: u32 = 2;
/// 一次物理按下，开启生命周期的新一轮，同 `msime_client_key`（msime_client.h:1340，位布局见 :1322）：`press` 是按键类别 `MSIME_ENGINE_KEY_CLASS_*` 与 `MSIME_ENGINE_PRESS_*` 位的组合，`codepoint` 不用。FEEDBACK 下的打字特效写进结果的 `typing_effect`，按键音写进 `sound_cue`。
pub const MSIME_ENGINE_INPUT_KEY_PRESS: u32 = 3;
/// 触屏 26 键带落点的一键，同 `msime_client_touch_character`（msime_client.h:931）：`geometry_id` 是 `msime_engine_input_set_key_geometry` 注册的那份几何，`x`、`y` 是按下点。
pub const MSIME_ENGINE_INPUT_KEY_TOUCH: u32 = 4;

/// `msime_engine_key_event::modifiers`：Shift，同 `msime_client_character` 的 `shift`。
pub const MSIME_ENGINE_INPUT_KEY_SHIFT: u32 = 1 << 0;

/// `msime_engine_key_event::press` 的低 7 位：按键类别，同 `msime_client_key_sound` 的类别（msime_client.h:1305-1306）。其余键。
pub const MSIME_ENGINE_KEY_CLASS_OTHER: u32 = 0;
/// 空格。
pub const MSIME_ENGINE_KEY_CLASS_SPACE: u32 = 1;
/// 回车。
pub const MSIME_ENGINE_KEY_CLASS_ENTER: u32 = 2;
/// 退格。
pub const MSIME_ENGINE_KEY_CLASS_BACKSPACE: u32 = 3;
/// `press` 里按键类别所占的位。
pub const MSIME_ENGINE_PRESS_CLASS_MASK: u32 = 0x7F;
/// 指针点选或翻页：开启新的一轮，不出声、不计连击，同 `MSIME_KEY_POINTER`（msime_client.h:1328）。
pub const MSIME_ENGINE_PRESS_POINTER: u32 = 0x80;
/// 按住不放的自动重复：画但不计连击，同 `MSIME_KEY_REPEAT`。
pub const MSIME_ENGINE_PRESS_REPEAT: u32 = 0x100;
/// 交给应用的键：不开新的一轮，同 `MSIME_KEY_PASSTHROUGH`。
pub const MSIME_ENGINE_PRESS_PASSTHROUGH: u32 = 0x400;

// ---- 输入命令（`msime_engine_input_command`，编号同 msime_client.h:961-982 的 `MsimeCommand`） ----

pub const MSIME_ENGINE_INPUT_COMMAND_BACKSPACE: u32 = 0;
/// 上屏高亮的候选。
pub const MSIME_ENGINE_INPUT_COMMAND_COMMIT_CANDIDATE: u32 = 1;
pub const MSIME_ENGINE_INPUT_COMMAND_COMMIT_RAW: u32 = 2;
pub const MSIME_ENGINE_INPUT_COMMAND_CANCEL: u32 = 3;
pub const MSIME_ENGINE_INPUT_COMMAND_MOVE_LEFT: u32 = 4;
pub const MSIME_ENGINE_INPUT_COMMAND_MOVE_RIGHT: u32 = 5;
pub const MSIME_ENGINE_INPUT_COMMAND_MOVE_HOME: u32 = 6;
pub const MSIME_ENGINE_INPUT_COMMAND_MOVE_END: u32 = 7;
pub const MSIME_ENGINE_INPUT_COMMAND_DELETE_FORWARD: u32 = 8;
pub const MSIME_ENGINE_INPUT_COMMAND_FINISH_COMPOSITION: u32 = 9;
pub const MSIME_ENGINE_INPUT_COMMAND_CYCLE_KANA_VARIANT: u32 = 10;
pub const MSIME_ENGINE_INPUT_COMMAND_COMMIT_READING: u32 = 11;
pub const MSIME_ENGINE_INPUT_COMMAND_BACKSPACE_SEGMENT: u32 = 12;
pub const MSIME_ENGINE_INPUT_COMMAND_MOVE_LEFT_SEGMENT: u32 = 13;
pub const MSIME_ENGINE_INPUT_COMMAND_MOVE_RIGHT_SEGMENT: u32 = 14;
pub const MSIME_ENGINE_INPUT_COMMAND_COMMIT_RAW_WITHOUT_LEARNING: u32 = 15;
/// 打开或关闭当前方案可打开的候选列表；`MSIME_CONVERT_HANJA` 是它的旧名，同一个编号。
pub const MSIME_ENGINE_INPUT_COMMAND_OPEN_CANDIDATE_LIST: u32 = 16;
pub const MSIME_ENGINE_INPUT_COMMAND_CONVERSION_LEFT: u32 = 17;
pub const MSIME_ENGINE_INPUT_COMMAND_CONVERSION_RIGHT: u32 = 18;
/// 宿主已经自己把文本写进文档，再丢弃组字：对会话同 `CANCEL`，生命周期里结束原因记 HostCommit（msime_client.h:974-975）。
pub const MSIME_ENGINE_INPUT_COMMAND_CANCEL_AFTER_HOST_COMMIT: u32 = 19;
/// 焦点即将离开或会话即将关闭，宿主替用户结束组字：对会话同 `FINISH_COMPOSITION`，上屏来源记 `MSIME_ENGINE_COMMIT_SOURCE_FOCUS_LOSS`（msime_client.h:976-977）。
pub const MSIME_ENGINE_INPUT_COMMAND_FINISH_ON_FOCUS_LOSS: u32 = 20;
pub const MSIME_ENGINE_INPUT_COMMAND_NEXT_PAGE: u32 = 100;
pub const MSIME_ENGINE_INPUT_COMMAND_PREVIOUS_PAGE: u32 = 101;
pub const MSIME_ENGINE_INPUT_COMMAND_NEXT_CANDIDATE: u32 = 102;
pub const MSIME_ENGINE_INPUT_COMMAND_PREVIOUS_CANDIDATE: u32 = 103;
pub const MSIME_ENGINE_INPUT_COMMAND_FIRST_CANDIDATE: u32 = 104;
pub const MSIME_ENGINE_INPUT_COMMAND_LAST_CANDIDATE: u32 = 105;
/// 候选窗显示时的 Home 键（msime_client.h:980-981）。
pub const MSIME_ENGINE_INPUT_COMMAND_FIRST_CANDIDATE_OR_HOME: u32 = 106;

// ---- 选择（`msime_engine_input_select` 的 `op`） ----

/// 选当前页的一行，同 `msime_client_select`（msime_client.h:1001）。
pub const MSIME_ENGINE_SELECT: u32 = 0;
/// 选整代候选里的任一行，同 `msime_client_select_any_candidate`（msime_client.h:1004）。
pub const MSIME_ENGINE_SELECT_ANY: u32 = 1;
/// 置顶，同 `msime_client_pin_candidate`（msime_client.h:1005）。
pub const MSIME_ENGINE_SELECT_PIN: u32 = 2;
/// 删词，同 `msime_client_remove_candidate`（msime_client.h:1006）。
pub const MSIME_ENGINE_SELECT_REMOVE: u32 = 3;
/// 把词固定到第 `position` 位（1..=5），同 `msime_client_fix_candidate_position`（msime_client.h:1008）；只有这个 op 读 `position`。
pub const MSIME_ENGINE_SELECT_FIX_POSITION: u32 = 4;
/// 清掉固定位置，同 `msime_client_clear_candidate_position`（msime_client.h:1011）。
pub const MSIME_ENGINE_SELECT_CLEAR_POSITION: u32 = 5;

// ---- 会话模式（`msime_engine_input_set_mode` 的 `mode`） ----

/// 中文标点开关，0 或 1，同 `msime_client_set_chinese_punctuation`（msime_client.h:892）。
pub const MSIME_ENGINE_INPUT_MODE_CHINESE_PUNCT: u32 = 1;
/// 成对标点开关，0 或 1，同 `msime_client_set_paired_punctuation`（msime_client.h:923）。
pub const MSIME_ENGINE_INPUT_MODE_PAIRED_PUNCT: u32 = 2;
/// 标点锁，0 跟随模式、1 中文、2 英文，同 `msime_client_set_punctuation_lock`（msime_client.h:924）。
pub const MSIME_ENGINE_INPUT_MODE_PUNCT_LOCK: u32 = 3;
/// 专用英文，0 或 1，同 `msime_client_set_english_mode`（msime_client.h:897）。
pub const MSIME_ENGINE_INPUT_MODE_ENGLISH: u32 = 4;
/// 全角（1）或半角（0），同 `msime_client_set_character_width`（msime_client.h:896）。
pub const MSIME_ENGINE_INPUT_MODE_WIDTH: u32 = 5;
/// 混合候选的中文片段输出繁体（1）或简体（0），同 `msime_client_set_multilingual_output`（msime_client.h:895）。
pub const MSIME_ENGINE_INPUT_MODE_MULTILINGUAL: u32 = 6;
/// 引擎的九键模式，0 或 1，同 `msime_client_set_nine_key_mode`（msime_client.h:901）。
pub const MSIME_ENGINE_INPUT_MODE_NINE_KEY: u32 = 7;
/// 组码网格 0..=5，同 `msime_client_set_key_grid`（msime_client.h:904）。
pub const MSIME_ENGINE_INPUT_MODE_KEY_GRID: u32 = 8;
/// 大写锁定状态，0 或 1，同 `msime_client_set_caps_lock`（msime_client.h:922）。
pub const MSIME_ENGINE_INPUT_MODE_CAPS_LOCK: u32 = 9;
/// 每页候选数 1..=10，同 `msime_client_set_candidate_page_size`（msime_client.h:926）；按平台上限截断，`out_applied` 是实际值。
pub const MSIME_ENGINE_INPUT_MODE_PAGE_SIZE: u32 = 10;
/// 隐私会话，0 或 1，同 `msime_client_set_private_session`（msime_client.h:913）。
pub const MSIME_ENGINE_INPUT_MODE_PRIVATE_SESSION: u32 = 11;
/// 生命周期选择加入，`MSIME_ENGINE_LIFECYCLE_*` 的组合，同 `msime_client_set_lifecycle`（msime_client.h:1339）；`out_applied` 是实际启用的位。
pub const MSIME_ENGINE_INPUT_MODE_LIFECYCLE: u32 = 12;

/// `msime_engine_input_set_mode(MSIME_ENGINE_INPUT_MODE_KEY_GRID)` 的取值与 `msime_engine_input_view_data::key_grid`：没有网格。视图里两种十八键都报 `EIGHTEEN_KEY`，按方案区分（msime_client.h:903）。
pub const MSIME_ENGINE_KEY_GRID_NONE: u32 = 0;
pub const MSIME_ENGINE_KEY_GRID_NINE_KEY: u32 = 1;
pub const MSIME_ENGINE_KEY_GRID_FOURTEEN_KEY: u32 = 2;
pub const MSIME_ENGINE_KEY_GRID_NINE_KEY_SHUANGPIN: u32 = 3;
pub const MSIME_ENGINE_KEY_GRID_EIGHTEEN_KEY: u32 = 4;
/// 十八键双拼；只作 `set_mode` 的取值，视图里报 `EIGHTEEN_KEY`。
pub const MSIME_ENGINE_KEY_GRID_EIGHTEEN_KEY_SHUANGPIN: u32 = 5;

// ---- 生命周期与字段属性（msime_client.h:1325-1338，host-api `lifecycle.rs:25-58`） ----

/// 按键音、上屏音、打字特效和背景音乐改由核心驱动；声音与特效写进结果的 `sound_cue`、`typing_effect`，由宿主播放和绘制。
pub const MSIME_ENGINE_LIFECYCLE_FEEDBACK: u32 = 0x1;
/// 之后的上屏只能观察、不能改写；设着它时脚本插件的候选变换也停下。
pub const MSIME_ENGINE_LIFECYCLE_COMMIT_OBSERVE_ONLY: u32 = 0x4;
/// 宿主自己暂存部分选词，补齐整个词时才写进文档。
pub const MSIME_ENGINE_LIFECYCLE_HOST_HOLDS_PIECES: u32 = 0x8;

pub const MSIME_ENGINE_TRAIT_SECURE: u32 = 0x01;
pub const MSIME_ENGINE_TRAIT_PRIVATE: u32 = 0x02;
pub const MSIME_ENGINE_TRAIT_NO_SPELLCHECK: u32 = 0x04;
pub const MSIME_ENGINE_TRAIT_FULLSCREEN: u32 = 0x08;
pub const MSIME_ENGINE_TRAIT_VOICE_ACTIVE: u32 = 0x10;
pub const MSIME_ENGINE_TRAIT_HOST_ENGLISH: u32 = 0x20;
pub const MSIME_ENGINE_TRAIT_ELEVATED: u32 = 0x40;
/// 宿主确实知道这个字段的属性；没有这一位时属性按未知处理（msime_client.h:1323）。
pub const MSIME_ENGINE_TRAIT_KNOWN: u32 = 0x8000_0000;

// ---- 焦点（`msime_engine_field::op`） ----

/// 获得焦点，同 `msime_client_focus(true)`（msime_client.h:616）。
pub const MSIME_ENGINE_FOCUS: u32 = 0;
/// 失去焦点：失焦上屏、写下选词统计和延后的学习，同 `msime_client_focus(false)`。
pub const MSIME_ENGINE_BLUR: u32 = 1;
/// 输入法在这个会话里激活，同 `msime_client_set_active(true)`（msime_client.h:1342）；结果的 `answer` 是 1 表示会话已选择加入生命周期。
pub const MSIME_ENGINE_ACTIVATE: u32 = 2;
/// 输入法在这个会话里停用，同 `msime_client_set_active(false)`。
pub const MSIME_ENGINE_DEACTIVATE: u32 = 3;
/// 报告字段属性 `msime_engine_field::traits`，同 `msime_client_set_field_traits`（msime_client.h:1341）；结果的 `answer` 是现在生效的属性。
pub const MSIME_ENGINE_TRAITS: u32 = 4;

// ---- 结果（`msime_engine_input_result::status`） ----

/// 引擎接管了这次输入；为零时宿主按自己的规则处理。
pub const MSIME_ENGINE_INPUT_HANDLED: u32 = 1 << 0;
/// 没有接管并且会话原样未动：宿主可以把这个键交还给应用（例如原样插入字符）。
pub const MSIME_ENGINE_INPUT_ALLOWS_FALLBACK: u32 = 1 << 1;
/// 视图变了，用 `msime_engine_input_view` 重新读。
pub const MSIME_ENGINE_INPUT_VIEW_CHANGED: u32 = 1 << 2;
/// 有上屏文字，在 `commit`（也可能是空串），上屏时的模式在 `commit_scheme`、`commit_local_mode` 和 `COMMIT_SCRIPT_CONVERSION`。对应 transition JSON 的 `commit` 非 null。
pub const MSIME_ENGINE_INPUT_HAS_COMMIT: u32 = 1 << 3;
/// `commit_cursor_suffix` 有值：上屏后光标停在它前面，空串表示末尾。对应 transition JSON 里出现 `commit_cursor_suffix`。
pub const MSIME_ENGINE_INPUT_HAS_CURSOR_SUFFIX: u32 = 1 << 4;
/// 这次上屏计入打字统计（transition JSON 的 `commit_context.typing_statistics`）。
pub const MSIME_ENGINE_INPUT_COUNTS_AS_TYPING: u32 = 1 << 5;
/// 宿主的简繁转换适用于这次上屏（`commit_context.script_conversion`）。
pub const MSIME_ENGINE_INPUT_COMMIT_SCRIPT_CONVERSION: u32 = 1 << 6;
/// 有诊断文字，在 `diagnostic`（transition JSON 的 `diagnostic`）。
pub const MSIME_ENGINE_INPUT_HAS_DIAGNOSTIC: u32 = 1 << 7;

/// `msime_engine_input_result::sound_cue`：不出声。
pub const MSIME_ENGINE_SOUND_CUE_NONE: u32 = 0;
/// 按键音，类别是这一轮 `PRESS` 的 `MSIME_ENGINE_KEY_CLASS_*`，放在 `sound_cue` 的位 8-15。
pub const MSIME_ENGINE_SOUND_CUE_KEY: u32 = 1;
/// 上屏音。
pub const MSIME_ENGINE_SOUND_CUE_COMMIT: u32 = 2;

/// `msime_engine_input_result::commit_source`（只在 `HAS_COMMIT` 时有意义，host-api `lifecycle.rs` 的 `CommitOrigin`，判别值只追加）：选中了候选。
pub const MSIME_ENGINE_COMMIT_SOURCE_SELECTION: u32 = 0;
/// 原样上屏的读音。
pub const MSIME_ENGINE_COMMIT_SOURCE_RAW: u32 = 1;
/// 暂存的词段随这次上屏送出。
pub const MSIME_ENGINE_COMMIT_SOURCE_HELD_FLUSH: u32 = 2;
/// 方案自己的文本：韩文音节、藏文、标点本身等。
pub const MSIME_ENGINE_COMMIT_SOURCE_SCHEME_TEXT: u32 = 3;
/// 失焦或命令 20 上屏的组字：不可改写，不出声、不画。
pub const MSIME_ENGINE_COMMIT_SOURCE_FOCUS_LOSS: u32 = 4;

// ---- 视图与候选（`msime_engine_input_view_data::flags`、`msime_engine_input_candidate_data::flags`） ----

/// 候选是上屏后的联想（View.prediction）。
pub const MSIME_ENGINE_VIEW_PREDICTION: u32 = 1 << 0;
/// 组字等待用户明确选词（View.requires_candidate_selection）。
pub const MSIME_ENGINE_VIEW_REQUIRES_CANDIDATE_SELECTION: u32 = 1 << 1;
/// 当前方案写中文（View.chinese_text）。
pub const MSIME_ENGINE_VIEW_CHINESE_TEXT: u32 = 1 << 2;
/// 宿主的简繁转换适用于这个视图（View.script_conversion）。
pub const MSIME_ENGINE_VIEW_SCRIPT_CONVERSION: u32 = 1 << 3;
/// 引擎的九键模式开着（View.nine_key）。
pub const MSIME_ENGINE_VIEW_NINE_KEY: u32 = 1 << 4;
/// 这次组字在组码网格里打（View.grid_composing）。
pub const MSIME_ENGINE_VIEW_GRID_COMPOSING: u32 = 1 << 5;
/// 专用英文开着（View.dedicated_english）。
pub const MSIME_ENGINE_VIEW_DEDICATED_ENGLISH: u32 = 1 << 6;
/// 会话有焦点（View.focused）。
pub const MSIME_ENGINE_VIEW_FOCUSED: u32 = 1 << 7;
/// 方案可打开的候选列表正开着（View.candidate_list_open）。
pub const MSIME_ENGINE_VIEW_CANDIDATE_LIST_OPEN: u32 = 1 << 8;
/// 光标后编辑正在生效（View.caret_edit_suffix）。
pub const MSIME_ENGINE_VIEW_CARET_EDIT_SUFFIX: u32 = 1 << 9;
/// 全角（View.character_width 为 Fullwidth）。
pub const MSIME_ENGINE_VIEW_FULLWIDTH: u32 = 1 << 10;
/// 微软双拼，`;` 是字母键（View.microsoft_shuangpin）。
pub const MSIME_ENGINE_VIEW_MICROSOFT_SHUANGPIN: u32 = 1 << 11;
/// 候选由拼音兜底给出（View.answered_by_pinyin_fallback）。
pub const MSIME_ENGINE_VIEW_ANSWERED_BY_PINYIN_FALLBACK: u32 = 1 << 12;
/// 这次组字能用网格辅助码（View.grid_helpcode_available）。
pub const MSIME_ENGINE_VIEW_GRID_HELPCODE_AVAILABLE: u32 = 1 << 13;
/// 九宫格候选只留单字（View.nine_key_single_character）。
pub const MSIME_ENGINE_VIEW_NINE_KEY_SINGLE_CHARACTER: u32 = 1 << 14;

/// 这一行是高亮行（Candidate.highlighted）。
pub const MSIME_ENGINE_INPUT_CANDIDATE_HIGHLIGHTED: u32 = 1 << 0;
/// 引擎纠正了拼写（Candidate.corrected）。
pub const MSIME_ENGINE_INPUT_CANDIDATE_CORRECTED: u32 = 1 << 1;
/// 坐上第一位的触点纠错（Candidate.confident_correction）。
pub const MSIME_ENGINE_INPUT_CANDIDATE_CONFIDENT_CORRECTION: u32 = 1 << 2;
/// 高亮行为译文留位置（Candidate.translation_reserved）。
pub const MSIME_ENGINE_INPUT_CANDIDATE_TRANSLATION_RESERVED: u32 = 1 << 3;

/// `msime_engine_input_view_data::highlighted` 没有高亮行时的取值。
pub const MSIME_ENGINE_NO_ROW: u32 = u32::MAX;

// ---- 打字特效（`msime_engine_input_typing_effect`，msime_client.h:1347-1351） ----

/// 事件的位 0-7：其余键（0）、空格（1）、回车（2）、退格（3）计一键或结束连击，同按键类别。
pub const MSIME_ENGINE_TYPING_EVENT_OTHER: u32 = 0;
pub const MSIME_ENGINE_TYPING_EVENT_SPACE: u32 = 1;
pub const MSIME_ENGINE_TYPING_EVENT_ENTER: u32 = 2;
pub const MSIME_ENGINE_TYPING_EVENT_BACKSPACE: u32 = 3;
/// 上屏：不计数，只报告状态。
pub const MSIME_ENGINE_TYPING_EVENT_COMMIT: u32 = 4;
/// 绕过按键音的删除，结束连击；不经 `PRESS`，FEEDBACK 下仍由宿主调用（msime_client.h:1315）。
pub const MSIME_ENGINE_TYPING_EVENT_DELETE: u32 = 5;
/// 事件的位 8：按住不放的自动重复，画但不计数。
pub const MSIME_ENGINE_TYPING_EVENT_REPEAT: u32 = 0x100;
/// 事件的位 9：此刻要静音（全屏前台应用），升档音既不排队也不报告。
pub const MSIME_ENGINE_TYPING_EVENT_QUIET: u32 = 0x200;

/// 回答的位 0-15：连击数（饱和于 65535，combo_counter 关着时恒为 0）。
pub const MSIME_ENGINE_TYPING_COMBO_MASK: u32 = 0xFFFF;
/// 回答的位 16：这一键让连击升了一档（到 10、25、50 或 100 键）。
pub const MSIME_ENGINE_TYPING_TIER_UP: u32 = 1 << 16;
/// 回答的位 17-19：特效样式 `MSIME_ENGINE_TYPING_STYLE_*`，右移 `MSIME_ENGINE_TYPING_STYLE_SHIFT` 位读出。
pub const MSIME_ENGINE_TYPING_STYLE_MASK: u32 = 0x7 << 17;
pub const MSIME_ENGINE_TYPING_STYLE_SHIFT: u32 = 17;
pub const MSIME_ENGINE_TYPING_STYLE_OFF: u32 = 0;
pub const MSIME_ENGINE_TYPING_STYLE_FLASH: u32 = 1;
pub const MSIME_ENGINE_TYPING_STYLE_SPARKS: u32 = 2;
pub const MSIME_ENGINE_TYPING_STYLE_POWER_MODE: u32 = 3;
/// 回答的位 20：升档音该响了。这个库不出声，宿主自己播放。
pub const MSIME_ENGINE_TYPING_TIER_SOUND_DUE: u32 = 1 << 20;

// ---- G2 子集：网格与九键 ----

/// `msime_engine_input_grid_key` 的 `op`：字母网格的一键，同 `msime_client_grid_key`（msime_client.h:908）。
pub const MSIME_ENGINE_GRID_KEY: u32 = 0;
/// 网格辅助码：在组码后放下分隔符，同 `msime_client_grid_helpcode` 的 op 0（msime_client.h:909-911，host-api `ffi/input.rs:375-385`）。
pub const MSIME_ENGINE_GRID_HELPCODE_BEGIN: u32 = 1;
/// 网格辅助码：追加确定的小写字母 `key`（op 1）。
pub const MSIME_ENGINE_GRID_HELPCODE_EXACT: u32 = 2;
/// 网格辅助码：清掉分隔符和辅助码（op 2）。
pub const MSIME_ENGINE_GRID_HELPCODE_CLEAR: u32 = 3;
/// 网格辅助码：追加 `key` 所在键的整组字母（op 3）。
pub const MSIME_ENGINE_GRID_HELPCODE_GROUP: u32 = 4;

/// `msime_engine_input_nine_key` 的 `op`：从 View.nine_key_spellings 选一项（`generation`、`index`），同 `msime_client_choose_nine_key_spelling`（msime_client.h:1013）。
pub const MSIME_ENGINE_NINE_KEY_CHOOSE_SPELLING: u32 = 0;
/// 九键候选筛选（`msime_client_set_nine_key_filter`，msime_client.h:1017）。参数是 `{single_character,strokes}` JSON。
pub const MSIME_ENGINE_NINE_KEY_SET_FILTER: u32 = 1;

// ---- G3 在线（`msime_engine_input_pending_query` 等的 `kind`） ----

/// 云候选（`msime_client_online_query`，msime_client.h:1054；`apply_cloud_response`、`apply_online_candidate(s)`、`resolve_online_candidates`）。
pub const MSIME_ENGINE_ONLINE_CLOUD: u32 = 0;
/// AI 候选（同上，来源 3 与 12）。
pub const MSIME_ENGINE_ONLINE_AI: u32 = 1;
/// 候选翻译（`msime_client_translation_query`，msime_client.h:1071；`apply_translations`，msime_client.h:858）。
pub const MSIME_ENGINE_ONLINE_TRANSLATION: u32 = 2;
/// 离线释义（翻译查询里的 `gloss_query`，msime_client.h:1069）。
pub const MSIME_ENGINE_ONLINE_GLOSS: u32 = 3;
/// 语音输入（`msime_client_voice_start`/`voice_apply`/`voice_cancel`，msime_client.h:662,688,663）。
pub const MSIME_ENGINE_ONLINE_VOICE: u32 = 4;

// ---- G4 停顿重排（`msime_engine_settled_result::status`，msime_client.h:985-999） ----

/// 完成：`moved`、`current` 有效。
pub const MSIME_ENGINE_SETTLED_DONE: u32 = 0;
/// 后台评分还在跑：用 `token` 调 `msime_engine_input_settled_poll`。
pub const MSIME_ENGINE_SETTLED_PENDING: u32 = 1;
/// 延后到停顿的逐键模型这一片没解完，再调一次 `msime_engine_input_settled_start`（host-api `ffi/settled.rs:185`）。
pub const MSIME_ENGINE_SETTLED_CONTINUE: u32 = 2;

// ---- G5 脚本存储回调（`msime_engine_storage_write` 的返回值） ----

/// 写好了（内容为空时删掉了存储）。
pub const MSIME_ENGINE_STORAGE_SAVED: i32 = 0;
/// 拒绝写入：插件不再授予 `persist_data`、存储被清过（代次变了）或超过上限；库随之丢掉手上的缓冲，插件看到的与今天相同（client-services `plugins/script_storage.rs:66-73`）。
pub const MSIME_ENGINE_STORAGE_REFUSED: i32 = 1;
/// 读写失败（I/O）；缓冲留着，下次再写。
pub const MSIME_ENGINE_STORAGE_FAILED: i32 = 2;

// ---- G6 spool 记录种类（`msime_engine_spool_record` 的 `kind`） ----

/// 选词位置批次 `{ranks}`。统计类按 spool 配置的 `statistics` 写。
pub const MSIME_ENGINE_SPOOL_TYPING_SELECTIONS: u32 = 1;
/// 上屏效率 `{commits:[{typed_keys, spelled_keys, sentence, prediction}]}`，不含上屏文字。
pub const MSIME_ENGINE_SPOOL_TYPING_EFFICIENCY: u32 = 2;
/// 遥测只在偏好同意使用情况上报时写，每行带同意的代次（设计 10.1 问题 12）。宿主进程活跃 `{platform, version}`，对应 `TelemetryStore::record_active`。种类码以 `shared/contracts/event-spool/v1/README.md` 和 engine-runtime `spool::Kind::code` 为准；TIP 的遥测会话开始/结束（`msime_client_telemetry_begin`/`_end`，msime_client.h:134-135）是同步、有状态的，目前不经 spool，是否改走 spool 由 G6 消费端设计（P3 B6）决定。
pub const MSIME_ENGINE_SPOOL_TELEMETRY_ACTIVE: u32 = 3;
/// 遥测会话之外的崩溃记录 `{platform, version, component, message, stack}`（`msime_client_telemetry_record_crash`，msime_client.h:136）。
pub const MSIME_ENGINE_SPOOL_TELEMETRY_CRASH: u32 = 4;

// ---- G8 子集：词库访问租约（`msime_engine_lease_acquire` 的 `mode`） ----

/// 会话租约，同 `msime_engine::DictionaryAccess::try_session`：可与别的会话共存，排斥维护。
pub const MSIME_ENGINE_LEASE_SESSION: u32 = 0;
/// 只读目录上的会话租约，同 `try_session_read_only`。
pub const MSIME_ENGINE_LEASE_SESSION_READ_ONLY: u32 = 1;
/// 维护租约，同 `try_maintenance`：要等所有会话关掉。
pub const MSIME_ENGINE_LEASE_MAINTENANCE: u32 = 2;
