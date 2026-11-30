use super::builtin::{self, decode, Kind};
use super::events::{events, Ring};
use super::table::{self, Cancel, Job, TABLE};
use super::*;
use serde_json::{json, Value};
use std::sync::{Mutex, MutexGuard};
use std::time::{Duration, Instant};

/// The event ring, the job pool and the host calls are process-wide; tests that use them run one at a time.
pub(crate) fn serial() -> MutexGuard<'static, ()> {
    static LOCK: Mutex<()> = Mutex::new(());
    LOCK.lock().unwrap_or_else(PoisonError::into_inner)
}

fn call_json(method: &str, params: Value) -> Value {
    serde_json::from_str(&call(method, params.to_string().as_bytes())).expect("envelope is JSON")
}

fn error(envelope: &Value) -> &str {
    envelope["error"].as_str().unwrap_or_default()
}

fn start_job(method: &str, params: Value) -> u64 {
    let started = call_json("job.start", json!({"method": method, "params": params}));
    assert_eq!(started["ok"], true, "{started}");
    started["value"]["job"].as_u64().expect("job id")
}

/// `job.result` once the job has ended.
fn wait_result(job: u64) -> Value {
    let deadline = Instant::now() + Duration::from_secs(20);
    loop {
        let result = call_json("job.result", json!({ "job": job }));
        if error(&result) != "dispatch_job_pending" {
            return result;
        }
        assert!(Instant::now() < deadline, "job {job} did not end");
        std::thread::sleep(Duration::from_millis(5));
    }
}

fn poll(after: u64, wait_ms: u64) -> Value {
    let polled = call_json(
        "events.poll",
        json!({"after": after, "max": 256, "wait_ms": wait_ms}),
    );
    assert_eq!(polled["ok"], true, "{polled}");
    polled["value"].clone()
}

/// Every event after `after` up to and including the `job.done` of `job`.
fn events_until_done(after: u64, job: u64) -> Vec<Value> {
    let deadline = Instant::now() + Duration::from_secs(20);
    let mut cursor = after;
    let mut seen = Vec::new();
    loop {
        let polled = poll(cursor, 1000);
        cursor = polled["next"].as_u64().expect("next");
        for event in polled["events"].as_array().expect("events") {
            seen.push(event.clone());
            if event["type"] == "job.done" && event["job"] == job {
                return seen;
            }
        }
        assert!(Instant::now() < deadline, "no job.done for {job}");
    }
}

/// Wait until `debug.cancel_probe` job `job` reports that a worker runs it, so a cancel reaches it running rather than queued.
#[cfg(feature = "dispatch-test")]
fn wait_running(job: u64) {
    let deadline = Instant::now() + Duration::from_secs(20);
    let mut cursor = 0;
    loop {
        let polled = poll(cursor, 200);
        cursor = polled["next"].as_u64().expect("next");
        let running = polled["events"]
            .as_array()
            .expect("events")
            .iter()
            .any(|event| {
                event["type"] == "job.progress"
                    && event["job"] == job
                    && event["data"]["running"] == true
            });
        if running {
            return;
        }
        assert!(Instant::now() < deadline, "job {job} never ran");
    }
}

fn method_value(name: &str) -> Value {
    let described = call_json("dispatch.describe", Value::Null);
    described["value"]["methods"]
        .as_array()
        .expect("methods")
        .iter()
        .find(|method| method["name"] == name)
        .cloned()
        .unwrap_or(Value::Null)
}

#[test]
fn envelopes_keep_ok_and_error_whatever_the_extra_says() {
    let ok: Value = serde_json::from_str(&envelope_ok(json!([1, 2]))).unwrap();
    assert_eq!(ok, json!({"ok": true, "value": [1, 2]}));
    let failed: Value = serde_json::from_str(&envelope_err(
        "dispatch_busy",
        json!({"ok": true, "error": "other", "job": 4}),
    ))
    .unwrap();
    assert_eq!(
        failed,
        json!({"ok": false, "error": "dispatch_busy", "job": 4})
    );
    let bare: Value = serde_json::from_str(&envelope_err("x", Value::Null)).unwrap();
    assert_eq!(bare, json!({"ok": false, "error": "x"}));
}

#[test]
fn method_names_follow_the_wire_pattern() {
    for name in [
        "save_preferences",
        "a",
        "events.poll",
        "settings.host_paths",
        "x9_.y_2",
    ] {
        assert!(valid_method_name(name), "{name}");
    }
    let long = "a".repeat(MAX_METHOD_NAME_BYTES + 1);
    for name in [
        "",
        "Save",
        "9a",
        "_a",
        "a.",
        ".a",
        "a.b.c",
        "a-b",
        "a.9",
        "a b",
        long.as_str(),
    ] {
        assert!(!valid_method_name(name), "{name}");
    }
    assert!(valid_method_name(&"a".repeat(MAX_METHOD_NAME_BYTES)));
}

#[test]
fn unknown_excluded_and_malformed_names_say_which() {
    let unknown = call_json("no_such_export", Value::Null);
    assert_eq!(
        unknown,
        json!({"ok": false, "error": "dispatch_unknown_method", "method": "no_such_export"})
    );
    for excluded in [
        "create",
        "string_free",
        "call",
        "abi_version",
        "key",
        "voice_provider_stream",
        "doubao_decode_frame",
    ] {
        let answer = call_json(excluded, Value::Null);
        assert_eq!(error(&answer), "dispatch_excluded", "{excluded}");
        assert_eq!(answer["method"], excluded);
    }
    assert_eq!(
        error(&call_json("Bad.Name", Value::Null)),
        "dispatch_unknown_method"
    );
}

#[test]
fn describe_reports_the_rows_as_written() {
    let described = call_json("dispatch.describe", Value::Null);
    let value = &described["value"];
    assert_eq!(value["abi"], 3);
    assert_eq!(value["dispatch"], 1);
    assert!(value["platform"].is_string());
    let methods = value["methods"].as_array().expect("methods");
    let names: Vec<&str> = methods
        .iter()
        .map(|method| method["name"].as_str().unwrap())
        .collect();
    let mut sorted = names.clone();
    sorted.sort_unstable();
    assert_eq!(names, sorted, "sorted by name");
    for excluded in ["create", "key", "call", "string_free"] {
        assert!(!names.contains(&excluded), "{excluded}");
    }
    for adapted in [
        "dispatch.describe",
        "events.poll",
        "events.watch",
        "events.unwatch",
        "job.start",
        "job.result",
        "job.cancel",
        "host.serve",
        "host.unserve",
        "host.reply",
    ] {
        assert!(names.contains(&adapted), "{adapted}");
    }
    assert_eq!(
        method_value("save_preferences"),
        json!({
            "name": "save_preferences", "shape": "multi",
            "args": [{"name": "directory", "enc": "text"}, {"name": "expected_revision", "enc": "u64"}, {"name": "snapshot", "enc": "json"}],
            "ret": "envelope", "job": "never", "cancel": null, "store": false, "writes_preferences": true,
        })
    );
    // The document of 导入设置 is the file's text, not JSON (h:377-378).
    assert_eq!(
        method_value("import_settings")["args"][2],
        json!({"name": "document", "enc": "text"})
    );
    let account = method_value("account");
    assert_eq!(account["job"], "allowed");
    assert_eq!(account["cancel"], "account");
    assert_eq!(account["store"], true);
    assert_eq!(
        method_value("account_chat_stream")["cancel"],
        "account_chat_cancel"
    );
    assert_eq!(method_value("default_preferences")["shape"], "void");
    assert_eq!(method_value("default_preferences")["args"], Value::Null);
    assert_eq!(method_value("simplified_to_traditional")["ret"], "text");
    assert_eq!(method_value("typing_statistics_enabled")["ret"], "i32");
    assert_eq!(method_value("resource_pack_cancel")["ret"], "void");
}

#[test]
fn integers_past_two_to_the_fifty_three_are_refused() {
    let refused = call_json(
        "restore_default_preferences",
        json!({"directory": "relative", "expected_revision": 9_007_199_254_740_992_u64}),
    );
    assert_eq!(error(&refused), "dispatch_invalid_params", "{refused}");
    assert_eq!(refused["method"], "restore_default_preferences");
    assert!(refused["detail"]
        .as_str()
        .unwrap()
        .contains("expected_revision"));
    let args = [("directory", Kind::Text), ("expected_revision", Kind::U64)];
    let largest = json!({"directory": "/x", "expected_revision": MAX_U53}).to_string();
    let decoded = decode(Shape::Multi, &args, largest.as_bytes()).expect("2^53-1 fits");
    assert_eq!(decoded.u64(1), MAX_U53);
    let too_large = json!({"expected_revision": MAX_U53 + 1});
    assert!(serde_json::from_value::<U53>(too_large["expected_revision"].clone()).is_err());
    assert_eq!(
        serde_json::from_value::<U53>(json!(MAX_U53)).unwrap(),
        U53(MAX_U53)
    );
}

#[test]
fn params_are_decoded_by_shape_and_encoding() {
    let multi = [
        ("text", Kind::Text),
        ("variant", Kind::U32),
        ("root", Kind::OptText),
    ];
    let decoded = decode(Shape::Multi, &multi, br#"{"text":"ab","variant":2}"#).unwrap();
    assert_eq!(decoded.size(0), 2);
    assert_eq!(decoded.u32(1), 2);
    assert!(decoded.ptr(2).is_null());
    assert_eq!(decoded.size(2), 0);
    let with_root = decode(
        Shape::Multi,
        &multi,
        br#"{"text":"","variant":0,"root":"/r"}"#,
    )
    .unwrap();
    assert_eq!(with_root.size(0), 0);
    assert!(
        !with_root.ptr(0).is_null(),
        "an empty text is a buffer, not null"
    );
    assert_eq!(with_root.size(2), 2);
    for (params, detail) in [
        (r#"{"text":"a","variant":1,"extra":1}"#, "unknown key extra"),
        (r#"{"variant":1}"#, "missing key text"),
        (r#"{"text":1,"variant":1}"#, "text must be a string"),
        (
            r#"{"text":"a","variant":4294967296}"#,
            "variant must be an integer",
        ),
        (r#"{"text":"a","variant":-1}"#, "variant must be an integer"),
        (
            r#"{"text":"a","variant":1.5}"#,
            "variant must be an integer",
        ),
        (r#"["a",1]"#, "params must be an object"),
    ] {
        let error = decode(Shape::Multi, &multi, params.as_bytes())
            .err()
            .unwrap_or_default();
        assert!(error.starts_with(detail), "{params}: {error}");
    }
    let signed = [
        ("value", Kind::I8),
        ("flag", Kind::Bool),
        ("count", Kind::U8),
        ("size", Kind::Usize),
    ];
    let decoded = decode(
        Shape::Multi,
        &signed,
        br#"{"value":-3,"flag":true,"count":255,"size":7}"#,
    )
    .unwrap();
    assert_eq!(
        (
            decoded.i8(0),
            decoded.bool(1),
            decoded.u8(2),
            decoded.usize(3)
        ),
        (-3, true, 255, 7)
    );
    assert!(decode(
        Shape::Multi,
        &signed,
        br#"{"value":128,"flag":true,"count":1,"size":1}"#
    )
    .is_err());
    assert!(decode(
        Shape::Multi,
        &signed,
        br#"{"value":1,"flag":true,"count":256,"size":1}"#
    )
    .is_err());
    // A buf of JSON is forwarded byte for byte; a buf of text must be a JSON string.
    let raw = br#"{ "spaced" : true }"#;
    let forwarded = decode(Shape::Buf, &[("request", Kind::Json)], raw).unwrap();
    assert_eq!(forwarded.size(0), raw.len());
    assert!(decode(Shape::Buf, &[("directory", Kind::Text)], b"{}").is_err());
    assert_eq!(
        decode(Shape::Buf, &[("directory", Kind::Text)], br#""/d""#)
            .unwrap()
            .size(0),
        2
    );
    assert!(decode(Shape::Void, &[], b"null").is_ok());
    assert!(decode(Shape::Void, &[], b"{}").is_ok());
    assert!(decode(Shape::Void, &[], b"[]").is_err());
}

#[test]
fn empty_cancel_ids_are_refused_before_they_cancel_everything() {
    for method in ["resource_pack_cancel", "local_translation_cancel"] {
        for params in [json!(""), Value::Null, json!({"pack": "x"})] {
            let refused = call_json(method, params.clone());
            assert_eq!(
                error(&refused),
                "dispatch_invalid_params",
                "{method} {params}"
            );
        }
    }
    assert_eq!(
        error(&serde_json::from_str(&call("resource_pack_cancel", b"")).unwrap()),
        "dispatch_invalid_params"
    );
}

#[test]
fn minus_one_counts_and_null_strings_are_invalid() {
    assert_eq!(
        call_json("typing_statistics_enabled", json!("relative/path")),
        json!({"ok": false, "error": "invalid"})
    );
    assert_eq!(
        call_json("vocabulary_due_count", json!({"directory": "relative"})),
        json!({"ok": false, "error": "invalid"})
    );
    assert_eq!(
        call_json(
            "convert_to_traditional",
            json!({"text": "汉字", "variant": 99})
        ),
        json!({"ok": false, "error": "invalid"})
    );
    let converted = call_json("simplified_to_traditional", json!("汉字"));
    assert_eq!(converted, json!({"ok": true, "value": "漢字"}));
}

#[test]
fn exports_that_return_envelopes_pass_them_through() {
    // `response()` reports its own errors; the dispatcher does not rewrite them.
    let failed = call_json("load_preferences", json!("relative"));
    assert_eq!(failed["ok"], false);
    assert_eq!(error(&failed), "preferences directory must be absolute");
    let defaults = call_json("default_preferences", Value::Null);
    assert_eq!(defaults["ok"], true);
    assert!(defaults["value"].is_object());
}

#[test]
fn job_only_calls_are_refused_synchronously() {
    for (method, params) in [
        ("cloud_sync", json!({})),
        ("local_translation", json!({})),
        ("account", json!({"action": {"operation": "google_login"}})),
        (
            "account",
            json!({"directory": "/d", "action": {"operation": "chat"}}),
        ),
    ] {
        assert_eq!(
            call_json(method, params.clone()),
            json!({"ok": false, "error": "dispatch_requires_job", "method": method}),
            "{params}"
        );
    }
}

#[test]
fn account_operations_decide_jobs_and_preference_writes() {
    for (operation, requires_job, writes) in [
        ("google_login", true, false),
        ("chat", true, false),
        ("preferences_apply", false, true),
        ("status", false, false),
        ("google_cancel", false, false),
    ] {
        let params = json!({"directory": "/d", "action": {"operation": operation}});
        assert_eq!(
            table::account_requires_job(&params),
            requires_job,
            "{operation}"
        );
        assert_eq!(
            table::account_writes_preferences(&params),
            writes,
            "{operation}"
        );
        assert_eq!(
            writes_preferences("account", params.to_string().as_bytes()),
            writes,
            "{operation}"
        );
    }
    assert!(
        !table::account_requires_job(&json!({"operation": "chat"})),
        "the operation is nested in action"
    );
    assert!(writes_preferences("save_preferences", b"null"));
    assert!(writes_preferences("import_settings", b"null"));
    assert!(!writes_preferences("load_preferences", b"null"));
    assert!(!writes_preferences("no_such_export", b"null"));
}

#[test]
fn cancel_calls_are_built_from_the_start_params() {
    type Plan = fn(&Value) -> Option<CancelAction>;
    type Case = (&'static str, Plan, Value, Option<(&'static str, Value)>);
    let cases: [Case; 14] = [
        (
            "chat",
            table::cancel_chat,
            json!({"request_id": "r1", "messages": []}),
            Some(("account_chat_cancel", json!({"request_id": "r1"}))),
        ),
        (
            "chat without id",
            table::cancel_chat,
            json!({"messages": []}),
            None,
        ),
        (
            "chat with empty id",
            table::cancel_chat,
            json!({"request_id": ""}),
            None,
        ),
        (
            "ai skin",
            table::cancel_ai_skin,
            json!({"request_id": "s", "prompt": "p"}),
            Some(("ai_skin_cancel", json!({"request_id": "s"}))),
        ),
        (
            "voice model",
            table::cancel_voice_model,
            json!({"root": "/m", "id": "sense"}),
            Some(("voice_local_model_cancel", json!({"id": "sense"}))),
        ),
        (
            "voice model without id",
            table::cancel_voice_model,
            json!({"root": "/m"}),
            None,
        ),
        (
            "resource pack",
            table::cancel_resource_pack,
            json!({"state_root": "/s", "pack": "wubi"}),
            Some(("resource_pack_cancel", json!("wubi"))),
        ),
        (
            "resource pack with empty pack",
            table::cancel_resource_pack,
            json!({"pack": ""}),
            None,
        ),
        (
            "local translation",
            table::cancel_local_translation,
            json!({"request_id": "job-3", "text": "t"}),
            Some(("local_translation_cancel", json!("job-3"))),
        ),
        (
            "local translation without id",
            table::cancel_local_translation,
            json!({"text": "t"}),
            None,
        ),
        (
            "google login by directory",
            table::cancel_account_google_login,
            json!({"directory": "/a", "legacy_directory": "/l", "client_agent": "msime-settings/1", "action": {"operation": "google_login", "app": "x"}}),
            Some((
                "account",
                json!({"directory": "/a", "legacy_directory": "/l", "client_agent": "msime-settings/1", "action": {"operation": "google_cancel"}}),
            )),
        ),
        (
            "google login by store",
            table::cancel_account_google_login,
            json!({"session_store": 7, "action": {"operation": "google_login"}}),
            Some((
                "account",
                json!({"session_store": 7, "action": {"operation": "google_cancel"}}),
            )),
        ),
        (
            "other account operation",
            table::cancel_account_google_login,
            json!({"directory": "/a", "action": {"operation": "chat"}}),
            None,
        ),
        (
            "account without action",
            table::cancel_account_google_login,
            json!({"directory": "/a"}),
            None,
        ),
    ];
    // Chat and AI skin remember an id they have not seen yet; the installs repeat the cancel from their first progress; local translation and the Google login confirm nothing.
    let ack = |method: &str| match method {
        "account_chat_cancel" | "ai_skin_cancel" => CancelAck::Remembered,
        "voice_local_model_cancel" | "resource_pack_cancel" => CancelAck::Repeated,
        _ => CancelAck::Unconfirmed,
    };
    for (case, plan, params, expected) in cases {
        let action = plan(&params);
        let expected = expected.map(|(method, params)| CancelAction {
            method,
            params,
            ack: ack(method),
        });
        assert_eq!(action, expected, "{case}");
    }
}

/// A method that counts its calls, for the cancel a job repeats.
fn counting_method(name: &'static str, count: &'static std::sync::atomic::AtomicUsize) {
    register(Method::new(
        name,
        Origin::HostApiExt,
        Flags::NONE,
        move |_: &Request<'_>| {
            count.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
            envelope_ok(Value::Null)
        },
    ));
}

#[test]
fn a_progress_callback_repeats_a_cancel_once_the_job_is_flagged() {
    use std::sync::atomic::{AtomicUsize, Ordering};
    static CALLS: AtomicUsize = AtomicUsize::new(0);
    ensure_initialized();
    counting_method("test.repeated_cancel", &CALLS);
    let job = JobCtx::new(
        7,
        Some(CancelAction {
            method: "test.repeated_cancel",
            params: Value::Null,
            ack: CancelAck::Repeated,
        }),
    );
    job.repeat_cancel();
    assert_eq!(CALLS.load(Ordering::SeqCst), 0, "not cancelled yet");
    job.mark_cancelled();
    job.repeat_cancel();
    job.repeat_cancel();
    assert_eq!(CALLS.load(Ordering::SeqCst), 1, "repeated once");
    JobCtx::new(8, None).repeat_cancel();
}

#[test]
fn a_job_cancelled_before_its_export_runs_never_calls_it() {
    let row = TABLE
        .iter()
        .find(|row| row.name == "resource_pack_install")
        .expect("resource_pack_install row");
    let job = JobCtx::new(9, None);
    job.mark_cancelled();
    // The params are a valid install that would reach the network if the export ran.
    let params = json!({"state_root": "/nonexistent-msime-test-root", "pack": "wubi"});
    let answer: Value = serde_json::from_str(&builtin::invoke(
        row,
        params.to_string().as_bytes(),
        Some(&job),
    ))
    .unwrap();
    assert_eq!(
        answer,
        json!({"ok": false, "error": "dispatch_cancelled", "job": 9})
    );
    // A job not cancelled does reach the export, which refuses a request that is not an install.
    let running = JobCtx::new(10, None);
    let answer: Value = serde_json::from_str(&builtin::invoke(row, b"[]", Some(&running))).unwrap();
    assert_eq!(error(&answer), "invalid resource pack request");
}

#[test]
fn rows_carry_the_contract_flags() {
    let row = |name: &str| {
        TABLE
            .iter()
            .find(|row| row.name == name)
            .unwrap_or_else(|| panic!("{name}"))
    };
    for name in [
        "account_chat_stream",
        "ai_skin_generate",
        "voice_local_model_install",
        "resource_pack_install",
        "cloud_sync",
        "dictionary_sync",
        "local_translation",
        "local_translation_batch",
        "local_translation_query",
    ] {
        assert_eq!(row(name).job, Job::Required, "{name}");
    }
    for name in [
        "community",
        "cloud_dictionary",
        "dictionary_collections",
        "notices",
        "update_check",
        "test_api_credential",
        "test_voice_credential",
        "ai_models",
        "ai_test",
        "mcp_install",
        "resource_pack_check_grammar_updates",
        "community_skin_install",
        "skin_import",
        "settings_dictionary",
    ] {
        assert_eq!(row(name).job, Job::Allowed, "{name}");
    }
    assert_eq!(row("account").job, Job::Account);
    let stores: Vec<&str> = TABLE
        .iter()
        .filter(|row| row.store)
        .map(|row| row.name)
        .collect();
    assert_eq!(
        stores,
        [
            "account",
            "account_access_token",
            "account_cloud_clipboard",
            "ai_skin_generate",
            "ai_skin_job",
            "cloud_dictionary",
            "cloud_sync",
            "community"
        ]
    );
    let writes: Vec<&str> = TABLE
        .iter()
        .filter(|row| row.writes_preferences)
        .map(|row| row.name)
        .collect();
    assert_eq!(
        writes,
        [
            "account",
            "import_settings",
            "recover_preferences",
            "repair_preferences",
            "restore_default_preferences",
            "save_preferences"
        ]
    );
    let request_ids: Vec<&str> = TABLE
        .iter()
        .filter(|row| row.request_id)
        .map(|row| row.name)
        .collect();
    assert_eq!(
        request_ids,
        [
            "account_chat_stream",
            "ai_skin_generate",
            "local_translation",
            "local_translation_batch",
            "local_translation_query"
        ]
    );
    for (name, cancel) in [
        ("account_chat_stream", Cancel::Chat),
        ("ai_skin_generate", Cancel::AiSkin),
        ("voice_local_model_install", Cancel::VoiceModel),
        ("resource_pack_install", Cancel::ResourcePack),
        ("local_translation", Cancel::LocalTranslation),
        ("local_translation_batch", Cancel::LocalTranslation),
        ("local_translation_query", Cancel::LocalTranslation),
        ("account", Cancel::AccountGoogleLogin),
    ] {
        assert_eq!(row(name).cancel, cancel, "{name}");
    }
    assert_eq!(
        TABLE
            .iter()
            .filter(|row| row.cancel != Cancel::None)
            .count(),
        8
    );
}

#[test]
fn a_panicking_handler_answers_internal_runtime_failure() {
    register(Method::new(
        "test.panics",
        Origin::HostApiExt,
        Flags::NONE,
        |_: &Request<'_>| -> String { panic!("handler bug") },
    ));
    assert_eq!(
        call_json("test.panics", Value::Null),
        json!({"ok": false, "error": "internal runtime failure"})
    );
}

#[test]
fn the_highest_origin_wins_whatever_the_order() {
    let answer = |text: &'static str| move |_: &Request<'_>| envelope_ok(json!(text));
    register(Method::new(
        "test.order_a",
        Origin::SettingsHost,
        Flags::NONE,
        answer("settings host"),
    ));
    register(Method::new(
        "test.order_a",
        Origin::HostApiExt,
        Flags::NONE,
        answer("ext"),
    ));
    register(Method::new(
        "test.order_a",
        Origin::Builtin,
        Flags::NONE,
        answer("builtin"),
    ));
    assert_eq!(
        call_json("test.order_a", Value::Null)["value"],
        "settings host"
    );
    register(Method::new(
        "test.order_b",
        Origin::Builtin,
        Flags::NONE,
        answer("builtin"),
    ));
    register(Method::new(
        "test.order_b",
        Origin::HostApiExt,
        Flags::NONE,
        answer("ext"),
    ));
    assert_eq!(call_json("test.order_b", Value::Null)["value"], "ext");
    register(Method::new(
        "test.order_b",
        Origin::SettingsHost,
        Flags::NONE,
        answer("settings host"),
    ));
    assert_eq!(
        call_json("test.order_b", Value::Null)["value"],
        "settings host"
    );
}

#[test]
fn registering_a_name_twice_at_one_origin_stops_a_test_build() {
    let method = || {
        Method::new(
            "test.twice",
            Origin::HostApiExt,
            Flags::NONE,
            |_: &Request<'_>| envelope_ok(Value::Null),
        )
    };
    register(method());
    assert!(std::panic::catch_unwind(|| register(method())).is_err());
    assert!(std::panic::catch_unwind(|| register(Method::new(
        "Bad",
        Origin::HostApiExt,
        Flags::NONE,
        |_: &Request<'_>| envelope_ok(Value::Null)
    )))
    .is_err());
    // The registry is still usable afterwards.
    assert_eq!(call_json("test.twice", Value::Null)["ok"], true);
}

#[test]
fn post_hooks_see_and_replace_the_envelope() {
    register(Method::new(
        "test.hooked",
        Origin::HostApiExt,
        Flags::NONE,
        |request: &Request<'_>| {
            envelope_ok(serde_json::from_slice(request.params).unwrap_or_default())
        },
    ));
    add_post_hook("test.hooked", |request, envelope| {
        let mut value: Value = serde_json::from_str(&envelope).unwrap();
        value["hooked"] = json!(request.method);
        value.to_string()
    });
    assert_eq!(
        call_json("test.hooked", json!(5)),
        json!({"ok": true, "value": 5, "hooked": "test.hooked"})
    );
}

#[test]
fn request_parse_reports_invalid_params() {
    #[derive(serde::Deserialize, Debug)]
    #[serde(deny_unknown_fields)]
    #[allow(dead_code)]
    struct Params {
        directory: String,
    }
    let request = Request {
        method: "test.parse",
        params: br#"{"directory":1}"#,
        job: None,
    };
    let refused: Value = serde_json::from_str(&request.parse::<Params>().unwrap_err()).unwrap();
    assert_eq!(error(&refused), "dispatch_invalid_params");
    assert_eq!(refused["method"], "test.parse");
}

#[test]
fn the_c_entry_point_validates_its_buffers() {
    let call_c = |method: Option<&[u8]>, params: Option<&[u8]>, params_length: usize| -> Value {
        let (method_pointer, method_length) =
            method.map_or((std::ptr::null(), 0), |m| (m.as_ptr(), m.len()));
        let params_pointer = params.map_or(std::ptr::null(), <[u8]>::as_ptr);
        // SAFETY: the buffers outlive the call and the lengths match them (or the pointer is null).
        let raw = unsafe {
            msime_client_call(method_pointer, method_length, params_pointer, params_length)
        };
        // SAFETY: a non-null result of this library, released once below.
        let text = unsafe { std::ffi::CStr::from_ptr(raw) }
            .to_str()
            .unwrap()
            .to_owned();
        // SAFETY: the pointer came from this library.
        unsafe { crate::ffi::lifecycle::msime_client_string_free(raw) };
        serde_json::from_str(&text).unwrap()
    };
    let params = "\"汉\"".as_bytes();
    assert_eq!(
        call_c(
            Some(b"simplified_to_traditional".as_slice()),
            Some(params),
            params.len()
        ),
        json!({"ok": true, "value": "漢"})
    );
    assert_eq!(error(&call_c(None, None, 0)), "dispatch_unknown_method");
    assert_eq!(
        error(&call_c(Some([0xff_u8, 0xfe].as_slice()), None, 0)),
        "dispatch_unknown_method"
    );
    assert_eq!(
        error(&call_c(Some(b"default_preferences".as_slice()), None, 3)),
        "dispatch_invalid_params"
    );
    assert_eq!(
        call_c(Some(b"default_preferences".as_slice()), None, 0)["ok"],
        true,
        "a null, empty params is null"
    );
}

#[test]
fn job_start_refuses_what_cannot_run_as_a_job() {
    let _serial = serial();
    let never = call_json(
        "job.start",
        json!({"method": "simplified_to_traditional", "params": "汉"}),
    );
    assert_eq!(error(&never), "dispatch_invalid_params");
    let unknown = call_json("job.start", json!({"method": "no_such_export"}));
    assert_eq!(error(&unknown), "dispatch_unknown_method");
    let excluded = call_json("job.start", json!({"method": "create"}));
    assert_eq!(error(&excluded), "dispatch_excluded");
    let bad_id = call_json(
        "job.start",
        json!({"method": "cloud_sync", "params": {}, "request_id": "has space"}),
    );
    assert_eq!(error(&bad_id), "dispatch_invalid_params");
    assert_eq!(
        error(&call_json("job.result", json!({"job": MAX_U53 - 1}))),
        "dispatch_unknown_job"
    );
    assert_eq!(
        error(&call_json("job.cancel", json!({"job": MAX_U53 - 1}))),
        "dispatch_unknown_job"
    );
    assert_eq!(
        error(&call_json("job.result", json!({"job": MAX_U53 + 1}))),
        "dispatch_invalid_params"
    );
}

#[test]
fn job_start_fills_a_missing_request_id() {
    let _serial = serial();
    register(
        Method::new(
            "test.request_id",
            Origin::HostApiExt,
            Flags::JOB_REQUIRED,
            |request: &Request<'_>| {
                envelope_ok(serde_json::from_slice(request.params).unwrap_or_default())
            },
        )
        .with_request_id(),
    );
    let job = start_job("test.request_id", json!({"text": "a"}));
    assert_eq!(
        wait_result(job)["value"]["value"],
        json!({"text": "a", "request_id": format!("job-{job}")})
    );
    let given = call_json(
        "job.start",
        json!({"method": "test.request_id", "params": {}, "request_id": "mine_1"}),
    );
    let job = given["value"]["job"].as_u64().unwrap();
    assert_eq!(
        wait_result(job)["value"]["value"],
        json!({"request_id": "mine_1"})
    );
    let kept = start_job("test.request_id", json!({"request_id": "theirs"}));
    assert_eq!(
        wait_result(kept)["value"]["value"],
        json!({"request_id": "theirs"})
    );
}

#[test]
fn a_finished_job_keeps_its_envelope_until_taken_once() {
    let _serial = serial();
    register(Method::new(
        "test.job_fails",
        Origin::HostApiExt,
        Flags::JOB_ALLOWED,
        |_: &Request<'_>| envelope_err("account_network", json!({"retry_after_seconds": 3})),
    ));
    let after = events().head();
    let job = start_job("test.job_fails", Value::Null);
    let done = events_until_done(after, job);
    assert_eq!(done.last().unwrap()["data"], json!({"ok": false}));
    assert_eq!(
        call_json("job.result", json!({"job": job})),
        json!({"ok": true, "value": {"ok": false, "error": "account_network", "retry_after_seconds": 3}})
    );
    assert_eq!(
        call_json("job.result", json!({"job": job})),
        json!({"ok": false, "error": "dispatch_unknown_job", "job": job})
    );
    // The same method runs synchronously too.
    assert_eq!(
        error(&call_json("test.job_fails", Value::Null)),
        "account_network"
    );
}

#[test]
fn host_calls_need_a_server_and_a_reply_in_time() {
    let _serial = serial();
    assert_eq!(
        host_call("test.nobody_serves", Value::Null, Duration::from_secs(5)),
        Err(HostCallError::Unavailable)
    );
    assert!(!host_serves("test.slow"));
    assert_eq!(
        call_json(
            "host.serve",
            json!({"ops": ["test.slow", "test.answered", "test.refused"]})
        ),
        json!({"ok": true, "value": null})
    );
    assert!(host_serves("test.slow"));
    let started = Instant::now();
    assert_eq!(
        host_call("test.slow", Value::Null, Duration::from_millis(60)),
        Err(HostCallError::Timeout)
    );
    assert!(started.elapsed() >= Duration::from_millis(60));
    assert_eq!(HostCallError::Timeout.code(), "host_timeout");
    assert_eq!(HostCallError::Unavailable.code(), "host_unavailable");

    for (op, reply, expected) in [
        (
            "test.answered",
            json!({"result": {"opened": true}}),
            Ok(json!({"opened": true})),
        ),
        (
            "test.refused",
            json!({"error": "no_browser"}),
            Err(HostCallError::Failed("no_browser".into())),
        ),
    ] {
        let after = events().head();
        let caller = std::thread::spawn(move || {
            host_call(
                op,
                json!({"url": "https://msime.app"}),
                Duration::from_secs(10),
            )
        });
        let call_id = loop {
            let polled = poll(after, 5000);
            if let Some(event) = polled["events"]
                .as_array()
                .unwrap()
                .iter()
                .find(|event| event["type"] == "host.call" && event["data"]["op"] == op)
            {
                assert_eq!(event["data"]["data"], json!({"url": "https://msime.app"}));
                break event["data"]["call"].as_u64().unwrap();
            }
        };
        let mut params = reply.clone();
        params["call"] = json!(call_id);
        assert_eq!(call_json("host.reply", params)["ok"], true);
        assert_eq!(caller.join().unwrap(), expected, "{op}");
    }
    // A late reply is dropped quietly.
    assert_eq!(
        call_json("host.reply", json!({"call": MAX_U53, "result": 1}))["ok"],
        true
    );
    assert_eq!(
        error(&call_json("host.serve", json!({"ops": [""]}))),
        "dispatch_invalid_params"
    );
}

#[test]
fn a_call_racing_the_withdrawal_of_its_op_never_waits_out_its_timeout() {
    let _serial = serial();
    // Each host_call starts while its op is being withdrawn: it either sees the op gone or is recorded before the withdrawal fails it, never in between, where it would wait for a reply nobody sends.
    for _ in 0..200 {
        call_json("host.serve", json!({"ops": ["test.racing"]}));
        let caller =
            std::thread::spawn(|| host_call("test.racing", Value::Null, Duration::from_secs(5)));
        call_json("host.unserve", json!({"ops": ["test.racing"]}));
        let started = Instant::now();
        assert_eq!(caller.join().unwrap(), Err(HostCallError::Unavailable));
        assert!(started.elapsed() < Duration::from_secs(2));
    }
}

#[test]
fn a_withdrawn_op_falls_back_at_once() {
    let _serial = serial();
    assert_eq!(
        call_json(
            "host.serve",
            json!({"ops": ["test.withdrawn", "test.kept"]})
        )["ok"],
        true
    );
    let after = events().head();
    let waiting =
        std::thread::spawn(|| host_call("test.withdrawn", Value::Null, Duration::from_secs(10)));
    loop {
        let polled = poll(after, 5000);
        if polled["events"]
            .as_array()
            .unwrap()
            .iter()
            .any(|event| event["type"] == "host.call" && event["data"]["op"] == "test.withdrawn")
        {
            break;
        }
    }
    let started = Instant::now();
    assert_eq!(
        call_json(
            "host.unserve",
            json!({"ops": ["test.withdrawn", "test.never_served"]})
        ),
        json!({"ok": true, "value": null})
    );
    assert_eq!(waiting.join().unwrap(), Err(HostCallError::Unavailable));
    assert!(started.elapsed() < Duration::from_secs(2));
    assert!(!host_serves("test.withdrawn"));
    assert!(host_serves("test.kept"));
    assert_eq!(
        host_call("test.withdrawn", Value::Null, Duration::from_secs(5)),
        Err(HostCallError::Unavailable)
    );
    assert_eq!(
        error(&call_json("host.unserve", json!({"ops": "test.kept"}))),
        "dispatch_invalid_params"
    );
    call_json("host.unserve", json!({"ops": ["test.kept"]}));

    // A caller answering host_unavailable has nobody to perform the op: the same as never having declared it.
    call_json("host.serve", json!({"ops": ["test.unanswerable"]}));
    let after = events().head();
    let caller =
        std::thread::spawn(|| host_call("test.unanswerable", Value::Null, Duration::from_secs(10)));
    let call_id = loop {
        let polled = poll(after, 5000);
        if let Some(event) = polled["events"].as_array().unwrap().iter().find(|event| {
            event["type"] == "host.call" && event["data"]["op"] == "test.unanswerable"
        }) {
            break event["data"]["call"].as_u64().unwrap();
        }
    };
    call_json(
        "host.reply",
        json!({"call": call_id, "error": "host_unavailable"}),
    );
    assert_eq!(caller.join().unwrap(), Err(HostCallError::Unavailable));
    call_json("host.unserve", json!({"ops": ["test.unanswerable"]}));
}

#[test]
fn an_enqueued_host_call_wakes_a_long_poll_within_100_ms() {
    let _serial = serial();
    assert_eq!(
        call_json("host.serve", json!({"ops": ["test.wake"]}))["ok"],
        true
    );
    let after = events().head();
    let poller = std::thread::spawn(move || {
        let mut cursor = after;
        loop {
            let polled = poll(cursor, 25_000);
            cursor = polled["next"].as_u64().unwrap();
            if let Some(event) = polled["events"]
                .as_array()
                .unwrap()
                .iter()
                .find(|event| event["type"] == "host.call")
            {
                return (Instant::now(), event["data"]["call"].as_u64().unwrap());
            }
        }
    });
    std::thread::sleep(Duration::from_millis(200));
    let enqueued = Instant::now();
    let caller =
        std::thread::spawn(|| host_call("test.wake", Value::Null, Duration::from_secs(10)));
    let (woke, call_id) = poller.join().unwrap();
    assert!(
        woke.duration_since(enqueued) < Duration::from_millis(100),
        "{:?}",
        woke.duration_since(enqueued)
    );
    call_json("host.reply", json!({"call": call_id, "result": null}));
    assert_eq!(caller.join().unwrap(), Ok(Value::Null));
}

#[test]
fn poll_params_are_bounded() {
    for params in [
        json!({"after": 0, "max": 0}),
        json!({"after": 0, "max": 257}),
        json!({"after": 0, "wait_ms": 25_001}),
        json!({"after": MAX_U53 + 1}),
        json!({"after": -1}),
        json!({"max": 3}),
        json!({"after": 0, "other": 1}),
    ] {
        assert_eq!(
            error(&call_json("events.poll", params.clone())),
            "dispatch_invalid_params",
            "{params}"
        );
    }
    let _serial = serial();
    let after = events().head();
    let started = Instant::now();
    let quiet = poll(after, 50);
    assert!(started.elapsed() >= Duration::from_millis(50));
    assert_eq!(
        quiet,
        json!({"events": [], "next": after, "dropped": false})
    );
}

#[test]
fn the_ring_reports_dropped_events_and_coalesces_progress() {
    let mut ring = Ring::new(4);
    for index in 0..6 {
        ring.push("x", None, json!(index));
    }
    // Events 1 and 2 were pushed out.
    let late = ring.collect(1, 10).unwrap();
    assert!(late.dropped);
    assert_eq!(late.events.first().unwrap().seq, 3);
    assert_eq!(late.next, 6);
    let current = ring.collect(2, 10).unwrap();
    assert!(
        !current.dropped,
        "after names the newest evicted event, so nothing after it was lost"
    );
    assert!(ring.collect(6, 10).is_none());
    let future = ring.collect(99, 10).unwrap();
    assert!(future.dropped && future.events.is_empty());
    assert_eq!(future.next, 6);
    let limited = ring.collect(2, 2).unwrap();
    assert_eq!(limited.events.len(), 2);
    assert_eq!(limited.next, 4);

    let mut ring = Ring::new(16);
    ring.push_progress(1, json!({"step": 1}));
    ring.push_progress(2, json!({"step": 1}));
    ring.push_progress(1, json!({"step": 2}));
    let polled = ring.collect(0, 10).unwrap();
    let steps: Vec<(Option<u64>, Value)> = polled
        .events
        .iter()
        .map(|event| (event.job, event.data.clone()))
        .collect();
    assert_eq!(
        steps,
        [(Some(2), json!({"step": 1})), (Some(1), json!({"step": 2}))]
    );
    // Progress already returned by a poll stays; only the next one is coalesced again.
    ring.push_progress(1, json!({"step": 3}));
    ring.push_progress(1, json!({"step": 4}));
    let polled = ring.collect(polled.next, 10).unwrap();
    assert_eq!(
        polled
            .events
            .iter()
            .map(|event| event.data.clone())
            .collect::<Vec<_>>(),
        [json!({"step": 4})]
    );
    // A finished job's last progress is never replaced, even before anyone polls it.
    ring.push_progress(1, json!({"step": 5}));
    ring.finish(1);
    ring.push_progress(1, json!({"step": 6}));
    assert_eq!(ring.collect(polled.next, 10).unwrap().events.len(), 2);
}

#[test]
fn the_oldest_finished_result_is_evicted_past_the_count_limit() {
    use super::jobs::RESULT_LIMIT;
    let _serial = serial();
    register(Method::new(
        "test.instant",
        Origin::HostApiExt,
        Flags::JOB_ALLOWED,
        |_: &Request<'_>| envelope_ok(Value::Null),
    ));
    let mut jobs = Vec::new();
    for _ in 0..=RESULT_LIMIT {
        let after = events().head();
        let job = start_job("test.instant", Value::Null);
        events_until_done(after, job);
        jobs.push(job);
    }
    assert_eq!(
        error(&call_json("job.result", json!({"job": jobs[0]}))),
        "dispatch_unknown_job"
    );
    assert_eq!(
        call_json("job.result", json!({"job": jobs[1]}))["value"],
        json!({"ok": true, "value": null})
    );
}

#[test]
fn watching_a_directory_reports_preference_and_clipboard_changes() {
    use msime_client_core::preferences::PreferencesStore;
    let _serial = serial();
    let directory = tempfile::tempdir().unwrap();
    let store = PreferencesStore::new(directory.path());
    let first = store.load().unwrap();
    store
        .save(first.revision, first.preferences.clone())
        .unwrap();
    let after = events().head();
    let watched = call_json(
        "events.watch",
        json!({"preferences_directory": directory.path(), "clipboard_directory": directory.path()}),
    );
    let watch = watched["value"]["watch"].as_u64().expect("watch id");
    let current = store.load().unwrap();
    let mut changed = current.preferences;
    changed.show_app_logo = !changed.show_app_logo;
    let saved = store.save(current.revision, changed).unwrap();
    assert!(saved.revision > current.revision);
    std::fs::write(directory.path().join("clipboard_history.json"), b"[]").unwrap();
    let deadline = Instant::now() + Duration::from_secs(10);
    let (mut preferences, mut clipboard) = (None, None);
    let mut cursor = after;
    while preferences.is_none() || clipboard.is_none() {
        assert!(Instant::now() < deadline, "no change reported");
        let polled = poll(cursor, 2000);
        cursor = polled["next"].as_u64().unwrap();
        for event in polled["events"].as_array().unwrap() {
            match event["type"].as_str() {
                Some("preferences.changed") => preferences = Some(event["data"].clone()),
                Some("clipboard_history.changed") => clipboard = Some(event["data"].clone()),
                _ => {}
            }
        }
    }
    let directory_text = directory.path().to_string_lossy();
    assert_eq!(
        preferences.unwrap(),
        json!({"directory": directory_text, "revision": saved.revision})
    );
    assert_eq!(clipboard.unwrap(), json!({"directory": directory_text}));
    assert_eq!(
        call_json("events.unwatch", json!({"watch": watch})),
        json!({"ok": true, "value": null})
    );
    assert_eq!(
        error(&call_json(
            "events.watch",
            json!({"preferences_directory": "relative"})
        )),
        "dispatch_invalid_params"
    );
}

#[cfg(feature = "dispatch-test")]
mod debug_methods {
    use super::*;

    #[test]
    fn progress_is_coalesced_while_nobody_polls() {
        let _serial = serial();
        let after = events().head();
        let job = start_job("debug.progress", json!({"steps": 50, "delay_ms": 0}));
        let result = wait_result(job);
        assert_eq!(
            result,
            json!({"ok": true, "value": {"ok": true, "value": {"steps": 50}}})
        );
        let seen: Vec<Value> = events_until_done(after, job)
            .into_iter()
            .filter(|event| event["job"] == job)
            .collect();
        assert_eq!(seen.len(), 2, "{seen:?}");
        assert_eq!(seen[0]["type"], "job.progress");
        assert_eq!(seen[0]["data"], json!({"step": 50, "steps": 50}));
        assert_eq!(seen[1]["type"], "job.done");
        assert_eq!(seen[1]["data"], json!({"ok": true}));
    }

    #[test]
    fn a_result_is_pending_until_done_and_unknown_once_taken() {
        let _serial = serial();
        let job = start_job("debug.progress", json!({"steps": 10, "delay_ms": 20}));
        assert_eq!(
            call_json("job.result", json!({"job": job})),
            json!({"ok": false, "error": "dispatch_job_pending", "job": job})
        );
        assert_eq!(wait_result(job)["value"]["value"], json!({"steps": 10}));
        assert_eq!(
            error(&call_json("job.result", json!({"job": job}))),
            "dispatch_unknown_job"
        );
        assert_eq!(
            error(&call_json("debug.progress", json!({"steps": 1}))),
            "dispatch_requires_job"
        );
        assert_eq!(
            call_json("debug.echo", json!({"a": [1]})),
            json!({"ok": true, "value": {"a": [1]}})
        );
    }

    #[test]
    fn cancelling_a_running_job_calls_its_cancel_or_detaches_it() {
        let _serial = serial();
        let described = method_value("debug.cancel_probe");
        assert_eq!(described["cancel"], "debug.echo");
        assert_eq!(method_value("debug.progress")["cancel"], "cooperative");

        let started = call_json(
            "job.start",
            json!({"method": "debug.cancel_probe", "params": {"mode": "action"}}),
        );
        assert_eq!(started["value"]["cancellable"], true);
        let job = started["value"]["job"].as_u64().unwrap();
        wait_running(job);
        assert_eq!(
            call_json("job.cancel", json!({"job": job}))["value"],
            json!({"cancelled": true, "detached": false})
        );
        assert_eq!(
            wait_result(job)["value"]["value"],
            json!({"cancelled": true})
        );

        let started = call_json(
            "job.start",
            json!({"method": "debug.cancel_probe", "params": {"mode": "detached"}}),
        );
        assert_eq!(started["value"]["cancellable"], false);
        let job = started["value"]["job"].as_u64().unwrap();
        wait_running(job);
        assert_eq!(
            call_json("job.cancel", json!({"job": job}))["value"],
            json!({"cancelled": false, "detached": true})
        );
        assert_eq!(
            wait_result(job)["value"]["value"],
            json!({"cancelled": true})
        );

        let started = call_json(
            "job.start",
            json!({"method": "debug.progress", "params": {"steps": 1000, "delay_ms": 5}}),
        );
        assert_eq!(started["value"]["cancellable"], true);
        let job = started["value"]["job"].as_u64().unwrap();
        std::thread::sleep(Duration::from_millis(50));
        assert_eq!(
            call_json("job.cancel", json!({"job": job}))["value"],
            json!({"cancelled": true, "detached": false})
        );
        let ran = wait_result(job)["value"]["value"]["steps"]
            .as_u64()
            .unwrap();
        assert!(ran < 1000, "{ran}");
        assert_eq!(
            call_json("job.cancel", json!({"job": job})),
            json!({"ok": false, "error": "dispatch_unknown_job", "job": job})
        );
    }

    #[test]
    fn a_cancel_that_confirms_nothing_counts_only_once_the_job_ends() {
        use super::super::jobs::UNCONFIRMED_CANCEL_WINDOW;
        let _serial = serial();
        // The probe stops on the flag, so the repeated cancel sees it end.
        let job = start_job("debug.cancel_probe", json!({"mode": "unconfirmed"}));
        wait_running(job);
        assert_eq!(
            call_json("job.cancel", json!({"job": job}))["value"],
            json!({"cancelled": true, "detached": false})
        );
        assert_eq!(
            wait_result(job)["value"]["value"],
            json!({"cancelled": true})
        );

        // This probe ignores the cancel: after the window the job still runs, so it is not reported cancelled.
        let job = start_job(
            "debug.cancel_probe",
            json!({"mode": "stubborn", "timeout_ms": 3_000}),
        );
        wait_running(job);
        let asked = Instant::now();
        assert_eq!(
            call_json("job.cancel", json!({"job": job}))["value"],
            json!({"cancelled": false, "detached": false})
        );
        assert!(asked.elapsed() >= UNCONFIRMED_CANCEL_WINDOW);
        assert_eq!(wait_result(job)["ok"], true);
    }

    #[test]
    fn a_full_queue_is_busy_and_a_queued_job_cancels_before_it_starts() {
        use super::super::jobs::{QUEUE_LIMIT, WORKERS};
        let _serial = serial();
        let mut started = Vec::new();
        let busy = loop {
            let answer = call_json(
                "job.start",
                json!({"method": "debug.cancel_probe", "params": {"timeout_ms": 30_000}}),
            );
            if answer["ok"] == false {
                break answer;
            }
            started.push(answer["value"]["job"].as_u64().unwrap());
            assert!(started.len() <= WORKERS + QUEUE_LIMIT, "never busy");
            if started.len() == WORKERS {
                // Let the workers take the first jobs, so the rest queue.
                std::thread::sleep(Duration::from_millis(100));
            }
        };
        assert_eq!(busy, json!({"ok": false, "error": "dispatch_busy"}));
        assert!(started.len() >= QUEUE_LIMIT, "{}", started.len());
        let queued = *started.last().unwrap();
        assert_eq!(
            call_json("job.cancel", json!({"job": queued}))["value"],
            json!({"cancelled": true, "detached": false})
        );
        assert_eq!(
            call_json("job.result", json!({"job": queued}))["value"],
            json!({"ok": false, "error": "dispatch_cancelled", "job": queued})
        );
        for job in started.iter().rev().skip(1) {
            assert_eq!(
                call_json("job.cancel", json!({"job": job}))["value"]["cancelled"],
                true
            );
        }
        for job in &started[..started.len() - 1] {
            assert_eq!(wait_result(*job)["ok"], true);
        }
    }

    #[test]
    fn a_job_calls_the_host_and_gets_its_reply() {
        let _serial = serial();
        assert_eq!(
            call_json("host.serve", json!({"ops": ["open_url"]}))["ok"],
            true
        );
        let after = events().head();
        let job = start_job(
            "debug.host_call",
            json!({"op": "open_url", "data": {"url": "https://msime.app"}}),
        );
        let mut cursor = after;
        let call_id = loop {
            let polled = poll(cursor, 5000);
            cursor = polled["next"].as_u64().unwrap();
            if let Some(event) = polled["events"]
                .as_array()
                .unwrap()
                .iter()
                .find(|event| event["type"] == "host.call")
            {
                assert_eq!(event["data"]["op"], "open_url");
                break event["data"]["call"].as_u64().unwrap();
            }
        };
        call_json(
            "host.reply",
            json!({"call": call_id, "result": {"opened": true}}),
        );
        assert_eq!(
            wait_result(job)["value"],
            json!({"ok": true, "value": {"opened": true}})
        );
        let unserved = call_json("debug.host_call", json!({"op": "test.nobody"}));
        assert_eq!(
            unserved,
            json!({"ok": false, "error": "host_unavailable", "op": "test.nobody"})
        );
        let slow = call_json(
            "debug.host_call",
            json!({"op": "open_url", "timeout_ms": 30}),
        );
        assert_eq!(
            slow,
            json!({"ok": false, "error": "host_timeout", "op": "open_url"})
        );
    }

    #[test]
    fn a_poll_older_than_the_ring_is_told_events_were_dropped() {
        let _serial = serial();
        let after = events().head();
        let job = start_job(
            "debug.progress",
            json!({"steps": 1100, "delay_ms": 0, "delta": true}),
        );
        wait_result(job);
        let polled = poll(after, 0);
        assert_eq!(polled["dropped"], true);
        let first = polled["events"][0]["seq"].as_u64().unwrap();
        assert!(first > after + 1);
        // Polling from where the answer left off is not a drop.
        let next = polled["next"].as_u64().unwrap();
        assert_eq!(poll(next, 0)["dropped"], false);
    }
}
