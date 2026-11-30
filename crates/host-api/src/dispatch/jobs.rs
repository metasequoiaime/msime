//! Jobs: a method run on one of eight worker threads, with progress through events, cancellation, and a result kept until it is taken.
//!
//! At most 64 jobs wait for a worker; a start beyond that is refused with `dispatch_busy`. A finished job's envelope is kept until `job.result` takes it, or until it is evicted: the oldest results go first once more than 128 are kept, once they total more than 128 MiB, or once one is older than 15 minutes.

use super::events::events;
use super::{
    envelope_err, envelope_ok, execute, invalid_params, register, resolve, Arg, CancelAck,
    CancelAction, Enc, Flags, Method, Origin, Request, U53,
};
use serde::Deserialize;
use serde_json::{json, Value};
use std::collections::{HashMap, VecDeque};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Condvar, Mutex, MutexGuard, Once, OnceLock, PoisonError};
use std::time::{Duration, Instant};

pub(crate) const WORKERS: usize = 8;
pub(crate) const QUEUE_LIMIT: usize = 64;
pub(crate) const RESULT_LIMIT: usize = 128;
pub(crate) const RESULT_BYTES_LIMIT: usize = 128 * 1024 * 1024;
pub(crate) const RESULT_AGE_LIMIT: Duration = Duration::from_secs(15 * 60);
/// How long `job.cancel` keeps repeating a cancel whose target cannot confirm it (`CancelAck::Unconfirmed`) while waiting for the job to end.
pub(crate) const UNCONFIRMED_CANCEL_WINDOW: Duration = Duration::from_secs(1);
/// How often `job.cancel` repeats such a cancel within that window.
const UNCONFIRMED_CANCEL_INTERVAL: Duration = Duration::from_millis(20);

/// What a running method knows about the job it runs in.
pub struct JobCtx {
    id: u64,
    cancelled: AtomicBool,
    /// The call that cancels this job's work, derived from its params when it started.
    cancel: Option<CancelAction>,
    /// Whether a progress callback already repeated the cancel (see [`JobCtx::repeat_cancel`]).
    repeated: AtomicBool,
}

impl JobCtx {
    pub(crate) fn new(id: u64, cancel: Option<CancelAction>) -> JobCtx {
        JobCtx {
            id,
            cancelled: AtomicBool::new(false),
            cancel,
            repeated: AtomicBool::new(false),
        }
    }

    /// The job id `job.start` returned.
    pub fn id(&self) -> u64 {
        self.id
    }

    /// Whether `job.cancel` has been called for this job.
    pub fn is_cancelled(&self) -> bool {
        self.cancelled.load(Ordering::Acquire)
    }

    pub(crate) fn mark_cancelled(&self) {
        self.cancelled.store(true, Ordering::Release);
    }

    /// Make the job's cancel call again, once, if the job has been cancelled. Progress callbacks of exports that report right after they register their work call this: a `job.cancel` that arrived before the registration found nothing to cancel, and this is the first moment the call can take effect.
    pub(crate) fn repeat_cancel(&self) {
        let Some(action) = &self.cancel else {
            return;
        };
        if self.is_cancelled() && !self.repeated.swap(true, Ordering::AcqRel) {
            super::call(action.method, action.params.to_string().as_bytes());
        }
    }

    /// Report progress as a `job.progress` event; a newer progress replaces an older one no poll has returned yet.
    pub fn progress(&self, data: Value) {
        events().progress(self.id, data);
    }

    /// Report a piece of streamed text as a `job.delta {text}` event.
    pub fn delta(&self, text: &str) {
        events().emit("job.delta", Some(self.id), json!({ "text": text }));
    }

    /// Emit any other event, tagged with this job.
    pub fn emit(&self, kind: &str, data: Value) {
        events().emit(kind, Some(self.id), data);
    }
}

enum State {
    Queued(Vec<u8>),
    Running,
    Done { envelope: String, at: Instant },
}

struct Entry {
    ctx: Arc<JobCtx>,
    method: Arc<Method>,
    state: State,
}

struct Jobs {
    next_id: u64,
    queue: VecDeque<u64>,
    entries: HashMap<u64, Entry>,
    /// Finished, untaken jobs in the order they finished.
    finished: VecDeque<u64>,
    finished_bytes: usize,
}

impl Jobs {
    fn evict(&mut self, now: Instant) {
        self.evict_within(now, RESULT_LIMIT, RESULT_BYTES_LIMIT, RESULT_AGE_LIMIT);
    }

    /// Drop the oldest finished results until at most `count` remain, they total at most `bytes`, and none is older than `age`.
    fn evict_within(&mut self, now: Instant, count: usize, bytes: usize, age: Duration) {
        while let Some(&oldest) = self.finished.front() {
            let expired = match self.entries.get(&oldest).map(|entry| &entry.state) {
                Some(State::Done { at, .. }) => now.saturating_duration_since(*at) > age,
                _ => true,
            };
            if !(expired || self.finished.len() > count || self.finished_bytes > bytes) {
                break;
            }
            self.finished.pop_front();
            self.forget(oldest);
        }
    }

    /// Drop a finished job's entry, and its bytes from the total; a job still queued or running stays.
    fn forget(&mut self, id: u64) -> Option<String> {
        if !matches!(self.entries.get(&id)?.state, State::Done { .. }) {
            return None;
        }
        let State::Done { envelope, .. } = self.entries.remove(&id)?.state else {
            return None;
        };
        self.finished_bytes -= envelope.len();
        Some(envelope)
    }

    fn finish(&mut self, id: u64, envelope: String) {
        let now = Instant::now();
        if let Some(entry) = self.entries.get_mut(&id) {
            self.finished_bytes += envelope.len();
            entry.state = State::Done { envelope, at: now };
            self.finished.push_back(id);
        }
        self.evict(now);
    }
}

struct Pool {
    jobs: Mutex<Jobs>,
    ready: Condvar,
}

fn pool() -> &'static Pool {
    static POOL: OnceLock<Pool> = OnceLock::new();
    POOL.get_or_init(|| Pool {
        jobs: Mutex::new(Jobs {
            next_id: 1,
            queue: VecDeque::new(),
            entries: HashMap::new(),
            finished: VecDeque::new(),
            finished_bytes: 0,
        }),
        ready: Condvar::new(),
    })
}

fn lock() -> MutexGuard<'static, Jobs> {
    pool().jobs.lock().unwrap_or_else(PoisonError::into_inner)
}

fn start_workers() {
    static WORKERS_STARTED: Once = Once::new();
    WORKERS_STARTED.call_once(|| {
        for index in 0..WORKERS {
            std::thread::Builder::new()
                .name(format!("msime-dispatch-job-{index}"))
                .spawn(work)
                .expect("spawn a dispatch worker");
        }
    });
}

/// Whether an envelope says `ok: true`, read without keeping its value.
fn envelope_is_ok(envelope: &str) -> bool {
    #[derive(Deserialize)]
    struct Outcome {
        ok: bool,
    }
    serde_json::from_str::<Outcome>(envelope).is_ok_and(|envelope| envelope.ok)
}

fn work() {
    loop {
        let (ctx, method, params) = {
            let mut jobs = lock();
            loop {
                if let Some(id) = jobs.queue.pop_front() {
                    if let Some(entry) = jobs.entries.get_mut(&id) {
                        if let State::Queued(params) =
                            std::mem::replace(&mut entry.state, State::Running)
                        {
                            break (Arc::clone(&entry.ctx), Arc::clone(&entry.method), params);
                        }
                    }
                    continue;
                }
                jobs = pool()
                    .ready
                    .wait(jobs)
                    .unwrap_or_else(PoisonError::into_inner);
            }
        };
        let envelope = execute(&method, &params, Some(&ctx));
        let ok = envelope_is_ok(&envelope);
        lock().finish(ctx.id, envelope);
        events().done(ctx.id, ok);
    }
}

/// `[A-Za-z0-9_-]{1,64}`, the request id every export that takes one accepts.
fn valid_request_id(id: &str) -> bool {
    (1..=64).contains(&id.len())
        && id
            .bytes()
            .all(|byte| byte.is_ascii_alphanumeric() || byte == b'-' || byte == b'_')
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct StartParams {
    method: String,
    #[serde(default)]
    params: Value,
    #[serde(default)]
    request_id: Option<String>,
}

/// `job.start {method, params, request_id?}` → `{job, cancellable}`.
fn start(request: &Request<'_>) -> String {
    let start: StartParams = match request.parse() {
        Ok(start) => start,
        Err(envelope) => return envelope,
    };
    if start
        .request_id
        .as_deref()
        .is_some_and(|id| !valid_request_id(id))
    {
        return invalid_params(request.method, "request_id must match [A-Za-z0-9_-]{1,64}");
    }
    let method = match resolve(&start.method) {
        Ok(method) => method,
        Err(envelope) => return envelope,
    };
    if !method.runs_as_job() {
        return invalid_params(&method.name, "this method does not run as a job");
    }
    let mut params = start.params;
    let mut jobs = lock();
    if jobs.queue.len() >= QUEUE_LIMIT {
        return envelope_err("dispatch_busy", Value::Null);
    }
    let id = jobs.next_id;
    jobs.next_id += 1;
    if method.request_id {
        if let Value::Object(object) = &mut params {
            if !object.contains_key("request_id") {
                let filled = start.request_id.unwrap_or_else(|| format!("job-{id}"));
                object.insert("request_id".into(), Value::String(filled));
            }
        }
    }
    let cancel = method.cancel.and_then(|cancel| cancel(&params));
    let cancellable = cancel.is_some() || method.flags.contains(Flags::CANCELLABLE);
    let bytes = match serde_json::to_vec(&params) {
        Ok(bytes) => bytes,
        Err(error) => return invalid_params(&method.name, &error.to_string()),
    };
    jobs.entries.insert(
        id,
        Entry {
            ctx: Arc::new(JobCtx::new(id, cancel)),
            method,
            state: State::Queued(bytes),
        },
    );
    jobs.queue.push_back(id);
    drop(jobs);
    start_workers();
    pool().ready.notify_one();
    envelope_ok(json!({"job": id, "cancellable": cancellable}))
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct JobParams {
    job: U53,
}

/// `job.result {job}` → the method's envelope as an object in `value`, once; `dispatch_job_pending` before it ends.
fn result(request: &Request<'_>) -> String {
    let JobParams { job } = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let id = job.0;
    let mut jobs = lock();
    jobs.evict(Instant::now());
    match jobs.entries.get(&id).map(|entry| &entry.state) {
        None => envelope_err("dispatch_unknown_job", json!({"job": id})),
        Some(State::Queued(_) | State::Running) => {
            envelope_err("dispatch_job_pending", json!({"job": id}))
        }
        Some(State::Done { .. }) => {
            if let Some(position) = jobs.finished.iter().position(|&done| done == id) {
                jobs.finished.remove(position);
            }
            let envelope = jobs.forget(id).unwrap_or_default();
            // The envelope is already JSON; splice it in rather than parse a result that may be tens of MiB.
            format!(r#"{{"ok":true,"value":{envelope}}}"#)
        }
    }
}

/// Whether job `id` is still running: not finished, taken or evicted.
fn is_running(id: u64) -> bool {
    matches!(
        lock().entries.get(&id).map(|entry| &entry.state),
        Some(State::Running)
    )
}

/// Make a cancel call and read its answer as `CancelAck` says to: whether the job will stop.
fn send_cancel(id: u64, action: &CancelAction) -> bool {
    let params = action.params.to_string();
    let call = || super::call(action.method, params.as_bytes());
    let accepted = |answer: &str| {
        serde_json::from_str::<Value>(answer).is_ok_and(|answer| answer["ok"] == Value::Bool(true))
    };
    match action.ack {
        CancelAck::Remembered | CancelAck::Repeated => accepted(&call()),
        CancelAck::Unconfirmed => {
            // The call may land before the export registered the work it names, where it does nothing and says nothing; repeating it covers that window, and only the job ending shows that it took.
            let deadline = Instant::now() + UNCONFIRMED_CANCEL_WINDOW;
            loop {
                call();
                if !is_running(id) {
                    return true;
                }
                if Instant::now() >= deadline {
                    return false;
                }
                std::thread::sleep(UNCONFIRMED_CANCEL_INTERVAL);
            }
        }
    }
}

/// `job.cancel {job}` → `{cancelled, detached}`.
///
/// A job still waiting for a worker never starts: its result is `dispatch_cancelled`. A running job is flagged (`JobCtx::is_cancelled`), and a job with a cancel call gets that call: `cancelled` is whether the job will stop, read from the call's answer as its `CancelAck` says. A target that cannot confirm is repeated for up to a second and reported cancelled only once the job has ended; `{cancelled:false, detached:false}` then means the cancel was sent but the job still runs, and its `job.done` tells how it ended. A job whose method watches the flag is reported cancelled; any other keeps running detached, with only the flag set. A finished job is left as it is.
fn cancel(request: &Request<'_>) -> String {
    let JobParams { job } = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let id = job.0;
    let mut jobs = lock();
    let Some(entry) = jobs.entries.get(&id) else {
        return envelope_err("dispatch_unknown_job", json!({"job": id}));
    };
    entry.ctx.mark_cancelled();
    let running = match entry.state {
        State::Done { .. } => {
            return envelope_ok(json!({"cancelled": false, "detached": false}));
        }
        State::Queued(_) => None,
        State::Running => Some((
            entry.ctx.cancel.clone(),
            entry.method.flags.contains(Flags::CANCELLABLE),
        )),
    };
    let Some((action, cooperative)) = running else {
        if let Some(position) = jobs.queue.iter().position(|&queued| queued == id) {
            jobs.queue.remove(position);
        }
        jobs.finish(id, envelope_err("dispatch_cancelled", json!({"job": id})));
        drop(jobs);
        events().done(id, false);
        return envelope_ok(json!({"cancelled": true, "detached": false}));
    };
    drop(jobs);
    match action {
        Some(action) => {
            let cancelled = send_cancel(id, &action);
            envelope_ok(json!({"cancelled": cancelled, "detached": false}))
        }
        None if cooperative => envelope_ok(json!({"cancelled": true, "detached": false})),
        None => envelope_ok(json!({"cancelled": false, "detached": true})),
    }
}

pub(crate) fn register_methods() {
    register(
        Method::new("job.start", Origin::Builtin, Flags::NONE, start).with_args(&[
            Arg::new("method", Enc::Text),
            Arg::new("params", Enc::Json),
            Arg::new("request_id", Enc::OptText),
        ]),
    );
    register(
        Method::new("job.result", Origin::Builtin, Flags::NONE, result)
            .with_args(&[Arg::new("job", Enc::U64)]),
    );
    register(
        Method::new("job.cancel", Origin::Builtin, Flags::NONE, cancel)
            .with_args(&[Arg::new("job", Enc::U64)]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    fn finished_jobs(envelopes: &[&str]) -> Jobs {
        let method = Arc::new(Method::new(
            "test.eviction",
            Origin::HostApiExt,
            Flags::JOB_ALLOWED,
            |_: &Request<'_>| envelope_ok(Value::Null),
        ));
        let mut jobs = Jobs {
            next_id: 1,
            queue: VecDeque::new(),
            entries: HashMap::new(),
            finished: VecDeque::new(),
            finished_bytes: 0,
        };
        for (index, envelope) in envelopes.iter().enumerate() {
            let id = index as u64 + 1;
            jobs.entries.insert(
                id,
                Entry {
                    ctx: Arc::new(JobCtx::new(id, None)),
                    method: Arc::clone(&method),
                    state: State::Running,
                },
            );
            jobs.finished_bytes += envelope.len();
            jobs.entries.get_mut(&id).unwrap().state = State::Done {
                envelope: (*envelope).to_owned(),
                at: Instant::now(),
            };
            jobs.finished.push_back(id);
        }
        jobs
    }

    #[test]
    fn results_are_evicted_oldest_first_by_count_bytes_and_age() {
        let now = Instant::now();
        let mut jobs = finished_jobs(&["aaaa", "bb", "c"]);
        jobs.evict_within(now, 2, usize::MAX, Duration::from_secs(60));
        assert_eq!(jobs.finished, [2, 3]);
        assert!(!jobs.entries.contains_key(&1));
        assert_eq!(jobs.finished_bytes, 3);

        let mut jobs = finished_jobs(&["aaaa", "bb", "c"]);
        jobs.evict_within(now, 10, 3, Duration::from_secs(60));
        assert_eq!(
            jobs.finished,
            [2, 3],
            "7 bytes over a limit of 3 drops the oldest"
        );

        let mut jobs = finished_jobs(&["aaaa", "bb", "c"]);
        jobs.evict_within(
            now + Duration::from_secs(61),
            10,
            usize::MAX,
            Duration::from_secs(60),
        );
        assert!(jobs.finished.is_empty() && jobs.entries.is_empty());
        assert_eq!(jobs.finished_bytes, 0);

        // A taken result leaves no bytes behind.
        let mut jobs = finished_jobs(&["aaaa", "bb"]);
        jobs.finished.retain(|&id| id != 1);
        assert_eq!(jobs.forget(1).as_deref(), Some("aaaa"));
        assert_eq!(jobs.finished_bytes, 2);
        assert_eq!(jobs.forget(1), None);
    }

    #[test]
    fn request_ids_are_short_identifiers() {
        for id in ["a", "job-12", "A_b-9", &"x".repeat(64)] {
            assert!(valid_request_id(id), "{id}");
        }
        for id in ["", "has space", "dot.ted", &"x".repeat(65), "汉"] {
            assert!(!valid_request_id(id), "{id}");
        }
    }
}
