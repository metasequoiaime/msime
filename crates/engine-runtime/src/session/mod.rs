//! 输入会话。偏好到 EngineOptions 的换算在 `options`（P1C-18 从 host-api 搬入）；其余子模块由各自的工作包填入。

pub mod actions;
pub mod commit_text;
pub mod dispatch;
pub mod focus;
pub mod host;
pub mod initial_tables;
pub mod modes;
pub mod online;
pub mod options;
pub mod standalone;
pub mod state;
pub mod statistics;
