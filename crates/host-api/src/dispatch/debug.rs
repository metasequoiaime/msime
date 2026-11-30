//! Methods for testing the dispatcher end to end (feature `dispatch-test`): jobs, progress, cancellation and host calls exercised without touching any real export, whose test state is thread-local under `cfg(test)`.

use super::{
    envelope_ok, host_call, register, Arg, CancelAck, CancelAction, Enc, Flags, Method, Origin,
    Request, DEFAULT_HOST_CALL_TIMEOUT,
};
use serde::Deserialize;
use serde_json::{json, Value};
use std::time::{Duration, Instant};

const MAX_STEPS: u64 = 100_000;
const MAX_DELAY_MS: u64 = 10_000;
const MAX_PROBE_MS: u64 = 60_000;

/// `debug.echo <any>` → the params as the value.
fn echo(request: &Request<'_>) -> String {
    match serde_json::from_slice::<Value>(request.params) {
        Ok(value) => envelope_ok(value),
        Err(error) => super::invalid_params(request.method, &error.to_string()),
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ProgressParams {
    steps: u64,
    #[serde(default)]
    delay_ms: u64,
    /// Also emit a `job.delta` per step; deltas are never coalesced, so this fills the event ring.
    #[serde(default)]
    delta: bool,
}

/// `debug.progress {steps, delay_ms, delta?}` (job only) → `{steps}`: the number of steps run. Each step reports `{step, steps}` and stops early once the job is cancelled.
fn progress(request: &Request<'_>) -> String {
    let params: ProgressParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    if params.steps > MAX_STEPS || params.delay_ms > MAX_DELAY_MS {
        return super::invalid_params(request.method, "steps or delay_ms out of range");
    }
    let Some(job) = request.job else {
        return super::envelope_err("dispatch_requires_job", json!({"method": request.method}));
    };
    let mut ran = 0;
    for step in 1..=params.steps {
        if job.is_cancelled() {
            break;
        }
        job.progress(json!({"step": step, "steps": params.steps}));
        if params.delta {
            job.delta(&step.to_string());
        }
        ran = step;
        if params.delay_ms > 0 {
            std::thread::sleep(Duration::from_millis(params.delay_ms));
        }
    }
    envelope_ok(json!({ "steps": ran }))
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct HostCallParams {
    op: String,
    #[serde(default)]
    data: Value,
    #[serde(default)]
    timeout_ms: Option<u64>,
}

/// `debug.host_call {op, data?, timeout_ms?}` → the host's reply, or `host_unavailable` / `host_timeout` / the host's error code with `{op}`.
fn host(request: &Request<'_>) -> String {
    let params: HostCallParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let timeout = params
        .timeout_ms
        .map_or(DEFAULT_HOST_CALL_TIMEOUT, Duration::from_millis);
    match host_call(&params.op, params.data, timeout) {
        Ok(value) => envelope_ok(value),
        Err(error) => error.envelope(&params.op),
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ProbeParams {
    /// `"action"` (the default) gives the job a cancel call whose answer is trusted (`CancelAck::Remembered`); `"detached"` gives it none; `"unconfirmed"` gives it one that confirms nothing (`CancelAck::Unconfirmed`); `"stubborn"` is `"unconfirmed"` with a probe that ignores the cancel and runs until its timeout.
    #[serde(default)]
    mode: Option<String>,
    #[serde(default)]
    timeout_ms: Option<u64>,
}

/// `debug.cancel_probe {mode?, timeout_ms?}` (job only) → `{cancelled}`: reports `{running:true}` as progress once a worker runs it, so a driver can cancel it running rather than queued, then waits until the job is cancelled (unless `stubborn`) or the timeout (10 s by default) passes.
fn cancel_probe(request: &Request<'_>) -> String {
    let params: ProbeParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let timeout_ms = params.timeout_ms.unwrap_or(10_000);
    if timeout_ms > MAX_PROBE_MS
        || !matches!(
            params.mode.as_deref(),
            None | Some("action" | "detached" | "unconfirmed" | "stubborn")
        )
    {
        return super::invalid_params(request.method, "mode or timeout_ms out of range");
    }
    let Some(job) = request.job else {
        return super::envelope_err("dispatch_requires_job", json!({"method": request.method}));
    };
    job.progress(json!({ "running": true }));
    let stubborn = params.mode.as_deref() == Some("stubborn");
    let deadline = Instant::now() + Duration::from_millis(timeout_ms);
    while (stubborn || !job.is_cancelled()) && Instant::now() < deadline {
        std::thread::sleep(Duration::from_millis(5));
    }
    envelope_ok(json!({ "cancelled": job.is_cancelled() }))
}

/// The probe's cancel call: `debug.echo`, read as the mode says.
fn cancel_probe_action(params: &Value) -> Option<CancelAction> {
    let ack = match params.get("mode").and_then(Value::as_str) {
        Some("detached") => return None,
        Some("unconfirmed" | "stubborn") => CancelAck::Unconfirmed,
        _ => CancelAck::Remembered,
    };
    Some(CancelAction {
        method: "debug.echo",
        params: json!({ "cancel": "debug.cancel_probe" }),
        ack,
    })
}

pub(crate) fn register_methods() {
    register(Method::new(
        "debug.echo",
        Origin::Builtin,
        Flags::JOB_ALLOWED,
        echo,
    ));
    register(
        Method::new(
            "debug.progress",
            Origin::Builtin,
            Flags::JOB_REQUIRED | Flags::CANCELLABLE,
            progress,
        )
        .with_args(&[
            Arg::new("steps", Enc::U64),
            Arg::new("delay_ms", Enc::U64),
            Arg::new("delta", Enc::Bool),
        ]),
    );
    register(
        Method::new("debug.host_call", Origin::Builtin, Flags::JOB_ALLOWED, host).with_args(&[
            Arg::new("op", Enc::Text),
            Arg::new("data", Enc::Json),
            Arg::new("timeout_ms", Enc::U64),
        ]),
    );
    register(
        Method::new(
            "debug.cancel_probe",
            Origin::Builtin,
            Flags::JOB_REQUIRED,
            cancel_probe,
        )
        .with_args(&[
            Arg::new("mode", Enc::OptText),
            Arg::new("timeout_ms", Enc::U64),
        ])
        .with_cancel("debug.echo", cancel_probe_action),
    );
}
