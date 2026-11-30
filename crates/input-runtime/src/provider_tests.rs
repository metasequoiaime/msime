//! Tests of the provider transports in `providers.rs`: the Unix-socket providers, the online provider worker and the cloud request gate. They live next to the module they test because `providers.rs` stays in this crate while the runtime and its tests move to `msime-engine-runtime`.

use super::*;
#[cfg(unix)]
use serde_json::json;

#[cfg(unix)]
use std::os::unix::fs::PermissionsExt;
#[cfg(unix)]
use std::os::unix::net::UnixListener;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;

#[cfg(unix)]
fn private_tempdir() -> tempfile::TempDir {
    let directory = tempfile::tempdir().unwrap();
    std::fs::set_permissions(directory.path(), std::fs::Permissions::from_mode(0o700)).unwrap();
    directory
}

#[cfg(unix)]
#[test]
fn provider_connect_rejects_untrusted_filesystem_endpoints() {
    let root = private_tempdir();
    let socket = root.path().join("provider.sock");
    std::fs::write(&socket, b"synthetic").unwrap();
    assert!(UnixSocketProvider::new(&socket).connect().is_none());
    std::fs::remove_file(&socket).unwrap();

    let target = root.path().join("target.sock");
    let listener = UnixListener::bind(&target).unwrap();
    let alias = root.path().join("alias.sock");
    msime_path_trust::untrusted_symlink(&target, &alias).unwrap();
    assert!(UnixSocketProvider::new(&alias).connect().is_none());
    drop(listener);

    let outside = root.path().join("outside");
    let outside_nested = outside.join("nested");
    std::fs::create_dir_all(&outside_nested).unwrap();
    std::fs::set_permissions(&outside, std::fs::Permissions::from_mode(0o700)).unwrap();
    std::fs::set_permissions(&outside_nested, std::fs::Permissions::from_mode(0o700)).unwrap();
    let outside_socket = outside_nested.join("provider.sock");
    let listener = UnixListener::bind(&outside_socket).unwrap();
    let inside = root.path().join("inside");
    std::fs::create_dir(&inside).unwrap();
    msime_path_trust::untrusted_symlink(&outside, inside.join("linked")).unwrap();
    assert!(
        UnixSocketProvider::new(inside.join("linked/nested/provider.sock"))
            .connect()
            .is_none()
    );
    drop(listener);

    let socket = root.path().join("private.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    std::fs::set_permissions(root.path(), std::fs::Permissions::from_mode(0o755)).unwrap();
    assert!(UnixSocketProvider::new(&socket).connect().is_none());
    drop(listener);
}

#[cfg(unix)]
#[test]
fn cloud_dictionary_provider_forwards_bounded_request() {
    let directory = private_tempdir();
    let socket = directory.path().join("cloud-dictionary.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (stream, _) = listener.accept().unwrap();
        let mut reader = std::io::BufReader::new(stream.try_clone().unwrap());
        let mut line = String::new();
        std::io::BufRead::read_line(&mut reader, &mut line).unwrap();
        let request: Value = serde_json::from_str(&line).unwrap();
        assert_eq!(request["version"], 1);
        assert_eq!(request["kind"], "cloud_dictionary");
        assert_eq!(request["request"]["operation"], "changes");
        let mut stream = stream;
        std::io::Write::write_all(&mut stream, br#"{"changes":[],"next":0}"#).unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let request = json!({"operation":"changes","after":0,"limit":1});
    let response = UnixSocketProvider::new(socket)
        .cloud_dictionary(request)
        .unwrap();
    assert_eq!(response["next"], 0);
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn credential_test_provider_keeps_request_and_response_bounded() {
    let directory = private_tempdir();
    let socket = directory.path().join("online.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (stream, _) = listener.accept().unwrap();
        let mut reader = std::io::BufReader::new(stream.try_clone().unwrap());
        let mut line = String::new();
        std::io::BufRead::read_line(&mut reader, &mut line).unwrap();
        let request: Value = serde_json::from_str(&line).unwrap();
        assert_eq!(request["version"], 1);
        assert_eq!(request["kind"], "credential_test");
        assert_eq!(request["query"]["service"], "ai.assistant");
        assert_eq!(request["query"]["config"]["provider"], "deepseek");
        let mut stream = stream;
        std::io::Write::write_all(
            &mut stream,
            br#"{"ok":true,"message":"configuration accepted"}"#,
        )
        .unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let response = UnixSocketProvider::new(socket)
        .test_credential("ai.assistant", &json!({"provider":"deepseek"}))
        .unwrap();
    assert!(response.ok);
    assert_eq!(response.message, "configuration accepted");
    server.join().unwrap();

    assert!(
        UnixSocketProvider::new(directory.path().join("missing.sock"))
            .test_credential("unknown", &json!({}))
            .is_none()
    );
    assert!(
        UnixSocketProvider::new(directory.path().join("missing.sock"))
            .test_credential("voice.asr", &json!({"value":"x".repeat(16_384)}))
            .is_none()
    );
}

#[cfg(unix)]
#[test]
fn online_provider_forwards_the_ai_cache_probe_flag() {
    let mut query: OnlineQuery = serde_json::from_value(json!({
        "scheme": 0, "generation": 3, "identity": "identity", "query_text": "nihao",
        "cache_key": "cache", "pinyin_segments": ["ni", "hao"], "cloud_eligible": true,
        "ai_eligible": true, "cloud_candidates": false, "session_id": 5,
        "ai_assistant": {"enabled": true, "provider": "synthetic", "model": "synthetic-model",
                         "endpoint": "https://ai.invalid/v1/chat/completions"},
    }))
    .unwrap();
    // Absent in every document a host already produces, so only the Linux probe carries it.
    assert!(!query.ai_cache_only);
    assert!(serde_json::to_value(&query)
        .unwrap()
        .get("ai_cache_only")
        .is_none());
    query.ai_cache_only = true;

    let directory = private_tempdir();
    let socket = directory.path().join("online.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (stream, _) = listener.accept().unwrap();
        let mut reader = std::io::BufReader::new(stream.try_clone().unwrap());
        let mut line = String::new();
        std::io::BufRead::read_line(&mut reader, &mut line).unwrap();
        let request: Value = serde_json::from_str(&line).unwrap();
        assert_eq!(request["kind"], "online");
        assert_eq!(request["query"]["ai_cache_only"], true);
        let mut stream = stream;
        std::io::Write::write_all(
            &mut stream,
            "{\"candidates\":[{\"text\":\"你好\",\"source\":1}]}\n".as_bytes(),
        )
        .unwrap();
    });
    assert_eq!(
        UnixSocketProvider::new(socket).query_candidates(query),
        Some(vec![("你好".to_owned(), 1)])
    );
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn online_provider_deduplicates_before_enforcing_source_quota() {
    let directory = private_tempdir();
    let socket = directory.path().join("online.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut line = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut line,
        )
        .unwrap();
        std::io::Write::write_all(
            &mut stream,
            "{\"candidates\":[{\"text\":\"重复\",\"source\":1},{\"text\":\"重复\",\"source\":1},{\"text\":\"甲\",\"source\":1},{\"text\":\"乙\",\"source\":1}]}\n".as_bytes(),
        )
        .unwrap();
    });
    let query: OnlineQuery = serde_json::from_value(json!({
        "scheme": 0,
        "generation": 1,
        "identity": "identity",
        "query_text": "nihao",
        "cache_key": "cache",
        "pinyin_segments": ["ni", "hao"],
        "cloud_eligible": true,
        "cloud_candidates": false,
        "ai_eligible": true,
        "session_id": 5,
        "ai_assistant": {
            "enabled": true,
            "provider": "synthetic",
            "model": "synthetic-model",
            "endpoint": "https://ai.invalid/v1/chat/completions",
            "candidate_limit": 3
        }
    }))
    .unwrap();
    assert_eq!(
        UnixSocketProvider::new(socket).query_candidates(query),
        Some(vec![
            ("重复".to_owned(), 1),
            ("甲".to_owned(), 1),
            ("乙".to_owned(), 1),
        ])
    );
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn online_provider_uses_shared_custom_response_parser() {
    use msime_engine_runtime::codec::cloud_candidates::{
        build_request, CloudCandidatePreferences, CloudCandidateSource, CloudResponseFormat,
    };
    let directory = private_tempdir();
    let socket = directory.path().join("online.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut line = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut line,
        )
        .unwrap();
        let request: Value = serde_json::from_str(&line).unwrap();
        assert_eq!(request["query"]["cloud_request"]["response_path"], "data.0");
        let reply = json!({"candidates": [], "cloud_response": r#"{"data":["合成套接字候选"]}"#})
            .to_string()
            + "\n";
        std::io::Write::write_all(&mut stream, reply.as_bytes()).unwrap();
    });
    let mut query: OnlineQuery = serde_json::from_value(json!({
        "scheme": 0, "generation": 1, "identity": "synthetic", "query_text": "nihao",
        "cache_key": "synthetic", "pinyin_segments": ["ni", "hao"], "cloud_eligible": true,
        "cloud_candidates": true, "ai_eligible": false, "session_id": 5
    }))
    .unwrap();
    query.cloud_request = build_request(
        &CloudCandidatePreferences {
            source: CloudCandidateSource::Custom,
            endpoint: "https://cloud.example.invalid/?q={query}".into(),
            response_format: CloudResponseFormat::JsonPath,
            cache_enabled: false,
            ..Default::default()
        },
        "nihao",
        false,
    );
    assert_eq!(
        UnixSocketProvider::new(socket).query_candidates(query),
        Some(vec![("合成套接字候选".into(), 0)])
    );
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn online_provider_filtered_sources_keep_empty_result_unallocated() {
    let directory = private_tempdir();
    let socket = directory.path().join("online.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut line = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut line,
        )
        .unwrap();
        std::io::Write::write_all(
            &mut stream,
            br#"{"candidates":[{"text":"cloud","source":0}]}"#,
        )
        .unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let query: OnlineQuery = serde_json::from_value(json!({
        "scheme": 0,
        "generation": 1,
        "identity": "identity",
        "query_text": "nihao",
        "cache_key": "cache",
        "pinyin_segments": ["ni", "hao"],
        "cloud_eligible": true,
        "cloud_candidates": false,
        "ai_eligible": false,
        "session_id": 5
    }))
    .unwrap();
    let result = UnixSocketProvider::new(socket)
        .query_candidates(query)
        .unwrap();
    assert!(result.is_empty());
    assert_eq!(result.capacity(), 0);
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn online_provider_rejects_control_characters_in_query_fields() {
    let directory = private_tempdir();
    let socket = directory.path().join("missing.sock");
    for field in ["ai_context", "query_text", "identity", "cache_key"] {
        let mut document = json!({
            "scheme": 0,
            "generation": 1,
            "identity": "identity",
            "query_text": "nihao",
            "cache_key": "cache",
            "pinyin_segments": ["ni", "hao"],
            "cloud_eligible": true,
            "ai_eligible": true,
            "session_id": 5,
            "ai_assistant": {"enabled": true, "candidate_limit": 1}
        });
        document[field] = json!("safe\u{0}text");
        let query: OnlineQuery = serde_json::from_value(document).unwrap();
        assert!(
            UnixSocketProvider::new(&socket)
                .query_candidates(query)
                .is_none(),
            "field {field} must reject control characters"
        );
    }
}

#[cfg(unix)]
#[test]
fn panel_provider_rejects_unsafe_text_and_handwriting_language() {
    let directory = private_tempdir();
    let socket = directory.path().join("missing.sock");
    assert!(UnixSocketProvider::new(&socket)
        .ai_test(
            "synthetic",
            "https://ai.invalid/v1",
            "model",
            "prompt\u{0}",
            "sample"
        )
        .is_none());
    assert!(UnixSocketProvider::new(&socket)
        .handwriting(HandwritingQuery {
            language: "zh\u{0}CN".into(),
            strokes: vec![vec![HandwritingPoint { x: 0.0, y: 0.0 }]],
        })
        .is_none());
    assert!(UnixSocketProvider::new(&socket)
        .handwriting(HandwritingQuery {
            language: "zh-CN".into(),
            strokes: vec![vec![HandwritingPoint {
                x: f32::NAN,
                y: 0.0,
            }]],
        })
        .is_none());
}

#[cfg(unix)]
#[test]
fn translation_provider_rejects_controls_at_the_socket_boundary() {
    let directory = private_tempdir();
    let request_socket = directory.path().join("translation-request.sock");
    let listener = UnixListener::bind(&request_socket).unwrap();
    listener.set_nonblocking(true).unwrap();
    let done = std::sync::Arc::new(std::sync::atomic::AtomicBool::new(false));
    let accepted = std::sync::Arc::new(std::sync::atomic::AtomicUsize::new(0));
    let server_done = done.clone();
    let server_accepted = accepted.clone();
    let server = std::thread::spawn(move || loop {
        match listener.accept() {
            Ok((mut stream, _)) => {
                server_accepted.fetch_add(1, std::sync::atomic::Ordering::Relaxed);
                std::io::Write::write_all(
                    &mut stream,
                    br#"{"translations":[{"text":"safe","translation":"safe"}]}"#,
                )
                .unwrap();
                std::io::Write::write_all(&mut stream, b"\n").unwrap();
            }
            Err(error) if error.kind() == std::io::ErrorKind::WouldBlock => {
                if server_done.load(std::sync::atomic::Ordering::Relaxed) {
                    break;
                }
                std::thread::sleep(Duration::from_millis(1));
            }
            Err(error) => panic!("translation fixture failed: {error}"),
        }
    });
    let provider = UnixSocketProvider::new(&request_socket);
    for codepoint in (0..=0x1f).chain(0x7f..=0x9f) {
        let control = char::from_u32(codepoint).unwrap();
        assert!(provider
            .translate(TranslationQuery {
                generation: 1,
                target_language: "en".into(),
                candidates: vec![format!("safe{control}")],
                sentence: false,
                provider: TranslationService::Tencent,
                translation_account: false,
                custom_translation: None,
                niutrans: None,
                ai_assistant: None,
            })
            .is_none());
    }
    done.store(true, std::sync::atomic::Ordering::Relaxed);
    server.join().unwrap();
    assert_eq!(accepted.load(std::sync::atomic::Ordering::Relaxed), 0);

    let response_socket = directory.path().join("translation-response.sock");
    let listener = UnixListener::bind(&response_socket).unwrap();
    let server = std::thread::spawn(move || {
        let reply = |mut stream: std::os::unix::net::UnixStream, response: &str| {
            let mut reader = std::io::BufReader::new(stream.try_clone().unwrap());
            let mut request = String::new();
            std::io::BufRead::read_line(&mut reader, &mut request).unwrap();
            std::io::Write::write_all(&mut stream, response.as_bytes()).unwrap();
            std::io::Write::write_all(&mut stream, b"\n").unwrap();
        };
        for codepoint in (0..=0x1f).chain(0x7f..=0x9f) {
            let (stream, _) = listener.accept().unwrap();
            let control = char::from_u32(codepoint).unwrap();
            let response = json!({
                "translations": [{"text":"safe","translation":format!("before{control}after")}]
            })
            .to_string();
            reply(stream, &response);
        }
        let (stream, _) = listener.accept().unwrap();
        reply(
            stream,
            r#"{"translations":[{"text":"safe","translation":"translated"}]}"#,
        );
    });
    let provider = UnixSocketProvider::new(response_socket);
    let query = TranslationQuery {
        generation: 1,
        target_language: "en".into(),
        candidates: vec!["safe".into()],
        sentence: false,
        provider: TranslationService::Tencent,
        translation_account: false,
        custom_translation: None,
        niutrans: None,
        ai_assistant: None,
    };
    for _ in (0..=0x1f).chain(0x7f..=0x9f) {
        assert!(provider.translate(query.clone()).is_none());
    }
    assert_eq!(
        provider.translate(query).unwrap(),
        vec![TranslationResult {
            text: "safe".into(),
            translation: "translated".into(),
        }]
    );
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn sentence_translation_is_single_item_and_bounded() {
    let provider = UnixSocketProvider::new("/this/provider-does-not-exist");
    let too_long = TranslationQuery {
        generation: 1,
        target_language: "en".into(),
        candidates: vec!["中".repeat(513)],
        sentence: true,
        provider: TranslationService::Tencent,
        translation_account: false,
        custom_translation: None,
        niutrans: None,
        ai_assistant: None,
    };
    assert!(provider.translate(too_long).is_none());
    let two_items = TranslationQuery {
        generation: 1,
        target_language: "en".into(),
        candidates: vec!["第一句".into(), "第二句".into()],
        sentence: true,
        provider: TranslationService::Tencent,
        translation_account: false,
        custom_translation: None,
        niutrans: None,
        ai_assistant: None,
    };
    assert!(provider.translate(two_items).is_none());
}

#[cfg(unix)]
#[test]
fn translation_switched_off_never_reaches_the_provider() {
    let directory = private_tempdir();
    let socket = directory.path().join("translation-off.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    listener.set_nonblocking(true).unwrap();
    let query = TranslationQuery {
        generation: 1,
        target_language: "en".into(),
        candidates: vec!["中".into()],
        sentence: false,
        provider: TranslationService::Off,
        translation_account: false,
        custom_translation: None,
        niutrans: None,
        ai_assistant: None,
    };
    assert_eq!(
        UnixSocketProvider::new(&socket).translate(query),
        Some(Vec::new())
    );
    assert!(
        listener.accept().is_err(),
        "a switched-off query connected to the provider"
    );
}

#[cfg(unix)]
#[test]
fn voice_provider_rejects_events_without_generation_binding() {
    let directory = private_tempdir();
    let socket = directory.path().join("voice.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut request,
        )
        .unwrap();
        std::io::Write::write_all(&mut stream, br#"{"text":"stale","type":"final"}"#).unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let provider = UnixSocketProvider::new(socket);
    assert!(provider
        .voice_stream_with_options_feedback(
            "zh-cn",
            7,
            &Value::Null,
            None,
            &mut |_, _| {},
            None,
            None,
        )
        .is_none());
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn voice_provider_callback_cancellation_is_checked_before_connecting() {
    let directory = private_tempdir();
    let socket = directory.path().join("voice.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    listener.set_nonblocking(true).unwrap();
    let provider = UnixSocketProvider::new(socket);
    let mut cancelled = || true;
    assert_eq!(
        provider.voice_stream_with_options_diagnosed_with_callback(
            "zh-cn",
            7,
            &Value::Null,
            Some(&mut cancelled),
            &mut |_, _| {},
            None,
            None,
        ),
        Err(None)
    );
    assert!(
        matches!(listener.accept(), Err(error) if error.kind() == std::io::ErrorKind::WouldBlock),
        "a cancelled voice request connected to the provider"
    );
}

#[cfg(unix)]
#[test]
fn voice_provider_callback_cancellation_interrupts_a_waiting_read() {
    let directory = private_tempdir();
    let socket = directory.path().join("voice.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut request,
        )
        .unwrap();
        std::thread::sleep(Duration::from_millis(200));
        let _ = std::io::Write::write_all(&mut stream, b"\n");
    });
    let provider = UnixSocketProvider::new(socket);
    let calls = std::sync::Arc::new(AtomicUsize::new(0));
    let probe_calls = calls.clone();
    let mut cancelled = move || probe_calls.fetch_add(1, Ordering::Relaxed) >= 2;
    assert_eq!(
        provider.voice_stream_with_options_diagnosed_with_callback(
            "zh-cn",
            7,
            &Value::Null,
            Some(&mut cancelled),
            &mut |_, _| {},
            None,
            None,
        ),
        Err(None)
    );
    assert!(calls.load(Ordering::Relaxed) >= 2);
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn voice_provider_rejects_unknown_event_types() {
    let directory = private_tempdir();
    let socket = directory.path().join("voice.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut request,
        )
        .unwrap();
        std::io::Write::write_all(
            &mut stream,
            br#"{"generation":7,"type":"unexpected","text":"synthetic"}"#,
        )
        .unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let provider = UnixSocketProvider::new(socket);
    let mut updates = Vec::new();
    assert!(provider
        .voice_stream_with_options_feedback(
            "zh-cn",
            7,
            &Value::Null,
            None,
            &mut |text, final_result| updates.push((text.to_owned(), final_result)),
            None,
            None,
        )
        .is_none());
    assert!(
        updates.is_empty(),
        "unknown event reached transcript callbacks"
    );
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn voice_provider_rejects_control_characters_in_transcripts() {
    let directory = private_tempdir();
    let socket = directory.path().join("voice.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut request,
        )
        .unwrap();
        std::io::Write::write_all(
            &mut stream,
            br#"{"generation":7,"type":"final","text":"bad\u0000text","ok":true}"#,
        )
        .unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let provider = UnixSocketProvider::new(socket);
    let mut updates = Vec::new();
    assert!(provider
        .voice_stream_with_options_feedback(
            "zh-cn",
            7,
            &Value::Null,
            None,
            &mut |text, final_result| updates.push((text.to_owned(), final_result)),
            None,
            None,
        )
        .is_none());
    assert!(
        updates.is_empty(),
        "control-bearing transcript reached callbacks"
    );
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn emoji_provider_rejects_control_characters_in_items() {
    let directory = private_tempdir();
    let socket = directory.path().join("emoji.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut request,
        )
        .unwrap();
        std::io::Write::write_all(
            &mut stream,
            r#"{"items":[{"text":"😀","annotation":"bad\u0000annotation"}]}"#.as_bytes(),
        )
        .unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let provider = UnixSocketProvider::new(socket);
    assert!(provider
        .emoji(EmojiPanelQuery {
            search: String::new(),
            category: String::new(),
            limit: 1,
        })
        .is_none());
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn voice_provider_rejects_final_events_without_success_envelope() {
    let directory = private_tempdir();
    let socket = directory.path().join("voice.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    let server = std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = String::new();
        std::io::BufRead::read_line(
            &mut std::io::BufReader::new(stream.try_clone().unwrap()),
            &mut request,
        )
        .unwrap();
        std::io::Write::write_all(
            &mut stream,
            br#"{"generation":7,"type":"final","text":"synthetic"}"#,
        )
        .unwrap();
        std::io::Write::write_all(&mut stream, b"\n").unwrap();
    });
    let provider = UnixSocketProvider::new(socket);
    let mut updates = Vec::new();
    assert!(provider
        .voice_stream_with_options_feedback(
            "zh-cn",
            7,
            &Value::Null,
            None,
            &mut |text, final_result| updates.push((text.to_owned(), final_result)),
            None,
            None,
        )
        .is_none());
    assert!(
        updates.is_empty(),
        "missing ok reached transcript callbacks"
    );
    server.join().unwrap();
}

#[cfg(unix)]
#[test]
fn voice_provider_names_only_known_missing_dependencies() {
    for (reply, expected) in [
        (
            r#"{"generation":7,"type":"final","text":"","ok":false,"error":"voice_dependency_missing","detail":"websockets"}"#,
            Err(Some("websockets")),
        ),
        (
            r#"{"generation":7,"type":"final","text":"","ok":false,"error":"voice_dependency_missing","detail":"recorder"}"#,
            Err(Some("recorder")),
        ),
        (
            r#"{"generation":7,"type":"final","text":"","ok":false,"error":"voice_dependency_missing","detail":"local_asr"}"#,
            Err(Some("local_asr")),
        ),
        (
            r#"{"generation":7,"type":"final","text":"","ok":false,"error":"voice_dependency_missing","detail":"token=secret"}"#,
            Err(None),
        ),
        (
            r#"{"generation":7,"type":"final","text":"","ok":false}"#,
            Err(None),
        ),
        (
            r#"{"generation":7,"type":"final","text":"水杉","ok":true}"#,
            Ok("水杉".to_owned()),
        ),
    ] {
        let directory = private_tempdir();
        let socket = directory.path().join("voice.sock");
        let listener = UnixListener::bind(&socket).unwrap();
        let server = std::thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            let mut request = String::new();
            std::io::BufRead::read_line(
                &mut std::io::BufReader::new(stream.try_clone().unwrap()),
                &mut request,
            )
            .unwrap();
            std::io::Write::write_all(&mut stream, reply.as_bytes()).unwrap();
            std::io::Write::write_all(&mut stream, b"\n").unwrap();
        });
        let result = UnixSocketProvider::new(socket).voice_stream_with_options_diagnosed(
            "zh-cn",
            7,
            &Value::Null,
            None,
            &mut |_, _| {},
            None,
            None,
        );
        assert_eq!(result, expected, "{reply}");
        server.join().unwrap();
    }
}

#[cfg(unix)]
#[test]
fn voice_control_rejects_zero_generation_without_connecting() {
    let directory = private_tempdir();
    let socket = directory.path().join("voice-control.sock");
    let listener = UnixListener::bind(&socket).unwrap();
    listener.set_nonblocking(true).unwrap();
    let provider = UnixSocketProvider::new(&socket);
    assert!(!provider.voice_cancel(0));
    assert!(!provider.voice_stop(0));
    assert!(
        matches!(listener.accept(), Err(error) if error.kind() == std::io::ErrorKind::WouldBlock)
    );
}

#[test]
fn online_provider_worker_is_bounded_and_filters_invalid_results() {
    let query = OnlineQuery {
        mode: msime_engine::OnlineInputMode::Pinyin,
        scheme: 0,
        generation: 4,
        identity: "identity".into(),
        query_text: "nihao".into(),
        cache_key: "cache".into(),
        pinyin_segments: vec!["ni".into(), "hao".into()],
        cloud_eligible: true,
        ai_eligible: true,
        cloud_candidates: true,
        cloud_request: None,
        session_id: 9,
        ai_context: String::new(),
        ai_assistant: None,
        ai_cache_only: false,
    };
    let worker = OnlineProviderWorker::spawn(1, |query| {
        if query.query_text == "nihao" {
            Some(("你好".into(), 0))
        } else {
            Some((String::new(), 7))
        }
    })
    .unwrap();
    assert!(worker.submit(query.clone()));
    let mut result = None;
    for _ in 0..100 {
        result = worker.try_recv();
        if result.is_some() {
            break;
        }
        std::thread::sleep(Duration::from_millis(1));
    }
    let result = result.expect("provider result");
    assert_eq!(result.query, query);
    assert_eq!(result.text, "你好");
    assert_eq!(result.source, 0);
    worker.shutdown();
}

#[test]
fn online_provider_worker_keeps_only_the_latest_completed_result() {
    let calls = std::sync::Arc::new(AtomicUsize::new(0));
    let observed = std::sync::Arc::clone(&calls);
    let worker = OnlineProviderWorker::spawn(1, move |query| {
        observed.fetch_add(1, Ordering::SeqCst);
        Some((query.query_text.clone(), 0))
    })
    .unwrap();
    let query = |text: &str| OnlineQuery {
        mode: msime_engine::OnlineInputMode::Pinyin,
        scheme: 0,
        generation: 1,
        identity: "identity".into(),
        query_text: text.into(),
        cache_key: text.into(),
        pinyin_segments: vec![],
        cloud_eligible: true,
        ai_eligible: false,
        cloud_candidates: true,
        cloud_request: None,
        session_id: 9,
        ai_context: String::new(),
        ai_assistant: None,
        ai_cache_only: false,
    };
    assert!(worker.submit(query("first")));
    for _ in 0..100 {
        if calls.load(Ordering::SeqCst) >= 1 {
            break;
        }
        std::thread::sleep(Duration::from_millis(1));
    }
    assert_eq!(calls.load(Ordering::SeqCst), 1);
    assert!(worker.submit(query("second")));
    for _ in 0..100 {
        if calls.load(Ordering::SeqCst) >= 2 {
            break;
        }
        std::thread::sleep(Duration::from_millis(1));
    }
    assert_eq!(calls.load(Ordering::SeqCst), 2);
    assert_eq!(
        worker.try_recv().map(|result| result.text),
        Some("second".into())
    );
    assert!(worker.try_recv().is_none());
    worker.shutdown();
}

#[test]
fn online_provider_worker_debounces_from_the_latest_submission() {
    let (called_tx, called_rx) = std::sync::mpsc::channel();
    let worker =
        OnlineProviderWorker::spawn_with_debounce(1, Duration::from_millis(1_000), move |query| {
            called_tx.send(query.query_text.clone()).unwrap();
            None
        })
        .unwrap();
    let query = |text: &str| OnlineQuery {
        mode: msime_engine::OnlineInputMode::Pinyin,
        scheme: 0,
        generation: 1,
        identity: text.into(),
        query_text: text.into(),
        cache_key: text.into(),
        pinyin_segments: vec![],
        cloud_eligible: true,
        ai_eligible: false,
        cloud_candidates: true,
        cloud_request: None,
        session_id: 9,
        ai_context: String::new(),
        ai_assistant: None,
        ai_cache_only: false,
    };

    // Warm up the thread, so the measured window tests debounce rather than startup.
    assert!(worker.submit(query("warmup")));
    assert_eq!(
        called_rx.recv_timeout(Duration::from_secs(3)).unwrap(),
        "warmup"
    );
    assert!(worker.submit(query("first")));
    // Submit 700 ms into a 1000 ms window. An old fixed deadline fires about
    // 300 ms later; a quiet-period debounce waits another full 1000 ms.
    std::thread::sleep(Duration::from_millis(700));
    assert!(worker.submit(query("second")));
    assert!(matches!(
        called_rx.recv_timeout(Duration::from_millis(600)),
        Err(std::sync::mpsc::RecvTimeoutError::Timeout)
    ));
    assert_eq!(
        called_rx.recv_timeout(Duration::from_secs(2)).unwrap(),
        "second"
    );
    worker.shutdown();
}

#[test]
fn cloud_request_requires_eligible_query() {
    assert_eq!(
        WINDOWS_CLOUD_DEBOUNCE,
        std::time::Duration::from_millis(500)
    );
    let mut query = OnlineQuery {
        mode: msime_engine::OnlineInputMode::Pinyin,
        scheme: 0,
        generation: 1,
        identity: "x".into(),
        query_text: "ni".into(),
        cache_key: "x".into(),
        pinyin_segments: vec![],
        cloud_eligible: false,
        ai_eligible: false,
        cloud_candidates: true,
        cloud_request: None,
        session_id: 1,
        ai_context: String::new(),
        ai_assistant: None,
        ai_cache_only: false,
    };
    assert!(cloud_request_url(&query).is_none());
    query.cloud_eligible = true;
    assert!(cloud_request_url(&query)
        .unwrap()
        .contains("inputtools.google.com"));
    let response = serde_json::json!(["SUCCESS", [["ni", ["你"]]]]).to_string();
    // Korean never goes to a cloud provider, even with a query claiming eligibility.
    let korean = OnlineQuery {
        mode: msime_engine::OnlineInputMode::Pinyin,
        scheme: KOREAN_SCHEME,
        ..query.clone()
    };
    assert!(cloud_request_url(&korean).is_none());
    assert!(cloud_candidate_from_response(korean, response.as_bytes()).is_none());
    let result = cloud_candidate_from_response(query, response.as_bytes()).unwrap();
    assert_eq!(result.text, "你");
    assert_eq!(result.source, 0);

    // The cloud gate reads the predicate: a Wubi query claiming eligibility is refused like a Korean one, and so is a query naming no scheme.
    let query = |scheme: u8| OnlineQuery {
        mode: msime_engine::OnlineInputMode::Pinyin,
        scheme,
        generation: 1,
        identity: "x".into(),
        query_text: "ni".into(),
        cache_key: "x".into(),
        pinyin_segments: vec![],
        cloud_eligible: true,
        ai_eligible: false,
        cloud_candidates: true,
        cloud_request: None,
        session_id: 1,
        ai_context: String::new(),
        ai_assistant: None,
        ai_cache_only: false,
    };
    for scheme in [0, 1, 3] {
        assert!(cloud_request_url(&query(scheme)).is_some(), "{scheme}");
    }
    for scheme in [2, KOREAN_SCHEME, 255] {
        assert!(cloud_request_url(&query(scheme)).is_none(), "{scheme}");
    }
}

#[test]
fn online_provider_worker_rejects_zero_capacity_and_shutdowns_idle() {
    assert!(OnlineProviderWorker::spawn(0, |_| None).is_err());
    let worker = OnlineProviderWorker::spawn(1, |_| None).unwrap();
    worker.shutdown();
}

#[test]
fn a_busy_provider_keeps_only_the_newest_completed_result() {
    let query = |text: &str| OnlineQuery {
        mode: msime_engine::OnlineInputMode::Pinyin,
        scheme: 0,
        generation: 1,
        identity: text.into(),
        query_text: text.into(),
        cache_key: text.into(),
        pinyin_segments: vec![],
        cloud_eligible: true,
        ai_eligible: false,
        cloud_candidates: true,
        cloud_request: None,
        session_id: 1,
        ai_context: String::new(),
        ai_assistant: None,
        ai_cache_only: false,
    };
    let (started, first_running) = std::sync::mpsc::channel::<String>();
    let (release, gate) = std::sync::mpsc::channel::<()>();
    let gate = std::sync::Mutex::new(gate);
    let worker = OnlineProviderWorker::spawn(1, move |query: &OnlineQuery| {
        started.send(query.query_text.clone()).unwrap();
        if query.query_text == "completion-barrier" {
            return None;
        }
        if query.query_text == "ni" {
            gate.lock().unwrap().recv().unwrap();
        }
        Some((query.query_text.clone(), 0))
    })
    .unwrap();
    assert!(worker.submit(query("ni")));
    assert_eq!(
        first_running.recv_timeout(Duration::from_secs(5)).unwrap(),
        "ni"
    );
    for text in ["nih", "niha", "nihao"] {
        assert!(worker.submit(query(text)));
    }
    release.send(()).unwrap();
    assert_eq!(
        first_running.recv_timeout(Duration::from_secs(5)).unwrap(),
        "nihao"
    );
    // 下一请求开始时，前一请求的结果已写入槽；屏障请求不产生新结果。
    assert!(worker.submit(query("completion-barrier")));
    assert_eq!(
        first_running.recv_timeout(Duration::from_secs(5)).unwrap(),
        "completion-barrier"
    );
    assert_eq!(
        worker.try_recv().map(|result| result.text),
        Some("nihao".into())
    );
    assert!(worker.try_recv().is_none());
    worker.shutdown();
}
