//! The bridge binary driven the way the Go stdio transport drives it: JSON lines in, JSON lines out.

use serde_json::{json, Value};
use std::collections::HashMap;
use std::io::{BufRead, BufReader, Write};
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::mpsc::{self, Receiver};
use std::time::{Duration, Instant};

struct Bridge {
    child: Child,
    input: Option<ChildStdin>,
    lines: Receiver<Value>,
    pending: HashMap<String, Value>,
    next_id: u64,
}

impl Bridge {
    fn start() -> Bridge {
        let mut child = Command::new(env!("CARGO_BIN_EXE_msime-host-bridge"))
            .env_remove("MSIME_CLIENT_HOST_OPTIONS")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .expect("start the bridge");
        let output = child.stdout.take().expect("stdout");
        let (sender, lines) = mpsc::channel();
        std::thread::spawn(move || {
            for line in BufReader::new(output).lines() {
                let Ok(line) = line else { return };
                let value: Value = serde_json::from_str(&line).expect("each line is JSON");
                if sender.send(value).is_err() {
                    return;
                }
            }
        });
        Bridge {
            input: child.stdin.take(),
            child,
            lines,
            pending: HashMap::new(),
            next_id: 1,
        }
    }

    fn send_line(&mut self, line: &str) {
        let input = self.input.as_mut().expect("stdin open");
        input.write_all(line.as_bytes()).unwrap();
        input.write_all(b"\n").unwrap();
        input.flush().unwrap();
    }

    fn send(&mut self, method: &str, params: Value) -> u64 {
        let id = self.next_id;
        self.next_id += 1;
        self.send_line(&json!({"id": id, "method": method, "params": params}).to_string());
        id
    }

    /// The envelope answering `id`, keeping answers to other ids for later.
    fn wait(&mut self, id: &Value, timeout: Duration) -> Value {
        let key = id.to_string();
        let deadline = Instant::now() + timeout;
        loop {
            if let Some(answer) = self.pending.remove(&key) {
                return answer;
            }
            let left = deadline.saturating_duration_since(Instant::now());
            let line = self
                .lines
                .recv_timeout(left)
                .unwrap_or_else(|_| panic!("no answer to {key}"));
            self.pending
                .insert(line["id"].to_string(), line["envelope"].clone());
        }
    }

    fn call(&mut self, method: &str, params: Value) -> Value {
        let id = self.send(method, params);
        self.wait(&json!(id), Duration::from_secs(30))
    }
}

impl Drop for Bridge {
    fn drop(&mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

#[test]
fn the_bridge_answers_describe_and_reports_bad_lines() {
    let mut bridge = Bridge::start();
    let described = bridge.call("dispatch.describe", Value::Null);
    assert_eq!(described["ok"], true, "{described}");
    assert_eq!(described["value"]["abi"], 3);
    assert_eq!(described["value"]["dispatch"], 1);
    if cfg!(any(
        target_os = "macos",
        target_os = "windows",
        target_os = "linux"
    )) {
        assert_eq!(described["value"]["settings_host"], 1);
        let names: Vec<&str> = described["value"]["methods"]
            .as_array()
            .unwrap()
            .iter()
            .map(|method| method["name"].as_str().unwrap())
            .collect();
        assert!(names.contains(&"settings.oobe_status"));
    }
    assert_eq!(
        bridge.call("no_such_export", Value::Null),
        json!({"ok": false, "error": "dispatch_unknown_method", "method": "no_such_export"})
    );
    assert_eq!(
        bridge.call("simplified_to_traditional", json!("汉字")),
        json!({"ok": true, "value": "漢字"})
    );
    bridge.send_line("not json");
    let refused = bridge.wait(&Value::Null, Duration::from_secs(10));
    assert_eq!(refused["error"], "dispatch_invalid_params");
    bridge.send_line(r#"{"id":"text-id","method":"dispatch.describe","params":null}"#);
    assert_eq!(
        bridge.wait(&json!("text-id"), Duration::from_secs(10))["ok"],
        true
    );
}

#[test]
fn the_bridge_exits_at_the_end_of_its_input() {
    let mut bridge = Bridge::start();
    assert_eq!(bridge.call("dispatch.describe", Value::Null)["ok"], true);
    drop(bridge.input.take());
    let deadline = Instant::now() + Duration::from_secs(10);
    loop {
        if let Some(status) = bridge.child.try_wait().unwrap() {
            assert!(status.success(), "{status}");
            return;
        }
        assert!(Instant::now() < deadline, "the bridge outlived its input");
        std::thread::sleep(Duration::from_millis(10));
    }
}

#[test]
fn a_waiting_poll_does_not_hold_up_the_exit() {
    let mut bridge = Bridge::start();
    let head = bridge.call("events.poll", json!({"after": 0, "max": 256}))["value"]["next"]
        .as_u64()
        .unwrap();
    bridge.send("events.poll", json!({"after": head, "wait_ms": 25_000}));
    // Let a bridge thread pick the poll up, so it is in flight when the input ends.
    std::thread::sleep(Duration::from_millis(200));
    let started = Instant::now();
    drop(bridge.input.take());
    loop {
        if let Some(status) = bridge.child.try_wait().unwrap() {
            assert!(status.success(), "{status}");
            break;
        }
        assert!(
            started.elapsed() < Duration::from_secs(10),
            "the bridge outlived its input"
        );
        std::thread::sleep(Duration::from_millis(10));
    }
    assert!(
        started.elapsed() < Duration::from_secs(1),
        "exit took {:?} with only a poll waiting",
        started.elapsed()
    );
}

#[test]
fn a_long_poll_does_not_hold_up_other_calls() {
    let mut bridge = Bridge::start();
    let head = bridge.call("events.poll", json!({"after": 0, "max": 256}))["value"]["next"]
        .as_u64()
        .unwrap();
    bridge.send("events.poll", json!({"after": head, "wait_ms": 25_000}));
    let started = Instant::now();
    assert_eq!(
        bridge.call("simplified_to_traditional", json!("门")),
        json!({"ok": true, "value": "門"})
    );
    let watched = bridge.call(
        "events.watch",
        json!({"preferences_directory": std::env::temp_dir()}),
    );
    assert_eq!(watched["ok"], true, "{watched}");
    assert_eq!(
        bridge.call(
            "events.unwatch",
            json!({"watch": watched["value"]["watch"]})
        )["ok"],
        true
    );
    assert!(
        started.elapsed() < Duration::from_secs(5),
        "{:?}",
        started.elapsed()
    );
}

#[cfg(feature = "dispatch-test")]
mod debug_methods {
    use super::*;

    fn poll_until(
        bridge: &mut Bridge,
        mut after: u64,
        found: impl Fn(&Value) -> bool,
    ) -> (Value, u64) {
        let deadline = Instant::now() + Duration::from_secs(30);
        loop {
            assert!(Instant::now() < deadline, "event never arrived");
            let polled = bridge.call(
                "events.poll",
                json!({"after": after, "max": 256, "wait_ms": 2000}),
            );
            after = polled["value"]["next"].as_u64().unwrap();
            if let Some(event) = polled["value"]["events"]
                .as_array()
                .unwrap()
                .iter()
                .find(|event| found(event))
            {
                return (event.clone(), after);
            }
        }
    }

    fn start(bridge: &mut Bridge, method: &str, params: Value) -> u64 {
        let started = bridge.call("job.start", json!({"method": method, "params": params}));
        assert_eq!(started["ok"], true, "{started}");
        started["value"]["job"].as_u64().unwrap()
    }

    #[test]
    fn jobs_report_progress_and_their_result_once() {
        let mut bridge = Bridge::start();
        let job = start(
            &mut bridge,
            "debug.progress",
            json!({"steps": 5, "delay_ms": 40}),
        );
        assert_eq!(
            bridge.call("job.result", json!({"job": job}))["error"],
            "dispatch_job_pending"
        );
        let (done, _) = poll_until(&mut bridge, 0, |event| {
            event["type"] == "job.done" && event["job"] == job
        });
        assert_eq!(done["data"], json!({"ok": true}));
        assert_eq!(
            bridge.call("job.result", json!({"job": job})),
            json!({"ok": true, "value": {"ok": true, "value": {"steps": 5}}})
        );
        assert_eq!(
            bridge.call("job.result", json!({"job": job}))["error"],
            "dispatch_unknown_job"
        );
    }

    #[test]
    fn a_host_call_reaches_the_driver_and_its_reply_returns() {
        let mut bridge = Bridge::start();
        assert_eq!(
            bridge.call("host.serve", json!({"ops": ["open_url"]}))["ok"],
            true
        );
        let job = start(
            &mut bridge,
            "debug.host_call",
            json!({"op": "open_url", "data": {"url": "https://msime.app"}}),
        );
        let (call, _) = poll_until(&mut bridge, 0, |event| event["type"] == "host.call");
        assert_eq!(call["data"]["op"], "open_url");
        assert_eq!(call["data"]["data"], json!({"url": "https://msime.app"}));
        let reply = bridge.call(
            "host.reply",
            json!({"call": call["data"]["call"], "result": {"opened": true}}),
        );
        assert_eq!(reply["ok"], true);
        poll_until(&mut bridge, 0, |event| {
            event["type"] == "job.done" && event["job"] == job
        });
        assert_eq!(
            bridge.call("job.result", json!({"job": job}))["value"],
            json!({"ok": true, "value": {"opened": true}})
        );
        assert_eq!(
            bridge.call("debug.host_call", json!({"op": "nobody_serves"})),
            json!({"ok": false, "error": "host_unavailable", "op": "nobody_serves"})
        );
    }

    #[test]
    fn a_waiting_poll_returns_when_a_host_call_is_enqueued() {
        let mut bridge = Bridge::start();
        assert_eq!(
            bridge.call("host.serve", json!({"ops": ["open_url"]}))["ok"],
            true
        );
        let poll = bridge.send("events.poll", json!({"after": 0, "wait_ms": 25_000}));
        std::thread::sleep(Duration::from_millis(200));
        let enqueued = Instant::now();
        let job = start(
            &mut bridge,
            "debug.host_call",
            json!({"op": "open_url", "timeout_ms": 2000}),
        );
        let polled = bridge.wait(&json!(poll), Duration::from_secs(5));
        assert!(
            enqueued.elapsed() < Duration::from_secs(1),
            "{:?}",
            enqueued.elapsed()
        );
        assert!(
            polled["value"]["events"]
                .as_array()
                .unwrap()
                .iter()
                .any(|event| event["type"] == "host.call"),
            "{polled}"
        );
        poll_until(&mut bridge, 0, |event| {
            event["type"] == "job.done" && event["job"] == job
        });
        assert_eq!(
            bridge.call("job.result", json!({"job": job}))["value"]["error"],
            "host_timeout"
        );
    }

    #[test]
    fn cancellation_and_dropped_events_reach_the_driver() {
        let mut bridge = Bridge::start();
        let started = bridge.call(
            "job.start",
            json!({"method": "debug.cancel_probe", "params": {"mode": "action"}}),
        );
        let job = started["value"]["job"].as_u64().unwrap();
        assert_eq!(started["value"]["cancellable"], true);
        // Cancel it running, not still queued: the probe reports progress once a worker has it.
        poll_until(&mut bridge, 0, |event| {
            event["type"] == "job.progress"
                && event["job"] == job
                && event["data"]["running"] == true
        });
        assert_eq!(
            bridge.call("job.cancel", json!({"job": job}))["value"],
            json!({"cancelled": true, "detached": false})
        );
        poll_until(&mut bridge, 0, |event| {
            event["type"] == "job.done" && event["job"] == job
        });

        let head = bridge.call("events.poll", json!({"after": 0, "max": 256}))["value"]["next"]
            .as_u64()
            .unwrap();
        let flood = start(
            &mut bridge,
            "debug.progress",
            json!({"steps": 1100, "delta": true}),
        );
        let deadline = Instant::now() + Duration::from_secs(30);
        while bridge.call("job.result", json!({"job": flood}))["error"] == "dispatch_job_pending" {
            assert!(Instant::now() < deadline);
            std::thread::sleep(Duration::from_millis(10));
        }
        let polled = bridge.call("events.poll", json!({"after": head}));
        assert_eq!(
            polled["value"]["dropped"], true,
            "{}",
            polled["value"]["next"]
        );
    }
}
