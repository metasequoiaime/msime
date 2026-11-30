//! `msime-host-bridge`: the generic dispatcher over stdio, so Go tests built with `CGO_ENABLED=0` can call the real Rust settings host. Development and testing only; no shipped app uses it.
//!
//! Each line on stdin is a request, `{"id":n,"method":"...","params":<json>}`; each line on stdout is the answer, `{"id":n,"envelope":<envelope>}`, written whole. Requests run on a pool of threads, so a long `events.poll` does not hold up other calls, and answers may come back in any order. End of input ends the process: calls already sent get up to two seconds to answer (a pipe of requests closed right after writing still gets its answers), and anything longer is abandoned. A waiting `events.poll` is abandoned at once rather than counted, since it only waits for events nobody is left to read; without that, every client close would take the whole grace period.
//!
//! On the desktop the bridge first initializes the settings host for the platform it was built for, with `MSIME_CLIENT_HOST_OPTIONS` as the HostOptions document when that is set, so it answers what the settings app's library answers.

use msime_host_api::dispatch;
use serde_json::{json, Value};
use std::io::{BufRead, Write};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::mpsc;
use std::sync::{Arc, Mutex, PoisonError};
use std::time::{Duration, Instant};

/// Threads answering requests. More than the dispatcher's job workers, since a request thread may sit in a 25 s `events.poll`.
const THREADS: usize = 16;

/// How long calls still running at end of input may take to answer before the process exits.
const EXIT_GRACE: Duration = Duration::from_secs(2);

struct Call {
    id: Value,
    method: String,
    params: Vec<u8>,
}

impl Call {
    /// Whether end of input waits for this call: everything but `events.poll`, a long poll that only ever ends for events or its own timeout.
    fn holds_exit(&self) -> bool {
        self.method != "events.poll"
    }
}

/// One input line as a call, or the answer to send back for a line that is not one.
fn parse(line: &str) -> Result<Call, (Value, String)> {
    let request: Value = serde_json::from_str(line).map_err(|error| {
        (
            Value::Null,
            dispatch::invalid_params("", &format!("request is not JSON: {error}")),
        )
    })?;
    let Value::Object(mut request) = request else {
        return Err((
            Value::Null,
            dispatch::invalid_params("", "request must be an object"),
        ));
    };
    let id = request.remove("id").unwrap_or(Value::Null);
    let Some(Value::String(method)) = request.remove("method") else {
        return Err((id, dispatch::invalid_params("", "method must be a string")));
    };
    let params = request.remove("params").unwrap_or(Value::Null);
    if let Some(key) = request.keys().next() {
        let detail = format!("unknown key {key}");
        return Err((id, dispatch::invalid_params(&method, &detail)));
    }
    Ok(Call {
        id,
        method,
        params: params.to_string().into_bytes(),
    })
}

fn answer(output: &Mutex<std::io::Stdout>, id: &Value, envelope: &str) {
    // The envelope is compact JSON already; it is spliced in rather than parsed again.
    let line = format!("{{\"id\":{id},\"envelope\":{envelope}}}\n");
    let mut output = output.lock().unwrap_or_else(PoisonError::into_inner);
    // A closed stdout means the test driving the bridge is gone; nothing is left to tell.
    let _ = output.write_all(line.as_bytes());
    let _ = output.flush();
}

#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
fn init_settings_host() -> Result<(), String> {
    let platform = if cfg!(target_os = "macos") {
        "macos"
    } else if cfg!(target_os = "windows") {
        "windows"
    } else {
        "linux"
    };
    let mut request = json!({ "platform": platform });
    if let Some(path) = std::env::var_os("MSIME_CLIENT_HOST_OPTIONS") {
        request["host_options_path"] = json!(path.to_string_lossy());
    }
    let envelope: Value =
        serde_json::from_str(&msime_settings_host::init(request.to_string().as_bytes()))
            .map_err(|error| error.to_string())?;
    if envelope["ok"] == Value::Bool(true) {
        Ok(())
    } else {
        Err(envelope.to_string())
    }
}

#[cfg(not(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
)))]
fn init_settings_host() -> Result<(), String> {
    dispatch::ensure_initialized();
    Ok(())
}

fn main() {
    if let Err(error) = init_settings_host() {
        eprintln!("msime-host-bridge: settings host init failed: {error}");
        std::process::exit(1);
    }
    let output = Arc::new(Mutex::new(std::io::stdout()));
    let (sender, receiver) = mpsc::channel::<Call>();
    let receiver = Arc::new(Mutex::new(receiver));
    let in_flight = Arc::new(AtomicUsize::new(0));
    for index in 0..THREADS {
        let receiver = Arc::clone(&receiver);
        let output = Arc::clone(&output);
        let in_flight = Arc::clone(&in_flight);
        std::thread::Builder::new()
            .name(format!("msime-host-bridge-{index}"))
            .spawn(move || loop {
                let next = receiver
                    .lock()
                    .unwrap_or_else(PoisonError::into_inner)
                    .recv();
                let Ok(call) = next else { return };
                let envelope = dispatch::call(&call.method, &call.params);
                answer(&output, &call.id, &envelope);
                if call.holds_exit() {
                    in_flight.fetch_sub(1, Ordering::AcqRel);
                }
            })
            .expect("spawn a bridge thread");
    }
    for line in std::io::stdin().lock().lines() {
        let Ok(line) = line else { break };
        if line.trim().is_empty() {
            continue;
        }
        match parse(&line) {
            Ok(call) => {
                if call.holds_exit() {
                    in_flight.fetch_add(1, Ordering::AcqRel);
                }
                if sender.send(call).is_err() {
                    break;
                }
            }
            Err((id, envelope)) => answer(&output, &id, &envelope),
        }
    }
    let deadline = Instant::now() + EXIT_GRACE;
    while in_flight.load(Ordering::Acquire) > 0 && Instant::now() < deadline {
        std::thread::sleep(Duration::from_millis(5));
    }
    let _ = output
        .lock()
        .unwrap_or_else(PoisonError::into_inner)
        .flush();
    std::process::exit(0);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn lines_parse_into_calls_or_answers() {
        let call = parse(r#"{"id":7,"method":"events.poll","params":{"after":0}}"#)
            .ok()
            .unwrap();
        assert_eq!(call.id, json!(7));
        assert_eq!(call.method, "events.poll");
        assert_eq!(call.params, br#"{"after":0}"#);
        let bare = parse(r#"{"id":"a","method":"dispatch.describe"}"#)
            .ok()
            .unwrap();
        assert_eq!(bare.params, b"null");
        for (line, id) in [
            ("not json", Value::Null),
            ("[1]", Value::Null),
            (r#"{"id":3}"#, json!(3)),
            (r#"{"id":4,"method":"x","extra":1}"#, json!(4)),
        ] {
            let (answered, envelope) = parse(line).err().unwrap();
            assert_eq!(answered, id, "{line}");
            let envelope: Value = serde_json::from_str(&envelope).unwrap();
            assert_eq!(envelope["error"], "dispatch_invalid_params", "{line}");
        }
    }
}
