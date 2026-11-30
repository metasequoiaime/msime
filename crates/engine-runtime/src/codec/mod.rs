//! 在线服务的 sans-IO 编解码器，宿主只执行传输与存储。

pub mod cloud_candidates;
pub mod cloud_query;
pub mod sse;

#[cfg(feature = "clipboard-codec")]
pub mod clipboard_e2e;
#[cfg(feature = "clipboard-codec")]
pub mod learning_e2e;

#[cfg(feature = "clipboard-codec")]
mod e2e;
#[cfg(feature = "clipboard-codec")]
pub use e2e::e2e_drive_json;
