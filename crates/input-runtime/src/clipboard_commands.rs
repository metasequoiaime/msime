//! 内置剪贴板 `/` 指令（`/jtb`、`/clip`）在输入运行时一侧的提供者与原文映射。
//!
//! 仅在派发类调用（`dispatch_live`）中向宿主提供者查询一次；旁路调用（`all_candidates`、
//! `apply_translations` 等）不触发查询，沿用引擎按预编辑串缓存的结果。

use crate::*;

/// 宿主实现的剪贴板指令提供者：根据触发词后面的小写筛选关键字 `argument`，
/// 将匹配的剪贴板预览行与完整原文写入 `out`。
///
/// 只在派发类调用里被调用；实现不得回调 `Runtime`。
pub trait ClipboardCommandProvider {
    fn provide(&mut self, argument: &str, out: &mut Vec<ClipboardCommandRow>);
}

impl<E: InputEngine> Runtime<E> {
    /// 挂上或去掉内置剪贴板 `/` 指令的提供者。
    pub fn set_clipboard_command_provider(
        &mut self,
        provider: Option<Box<dyn ClipboardCommandProvider>>,
    ) {
        self.clipboard_commands = provider;
    }

    /// `refresh` 开头、取快照之前调用：仅在派发类调用、挂着提供者且引擎有未缓存的剪贴板指令查询时询问。
    pub(crate) fn run_clipboard_command_provider(&mut self) {
        if !self.dispatch_live {
            return;
        }
        let Some(provider) = self.clipboard_commands.as_mut() else {
            return;
        };
        let Some(query) = self.engine.clipboard_command_query() else {
            return;
        };
        self.clipboard_command_rows.clear();
        provider.provide(&query.argument, &mut self.clipboard_command_rows);
        self.engine
            .apply_clipboard_command_rows(&query, &self.clipboard_command_rows);
        self.clipboard_command_rows.clear();
    }

    /// 在 `self.cached` 刷新之后同步引擎各行对应的剪贴板完整原文；非剪贴板快照保持空表，零额外分配。
    pub(crate) fn refresh_clipboard_commit_texts(&mut self) {
        self.clipboard_commit_texts.clear();
        if self.cached.local_mode != "command" {
            return;
        }
        let count = self.cached.candidates.len();
        let has_clipboard =
            (0..count).any(|index| self.engine.clipboard_commit_text(index).is_some());
        if !has_clipboard {
            return;
        }
        self.clipboard_commit_texts.reserve(count);
        for index in 0..count {
            self.clipboard_commit_texts.push(
                self.engine
                    .clipboard_commit_text(index)
                    .unwrap_or_default()
                    .to_owned(),
            );
        }
    }

    /// 呈现座位 `seat` 上如果是剪贴板行，返回其选中上屏的完整原文。
    pub(crate) fn clipboard_commit_text_at(&self, seat: usize) -> Option<&str> {
        if self.clipboard_commit_texts.is_empty() {
            return None;
        }
        let text = self.clipboard_commit_texts.get(self.engine_index(seat))?;
        (!text.is_empty()).then_some(text.as_str())
    }

    /// 当前快照里是否包含剪贴板候选行。
    pub(crate) fn has_clipboard_rows(&self) -> bool {
        !self.clipboard_commit_texts.is_empty()
    }

    /// 这次上屏是否来自剪贴板指令行；繁体模式下同样保持剪贴板原文不转换。
    pub(crate) fn commits_clipboard_row(&self) -> bool {
        self.selected_clipboard
            && self
                .facts
                .selection
                .is_some_and(|selection| selection.outcome == SelectionOutcome::Committed)
    }
}
