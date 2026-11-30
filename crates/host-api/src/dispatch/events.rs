//! The event ring `events.poll` reads: job progress, deltas and completion, host calls, and the watchers' change notices.
//!
//! Events carry a sequence number that only grows. The ring keeps the newest 1024; a poll whose `after` is older than an event the ring has already dropped is told so (`dropped`), so the caller can fetch the results of the jobs it was waiting on and reload its state. Progress is coalesced: a newer progress of a job replaces its older progress while no poll has returned that one yet. Every enqueue wakes every waiting poll.

use super::{envelope_ok, register, Flags, Method, Origin, Request, U53};
use serde::Deserialize;
use serde_json::{json, Value};
use std::collections::{HashMap, VecDeque};
use std::sync::{Condvar, Mutex, OnceLock, PoisonError};
use std::time::{Duration, Instant};

/// How many events the ring keeps.
pub(crate) const CAPACITY: usize = 1024;
/// The longest a poll may wait.
pub(crate) const MAX_WAIT_MS: u64 = 25_000;
/// The most events one poll returns.
pub(crate) const MAX_EVENTS: u64 = 256;
const DEFAULT_EVENTS: u64 = 64;

#[derive(Clone, Debug)]
pub(crate) struct Event {
    pub(crate) seq: u64,
    pub(crate) kind: String,
    pub(crate) job: Option<u64>,
    pub(crate) data: Value,
}

impl Event {
    fn to_json(&self) -> Value {
        let mut event = json!({"seq": self.seq, "type": self.kind, "data": self.data});
        if let Some(job) = self.job {
            event["job"] = json!(job);
        }
        event
    }
}

#[derive(Debug)]
pub(crate) struct Poll {
    pub(crate) events: Vec<Event>,
    pub(crate) next: u64,
    pub(crate) dropped: bool,
}

/// The ring itself, without its lock, so the tests can drive one of their own.
pub(crate) struct Ring {
    capacity: usize,
    events: VecDeque<Event>,
    /// The sequence number of the newest event; 0 before the first.
    last_seq: u64,
    /// The newest sequence number pushed out because the ring was full.
    evicted_upto: u64,
    /// The newest sequence number any poll has returned.
    delivered_upto: u64,
    /// For each job, the sequence number of its latest progress event.
    progress: HashMap<u64, u64>,
}

impl Ring {
    pub(crate) fn new(capacity: usize) -> Ring {
        Ring {
            capacity,
            events: VecDeque::with_capacity(capacity),
            last_seq: 0,
            evicted_upto: 0,
            delivered_upto: 0,
            progress: HashMap::new(),
        }
    }

    pub(crate) fn push(&mut self, kind: &str, job: Option<u64>, data: Value) -> u64 {
        while self.events.len() >= self.capacity {
            if let Some(evicted) = self.events.pop_front() {
                self.evicted_upto = evicted.seq;
                if let Some(job) = evicted.job {
                    if self.progress.get(&job) == Some(&evicted.seq) {
                        self.progress.remove(&job);
                    }
                }
            }
        }
        self.last_seq += 1;
        self.events.push_back(Event {
            seq: self.last_seq,
            kind: kind.to_owned(),
            job,
            data,
        });
        self.last_seq
    }

    /// Push a `job.progress`, first removing the job's previous progress if no poll has returned it yet.
    pub(crate) fn push_progress(&mut self, job: u64, data: Value) -> u64 {
        if let Some(&previous) = self.progress.get(&job) {
            if previous > self.delivered_upto {
                if let Ok(index) = self
                    .events
                    .binary_search_by_key(&previous, |event| event.seq)
                {
                    self.events.remove(index);
                }
            }
        }
        let seq = self.push("job.progress", Some(job), data);
        self.progress.insert(job, seq);
        seq
    }

    /// Forget a finished job's progress, so a later progress cannot replace the last one it sent.
    pub(crate) fn finish(&mut self, job: u64) {
        self.progress.remove(&job);
    }

    /// The events after `after`, at most `max`; `None` while there is nothing to report yet.
    pub(crate) fn collect(&mut self, after: u64, max: usize) -> Option<Poll> {
        if after > self.last_seq {
            // A sequence number this ring never issued, such as one from before the process restarted.
            return Some(Poll {
                events: Vec::new(),
                next: self.last_seq,
                dropped: true,
            });
        }
        let dropped = after < self.evicted_upto;
        let start = self.events.partition_point(|event| event.seq <= after);
        let events: Vec<Event> = self.events.range(start..).take(max).cloned().collect();
        if events.is_empty() && !dropped {
            return None;
        }
        let next = events.last().map_or(self.last_seq, |event| event.seq);
        self.delivered_upto = self.delivered_upto.max(next);
        Some(Poll {
            events,
            next,
            dropped,
        })
    }
}

pub(crate) struct Events {
    ring: Mutex<Ring>,
    wake: Condvar,
}

impl Events {
    fn lock(&self) -> std::sync::MutexGuard<'_, Ring> {
        self.ring.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub(crate) fn emit(&self, kind: &str, job: Option<u64>, data: Value) {
        self.lock().push(kind, job, data);
        self.wake.notify_all();
    }

    pub(crate) fn progress(&self, job: u64, data: Value) {
        self.lock().push_progress(job, data);
        self.wake.notify_all();
    }

    /// Emit `job.done` and forget the job's progress.
    pub(crate) fn done(&self, job: u64, ok: bool) {
        {
            let mut ring = self.lock();
            ring.finish(job);
            ring.push("job.done", Some(job), json!({"ok": ok}));
        }
        self.wake.notify_all();
    }

    pub(crate) fn poll(&self, after: u64, max: usize, wait: Duration) -> Poll {
        let deadline = Instant::now() + wait;
        let mut ring = self.lock();
        loop {
            if let Some(poll) = ring.collect(after, max) {
                return poll;
            }
            let now = Instant::now();
            if now >= deadline {
                return Poll {
                    events: Vec::new(),
                    next: after,
                    dropped: false,
                };
            }
            ring = self
                .wake
                .wait_timeout(ring, deadline - now)
                .unwrap_or_else(PoisonError::into_inner)
                .0;
        }
    }
}

#[cfg(test)]
impl Events {
    /// The newest sequence number issued so far.
    pub(crate) fn head(&self) -> u64 {
        self.lock().last_seq
    }
}

pub(crate) fn events() -> &'static Events {
    static EVENTS: OnceLock<Events> = OnceLock::new();
    EVENTS.get_or_init(|| Events {
        ring: Mutex::new(Ring::new(CAPACITY)),
        wake: Condvar::new(),
    })
}

/// Enqueue an event of `kind` with `data` for `events.poll`, waking every waiting poll.
pub fn emit_event(kind: &str, data: Value) {
    events().emit(kind, None, data);
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct PollParams {
    after: U53,
    #[serde(default)]
    max: Option<u64>,
    #[serde(default)]
    wait_ms: Option<u64>,
}

/// `events.poll {after, max?: 1..256 = 64, wait_ms?: 0..25000 = 0}` → `{events, next, dropped}`.
fn poll(request: &Request<'_>) -> String {
    let params: PollParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let max = params.max.unwrap_or(DEFAULT_EVENTS);
    if !(1..=MAX_EVENTS).contains(&max) {
        return super::invalid_params(request.method, "max must be from 1 to 256");
    }
    let wait_ms = params.wait_ms.unwrap_or(0);
    if wait_ms > MAX_WAIT_MS {
        return super::invalid_params(request.method, "wait_ms must be from 0 to 25000");
    }
    let poll = events().poll(
        params.after.0,
        usize::try_from(max).unwrap_or(usize::MAX),
        Duration::from_millis(wait_ms),
    );
    envelope_ok(json!({
        "events": poll.events.iter().map(Event::to_json).collect::<Vec<_>>(),
        "next": poll.next,
        "dropped": poll.dropped,
    }))
}

pub(crate) fn register_methods() {
    use super::{Arg, Enc};
    register(
        Method::new("events.poll", Origin::Builtin, Flags::NONE, poll).with_args(&[
            Arg::new("after", Enc::U64),
            Arg::new("max", Enc::U64),
            Arg::new("wait_ms", Enc::U64),
        ]),
    );
}
