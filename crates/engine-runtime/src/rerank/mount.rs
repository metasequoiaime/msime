//! 进程级模型位置登记：独立会话只在没有显式路径时使用登记值，模型加载和设备预算仍由既有重排器负责。

use serde::Deserialize;
use std::path::Path;
use std::sync::{Mutex, OnceLock};

/// 宿主已经解析、核验的模型位置；ONNX 路径是包含 `rerank-model` 或 `rerank-model-small` 的根目录。
#[derive(Clone, Debug, Default, Deserialize, PartialEq, Eq)]
#[serde(default, deny_unknown_fields)]
pub struct ModelMount {
    pub rerank_models: Option<String>,
    pub settled_model: Option<String>,
}

#[derive(Debug, thiserror::Error)]
pub enum MountError {
    #[error("model paths must be absolute and contain no NUL")]
    InvalidPath,
    #[error("ONNX reranking is not compiled into this library")]
    Unsupported,
}

fn registry() -> std::sync::MutexGuard<'static, ModelMount> {
    static MOUNT: OnceLock<Mutex<ModelMount>> = OnceLock::new();
    MOUNT
        .get_or_init(Mutex::default)
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner)
}

/// 读取同一份登记快照；不加载模型、不改任何已有会话。
pub fn current() -> ModelMount {
    registry().clone()
}

/// 原子替换缺省位置。只有 ONNX 路径需要 `onnx`；落定句子模型在无 ONNX 构建中仍可使用。
pub fn mount(spec: ModelMount) -> Result<(), MountError> {
    for path in [&spec.rerank_models, &spec.settled_model]
        .into_iter()
        .flatten()
    {
        if !Path::new(path).is_absolute() || path.contains('\0') {
            return Err(MountError::InvalidPath);
        }
    }
    #[cfg(not(feature = "onnx"))]
    if spec.rerank_models.is_some() {
        return Err(MountError::Unsupported);
    }
    let mut installed = registry();
    if *installed != spec {
        release(&installed);
        *installed = spec;
    }
    Ok(())
}

/// 清空登记并放开全部 ONNX 进程缓存，包括显式路径加载的模型；已有会话的引用保持有效。
pub fn unmount() {
    let mut installed = registry();
    #[cfg(feature = "onnx")]
    super::onnx_cache::onnx_rerankers().release_all();
    *installed = ModelMount::default();
}

fn release(spec: &ModelMount) {
    #[cfg(feature = "onnx")]
    if let Some(root) = &spec.rerank_models {
        super::onnx_cache::onnx_rerankers().release(Path::new(root));
    }
    #[cfg(not(feature = "onnx"))]
    let _ = spec;
}
