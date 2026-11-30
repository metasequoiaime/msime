//! 写 spool 的打字统计：没有 Go、也不链接 client-services 的会话（P1C-29 的独立会话）用它实现 [`StatisticsHost`]。计法与 host-api 的 `Statistics` 相同（选词位置在内存里攒到 [`SELECTION_BATCH`] 次交出去，上屏效率只在 [`COUNTS_COMMIT_EFFICIENCY`] 时计，不记统计的会话什么都不记），只是交出去的不是 `TypingStatisticsStore`，而是 spool 里的 `typing_selections` 和 `typing_efficiency` 两行，由 Go 收取后经同一组 store 接口写进 `typing-statistics.json`（client-services 的 `tests/spool_replay.rs` 证明两条路写出的文件逐字节相同）。
//!
//! 交出去在满一批时、失焦和销毁会话时（[`SpoolStatistics::flush`] 只排进队列，[`SpoolStatistics::finish`] 再等写线程写完）。统计开关是会话的 `statistics`（G1 `session_open` 的选项）：关着时什么都不记；统计文件自己的开关由收取方在写入时看，与 host-api 由 store 在写出时看相同。

use super::{EfficiencyCommit, SelectionsPayload, Spool, RANKS};
use crate::session::state::InputSession;
use crate::session::statistics::{StatisticsHost, COUNTS_COMMIT_EFFICIENCY};
use crate::Action;
use msime_engine::host::EngineOptions;

/// 会话在内存里攒多少次选词再交出去，与 host-api 的 `SELECTION_BATCH` 相同。
pub const SELECTION_BATCH: u64 = 32;
/// 两次交出之间最多记下多少次上屏的效率，与 host-api 的 `EFFICIENCY_BATCH_LIMIT` 相同。
pub const EFFICIENCY_BATCH_LIMIT: usize = super::MAX_EFFICIENCY_COMMITS;

/// 一个会话写 spool 的打字统计。
#[derive(Debug)]
pub struct SpoolStatistics {
    /// 写到哪个 spool；没有时什么都不记。
    spool: Option<Spool>,
    /// 会话的统计开关（G1 `session_open` 的 `statistics`）。
    enabled: bool,
    /// 只看候选的会话，或宿主声明由别的会话记统计的会话：在任何平台上都不记，见 [`InputSession::private_session`]。
    recorded_elsewhere: bool,
    /// 还没交出去的选词，下标是从 1 数的位置减 1，第 `RANKS` 个以后的都在最后一格。
    pending_selections: [u64; RANKS + 1],
    /// 还没交出去的上屏效率，文字只在这里。
    pending_efficiency: Vec<EfficiencyCommit>,
}

impl SpoolStatistics {
    pub fn new(spool: Option<Spool>, enabled: bool, recorded_elsewhere: bool) -> Self {
        Self {
            spool,
            enabled,
            recorded_elsewhere,
            pending_selections: [0; RANKS + 1],
            pending_efficiency: Vec::new(),
        }
    }

    /// 这一刻是否记统计：有 spool、统计开着、会话不由别处记统计，也不是 `private`（[`InputSession::private_session`] 的答案）。
    fn records(&self, private: bool) -> bool {
        self.spool.is_some() && self.enabled && !self.recorded_elsewhere && !private
    }

    /// 记下一次计入打字的选词上屏，`position` 从 1 数，`private` 是会话此刻是否不记统计（[`InputSession::private_session`]；构造时给的 `recorded_elsewhere` 另外照样算）；攒满 [`SELECTION_BATCH`] 时用 `options`（会话此刻的 Engine 选项）交出去。[`StatisticsHost::count_selection`] 经它记，测试和没有 [`InputSession`] 的调用方直接调它。
    pub fn count_selection_at(&mut self, private: bool, position: usize, options: &EngineOptions) {
        if !self.records(private) {
            return;
        }
        // Positions are one-based; zero is not a position, and the store has always refused it.
        let Some(slot) = position.checked_sub(1) else {
            return;
        };
        let slot = &mut self.pending_selections[slot.min(RANKS)];
        *slot = slot.saturating_add(1);
        if self.pending_selections.iter().sum::<u64>() >= SELECTION_BATCH {
            self.flush(options);
        }
    }

    /// 记下一次上屏的效率，等下一次交出时一起写；超过 [`EFFICIENCY_BATCH_LIMIT`] 的不计。
    pub fn count_efficiency_commit(&mut self, commit: EfficiencyCommit) {
        if self.pending_efficiency.len() < EFFICIENCY_BATCH_LIMIT {
            self.pending_efficiency.push(commit);
        }
    }

    /// 把攒着的选词和上屏效率交给 spool（排进队列，不等磁盘）：先一行 `typing_selections`，再一行 `typing_efficiency`，与 host-api `flush_selections` 先 `queue_selections` 再 `record_efficiency` 的顺序相同。`options` 是会话此刻的 Engine 选项，写线程用它查读音。尽力而为：队列满时丢掉，计进 `spool_dropped`。
    pub fn flush(&mut self, options: &EngineOptions) {
        let ranks = std::mem::take(&mut self.pending_selections);
        let commits = std::mem::take(&mut self.pending_efficiency);
        let Some(spool) = &self.spool else {
            return;
        };
        if ranks.iter().any(|count| *count > 0) {
            let payload = serde_json::to_value(SelectionsPayload { ranks })
                .expect("a selections payload serializes");
            let _ = spool.record(super::Kind::TypingSelections, payload);
        }
        if !commits.is_empty() {
            let _ = spool.record_efficiency(options, commits);
        }
    }

    /// 失焦和销毁会话时：[`Self::flush`]，再等写线程把它们写成段。
    pub fn finish(&mut self, options: &EngineOptions) {
        self.flush(options);
        if let Some(spool) = &self.spool {
            let _ = spool.flush();
        }
    }
}

/// 派发选择前从视图里读出要计效率的那个候选，与 host-api `Statistics::efficiency_candidate` 读法相同：没有组合串、输入码为空是联想上屏，来源属于整句学习的是整句上屏，按下的键是输入码里的字母和数字。找不到这个候选时为 `None`。
pub fn efficiency_commit(session: &InputSession, action: &Action) -> Option<EfficiencyCommit> {
    let id = match action {
        Action::Select(id) | Action::SelectAnyCandidate(id) => *id,
        _ => return None,
    };
    let view = session.runtime.view();
    let candidate = view
        .candidates
        .into_iter()
        .find(|candidate| candidate.id == id)?;
    Some(EfficiencyCommit {
        prediction: candidate.code.is_empty() && view.preedit.is_empty(),
        sentence: msime_engine::CandidateSource::from_u8(candidate.source)
            .is_some_and(msime_engine::CandidateSource::is_sentence_learning),
        typed_keys: candidate
            .code
            .chars()
            .filter(char::is_ascii_alphanumeric)
            .count() as u64,
        text: candidate.text,
    })
}

impl StatisticsHost for SpoolStatistics {
    type Efficiency = EfficiencyCommit;

    fn efficiency_candidate(
        &mut self,
        session: &InputSession,
        action: &Action,
    ) -> Option<EfficiencyCommit> {
        if !COUNTS_COMMIT_EFFICIENCY
            || !self.records(session.private_session(self.recorded_elsewhere))
        {
            return None;
        }
        efficiency_commit(session, action)
    }

    fn count_efficiency(&mut self, candidate: EfficiencyCommit) {
        self.count_efficiency_commit(candidate);
    }

    fn count_selection(&mut self, session: &InputSession, position: usize) {
        let private = session.private_session(self.recorded_elsewhere);
        self.count_selection_at(private, position, &session.options);
    }
}
