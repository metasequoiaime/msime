//! Calls from Rust to the caller of `msime_client_call`: `host_call` enqueues a `host.call` event, the caller handles it and answers with `host.reply`.
//!
//! Only an op the caller has declared with `host.serve` is ever enqueued; any other answers `host_unavailable` at once, so code that can fall back (Google login opening a browser, say) never waits on a caller that cannot help.
//!
//! Declarations are process-wide and outlive any one caller: on iOS, in the Android main process and in the desktop library, the core stays loaded after the settings window that declared an op has closed. That caller withdraws its ops with `host.unserve` when it closes, so later host calls fall back at once instead of waiting out the timeout for a reply nobody will send, and calls still waiting for it end as `host_unavailable`.

use super::events::events;
use super::{envelope_err, envelope_ok, register, Arg, Enc, Flags, Method, Origin, Request, U53};
use serde::Deserialize;
use serde_json::{json, Value};
use std::collections::{HashMap, HashSet};
use std::sync::{Condvar, Mutex, MutexGuard, OnceLock, PoisonError};
use std::time::{Duration, Instant};

/// How long `host_call` waits for `host.reply` unless told otherwise.
pub const DEFAULT_HOST_CALL_TIMEOUT: Duration = Duration::from_secs(20);

/// Longest op name `host.serve` accepts, in bytes.
const MAX_OP_BYTES: usize = 128;

/// Why a host call produced no value.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum HostCallError {
    /// No caller has declared the op with `host.serve`.
    Unavailable,
    /// No `host.reply` arrived before the deadline.
    Timeout,
    /// The caller replied with an error code.
    Failed(String),
}

impl HostCallError {
    /// The envelope error code: `host_unavailable`, `host_timeout`, or the code the caller replied with.
    pub fn code(&self) -> &str {
        match self {
            HostCallError::Unavailable => "host_unavailable",
            HostCallError::Timeout => "host_timeout",
            HostCallError::Failed(code) => code,
        }
    }

    /// The error envelope for this failure of `op`.
    pub fn envelope(&self, op: &str) -> String {
        envelope_err(self.code(), json!({ "op": op }))
    }
}

struct Pending {
    op: String,
    /// The reply once it has arrived.
    reply: Option<Result<Value, String>>,
}

struct Calls {
    next_id: u64,
    /// Calls waiting for a reply.
    pending: HashMap<u64, Pending>,
}

/// Lock order: `served` before `calls`. `host_call` checks the op and records its pending call under both, and `host.unserve` withdraws ops and fails their pending calls under both, so a call either sees the op withdrawn or is recorded before the withdrawal fails it.
struct HostRpc {
    served: Mutex<HashSet<String>>,
    calls: Mutex<Calls>,
    replied: Condvar,
}

fn rpc() -> &'static HostRpc {
    static RPC: OnceLock<HostRpc> = OnceLock::new();
    RPC.get_or_init(|| HostRpc {
        served: Mutex::new(HashSet::new()),
        calls: Mutex::new(Calls {
            next_id: 1,
            pending: HashMap::new(),
        }),
        replied: Condvar::new(),
    })
}

fn calls() -> MutexGuard<'static, Calls> {
    rpc().calls.lock().unwrap_or_else(PoisonError::into_inner)
}

fn served() -> MutexGuard<'static, HashSet<String>> {
    rpc().served.lock().unwrap_or_else(PoisonError::into_inner)
}

/// Whether the caller has declared `op` with `host.serve`.
pub fn host_serves(op: &str) -> bool {
    served().contains(op)
}

/// Ask the caller to perform `op` with `data` and wait up to `timeout` for its reply. Blocks the calling thread; never call it where the caller's reply would have to come through the same thread.
pub fn host_call(op: &str, data: Value, timeout: Duration) -> Result<Value, HostCallError> {
    let id = {
        let served = served();
        if !served.contains(op) {
            return Err(HostCallError::Unavailable);
        }
        let mut calls = calls();
        let id = calls.next_id;
        calls.next_id += 1;
        calls.pending.insert(
            id,
            Pending {
                op: op.to_owned(),
                reply: None,
            },
        );
        id
    };
    events().emit(
        "host.call",
        None,
        json!({"call": id, "op": op, "data": data}),
    );
    let deadline = Instant::now() + timeout;
    let mut calls = calls();
    loop {
        if calls
            .pending
            .get(&id)
            .is_some_and(|pending| pending.reply.is_some())
        {
            let reply = calls.pending.remove(&id).and_then(|pending| pending.reply);
            return match reply {
                Some(Ok(value)) => Ok(value),
                // The caller has nobody to perform the op (Go answers so for an op it no longer serves), or withdrew it with host.unserve: the same as never having declared it, so callers fall back.
                Some(Err(code)) if code == HostCallError::Unavailable.code() => {
                    Err(HostCallError::Unavailable)
                }
                Some(Err(code)) => Err(HostCallError::Failed(code)),
                None => Err(HostCallError::Timeout),
            };
        }
        let now = Instant::now();
        if now >= deadline {
            calls.pending.remove(&id);
            return Err(HostCallError::Timeout);
        }
        calls = rpc()
            .replied
            .wait_timeout(calls, deadline - now)
            .unwrap_or_else(PoisonError::into_inner)
            .0;
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ServeParams {
    ops: Vec<String>,
}

/// `host.serve {ops}` → null. Adds to the ops already declared.
fn serve(request: &Request<'_>) -> String {
    let params: ServeParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    if params
        .ops
        .iter()
        .any(|op| op.is_empty() || op.len() > MAX_OP_BYTES)
    {
        return super::invalid_params(request.method, "each op must be 1 to 128 bytes");
    }
    served().extend(params.ops);
    envelope_ok(Value::Null)
}

/// `host.unserve {ops}` → null. Withdraws ops declared with `host.serve`, as a caller does when it closes; an op that was not declared is ignored. Host calls still waiting for a withdrawn op end as `host_unavailable`, since the caller that would have answered them is gone.
fn unserve(request: &Request<'_>) -> String {
    let params: ServeParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    {
        let mut served = served();
        for op in &params.ops {
            served.remove(op);
        }
        // Still under `served`: a host_call that saw the op declared has recorded its pending call by now, so it is failed here rather than left to time out.
        let mut calls = calls();
        for pending in calls.pending.values_mut() {
            if pending.reply.is_none() && params.ops.contains(&pending.op) {
                pending.reply = Some(Err(HostCallError::Unavailable.code().to_owned()));
            }
        }
    }
    rpc().replied.notify_all();
    envelope_ok(Value::Null)
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ReplyParams {
    call: U53,
    #[serde(default)]
    result: Value,
    #[serde(default)]
    error: Option<String>,
}

/// `host.reply {call, result?, error?}` → null. A reply to a call that already timed out, or was never made, is dropped.
fn reply(request: &Request<'_>) -> String {
    let params: ReplyParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let reply = match params.error {
        Some(code) if code.is_empty() => {
            return super::invalid_params(request.method, "error must not be empty");
        }
        Some(code) => Err(code),
        None => Ok(params.result),
    };
    {
        let mut calls = calls();
        if let Some(pending) = calls.pending.get_mut(&params.call.0) {
            pending.reply = Some(reply);
        }
    }
    rpc().replied.notify_all();
    envelope_ok(Value::Null)
}

pub(crate) fn register_methods() {
    register(
        Method::new("host.serve", Origin::Builtin, Flags::NONE, serve)
            .with_args(&[Arg::new("ops", Enc::Json)]),
    );
    register(
        Method::new("host.unserve", Origin::Builtin, Flags::NONE, unserve)
            .with_args(&[Arg::new("ops", Enc::Json)]),
    );
    register(
        Method::new("host.reply", Origin::Builtin, Flags::NONE, reply).with_args(&[
            Arg::new("call", Enc::U64),
            Arg::new("result", Enc::Json),
            Arg::new("error", Enc::OptText),
        ]),
    );
}
