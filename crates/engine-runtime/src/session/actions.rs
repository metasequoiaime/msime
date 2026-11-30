//! 会话的动作，由 P1C-25 从 host-api 的 `ffi/input.rs` 搬入：C 入口的参数到 [`Action`] 的换算（命令编号、网格辅助码、标点去向、候选身份），以及几个不经派发、直接改会话或读会话的调用（触点、键位几何、配对标点、候选表）。
//!
//! 换出来的动作交给 [`InputSession::dispatch`]。指针和长度的校验、会话查找和回复的序列化留在宿主。

use crate::lifecycle::{
    InputClass, COMMAND_CANCEL_AFTER_HOST_COMMIT, COMMAND_FINISH_ON_FOCUS_LOSS,
};
use crate::punctuation::{route as punctuation_route, PunctuationRoute};
use crate::session::state::InputSession;
use crate::{Action, CandidateId, GridHelpcodeOp, NineKeySpellingId};
use msime_engine::host::Command;
use msime_engine::touch::KeyGeometry;
use serde_json::Value;

#[cfg(test)]
#[path = "actions_tests.rs"]
mod tests;

/// 键位几何 JSON 的字节上限：26 个字母键加 `;` 和分离键盘的几个重复键，远不到这么多。
pub const KEY_GEOMETRY_LIMIT: usize = 16 * 1024;

/// `msime_client_command` 的编号对应的动作，和它在生命周期里的类别：只有 19、20 有类别（`HostCommit`、`FocusLoss`），其余为 `None`，按动作本身推导。不认识的编号为 `None`。
pub fn command(command: u32) -> Option<(Action, Option<InputClass>)> {
    let action = match command {
        0 => Action::Command(Command::Backspace),
        1 => Action::SelectHighlighted,
        2 => Action::Command(Command::CommitRaw),
        3 => Action::Command(Command::Cancel),
        4 => Action::Command(Command::MoveLeft),
        5 => Action::Command(Command::MoveRight),
        6 => Action::Command(Command::MoveHome),
        7 => Action::Command(Command::MoveEnd),
        8 => Action::Command(Command::DeleteForward),
        9 => Action::Finish,
        10 => Action::Command(Command::CycleKanaVariant),
        11 => Action::Command(Command::CommitReading),
        12 => Action::SegmentBackspace,
        13 => Action::SegmentMoveLeft,
        14 => Action::SegmentMoveRight,
        15 => Action::Command(Command::CommitRawWithoutLearning),
        16 => Action::Command(Command::ConvertHanja),
        17 => Action::Command(Command::ConversionLeft),
        18 => Action::Command(Command::ConversionRight),
        // 宿主已经自己写入了文本：对会话同 Cancel，生命周期里结束原因记 HostCommit。
        COMMAND_CANCEL_AFTER_HOST_COMMIT => {
            return Some((
                Action::Command(Command::Cancel),
                Some(InputClass::HostCommit),
            ))
        }
        // 焦点即将离开，宿主替用户结束组字：对会话同 Finish（高亮的是脚本插件行时改为原样上屏，见 `Action::FinishOnFocusLoss`），上屏来源记 FocusLoss，不出声不画。
        COMMAND_FINISH_ON_FOCUS_LOSS => {
            return Some((Action::FinishOnFocusLoss, Some(InputClass::FocusLoss)))
        }
        100 => Action::NextPage,
        101 => Action::PreviousPage,
        102 => Action::NextCandidate,
        103 => Action::PreviousCandidate,
        104 => Action::FirstCandidate,
        105 => Action::LastCandidate,
        106 => Action::FirstCandidateOrHome,
        _ => return None,
    };
    Some((action, None))
}

/// 一个字符键（`msime_client_character`）。
pub fn character(ascii: u8, shift: bool) -> Action {
    Action::Character {
        value: ascii,
        shift,
    }
}

/// 14 键的一键：`letter` 是这一组里的任一小写字母（宿主约定送首字母）。
pub fn grid_key(letter: u8) -> Action {
    Action::GridKey(letter)
}

/// 十四／十八键网格辅助码：`op` 为 0 放下分隔符、1 追加确定字母 `letter`、2 清除、3 追加 `letter` 所在键的整组。其他 `op` 为 `None`。
pub fn grid_helpcode(op: u8, letter: u8) -> Option<Action> {
    let op = match op {
        0 => GridHelpcodeOp::Begin,
        1 => GridHelpcodeOp::Exact(letter),
        2 => GridHelpcodeOp::Clear,
        3 => GridHelpcodeOp::Group(letter),
        _ => return None,
    };
    Some(Action::GridHelpcode(op))
}

/// Explicit native punctuation route, even when a local mode consumes characters.
pub fn punctuation(ascii: u8) -> Action {
    Action::Punctuation(ascii)
}

/// Finish the highlighted composition and append a literal ASCII punctuation mark, kept separate from Engine punctuation so a platform host can apply its own surrounding-text policy without changing the shared table.
pub fn punctuation_ascii(ascii: u8) -> Action {
    Action::PunctuationAscii(ascii)
}

/// `msime_client_punctuation_with_context` 的参数校验：`ascii` 要是 ASCII 标点，`preceding` 是编辑器里光标前那个 Unicode 标量，0 表示没有。不合格时是给宿主的错误文本。
pub fn punctuation_preceding(ascii: u8, preceding: u32) -> Result<Option<char>, &'static str> {
    if !ascii.is_ascii_punctuation() {
        return Err("invalid punctuation");
    }
    if preceding == 0 {
        return Ok(None);
    }
    char::from_u32(preceding)
        .map(Some)
        .ok_or("invalid preceding character")
}

fn candidate_id(handle: u64, generation: u64, index: usize) -> CandidateId {
    CandidateId {
        session: handle,
        generation,
        index,
    }
}

pub fn select(handle: u64, generation: u64, index: usize) -> Action {
    Action::Select(candidate_id(handle, generation, index))
}

/// Select any candidate returned by `msime_client_all_candidates` for the exact session generation. Regular [`select`] remains page-bounded.
pub fn select_any_candidate(handle: u64, generation: u64, index: usize) -> Action {
    Action::SelectAnyCandidate(candidate_id(handle, generation, index))
}

pub fn pin_candidate(handle: u64, generation: u64, index: usize) -> Action {
    Action::PinCandidate(candidate_id(handle, generation, index))
}

pub fn remove_candidate(handle: u64, generation: u64, index: usize) -> Action {
    Action::RemoveCandidate(candidate_id(handle, generation, index))
}

/// 把候选固定在第 `position` 位，`position` 不在 1 到 5 之间时是给宿主的错误文本。
pub fn fix_candidate_position(
    handle: u64,
    generation: u64,
    index: usize,
    position: u8,
) -> Result<Action, &'static str> {
    if !(1..=5).contains(&position) {
        return Err("candidate position must be between 1 and 5");
    }
    Ok(Action::FixCandidatePosition(
        candidate_id(handle, generation, index),
        position,
    ))
}

pub fn clear_candidate_position(handle: u64, generation: u64, index: usize) -> Action {
    Action::ClearCandidatePosition(candidate_id(handle, generation, index))
}

/// Select one spelling from View.nine_key_spellings for the exact view generation.
pub fn choose_nine_key_spelling(handle: u64, generation: u64, index: usize) -> Action {
    Action::ChooseNineKeySpelling(NineKeySpellingId {
        session: handle,
        generation,
        index,
    })
}

/// 触屏宿主注册的 26 键字母键几何，形状见 `msime_client.h`：空串或 `id` 为 0 时为 `None`（清除几何）；不合格的 JSON 整份拒绝。长度上限 [`KEY_GEOMETRY_LIMIT`] 由宿主在读缓冲之前检查。
pub fn key_geometry(bytes: &[u8]) -> Result<Option<KeyGeometry>, String> {
    KeyGeometry::from_json(bytes)
}

impl InputSession {
    /// 标点键的去向按会话此刻的上下文（[`Self::punctuation_context`]）定：走引擎的标点表，或者原样的 ASCII 标点。
    pub fn punctuation_with_context(&self, ascii: u8, preceding: Option<char>) -> Action {
        match punctuation_route(self.punctuation_context(ascii, preceding)) {
            PunctuationRoute::Engine => Action::Punctuation(ascii),
            PunctuationRoute::Ascii => Action::PunctuationAscii(ascii),
        }
    }

    /// 触屏 26 键的一键开始：记下这一键的触点（代次不符、坐标不是有限数或当前不是 26 键双拼时什么都不记）。宿主随后照字符键原路派发，派发完不论结果如何都调 [`Self::end_key_touch`]。
    pub fn begin_key_touch(&mut self, ascii: u8, geometry_id: u32, x: f32, y: f32) {
        let touch = self.runtime.key_touch(ascii, geometry_id, x, y);
        self.runtime.set_key_touch(touch);
    }

    /// 清掉 [`Self::begin_key_touch`] 记下的触点。
    pub fn end_key_touch(&mut self) {
        self.runtime.set_key_touch(None);
    }

    /// 注册或清除键位几何（[`key_geometry`] 解析好的）。
    pub fn set_key_geometry(&mut self, geometry: Option<KeyGeometry>) {
        self.runtime.set_key_geometry(geometry);
    }

    /// Notify Engine that a host-emitted paired closing mark completed the opening.
    pub fn balance_paired_punctuation_after_auto_close(
        &mut self,
        opening: u8,
    ) -> Result<(), String> {
        self.runtime
            .balance_paired_punctuation_after_auto_close(opening)
            .map_err(|e| e.to_string())
    }

    /// Every cached Engine candidate, for a host that opens an expanded panel, as `msime_client_all_candidates` returns it.
    pub fn all_candidates_value(&mut self) -> Result<Value, String> {
        serde_json::to_value(self.runtime.all_candidates()).map_err(|e| e.to_string())
    }

    /// 座位 `start` 起最多 `count` 行候选，身份与 [`Self::all_candidates_value`] 同一座位的那一行相同，as `msime_client_candidate_range` returns it。引擎暂扣的尾部只在 `start` 到了 `total` 时才放出，放出来就换一代。
    pub fn candidate_range_value(&mut self, start: usize, count: usize) -> Result<Value, String> {
        serde_json::to_value(self.runtime.candidate_range(start, count)).map_err(|e| e.to_string())
    }
}
