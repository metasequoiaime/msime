//! 内置剪贴板 `/` 指令（`/jtb`、`/clip`）在会话一侧的查询、缓存与原文上屏映射。
//!
//! 结构对称于 `plugin_commands.rs`：引擎认出指令与筛选关键字并生成 [`ClipboardCommandQuery`]，
//! 宿主读本地剪贴板历史后通过 [`InputSession::apply_clipboard_command_rows`] 写回单行预览与完整原文。
//! 列表里展示的是单行截断预览（`CandidateSource::Plugin`），选中上屏时从 `clipboard_rows` 取出完整原文。

use super::input::InputSession;
use crate::local::command::{RESULT_LIMIT, TEXT_UTF16_LIMIT};
use crate::types::{
    CandidateSource, ClipboardCommandQuery, ClipboardCommandRow, LocalInputMode, WordItem,
};

impl InputSession {
    /// 只在 `/` 模式、非专用英文、输入命中内置剪贴板指令、且当前预编辑串尚无缓存时返回 `Some`。
    pub(super) fn clipboard_command_query(&self) -> Option<ClipboardCommandQuery> {
        if self.dedicated_english || self.local_mode != LocalInputMode::Command {
            return None;
        }
        if self
            .clipboard_rows
            .as_ref()
            .is_some_and(|(preedit, _)| *preedit == self.local_preedit)
        {
            return None;
        }
        let code = self.local_preedit.get(1..)?;
        let (trigger, argument) = self.queries.clipboard_command_source(code)?;
        Some(ClipboardCommandQuery {
            session_id: self.online_requests.session_id,
            preedit: self.local_preedit.clone(),
            trigger: trigger.to_owned(),
            argument: argument.to_owned(),
        })
    }

    /// 把宿主筛选好的剪贴板行写进缓存并放到列表前面，有行时去掉兜底行。
    ///
    /// 按完整原文 `commit` 去重而不按截断后的 `preview` 去重：两条前缀相同但尾部不同的长记录都能保留并各自上屏对应原文。
    pub(super) fn apply_clipboard_command_rows(
        &mut self,
        query: &ClipboardCommandQuery,
        rows: &[ClipboardCommandRow],
    ) -> bool {
        if self.clipboard_command_query().as_ref() != Some(query) {
            return false;
        }
        let mut accepted: [Option<(&str, &str)>; RESULT_LIMIT] = [None; RESULT_LIMIT];
        let mut count = 0;
        for row in rows {
            if count == RESULT_LIMIT {
                break;
            }
            if !row.preview.trim().is_empty()
                && !row.preview.chars().any(char::is_control)
                && row.preview.encode_utf16().count() <= TEXT_UTF16_LIMIT
                && !row.commit.is_empty()
                && !row.commit.contains('\0')
                && !accepted[..count]
                    .iter()
                    .flatten()
                    .any(|(_, commit)| *commit == row.commit)
            {
                accepted[count] = Some((row.preview.as_str(), row.commit.as_str()));
                count += 1;
            }
        }
        let items: Vec<(WordItem, String)> = accepted
            .into_iter()
            .take(count)
            .flatten()
            .enumerate()
            .map(|(index, (preview, commit))| {
                (
                    WordItem::new(
                        query.trigger.clone(),
                        preview,
                        (count - index) as i64,
                        CandidateSource::Plugin,
                        "",
                    ),
                    commit.to_owned(),
                )
            })
            .collect();
        if !items.is_empty() {
            // 剪贴板行顶替兜底行；以后列表重建时由 `update_local_candidates` 从缓存放回。
            self.local_candidates
                .retain(|item| item.source != CandidateSource::Fallback);
            self.local_candidates
                .splice(0..0, items.iter().map(|(row, _)| row.clone()));
        }
        self.clipboard_rows = Some((query.preedit.clone(), items));
        true
    }

    /// 缓存的剪贴板行还属于当前预编辑串时放回列表前面，否则清掉缓存。
    pub(super) fn insert_cached_clipboard_rows(&mut self) {
        let Some((preedit, rows)) = &self.clipboard_rows else {
            return;
        };
        if *preedit != self.local_preedit {
            self.clipboard_rows = None;
            return;
        }
        if rows.is_empty() {
            return;
        }
        self.local_candidates
            .splice(0..0, rows.iter().map(|(row, _)| row.clone()));
    }

    /// 第 `index` 项候选对应的剪贴板完整原文；仅当处于 `/` 模式且缓存有效、来源和预览一致时返回。
    pub(super) fn clipboard_commit_text(&self, index: usize) -> Option<&str> {
        if self.local_mode != LocalInputMode::Command {
            return None;
        }
        let (preedit, rows) = self.clipboard_rows.as_ref()?;
        if *preedit != self.local_preedit {
            return None;
        }
        let item = self.local_candidates.get(index)?;
        if item.source != CandidateSource::Plugin {
            return None;
        }
        let (cached_item, commit) = rows.get(index)?;
        (cached_item.word == item.word).then_some(commit.as_str())
    }
}
