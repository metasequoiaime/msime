//! 进程里的 ONNX 重排器（RERANKERS）：同一时刻只加载一个模型，各会话共用；大小两档按自测速度和 iOS 上的可用内存（120 MiB 门槛）选，自测结论在进程里只量一次。由 P1C-14 从 host-api 的 ffi.rs 搬来，`cfg(feature = "onnx")` 落在原来 `cfg(feature = "onnx-rerank")` 的位置。

#[cfg(feature = "onnx")]
use crate::onnx::OnnxScorer;
#[cfg(feature = "onnx")]
use std::path::{Path, PathBuf};
#[cfg(feature = "onnx")]
use std::sync::{Arc, Mutex, OnceLock};

/// 资源目录旁边放 ONNX Runtime 重排模型的子目录：chinese-ime-lm 的 `neural/choice/export_step.py` 导出的 `lm_step.ort`、`model.json` 和 `vocab.json`。这是大的那个（8x448，ctx-v1 有上下文 91.9%、无上下文 82.7%）。
#[cfg(feature = "onnx")]
pub const RERANK_MODEL_DIRECTORY: &str = "rerank-model";

/// 小的那个（6x256，跳过全字表 softmax，ctx-v1 有上下文 90.4%、无上下文 83.0%），给大模型在按键预算里跑不动的机器。
#[cfg(feature = "onnx")]
pub const SMALL_RERANK_MODEL_DIRECTORY: &str = "rerank-model-small";

/// 大模型打一页重负载（[`OnnxScorer::calibrate`]）超过这么多毫秒就换小模型。2026-11-01 在真机上量的自测值：iPhone 17 是 3.8 到 4.8 ms，Mac 是 4 到 7 ms（机器很忙时），iPhone XR 是 21.9 到 23.4 ms，Pixel 3 XL（四线程）是 30.4 ms。前两台用大模型时整键 p95 在 4 ms 上下；后两台用大模型是 13 到 27 ms，用小模型是 4.4 到 4.9 和 9.3 ms。
#[cfg(feature = "onnx")]
pub const LARGE_RERANK_MODEL_BUDGET_MS: f64 = 10.0;

/// 整句池（[`OnnxScorer::set_sentence_pool`]）的候选档位，从大到小试。
///
/// 每档两个系数：模型打一页重负载的自测毫秒数（`OnnxScorer::calibrate`）乘上它，就是这一档在真实运行时里给每次按键加上的尾部耗时，前一个是手机的 p95，后一个是桌面的 p99。用 `rerank_latency --sentence-pool`（sentences-v2 与 typing-chat-v1，8104 次按键，交替跑）在 2026-11-02 量的：
///
/// - 桌面那一列来自 Mac（M 系列，2 线程）：大模型一页 4.0–4.3 ms、小模型 1.1–1.3 ms，两个模型算出的系数相差不到一成，共用一列。
/// - 手机那一列来自 Pixel 3 XL 上的 6x256（4 线程，一页 8.8–8.9 ms）：池 9、12、16 整键 p95 是 9.8、10.9、12.5–12.9 ms，比 Mac 的 p95 系数一致地高约一成；20 条以上没有在手机上量，按同一比例从 Mac 推出来。
#[cfg(feature = "onnx")]
const SENTENCE_POOL_COST: [(usize, f64, f64); 6] = [
    (32, 1.60, 1.86),
    (24, 1.35, 1.49),
    (20, 1.20, 1.42),
    (16, 1.04, 1.22),
    (12, 0.84, 1.03),
    (9, 0.72, 0.76),
];

/// 引擎自己（不算模型）每次按键的尾部耗时，和逐键预算：手机守整键 p95 ≤ 10 ms，按 Pixel 3 XL 上引擎那一份的 p95（3.5 ms）算；桌面守整键 p99 ≤ 4 ms，按 Mac 上引擎的 p99（0.7 ms）算。
#[cfg(all(feature = "onnx", any(target_os = "ios", target_os = "android")))]
const ENGINE_TAIL_MS: f64 = 3.5;
#[cfg(all(feature = "onnx", any(target_os = "ios", target_os = "android")))]
const KEYSTROKE_BUDGET_MS: f64 = 10.0;
#[cfg(all(feature = "onnx", not(any(target_os = "ios", target_os = "android"))))]
const ENGINE_TAIL_MS: f64 = 0.7;
#[cfg(all(feature = "onnx", not(any(target_os = "ios", target_os = "android"))))]
const KEYSTROKE_BUDGET_MS: f64 = 4.0;

/// 模型打一页要 `page_ms` 的这台机器上，按键预算之内能比较多大的整句池；连 9 条都放不下时为 `None`。手机看 p95、桌面看 p99（[`KEYSTROKE_BUDGET_MS`]）。Pixel 3 XL 的 6x256（一页约 8.9 ms）落在 9 条，iPhone 17 的 8x448（一页约 4 ms）落在 24 条，Mac 的 8x448（一页约 4.1 ms）落在 9 条。
#[cfg(feature = "onnx")]
pub fn sentence_pool_for(page_ms: f64) -> Option<usize> {
    let phone = cfg!(any(target_os = "ios", target_os = "android"));
    SENTENCE_POOL_COST
        .iter()
        .find(|&&(_, p95, p99)| {
            ENGINE_TAIL_MS + page_ms * if phone { p95 } else { p99 } <= KEYSTROKE_BUDGET_MS
        })
        .map(|&(pool, _, _)| pool)
}

/// 进程可用内存（iOS 的 `os_proc_available_memory`）少于这么多时不加载大模型，直接用小的。
///
/// iOS 键盘扩展有硬上限（2026-11-02 的 iPhone 17 上是 176 MB），超过就被系统结束。2026-11-02 在 iOS 模拟器里用 `footprint` 示例（engine-runtime 的 examples，`onnx` 特性）量 phys_footprint（比加载前多出的部分，按 iOS 的设置：内存池关着，ONNX Runtime 自己读文件）：8x448 加载时峰值 74 MiB，加载后 40 MiB，打字时 46 到 47 MiB；6x256 峰值 17 MiB，打字时 11 到 12 MiB。门槛是大模型的加载峰值再留 46 MiB：键盘界面在会话建立之后才画出来，iPhone 17 上那一段是 20 MB 左右，打字时词库页面和候选缓存还会涨。
#[cfg(feature = "onnx")]
pub const LARGE_RERANK_MODEL_MIN_AVAILABLE: u64 = 120 << 20;

/// 一次图运行用几个线程。安卓手机多是四个大核加四个小核：Pixel 3 XL 上用 `rerank_latency` 在真实运行时里量，手机模型每键整键 p95 两线程 10.8 ms、三线程 10.0 ms、四线程 9.3 ms，所以安卓用四线程。苹果的 A 系列芯片只有两个大核，四线程在 iPhone XR 和 iPhone 17 上都比两线程慢；桌面两线程已在预算之内，不多占核。
#[cfg(all(feature = "onnx", target_os = "android"))]
const RERANK_MODEL_THREADS: usize = 4;
#[cfg(all(feature = "onnx", not(target_os = "android")))]
const RERANK_MODEL_THREADS: usize = 2;

/// ONNX Runtime 的 CPU 内存池只在 iOS 上关掉：键盘扩展有硬上限，内存池留着的那几十 MB 在那里是被系统结束和不被结束的差别；其他平台没有这样的上限，留着内存池省下每次运行重新要内存的时间。数字见 `OnnxScorer::load`。
#[cfg(all(feature = "onnx", target_os = "ios"))]
const RERANK_MEMORY_ARENA: bool = false;
#[cfg(all(feature = "onnx", not(target_os = "ios")))]
const RERANK_MEMORY_ARENA: bool = true;

/// 进程此刻还能用多少内存，只有 iOS 说得出（`os_proc_available_memory`，模拟器上是 0，当作不知道）；不知道时不按内存挑档位。
#[cfg(all(feature = "onnx", target_os = "ios"))]
#[allow(unsafe_code)]
fn available_memory() -> Option<u64> {
    extern "C" {
        fn os_proc_available_memory() -> usize;
    }
    // SAFETY: 不带参数、只读进程的内存额度，iOS 13 起都有。
    let available = unsafe { os_proc_available_memory() };
    (available > 0).then_some(available as u64)
}

#[cfg(all(feature = "onnx", not(target_os = "ios")))]
fn available_memory() -> Option<u64> {
    None
}

/// 挂上的 ONNX 重排模型，连同诊断行的类别与细节。`scorer` 是进程里共用的那一份，各会话拿它的引用。
#[cfg(feature = "onnx")]
pub struct AttachedOnnxReranker {
    pub scorer: Arc<Mutex<OnnxScorer>>,
    pub category: &'static str,
    pub detail: String,
    /// 这个模型在这台设备上打一页重负载的毫秒数（`OnnxScorer::calibrate`），宿主按它决定挂在按键上还是延后到停顿，见 [`super::keyboard_reranker_for`]。
    pub page_ms: f64,
}

/// 模型文件 `lm_step.ort` 的长度与修改时间，用来认出缓存里的重排器和自测结果是不是还对应磁盘上的文件；文件不在时是 `None`。
#[cfg(feature = "onnx")]
type ModelStamp = Option<(u64, std::time::SystemTime)>;

#[cfg(feature = "onnx")]
fn model_stamp(directory: &Path) -> ModelStamp {
    let metadata = std::fs::metadata(directory.join("lm_step.ort")).ok()?;
    Some((metadata.len(), metadata.modified().ok()?))
}

/// 已加载的那一个：模型目录（大的或小的）、定档位时大小两个模型的文件戳（任一个变了就重新定）、重排器本身和它的诊断类别。
#[cfg(feature = "onnx")]
struct LoadedOnnxReranker {
    directory: PathBuf,
    stamps: [ModelStamp; 2],
    scorer: Arc<Mutex<OnnxScorer>>,
    category: &'static str,
    detail: String,
    page_ms: f64,
}

/// 进程里的 ONNX 重排器：同一时刻只加载一个模型，各会话共用；大模型的自测在进程里只做一次。
///
/// iOS 每弹出一次键盘就建一个新会话。原来每个会话各自加载、自测一份大模型，2026-11-02 在 iPhone 17 上键盘扩展每弹出一次占用就涨二十多 MB，连续弹出五六次就碰到 176 MB 的上限被系统结束。重排器的缓存按上文分开，换会话、换上文时自己从头算，所以共用不影响打分。
///
/// 档位在进程里第一次挂上时定下（自测速度，加上 iOS 上的可用内存，见 [`OnnxRerankers::attach`]），之后的会话沿用，不因为某一刻的内存多少在大小模型之间来回换；「增强」关掉（[`OnnxRerankers::release`]）或模型文件换了以后再定一次，自测结果留着不重测。内存警告时不放开：挂着它的会话还在用，放开也省不下内存，下一个会话还要再加载一遍。
#[cfg(feature = "onnx")]
#[derive(Default)]
pub struct OnnxRerankers {
    loaded: Option<LoadedOnnxReranker>,
    /// 各个模型打一页重负载的毫秒数：模型目录、当时 `lm_step.ort` 的文件戳和毫秒数。大模型量的是换档的自测（`calibrate_for_keystroke_budget`），小模型和只装了一个的那一个量的是挂不挂的检查（`calibrate`），同一页。挂上的那一个按它定整句池（[`sentence_pool_for`]）。
    calibrated: Vec<(PathBuf, ModelStamp, f64)>,
    /// 按一页的毫秒数定整句池的规则，`None` 是 [`sentence_pool_for`]。测试在这里换成与机器快慢无关的规则：测试用的小模型在并行跑测试时一页可能慢到放不下 32 条，池就跟着机器忙闲变。
    pool_rule: Option<PoolRule>,
}

/// [`OnnxRerankers::attach`] 的结果：挂上了哪一个；装着 ONNX 模型、但挂得上的那一档在这台设备上打一页超过上限（[`super::KEYSTROKE_RERANK_LIMIT_MS`]），于是什么都不挂（带诊断细节）；或者一个 ONNX 模型都读不了，交给随包的句子模型。
#[cfg(feature = "onnx")]
pub enum OnnxAttach {
    Attached(AttachedOnnxReranker),
    OverLimit(String),
    Unavailable,
}

#[cfg(all(any(test, feature = "test-support"), feature = "onnx"))]
impl OnnxAttach {
    /// 挂上的那一个；超过上限或读不了时是 `None`。只给测试用（`test-support` 特性给 host-api 的测试），宿主按三种情形分别处理（[`super::keyboard_reranker`]）。
    pub fn attached(self) -> Option<AttachedOnnxReranker> {
        match self {
            Self::Attached(attached) => Some(attached),
            Self::OverLimit(_) | Self::Unavailable => None,
        }
    }
}

/// [`OnnxRerankers`] 定整句池的规则：一页的毫秒数 → 放得下的池，`None` 是 9 条也放不下。
#[cfg(feature = "onnx")]
pub type PoolRule = Box<dyn FnMut(f64) -> Option<usize> + Send>;

#[cfg(feature = "onnx")]
pub(super) fn onnx_rerankers() -> std::sync::MutexGuard<'static, OnnxRerankers> {
    static RERANKERS: OnceLock<Mutex<OnnxRerankers>> = OnceLock::new();
    RERANKERS
        .get_or_init(Mutex::default)
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner)
}

/// 装了两个 ONNX 模型时按自测速度和可用内存在两者之间选，只装了一个就用那一个；挂上的那一档打一页超过 `limit_ms`（[`super::KEYSTROKE_RERANK_LIMIT_MS`]，停顿时重解的宿主是 [`super::PAUSE_RERANK_LIMIT_MS`]）时不挂，见 [`OnnxRerankers::attach`]。`root` 是放两个模型目录的地方（[`super::rerank_models_root`]）。
#[cfg(feature = "onnx")]
pub(super) fn onnx_reranker(root: &Path, limit_ms: f64) -> OnnxAttach {
    onnx_rerankers().attach(
        root,
        LARGE_RERANK_MODEL_BUDGET_MS,
        limit_ms,
        available_memory(),
    )
}

/// 共用重排器在一个会话里的那一份，连同交给引擎拼整句的那一份，见 [`crate::onnx::SharedOnnxScorer`]。
#[cfg(feature = "onnx")]
pub use crate::onnx::SharedOnnxScorer;

#[cfg(feature = "onnx")]
impl OnnxRerankers {
    /// 用 `rule` 代替 [`sentence_pool_for`] 定整句池，只给测试用（`test-support` 特性给 host-api 的测试）。
    #[cfg(any(test, feature = "test-support"))]
    pub fn with_pool_rule(rule: PoolRule) -> Self {
        Self {
            pool_rule: Some(rule),
            ..Self::default()
        }
    }

    /// 这一页放得下的整句池，按 `pool_rule`，放不下 9 条时也给 9 条。
    fn pool_for(&mut self, page_ms: f64) -> usize {
        match self.pool_rule.as_mut() {
            Some(rule) => rule(page_ms),
            None => sentence_pool_for(page_ms),
        }
        .unwrap_or(msime_engine::ordering::SENTENCE_POOL)
    }

    /// 给一个新会话挂重排器。已经为 `root` 加载过、两个模型文件都没换时直接共用（细节标 `(shared)`）；否则定档位并加载：
    ///
    /// - 两个都装了：`available`（字节）少于 [`LARGE_RERANK_MODEL_MIN_AVAILABLE`] 时直接用小的，不先加载大的去自测；否则加载大的、量它打一页重负载要多久，超过 `budget_ms` 就换小的。没超过、但它在按键预算里只比较得了九条而小模型比较得了整池时，也换小的（[`Self::small_for_pool`]，桌面的情形）。按量出来的速度选，不按机型名单选。
    /// - 只装了一个就用那一个；大的读不了就用小的。
    /// - 挂上的那一档还要过 `limit_ms`：过了 `budget_ms` 留用的大模型自然在内；小模型和只装了一个的那一个各量一次同一页（`OnnxScorer::calibrate`，不改它排不排上屏后联想），超过就不挂，返回 [`OnnxAttach::OverLimit`]，也不退到随包的句子模型——那个在同一台设备上只会更慢。换下来的大模型超过换档线、却没有小的可换时，同样按 `limit_ms` 决定还挂不挂它。
    ///
    /// 每个模型文件在进程里只量一次，结论留着：放开再挂、换了预算再挂，都按量过的毫秒数定，超过上限的那一档不再加载。换下来的那个只从这里放开，还挂着它的会话照常用到结束，之后内存还给系统。
    pub fn attach(
        &mut self,
        root: &Path,
        budget_ms: f64,
        limit_ms: f64,
        available: Option<u64>,
    ) -> OnnxAttach {
        const LARGE: &str = "keyboard reranker onnx large";
        const SMALL: &str = "keyboard reranker onnx small";
        const SMALL_LOW_MEMORY: &str = "keyboard reranker onnx small (low memory)";
        let large = root.join(RERANK_MODEL_DIRECTORY);
        let small = root.join(SMALL_RERANK_MODEL_DIRECTORY);
        let (large_stamp, small_stamp) = (model_stamp(&large), model_stamp(&small));
        let stamps = [large_stamp, small_stamp];
        if let Some(loaded) = self
            .loaded
            .as_ref()
            .filter(|loaded| loaded.directory.parent() == Some(root) && loaded.stamps == stamps)
        {
            if loaded.page_ms > limit_ms {
                return OnnxAttach::OverLimit(format!(
                    "{} (page {:.1} ms, limit {limit_ms:.1} ms)",
                    loaded.directory.display(),
                    loaded.page_ms
                ));
            }
            return OnnxAttach::Attached(AttachedOnnxReranker {
                scorer: Arc::clone(&loaded.scorer),
                category: loaded.category,
                detail: format!("{} (shared)", loaded.detail),
                page_ms: loaded.page_ms,
            });
        }
        if large_stamp.is_none() || small_stamp.is_none() {
            return match self.load_within(&large, stamps, LARGE, String::new(), limit_ms) {
                OnnxAttach::Unavailable => {
                    self.load_within(&small, stamps, SMALL, String::new(), limit_ms)
                }
                decided => decided,
            };
        }
        if let Some(available) = available.filter(|&bytes| bytes < LARGE_RERANK_MODEL_MIN_AVAILABLE)
        {
            let note = format!(
                " (available {} MiB, large needs {} MiB)",
                available >> 20,
                LARGE_RERANK_MODEL_MIN_AVAILABLE >> 20
            );
            return self.load_within(&small, stamps, SMALL_LOW_MEMORY, note, limit_ms);
        }
        let note =
            |measured: f64| format!(" (calibrated {measured:.1} ms, budget {budget_ms:.1} ms)");
        // 大模型过了换档线时留用它；没过就换小的，小的读不了时大的只要还在上限之内也挂，否则不挂。
        let over_budget = |this: &mut Self, measured: f64| -> Option<OnnxAttach> {
            if measured <= budget_ms {
                return None;
            }
            match this.load_within(&small, stamps, SMALL, note(measured), limit_ms) {
                OnnxAttach::Unavailable if measured > limit_ms => {
                    Some(OnnxAttach::OverLimit(format!(
                        "{}{} (limit {limit_ms:.1} ms)",
                        large.display(),
                        note(measured)
                    )))
                }
                OnnxAttach::Unavailable => None,
                decided => Some(decided),
            }
        };
        if let Some(measured) = self.measured(&large, large_stamp) {
            if let Some(decided) = over_budget(self, measured) {
                return decided;
            }
            let pool = self.pool_for(measured);
            if let Some(decided) =
                self.small_for_pool((measured, pool), &small, stamps, budget_ms, limit_ms)
            {
                return decided;
            }
            // 新加载的这一份带上之前量出的结论：过了预算的同时也排上屏后联想。
            return match self.load_calibrated(
                &large,
                stamps,
                LARGE,
                note(measured),
                (measured, budget_ms),
            ) {
                Some(attached) => OnnxAttach::Attached(attached),
                None => self.load_within(&small, stamps, SMALL, note(measured), limit_ms),
            };
        }
        self.loaded = None;
        let Some(mut scorer) = load_onnx_reranker(&large) else {
            return self.load_within(&small, stamps, SMALL, String::new(), limit_ms);
        };
        // 过了预算的大模型同时也排上屏后联想；退到小模型的机器不排，见 `OnnxScorer::fits_keystroke_budget`。
        let measured = scorer.calibrate_for_keystroke_budget(budget_ms);
        self.remember(&large, large_stamp, measured);
        if measured > budget_ms {
            // 先放开大模型再去加载小的，加载的那一刻不必两个都占着；小的读不了而大的还在上限之内时再加载一次大的。
            drop(scorer);
            if let Some(decided) = over_budget(self, measured) {
                return decided;
            }
            return self
                .load_calibrated(&large, stamps, LARGE, note(measured), (measured, budget_ms))
                .map_or(OnnxAttach::Unavailable, OnnxAttach::Attached);
        }
        let pool = self.pool_for(measured);
        if pool <= msime_engine::ordering::SENTENCE_POOL {
            // 小模型可能放得下整池；先放开大的，换档时不必两个都占着，换不了再加载一次大的。
            drop(scorer);
            if let Some(decided) =
                self.small_for_pool((measured, pool), &small, stamps, budget_ms, limit_ms)
            {
                return decided;
            }
            return self
                .load_calibrated(&large, stamps, LARGE, note(measured), (measured, budget_ms))
                .map_or(OnnxAttach::Unavailable, OnnxAttach::Attached);
        }
        OnnxAttach::Attached(self.keep(&large, stamps, scorer, LARGE, note(measured), measured))
    }

    /// 大模型在按键预算里只比较得了最少的九条（[`msime_engine::ordering::SENTENCE_POOL`]），而小模型比较得了整池（[`msime_engine::ordering::MAX_SENTENCE_POOL`]）时，挂小模型配整池；否则 `None`，照旧挂大模型。
    ///
    /// 池越大，正确的整句越可能在里面：交给模型比较的九条整句常常前半句都一样，开头一错（`fangan` 选成「反感」）九条全错，模型救不回来。typing-chat-v1 上 8x448 配 9 条有 36/58 个错句段的正确答案根本不在候选里。2026-11-03 在 Mac 上量：首选 dev 62.7% → 68.2%、test 73.6% → 79.5%（6x256 配 32 条）；8x448 配 32 条只有 66.4% / 77.7%，而且桌面整键 p99 远超 4 ms，6x256 配 32 条 p99 约 3.0 ms，比 8x448 配 9 条（3.7–4.1 ms）还低。只在大模型降到九条时才换：iPhone 17 这类手机上大模型能比较 24 条，照旧用它。见 `.agents/notes/implemented/feature/2026-11-03-desktop-small-model-full-pool.md`。
    ///
    /// 小模型的自测结论按大模型同样的预算记下（`accept_calibration`），在预算之内时同样排上屏后联想。小模型读不了、超过上限或放不下整池时返回 `None`。
    ///
    /// `large` 是大模型打一页的毫秒数和它在这台机器上的池。
    fn small_for_pool(
        &mut self,
        (large_ms, large_pool): (f64, usize),
        small: &Path,
        stamps: [ModelStamp; 2],
        budget_ms: f64,
        limit_ms: f64,
    ) -> Option<OnnxAttach> {
        const SMALL: &str = "keyboard reranker onnx small";
        if large_pool > msime_engine::ordering::SENTENCE_POOL {
            return None;
        }
        let stamp = model_stamp(small)?;
        let known = self.measured(small, Some(stamp));
        let fits = |this: &mut Self, measured: f64| {
            measured <= limit_ms
                && this.pool_for(measured) >= msime_engine::ordering::MAX_SENTENCE_POOL
        };
        if known.is_some_and(|measured| !fits(self, measured)) {
            return None;
        }
        self.loaded = None;
        let mut scorer = load_onnx_reranker(small)?;
        let measured = known.unwrap_or_else(|| {
            let measured = scorer.calibrate();
            self.remember(small, Some(stamp), measured);
            measured
        });
        if !fits(self, measured) {
            return None;
        }
        scorer.accept_calibration(measured, budget_ms);
        let note = format!(
            " (large {large_ms:.1} ms compares {large_pool}, small {measured:.1} ms compares {})",
            msime_engine::ordering::MAX_SENTENCE_POOL
        );
        Some(OnnxAttach::Attached(
            self.keep(small, stamps, scorer, SMALL, note, measured),
        ))
    }

    /// 这个进程里之前对 `directory` 这个模型文件量出的毫秒数；文件换了（文件戳不同）就当没量过。
    fn measured(&self, directory: &Path, stamp: ModelStamp) -> Option<f64> {
        self.calibrated
            .iter()
            .find(|(path, known, _)| path == directory && *known == stamp)
            .map(|&(_, _, measured)| measured)
    }

    fn remember(&mut self, directory: &Path, stamp: ModelStamp, measured: f64) {
        self.calibrated.retain(|(path, _, _)| path != directory);
        self.calibrated
            .push((directory.to_path_buf(), stamp, measured));
    }

    /// 加载 `directory` 的模型并检查它打一页重负载在 `limit_ms` 之内（量过的不重量，量过超了的不加载）。没有这个模型或读不了时是 [`OnnxAttach::Unavailable`]，已加载的那个留着；超过上限时什么都不留。量的是 `OnnxScorer::calibrate`，不改模型排不排上屏后联想。
    fn load_within(
        &mut self,
        directory: &Path,
        stamps: [ModelStamp; 2],
        category: &'static str,
        note: String,
        limit_ms: f64,
    ) -> OnnxAttach {
        let Some(stamp) = model_stamp(directory) else {
            return OnnxAttach::Unavailable;
        };
        let over = |measured: f64| {
            OnnxAttach::OverLimit(format!(
                "{}{note} (page {measured:.1} ms, limit {limit_ms:.1} ms)",
                directory.display()
            ))
        };
        let known = self.measured(directory, Some(stamp));
        if let Some(measured) = known.filter(|&measured| measured > limit_ms) {
            self.loaded = None;
            return over(measured);
        }
        // 先放开换下来的那个，加载新模型的那一刻不必两个都由这里占着。
        self.loaded = None;
        let Some(mut scorer) = load_onnx_reranker(directory) else {
            return OnnxAttach::Unavailable;
        };
        let measured = known.unwrap_or_else(|| {
            let measured = scorer.calibrate();
            self.remember(directory, Some(stamp), measured);
            measured
        });
        if measured > limit_ms {
            return over(measured);
        }
        let note = format!("{note} (page {measured:.1} ms, limit {limit_ms:.1} ms)");
        OnnxAttach::Attached(self.keep(directory, stamps, scorer, category, note, measured))
    }

    /// 「增强」关掉时放开 `root` 下的重排器：还挂着它的会话照常用到结束，之后模型的内存就还给系统。自测结果留着，再打开时不重测。
    pub fn release(&mut self, root: &Path) {
        if self
            .loaded
            .as_ref()
            .is_some_and(|loaded| loaded.directory.parent() == Some(root))
        {
            self.loaded = None;
        }
    }

    /// 放开进程缓存的唯一模型，保留已有会话的引用及自测结果，不依赖模型是否经默认位置登记。
    pub(super) fn release_all(&mut self) {
        self.loaded = None;
    }

    /// 加载 `directory` 的模型，再把这个进程里之前对同一个模型文件量出的 `(毫秒数, 预算)` 交给它（`OnnxScorer::accept_calibration`），不重测。
    fn load_calibrated(
        &mut self,
        directory: &Path,
        stamps: [ModelStamp; 2],
        category: &'static str,
        note: String,
        (measured_ms, budget_ms): (f64, f64),
    ) -> Option<AttachedOnnxReranker> {
        model_stamp(directory)?;
        self.loaded = None;
        let mut scorer = load_onnx_reranker(directory)?;
        scorer.accept_calibration(measured_ms, budget_ms);
        Some(self.keep(directory, stamps, scorer, category, note, measured_ms))
    }

    /// 留下挂上的这一份，并按它在这台机器上打一页的 `page_ms` 定整句池（[`sentence_pool_for`]）：档位已经定了，池只在这个模型上定（`.agents/notes/implemented/feature/2026-11-02-sentence-pool-by-device-speed.md`）。为池换模型只有一种情形，在定档时就决定了：大模型只比较得了九条、小模型比较得了整池（[`Self::small_for_pool`]）。
    fn keep(
        &mut self,
        directory: &Path,
        stamps: [ModelStamp; 2],
        mut scorer: OnnxScorer,
        category: &'static str,
        note: String,
        page_ms: f64,
    ) -> AttachedOnnxReranker {
        let pool = self.pool_for(page_ms);
        scorer.set_sentence_pool(pool);
        let scorer = Arc::new(Mutex::new(scorer));
        let detail = format!("{}{note} (sentence pool {pool})", directory.display());
        self.loaded = Some(LoadedOnnxReranker {
            directory: directory.to_path_buf(),
            stamps,
            scorer: Arc::clone(&scorer),
            category,
            detail: detail.clone(),
            page_ms,
        });
        AttachedOnnxReranker {
            scorer,
            category,
            detail,
            page_ms,
        }
    }
}

#[cfg(feature = "onnx")]
fn load_onnx_reranker(directory: &Path) -> Option<OnnxScorer> {
    let info = std::fs::read_to_string(directory.join("model.json")).ok()?;
    let vocabulary = std::fs::read_to_string(directory.join("vocab.json")).ok()?;
    OnnxScorer::load_file(
        &directory.join("lm_step.ort"),
        &info,
        &vocabulary,
        RERANK_MODEL_THREADS,
        RERANK_MEMORY_ARENA,
    )
    .ok()
}

#[cfg(all(test, feature = "onnx"))]
mod tests {
    use super::*;
    use crate::rerank::{KEYSTROKE_RERANK_LIMIT_MS, PAUSE_RERANK_LIMIT_MS};

    #[test]
    fn unmount_releases_explicit_path_cache_but_keeps_active_references_and_calibration() {
        super::super::mount::unmount();
        let directory = Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/onnx");
        let scorer = load_onnx_reranker(&directory).unwrap();
        let active = {
            let mut cache = onnx_rerankers();
            cache.remember(&directory, model_stamp(&directory), 1.0);
            cache.keep(
                &directory,
                [None, model_stamp(&directory)],
                scorer,
                "synthetic",
                String::new(),
                1.0,
            )
        };
        assert_eq!(Arc::strong_count(&active.scorer), 2);
        assert_eq!(
            super::super::mount::current(),
            super::super::mount::ModelMount::default()
        );
        super::super::mount::unmount();
        let cache = onnx_rerankers();
        assert!(
            cache.loaded.is_none(),
            "显式路径加载的模型也属于进程级卸载范围"
        );
        assert_eq!(Arc::strong_count(&active.scorer), 1);
        assert_eq!(
            cache.measured(&directory, model_stamp(&directory)),
            Some(1.0)
        );
        assert!(active.scorer.lock().is_ok(), "已经挂载的会话仍可持有模型");
    }

    #[cfg(feature = "onnx")]
    #[test]
    fn a_cached_pause_model_must_fit_each_new_hosts_limit() {
        let fixtures = Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/onnx");
        let bundle = tempfile::tempdir().unwrap();
        let directory = bundle.path().join(SMALL_RERANK_MODEL_DIRECTORY);
        std::fs::create_dir(&directory).unwrap();
        for name in ["lm_step.ort", "model.json", "vocab.json"] {
            std::fs::copy(fixtures.join(name), directory.join(name)).unwrap();
        }
        // 只加载仓库内的小型合成模型，不量机器速度；20 ms 是前一个停顿宿主留下的自测记录。
        let scorer = Arc::new(Mutex::new(load_onnx_reranker(&directory).unwrap()));
        let mut cache = OnnxRerankers {
            loaded: Some(LoadedOnnxReranker {
                directory: directory.clone(),
                stamps: [None, model_stamp(&directory)],
                scorer: scorer.clone(),
                category: "keyboard reranker onnx small",
                detail: "synthetic calibration (page 20.0 ms, limit 60.0 ms)".into(),
                page_ms: 20.0,
            }),
            ..OnnxRerankers::default()
        };
        let pause = cache
            .attach(bundle.path(), 15.0, PAUSE_RERANK_LIMIT_MS, None)
            .attached()
            .unwrap();
        assert!(Arc::ptr_eq(&pause.scorer, &scorer));
        match cache.attach(bundle.path(), 15.0, KEYSTROKE_RERANK_LIMIT_MS, None) {
            OnnxAttach::OverLimit(detail) => {
                assert!(detail.contains("page 20.0 ms"), "{detail}");
                assert!(detail.contains("limit 15.0 ms"), "{detail}");
            }
            _ => panic!("普通宿主不能复用超过自己逐键上限的缓存模型"),
        }
        // 拒绝较严的宿主不卸载或重选模型；原停顿宿主和恰好达到上限的宿主仍复用同一份。
        for limit in [PAUSE_RERANK_LIMIT_MS, 20.0] {
            let attached = cache
                .attach(bundle.path(), 15.0, limit, None)
                .attached()
                .unwrap();
            assert!(Arc::ptr_eq(&attached.scorer, &scorer));
            assert_eq!(attached.page_ms, 20.0);
        }
    }
}
