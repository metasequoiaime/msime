//! The C ABI other IME hosts link against.
//!
//! Every function here is a thin shim: it validates the pointers and lengths it
//! was handed, calls into the crate's own logic, and hands back an owned JSON
//! string the caller frees with `msime_client_string_free`. Keeping them in one
//! file separates "what the library does" from "how a foreign caller reaches
//! it", which is the boundary the header in include/ describes.
//!
//! `#[no_mangle]` exports the symbol regardless of which module it sits in, so
//! moving these out of the crate root does not change the ABI.

use crate::*;

/// The `msime_client_view` bytes, see `InputSession::view_value`.
pub(crate) fn serialized_runtime_view(session: &HostSession) -> Result<Value, String> {
    session.input.view_value()
}

pub(crate) unsafe fn with_bounded_bytes<T>(
    pointer: *const u8,
    length: usize,
    maximum: usize,
    invalid: &'static str,
    operation: impl FnOnce(&[u8]) -> Result<T, String>,
) -> Result<T, String> {
    if pointer.is_null() || length > maximum {
        return Err(invalid.into());
    }
    operation(unsafe { std::slice::from_raw_parts(pointer, length) })
}

pub(crate) fn absolute_path(value: &str) -> bool {
    Path::new(value).is_absolute()
}

#[cfg(unix)]
pub(crate) fn parse_absolute_socket_path(bytes: &[u8]) -> Result<&str, String> {
    parse_absolute_path(
        bytes,
        "socket path is not UTF-8",
        "socket path must be absolute",
    )
}

pub(crate) fn parse_absolute_path<'a>(
    bytes: &'a [u8],
    invalid_utf8: &'static str,
    non_absolute: &'static str,
) -> Result<&'a str, String> {
    let path = std::str::from_utf8(bytes).map_err(|_| invalid_utf8.to_owned())?;
    absolute_path(path)
        .then_some(path)
        .ok_or_else(|| non_absolute.to_owned())
}

// 候选重排的进程缓存与挂载策略在 `msime_engine_runtime::rerank`（P1C-14）。这里以原来的名字接回：会话模块、`lib.rs` 和测试照旧经 `ffi::` 取用。资源包要按锁核对（client-providers 的 `resource_packs::installed_file`），这一步留在宿主，核对后的资源包根目录交给 engine-runtime。
pub(crate) use msime_engine_runtime::rerank::SETTLED_MODEL_FILE;
#[cfg(test)]
pub(crate) use msime_engine_runtime::rerank::{
    bundled_keyboard_reranker, sentence_model_path, KEYSTROKE_RERANK_LIMIT_MS,
    MAX_SENTENCE_MODEL_BYTES, SENTENCE_MODEL_FILE,
};
#[cfg(all(test, feature = "onnx-rerank"))]
pub(crate) use msime_engine_runtime::rerank::{
    defers_to_pause, sentence_model, sentence_pool_for, AttachedOnnxReranker, OnnxAttach,
    OnnxRerankers, RerankerMount, SharedOnnxScorer, LARGE_RERANK_MODEL_MIN_AVAILABLE,
    PAUSE_HOST_KEYSTROKE_PAGE_MS, PAUSE_RERANK_LIMIT_MS, RERANK_MODEL_DIRECTORY,
    SMALL_RERANK_MODEL_DIRECTORY,
};

/// 逐键重排器，见 [`msime_engine_runtime::rerank::keyboard_reranker`]。ONNX 模型从哪里挂按 [`onnx_rerank_source`] 先算好交过去。会话经 `SessionRerank` 走同一条路，这个名字只留给测试。
#[cfg(test)]
pub(crate) fn keyboard_reranker(
    enabled: bool,
    resources: &str,
    bundle: Option<&str>,
    models: Option<&str>,
    sound_packs: Option<&Path>,
    state_root: Option<&Path>,
    configured: Option<&str>,
) -> Option<Box<dyn msime_input_runtime::CandidateScorer>> {
    let source = onnx_rerank_source(resources, bundle, models, sound_packs, state_root);
    msime_engine_runtime::rerank::keyboard_reranker(
        enabled,
        source.as_deref(),
        resources,
        configured,
    )
}

/// 放 ONNX 重排模型的目录，见 [`msime_engine_runtime::rerank::rerank_models_root`]：随包资源目录旁边或安装目录都没有模型时，用 `state_root` 下装好的 `rerank-model-small` 资源包（[`installed_small_rerank_pack`]）。会话经 [`onnx_rerank_source`] 走同一条路，这个名字只留给测试。
#[cfg(all(test, feature = "onnx-rerank"))]
pub(crate) fn rerank_models_root(
    resources: &str,
    bundle: Option<&str>,
    sound_packs: Option<&Path>,
    state_root: Option<&Path>,
) -> Option<PathBuf> {
    msime_engine_runtime::rerank::rerank_models_root(resources, bundle, sound_packs, || {
        installed_small_rerank_pack(state_root)
    })
}

/// 会话此刻会从哪里挂 ONNX 重排模型，见 [`msime_engine_runtime::rerank::onnx_rerank_source`]；没开 `onnx-rerank` 特性时总是 `None`。[`keyboard_reranker`] 按它挂，聚焦时与上次挂的比较，资源包刚装好或被移除时换掉逐键重排。
pub(crate) fn onnx_rerank_source(
    resources: &str,
    bundle: Option<&str>,
    models: Option<&str>,
    sound_packs: Option<&Path>,
    state_root: Option<&Path>,
) -> Option<PathBuf> {
    #[cfg(feature = "onnx-rerank")]
    return msime_engine_runtime::rerank::onnx_rerank_source(
        resources,
        bundle,
        models,
        sound_packs,
        || installed_small_rerank_pack(state_root),
    );
    #[cfg(not(feature = "onnx-rerank"))]
    {
        let _ = (resources, bundle, models, sound_packs, state_root);
        None
    }
}

/// `state_root` 下装好的 `rerank-model-small` 资源包的根目录：资源包目录 `<state_root>/resource-packs/` 里的子目录名就是资源包 id，与 `SMALL_RERANK_MODEL_DIRECTORY` 相同，所以返回的是资源包根目录。只认与锁一致、完整发布的资源包（`installed_file`）；没有时为 `None`。
#[cfg(feature = "onnx-rerank")]
fn installed_small_rerank_pack(state_root: Option<&Path>) -> Option<PathBuf> {
    use msime_client_providers::resource_packs::{self, ResourcePack};
    let state_root = state_root?;
    resource_packs::installed_file(state_root, ResourcePack::RerankModelSmall, "lm_step.ort")
        .map(|_| resource_packs::root(state_root))
}

pub mod account;
pub mod ai_skin;
pub mod aliyun_translation;
pub mod android_data;
pub mod candidate_colors;
pub mod candidates;
pub mod chat_stream;
pub mod cloud_dictionary;
pub mod cloud_sync;
pub mod community;
pub mod credentials;
pub mod dictionary_sync;
pub mod google;
#[cfg(not(target_os = "android"))]
pub mod handwriting;
pub mod harmony_settings;
pub mod host;
pub mod input;
pub mod ios_settings;
pub mod lifecycle;
pub mod local_translation;
pub mod mcp;
pub mod moderation;
pub mod pack_downloads;
pub mod plugins;
pub mod providers;
pub mod reporting;
pub mod session;
pub mod session_store;
pub mod settled;
pub mod skin_image;
pub mod spacing;
pub mod translation;
pub mod user_words;
pub mod voice;
#[cfg(windows)]
pub mod windows_handwriting;
#[cfg(windows)]
pub mod windows_voice;

#[cfg(test)]
mod preference_schema_tests;

// Every export has always been reachable at the crate root; the domain split
// below is for readers, not for callers, so each module is flattened back out.
pub use aliyun_translation::*;
pub use android_data::*;
pub use candidate_colors::*;
pub use candidates::*;
pub use credentials::*;
pub use dictionary_sync::*;
pub use host::*;
pub use input::*;
pub use lifecycle::*;
pub use local_translation::*;
pub use mcp::*;
pub use pack_downloads::*;
pub use plugins::*;
pub use providers::*;
pub use session::*;
pub use settled::*;
pub use skin_image::*;
pub use translation::*;
pub use user_words::*;
pub use voice::*;
#[cfg(windows)]
pub use windows_handwriting::*;
#[cfg(windows)]
pub use windows_voice::*;
