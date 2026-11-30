//! 候选重排的进程级缓存与挂载策略，由 P1C-14 从 host-api 的 ffi.rs 搬入：整句模型的进程缓存（[`sentence`]，SENTENCE_MODELS）、逐键重排挂不挂、挂在哪里和随包句子模型的自测（[`keystroke`]）、进程里共用的 ONNX 重排器与 120 MiB 内存门槛（[`onnx_cache`]，RERANKERS，`onnx` 特性）、ONNX 模型从哪里找（[`loading`]）。各项都在这里平铺导出，host-api 的 ffi.rs 以原来的名字接回。
//!
//! 资源包按锁核对在宿主那边做：本模块只接收核对之后的资源包根目录（[`rerank_models_root`] 的 `installed_pack`），不读资源包的锁。

pub mod keystroke;
pub mod loading;
pub mod mount;
pub mod onnx_cache;
pub mod sentence;
pub mod session;

pub use keystroke::*;
pub use loading::*;
// 没开 `onnx` 时 onnx_cache 里没有东西可导出。
#[cfg(feature = "onnx")]
pub use onnx_cache::*;
pub use sentence::*;
