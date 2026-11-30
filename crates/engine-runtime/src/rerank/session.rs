//! 会话的重排状态（SessionRerank），由 P1C-19 从 host-api 的 HostSession 字段搬入：逐键重排器挂在哪里、从哪里挂、是否在后台挂，落定重排模型是哪个文件、挂上没有、是否在后台加载。宿主在原来的时点调用这里的方法：建会话（[`SessionRerank::create`]）、输入空闲时换上后台挂好的模型（[`SessionRerank::apply_when_idle`]）、按新偏好重建 Engine 之后（[`SessionRerank::on_rebuild`]）和聚焦时看资源包（[`SessionRerank::on_focus_refresh`]）。
//!
//! 诊断行（`settled model attached` 等）由宿主写：每个方法都告诉宿主此刻该不该写，写什么由宿主看 `settled_model` 和 `settled_model_attached` 两个字段。资源包按锁核对也在宿主那边：落定重排模型的文件由宿主找好交进来，ONNX 模型的来源经宿主给的 [`OnnxSourceFn`] 找。

use super::loading::{
    load_keyboard_reranker, load_settled_model, KeyboardRerankerSlot, OnnxSourceFn,
    RerankLocations, SettledModelSlot,
};
use super::{keyboard_reranker, sentence_model_settled, MountedReranker};
use crate::{Reranker, Runtime};
use std::path::{Path, PathBuf};

/// 宿主在 HostOptions 和会话选项里为重排写下的东西，建会话时交给 [`SessionRerank::create`]。解析留在宿主。
pub struct SessionRerankOptions {
    /// HostOptions 的 `sentence_model`。
    pub sentence_model: Option<String>,
    /// 会话选项的 `keyboard_reranker` 不是 `false`。
    pub keyboard_reranker_allowed: bool,
    /// 会话选项的 `pause_rerank` 是 `true`。
    pub pause_rerank: bool,
    /// HostOptions 的 `rerank_models`。
    pub rerank_models: Option<String>,
    /// HostOptions 的 `settled_model`。
    pub settled_model: Option<String>,
}

/// 一个输入会话的重排状态。
pub struct SessionRerank {
    /// 宿主给的 ONNX 模型来源，见 [`OnnxSourceFn`]。
    onnx_source: OnnxSourceFn,
    /// HostOptions 记录的键盘模型路径（`sentence_model`），为 `None` 时用资源目录里的那份；`neural_keyboard` 在会话中途打开时按它加载逐键重排，见 [`super::keyboard_reranker`]。
    pub recorded_sentence_model: Option<String>,
    /// 上一次挂逐键重排时 ONNX 模型的来源目录（[`super::onnx_rerank_source`]），没有 ONNX 模型或没开特性时为 `None`。聚焦时与此刻的来源比较：设置应用刚装好（或移除了）`rerank-model-small` 资源包时重新挂。
    pub keyboard_reranker_source: Option<PathBuf>,
    /// 宿主在会话选项里写了 `keyboard_reranker: false`（镜像会话）时为 `false`：「增强」打开也不挂逐键重排。
    pub keyboard_reranker_allowed: bool,
    /// 宿主在会话选项里写了 `pause_rerank: true`：跑不进逐键预算时把模型延后到停顿，见 [`super::RerankerMount::KeystrokeOrPause`]。
    pub pause_rerank: bool,
    /// HostOptions 记录的 ONNX 重排模型目录（`rerank_models`），为 `None` 时在随包资源目录旁边找，见 [`super::keyboard_reranker`]。
    pub recorded_rerank_models: Option<String>,
    /// HostOptions 记录的落定重排模型路径（`settled_model`）：随包的模型优先于下载的资源包，见宿主的 `settled_model_file`。
    pub recorded_settled_model: Option<String>,
    /// 当前挂在 runtime 上的落定重排模型文件，没有模型时为 `None`。
    pub settled_model: Option<PathBuf>,
    /// runtime 上是否真挂着落定重排模型：`settled_model` 有路径而文件读不了或不是可用的模型时为 `false`。只用于诊断，不看 runtime 自己的槽，因为后台评分进行中模型被评分任务借走，槽是空的。
    pub settled_model_attached: bool,
    /// 逐键重排器在后台线程里挂（[`load_keyboard_reranker`]）：第一次挂要加载 ONNX 模型、自测打一页的耗时，大小两个都装着时各一遍，Mac 上一秒多，忙时更久，放在输入线程上会把这段时间里的按键全堵住，超过 IMK 的等待时限后应用把键当作没处理，原样插进文字（#10743）。挂好前照常打字、不排序；槽有值后，下一次输入空闲的 [`Self::apply_when_idle`] 换上并清掉这一项。为 `None` 时没有在挂的。
    pub keyboard_reranker_loading: Option<KeyboardRerankerSlot>,
    /// 聚焦时发现落定重排模型的文件变了（资源包刚装好或被移除），`settled_model` 已经更新，新模型在后台线程加载到这个槽里；槽有值后，下一次输入空闲的 [`Self::apply_when_idle`] 把它换上并清掉这一项。为 `None` 时没有待换的模型。
    pub settled_model_loading: Option<SettledModelSlot>,
}

impl SessionRerank {
    /// 建会话时的重排：`keyboard_enabled`（「增强」开着而且这个版本带模型）而宿主没有拒绝时逐键重排器在后台挂，挂好后由 [`Self::apply_when_idle`] 在输入空闲时换上；否则照旧当场放开。落定重排模型在这里同步加载（`settled_model_file` 按记录的 `settled_model` 找文件，由宿主核对资源包），挂上 runtime，`neural_desktop` 决定它跑不跑。
    ///
    /// 宿主随后在开关开着的输入会话里写一行模型接上没有（#10341），看 `settled_model` 和 `settled_model_attached` 两个字段。
    pub fn create(
        runtime: &mut Runtime,
        options: SessionRerankOptions,
        onnx_source: OnnxSourceFn,
        keyboard_enabled: bool,
        locations: RerankLocations<'_>,
        settled_model_file: impl FnOnce(Option<&str>) -> Option<PathBuf>,
        neural_desktop: bool,
    ) -> Self {
        let SessionRerankOptions {
            sentence_model,
            keyboard_reranker_allowed,
            pause_rerank,
            rerank_models,
            settled_model: recorded_settled_model,
        } = options;
        let keyboard_reranker_loading = if keyboard_reranker_allowed && keyboard_enabled {
            Some(load_keyboard_reranker(
                onnx_source,
                locations,
                rerank_models.as_deref(),
                sentence_model.as_deref(),
                pause_rerank,
            ))
        } else {
            release_keyboard_reranker(
                runtime,
                onnx_source,
                locations,
                rerank_models.as_deref(),
                sentence_model.as_deref(),
            );
            None
        };
        let keyboard_reranker_source = source_of(onnx_source, locations, rerank_models.as_deref());

        // The settled model is optional and independent: a resource set that ships only the small one behaves exactly as before, and one that ships both gets the fast model per keystroke and the large one when typing stops.
        // 随包的模型优先，没有时用已下载的 `settled-model` 资源包；会话打开后才装好的由 `on_focus_refresh` 接上。
        let settled_model = settled_model_file(recorded_settled_model.as_deref());
        let settled_reranker = settled_model
            .as_deref()
            .and_then(Path::to_str)
            .and_then(|path| sentence_model_settled(locations.resources, Some(path)))
            .map(Reranker::new);
        let settled_model_attached = settled_reranker.is_some();
        runtime.set_settled_reranker(settled_reranker);
        // Loaded whenever it is installed, run only while the desktop model preference is on; `apply_pending` follows later changes of the switch.
        runtime.set_settled_rerank_enabled(neural_desktop);
        Self {
            onnx_source,
            recorded_sentence_model: sentence_model,
            keyboard_reranker_source,
            keyboard_reranker_allowed,
            pause_rerank,
            recorded_rerank_models: rerank_models,
            recorded_settled_model,
            settled_model,
            settled_model_attached,
            keyboard_reranker_loading,
            settled_model_loading: None,
        }
    }

    /// 输入空闲时换上后台挂好的模型；只在 `runtime.is_idle()` 时调用（#10743）。落定重排模型不属于 Engine，换模型不用重建 Engine。约 25 MB 的权重由 [`Self::on_focus_refresh`] 起的后台线程加载，这里只在加载完之后换上，不在输入线程上读文件；还没加载完就留到下一次。后台挂好的逐键重排器同样在输入空闲时换上：组字中途换了打分器，整句池跟着变，正在看的候选会忽然重排。
    ///
    /// 换上了落定重排模型时返回 `true`，宿主随即写一行模型接上没有。
    pub fn apply_when_idle(&mut self, runtime: &mut Runtime) -> bool {
        let attached = self.keyboard_reranker_loading.as_ref().and_then(|slot| {
            slot.lock()
                .unwrap_or_else(std::sync::PoisonError::into_inner)
                .take()
        });
        if let Some(mounted) = attached {
            self.keyboard_reranker_loading = None;
            MountedReranker::mount(mounted, runtime);
        }
        if let Some(model) = self
            .settled_model_loading
            .as_ref()
            .and_then(|slot| slot.get().cloned())
        {
            self.settled_model_loading = None;
            self.settled_model_attached = model.is_some();
            runtime.set_settled_reranker(model.map(Reranker::new));
            return true;
        }
        false
    }

    /// 按新偏好重建 Engine 之后（`replace_engine_with_touch_layout` 和落定重排开关之后），逐键重排跟着「增强」开关（`keyboard_enabled`）走，但关着时放开而不是闲置：它跑在每一次按键里。开关变了才动：打开时在后台挂，关上时当场放开，并记下此刻的 ONNX 模型来源。`locations` 是新选项里的目录。
    pub fn on_rebuild(
        &mut self,
        runtime: &mut Runtime,
        keyboard_enabled: bool,
        locations: RerankLocations<'_>,
    ) {
        let keyboard = self.keyboard_reranker_allowed && keyboard_enabled;
        if keyboard != (runtime.has_reranker() || self.keyboard_reranker_loading.is_some()) {
            if keyboard {
                self.keyboard_reranker_loading = Some(load_keyboard_reranker(
                    self.onnx_source,
                    locations,
                    self.recorded_rerank_models.as_deref(),
                    self.recorded_sentence_model.as_deref(),
                    self.pause_rerank,
                ));
            } else {
                self.keyboard_reranker_loading = None;
                release_keyboard_reranker(
                    runtime,
                    self.onnx_source,
                    locations,
                    self.recorded_rerank_models.as_deref(),
                    self.recorded_sentence_model.as_deref(),
                );
            }
            self.keyboard_reranker_source = source_of(
                self.onnx_source,
                locations,
                self.recorded_rerank_models.as_deref(),
            );
        }
    }

    /// 后台还在加载换上的落定重排模型：这时不写「模型接上没有」，加载完换上时（[`Self::apply_when_idle`]）再写。
    pub fn settled_model_pending(&self) -> bool {
        self.settled_model_loading.is_some()
    }

    /// 聚焦时看资源包：落定重排模型的文件（`settled_model`，宿主按记录的 `settled_model` 和资源包找好）变了就起一个后台线程加载它（经 `sentence_model_settled` 的共享缓存），加载完之后由某次输入空闲的 [`Self::apply_when_idle`] 换上。「增强」开着（`keyboard_enabled`）时，设置应用可能刚装好（或移除了）逐键重排模型的资源包（Android 的 `rerank-model-small`）：来源变了就重新挂，随包的句子模型换成 ONNX 模型，或反过来。聚焦本身不读模型文件。
    pub fn on_focus_refresh(
        &mut self,
        settled_model: Option<PathBuf>,
        keyboard_enabled: bool,
        locations: RerankLocations<'_>,
    ) {
        if settled_model != self.settled_model {
            self.settled_model = settled_model;
            self.settled_model_loading = Some(load_settled_model(
                locations.resources,
                self.settled_model.clone(),
            ));
        }
        if self.keyboard_reranker_allowed && keyboard_enabled {
            let source = source_of(
                self.onnx_source,
                locations,
                self.recorded_rerank_models.as_deref(),
            );
            if source != self.keyboard_reranker_source {
                // 新模型挂好之前沿用旧的，见 `keyboard_reranker_loading`。
                self.keyboard_reranker_loading = Some(load_keyboard_reranker(
                    self.onnx_source,
                    locations,
                    self.recorded_rerank_models.as_deref(),
                    self.recorded_sentence_model.as_deref(),
                    self.pause_rerank,
                ));
                self.keyboard_reranker_source = source;
            }
        }
    }
}

/// `onnx_source` 按 `locations` 和宿主指明的模型目录 `models` 找到的 ONNX 模型来源。
fn source_of(
    onnx_source: OnnxSourceFn,
    locations: RerankLocations<'_>,
    models: Option<&str>,
) -> Option<PathBuf> {
    onnx_source(
        locations.resources,
        locations.bundle,
        models,
        locations.sound_packs,
        locations.state_root,
    )
}

/// 「增强」关着或宿主不要时当场放开逐键重排：已加载的 ONNX 模型从进程缓存里放掉，runtime 上不挂打分器（[`keyboard_reranker`] 的 `enabled` 为 `false`）。
fn release_keyboard_reranker(
    runtime: &mut Runtime,
    onnx_source: OnnxSourceFn,
    locations: RerankLocations<'_>,
    models: Option<&str>,
    configured: Option<&str>,
) {
    let source = source_of(onnx_source, locations, models);
    runtime.set_candidate_scorer(keyboard_reranker(
        false,
        source.as_deref(),
        locations.resources,
        configured,
    ));
}
