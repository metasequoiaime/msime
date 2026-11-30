//! The per-key edit guard of a session on read-only shared state (#10945): an input host without write access to the shared state directory (an iOS keyboard extension without Full Access) types, but never edits the dictionary.

use crate::Action;

/// 只读会话拒绝改词库的候选操作时的错误。
pub const CANDIDATE_EDITING_UNAVAILABLE: &str =
    "candidate editing needs write access to the shared state";

/// 这个动作是不是改词库的候选操作（置顶、删除、固定排位、取消固定）。只读会话不派发它们：只读布局下词库就是随包资源，置顶和删除会改写它（模拟器上 App 包可写，之后资源校验再也过不去；真机上写失败），固定排位只写得进键盘私有目录里 App 永远读不到的日志；用 App 的代次时日志和词库都在只读的共享目录里，写必然失败。所以与学习一样整个不做，而不是让它半写半不写。
pub fn edits_dictionary(action: &Action) -> bool {
    matches!(
        action,
        Action::PinCandidate(_)
            | Action::RemoveCandidate(_)
            | Action::FixCandidatePosition(..)
            | Action::ClearCandidatePosition(_)
    )
}
