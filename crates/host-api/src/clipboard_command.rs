//! 内置剪贴板 `/` 指令（`/jtb`、`/clip`）在 host-api 一侧的提供者与隐私门控。
//!
//! 从本机 `clipboard_history.json` 读取条目（置顶与最新优先），按小写 ASCII 关键字做子串筛选，
//! 并将整理后的单行截断预览与完整原文交回 `InputRuntime`。
//! 密码框、隐私输入框、提权窗口、未确认字段、隐私会话、只读预览会话以及功能关闭时一律不返回任何历史，
//! 引擎在没有行时仅保留用户输入的原样兜底行。

use crate::lifecycle::{TRAIT_ELEVATED, TRAIT_KNOWN, TRAIT_PRIVATE, TRAIT_SECURE};
use msime_client_core::clipboard::ClipboardHistoryStore;
use msime_engine::format_clipboard_preview;
use msime_input_runtime::{ClipboardCommandProvider, ClipboardCommandRow};
use std::cell::RefCell;
use std::path::{Path, PathBuf};
use std::rc::Rc;

/// 与引擎 `local::command::RESULT_LIMIT` 对齐，避免读盘后构造多余候选。
const MAX_RESULTS: usize = 18;

/// 会话持有的剪贴板指令共享状态，由 `HostSession` 各生命周期与偏好入口更新。
#[derive(Debug)]
pub(crate) struct ClipboardCommandState {
    path: Option<PathBuf>,
    enabled: bool,
    limit: usize,
    preview: bool,
    private_session: bool,
    lifecycle_attached: bool,
    traits_confirmed: bool,
    traits_since_key: bool,
    ordinary_field: bool,
}

impl ClipboardCommandState {
    pub(crate) fn new(path: Option<PathBuf>, enabled: bool, limit: usize, preview: bool) -> Self {
        Self {
            path,
            enabled,
            limit,
            preview,
            private_session: false,
            lifecycle_attached: false,
            traits_confirmed: false,
            traits_since_key: false,
            ordinary_field: false,
        }
    }

    pub(crate) fn set_preferences(&mut self, enabled: bool, limit: usize) {
        self.enabled = enabled;
        self.limit = limit;
    }

    pub(crate) fn set_private_session(&mut self, private_session: bool) {
        self.private_session = private_session;
    }

    pub(crate) fn attach_lifecycle(&mut self) {
        self.lifecycle_attached = true;
    }

    pub(crate) fn traits_reported(&mut self, traits: u32) {
        self.ordinary_field = traits & TRAIT_KNOWN != 0
            && traits & (TRAIT_SECURE | TRAIT_PRIVATE | TRAIT_ELEVATED) == 0;
        self.traits_confirmed = true;
        self.traits_since_key = true;
    }

    pub(crate) fn key_reported(&mut self) {
        self.traits_confirmed = true;
        self.traits_since_key = false;
    }

    pub(crate) fn focus(&mut self, focused: bool) {
        if focused {
            self.traits_confirmed = self.traits_since_key;
            self.traits_since_key = false;
        } else {
            self.traits_since_key = false;
        }
    }

    fn allowed(&self) -> bool {
        if self.preview || self.private_session || !self.enabled {
            return false;
        }
        if self.lifecycle_attached && !(self.traits_confirmed && self.ordinary_field) {
            return false;
        }
        true
    }
}

/// 挂在 `Runtime` 上的剪贴板历史查询实现。
pub(crate) struct HostClipboardProvider(Rc<RefCell<ClipboardCommandState>>);

impl HostClipboardProvider {
    pub(crate) fn new(state: Rc<RefCell<ClipboardCommandState>>) -> Self {
        Self(state)
    }
}

impl ClipboardCommandProvider for HostClipboardProvider {
    fn provide(&mut self, argument: &str, out: &mut Vec<ClipboardCommandRow>) {
        let (allowed, path, limit) = match self.0.try_borrow() {
            Ok(state) => (state.allowed(), state.path.clone(), state.limit),
            Err(_) => return,
        };
        if !allowed {
            return;
        }
        let Some(path) = path else {
            return;
        };
        let mut store = ClipboardHistoryStore::open_with_limit(path, limit);
        if store.load().is_err() {
            return;
        }
        for entry in store.entries() {
            if out.len() >= MAX_RESULTS {
                break;
            }
            if !contains_ascii_case_insensitive(&entry.text, argument) {
                continue;
            }
            let Some(preview) = format_clipboard_preview(&entry.text) else {
                continue;
            };
            out.push(ClipboardCommandRow {
                preview,
                commit: entry.text.clone(),
            });
        }
    }
}

/// 解析桌面会话使用的本机剪贴板历史路径；显式 `clipboard_history_path` 优先，其次回退到绝对 `preferences_directory/clipboard_history.json`。
pub(crate) fn resolve_clipboard_path(
    explicit_path: Option<&str>,
    state_root: Option<&Path>,
) -> Option<PathBuf> {
    if let Some(explicit) = explicit_path
        .map(str::trim)
        .filter(|value| !value.is_empty())
    {
        let path = Path::new(explicit);
        if path.is_absolute() {
            return Some(if path.is_dir() {
                path.join("clipboard_history.json")
            } else {
                path.to_path_buf()
            });
        }
        return None;
    }
    state_root.map(|root| root.join("clipboard_history.json"))
}

fn contains_ascii_case_insensitive(haystack: &str, needle: &str) -> bool {
    if needle.is_empty() {
        return true;
    }
    let needle = needle.as_bytes();
    haystack
        .as_bytes()
        .windows(needle.len())
        .any(|window| window.eq_ignore_ascii_case(needle))
}
