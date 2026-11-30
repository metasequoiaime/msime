//! 逐键重排的 ONNX 模型从哪里加载：随包资源目录旁边、安装目录、宿主指明的目录，或者状态目录下装好的资源包（宿主按资源包的锁核对之后，经 `installed_pack` 交进来；本 crate 不读资源包的锁）。由 P1C-14 从 host-api 的 ffi.rs 搬来；会话的后台加载（[`load_keyboard_reranker`]、[`load_settled_model`]）和随包落定重排模型的位置（[`bundled_settled_model`]）由 P1C-19 从 host-api 的 lib.rs 搬来。

#[cfg(feature = "onnx")]
use super::onnx_cache::{RERANK_MODEL_DIRECTORY, SMALL_RERANK_MODEL_DIRECTORY};
use super::{
    keyboard_reranker_for, sentence_model_settled, MountedReranker, RerankerMount,
    SETTLED_MODEL_FILE,
};
use crate::SentenceModel;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex, OnceLock};

/// 放 ONNX 重排模型的目录：随包资源目录的上一级，与 `settled-model/`、`language-dictionaries/` 一样是资源目录的兄弟。不放进资源目录本身，因为那里必须与词库锁逐项相符（`ResourceStore::verify` 只放过 `helpcodes/`），多一个目录整套资源就校验失败。
///
/// 那里没有模型时，再看内置音效包目录（`sound_packs`）的上一级。Linux 的安装包不带词库，`msime-linux-setup` 把它下载到用户自己的 `$XDG_DATA_HOME/msime-client/resources`，所以 `resources` 的上一级是用户目录，模型却装在 `/usr/share/msime-client/rerank-model`；两个宿主都按自己的安装位置把 `/usr/share/msime-client/sound-packs` 写成 `sound_packs`（Host API 已经据此找官方插件包，见 host-api 的 `key_sound::PluginRoots::new`），它的上一级就是安装目录。Windows 不这样找：那里的内置音效包在普通用户可写的数据目录里，旁边的目录不能当作安装包的东西。
///
/// 音效包目录的上一级也没有时（Android 发布包不带模型，体积上限放不下），用状态目录下装好的 `rerank-model-small` 资源包：资源包目录 `<state_root>/resource-packs/` 里的子目录名就是资源包 id，与 [`SMALL_RERANK_MODEL_DIRECTORY`] 相同，所以用的是资源包根目录。`installed_pack` 只在前两处都没有模型时才调用，返回那个根目录：宿主只交出与锁一致、完整发布的资源包（host-api 用 client-providers 的 `installed_file` 核对），没有时为 `None`。都没有时为 `None`，退回随包的句子模型。
#[cfg(feature = "onnx")]
pub fn rerank_models_root(
    resources: &str,
    bundle: Option<&str>,
    sound_packs: Option<&Path>,
    installed_pack: impl FnOnce() -> Option<PathBuf>,
) -> Option<PathBuf> {
    let bundled = bundle.filter(|path| !path.is_empty()).unwrap_or(resources);
    let holds_models = |root: &Path| {
        root.join(RERANK_MODEL_DIRECTORY).is_dir()
            || root.join(SMALL_RERANK_MODEL_DIRECTORY).is_dir()
    };
    if let Some(beside) = Path::new(bundled)
        .parent()
        .filter(|root| holds_models(root))
    {
        return Some(beside.to_path_buf());
    }
    #[cfg(not(target_os = "windows"))]
    if let Some(installed) = sound_packs
        .and_then(Path::parent)
        .filter(|root| holds_models(root))
    {
        return Some(installed.to_path_buf());
    }
    #[cfg(target_os = "windows")]
    let _ = sound_packs;
    installed_pack()
}

/// 会话此刻会从哪里挂 ONNX 重排模型：宿主指明了模型目录（`models`，HostOptions 的 `rerank_models`）就是那里，否则按 [`rerank_models_root`] 找（`installed_pack` 同那里，只在需要时调用）；没开 `onnx` 特性时总是 `None`，`installed_pack` 也不调用。[`super::keyboard_reranker`] 按它挂，聚焦时与上次挂的比较，资源包刚装好或被移除时换掉逐键重排。
pub fn onnx_rerank_source(
    resources: &str,
    bundle: Option<&str>,
    models: Option<&str>,
    sound_packs: Option<&Path>,
    installed_pack: impl FnOnce() -> Option<PathBuf>,
) -> Option<PathBuf> {
    #[cfg(feature = "onnx")]
    return match models {
        Some(models) => Some(PathBuf::from(models)),
        None => rerank_models_root(resources, bundle, sound_packs, installed_pack),
    };
    #[cfg(not(feature = "onnx"))]
    {
        let _ = (resources, bundle, models, sound_packs, installed_pack);
        None
    }
}

/// 会话此刻会从哪里挂 ONNX 重排模型，由宿主回答：参数依次是随包资源目录、`bundle`、宿主指明的模型目录（HostOptions 的 `rerank_models`）、内置音效包目录和状态目录，同 [`onnx_rerank_source`]。资源包按锁核对在宿主那边做，所以宿主交进来的是它自己包了核对的那个版本（host-api 的 `ffi::onnx_rerank_source`）。
pub type OnnxSourceFn =
    fn(&str, Option<&str>, Option<&str>, Option<&Path>, Option<&Path>) -> Option<PathBuf>;

/// 会话的模型在哪些目录里找：随包资源目录（`resources`）、`bundle`（EngineOptions 的 `helpcode_fallback_resources`）、内置音效包目录（`sound_packs`）和按需下载资源包所在的状态目录（`state_root`）。逐键重排的 ONNX 模型按它们经 [`OnnxSourceFn`] 找。
#[derive(Clone, Copy)]
pub struct RerankLocations<'a> {
    pub resources: &'a str,
    pub bundle: Option<&'a str>,
    pub sound_packs: Option<&'a Path>,
    pub state_root: Option<&'a Path>,
}

/// 后台加载落定重排模型的结果槽：加载完之前是空的，加载完是模型，模型不能用（文件坏了或版本不符）或没有模型时是 `None`。
pub type SettledModelSlot = Arc<OnceLock<Option<Arc<SentenceModel>>>>;

/// 后台挂好的逐键重排器：外层 `None` 是还在挂，`Some(None)` 是挂完了但这台设备上没有可挂的（没装模型、超出按键预算、线程起不来）。挂上的那个带着挂在哪里（按键上，或延后到停顿）。打分器只是 `Send`，所以用锁而不是 `OnceLock`。
pub type KeyboardRerankerSlot = Arc<Mutex<Option<Option<MountedReranker>>>>;

/// 在后台线程里挂逐键重排器（[`keyboard_reranker_for`]，开关开着；`pause` 是宿主会在停顿时重解，见 [`RerankerMount::KeystrokeOrPause`]），立即返回结果槽。ONNX 模型的来源（`onnx_source`，按 `locations` 和 `models`）也在那个线程里找。挂上之后还在同一个进程里再挂时共用已加载的那一份，只是第一次慢，见 [`super::session::SessionRerank::keyboard_reranker_loading`]。线程起不来时槽里直接是 `Some(None)`，会话照常输入，只是不排序。
pub fn load_keyboard_reranker(
    onnx_source: OnnxSourceFn,
    locations: RerankLocations<'_>,
    models: Option<&str>,
    configured: Option<&str>,
    pause: bool,
) -> KeyboardRerankerSlot {
    let slot: KeyboardRerankerSlot = Arc::new(Mutex::new(None));
    let resources = locations.resources.to_owned();
    let bundle = locations.bundle.map(str::to_owned);
    let models = models.map(str::to_owned);
    let sound_packs = locations.sound_packs.map(Path::to_path_buf);
    let state_root = locations.state_root.map(Path::to_path_buf);
    let configured = configured.map(str::to_owned);
    let loading = Arc::clone(&slot);
    let spawned = std::thread::Builder::new()
        .name("msime-keyboard-reranker".into())
        .spawn(move || {
            let mount = if pause {
                RerankerMount::KeystrokeOrPause
            } else {
                RerankerMount::Keystroke
            };
            let source = onnx_source(
                &resources,
                bundle.as_deref(),
                models.as_deref(),
                sound_packs.as_deref(),
                state_root.as_deref(),
            );
            let scorer =
                keyboard_reranker_for(mount, source.as_deref(), &resources, configured.as_deref());
            *loading
                .lock()
                .unwrap_or_else(std::sync::PoisonError::into_inner) = Some(scorer);
        });
    if spawned.is_err() {
        *slot
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner) = Some(None);
    }
    slot
}

/// 在后台线程里加载落定重排模型，立即返回结果槽。约 25 MB 的权重不能在输入线程上读：聚焦和按键都在那个线程上。`path` 为 `None`（模型被移除）时槽里直接是 `None`。线程起不来时同样放 `None`，会话照常输入，只是没有落定重排。
pub fn load_settled_model(resources: &str, path: Option<PathBuf>) -> SettledModelSlot {
    let slot: SettledModelSlot = Arc::new(OnceLock::new());
    let Some(path) = path else {
        let _ = slot.set(None);
        return slot;
    };
    let resources = resources.to_owned();
    let loading = Arc::clone(&slot);
    let spawned = std::thread::Builder::new()
        .name("msime-settled-model".into())
        .spawn(move || {
            let _ = loading.set(sentence_model_settled(&resources, path.to_str()));
        });
    if spawned.is_err() {
        let _ = slot.set(None);
    }
    slot
}

/// 随包的落定重排模型：HostOptions 记录的 `settled_model`，没记录时是资源目录里的那份（[`sentence_model_settled`] 的默认位置）。只认存在的文件。
pub fn bundled_settled_model(resources: &str, recorded: Option<&str>) -> Option<PathBuf> {
    let path = match recorded {
        Some(path) => PathBuf::from(path),
        None => Path::new(resources).join(SETTLED_MODEL_FILE),
    };
    if !path.is_absolute() {
        return None;
    }
    path.is_file().then_some(path)
}
