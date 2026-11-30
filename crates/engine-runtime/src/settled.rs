//! 在会话线程外运行停顿模型。
//!
//! 桌面 24M 模型的实测 p95 为 153ms；macOS 按键和停顿定时器共用主线程，
//! 同步评分会让随后到达的空格等按键排队。工作线程独占模型和候选副本，
//! 不访问会话。
//!
//! 每个任务挂在调用方给的会话键（`u64`）下：host-api 用它的会话句柄，其他宿主用自己唯一的键。这里不认识生命周期：每个入口在今天采样生命周期的位置调用一次 `side_channel(&Runtime)`，把它的返回值随 [`SettledOutcome`] 交回，宿主在 `view_changed` 时自己序列化视图、推导视图类事件。

use crate::{
    score_settled_rerank, DeferredSettle, Runtime, RuntimeError, SettledRerankRequest,
    SettledRerankScore,
};
use std::collections::HashMap;
use std::panic::{catch_unwind, AssertUnwindSafe};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{mpsc, Arc, Mutex, OnceLock};

struct SettledJob {
    session: u64,
    inner: Mutex<SettledJobInner>,
}

struct SettledJobInner {
    abandoned: bool,
    phase: SettledPhase,
}

enum SettledPhase {
    Running,
    Ready(Box<SettledRerankScore>),
    Done,
}

struct Registry {
    jobs: HashMap<u64, Arc<SettledJob>>,
    by_session: HashMap<u64, u64>,
}

static NEXT_TOKEN: AtomicU64 = AtomicU64::new(1);
static REGISTRY: OnceLock<Mutex<Registry>> = OnceLock::new();

fn registry() -> std::sync::MutexGuard<'static, Registry> {
    REGISTRY
        .get_or_init(|| {
            Mutex::new(Registry {
                jobs: HashMap::new(),
                by_session: HashMap::new(),
            })
        })
        .lock()
        .unwrap_or_else(|error| error.into_inner())
}

fn job_inner(job: &SettledJob) -> std::sync::MutexGuard<'_, SettledJobInner> {
    job.inner.lock().unwrap_or_else(|error| error.into_inner())
}

/// 会话销毁时放弃在途评分；工作线程完成后发现 `abandoned` 就释放模型，不再发布。
pub fn abandon_settled_job(handle: u64) {
    let job = {
        let mut registry = registry();
        let Some(token) = registry.by_session.remove(&handle) else {
            return;
        };
        registry.jobs.remove(&token)
    };
    let Some(job) = job else {
        return;
    };
    let mut inner = job_inner(&job);
    inner.abandoned = true;
    if let SettledPhase::Ready(score) = std::mem::replace(&mut inner.phase, SettledPhase::Done) {
        drop(score);
    }
}

fn open_token(handle: u64) -> Option<u64> {
    let mut registry = registry();
    let token = *registry.by_session.get(&handle)?;
    let finished = registry
        .jobs
        .get(&token)
        .is_some_and(|job| matches!(job_inner(job).phase, SettledPhase::Done));
    if finished {
        registry.jobs.remove(&token);
        registry.by_session.remove(&handle);
        return None;
    }
    Some(token)
}

fn remove_job(handle: u64, token: u64) {
    let mut registry = registry();
    registry.jobs.remove(&token);
    if registry.by_session.get(&handle).copied() == Some(token) {
        registry.by_session.remove(&handle);
    }
}

/// 一次停顿调用的结论。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum SettledStatus {
    /// 解完了，或者不用解。
    Done,
    /// 后台评分还在算，之后用这个令牌收取。
    Pending { token: u64 },
    /// 延后的逐键模型这一片没解完：宿主让排队的输入先走，没有新按键就再调一次。
    Continue,
}

/// 停顿调用的结果。`Pending` 时 `moved`、`current` 和 `view_changed` 都为假，`side_channel` 为 `None`。
#[derive(Debug)]
pub struct SettledOutcome<P> {
    pub status: SettledStatus,
    /// 候选内容或顺序变了。
    pub moved: bool,
    /// 结论属于当前组字和配置。
    pub current: bool,
    /// 宿主要交回新视图：候选代次前进了。
    pub view_changed: bool,
    /// 本次调用的 `side_channel` 返回值；调用没走到采样点时为 `None`。
    pub side_channel: Option<P>,
}

impl<P> SettledOutcome<P> {
    fn pending(token: u64) -> Self {
        Self {
            status: SettledStatus::Pending { token },
            moved: false,
            current: false,
            view_changed: false,
            side_channel: None,
        }
    }

    /// 评分不属于本会话，或者已经收走、放弃。
    fn stale() -> Self {
        Self {
            status: SettledStatus::Done,
            moved: false,
            current: false,
            view_changed: false,
            side_channel: None,
        }
    }
}

fn publish<P>(
    runtime: &mut Runtime,
    score: SettledRerankScore,
    side_channel: impl FnOnce(&Runtime) -> P,
) -> SettledOutcome<P> {
    let sampled = side_channel(runtime);
    let applied = runtime.apply_settled_rerank(score);
    SettledOutcome {
        status: SettledStatus::Done,
        moved: applied.moved,
        current: applied.current,
        view_changed: applied.moved,
        side_channel: Some(sampled),
    }
}

fn next_token() -> u64 {
    loop {
        let token = NEXT_TOKEN.fetch_add(1, Ordering::Relaxed);
        if token != 0 {
            return token;
        }
    }
}

fn spawn_score(
    handle: u64,
    request: SettledRerankRequest,
) -> Result<u64, Box<SettledRerankRequest>> {
    let token = next_token();
    let job = Arc::new(SettledJob {
        session: handle,
        inner: Mutex::new(SettledJobInner {
            abandoned: false,
            phase: SettledPhase::Running,
        }),
    });
    let (sender, receiver) = mpsc::channel();
    let worker = Arc::clone(&job);
    let spawned = std::thread::Builder::new()
        .name("msime-settled-rerank".into())
        .spawn(move || {
            let Ok(request) = receiver.recv() else {
                return;
            };
            let scored = catch_unwind(AssertUnwindSafe(|| score_settled_rerank(request)));
            let mut inner = job_inner(&worker);
            match scored {
                Ok(score) if !inner.abandoned => inner.phase = SettledPhase::Ready(Box::new(score)),
                Ok(score) => {
                    drop(score);
                    inner.phase = SettledPhase::Done;
                }
                Err(_) => {
                    // 展开栈时已释放请求及其模型。
                    inner.abandoned = true;
                    inner.phase = SettledPhase::Done;
                }
            }
        });
    if spawned.is_err() {
        return Err(Box::new(request));
    }
    if let Err(sent) = sender.send(request) {
        return Err(Box::new(sent.0));
    }
    let mut registry = registry();
    registry.jobs.insert(token, job);
    registry.by_session.insert(handle, token);
    Ok(token)
}

/// 停顿重解每一片最多花的模型时间，见 [`deferred_slice`]。按键最多等一片：畅享 90 Plus 上逐键模式的整键 p95 是 19.5 ms，一片连同前后两次不带模型的解码不超过它。
const PAUSE_SLICE: std::time::Duration = std::time::Duration::from_millis(8);

/// 跑不进逐键预算、延后到停顿的逐键模型（`Runtime::set_deferred_scorer`）：在会话线程上带着它重解当前组字，一次一片（[`PAUSE_SLICE`]）。
///
/// - 解完了：[`SettledStatus::Done`]，`moved` 表示候选内容是否改变；代次前进时 `view_changed`，文字不变也要更新候选身份。
/// - 这一片没解完：[`SettledStatus::Continue`]，宿主让排队的输入先走，没有新按键就再调；有新按键就不再调，按键照常处理，下次停顿接着用已经打过的分。代次前进时同样 `view_changed`。
///
/// 没有延后的模型时是 `None`，不调用 `side_channel`，照常走落定重排。不放到工作线程：重解要用引擎，会话只在它自己的线程上。
pub fn deferred_slice<P>(
    runtime: &mut Runtime,
    side_channel: impl FnOnce(&Runtime) -> P,
) -> Option<Result<SettledOutcome<P>, RuntimeError>> {
    if !runtime.has_deferred_scorer() {
        return None;
    }
    Some(settle_deferred_slice(runtime, side_channel))
}

/// [`deferred_slice`] 的本体，调用方已确认挂着延后的模型。
fn settle_deferred_slice<P>(
    runtime: &mut Runtime,
    side_channel: impl FnOnce(&Runtime) -> P,
) -> Result<SettledOutcome<P>, RuntimeError> {
    let sampled = side_channel(runtime);
    let generation = runtime.generation();
    let (status, moved) = match runtime.settle_deferred_scorer(PAUSE_SLICE) {
        Ok(DeferredSettle::Done { moved }) => (SettledStatus::Done, moved),
        Ok(DeferredSettle::Continue { moved }) => (SettledStatus::Continue, moved),
        Err(error) => return Err(error),
    };
    // 重解会使旧候选身份过期；文字没换位置时也要把新代次交回宿主。
    let view_changed = runtime.generation() != generation;
    Ok(SettledOutcome {
        status,
        moved: view_changed && moved,
        current: true,
        view_changed,
        side_channel: Some(sampled),
    })
}

/// 在调用线程上用停顿模型重排当前候选（[`Runtime::rerank_settled`]）。`moved` 时 `view_changed`。
pub fn rerank_settled<P>(
    runtime: &mut Runtime,
    side_channel: impl FnOnce(&Runtime) -> P,
) -> SettledOutcome<P> {
    let sampled = side_channel(runtime);
    let moved = runtime.rerank_settled();
    SettledOutcome {
        status: SettledStatus::Done,
        moved,
        current: true,
        view_changed: moved,
        side_channel: Some(sampled),
    }
}

/// 启动停顿重排，`handle` 是会话键。挂着延后到停顿的逐键模型时，当场带着它重解当前组字的一片（[`deferred_slice`]）。无需模型或只做呈现整理时在调用线程上完成（`Done`、`current`）；后台评分返回 `Pending` 和令牌。每个会话键只允许一个任务，重复启动返回相同的令牌。
pub fn start_settled_rerank<P>(
    runtime: &mut Runtime,
    handle: u64,
    side_channel: impl FnOnce(&Runtime) -> P,
) -> Result<SettledOutcome<P>, RuntimeError> {
    if runtime.has_deferred_scorer() {
        return settle_deferred_slice(runtime, side_channel);
    }
    if let Some(token) = open_token(handle) {
        return Ok(SettledOutcome::pending(token));
    }
    let Some(request) = runtime.begin_settled_rerank() else {
        return Ok(rerank_settled(runtime, side_channel));
    };
    Ok(match spawn_score(handle, request) {
        Ok(token) => SettledOutcome::pending(token),
        Err(request) => {
            let score = score_settled_rerank(*request);
            publish(runtime, score, side_channel)
        }
    })
}

/// 收集后台评分，未完成时返回 `Pending`。宿主已离开原组字时传 `accept: false`，只归还仍适用的模型，不重排候选。必须在会话线程调用；令牌不属于 `handle` 时不动它。
pub fn poll_settled_rerank<P>(
    runtime: &mut Runtime,
    handle: u64,
    token: u64,
    accept: bool,
    side_channel: impl FnOnce(&Runtime) -> P,
) -> SettledOutcome<P> {
    let job = registry().jobs.get(&token).cloned();
    let Some(job) = job else {
        return SettledOutcome::stale();
    };
    if job.session != handle {
        return SettledOutcome::stale();
    }
    let take = {
        let mut inner = job_inner(&job);
        match std::mem::replace(&mut inner.phase, SettledPhase::Done) {
            SettledPhase::Running => {
                inner.phase = SettledPhase::Running;
                Take::Pending
            }
            SettledPhase::Ready(score) => Take::Ready(score),
            SettledPhase::Done => Take::Absent,
        }
    };
    match take {
        Take::Pending => SettledOutcome::pending(token),
        Take::Absent => {
            remove_job(handle, token);
            SettledOutcome::stale()
        }
        Take::Ready(score) => {
            remove_job(handle, token);
            if !accept {
                runtime.discard_settled_rerank(*score);
                SettledOutcome::stale()
            } else {
                publish(runtime, *score, side_channel)
            }
        }
    }
}

/// 同步的落定重排：在调用线程上评分并发布，不起工作线程。与 [`start_settled_rerank`] 加上随后的 [`poll_settled_rerank`]（`accept = true`）结果相同。先用 [`deferred_slice`] 把延后的逐键模型一片片解完再调它。
pub fn settle_settled_rerank<P>(
    runtime: &mut Runtime,
    side_channel: impl FnOnce(&Runtime) -> P,
) -> SettledOutcome<P> {
    match runtime.begin_settled_rerank() {
        Some(request) => publish(runtime, score_settled_rerank(request), side_channel),
        None => rerank_settled(runtime, side_channel),
    }
}

enum Take {
    Pending,
    Ready(Box<SettledRerankScore>),
    Absent,
}

#[cfg(any(test, feature = "test-support"))]
pub fn test_hold_settled_job(handle: u64) -> u64 {
    let token = next_token();
    let job = Arc::new(SettledJob {
        session: handle,
        inner: Mutex::new(SettledJobInner {
            abandoned: false,
            phase: SettledPhase::Running,
        }),
    });
    let mut registry = registry();
    registry.jobs.insert(token, job);
    registry.by_session.insert(handle, token);
    token
}

#[cfg(any(test, feature = "test-support"))]
pub fn test_settled_job_count() -> usize {
    registry().jobs.len()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_settled_job_answers_its_own_key_until_abandoned() {
        let key = u64::MAX - 7;
        let other = u64::MAX - 8;
        let token = test_hold_settled_job(key);
        assert_ne!(token, 0);
        assert!(test_settled_job_count() >= 1);
        assert!(registry().jobs.contains_key(&token));
        assert_eq!(open_token(key), Some(token));
        assert_eq!(open_token(other), None);

        abandon_settled_job(other);
        assert_eq!(open_token(key), Some(token));
        abandon_settled_job(key);
        assert_eq!(open_token(key), None);
        assert!(!registry().jobs.contains_key(&token));
    }

    #[test]
    fn a_finished_settled_job_is_dropped_when_its_key_starts_again() {
        let key = u64::MAX - 9;
        let token = test_hold_settled_job(key);
        let job = registry().jobs.get(&token).cloned().unwrap();
        job_inner(&job).phase = SettledPhase::Done;
        assert_eq!(open_token(key), None);
        assert!(!registry().jobs.contains_key(&token));
        assert!(!registry().by_session.contains_key(&key));
    }

    #[test]
    fn removing_an_old_settled_job_keeps_the_newer_one() {
        let key = u64::MAX - 10;
        let old = test_hold_settled_job(key);
        let new = test_hold_settled_job(key);
        remove_job(key, old);
        assert_eq!(open_token(key), Some(new));
        abandon_settled_job(key);
        assert_eq!(open_token(key), None);
    }
}
