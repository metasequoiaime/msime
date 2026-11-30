//! 和引擎一起进 libmsime_engine 的输入运行时：每键编排、会话生命周期、候选重排、脚本插件、在线服务的 sans-IO 编解码器，以及按键路径和各服务共用的文本谓词与 OpenCC 简繁转换。
//!
//! 本 crate 只依赖 msime-engine、msime-path-trust 和 Cargo.toml 里声明的第三方 crate，不依赖任何 msime-client-* crate：iOS 扩展、TIP 和 Go core 经 libmsime_engine 拿到的是同一份实现。msime-client-base 和 msime-client-core 在自己的根上把这里的模块原样接回，旧路径照旧可用。

pub mod chinese_conversion;
pub mod codec;
#[doc(hidden)]
pub mod endpoint;
pub mod host_support;
pub mod lifecycle;
pub mod onnx;
pub mod platform;
pub mod prefs;
pub mod punctuation;
pub mod quiesce;
pub mod read_only;
pub mod rerank;
pub mod scripts;
pub mod session;
pub mod settled;
pub mod spacing;
pub mod spool;
pub mod support;
pub mod text;
pub mod translation_display;
pub mod typing_effect;
pub mod voice;

/// Character width conversion used by host-specific mode selectors.
/// Converts printable ASCII to Unicode fullwidth forms and back.
pub mod character_width {
    pub fn to_fullwidth(input: &str) -> String {
        input
            .chars()
            .map(|c| {
                if c == ' ' {
                    '\u{3000}'
                } else if ('!'..='~').contains(&c) {
                    char::from_u32(c as u32 + 0xfee0).unwrap()
                } else {
                    c
                }
            })
            .collect()
    }
    pub fn to_halfwidth(input: &str) -> String {
        input
            .chars()
            .map(|c| {
                if c == '\u{3000}' {
                    ' '
                } else if ('！'..='～').contains(&c) {
                    char::from_u32(c as u32 - 0xfee0).unwrap()
                } else {
                    c
                }
            })
            .collect()
    }
}

pub use chinese_ime_lm::{CandidateFacts, Reranker, SentenceModel, DICTIONARY_SOURCES};
use msime_engine::host::{
    local_mode_counts_as_typing, Command, EngineResult, EngineSnapshot, OnlineQuerySnapshot,
    Session,
};
pub use msime_engine::ordering::CandidateScorer;
use msime_engine::{
    CandidateEdge, CommandTableEntry, CommandTranslationQuery, MentionEntry, QuickPhraseEntry,
    SharedKeymap,
};
pub use msime_engine::{GlideKeyboard, GlidePoint, GridHelpcodeOp, KeyGrid};
/// 脚本插件的 `/` 指令：宿主把会运行的插件声明的指令按执行顺序经 [`Runtime::set_plugin_commands`] 交给引擎，由引擎决定哪些生效。
pub use msime_engine::{PluginCommand, PluginCommandQuery};
use prefs::types::TouchKeyboardLayout;
/// 每页候选数的上限，与共享偏好的校验一致；宿主和网页引擎从这里取，不各写一份。
pub use prefs::types::MAX_CANDIDATE_PAGE_SIZE;
/// View 里报告的已解析标点样式，与 [`punctuation::resolve_punctuation_marks`] 同源。
pub use punctuation::{PunctuationMarks, QuoteMarks};
use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::Arc;

static NEXT_SESSION: AtomicU64 = AtomicU64::new(1);

/// Windows cloud-candidate settle delay, matching the native Server behavior.
pub const WINDOWS_CLOUD_DEBOUNCE: std::time::Duration = std::time::Duration::from_millis(500);

fn needs_dangling_segment_delimiter_backspace(raw: &str, caret: usize) -> bool {
    let bytes = raw.as_bytes();
    if caret > bytes.len() {
        return false;
    }
    if caret < bytes.len() && bytes[caret] == b'\'' {
        return caret > 0 && bytes[caret - 1] == b'\'';
    }
    caret == bytes.len() && caret > 0 && bytes[caret - 1] == b'\''
}

// Everything is re-exported: the runtime (moved here from input-runtime) has always presented one flat surface to host-api and the desktop shell, and this split is for readers of the source.
mod engine;
mod glide_selection;
mod multilingual;
mod runtime;
mod transform;
mod types;

pub use engine::*;
pub use runtime::*;
// 候选变换只在桌面有公开的东西，移动端的 `transform` 只有几个 crate 内的空方法。
#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
pub use transform::*;
pub use types::*;

#[cfg(test)]
mod tests;
