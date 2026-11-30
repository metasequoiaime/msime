//! 逐键重排的挂载策略：「增强」开着时挂哪一个模型、挂在按键上还是延后到停顿、跑不进逐键预算时不挂，以及随包句子模型的自测。由 P1C-14 从 host-api 的 ffi.rs 搬来；ONNX 模型从哪里挂（[`super::onnx_rerank_source`]）由调用方先算好，作为 `onnx_source` 交进来。

#[cfg(feature = "onnx")]
use super::onnx_cache::{onnx_reranker, onnx_rerankers, OnnxAttach, SharedOnnxScorer};
use super::sentence::{sentence_model, sentence_model_path};
use crate::{CandidateScorer, Reranker, Runtime, SentenceModel};
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex, OnceLock};

/// The per-keystroke reranker, only while `enabled`: the keyboard model switch (`neural_keyboard`, 整句联想「增强」) is on and the edition ships the model (`keyboard_reranker_enabled`). It is the only layer that switch mounts; the Engine's own keyboard-model rerank stays off.
///
/// 这个开关默认开（见 `.agents/notes/implemented/feature/2026-11-02-keystroke-reranker-default-on.md`），所以挂不挂由这台设备跑不跑得进逐键预算决定，而不是由开关决定：模型跑在每一次 `character` 调用里、就在宿主打字的线程上，跑不进预算时快打会落后、丢键（2026-10 安卓上的事故）。挂上之前先用 [`KEYSTROKE_RERANK_LIMIT_MS`] 量它打一页重负载，超过就不挂，诊断写 `keyboard reranker over budget`，这台设备上「增强」与「标准」相同。开关关着时模型根本不加载。
///
/// 编译时打开了 `onnx`、`onnx_source` 又给了放模型的目录（[`super::onnx_rerank_source`]，那里有 [`super::RERANK_MODEL_DIRECTORY`] 或 [`super::SMALL_RERANK_MODEL_DIRECTORY`]）时用那个模型（ONNX Runtime 后端，大小两档按自测速度选，见 [`super::OnnxRerankers::attach`]）；ONNX 模型在但连小的也超过上限时不再退到随包的句子模型——它在同一台设备上只会更慢（Pixel 3 XL 上 6x256 一页约 10 ms，随包 `model-v1` 约 60 ms）。ONNX 模型一个都读不了、或者本来就没有时（32 位的安卓与鸿蒙、Win7 这些没有 ONNX Runtime 产物的构建），用随包的句子模型，同样先量（[`bundled_keyboard_reranker`]）。`onnx_source` 怎么定（随包资源目录旁边、安装目录、宿主指明的 `rerank_models`，或者状态目录下装好的 `rerank-model-small` 资源包）见 [`super::onnx_rerank_source`] 和 [`super::rerank_models_root`]；没开 `onnx` 特性时它总是 `None`。`resources` 和 `configured` 定随包句子模型的路径（[`sentence_model_path`]）。
///
/// 开关打开时写一行诊断，说挂上的是哪一个、或者为什么没挂（见 [`report_keyboard_reranker`]）。
pub fn keyboard_reranker(
    enabled: bool,
    onnx_source: Option<&Path>,
    resources: &str,
    configured: Option<&str>,
) -> Option<Box<dyn CandidateScorer>> {
    let mount = if enabled {
        RerankerMount::Keystroke
    } else {
        RerankerMount::Off
    };
    keyboard_reranker_for(mount, onnx_source, resources, configured)
        .map(MountedReranker::into_scorer)
}

/// 宿主要的逐键重排挂法。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum RerankerMount {
    /// 「增强」关着，或者宿主不要（镜像会话）：不挂，已加载的放开。
    Off,
    /// 只挂在按键上，跑不进 [`KEYSTROKE_RERANK_LIMIT_MS`] 就不挂。
    Keystroke,
    /// 宿主停顿时会调 `msime_client_start_settled_rerank`（HostOptions 的 `pause_rerank`）：跑得进逐键预算（一页不超过 [`PAUSE_HOST_KEYSTROKE_PAGE_MS`]）挂在按键上，跑不进就延后到停顿，一页超过 [`PAUSE_RERANK_LIMIT_MS`] 才不挂。
    KeystrokeOrPause,
}

/// 挂上的逐键重排器，挂在哪里：按键上（`Runtime::set_candidate_scorer`），还是延后到宿主停顿时（`Runtime::set_deferred_scorer`）。
pub enum MountedReranker {
    Keystroke(Box<dyn CandidateScorer>),
    // 只有 ONNX 模型会延后；未编入 ONNX Runtime 的构建不会创建这一项。
    #[cfg_attr(not(feature = "onnx"), allow(dead_code))]
    Pause(Box<dyn CandidateScorer>),
}

impl MountedReranker {
    /// 挂到 `runtime` 上；`None` 拿掉按键上和延后的两个。
    pub fn mount(mounted: Option<Self>, runtime: &mut Runtime) {
        match mounted {
            Some(Self::Pause(scorer)) => runtime.set_deferred_scorer(Some(scorer)),
            Some(Self::Keystroke(scorer)) => runtime.set_candidate_scorer(Some(scorer)),
            None => runtime.set_candidate_scorer(None),
        }
    }

    fn into_scorer(self) -> Box<dyn CandidateScorer> {
        match self {
            Self::Keystroke(scorer) | Self::Pause(scorer) => scorer,
        }
    }
}

/// 一页要 `page_ms` 的模型在 `mount` 这样的宿主上是不是延后到停顿：只有停顿时重解的宿主、而且一页超过 [`PAUSE_HOST_KEYSTROKE_PAGE_MS`]。
#[cfg(feature = "onnx")]
pub fn defers_to_pause(mount: RerankerMount, page_ms: f64) -> bool {
    mount == RerankerMount::KeystrokeOrPause && page_ms > PAUSE_HOST_KEYSTROKE_PAGE_MS
}

/// 同 [`keyboard_reranker`]，按 `mount` 决定挂在按键上还是延后到停顿。
///
/// 停顿时重解的宿主（[`RerankerMount::KeystrokeOrPause`]）上，ONNX 模型一页超过 [`PAUSE_HOST_KEYSTROKE_PAGE_MS`] 时延后：按键上不挂，引擎照没有模型时那样解码，宿主停顿时 runtime 才带着它重解一遍（`Runtime::settle_deferred_scorer`），诊断写 `keyboard reranker at pause`，细节是原来那一档的类别和细节。随包的句子模型不延后：它只在按键上挂，照旧按 [`KEYSTROKE_RERANK_LIMIT_MS`] 决定挂不挂。
pub fn keyboard_reranker_for(
    mount: RerankerMount,
    onnx_source: Option<&Path>,
    resources: &str,
    configured: Option<&str>,
) -> Option<MountedReranker> {
    if mount == RerankerMount::Off {
        #[cfg(feature = "onnx")]
        if let Some(root) = onnx_source {
            onnx_rerankers().release(root);
        }
        return None;
    }
    #[cfg(feature = "onnx")]
    if let Some(root) = onnx_source {
        let pause = mount == RerankerMount::KeystrokeOrPause;
        let limit = if pause {
            PAUSE_RERANK_LIMIT_MS
        } else {
            KEYSTROKE_RERANK_LIMIT_MS
        };
        match onnx_reranker(root, limit) {
            OnnxAttach::Attached(attached) => {
                let scorer: Box<dyn CandidateScorer> =
                    Box::new(SharedOnnxScorer::new(attached.scorer));
                if defers_to_pause(mount, attached.page_ms) {
                    report_keyboard_reranker(
                        KEYBOARD_RERANKER_AT_PAUSE,
                        &format!("{}: {}", attached.category, attached.detail),
                    );
                    return Some(MountedReranker::Pause(scorer));
                }
                report_keyboard_reranker(attached.category, &attached.detail);
                return Some(MountedReranker::Keystroke(scorer));
            }
            OnnxAttach::OverLimit(detail) => {
                report_keyboard_reranker(KEYBOARD_RERANKER_OVER_BUDGET, &detail);
                return None;
            }
            OnnxAttach::Unavailable => {}
        }
    }
    #[cfg(not(feature = "onnx"))]
    let _ = onnx_source;
    bundled_keyboard_reranker(resources, configured, KEYSTROKE_RERANK_LIMIT_MS)
        .map(MountedReranker::Keystroke)
}

/// 诊断类别：这台设备上模型打一页重负载超过 [`KEYSTROKE_RERANK_LIMIT_MS`]，没挂逐键重排。
pub const KEYBOARD_RERANKER_OVER_BUDGET: &str = "keyboard reranker over budget";

/// 诊断类别：模型挂上了，但这台设备跑不进逐键预算，延后到宿主停顿时才用（[`RerankerMount::KeystrokeOrPause`]）。细节是原来那一档的类别和细节。
#[cfg(feature = "onnx")]
pub const KEYBOARD_RERANKER_AT_PAUSE: &str = "keyboard reranker at pause";

/// 默认挂上的逐键重排模型打一页重负载（32 字上文、9 个 6 字候选、37 个新前缀，与 `OnnxScorer::calibrate` 同一页）最多花这么多毫秒，超过就不挂。
///
/// 逐键预算是整键 p95 ≤ 10 ms。这一页是长句尾部那种按键，比平常重：2026-11-02 在同一台机器上量，它是真实运行时里重排开销 p95 的 1.4 到 1.7 倍——Pixel 3 XL 上随包 `model-v1` 一页 60–68 ms、重排开销 p95 36 ms，6x256（四线程）一页 9.8–10.4 ms、重排开销 p95 6.9 ms（整键 9.3 ms）；Mac（M 系列）上 `model-v1` 一页 6.2–6.4 ms。所以上限取 10 ms 的 1.5 倍：一页 15 ms 以内对应重排开销 p95 约 10 ms 以内。拿 10 ms 直接卡这一页会让 Pixel 3 XL 的 6x256 在线上来回跳，而它的整键 p95 本来就在预算之内。
///
/// 量出来：Mac 和 iPhone 17 的 8x448、iPhone XR 与 Pixel 3 XL 的 6x256、Mac 的 `model-v1` 都挂；Pixel 3 XL 这类老安卓手机上的 `model-v1` 不挂。与 [`super::LARGE_RERANK_MODEL_BUDGET_MS`]（大小两档之间换档的线，量的是同一页）是两件事：那条线决定用哪一档，这条线决定挂不挂。
pub const KEYSTROKE_RERANK_LIMIT_MS: f64 = 15.0;

/// 停顿时重解的宿主上（[`RerankerMount::KeystrokeOrPause`]），ONNX 模型一页超过这么多毫秒就不挂在按键上，延后到停顿。
///
/// 整句打字时真实的逐键开销比这一页重：2026-11-04 在华为畅享 90 Plus（Kirin 8000，鸿蒙，两线程）上用触摸屏注入打 typing-chat-v1 的整句（59 条、1698 键），6x256 一页自测 5–11.5 ms，整键 p95 19.5 ms，不挂模型 6.5 ms，模型的开销 p95 约是一页的 1.6 倍，而 `SENTENCE_POOL_COST`（onnx_cache.rs）的手机系数（Pixel 3 XL、分段打）是 0.72。手机按键预算 10 ms、引擎自己的尾部 3.5 ms，留给模型 6.5 ms，按 1.6 倍算一页要在 4 ms 之内。
#[cfg(feature = "onnx")]
pub const PAUSE_HOST_KEYSTROKE_PAGE_MS: f64 = 4.0;

/// 停顿时重解的宿主上，ONNX 模型一页超过这么多毫秒就连停顿也不挂。停顿时的重解在宿主的会话线程上跑，从头解码、带着模型给整句打分，大约是几页的量；同一台畅享 90 Plus 刚装完应用时自测一页量到过 26.5 ms，平常 5–11 ms，这条线让它在忙的那一刻也照样挂上，比它慢四五倍的设备才不挂。
#[cfg(feature = "onnx")]
pub const PAUSE_RERANK_LIMIT_MS: f64 = 60.0;

/// 量一页时用的 64 个字：常用汉字，随包 `model-v1` 的字表里都有。前 32 个当上文，其余拼候选。模型不认识的字按未知字编码，算的量一样。
const CALIBRATION_CHARACTERS: &str =
    "的一是在不了有和人这中大为上个国我以要他时来用们生到作地于出就分对成会可主发年动同工也能下过子说产种面而方后多定行学法所民得经十";

/// 随包句子模型打一页重负载的毫秒数：每次换一个新的 [`Reranker`]（不带前缀缓存），先编码上文、只量按键那一步；预热一次再取 3 次的中位数，与 `OnnxScorer::calibrate` 同一页、同一口径。第一次就超过上限两倍时不再量下去：结论不会变，老手机上每多量一次就多卡宿主线程六七十毫秒。
fn calibrate_bundled(model: &Arc<SentenceModel>) -> f64 {
    let ids: Vec<char> = CALIBRATION_CHARACTERS.chars().take(64).collect();
    let context: String = ids[..32].iter().collect();
    let mut times = Vec::new();
    for run in 0..4 {
        let page: Vec<String> = (0..9)
            .map(|c| {
                let head = ids[32 + run];
                let rest = (0..5).map(|t| ids[36 + (c * 3 + t + run * 7) % 28]);
                std::iter::once(head).chain(rest).collect()
            })
            .collect();
        let texts: Vec<&str> = page.iter().map(String::as_str).collect();
        let mut reranker = Reranker::new(Arc::clone(model));
        reranker.log_probabilities(&context, &texts[..1]);
        let started = std::time::Instant::now();
        let scored = reranker.log_probabilities(&context, &texts);
        let elapsed = started.elapsed().as_secs_f64() * 1000.0;
        if scored.len() != texts.len() {
            return f64::INFINITY;
        }
        if run > 0 {
            if elapsed > 2.0 * KEYSTROKE_RERANK_LIMIT_MS {
                return elapsed;
            }
            times.push(elapsed);
        }
    }
    times.sort_by(f64::total_cmp);
    times[times.len() / 2]
}

/// 随包句子模型在这个进程里量过的结果，按模型路径记：同一个路径的模型在进程里只加载一次（[`sentence_model`]），量一次就够，之后每个会话直接按结论挂或不挂，老手机上不再为它卡一次。
fn bundled_calibration(path: &Path, model: &Arc<SentenceModel>) -> f64 {
    static MEASURED: OnceLock<Mutex<std::collections::HashMap<PathBuf, f64>>> = OnceLock::new();
    let mut measured = MEASURED
        .get_or_init(Mutex::default)
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner);
    *measured
        .entry(path.to_path_buf())
        .or_insert_with(|| calibrate_bundled(model))
}

/// 随包句子模型（`model-v1`，纯 Rust 参考实现）当逐键重排器：先量这台设备上它打一页重负载要多久，不超过 `limit_ms` 才挂。没有 ONNX Runtime 的构建（32 位的安卓与鸿蒙、Win7）和还没带上 ONNX 模型的宿主走这里；Mac 上一页约 6 ms，挂；Pixel 3 XL 上约 60 ms，不挂。
pub fn bundled_keyboard_reranker(
    resources: &str,
    configured: Option<&str>,
    limit_ms: f64,
) -> Option<Box<dyn CandidateScorer>> {
    let path = sentence_model_path(resources, configured);
    let Some(model) = sentence_model(resources, configured) else {
        report_keyboard_reranker("keyboard reranker missing", &path.display().to_string());
        return None;
    };
    let measured = bundled_calibration(&path, &model);
    let detail = format!(
        "{} (page {measured:.1} ms, limit {limit_ms:.1} ms)",
        path.display()
    );
    if measured > limit_ms {
        report_keyboard_reranker(KEYBOARD_RERANKER_OVER_BUDGET, &detail);
        return None;
    }
    report_keyboard_reranker("keyboard reranker bundled model", &detail);
    Some(Box::new(Reranker::new(model)))
}

/// 「增强」开着时逐键重排挂的是哪一个，写一行诊断。类别本身就说明了档位（`keyboard reranker onnx large`、`keyboard reranker onnx small`、可用内存不够加载大的时的 `keyboard reranker onnx small (low memory)`、`keyboard reranker bundled model`、`keyboard reranker missing`，以及这台设备跑不进逐键预算、没挂的 `keyboard reranker over budget`，和跑不进逐键预算、延后到宿主停顿时才用的 `keyboard reranker at pause`），只留类别的宿主（macOS、iOS）也看得出来；细节是模型目录、大模型的自测毫秒数、挂上的那一档打一页的毫秒数和上限（`page … ms, limit … ms`）、给它的整句池（`sentence pool …`）、可用内存，以及是不是与之前的会话共用（`(shared)`）。只在会话建立和开关打开时写，不在按键路径上写。
fn report_keyboard_reranker(category: &'static str, detail: &str) {
    crate::support::diagnostics::report(category, detail);
}
