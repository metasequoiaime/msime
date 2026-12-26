//! Unit tests for the parent module, in their own file because the module
//! is large enough that mixing them with the implementation obscured both.
//! Same `mod tests` as before, so `use super::*` still names the parent.

use super::runtime::empty_result;
use super::*;
use serde_json::json;

#[cfg(unix)]
use std::os::unix::fs::PermissionsExt;
#[cfg(unix)]
use std::os::unix::net::UnixListener;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;
#[derive(Default)]
struct Fixture {
    scheme: u8,
    dedicated_english: bool,
    /// 引擎的组码网格：九键的数字从 `character` 进来，14 键的字母从 `grid_key` 进来。
    key_grid: Option<KeyGrid>,
    nine_key_spellings: Vec<String>,
    local_mode: String,
    words: Vec<String>,
    codes: Vec<String>,
    text: String,
    snapshot_fails: bool,
    balanced_openings: Vec<u8>,
    cache_resets: usize,
    context_resets: usize,
    /// Candidates this engine holds back until asked, standing in for the Engine's cap on a
    /// single-letter query. Empty means an engine that already returns everything it has.
    withheld: Vec<String>,
    /// Where each candidate came from, parallel to `words`. Empty means an engine answering from
    /// the local dictionary alone, which is what most of these tests are about.
    sources: Vec<u8>,
    /// What is left to compose after a candidate is picked, standing in for an Engine that answered
    /// with a candidate covering only part of the input. `None` is an engine that finishes.
    remaining_after_select: Option<String>,
    /// The seat each candidate is fixed to, parallel to `words`: 1-based, 0 for unfixed. Empty means nothing is fixed.
    positions: Vec<u8>,
    /// 九宫格标的窄裁决点（`ordering::CONTEST_*`），与 `words` 同序；空的是一行都没标。
    contests: Vec<u8>,
    /// 按候选顺序提供词网格证据。
    static_evidence: Vec<Option<msime_engine::ordering::StaticEvidence>>,
    /// What the Engine reports as the reading, which the Japanese scheme sets to the converted kana. Empty means no reading.
    reading: String,
    /// What the Engine reports it takes as characters rather than punctuation.
    spelling_symbols: String,
    /// 引擎快照的 `microsoft_shuangpin`：当前方案是双拼且韵母或零声母编码用 `;` 作第二键。
    microsoft_shuangpin: bool,
    /// 引擎的首屏门槛，宿主每改一次分页就该跟着换一次。
    first_page_rows: usize,
    /// 九宫格组码的上限，代替引擎的 `DIGIT_LIMIT`；0 表示没有上限。到上限且有候选时，`grid_limit_pick_ready` 说可以先选首选。
    grid_limit: usize,
    multilingual_conversion: Option<msime_engine::host::session::MultilingualComposition>,
    /// 边缘选字回归直接给出引擎已确认的字符，不在夹具里复制汉字判断。
    edge_commits: Option<[String; 2]>,
    /// 引擎快照的 `grid_helpcode_constrained`：候选是网格辅助码筛过的。
    grid_helpcode_constrained: bool,
}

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
    use msime_client_core::cloud::candidates::{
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

#[test]
fn translation_query_carries_the_selected_service() {
    for (service, name) in [
        (TranslationService::Off, "none"),
        (TranslationService::Account, "account"),
        (TranslationService::Tencent, "tencent"),
        (TranslationService::NiuTrans, "niutrans"),
        (TranslationService::Custom, "custom"),
        (TranslationService::Ai, "ai"),
    ] {
        let document = json!({"generation": 1, "candidates": ["中"], "provider": name});
        let query: TranslationQuery = serde_json::from_value(document).unwrap();
        assert_eq!(query.provider, service);
        assert_eq!(serde_json::to_value(&query).unwrap()["provider"], name);
    }
    assert!(serde_json::from_value::<TranslationQuery>(
        json!({"generation": 1, "candidates": ["中"]})
    )
    .is_err());
    assert!(serde_json::from_value::<TranslationQuery>(
        json!({"generation": 1, "candidates": ["中"], "provider": "deepl"})
    )
    .is_err());
    let sentence: TranslationQuery = serde_json::from_value(json!({
        "generation": 1,
        "candidates": ["这是一个手动触发的整句翻译请求"],
        "sentence": true,
        "provider": "tencent"
    }))
    .unwrap();
    assert!(sentence.sentence);
    assert_eq!(serde_json::to_value(sentence).unwrap()["sentence"], true);
    let account: TranslationQuery = serde_json::from_value(json!({
        "generation": 1,
        "candidates": ["中"],
        "provider": "none",
        "translation_account": true
    }))
    .unwrap();
    assert!(account.translation_account);
    assert_eq!(
        serde_json::to_value(account).unwrap()["translation_account"],
        true
    );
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
fn dangling_segment_delimiter_cleanup_matches_windows_policy() {
    assert!(needs_dangling_segment_delimiter_backspace("ni'", 3));
    assert!(needs_dangling_segment_delimiter_backspace("ni''ma", 3));
    assert!(!needs_dangling_segment_delimiter_backspace("ni", 2));
    assert!(!needs_dangling_segment_delimiter_backspace("'ma", 0));
    assert!(!needs_dangling_segment_delimiter_backspace("ni'", 2));
    assert!(!needs_dangling_segment_delimiter_backspace("ni'", 9));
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
impl InputEngine for Fixture {
    fn reset_context(&mut self) {
        self.context_resets += 1;
    }
    fn set_first_page_rows(&mut self, rows: usize) {
        self.first_page_rows = rows;
    }
    fn reset_cache(&mut self) -> Result<(), RuntimeError> {
        self.cache_resets += 1;
        Ok(())
    }
    fn balance_paired_punctuation_after_auto_close(
        &mut self,
        opening: u8,
    ) -> Result<(), RuntimeError> {
        self.balanced_openings.push(opening);
        Ok(())
    }
    /// Model what the engine does: a real change to the mode resets the composition.
    ///
    /// `InputSession::set_dedicated_english_mode` calls `reset_composition()` when the flag
    /// actually flips, which is the source's `SetEnglishInputMode` followed by `ClearState`. The
    /// default here was a no-op, so nothing on this side held the rule and a change in the engine
    /// -- pinned 467 commits ahead of the reference -- would have gone unnoticed.
    fn set_dedicated_english(&mut self, enabled: bool) -> Result<(), RuntimeError> {
        if self.dedicated_english == enabled {
            return Ok(());
        }
        self.dedicated_english = enabled;
        self.text.clear();
        Ok(())
    }
    fn expand_initial_candidates(&mut self) -> Result<bool, RuntimeError> {
        if self.withheld.is_empty() {
            return Ok(false);
        }
        self.words.append(&mut self.withheld);
        Ok(true)
    }
    fn set_nine_key_enabled(&mut self, enabled: bool) -> Result<(), RuntimeError> {
        self.set_key_grid(enabled.then_some(KeyGrid::NineKey))
    }
    fn grid_limit_pick_ready(&self, value: u8, grid_key: bool) -> bool {
        let route = match self.key_grid {
            Some(KeyGrid::NineKey) => !grid_key && (b'2'..=b'9').contains(&value),
            Some(KeyGrid::FourteenKey) => grid_key && value.is_ascii_lowercase(),
            _ => false,
        };
        route && self.grid_limit > 0 && self.text.len() >= self.grid_limit && !self.words.is_empty()
    }
    fn set_key_grid(&mut self, grid: Option<KeyGrid>) -> Result<(), RuntimeError> {
        self.key_grid = grid;
        self.nine_key_spellings.clear();
        Ok(())
    }
    /// 14 键的组码照原样记成字母，拼写条给两个读音，和九键的数字一样。
    fn grid_key(&mut self, letter: u8) -> Result<EngineResult, RuntimeError> {
        if self.key_grid != Some(KeyGrid::FourteenKey) || !letter.is_ascii_lowercase() {
            return Ok(empty_result(false));
        }
        self.text.push(letter as char);
        self.nine_key_spellings = vec!["ni".into(), "bi".into()];
        Ok(empty_result(true))
    }
    fn choose_nine_key_spelling(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        if self.key_grid.is_none() || index >= self.nine_key_spellings.len() {
            return Ok(empty_result(false));
        }
        self.text = self.nine_key_spellings[index].clone();
        self.nine_key_spellings = vec![self.text.clone()];
        Ok(empty_result(true))
    }
    fn punctuation(&mut self, value: u8) -> Result<EngineResult, RuntimeError> {
        if value == b'!' {
            return Err(RuntimeError::Engine("injected punctuation failure".into()));
        }
        if value != b',' {
            return Ok(empty_result(false));
        }
        Ok(EngineResult {
            handled: true,
            has_commit: true,
            commit: "，".into(),
            diagnostic: String::new(),
        })
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        if self.text.is_empty() {
            return Ok(empty_result(false));
        }
        let mut result = self.select(index)?;
        result.commit.push_str("-remaining-segments");
        Ok(result)
    }
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        if self.snapshot_fails {
            return Err(RuntimeError::Engine("injected snapshot failure".into()));
        }
        Ok(EngineSnapshot {
            prediction: false,
            scheme: self.scheme,
            nine_key: self.key_grid == Some(KeyGrid::NineKey),
            key_grid: self.key_grid,
            // 这里只有网格的按键会给出拼写条，硬件字母和 `command` 都不会，所以拼写条非空就是网格在组字。
            grid_composing: self.key_grid.is_some() && !self.nine_key_spellings.is_empty(),
            nine_key_spellings: self.nine_key_spellings.clone(),
            nine_key_reading: String::new(),
            nine_key_single_character: false,
            nine_key_strokes: String::new(),
            grid_helpcode_constrained: self.grid_helpcode_constrained,
            candidate_codes: self.codes.clone(),
            candidate_annotations: self
                .words
                .iter()
                .enumerate()
                .map(|(index, _)| format!("({index})"))
                .collect(),
            candidate_sources: if self.sources.len() == self.words.len() {
                self.sources.clone()
            } else {
                vec![0; self.words.len()]
            },
            candidate_positions: if self.positions.len() == self.words.len() {
                self.positions.clone()
            } else {
                vec![0; self.words.len()]
            },
            candidate_corrected: vec![false; self.words.len()],
            candidate_static_evidence: self.static_evidence.clone(),
            candidate_answers_key: vec![true; self.words.len()],
            candidate_contest: if self.contests.len() == self.words.len() {
                self.contests.clone()
            } else {
                Vec::new()
            },
            candidate_list_open: false,
            microsoft_shuangpin: self.microsoft_shuangpin,
            shuangpin_profile: "xiaohe".into(),
            answered_by_pinyin_fallback: false,
            wubi_unique_four_code: self.scheme == 2
                && self.text.len() == 4
                && self.words.len() == 1,
            local_mode: self.local_mode.clone(),
            spelling_symbols: self.spelling_symbols.clone(),
            dedicated_english: self.dedicated_english,
            preedit: self.text.clone(),
            reading: self.reading.clone(),
            display_reading: self.reading.clone(),
            editing_text: self.text.clone(),
            multilingual_conversion: self.multilingual_conversion.clone(),
            caret_position: self.text.len(),
            helpcode_trigger: None,
            segment_raw_boundaries: vec![],
            candidates: if self.text.is_empty() {
                vec![]
            } else {
                self.words.clone()
            },
            ..EngineSnapshot::default()
        })
    }
    fn character(&mut self, value: u8, _shift: bool) -> Result<EngineResult, RuntimeError> {
        if self.key_grid == Some(KeyGrid::NineKey) && (b'2'..=b'9').contains(&value) {
            self.text.push(value as char);
            self.nine_key_spellings = vec!["ni".into(), "mi".into()];
            return Ok(empty_result(true));
        }
        if value.is_ascii_digit() || value.is_ascii_punctuation() {
            return Ok(empty_result(false));
        }
        self.text.push(value as char);
        Ok(empty_result(true))
    }
    fn command(&mut self, _command: Command) -> Result<EngineResult, RuntimeError> {
        self.text.clear();
        self.nine_key_spellings.clear();
        Ok(empty_result(true))
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        if let Some(remaining) = self.remaining_after_select.take() {
            self.text = remaining;
            self.local_mode = "none".into();
            return Ok(EngineResult {
                handled: true,
                has_commit: true,
                commit: self.words[index].clone(),
                diagnostic: String::new(),
            });
        }
        self.text.clear();
        self.nine_key_spellings.clear();
        self.local_mode = "none".into();
        Ok(EngineResult {
            handled: true,
            has_commit: true,
            commit: self.words[index].clone(),
            diagnostic: String::new(),
        })
    }
    fn select_edge(
        &mut self,
        index: usize,
        edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        let edge_commit = self
            .edge_commits
            .as_ref()
            .map(|values| values[edge as usize].clone());
        let mut result = self.select(index)?;
        if let Some(text) = edge_commit {
            result.commit = text;
            return Ok(result);
        }
        result.commit.push_str(match edge {
            CandidateEdge::FirstHan => "-first",
            CandidateEdge::LastHan => "-last",
        });
        Ok(result)
    }
}

fn wubi_shortcut_runtime(count: usize) -> Runtime<Fixture> {
    let mut runtime = Runtime::new(
        Fixture {
            scheme: 2,
            local_mode: "none".into(),
            words: (0..count).map(|i| format!("合成候选{i}")).collect(),
            ..Fixture::default()
        },
        3,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    runtime.set_wubi_candidate_selection(
        msime_client_core::preferences::WubiCandidateSelectionPreferences {
            enabled: true,
            ..Default::default()
        },
    );
    if count > 0 {
        runtime
            .dispatch(Action::Character {
                value: b'a',
                shift: false,
            })
            .unwrap();
    }
    runtime
}

#[test]
fn wubi_candidate_shortcuts_select_current_page_on_all_character_routes() {
    for route in 0..3 {
        for (key, slot) in [(b';', 1), (b'\'', 2)] {
            let mut runtime = wubi_shortcut_runtime(6);
            runtime.dispatch(Action::NextPage).unwrap();
            let action = match route {
                0 => Action::Character {
                    value: key,
                    shift: false,
                },
                1 => Action::Punctuation(key),
                _ => Action::PunctuationAscii(key),
            };
            let transition = runtime.dispatch(action).unwrap();
            assert_eq!(transition.commit, Some(format!("合成候选{}", 3 + slot)));
            assert!(transition.view.editing_text.is_empty());
            assert!(runtime.facts().selection.is_some());
        }
    }
}

#[test]
fn wubi_candidate_shortcuts_follow_the_presented_order_and_visible_page_size() {
    let mut runtime = wubi_shortcut_runtime(3);
    runtime.cached.candidates.rotate_right(1);
    runtime.engine_order = vec![2, 0, 1];
    let result = runtime.dispatch(Action::Punctuation(b';')).unwrap();
    assert_eq!(result.commit.as_deref(), Some("合成候选0"));
    let mut runtime = wubi_shortcut_runtime(3);
    runtime.page_size = 1;
    let result = runtime.dispatch(Action::PunctuationAscii(b';')).unwrap();
    assert!(result.commit.as_deref().unwrap().ends_with(';'));
}

#[test]
fn wubi_candidate_shortcuts_keep_punctuation_when_disabled_or_target_is_missing() {
    for count in [0, 1, 2, 3, 4] {
        for key in *b";'" {
            let mut enabled = wubi_shortcut_runtime(count);
            let mut plain = wubi_shortcut_runtime(count);
            plain.set_wubi_candidate_selection(Default::default());
            if count > 3 {
                enabled.dispatch(Action::NextPage).unwrap();
                plain.dispatch(Action::NextPage).unwrap();
            }
            let slot = if key == b';' { 1 } else { 2 };
            let on_page = if count > 3 { count - 3 } else { count };
            if slot < on_page {
                continue;
            }
            let original = plain.dispatch(Action::PunctuationAscii(key)).unwrap();
            let actual = enabled.dispatch(Action::PunctuationAscii(key)).unwrap();
            assert_eq!(actual.handled, original.handled);
            assert_eq!(actual.commit, original.commit);
            assert_eq!(actual.view.editing_text, original.view.editing_text);
            if count == 0 {
                assert!(!actual.handled);
            } else {
                assert!(actual
                    .commit
                    .as_deref()
                    .is_some_and(|text| text.ends_with(char::from(key))));
            }
        }
    }
}

#[test]
fn wubi_candidate_shortcuts_respect_scheme_mode_focus_and_live_custom_keys() {
    for excluded in 0..4 {
        let mut runtime = wubi_shortcut_runtime(3);
        match excluded {
            0 => runtime.cached.scheme = 0,
            1 => runtime.cached.dedicated_english = true,
            2 => runtime.cached.local_mode = "url".into(),
            _ => {
                runtime.focus(false).unwrap();
            }
        }
        let result = runtime.dispatch(Action::PunctuationAscii(b';')).unwrap();
        assert_ne!(result.commit.as_deref(), Some("合成候选1"));
    }
    let mut runtime = wubi_shortcut_runtime(3);
    runtime.set_wubi_candidate_selection(
        msime_client_core::preferences::WubiCandidateSelectionPreferences {
            enabled: true,
            second_key: "/".into(),
            third_key: "?".into(),
        },
    );
    assert_eq!(runtime.wubi_candidate_selection().slot(b';'), None);
    assert_eq!(
        runtime
            .dispatch(Action::Character {
                value: b'?',
                shift: true
            })
            .unwrap()
            .commit
            .as_deref(),
        Some("合成候选2")
    );
}

fn second_third_runtime(count: usize) -> Runtime<Fixture> {
    let mut runtime = Runtime::new(
        Fixture {
            scheme: 0,
            local_mode: "none".into(),
            words: (0..count).map(|i| format!("合成候选{i}")).collect(),
            ..Fixture::default()
        },
        3,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    runtime.set_second_third_candidate(
        msime_client_core::preferences::SecondThirdCandidatePreferences {
            enabled: true,
            ..Default::default()
        },
    );
    if count > 0 {
        runtime
            .dispatch(Action::Character {
                value: b'a',
                shift: false,
            })
            .unwrap();
    }
    runtime
}

#[test]
fn second_third_candidate_shortcuts_select_current_page_on_all_character_routes() {
    for route in 0..3 {
        for (key, slot) in [(b';', 1), (b'\'', 2)] {
            let mut runtime = second_third_runtime(6);
            runtime.dispatch(Action::NextPage).unwrap();
            let action = match route {
                0 => Action::Character {
                    value: key,
                    shift: false,
                },
                1 => Action::Punctuation(key),
                _ => Action::PunctuationAscii(key),
            };
            let transition = runtime.dispatch(action).unwrap();
            assert_eq!(transition.commit, Some(format!("合成候选{}", 3 + slot)));
            assert!(transition.view.editing_text.is_empty());
            assert!(runtime.facts().selection.is_some());
        }
    }
}

#[test]
fn display_page_moves_shortcuts_and_translation_query_to_the_shown_row() {
    // 宿主按宽度排出的一行跨过固定页（每页 3 个）：显示的是 4–7，`;` `'` 选这一行的第二、三个。
    for (key, slot) in [(b';', 1), (b'\'', 2)] {
        let mut runtime = second_third_runtime(10);
        let generation = runtime.view().generation;
        assert!(runtime.set_display_page(generation, vec![4, 5, 6, 7]));
        let texts: Vec<_> = runtime
            .translation_candidates()
            .unwrap()
            .candidates
            .into_iter()
            .map(|candidate| candidate.text)
            .collect();
        assert_eq!(texts, ["合成候选4", "合成候选5", "合成候选6", "合成候选7"]);
        let transition = runtime.dispatch(Action::PunctuationAscii(key)).unwrap();
        assert_eq!(transition.commit, Some(format!("合成候选{}", 4 + slot)));
    }
    // 显示的一行只有一个候选：没有第二、三个，键照原来的标点路径走，不选固定页里看不见的候选。
    for key in *b";'" {
        let mut runtime = second_third_runtime(10);
        let generation = runtime.view().generation;
        assert!(runtime.set_display_page(generation, vec![8]));
        let transition = runtime.dispatch(Action::PunctuationAscii(key)).unwrap();
        assert!(transition
            .commit
            .as_deref()
            .is_some_and(|text| text.ends_with(char::from(key))));
    }
}

#[test]
fn display_page_only_holds_for_its_own_generation() {
    let mut runtime = second_third_runtime(10);
    let generation = runtime.view().generation;
    // 过期的一代、越界的座位都不接受，原有显示页保持不变。
    assert!(!runtime.set_display_page(generation + 1, vec![4, 5]));
    assert!(!runtime.set_display_page(generation, vec![4, 10]));
    assert!(runtime.display_page.is_none());
    assert!(runtime.set_display_page(generation, vec![4, 5, 6]));
    // 空列表清掉，回到固定页。
    assert!(runtime.set_display_page(generation, Vec::new()));
    assert_eq!(
        runtime.translation_candidates().unwrap().candidates.len(),
        3
    );
    // 组字推进到新的一代后，旧的显示页不再起作用。
    assert!(runtime.set_display_page(generation, vec![4, 5, 6]));
    runtime
        .dispatch(Action::Character {
            value: b'a',
            shift: false,
        })
        .unwrap();
    assert_ne!(runtime.view().generation, generation);
    let texts: Vec<_> = runtime
        .translation_candidates()
        .unwrap()
        .candidates
        .into_iter()
        .map(|candidate| candidate.text)
        .collect();
    assert_eq!(texts, ["合成候选0", "合成候选1", "合成候选2"]);
}

#[test]
fn second_third_candidate_shortcuts_keep_original_route_when_disabled_or_target_is_missing() {
    for count in [0, 1, 2, 3, 4] {
        for key in *b";'" {
            let mut enabled = second_third_runtime(count);
            let mut plain = second_third_runtime(count);
            plain.set_second_third_candidate(Default::default());
            if count > 3 {
                enabled.dispatch(Action::NextPage).unwrap();
                plain.dispatch(Action::NextPage).unwrap();
            }
            let slot = if key == b';' { 1 } else { 2 };
            let on_page = if count > 3 { count - 3 } else { count };
            if slot < on_page {
                continue;
            }
            let original = plain.dispatch(Action::PunctuationAscii(key)).unwrap();
            let actual = enabled.dispatch(Action::PunctuationAscii(key)).unwrap();
            assert_eq!(actual.handled, original.handled);
            assert_eq!(actual.commit, original.commit);
            assert_eq!(actual.view.editing_text, original.view.editing_text);
            if count == 0 {
                assert!(!actual.handled);
            } else {
                // 目标候选不在当前页时键不接管：走原标点路径，上屏组字高亮行后接这个键。
                assert!(actual
                    .commit
                    .as_deref()
                    .is_some_and(|text| text.ends_with(char::from(key))));
            }
        }
    }
}

#[test]
fn second_third_candidate_shortcuts_respect_scheme_mode_focus_and_engine_input() {
    // 方案排除照 Windows `second_third_candidate_scheme`：日文，以及韩文、注音、越南文、
    // 藏文这些由宿主自己组字或自己开候选列表的方案不接管。
    for scheme in [3u8, 4, 6, 7, 8] {
        let mut runtime = second_third_runtime(3);
        runtime.cached.scheme = scheme;
        let result = runtime.dispatch(Action::PunctuationAscii(b';')).unwrap();
        assert_ne!(
            result.commit.as_deref(),
            Some("合成候选1"),
            "scheme {scheme} should keep ';' on its original route"
        );
    }
    // 全拼、双拼、五笔、粤语、笔画照常接管。
    for scheme in [0u8, 1, 2, 5, 9] {
        let mut runtime = second_third_runtime(3);
        runtime.cached.scheme = scheme;
        let result = runtime.dispatch(Action::PunctuationAscii(b';')).unwrap();
        assert_eq!(
            result.commit.as_deref(),
            Some("合成候选1"),
            "scheme {scheme} should select with ';'"
        );
    }
    for excluded in 0..3 {
        let mut runtime = second_third_runtime(3);
        match excluded {
            0 => runtime.cached.dedicated_english = true,
            1 => runtime.cached.local_mode = "url".into(),
            _ => {
                runtime.focus(false).unwrap();
            }
        }
        let result = runtime.dispatch(Action::PunctuationAscii(b';')).unwrap();
        assert_ne!(result.commit.as_deref(), Some("合成候选1"));
    }
    // 网址模式或方案拼写里的 `;`/`'` 是输入：引擎在 `spelling_symbols` 里列出时不接管。
    for key in *b";'" {
        let mut runtime = second_third_runtime(3);
        runtime.cached.spelling_symbols = String::from_utf8(vec![key]).unwrap();
        let result = runtime.dispatch(Action::PunctuationAscii(key)).unwrap();
        assert_ne!(result.commit.as_deref(), Some("合成候选1"));
        assert_ne!(result.commit.as_deref(), Some("合成候选2"));
    }
    // 微软双拼声母后（自上一个 `'` 起奇数长度的片段）的 `;` 是韵母 ing；偶数长度后是选词键。
    // 与 Windows `microsoft_shuangpin_final_position`、引擎 `accepts_ing_key` 同一条判断。
    let mut runtime = Runtime::new(
        Fixture {
            scheme: 1,
            microsoft_shuangpin: true,
            local_mode: "none".into(),
            words: (0..3).map(|i| format!("合成候选{i}")).collect(),
            ..Fixture::default()
        },
        3,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    runtime.set_second_third_candidate(
        msime_client_core::preferences::SecondThirdCandidatePreferences {
            enabled: true,
            ..Default::default()
        },
    );
    // 组字是 "n"：刚打完声母的奇数长度片段，`;` 留给引擎当 ing，不会选第二个候选。
    runtime
        .dispatch(Action::Character {
            value: b'n',
            shift: false,
        })
        .unwrap();
    let kept = runtime
        .dispatch(Action::Character {
            value: b';',
            shift: false,
        })
        .unwrap();
    assert_ne!(kept.commit.as_deref(), Some("合成候选1"));
    // 片段自上一个 `'` 重新计数：`ni'i` 的最后一段仍奇数，`;` 还是 ing。
    runtime.engine.text = "ni'i".into();
    runtime.refresh().unwrap();
    let kept_after_apostrophe = runtime
        .dispatch(Action::Character {
            value: b';',
            shift: false,
        })
        .unwrap();
    assert_ne!(kept_after_apostrophe.commit.as_deref(), Some("合成候选1"));
    // 偶数长度的片段：`;` 照常选第二个候选。
    runtime.engine.text = "ni".into();
    runtime.refresh().unwrap();
    let picked = runtime
        .dispatch(Action::Character {
            value: b';',
            shift: false,
        })
        .unwrap();
    assert_eq!(picked.commit.as_deref(), Some("合成候选1"));
}

#[test]
fn unique_complete_wubi_code_auto_commits_unless_a_phrase_is_being_built() {
    let create = |fixture| {
        let mut runtime = Runtime::new(fixture, 5).unwrap();
        runtime.focus(true).unwrap();
        runtime
    };
    let mut unique = create(Fixture {
        scheme: 2,
        words: vec!["合成候选".into()],
        ..Fixture::default()
    });
    let mut last = None;
    for value in b"wqaa" {
        last = Some(
            unique
                .dispatch(Action::Character {
                    value: *value,
                    shift: false,
                })
                .unwrap(),
        );
    }
    let last = last.unwrap();
    assert_eq!(last.commit.as_deref(), Some("合成候选"));
    assert!(last.view.editing_text.is_empty());

    // The next physical key belongs to a new composition. Windows carries the
    // committed prefix through its TSF continuation payload, then replays this
    // key into the fresh composition instead of dropping it with the automatic
    // four-code commit.
    let fifth = unique
        .dispatch(Action::Character {
            value: b'b',
            shift: false,
        })
        .unwrap();
    assert!(fifth.commit.is_none());
    assert_eq!(fifth.view.editing_text, "b");

    let mut ambiguous = create(Fixture {
        scheme: 2,
        words: vec!["合成甲".into(), "合成乙".into()],
        ..Fixture::default()
    });
    for value in b"wqab" {
        ambiguous
            .dispatch(Action::Character {
                value: *value,
                shift: false,
            })
            .unwrap();
    }
    assert_eq!(ambiguous.view().editing_text, "wqab");

    let mut phrase = create(Fixture {
        scheme: 2,
        words: vec!["合成候选".into()],
        ..Fixture::default()
    });
    phrase.phrase_prefix = "合成前缀".into();
    for value in b"wqaa" {
        phrase
            .dispatch(Action::Character {
                value: *value,
                shift: false,
            })
            .unwrap();
    }
    assert_eq!(phrase.view().editing_text, "wqaa");
    assert_eq!(phrase.view().phrase_prefix, "合成前缀");
}

#[test]
fn turning_off_wubi_auto_commit_keeps_the_unique_four_code_in_the_candidate_list() {
    let create = |fixture| {
        let mut runtime = Runtime::new(fixture, 5).unwrap();
        runtime.focus(true).unwrap();
        runtime
    };
    let type_all = |runtime: &mut Runtime<Fixture>, keys: &[u8]| {
        let mut last = None;
        for value in keys {
            last = Some(
                runtime
                    .dispatch(Action::Character {
                        value: *value,
                        shift: false,
                    })
                    .unwrap(),
            );
        }
        last.unwrap()
    };
    let unique = || Fixture {
        scheme: 2,
        words: vec!["合成候选".into()],
        ..Fixture::default()
    };

    let mut off = create(unique());
    off.set_wubi_auto_commit_unique(false);
    let last = type_all(&mut off, b"wqaa");
    assert!(last.commit.is_none());
    assert_eq!(last.view.editing_text, "wqaa");
    // 词还在候选里，等用户自己选——和关掉之前唯一的差别。
    assert_eq!(last.view.candidates.len(), 1);

    // 换回开，同一个会话里的下一个四码照旧自动上屏。
    off.set_wubi_auto_commit_unique(true);
    off.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(
        type_all(&mut off, b"wqaa").commit.as_deref(),
        Some("合成候选")
    );
}

#[test]
fn a_letter_after_a_complete_wubi_code_commits_the_first_candidate_and_starts_the_next() {
    let create = |fixture| {
        let mut runtime = Runtime::new(fixture, 5).unwrap();
        runtime.focus(true).unwrap();
        runtime
    };
    let type_all = |runtime: &mut Runtime<Fixture>, keys: &[u8]| {
        let mut last = None;
        for value in keys {
            last = Some(
                runtime
                    .dispatch(Action::Character {
                        value: *value,
                        shift: false,
                    })
                    .unwrap(),
            );
        }
        last.unwrap()
    };

    // An ambiguous four-letter code stays open on its fourth key, and the fifth letter commits
    // the first candidate and becomes the next composition instead of being dropped.
    let mut ambiguous = create(Fixture {
        scheme: 2,
        words: vec!["合成甲".into(), "合成乙".into()],
        local_mode: "none".into(),
        ..Fixture::default()
    });
    let fourth = type_all(&mut ambiguous, b"wqab");
    assert!(fourth.commit.is_none());
    assert_eq!(fourth.view.editing_text, "wqab");
    let fifth = type_all(&mut ambiguous, b"x");
    assert_eq!(fifth.commit.as_deref(), Some("合成甲"));
    assert_eq!(
        fifth.commit_context.as_ref().map(|context| context.scheme),
        Some(2)
    );
    assert_eq!(fifth.view.editing_text, "x");

    // Shorter codes, other schemes, local modes, dedicated English and a held phrase keep the
    // letter in the composition.
    let mut short = create(Fixture {
        scheme: 2,
        words: vec!["合成甲".into(), "合成乙".into()],
        local_mode: "none".into(),
        ..Fixture::default()
    });
    let shorter = type_all(&mut short, b"wqa");
    assert_eq!(shorter.view.editing_text, "wqa");
    for (case, fixture) in [
        Fixture {
            scheme: 0,
            words: vec!["候选".into(), "后续".into()],
            local_mode: "none".into(),
            ..Fixture::default()
        },
        Fixture {
            scheme: 2,
            local_mode: "unicode".into(),
            words: vec!["合成甲".into(), "合成乙".into()],
            ..Fixture::default()
        },
        Fixture {
            scheme: 2,
            dedicated_english: true,
            words: vec!["wqab".into(), "wqabx".into()],
            local_mode: "none".into(),
            ..Fixture::default()
        },
    ]
    .into_iter()
    .enumerate()
    {
        let mut other = create(fixture);
        let last = type_all(&mut other, b"wqabx");
        assert!(last.commit.is_none(), "case {case}");
        assert_eq!(last.view.editing_text, "wqabx", "case {case}");
    }
    let mut phrase = create(Fixture {
        scheme: 2,
        words: vec!["合成甲".into(), "合成乙".into()],
        local_mode: "none".into(),
        ..Fixture::default()
    });
    phrase.phrase_prefix = "合成前缀".into();
    let held = type_all(&mut phrase, b"wqabx");
    assert!(held.commit.is_none());
    assert_eq!(held.view.editing_text, "wqabx");

    // A four-letter code with nothing to commit is not a complete code.
    let mut unanswered = create(Fixture {
        scheme: 2,
        words: Vec::new(),
        local_mode: "none".into(),
        ..Fixture::default()
    });
    let empty = type_all(&mut unanswered, b"wqabx");
    assert!(empty.commit.is_none());
    assert_eq!(empty.view.editing_text, "wqabx");
}
fn runtime() -> Runtime<Fixture> {
    Runtime::new(
        Fixture {
            scheme: 0,
            dedicated_english: false,
            key_grid: None,
            nine_key_spellings: Vec::new(),
            local_mode: "none".into(),
            words: (0..12).map(|n| format!("candidate-{n}")).collect(),
            codes: Vec::new(),
            text: String::new(),
            snapshot_fails: false,
            balanced_openings: Vec::new(),
            cache_resets: 0,
            context_resets: 0,
            withheld: Vec::new(),
            sources: Vec::new(),
            remaining_after_select: None,
            positions: Vec::new(),
            contests: Vec::new(),
            static_evidence: Vec::new(),
            reading: String::new(),
            spelling_symbols: String::new(),
            microsoft_shuangpin: false,
            first_page_rows: 0,
            grid_limit: 0,
            multilingual_conversion: None,
            edge_commits: None,
            grid_helpcode_constrained: false,
        },
        5,
    )
    .unwrap()
}

#[test]
fn auto_close_balance_accepts_only_the_book_title_opening() {
    let mut runtime = runtime();
    for invalid in [b'(', b'>', b'a', b' ', 0, 128, 255] {
        assert!(matches!(
            runtime.balance_paired_punctuation_after_auto_close(invalid),
            Err(RuntimeError::InvalidPunctuation)
        ));
    }
    assert!(runtime.engine.balanced_openings.is_empty());
    runtime
        .balance_paired_punctuation_after_auto_close(b'<')
        .unwrap();
    assert_eq!(runtime.engine.balanced_openings, vec![b'<']);
}

// The AI context accumulator. Every host but Linux sent an empty context,
// so AI suggestions had to guess from the pinyin alone.
// The seating table in candidate_selection_policy.h places one candidate per provider, because the
// reference has one of each. A provider here answers with several - the AI limit reaches ten - and
// the first attempt at this treated everything past the first as a local candidate. That is not a
// cosmetic mistake: a local candidate is what takes the first seat, so the second AI suggestion was
// promoted over the first and landed on the space bar.
#[test]
fn several_candidates_from_one_provider_take_their_seat_as_a_group() {
    let seated = |words: &[&str], sources: Vec<u8>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                dedicated_english: false,
                key_grid: None,
                nine_key_spellings: Vec::new(),
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).into()).collect(),
                // The seating only runs on a snapshot whose parallel arrays all match, so the
                // codes have to be as long as the words for this to exercise anything.
                codes: (0..words.len()).map(|n| format!("code-{n}")).collect(),
                text: String::new(),
                snapshot_fails: false,
                balanced_openings: Vec::new(),
                cache_resets: 0,
                context_resets: 0,
                withheld: Vec::new(),
                sources,
                remaining_after_select: None,
                positions: Vec::new(),
                contests: Vec::new(),
                static_evidence: Vec::new(),
                reading: String::new(),
                spelling_symbols: String::new(),
                microsoft_shuangpin: false,
                first_page_rows: 0,
                grid_limit: 0,
                multilingual_conversion: None,
                edge_commits: None,
                grid_helpcode_constrained: false,
            },
            9,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        type_key(&mut runtime)
            .view
            .candidates
            .into_iter()
            .map(|candidate| (candidate.text, candidate.annotation))
            .collect::<Vec<_>>()
    };

    // Chinese first, then the whole AI group in the order it arrived. The annotation travels with
    // its candidate, so it also says the parallel arrays were rotated together rather than the text
    // alone: 本地 arrived third and keeps "(2)".
    assert_eq!(
        seated(&["AI 一", "AI 二", "本地"], vec![3, 3, 0]),
        vec![
            ("本地".to_string(), "(2)".to_string()),
            ("AI 一".to_string(), "(0)".to_string()),
            ("AI 二".to_string(), "(1)".to_string()),
        ]
    );
    // Same for a cloud reply of more than one, and the AI group still follows the cloud group.
    assert_eq!(
        seated(&["云一", "云二", "AI", "本地"], vec![2, 2, 3, 0])
            .into_iter()
            .map(|(text, _)| text)
            .collect::<Vec<_>>(),
        vec!["本地", "云一", "云二", "AI"]
    );
    // 有云候选时英文排在云候选后面，第二条英文候选排在已入座的候选之后，不挤占任何位置。第一条 AI 候选坐第一页最后一格，这一页排不满时紧跟在其余行之后，第二条排在整个列表最后（#6888）。
    assert_eq!(
        seated(
            &["AI 一", "AI 二", "英一", "英二", "云", "本地"],
            vec![3, 3, 4, 4, 2, 0]
        )
        .into_iter()
        .map(|(text, _)| text)
        .collect::<Vec<_>>(),
        vec!["本地", "云", "英一", "英二", "AI 一", "AI 二"]
    );
}

/// #6888：第一条 AI 候选坐第一页最后一格（下标 `page_size - 1`），回答到达时这一页前面的格子一格都不动，原来在最后一格的候选挪到下一页；第一页排不满时紧跟在其余行之后，多出来的 AI 候选排在整个列表最后。每页只有一格时坐下标 1，不顶掉首选。
#[test]
fn the_first_ai_candidate_takes_the_last_slot_of_the_first_page() {
    // （词，来源，固定位置）
    let listed = |page_size: u8, rows: &[(&str, u8, u8)]| -> Vec<String> {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                local_mode: "none".into(),
                words: rows.iter().map(|(word, _, _)| (*word).into()).collect(),
                codes: (0..rows.len()).map(|n| format!("code-{n}")).collect(),
                sources: rows.iter().map(|(_, source, _)| *source).collect(),
                positions: rows.iter().map(|(_, _, position)| *position).collect(),
                ..Fixture::default()
            },
            page_size,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        type_key(&mut runtime);
        runtime.cached.candidates.clone()
    };
    // 回答到达之前的列表：同一个引擎答案去掉 AI 行。
    let before = |page_size: u8, rows: &[(&str, u8, u8)]| {
        let local: Vec<(&str, u8, u8)> = rows
            .iter()
            .copied()
            .filter(|(_, source, _)| *source != 3)
            .collect();
        listed(page_size, &local)
    };
    let local = |words: &[&'static str]| -> Vec<(&'static str, u8, u8)> {
        words.iter().map(|word| (*word, 0, 0)).collect()
    };
    let ai = |words: &[&'static str]| -> Vec<(&'static str, u8, u8)> {
        words.iter().map(|word| (*word, 3, 0)).collect()
    };

    let mut rows = local(&[
        "本一", "本二", "本三", "本四", "本五", "本六", "本七", "本八",
    ]);
    rows.extend(ai(&["智一", "智二", "智三"]));
    let after = listed(5, &rows);
    assert_eq!(
        after,
        [
            "本一", "本二", "本三", "本四", "智一", "本五", "本六", "本七", "本八", "智二", "智三"
        ]
    );
    assert_eq!(after[..4], before(5, &rows)[..4]);
    // 每页九个（Windows、iOS、HarmonyOS 的上限）时坐下标 8；每页十个时第一页排不满，紧跟在本地候选之后。
    assert_eq!(listed(9, &rows)[8], "智一");
    assert_eq!(listed(10, &rows)[8..11], ["智一", "智二", "智三"]);
    assert_eq!(listed(10, &rows)[..8], before(10, &rows)[..]);
    // 每页一个：不顶掉首选，坐下标 1。
    assert_eq!(listed(1, &rows)[..3], ["本一", "智一", "本二"]);

    // 引擎把 AI 行排在别处时照样归位。
    let scattered = [
        ("本一", 0, 0),
        ("智一", 3, 0),
        ("本二", 0, 0),
        ("本三", 0, 0),
        ("本四", 0, 0),
        ("本五", 0, 0),
        ("本六", 0, 0),
        ("智二", 3, 0),
    ];
    assert_eq!(
        listed(5, &scattered),
        ["本一", "本二", "本三", "本四", "智一", "本五", "本六", "智二"]
    );

    // 有云候选时其余行照常按云候选的座位排，AI 行不进那张表，第一页前四格与回答到达之前相同。
    let mixed = [
        ("本一", 0, 0),
        ("云", 2, 0),
        ("本二", 0, 0),
        ("英一", 4, 0),
        ("😀", 6, 0),
        ("本三", 0, 0),
        ("本四", 0, 0),
        ("本五", 0, 0),
        ("智一", 3, 0),
        ("智二", 3, 0),
    ];
    let after = listed(5, &mixed);
    assert_eq!(
        after,
        [
            "本一", "云", "英一", "😀", "智一", "本二", "本三", "本四", "本五", "智二"
        ]
    );
    assert_eq!(after[..4], before(5, &mixed)[..4]);

    // 固定位置的英文只在其余行里归位，第一条 AI 候选仍在第一页最后一格。
    let fixed = |position: u8| {
        [
            ("本一", 0, 0),
            ("云", 2, 0),
            ("本二", 0, 0),
            ("本三", 0, 0),
            ("本四", 0, 0),
            ("本五", 0, 0),
            ("英", 4, position),
            ("智", 3, 0),
        ]
    };
    let after = listed(5, &fixed(2));
    assert_eq!(
        after,
        ["本一", "英", "云", "本二", "智", "本三", "本四", "本五"]
    );
    assert_eq!(after[..4], before(5, &fixed(2))[..4]);
    // 固定在第一页最后一格的英文和那里的本地候选一样，回答到达后让到下一页。
    assert_eq!(
        before(5, &fixed(5)),
        ["本一", "云", "本二", "本三", "英", "本四", "本五"]
    );
    assert_eq!(
        listed(5, &fixed(5)),
        ["本一", "云", "本二", "本三", "智", "英", "本四", "本五"]
    );
}

// A single complete kana in Japanese romaji offers its hiragana and katakana as the first two local candidates, and the reference keeps that pair ahead of the cloud word (`JapaneseSingleKanaPairStaysAheadOfCloudCandidate`, which expects か, カ, then the cloud candidate). Anything else keeps the one-seat local prefix.
#[test]
fn japanese_single_kana_pair_stays_ahead_of_the_cloud_candidate() {
    let seated = |scheme: u8, reading: &str, words: &[&str], sources: Vec<u8>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme,
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).into()).collect(),
                codes: (0..words.len()).map(|n| format!("code-{n}")).collect(),
                sources,
                reading: reading.into(),
                ..Fixture::default()
            },
            9,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        type_key(&mut runtime)
            .view
            .candidates
            .into_iter()
            .map(|candidate| candidate.text)
            .collect::<Vec<_>>()
    };
    let words = ["か", "カ", "蚊", "科"];

    assert_eq!(
        seated(3, "か", &words, vec![0, 0, 2, 0]),
        vec!["か", "カ", "蚊", "科"]
    );
    // Two kana are not a single-kana conversion, so the cloud word takes the second seat.
    assert_eq!(
        seated(3, "かき", &words, vec![0, 0, 2, 0]),
        vec!["か", "蚊", "カ", "科"]
    );
    // Pending romaji is an incomplete conversion.
    assert_eq!(
        seated(3, "k", &words, vec![0, 0, 2, 0]),
        vec!["か", "蚊", "カ", "科"]
    );
    // The rule belongs to the Japanese scheme only.
    assert_eq!(
        seated(0, "か", &words, vec![0, 0, 2, 0]),
        vec!["か", "蚊", "カ", "科"]
    );
    // With a single local candidate the two-seat prefix takes what there is.
    assert_eq!(seated(3, "か", &["か", "蚊"], vec![0, 2]), vec!["か", "蚊"]);
    assert_eq!(seated(3, "か", &["蚊", "か"], vec![2, 0]), vec!["か", "蚊"]);
}

// An English word the user fixed at position 1 keeps the first seat when online candidates arrive. That fixed position is the only way the Engine seats English ahead of a Chinese candidate, so Space commits the English word rather than the Chinese one.
#[test]
fn promoted_english_candidate_keeps_the_first_seat_with_cloud_and_ai() {
    let seated = |words: &[&str], sources: Vec<u8>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                dedicated_english: false,
                key_grid: None,
                nine_key_spellings: Vec::new(),
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).into()).collect(),
                codes: (0..words.len()).map(|n| format!("code-{n}")).collect(),
                text: String::new(),
                snapshot_fails: false,
                balanced_openings: Vec::new(),
                cache_resets: 0,
                context_resets: 0,
                withheld: Vec::new(),
                sources,
                remaining_after_select: None,
                positions: Vec::new(),
                contests: Vec::new(),
                static_evidence: Vec::new(),
                reading: String::new(),
                spelling_symbols: String::new(),
                microsoft_shuangpin: false,
                first_page_rows: 0,
                grid_limit: 0,
                multilingual_conversion: None,
                edge_commits: None,
                grid_helpcode_constrained: false,
            },
            9,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        type_key(&mut runtime)
            .view
            .candidates
            .into_iter()
            .map(|candidate| candidate.text)
            .collect::<Vec<_>>()
    };

    assert_eq!(
        seated(
            &["GitHub", "个", "给", "云候选", "AI联想"],
            vec![4, 0, 0, 2, 3]
        ),
        vec!["GitHub", "个", "云候选", "给", "AI联想"]
    );
    // Only the Engine's first seat signals a promotion. An English candidate it placed after the leading Chinese one is seated behind the cloud candidate as usual; the AI candidate takes the last slot of the first page, here right after the other rows (#6888).
    assert_eq!(
        seated(
            &["个", "GitHub", "给", "云候选", "AI联想"],
            vec![0, 4, 0, 2, 3]
        ),
        vec!["个", "云候选", "GitHub", "给", "AI联想"]
    );
    // A promoted English word does not pull a second English candidate into the leading English seat; the rest wait behind the Chinese candidates.
    assert_eq!(
        seated(
            &["GitHub", "个", "Gitter", "给", "云候选"],
            vec![4, 0, 4, 0, 2]
        ),
        vec!["GitHub", "个", "云候选", "给", "Gitter"]
    );
}

#[test]
fn cloud_mixing_reserves_first_page_space_before_extra_english_rows() {
    for (count, page_size, ai, promoted, expected) in [
        (
            1,
            5,
            false,
            false,
            vec!["中", "云", "one", "文", "two", "three"],
        ),
        (
            3,
            5,
            false,
            false,
            vec!["中", "云", "one", "two", "three", "文"],
        ),
        (
            3,
            5,
            true,
            false,
            vec!["中", "云", "one", "two", "AI", "文", "three"],
        ),
        (
            3,
            3,
            false,
            false,
            vec!["中", "云", "one", "文", "two", "three"],
        ),
        (
            3,
            3,
            false,
            true,
            vec!["one", "中", "云", "文", "two", "three"],
        ),
        (
            3,
            5,
            true,
            true,
            vec!["one", "two", "中", "云", "AI", "文", "three"],
        ),
    ] {
        let mut words = vec!["中", "one", "文", "two", "three", "云"];
        let mut sources = vec![0, 4, 0, 4, 4, 2];
        if promoted {
            words.swap(0, 1);
            sources.swap(0, 1);
        }
        if ai {
            words.push("AI");
            sources.push(3);
        }
        let mut runtime = Runtime::new(
            Fixture {
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).into()).collect(),
                codes: (0..words.len())
                    .map(|index| format!("synthetic-{index}"))
                    .collect(),
                sources,
                ..Fixture::default()
            },
            page_size,
        )
        .unwrap();
        runtime.set_english_first_page_count(count);
        runtime.focus(true).unwrap();
        type_key(&mut runtime);
        let actual: Vec<_> = runtime
            .all_candidates()
            .candidates
            .into_iter()
            .map(|candidate| candidate.text)
            .collect();
        assert_eq!(
            actual, expected,
            "英文数={count}，首页={page_size}，AI={ai}，英文领先={promoted}"
        );
    }
}

// 日文混输行（来源 13）按英文的规矩坐：领先时保持首位（英文已领先时第二位），云候选、AI 候选到达不挪它；不领先时坐英文的优先座位，排在英文前面。AI 候选坐第一页最后一格，这里第一页排不满，紧跟在其余行之后（#6888）。
#[test]
fn mixed_japanese_rows_keep_their_seat_like_english() {
    let seated = |words: &[&str], sources: Vec<u8>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).into()).collect(),
                codes: (0..words.len()).map(|n| format!("code-{n}")).collect(),
                sources,
                ..Fixture::default()
            },
            9,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        type_key(&mut runtime)
            .view
            .candidates
            .into_iter()
            .map(|candidate| candidate.text)
            .collect::<Vec<_>>()
    };

    assert_eq!(
        seated(
            &["おはよう", "噢哈有", "哦", "云候选", "AI联想"],
            vec![13, 8, 0, 2, 3]
        ),
        vec!["おはよう", "噢哈有", "云候选", "哦", "AI联想"]
    );
    assert_eq!(
        seated(
            &["hello", "へっぉ", "何咯", "和", "云候选"],
            vec![4, 13, 8, 0, 2]
        ),
        vec!["hello", "へっぉ", "何咯", "云候选", "和"]
    );
    assert_eq!(
        seated(
            &["开始", "開始", "kaishi", "开", "云候选", "AI联想"],
            vec![0, 13, 4, 0, 2, 3]
        ),
        vec!["开始", "云候选", "開始", "kaishi", "开", "AI联想"]
    );
}

/// 打拼音出符号的符号行和 emoji 行同一个来源（`CandidateSource::Emoji`），有云候选时按 emoji 的座位坐：第一行符号坐 emoji 座位（云候选之后），其余接在本地候选之后。这里锁定现状，免得以后有人只给 emoji 写特例。
#[test]
fn symbol_rows_take_the_emoji_seat_when_online_candidates_arrive() {
    let seated = |words: &[&str], sources: Vec<u8>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).into()).collect(),
                codes: (0..words.len()).map(|n| format!("code-{n}")).collect(),
                sources,
                ..Fixture::default()
            },
            9,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        type_key(&mut runtime)
            .view
            .candidates
            .into_iter()
            .map(|candidate| candidate.text)
            .collect::<Vec<_>>()
    };

    assert_eq!(
        seated(
            &["平方米", "㎡", "m²", "平方", "云候选"],
            vec![0, 6, 6, 0, 2]
        ),
        vec!["平方米", "云候选", "㎡", "平方", "m²"]
    );
}

/// 上屏日文混输行时不做简繁转换；前面暂存着中文词段时，暂存段和日文一起上屏，照旧转换。
#[test]
fn committing_a_mixed_japanese_row_skips_script_conversion() {
    let runtime_with = |remaining: Option<&str>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                local_mode: "none".into(),
                words: vec!["海滩".into(), "おはよう".into()],
                sources: vec![0, 13],
                remaining_after_select: remaining.map(str::to_owned),
                ..Fixture::default()
            },
            5,
        )
        .unwrap();
        runtime.set_phrase_preedit(true);
        runtime.focus(true).unwrap();
        type_key(&mut runtime);
        runtime
    };

    let mut runtime = runtime_with(None);
    let id = runtime.view().candidates[1].id;
    let committed = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("おはよう"));
    assert!(!committed.commit_context.unwrap().script_conversion);
    // 选中文行照旧转换。
    type_key(&mut runtime);
    let id = runtime.view().candidates[0].id;
    let committed = runtime.dispatch(Action::Select(id)).unwrap();
    assert!(committed.commit_context.unwrap().script_conversion);

    let mut runtime = runtime_with(Some("p"));
    let id = runtime.view().candidates[0].id;
    let held = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩");
    let id = runtime.view().candidates[1].id;
    let committed = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("海滩おはよう"));
    assert!(committed.commit_context.unwrap().script_conversion);
}

// An English word the user fixed to a seat stays there when a cloud or AI reply arrives, as the reference's `FixedEnglishCandidateKeepsItsMixedCandidatePosition` expects. Without the fixed-English pass the seating would put it behind the online candidates.
#[test]
fn fixed_english_candidate_keeps_its_seat_when_online_candidates_arrive() {
    let runtime = |words: &[&str], sources: Vec<u8>, positions: Vec<u8>| {
        let mut runtime = Runtime::new(
            Fixture {
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).into()).collect(),
                codes: (0..words.len()).map(|n| format!("code-{n}")).collect(),
                sources,
                positions,
                reading: String::new(),
                ..Fixture::default()
            },
            9,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        let page = type_key(&mut runtime).view.candidates;
        (runtime, page)
    };
    let texts = |page: &[Candidate]| {
        page.iter()
            .map(|candidate| candidate.text.clone())
            .collect::<Vec<_>>()
    };

    // Fixed to the first seat, with a cloud candidate.
    let (mut cloud_only, cloud_page) = runtime(
        &["个", "GitHub", "给", "云候选"],
        vec![0, 4, 0, 2],
        vec![0, 1, 0, 0],
    );
    assert_eq!(texts(&cloud_page), vec!["GitHub", "个", "云候选", "给"]);

    // Still first once an AI candidate joins the cloud one; the AI candidate takes the last slot of the first page, here right after the other rows (#6888).
    let (_, page) = runtime(
        &["个", "GitHub", "给", "云候选", "AI联想"],
        vec![0, 4, 0, 2, 3],
        vec![0, 1, 0, 0, 0],
    );
    assert_eq!(texts(&page), vec!["GitHub", "个", "云候选", "给", "AI联想"]);

    // Fixed to the third seat among local, AI and cloud candidates.
    let (_, page) = runtime(
        &["个", "GitHub", "AI联想", "云候选", "给"],
        vec![0, 4, 3, 2, 0],
        vec![0, 3, 0, 0, 0],
    );
    assert_eq!(texts(&page)[2], "GitHub");
    assert_eq!(texts(&page), vec!["个", "云候选", "GitHub", "给", "AI联想"]);

    // Picking the first seat commits the re-seated English word, not the Engine's first candidate.
    let done = cloud_only
        .dispatch(Action::Select(cloud_page[0].id))
        .unwrap();
    assert_eq!(done.commit.as_deref(), Some("GitHub"));
}

// Half a phrase belongs in the composition, not in the document. Picking a candidate that covers
// only part of the input leaves the Engine composing the rest and hands back the piece that was
// picked; sending that piece straight out puts half a phrase into the application - a search box
// searches for it, an editor records an undo step for it - while the user is still typing.
#[test]
fn a_chosen_phrase_piece_waits_for_the_rest_of_the_phrase() {
    let start = |remaining: Option<&str>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                dedicated_english: false,
                key_grid: None,
                nine_key_spellings: Vec::new(),
                local_mode: "none".into(),
                words: vec!["海滩".into(), "跑步".into()],
                codes: Vec::new(),
                text: String::new(),
                snapshot_fails: false,
                balanced_openings: Vec::new(),
                cache_resets: 0,
                context_resets: 0,
                withheld: Vec::new(),
                sources: Vec::new(),
                remaining_after_select: remaining.map(str::to_owned),
                positions: Vec::new(),
                contests: Vec::new(),
                static_evidence: Vec::new(),
                reading: String::new(),
                spelling_symbols: String::new(),
                microsoft_shuangpin: false,
                first_page_rows: 0,
                grid_limit: 0,
                multilingual_conversion: None,
                edge_commits: None,
                grid_helpcode_constrained: false,
            },
            5,
        )
        .unwrap();
        runtime.focus(true).unwrap();
        runtime
    };
    let pick = |runtime: &mut Runtime<Fixture>| {
        let id = runtime.view().candidates[0].id;
        runtime.dispatch(Action::Select(id)).unwrap()
    };

    // Off, which is what a host that cannot draw the piece gets: unchanged behaviour.
    let mut runtime = start(Some("paobu"));
    type_key(&mut runtime);
    let held = pick(&mut runtime);
    assert_eq!(held.commit.as_deref(), Some("海滩"));
    assert!(held.view.phrase_prefix.is_empty());

    // On: the piece is held, shown to the host separately from the editing text, and the whole
    // phrase goes out as one commit when the composition ends.
    let mut runtime = start(Some("paobu"));
    runtime.set_phrase_preedit(true);
    type_key(&mut runtime);
    let held = pick(&mut runtime);
    assert_eq!(held.commit, None);
    assert_eq!(held.view.phrase_prefix, "海滩");
    assert_eq!(held.view.editing_text, "paobu");
    let rest = runtime.view().candidates[1].id;
    let done = runtime.dispatch(Action::Select(rest)).unwrap();
    assert_eq!(done.commit.as_deref(), Some("海滩跑步"));
    assert!(done.view.phrase_prefix.is_empty());
    assert!(done.view.editing_text.is_empty());

    // Escape throws away what was chosen along with what was typed, as the reference's _HandleCancel
    // does - it clears word_for_creating_word in the same breath as terminating the composition.
    let mut runtime = start(Some("paobu"));
    runtime.set_phrase_preedit(true);
    type_key(&mut runtime);
    pick(&mut runtime);
    let cancelled = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(cancelled.commit, None);
    assert!(cancelled.view.phrase_prefix.is_empty());

    // Leaving the client cancels the composition too, but there the piece goes to the document:
    // before it was ever held back it would already be there, and a click into another window is
    // not the user throwing the phrase away.
    let mut runtime = start(Some("paobu"));
    runtime.set_phrase_preedit(true);
    type_key(&mut runtime);
    pick(&mut runtime);
    let blurred = runtime.focus(false).unwrap();
    assert_eq!(blurred.commit.as_deref(), Some("海滩"));
    assert!(blurred.view.phrase_prefix.is_empty());

    // A commit that no candidate was picked for is not part of a phrase. Punctuation finishes the
    // composition and sends the mark out with it; that commit has to read the same either way.
    let mut plain = start(None);
    type_key(&mut plain);
    let expected = plain.dispatch(Action::Punctuation(b',')).unwrap().commit;
    assert!(expected.is_some());
    let mut runtime = start(None);
    runtime.set_phrase_preedit(true);
    type_key(&mut runtime);
    let punctuated = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert_eq!(punctuated.commit, expected);
    assert!(punctuated.view.phrase_prefix.is_empty());

    // Turning it off with a piece in hand hands the piece back rather than dropping it.
    let mut runtime = start(Some("paobu"));
    runtime.set_phrase_preedit(true);
    type_key(&mut runtime);
    pick(&mut runtime);
    assert_eq!(runtime.set_phrase_preedit(false).as_deref(), Some("海滩"));
    assert!(runtime.view().phrase_prefix.is_empty());
}

// The one place this leaves the reference: there, backspacing the remaining reading away keeps the
// chosen piece on screen with nothing after it. Holding text with no composition under it would
// make every host's "is there a composition" test lie, so the piece is committed instead.
#[test]
fn a_phrase_piece_survives_the_reading_being_deleted() {
    let mut runtime = Runtime::new(
        Fixture {
            scheme: 0,
            dedicated_english: false,
            key_grid: None,
            nine_key_spellings: Vec::new(),
            local_mode: "none".into(),
            words: vec!["海滩".into(), "跑步".into()],
            codes: Vec::new(),
            text: String::new(),
            snapshot_fails: false,
            balanced_openings: Vec::new(),
            cache_resets: 0,
            context_resets: 0,
            withheld: Vec::new(),
            sources: Vec::new(),
            remaining_after_select: Some("p".into()),
            positions: Vec::new(),
            contests: Vec::new(),
            static_evidence: Vec::new(),
            reading: String::new(),
            spelling_symbols: String::new(),
            microsoft_shuangpin: false,
            first_page_rows: 0,
            grid_limit: 0,
            multilingual_conversion: None,
            edge_commits: None,
            grid_helpcode_constrained: false,
        },
        5,
    )
    .unwrap();
    runtime.set_phrase_preedit(true);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let id = runtime.view().candidates[0].id;
    let held = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩");

    let emptied = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert!(emptied.view.editing_text.is_empty());
    assert_eq!(emptied.commit.as_deref(), Some("海滩"));
    assert!(emptied.view.phrase_prefix.is_empty());
}

// Windows `input.escape_keeps_selected_word`（出厂关）：开着时造词中第一次 Esc 只丢掉还没选的拼写，
// 已经选好的词留在组字里，再按一次才整体取消（小狼毫的 ClearNonConfirmedComposition）；关着时照旧整体取消。
#[test]
fn escape_keeps_the_selected_word_when_the_preference_is_on() {
    let start = |keeps: bool| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme: 0,
                local_mode: "none".into(),
                words: vec!["海滩".into(), "跑步".into()],
                remaining_after_select: Some("paobu".into()),
                ..Fixture::default()
            },
            5,
        )
        .unwrap();
        runtime.set_phrase_preedit(true);
        runtime.set_escape_keeps_selected_word(keeps);
        runtime.focus(true).unwrap();
        runtime
    };
    let pick = |runtime: &mut Runtime<Fixture>| {
        let id = runtime.view().candidates[0].id;
        runtime.dispatch(Action::Select(id)).unwrap()
    };

    // 关（Windows 出厂值）：Esc 把拼写和已选词一起丢掉。
    let mut off = start(false);
    type_key(&mut off);
    pick(&mut off);
    let cancelled = off.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(cancelled.commit, None);
    assert!(cancelled.view.phrase_prefix.is_empty());

    // 开：第一次 Esc 只丢掉拼写，词留在组字里；第二次 Esc 才整体取消。
    let mut on = start(true);
    type_key(&mut on);
    pick(&mut on);
    assert_eq!(on.view().editing_text, "paobu");
    let kept = on.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(kept.commit, None);
    assert!(kept.handled);
    assert_eq!(kept.view.phrase_prefix, "海滩");
    assert!(kept.view.editing_text.is_empty());
    let ended = on.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(ended.commit, None);
    assert!(ended.view.phrase_prefix.is_empty());
}

#[test]
fn real_engine_escape_preserves_selection_history_and_followup_actions() {
    for action in [
        Action::Command(Command::Cancel),
        Action::Command(Command::Backspace),
        Action::SegmentBackspace,
        Action::Command(Command::CommitRaw),
        Action::Command(Command::CommitCandidate),
    ] {
        let directory = tempfile::tempdir().unwrap();
        let mut runtime = ai_answer_runtime(directory.path(), 5);
        rusqlite::Connection::open(
            directory
                .path()
                .join("dictionaries")
                .join(msime_engine::assets::MAIN_DICTIONARY),
        )
        .unwrap()
        .execute_batch(
            "CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER); \
            INSERT INTO tbl_1_h VALUES('hao','h','好',100);",
        )
        .unwrap();
        runtime.set_phrase_preedit(true);
        runtime.set_escape_keeps_selected_word(true);
        type_characters(&mut runtime, "nihao");
        runtime.set_caret(Some(2)).unwrap();
        let id = runtime
            .view()
            .candidates
            .iter()
            .find(|row| row.text == "你")
            .unwrap()
            .id;
        let selected = runtime.dispatch(Action::Select(id)).unwrap();
        assert_eq!(selected.commit, None);
        assert_eq!(selected.view.phrase_prefix, "你");
        assert_eq!(selected.view.editing_text, "hao");
        let kept = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
        assert!(kept.handled);
        assert_eq!(kept.commit, None);
        assert_eq!(kept.view.phrase_prefix, "你");
        assert!(kept.view.editing_text.is_empty());
        assert_eq!(runtime.phrase_selections.len(), 1);
        let restored = matches!(action, Action::Command(Command::Backspace));
        let committed = matches!(
            action,
            Action::Command(Command::CommitRaw | Command::CommitCandidate)
        );
        let result = runtime.dispatch(action).unwrap();
        assert!(result.handled);
        assert_eq!(result.commit.as_deref(), committed.then_some("你"));
        assert!(result.view.phrase_prefix.is_empty());
        assert_eq!(result.view.editing_text, if restored { "ni" } else { "" });
        assert!(runtime.phrase_selections.is_empty());
    }
}

#[test]
fn ai_context_keeps_the_recent_tail_on_a_character_boundary() {
    let mut runtime = runtime();
    runtime.focused = true;
    runtime.remember_commit("你好");
    runtime.remember_commit("世界");
    assert_eq!(runtime.ai_context, "你好世界");

    // Bounded at 1024 bytes, because query_candidates refuses anything
    // longer outright rather than trimming it.
    for _ in 0..400 {
        runtime.remember_commit("字");
    }
    assert!(runtime.ai_context.len() <= 1024);
    // The cut lands on a character boundary, so the context is still valid
    // UTF-8 and does not start with half a character.
    assert!(runtime.ai_context.is_char_boundary(0));
    assert!(std::str::from_utf8(runtime.ai_context.as_bytes()).is_ok());
    assert!(runtime.ai_context.ends_with('字'));
    // It is the tail that is kept, not the head.
    assert!(!runtime.ai_context.starts_with("你好"));
}

#[test]
fn ai_context_does_not_leak_between_clients() {
    let mut runtime = runtime();
    runtime.focused = true;
    runtime.remember_commit("上一个应用里的句子");
    assert!(!runtime.ai_context.is_empty());

    // A commit while unfocused is not context at all, and clears what was
    // there: the user has left.
    runtime.focused = false;
    runtime.remember_commit("anything");
    assert!(runtime.ai_context.is_empty());
}
// An engine that models the one thing the phrase rules turn on: a selection takes its reading off
// the front and leaves the rest, and the caret can sit somewhere other than the end.
//
// `Fixture` cannot express either - its `select` replaces the whole reading and its caret is always
// at the end - and a rule about what is left in front of the caret cannot be tested against an
// engine that has no such thing.
struct PhraseEngine {
    reading: String,
    caret: usize,
    /// How much of the reading each selection takes off the front, oldest first. A selection past
    /// the end of this list finishes the composition.
    consumes: Vec<usize>,
    words: Vec<String>,
    /// Published with nothing composed, as the Engine publishes `/` and `@` when their modes are on.
    idle_symbols: String,
    /// 非空时快照报告正在整句改字（`View::conversion`）；`MoveHome` 像真引擎一样先退出改字，把它清空。
    conversion: String,
}

impl PhraseEngine {
    fn new(consumes: Vec<usize>) -> Self {
        Self {
            reading: String::new(),
            caret: 0,
            consumes,
            words: vec!["海滩".into(), "跑步".into()],
            idle_symbols: String::new(),
            conversion: String::new(),
        }
    }
}

impl InputEngine for PhraseEngine {
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        Ok(EngineSnapshot {
            prediction: false,
            scheme: 0,
            nine_key: false,
            nine_key_spellings: Vec::new(),
            nine_key_reading: String::new(),
            nine_key_single_character: false,
            nine_key_strokes: String::new(),
            candidate_codes: Vec::new(),
            candidate_annotations: vec![String::new(); self.words.len()],
            candidate_sources: vec![0; self.words.len()],
            candidate_positions: vec![0; self.words.len()],
            candidate_corrected: vec![false; self.words.len()],
            candidate_answers_key: vec![true; self.words.len()],
            candidate_list_open: false,
            microsoft_shuangpin: false,
            shuangpin_profile: "xiaohe".into(),
            answered_by_pinyin_fallback: false,
            wubi_unique_four_code: false,
            local_mode: "none".into(),
            spelling_symbols: if self.reading.is_empty() {
                self.idle_symbols.clone()
            } else {
                String::new()
            },
            dedicated_english: false,
            preedit: self.reading.clone(),
            reading: String::new(),
            display_reading: String::new(),
            editing_text: self.reading.clone(),
            caret_position: self.caret.min(self.reading.len()),
            helpcode_trigger: None,
            segment_raw_boundaries: Vec::new(),
            conversion: self.conversion.clone(),
            candidates: if self.reading.is_empty() {
                Vec::new()
            } else {
                self.words.clone()
            },
            ..EngineSnapshot::default()
        })
    }
    fn character(&mut self, value: u8, _shift: bool) -> Result<EngineResult, RuntimeError> {
        self.reading.push(value as char);
        self.caret = self.reading.len();
        Ok(empty_result(true))
    }
    fn command(&mut self, command: Command) -> Result<EngineResult, RuntimeError> {
        match command {
            // 与真引擎的字母光标一致：每次移一个字符，到两端就停住（这里没有本地模式的前缀字母）。
            Command::MoveLeft => self.caret = self.caret.saturating_sub(1),
            Command::MoveRight => self.caret = (self.caret + 1).min(self.reading.len()),
            Command::MoveHome => {
                self.conversion.clear();
                self.caret = 0;
            }
            Command::MoveEnd => self.caret = self.reading.len(),
            Command::Backspace => {
                if self.caret > 0 {
                    self.reading.remove(self.caret - 1);
                    self.caret -= 1;
                }
            }
            _ => {
                // Like the real Engine, a key that ends a composition is not wanted when there is no reading to end.
                let composing = !self.reading.is_empty();
                self.reading.clear();
                self.caret = 0;
                return Ok(empty_result(composing));
            }
        }
        Ok(empty_result(true))
    }
    // The whole reading before the caret is one segment, so a segment Backspace takes all of it.
    fn segment_command(&mut self, command: SegmentCommand) -> Result<EngineResult, RuntimeError> {
        if !matches!(command, SegmentCommand::Backspace) || self.caret == 0 {
            return Ok(empty_result(!self.reading.is_empty()));
        }
        self.reading = self.reading.split_off(self.caret);
        self.caret = 0;
        Ok(empty_result(true))
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        let commit = self.words[index].clone();
        if self.consumes.is_empty() {
            self.reading.clear();
        } else {
            let consumed = self.consumes.remove(0).min(self.reading.len());
            self.reading = self.reading.split_off(consumed);
        }
        self.caret = self.reading.len();
        Ok(EngineResult {
            handled: true,
            has_commit: true,
            commit,
            diagnostic: String::new(),
        })
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        // Like the real Engine, there is nothing to finish without a reading.
        if self.reading.is_empty() {
            return Ok(empty_result(false));
        }
        self.select(index)
    }
    // Every mark is one without a Chinese form, such as `/`.
    fn punctuation(&mut self, _value: u8) -> Result<EngineResult, RuntimeError> {
        Ok(empty_result(false))
    }
    fn select_edge(
        &mut self,
        index: usize,
        _edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        self.select(index)
    }
}

// A held piece over an emptied reading is a composition: `/` ends it as a mark on every route instead of opening a mode behind it, and a host that reads the View's symbols (Harmony) sees none to compose or pick with.
#[test]
fn a_mode_symbol_behind_a_held_phrase_ends_the_phrase() {
    let emptied = || {
        let mut runtime = phrase_runtime("haitanpaobu", vec![6]);
        runtime.engine.idle_symbols = "/@".into();
        let id = runtime.view().candidates[0].id;
        runtime.dispatch(Action::Select(id)).unwrap();
        let kept = runtime.dispatch(Action::SegmentBackspace).unwrap();
        assert_eq!(kept.view.phrase_prefix, "海滩");
        assert!(kept.view.editing_text.is_empty());
        assert!(kept.view.spelling_symbols.is_empty());
        runtime
    };
    for action in [
        Action::Character {
            value: b'/',
            shift: false,
        },
        Action::Punctuation(b'/'),
        Action::PunctuationAscii(b'/'),
    ] {
        let mut runtime = emptied();
        let ended = runtime.dispatch(action).unwrap();
        assert!(ended.handled);
        assert_eq!(ended.commit.as_deref(), Some("海滩/"));
        assert!(ended.view.phrase_prefix.is_empty());
        assert!(ended.view.editing_text.is_empty());
        assert_eq!(ended.view.spelling_symbols, "/@");
    }
}

// The reading is typed rather than seeded: taking focus cancels the composition, so an engine that
// started with one would lose it before the first key of the test.
fn phrase_runtime(reading: &str, consumes: Vec<usize>) -> Runtime<PhraseEngine> {
    let mut runtime = Runtime::new(PhraseEngine::new(consumes), 5).unwrap();
    runtime.set_phrase_preedit(true);
    runtime.focus(true).unwrap();
    for byte in reading.bytes() {
        runtime
            .dispatch(Action::Character {
                value: byte,
                shift: false,
            })
            .unwrap();
    }
    runtime
}

/// `navigation.left_right`：首选上 ← 编辑输入串，→ 先把光标送回输入串末尾、到了末尾才选下一个；高亮不在首选时左右键只移动候选，与 ↑/↓ 走同一段代码。关着时两个键都还是普通光标命令。
#[test]
fn left_right_edits_only_on_the_first_candidate() {
    let highlighted = |view: &View| {
        view.candidates
            .iter()
            .find(|candidate| candidate.highlighted)
            .map(|candidate| candidate.text.clone())
    };
    // 每页两个，第三个候选是第二页的第一个，但不是首选。
    let mut engine = PhraseEngine::new(Vec::new());
    engine.words = vec!["你好吗".into(), "你好".into(), "妮好吗".into()];
    let mut runtime = Runtime::new(engine, 2).unwrap();
    runtime.focus(true).unwrap();
    for value in *b"nihaoma" {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
    let mut press = |action: Action| runtime.dispatch(action).unwrap().view;

    // 关着时右键在输入串末尾什么也不做，高亮留在首选。
    let closed = press(Action::Command(Command::MoveRight));
    assert_eq!(closed.caret_position, 7);
    assert_eq!(highlighted(&closed).as_deref(), Some("你好吗"));

    runtime.set_left_right_navigation(true);
    let mut press = |action: Action| runtime.dispatch(action).unwrap().view;

    // 首选、光标在末尾：← 是修改输入串。
    let edited = press(Action::Command(Command::MoveLeft));
    assert_eq!(edited.caret_position, 6);
    assert_eq!(highlighted(&edited).as_deref(), Some("你好吗"));

    // 首选、光标不在末尾：→ 先把光标送回末尾，不选候选。
    let restored = press(Action::Command(Command::MoveRight));
    assert_eq!(restored.caret_position, 7);
    assert_eq!(highlighted(&restored).as_deref(), Some("你好吗"));

    // 首选、光标在末尾：→ 选下一个。
    let next = press(Action::Command(Command::MoveRight));
    assert_eq!(next.caret_position, 7);
    assert_eq!(highlighted(&next).as_deref(), Some("你好"));
    assert_eq!(next.editing_text, "nihaoma");

    // 不在首选：← 回到上一个候选，不动输入串。
    let back = press(Action::Command(Command::MoveLeft));
    assert_eq!(back.caret_position, 7);
    assert_eq!(highlighted(&back).as_deref(), Some("你好吗"));

    // 光标不在末尾时用 ↓ 离开首选，左右键也只移动候选。
    press(Action::Command(Command::MoveLeft));
    let down = press(Action::NextCandidate);
    assert_eq!(down.caret_position, 6);
    assert_eq!(highlighted(&down).as_deref(), Some("你好"));
    let right = press(Action::Command(Command::MoveRight));
    assert_eq!(right.caret_position, 6);
    assert_eq!(highlighted(&right).as_deref(), Some("妮好吗"));

    // 第二页的第一个不是首选：← 翻回上一页的最后一个，而不是编辑输入串。
    let left = press(Action::Command(Command::MoveLeft));
    assert_eq!(left.caret_position, 6);
    assert_eq!(highlighted(&left).as_deref(), Some("你好"));
    let first = press(Action::Command(Command::MoveLeft));
    assert_eq!(first.caret_position, 6);
    assert_eq!(highlighted(&first).as_deref(), Some("你好吗"));

    // 回到首选后 ← 又是编辑输入串，到了开头就停住，不再移高亮。
    press(Action::Command(Command::MoveHome));
    let home = press(Action::Command(Command::MoveLeft));
    assert_eq!(home.caret_position, 0);
    assert_eq!(highlighted(&home).as_deref(), Some("你好吗"));
}

/// 竖排候选窗里左右键与候选的排列方向垂直：`navigation.left_right` 开着也只编辑输入串，高亮交给 ↑/↓。
#[test]
fn vertical_candidates_leave_left_right_to_the_input_string() {
    let highlighted = |view: &View| {
        view.candidates
            .iter()
            .position(|candidate| candidate.highlighted)
    };
    let mut runtime = phrase_runtime("nihaoma", Vec::new());
    runtime.set_left_right_navigation(true);
    runtime.set_vertical_candidates(true);

    // 首选、光标在末尾：→ 不选下一个。
    let right = runtime
        .dispatch(Action::Command(Command::MoveRight))
        .unwrap()
        .view;
    assert_eq!(right.caret_position, 7);
    assert_eq!(highlighted(&right), Some(0));

    // 不在首选：← 仍是编辑输入串，高亮不动。
    runtime.dispatch(Action::NextCandidate).unwrap();
    let left = runtime
        .dispatch(Action::Command(Command::MoveLeft))
        .unwrap()
        .view;
    assert_eq!(left.caret_position, 6);
    assert_eq!(highlighted(&left), Some(1));

    // 换回横排，同一个位置上 ← 回到上一个候选，光标不动。
    runtime.set_vertical_candidates(false);
    let horizontal = runtime
        .dispatch(Action::Command(Command::MoveLeft))
        .unwrap()
        .view;
    assert_eq!(horizontal.caret_position, 6);
    assert_eq!(highlighted(&horizontal), Some(0));
}

/// Home 键分两段：高亮不在首选时先回到首选，光标不动；已经在首选时才把光标移到输入串开头。
#[test]
fn home_key_returns_to_the_first_candidate_before_it_moves_the_caret() {
    let highlighted = |view: &View| {
        view.candidates
            .iter()
            .position(|candidate| candidate.highlighted)
    };
    let mut runtime = phrase_runtime("nihaoma", Vec::new());
    runtime.dispatch(Action::NextCandidate).unwrap();

    let first = runtime.dispatch(Action::FirstCandidateOrHome).unwrap().view;
    assert_eq!(highlighted(&first), Some(0));
    assert_eq!(first.caret_position, 7);

    let home = runtime.dispatch(Action::FirstCandidateOrHome).unwrap().view;
    assert_eq!(highlighted(&home), Some(0));
    assert_eq!(home.caret_position, 0);

    // 日文转换用的 FirstCandidate 不分段：高亮已在首选时光标也不动。
    runtime.dispatch(Action::Command(Command::MoveEnd)).unwrap();
    let plain = runtime.dispatch(Action::FirstCandidate).unwrap().view;
    assert_eq!(plain.caret_position, 7);
}

/// 整句改字时 Home 只回到首选：刚进改字时高亮就在首选，发 `MoveHome` 会让引擎退出改字、丢掉钉住的段。
#[test]
fn home_key_keeps_sentence_conversion() {
    let mut engine = PhraseEngine::new(Vec::new());
    engine.conversion = "你好吗".into();
    let mut runtime = Runtime::new(engine, 5).unwrap();
    runtime.focus(true).unwrap();
    for value in *b"nihaoma" {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }

    let home = runtime.dispatch(Action::FirstCandidateOrHome).unwrap().view;
    assert_eq!(home.conversion, "你好吗");
    assert_eq!(home.caret_position, 7);
    assert!(home.candidates[0].highlighted);
}

#[test]
fn taking_focus_discards_held_phrase_even_if_refresh_fails() {
    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: vec!["海滩".into()],
            remaining_after_select: Some("paobu".into()),
            ..Fixture::default()
        },
        5,
    )
    .unwrap();
    runtime.set_phrase_preedit(true);
    runtime.focus(true).unwrap();
    for value in *b"haitanpaobu" {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
    let selected = runtime.view().candidates[0].id;
    let held = runtime.dispatch(Action::Select(selected)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩");
    assert_eq!(runtime.phrase_selections.len(), 1);
    runtime.engine.snapshot_fails = true;

    assert!(runtime.focus(true).is_err());

    assert!(runtime.phrase_prefix.is_empty());
    assert!(runtime.phrase_selections.is_empty());
    runtime.engine.snapshot_fails = false;
    assert!(runtime.focus(true).unwrap().commit.is_none());
}

// A Ctrl+Backspace that empties the reading does not end the phrase: the chosen piece stays in the composition with its selection, as the reference's `keep_creating_word_after_empty_raw` keeps it (MSIME-Windows server/src/ipc/event_listener.cpp, pinned by `ShouldRetreatCreatingWordSelection(true, false, true, 0, 0, 1)` and `ShouldDropCreatingWordSegment(true, false, true, 0, 1)` in test_input_key_policy.cpp). Every follow-up key then acts on that phrase.
#[test]
fn a_segment_backspace_that_empties_the_reading_keeps_the_phrase() {
    let emptied = || {
        let mut runtime = phrase_runtime("haitanpaobu", vec![6]);
        let id = runtime.view().candidates[0].id;
        let held = runtime.dispatch(Action::Select(id)).unwrap();
        assert_eq!(held.view.phrase_prefix, "海滩");
        assert_eq!(held.view.editing_text, "paobu");
        let kept = runtime.dispatch(Action::SegmentBackspace).unwrap();
        assert_eq!(kept.commit, None);
        assert!(kept.handled);
        assert_eq!(kept.view.phrase_prefix, "海滩");
        assert!(kept.view.editing_text.is_empty());
        runtime
    };

    // Backspace takes the selection back: the reading it consumed returns.
    let mut runtime = emptied();
    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(back.commit, None);
    assert!(back.view.phrase_prefix.is_empty());
    assert_eq!(back.view.editing_text, "haitan");

    // A second Ctrl+Backspace deletes the chosen piece, which ends the composition with nothing sent.
    let mut runtime = emptied();
    let dropped = runtime.dispatch(Action::SegmentBackspace).unwrap();
    assert_eq!(dropped.commit, None);
    assert!(dropped.handled);
    assert!(dropped.view.phrase_prefix.is_empty());
    assert!(dropped.view.editing_text.is_empty());

    // Enter sends the phrase, and the key does not also reach the application.
    let mut runtime = emptied();
    let committed = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(committed.commit.as_deref(), Some("海滩"));
    assert!(committed.handled);
    assert!(committed.view.phrase_prefix.is_empty());

    // Escape throws it away.
    let mut runtime = emptied();
    let cancelled = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(cancelled.commit, None);
    assert!(cancelled.handled);
    assert!(cancelled.view.phrase_prefix.is_empty());

    // Leaving the client still sends the phrase.
    let mut runtime = emptied();
    let blurred = runtime.focus(false).unwrap();
    assert_eq!(blurred.commit.as_deref(), Some("海滩"));
}

// Going back into a phrase that is half chosen.
//
// The reference has two rules for it, both in `input_key_policy.h`, and this host had neither: the
// piece the user picked could only be finished or thrown away whole. Picking the wrong word for the
// first half of a phrase is ordinary, and the way out of it was to cancel the composition and type
// the whole thing again.
#[test]
fn the_last_selection_of_a_phrase_can_be_taken_back() {
    // Backspace on the last character of the reading: the selection comes back instead of the
    // composition ending. The reading it consumed is what is on screen afterwards, so the user can
    // pick a different word for it.
    let mut runtime = phrase_runtime("haitanp", vec![6]);
    let id = runtime.view().candidates[0].id;
    let held = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩");
    assert_eq!(held.view.editing_text, "p");

    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(back.commit, None);
    assert!(back.view.phrase_prefix.is_empty());
    assert_eq!(back.view.editing_text, "haitan");
    assert!(!back.view.candidates.is_empty());

    // And it is a stack: only the newest selection comes back, the ones before it stay.
    let mut runtime = phrase_runtime("haitanpaobux", vec![6, 5]);
    let first = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(first)).unwrap();
    let second = runtime.view().candidates[1].id;
    let held = runtime.dispatch(Action::Select(second)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩跑步");
    assert_eq!(held.view.editing_text, "x");
    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(back.view.phrase_prefix, "海滩");
    assert_eq!(back.view.editing_text, "paobu");

    // With more than one character left the key is an ordinary Backspace: the user is editing the
    // reading, not leaving it.
    let mut runtime = phrase_runtime("haitanpa", vec![6]);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();
    let edited = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(edited.view.phrase_prefix, "海滩");
    assert_eq!(edited.view.editing_text, "p");

    // Nothing was ever selected, so there is nothing to go back to and Backspace stays Backspace.
    let mut runtime = phrase_runtime("p", Vec::new());
    let plain = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert!(plain.view.editing_text.is_empty());
    assert!(plain.view.phrase_prefix.is_empty());
}

// Ctrl+Backspace with nothing before the caret deletes the selection itself, and unlike Backspace
// it does not hand the reading back: the user asked to remove that piece of the phrase, not to
// spell it again (the reference's PRD R3).
#[test]
fn a_segment_backspace_with_nothing_before_the_caret_drops_the_selection() {
    let mut runtime = phrase_runtime("haitanpaobu", vec![6]);
    let id = runtime.view().candidates[0].id;
    let held = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩");
    assert_eq!(held.view.editing_text, "paobu");

    runtime
        .dispatch(Action::Command(Command::MoveHome))
        .unwrap();
    let dropped = runtime.dispatch(Action::SegmentBackspace).unwrap();
    assert_eq!(dropped.commit, None);
    assert!(dropped.view.phrase_prefix.is_empty());
    // The reading it consumed is gone for good; what the user typed after it is untouched.
    assert_eq!(dropped.view.editing_text, "paobu");

    // With the caret anywhere else the key is the ordinary segment Backspace and reaches the
    // Engine, which owns the unit boundaries.
    let mut runtime = phrase_runtime("haitanpaobu", vec![6]);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();
    let edited = runtime.dispatch(Action::SegmentBackspace).unwrap();
    assert_eq!(edited.view.phrase_prefix, "海滩");
}

#[test]
fn enabling_phrase_preedit_again_preserves_selection_retreat() {
    let mut runtime = phrase_runtime("haitanp", vec![6]);
    let id = runtime.view().candidates[0].id;
    let held = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩");
    assert_eq!(held.view.editing_text, "p");

    assert_eq!(runtime.set_phrase_preedit(true), None);
    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(back.commit, None);
    assert!(back.view.phrase_prefix.is_empty());
    assert_eq!(back.view.editing_text, "haitan");
}

#[test]
fn enabling_phrase_preedit_again_preserves_phrase_after_segment_backspace() {
    let mut runtime = phrase_runtime("haitanpaobu", vec![6]);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();

    assert_eq!(runtime.set_phrase_preedit(true), None);
    let kept = runtime.dispatch(Action::SegmentBackspace).unwrap();
    assert_eq!(kept.commit, None);
    assert_eq!(kept.view.phrase_prefix, "海滩");
    assert!(kept.view.editing_text.is_empty());

    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(back.commit, None);
    assert!(back.view.phrase_prefix.is_empty());
    assert_eq!(back.view.editing_text, "haitan");
}

#[test]
fn toggling_phrase_preedit_flushes_each_selection_only_once() {
    let mut runtime = phrase_runtime("haitanp", vec![6]);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();

    assert_eq!(runtime.set_phrase_preedit(false).as_deref(), Some("海滩"));
    assert_eq!(runtime.set_phrase_preedit(false), None);
    assert_eq!(runtime.set_phrase_preedit(true), None);
    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(back.commit, None);
    assert!(back.view.phrase_prefix.is_empty());
    assert!(back.view.editing_text.is_empty());
}

#[test]
fn backspace_can_keep_every_selected_piece_until_spelling_is_deleted() {
    let mut runtime = phrase_runtime("woshi", vec![2]);
    runtime.engine.words = vec!["我".into()];
    runtime.refresh().unwrap();
    runtime.set_backspace_reverts_selection(false);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();
    for expected in ["sh", "s"] {
        let edited = runtime
            .dispatch(Action::Command(Command::Backspace))
            .unwrap();
        assert_eq!(edited.view.phrase_prefix, "我");
        assert_eq!(edited.view.editing_text, expected);
        assert_eq!(edited.commit, None);
        assert_eq!(runtime.facts.retracted, None);
    }
    let ended = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(ended.commit.as_deref(), Some("我"));
    assert!(ended.handled);
    assert!(ended.view.phrase_prefix.is_empty());
    assert!(ended.view.editing_text.is_empty());
    let next = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(next.commit, None);
    assert!(runtime.phrase_selections.is_empty());

    let mut runtime = phrase_runtime("haitanpaobux", vec![6, 5]);
    runtime.set_backspace_reverts_selection(false);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();
    let id = runtime.view().candidates[1].id;
    runtime.dispatch(Action::Select(id)).unwrap();
    let ended = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(ended.commit.as_deref(), Some("海滩跑步"));
    assert!(ended.view.phrase_prefix.is_empty());
}

#[test]
fn backspace_selection_preference_changes_live_without_losing_history() {
    let mut runtime = phrase_runtime("haitanpa", vec![6]);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();
    runtime.set_backspace_reverts_selection(false);
    let edited = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(edited.view.phrase_prefix, "海滩");
    assert_eq!(edited.view.editing_text, "p");
    runtime.set_backspace_reverts_selection(true);
    let restored = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert!(restored.view.phrase_prefix.is_empty());
    assert_eq!(restored.view.editing_text, "haitan");
    assert_eq!(restored.commit, None);
}

#[test]
fn disabling_selection_retreat_keeps_cancel_and_segment_delete_rules() {
    for cancel in [false, true] {
        let mut runtime = phrase_runtime("haitanpaobu", vec![6]);
        runtime.set_backspace_reverts_selection(false);
        let id = runtime.view().candidates[0].id;
        runtime.dispatch(Action::Select(id)).unwrap();
        let ended = if cancel {
            runtime.dispatch(Action::Command(Command::Cancel)).unwrap()
        } else {
            runtime.dispatch(Action::SegmentBackspace).unwrap();
            runtime.dispatch(Action::SegmentBackspace).unwrap()
        };
        assert!(ended.handled);
        assert_eq!(ended.commit, None);
        assert!(ended.view.phrase_prefix.is_empty());
        assert!(ended.view.editing_text.is_empty());
    }
}

fn type_key(runtime: &mut Runtime<Fixture>) -> Transition {
    runtime
        .dispatch(Action::Character {
            value: b'a',
            shift: false,
        })
        .unwrap()
}

#[test]
fn candidate_codes_follow_candidates_in_page_and_complete_snapshots() {
    let mut runtime = Runtime::new(
        Fixture {
            scheme: 2,
            dedicated_english: false,
            key_grid: None,
            nine_key_spellings: Vec::new(),
            local_mode: "none".into(),
            words: vec!["甲".into(), "乙".into()],
            codes: vec!["ab".into(), "ac".into()],
            text: String::new(),
            snapshot_fails: false,
            balanced_openings: Vec::new(),
            cache_resets: 0,
            context_resets: 0,
            withheld: Vec::new(),
            sources: Vec::new(),
            remaining_after_select: None,
            positions: Vec::new(),
            contests: Vec::new(),
            static_evidence: Vec::new(),
            reading: String::new(),
            spelling_symbols: String::new(),
            microsoft_shuangpin: false,
            first_page_rows: 0,
            grid_limit: 0,
            multilingual_conversion: None,
            edge_commits: None,
            grid_helpcode_constrained: false,
        },
        2,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    let page = type_key(&mut runtime).view;
    assert_eq!(page.candidates[0].code, "ab");
    assert_eq!(page.candidates[1].code, "ac");
    let snapshot = runtime.all_candidates();
    assert_eq!(snapshot.candidates[0].code, "ab");
    assert_eq!(snapshot.candidates[1].code, "ac");
    assert!(snapshot.reading.is_empty());
    let serialized = serde_json::to_value(snapshot).unwrap();
    assert_eq!(serialized["candidates"][1]["code"], "ac");
    assert_eq!(serialized["reading"], "");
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
}

#[test]
fn online_provider_worker_rejects_zero_capacity_and_shutdowns_idle() {
    assert!(OnlineProviderWorker::spawn(0, |_| None).is_err());
    let worker = OnlineProviderWorker::spawn(1, |_| None).unwrap();
    worker.shutdown();
}
#[test]
fn replacement_requires_verified_idle_and_preserves_session_focus() {
    let mut active = runtime();
    active.focus(true).unwrap();
    let old = type_key(&mut active).view;
    assert!(matches!(
        active.replace_engine(runtime().engine, 2),
        Err(RuntimeError::CompositionActive)
    ));
    assert_eq!(active.view().editing_text, old.editing_text);
    active.dispatch(Action::Command(Command::Cancel)).unwrap();
    active.replace_engine(runtime().engine, 2).unwrap();
    let updated = type_key(&mut active).view;
    assert_eq!(updated.session, old.session);
    assert!(updated.focused && updated.generation > old.generation);
    assert_eq!(updated.candidates.len(), 2);
    assert!(matches!(
        active.dispatch(Action::Select(old.candidates[0].id)),
        Err(RuntimeError::StaleCandidate)
    ));
    active.engine.snapshot_fails = true;
    assert!(active.refresh().is_err());
    assert!(active.view().editing_text.is_empty());
    assert!(
        !active.is_idle(),
        "missing snapshot is not proof of idle Engine"
    );
    assert!(matches!(
        active.replace_engine(runtime().engine, 2),
        Err(RuntimeError::CompositionActive)
    ));
}

#[test]
fn touch_layout_changes_atomically_with_engine_replacement() {
    let mut active = runtime();
    assert_eq!(
        active.view().touch_keyboard_layout,
        TouchKeyboardLayout::TwentySixKey
    );
    active.focus(true).unwrap();
    type_key(&mut active);
    assert!(matches!(
        active.replace_engine_with_touch_layout(runtime().engine, 2, TouchKeyboardLayout::NineKey),
        Err(RuntimeError::CompositionActive)
    ));
    assert_eq!(
        active.view().touch_keyboard_layout,
        TouchKeyboardLayout::TwentySixKey
    );
    active.dispatch(Action::Command(Command::Cancel)).unwrap();
    active
        .replace_engine_with_touch_layout(runtime().engine, 2, TouchKeyboardLayout::NineKey)
        .unwrap();
    assert_eq!(
        active.view().touch_keyboard_layout,
        TouchKeyboardLayout::NineKey
    );
    active
        .replace_engine_with_touch_layout(runtime().engine, 2, TouchKeyboardLayout::Handwriting)
        .unwrap();
    assert_eq!(
        active.view().touch_keyboard_layout,
        TouchKeyboardLayout::Handwriting
    );
}

#[test]
fn online_candidate_changes_keep_only_existing_glosses() {
    for source in [0, 1] {
        for batch in [false, true] {
            for owned in [false, true] {
                let directory = tempfile::tempdir().unwrap();
                let session =
                    msime_engine::host::Session::new(&real_engine_options(directory.path()))
                        .unwrap();
                let mut runtime = Runtime::new(session, 5).unwrap();
                runtime.focus(true).unwrap();
                type_characters(&mut runtime, "ni");
                let query = runtime.online_query().unwrap().unwrap();
                assert!(runtime
                    .apply_online_candidate(&query, "合成 AI", 1)
                    .unwrap());
                let query = runtime.online_query().unwrap().unwrap();
                assert!(runtime.apply_online_candidate(&query, "合成云", 0).unwrap());
                let before = runtime.view();
                let retained = if source == 0 {
                    "合成 AI"
                } else {
                    "合成云"
                };
                let removed = if source == 0 {
                    "合成云"
                } else {
                    "合成 AI"
                };
                assert!(runtime.apply_translations(
                    before.generation,
                    [
                        ("合成 AI".into(), "ai-gloss".into()),
                        ("合成云".into(), "cloud-gloss".into()),
                        ("合成新".into(), "unrequested-gloss".into()),
                    ]
                ));
                let mut query = runtime.online_query().unwrap().unwrap();
                query.ai_assistant = Some(
                    serde_json::from_value(json!({"enabled": true, "candidate_limit": 1})).unwrap(),
                );
                let applied = match (batch, owned) {
                    (false, false) => runtime.apply_online_candidate(&query, "合成新", source),
                    (false, true) => runtime.apply_online_candidate_owned(query, "合成新", source),
                    (true, false) => {
                        runtime.apply_online_candidates(&query, &["合成新".into()], source)
                    }
                    (true, true) => {
                        runtime.apply_online_candidates_owned(query, &["合成新".into()], source)
                    }
                };
                assert!(
                    applied.unwrap(),
                    "source={source} batch={batch} owned={owned}"
                );
                let after = runtime.view();
                assert!(after.generation > before.generation);
                assert!(
                    after
                        .candidates
                        .iter()
                        .any(|row| row.text == retained && row.translation.is_some()),
                    "新在线候选不能清空仍在列表中的译文"
                );
                assert!(after
                    .candidates
                    .iter()
                    .any(|row| row.text == "合成新" && row.translation.is_none()));
                assert!(!runtime.translations.contains_key(removed));
                assert!(!runtime.translations.contains_key("合成新"));
                assert!(!runtime
                    .apply_translations(before.generation, [(retained.into(), "stale".into())]));
                assert!(matches!(
                    runtime.dispatch(Action::Select(before.candidates[0].id)),
                    Err(RuntimeError::StaleCandidate)
                ));
                runtime.clear_online_candidates(source).unwrap();
                assert!(runtime
                    .view()
                    .candidates
                    .iter()
                    .any(|row| row.text == retained && row.translation.is_some()));
                runtime
                    .dispatch(Action::Character {
                        value: b'h',
                        shift: false,
                    })
                    .unwrap();
                assert!(runtime.translations.is_empty());
            }
        }
    }
}

#[test]
fn online_gloss_retention_drops_everything_when_refresh_fails() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let view = type_key(&mut runtime).view;
    assert!(runtime.apply_translations(view.generation, [("candidate-0".into(), "gloss".into())]));
    runtime.engine.snapshot_fails = true;
    assert!(runtime.refresh_online_candidates().is_err());
    assert!(runtime.translations.is_empty());
}

#[test]
fn translations_are_generation_scoped_and_exposed_on_candidates() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let view = type_key(&mut runtime).view;
    assert!(
        !runtime.apply_translations(view.generation - 1, [("candidate-0".into(), "old".into())])
    );
    assert!(runtime.apply_translations(
        view.generation,
        [("candidate-0".into(), "translated".into())]
    ));
    assert_eq!(
        runtime.view().candidates[0].translation.as_deref(),
        Some("translated")
    );
    assert!(runtime.apply_translations(
        view.generation,
        [("candidate-1".into(), "second-gloss".into())]
    ));
    assert_eq!(
        runtime.view().candidates[0].translation.as_deref(),
        Some("translated"),
        "同代次部分回包不能清掉未回答词条的释义"
    );
    assert!(runtime.apply_translations(
        view.generation,
        [("candidate-0".into(), "updated-gloss".into())]
    ));
    assert_eq!(
        runtime.view().candidates[0].translation.as_deref(),
        Some("updated-gloss")
    );
    assert_eq!(
        runtime.view().candidates[1].translation.as_deref(),
        Some("second-gloss")
    );
    assert!(!runtime.apply_translations(view.generation - 1, []));
    assert!(runtime.view().candidates[0].translation.is_some());
    assert!(runtime.apply_translations(view.generation, []));
    assert!(runtime
        .view()
        .candidates
        .iter()
        .all(|candidate| candidate.translation.is_none()));
    assert!(runtime.apply_translations(
        view.generation,
        [("candidate-0".into(), "after-clear".into())]
    ));
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(runtime
        .view()
        .candidates
        .iter()
        .all(|candidate| candidate.translation.is_none()));
}

#[test]
fn special_source_rows_do_not_inherit_a_translation_for_the_same_text() {
    for source in [6, 7, 13, 14] {
        let mut runtime = runtime();
        runtime.engine.words = vec!["相同".into(), "相同".into()];
        runtime.engine.sources = vec![0, source];
        runtime.focus(true).unwrap();
        let view = type_key(&mut runtime).view;
        assert!(runtime.apply_translations(view.generation, [("相同".into(), "meaning".into())]));
        let rows = runtime.view().candidates;
        assert_eq!(rows[0].translation.as_deref(), Some("meaning"));
        assert_eq!(rows[1].translation, None, "source {source}");
    }
}

#[test]
fn translation_merges_do_not_accumulate_non_candidates() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let view = type_key(&mut runtime).view;
    for (text, gloss, unrelated) in [
        ("candidate-0", "first", "not-requested-0"),
        ("candidate-1", "second", "not-requested-1"),
    ] {
        assert!(runtime.apply_translations(
            view.generation,
            [
                (text.into(), gloss.into()),
                (unrelated.into(), "unused".into())
            ]
        ));
    }
    assert_eq!(
        runtime.view().candidates[0].translation.as_deref(),
        Some("first")
    );
    assert_eq!(
        runtime.view().candidates[1].translation.as_deref(),
        Some("second")
    );
    assert_eq!(
        runtime.translations.len(),
        2,
        "同代次合并不能积累请求外词条"
    );
}

#[test]
fn replacement_snapshot_failure_keeps_the_original_engine() {
    let mut active = runtime();
    active.focus(true).unwrap();
    let generation = active.view().generation;
    let mut replacement = runtime().engine;
    replacement.snapshot_fails = true;
    assert!(active.replace_engine(replacement, 2).is_err());
    assert_eq!(active.view().generation, generation);
    assert_eq!(type_key(&mut active).view.candidates.len(), 5);
}

#[test]
fn paging_and_selection_use_global_engine_indices() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let page = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(page.page, 1);
    assert_eq!(page.page_count, 3);
    assert_eq!(page.candidates[0].annotation, "(5)");
    assert_eq!(page.candidates[0].text, "candidate-5");
    let result = runtime
        .dispatch(Action::Select(page.candidates[2].id))
        .unwrap();
    assert_eq!(result.commit.as_deref(), Some("candidate-7"));
    assert!(result.view.candidates.is_empty());
}

#[test]
fn complete_candidate_snapshot_is_on_demand_and_preserves_global_identity() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let page = type_key(&mut runtime).view;
    assert_eq!(page.candidates.len(), 5);
    assert!(runtime.apply_translations(
        page.generation,
        [("candidate-10".into(), "translated".into())]
    ));

    let snapshot = runtime.all_candidates();
    assert_eq!(snapshot.session, page.session);
    assert_eq!(snapshot.generation, page.generation);
    assert_eq!(snapshot.preedit, "a");
    assert_eq!(snapshot.candidates.len(), 12);
    assert_eq!(snapshot.candidates[10].id.index, 10);
    assert_eq!(snapshot.candidates[10].annotation, "(10)");
    assert_eq!(snapshot.candidates[10].source, 0);
    assert_eq!(snapshot.candidates[10].fixed_position, 0);
    assert_eq!(
        snapshot.candidates[10].translation.as_deref(),
        Some("translated")
    );
    assert!(snapshot.candidates[0].highlighted);
}

#[test]
fn expanded_panel_selection_accepts_only_any_candidate_from_current_generation() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let page = type_key(&mut runtime).view;
    let outside_page = runtime.all_candidates().candidates[10].id;
    let generation = page.generation;

    assert!(matches!(
        runtime.dispatch(Action::Select(outside_page)),
        Err(RuntimeError::StaleCandidate)
    ));
    for invalid in [
        CandidateId {
            session: outside_page.session + 1,
            ..outside_page
        },
        CandidateId {
            generation: outside_page.generation + 1,
            ..outside_page
        },
        CandidateId {
            index: 12,
            ..outside_page
        },
    ] {
        assert!(matches!(
            runtime.dispatch(Action::SelectAnyCandidate(invalid)),
            Err(RuntimeError::StaleCandidate)
        ));
        assert_eq!(runtime.view().generation, generation);
    }

    let selected = runtime
        .dispatch(Action::SelectAnyCandidate(outside_page))
        .unwrap();
    assert_eq!(selected.commit.as_deref(), Some("candidate-10"));
    assert!(selected.view.candidates.is_empty());
}

#[test]
fn candidate_list_edges_reach_the_ends_of_the_whole_list() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let highlighted = |view: &View| {
        view.candidates
            .iter()
            .find(|candidate| candidate.highlighted)
            .unwrap()
            .text
            .clone()
    };

    // From the second page, Home goes back to the very first candidate and takes the page with it -
    // the reference answers its Home with SetSelection(0), which readjusts the page. Stopping at the
    // top of the page the user is already looking at is a keystroke that changes almost nothing.
    runtime.dispatch(Action::NextPage).unwrap();
    let first = runtime.dispatch(Action::FirstCandidate).unwrap().view;
    assert_eq!(highlighted(&first), "candidate-0");
    assert_eq!(first.page, 0);

    // End reaches the last candidate there is, page and all. The fixture holds twelve at a page of
    // five, so that is the third page rather than the end of the first.
    let last = runtime.dispatch(Action::LastCandidate).unwrap().view;
    assert_eq!(highlighted(&last), "candidate-11");
    assert_eq!(last.page, 2);
    assert_eq!(last.page_count, 3);

    // Pressing it again stays put rather than walking further.
    let again = runtime.dispatch(Action::LastCandidate).unwrap().view;
    assert_eq!(highlighted(&again), "candidate-11");
}

// The Engine caps what it returns to a short query and hands the rest over when asked. End has to
// ask, or it lands on the last candidate that happened to be cached - and a second press would then
// move further, which is not what an End key does.
#[test]
fn the_last_candidate_is_the_last_one_the_engine_has() {
    let mut runtime = withholding_runtime(5, 4, 5);
    runtime.focus(true).unwrap();
    let page = type_key(&mut runtime).view;
    assert_eq!(page.page_count, 1);

    let last = runtime.dispatch(Action::LastCandidate).unwrap().view;
    assert_eq!(last.page_count, 2);
    assert_eq!(
        last.candidates
            .iter()
            .find(|candidate| candidate.highlighted)
            .unwrap()
            .text,
        "candidate-8"
    );
}

#[test]
fn edge_selection_checks_identity_and_routes_global_index() {
    for edge in [CandidateEdge::FirstHan, CandidateEdge::LastHan] {
        let mut active = runtime();
        active.focus(true).unwrap();
        let first = type_key(&mut active).view.candidates[0].id;
        let page = active.dispatch(Action::NextPage).unwrap().view;
        let id = page.candidates[1].id;
        assert_eq!(id.index, 6);
        let generation = active.view().generation;
        for invalid in [
            first,
            CandidateId {
                session: id.session + 1,
                ..id
            },
            CandidateId { index: 0, ..id },
            CandidateId { index: 10, ..id },
        ] {
            assert!(matches!(
                active.dispatch(Action::SelectEdge(invalid, edge)),
                Err(RuntimeError::StaleCandidate)
            ));
            assert_eq!(active.view().generation, generation);
        }
        let selected = active.dispatch(Action::SelectEdge(id, edge)).unwrap();
        assert_eq!(
            selected.commit.as_deref(),
            Some(match edge {
                CandidateEdge::FirstHan => "candidate-6-first",
                CandidateEdge::LastHan => "candidate-6-last",
            })
        );
        assert!(selected.view.editing_text.is_empty());
    }
}

#[test]
fn punctuation_finishes_highlighted_candidate_and_remaining_segments() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime.dispatch(Action::NextPage).unwrap();
    let result = runtime
        .dispatch(Action::Character {
            value: b',',
            shift: false,
        })
        .unwrap();
    assert_eq!(
        result.commit.as_deref(),
        Some("candidate-5-remaining-segments，")
    );
    assert!(result.handled && result.view.editing_text.is_empty());
}

#[test]
fn ascii_punctuation_finishes_highlighted_candidate_for_keypad_marks() {
    for mark in *b".-+/*" {
        let mut runtime = runtime();
        runtime.focus(true).unwrap();
        type_key(&mut runtime);
        let result = runtime.dispatch(Action::PunctuationAscii(mark)).unwrap();
        let expected = format!("candidate-0-remaining-segments{}", mark as char);
        assert_eq!(result.commit.as_deref(), Some(expected.as_str()));
        assert!(result.handled && result.view.editing_text.is_empty());
    }
}

#[test]
fn unsupported_punctuation_is_appended_only_after_a_composition() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let idle = runtime
        .dispatch(Action::Character {
            value: b'@',
            shift: false,
        })
        .unwrap();
    assert!(!idle.handled && idle.commit.is_none());
    type_key(&mut runtime);
    let result = runtime
        .dispatch(Action::Character {
            value: b'@',
            shift: false,
        })
        .unwrap();
    assert_eq!(
        result.commit.as_deref(),
        Some("candidate-0-remaining-segments@")
    );
}

#[test]
fn punctuation_failure_does_not_lose_an_already_finished_commit() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let result = runtime
        .dispatch(Action::Character {
            value: b'!',
            shift: false,
        })
        .unwrap();
    assert_eq!(
        result.commit.as_deref(),
        Some("candidate-0-remaining-segments!")
    );
    assert!(result
        .diagnostic
        .unwrap()
        .contains("injected punctuation failure"));
}

#[test]
fn number_keys_select_the_visible_page_and_pass_through_when_idle() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    assert!(
        !runtime
            .dispatch(Action::Character {
                value: b'2',
                shift: false
            })
            .unwrap()
            .handled
    );
    type_key(&mut runtime);
    runtime.dispatch(Action::NextPage).unwrap();
    let result = runtime
        .dispatch(Action::Character {
            value: b'2',
            shift: false,
        })
        .unwrap();
    assert_eq!(result.commit.as_deref(), Some("candidate-6"));
}

/// 九宫格组码到上限后再按一键：先选掉首选，再把这一键接着打，按键不丢。
#[test]
fn grid_key_at_the_limit_picks_the_first_candidate_and_keeps_the_key() {
    let digit = |value| Action::Character {
        value,
        shift: false,
    };
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    runtime.set_nine_key_enabled(true).unwrap();
    runtime.engine.grid_limit = 3;
    for value in *b"644" {
        assert!(runtime.dispatch(digit(value)).unwrap().commit.is_none());
    }
    // 首选占用了全部组码：它上屏，新按的 2 开始下一段组字。
    let topped = runtime.dispatch(digit(b'2')).unwrap();
    assert!(topped.handled);
    assert_eq!(topped.commit.as_deref(), Some("candidate-0"));
    assert_eq!(topped.view.editing_text, "2");
    let selection = runtime.facts().selection.unwrap();
    assert_eq!(selection.how, SelectionHow::GridLimit);
    assert_eq!(selection.outcome, SelectionOutcome::Committed);

    // 首选只占用了一部分：剩下的组码留着，新的一键接在后面，这次选择算部分选择。
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    for value in *b"644" {
        runtime.dispatch(digit(value)).unwrap();
    }
    runtime.engine.remaining_after_select = Some("4".into());
    let partial = runtime.dispatch(digit(b'2')).unwrap();
    assert_eq!(partial.commit.as_deref(), Some("candidate-0"));
    assert_eq!(partial.view.editing_text, "42");
    assert_eq!(
        runtime.facts().selection.unwrap().outcome,
        SelectionOutcome::Partial
    );

    // 自己画词段的宿主把选掉的首选暂存进词段，和用户自己点选一样，不直接写进文档。
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    runtime.set_phrase_preedit(true);
    for value in *b"644" {
        runtime.dispatch(digit(value)).unwrap();
    }
    let held = runtime.dispatch(digit(b'2')).unwrap();
    assert!(held.handled && held.commit.is_none());
    assert_eq!(held.view.phrase_prefix, "candidate-0");
    assert_eq!(held.view.editing_text, "2");

    // 没到上限时数字照常进组码。
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    runtime.set_phrase_preedit(false);
    runtime.engine.grid_limit = 0;
    for value in *b"6442" {
        assert!(runtime.dispatch(digit(value)).unwrap().commit.is_none());
    }
    assert_eq!(runtime.view().editing_text, "6442");
}

/// 14 键的字母从 `grid_key` 进来，到上限时同样先选首选再接着打。
#[test]
fn fourteen_key_at_the_limit_picks_the_first_candidate_and_keeps_the_key() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
    runtime.engine.grid_limit = 2;
    runtime.dispatch(Action::GridKey(b'q')).unwrap();
    runtime.dispatch(Action::GridKey(b'w')).unwrap();
    let topped = runtime.dispatch(Action::GridKey(b'e')).unwrap();
    assert!(topped.handled);
    assert_eq!(topped.commit.as_deref(), Some("candidate-0"));
    assert_eq!(topped.view.editing_text, "e");
    assert_eq!(
        runtime.facts().selection.unwrap().how,
        SelectionHow::GridLimit
    );
}

#[test]
fn nine_key_mode_owns_digits_and_spelling_choices_are_generation_scoped() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let original_generation = runtime.view().generation;
    runtime.set_nine_key_enabled(true).unwrap();
    assert!(runtime.view().nine_key && runtime.view().generation > original_generation);
    let typed = runtime
        .dispatch(Action::Character {
            value: b'6',
            shift: false,
        })
        .unwrap();
    assert!(typed.handled && typed.commit.is_none());
    assert_eq!(
        typed.view.nine_key_spellings,
        vec!["ni".to_owned(), "mi".to_owned()]
    );
    let invalid_digit = runtime
        .dispatch(Action::Character {
            value: b'1',
            shift: false,
        })
        .unwrap();
    assert!(!invalid_digit.handled && invalid_digit.commit.is_none());
    let separator = runtime
        .dispatch(Action::Character {
            value: b'\'',
            shift: false,
        })
        .unwrap();
    assert!(!separator.handled && separator.commit.is_none());
    let generation = separator.view.generation;
    let stale = NineKeySpellingId {
        session: separator.view.session,
        generation: generation - 1,
        index: 0,
    };
    assert!(matches!(
        runtime.dispatch(Action::ChooseNineKeySpelling(stale)),
        Err(RuntimeError::StaleNineKeySpelling)
    ));
    let invalid = NineKeySpellingId {
        session: separator.view.session,
        generation,
        index: 2,
    };
    assert!(matches!(
        runtime.dispatch(Action::ChooseNineKeySpelling(invalid)),
        Err(RuntimeError::StaleNineKeySpelling)
    ));
    let selected = runtime
        .dispatch(Action::ChooseNineKeySpelling(NineKeySpellingId {
            session: separator.view.session,
            generation,
            index: 1,
        }))
        .unwrap();
    assert!(selected.handled && selected.view.editing_text == "mi");
    assert!(matches!(
        runtime.set_nine_key_enabled(false),
        Err(RuntimeError::CompositionActive)
    ));
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    runtime.set_nine_key_enabled(false).unwrap();
    assert!(!runtime.view().nine_key);
    runtime.engine.scheme = 1;
    runtime.refresh().unwrap();
    assert!(matches!(
        runtime.set_nine_key_enabled(true),
        Err(RuntimeError::InvalidNineKeyScheme)
    ));
}

/// 14 键与九键共用拼写条和分词键：选拼写不会被当成过期请求，`'` 不变成中文引号；但数字不是 14 键的输入，照常是选词键。`View::key_grid` 说出网格，`nine_key` 只表示九键。
#[test]
fn fourteen_key_shares_the_spelling_strip_and_separator_while_digits_still_pick() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    assert_eq!(runtime.view().key_grid, "none");
    runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
    let view = runtime.view();
    assert_eq!(view.key_grid, "fourteen_key");
    assert!(!view.nine_key);

    let typed = runtime.dispatch(Action::GridKey(b'b')).unwrap();
    assert!(typed.handled && typed.commit.is_none());
    assert_eq!(typed.view.nine_key_spellings, ["ni", "bi"]);
    let separator = runtime
        .dispatch(Action::Character {
            value: b'\'',
            shift: false,
        })
        .unwrap();
    assert!(!separator.handled && separator.commit.is_none());
    let selected = runtime
        .dispatch(Action::ChooseNineKeySpelling(NineKeySpellingId {
            session: separator.view.session,
            generation: separator.view.generation,
            index: 0,
        }))
        .unwrap();
    assert!(selected.handled && selected.view.editing_text == "ni");
    let picked = runtime
        .dispatch(Action::Character {
            value: b'2',
            shift: false,
        })
        .unwrap();
    assert_eq!(picked.commit.as_deref(), Some("candidate-1"));

    // 九键下 `GridKey` 不处理；关掉网格后 `View::key_grid` 回到 none。
    runtime.set_key_grid(Some(KeyGrid::NineKey)).unwrap();
    assert_eq!(runtime.view().key_grid, "nine_key");
    assert!(runtime.view().nine_key);
    assert!(!runtime.dispatch(Action::GridKey(b'b')).unwrap().handled);
    // 14 键开着时关九键，网格也要真的关掉。
    runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
    runtime.set_nine_key_enabled(false).unwrap();
    assert_eq!(runtime.view().key_grid, "none");
}

/// 退格收回 14 键里的一次选词：读音是组码字母，要从 `grid_key` 打回网格，从 `character` 进就成了全拼 26 键的组字，之后 14 键的键全都不处理。同一个 14 键布局下用硬件键盘打的 26 键组字，照样从 `character` 打回去。
#[test]
fn retreating_a_fourteen_key_selection_types_the_codes_back_on_the_grid() {
    let start = |grid_keys: bool| {
        let mut runtime = runtime();
        runtime.set_phrase_preedit(true);
        runtime.focus(true).unwrap();
        runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
        runtime.engine.remaining_after_select = Some("g".into());
        for &letter in b"bug" {
            let typed = if grid_keys {
                runtime.dispatch(Action::GridKey(letter))
            } else {
                runtime.dispatch(Action::Character {
                    value: letter,
                    shift: false,
                })
            };
            assert!(typed.unwrap().handled);
        }
        let first = runtime.view().candidates[0].id;
        let held = runtime.dispatch(Action::Select(first)).unwrap();
        assert_eq!(held.view.phrase_prefix, "candidate-0");
        assert_eq!(held.view.editing_text, "g");
        runtime
    };

    let mut grid = start(true);
    let restored = grid.dispatch(Action::Command(Command::Backspace)).unwrap();
    assert!(restored.handled && restored.commit.is_none());
    assert_eq!(restored.view.key_grid, "fourteen_key");
    assert_eq!(restored.view.editing_text, "bu");
    assert!(restored.view.phrase_prefix.is_empty());
    assert_eq!(restored.view.nine_key_spellings, ["ni", "bi"]);

    let mut hardware = start(false);
    let restored = hardware
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(restored.view.editing_text, "bu");
    assert!(restored.view.nine_key_spellings.is_empty());
}

/// 14 键的原样上屏是结束组字，从宿主高亮的那一行开始，与 `Finish` 相同：重排后用户看到的首位不一定是引擎的首位。九键的原样上屏照旧交给引擎上屏数字。
#[test]
fn fourteen_key_commit_raw_finishes_from_the_highlighted_row() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
    for &letter in b"bu" {
        runtime.dispatch(Action::GridKey(letter)).unwrap();
    }
    runtime.dispatch(Action::NextCandidate).unwrap();
    let committed = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(
        committed.commit.as_deref(),
        Some("candidate-1-remaining-segments")
    );
    assert!(committed.view.editing_text.is_empty());

    runtime.set_key_grid(Some(KeyGrid::NineKey)).unwrap();
    for &digit in b"64" {
        runtime
            .dispatch(Action::Character {
                value: digit,
                shift: false,
            })
            .unwrap();
    }
    let raw = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert!(raw.commit.is_none(), "{:?}", raw.commit);
}

#[test]
fn fourteen_key_raw_commit_variants_use_the_real_highlighted_candidate() {
    for command in [Command::CommitRaw, Command::CommitRawWithoutLearning] {
        let directory = tempfile::tempdir().unwrap();
        let mut runtime = ai_answer_runtime(directory.path(), 5);
        runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
        runtime.dispatch(Action::GridKey(b'n')).unwrap();
        runtime.dispatch(Action::GridKey(b'i')).unwrap();
        let highlighted = runtime.dispatch(Action::NextCandidate).unwrap().view;
        let expected = highlighted.candidates[1].text.clone();
        assert!(highlighted.candidates[1].highlighted);
        assert_ne!(expected, highlighted.candidates[0].text);

        let committed = runtime.dispatch(Action::Command(command)).unwrap();

        assert_eq!(
            committed.commit.as_deref(),
            Some(expected.as_str()),
            "{command:?}"
        );
        assert!(committed.view.editing_text.is_empty());
        assert!(committed.view.candidates.is_empty());

        // 九键数字与 14 键布局下的硬件字母仍按原文上屏。
        runtime.set_key_grid(Some(KeyGrid::NineKey)).unwrap();
        type_characters(&mut runtime, "64");
        let digits = runtime.dispatch(Action::Command(command)).unwrap();
        assert_eq!(digits.commit.as_deref(), Some("64"));
        runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
        type_characters(&mut runtime, "ni");
        let letters = runtime.dispatch(Action::Command(command)).unwrap();
        assert_eq!(letters.commit.as_deref(), Some("ni"));
    }
}

/// 九键要求方案能打九键，14 键只给全拼；组字中不能换网格。
#[test]
fn key_grid_checks_the_scheme_and_the_composition() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    for grid in [None, Some(KeyGrid::NineKey), Some(KeyGrid::FourteenKey)] {
        assert!(matches!(
            runtime.set_key_grid(grid),
            Err(RuntimeError::CompositionActive)
        ));
    }
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    runtime.engine.scheme = msime_engine::SchemeType::Shuangpin as u8;
    runtime.refresh().unwrap();
    for grid in [Some(KeyGrid::NineKey), Some(KeyGrid::FourteenKey)] {
        assert!(matches!(
            runtime.set_key_grid(grid),
            Err(RuntimeError::InvalidNineKeyScheme)
        ));
    }
    runtime.engine.scheme = msime_engine::SchemeType::Zhuyin as u8;
    runtime.refresh().unwrap();
    assert!(matches!(
        runtime.set_key_grid(Some(KeyGrid::FourteenKey)),
        Err(RuntimeError::InvalidNineKeyScheme)
    ));
}

/// 九键双拼只给全拼；它的数字和九键一样是组码，引擎没有收下的数字（米旮旯 2 不用的 1 以外的键也一样）也不当选词键，而不用网格时同一个数字会选词。
#[test]
fn nine_key_shuangpin_grid_is_quanpin_only_and_its_digits_never_pick() {
    use msime_engine::{resolve_nine_key_shuangpin, NineKeyShuangpinKind};
    let table = resolve_nine_key_shuangpin(NineKeyShuangpinKind::Migala2, None).unwrap();
    let grid = Some(KeyGrid::NineKeyShuangpin(table));
    let digit = || Action::Character {
        value: b'1',
        shift: false,
    };

    let mut plain = runtime();
    plain.focus(true).unwrap();
    type_key(&mut plain);
    assert!(plain.dispatch(digit()).unwrap().commit.is_some());

    let mut grid_runtime = runtime();
    grid_runtime.focus(true).unwrap();
    grid_runtime.set_key_grid(grid).unwrap();
    assert_eq!(grid_runtime.view().key_grid, "nine_key_shuangpin");
    assert!(!grid_runtime.view().nine_key);
    type_key(&mut grid_runtime);
    let result = grid_runtime.dispatch(digit()).unwrap();
    assert!(result.commit.is_none(), "{:?}", result.commit);

    grid_runtime
        .dispatch(Action::Command(Command::Cancel))
        .unwrap();
    grid_runtime.set_key_grid(None).unwrap();
    for scheme in [
        msime_engine::SchemeType::Shuangpin,
        msime_engine::SchemeType::Zhuyin,
    ] {
        grid_runtime.engine.scheme = scheme as u8;
        grid_runtime.refresh().unwrap();
        assert!(matches!(
            grid_runtime.set_key_grid(grid),
            Err(RuntimeError::InvalidNineKeyScheme)
        ));
    }
}

#[test]
fn unavailable_numeric_slot_does_not_jump_back_to_first_page() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime.dispatch(Action::NextPage).unwrap();
    runtime.dispatch(Action::NextPage).unwrap();
    let result = runtime
        .dispatch(Action::Character {
            value: b'9',
            shift: false,
        })
        .unwrap();
    assert!(result.handled && result.commit.is_none());
    assert_eq!(result.view.page, 2);
}

#[test]
fn engine_mode_is_authoritative_and_resets_old_highlight() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime.dispatch(Action::NextPage).unwrap();
    runtime.engine.local_mode = "unicode".into();
    let result = runtime
        .dispatch(Action::Character {
            value: b'0',
            shift: false,
        })
        .unwrap();
    assert_eq!(result.view.local_mode, "unicode");
    assert_eq!(result.view.page, 0);
    assert!(!result.view.editing_text.starts_with('U'));
}

#[test]
fn dedicated_english_state_resets_highlight_without_guessing_from_text() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime.dispatch(Action::NextPage).unwrap();
    let text = runtime.view().editing_text;
    assert!(!runtime.view().dedicated_english);
    assert_eq!(runtime.view().page, 1);
    runtime.engine.dedicated_english = true;
    runtime.refresh().unwrap();
    assert!(runtime.view().dedicated_english);
    assert_eq!(runtime.view().page, 0);
    assert_eq!(runtime.view().editing_text, text);
    assert_eq!(runtime.view().local_mode, "none");
    runtime.engine.dedicated_english = false;
    runtime.refresh().unwrap();
    assert!(!runtime.view().dedicated_english);
}

#[test]
fn punctuation_host_context_uses_the_applied_runtime_state() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    assert!(runtime.punctuation_host_context_available(false));
    assert!(!runtime.punctuation_host_context_available(true));

    runtime.engine.dedicated_english = true;
    runtime.refresh().unwrap();
    assert!(!runtime.punctuation_host_context_available(false));

    runtime.engine.dedicated_english = false;
    runtime.engine.local_mode = "unicode".into();
    runtime.refresh().unwrap();
    assert!(!runtime.punctuation_host_context_available(false));
}

#[test]
fn switching_the_language_drops_the_composition_being_spelled() {
    // The source pairs `SetEnglishInputMode` with `ClearState`, and the engine does the same inside
    // `set_dedicated_english_mode`: letters spelled for Chinese are not what the user wants sitting
    // in an English composition. The hosts reach this through `msime_client_set_english_mode`, which
    // is what every mode-switch chord ends up calling -- Shift, a Ctrl tap, Ctrl+Alt+Space and
    // Ctrl+Shift+E alike.
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    assert!(!runtime.view().editing_text.is_empty());
    runtime.set_dedicated_english(true).unwrap();
    assert!(runtime.view().dedicated_english);
    assert_eq!(runtime.view().editing_text, "");
    // Setting the same mode again is not a change, so there is nothing to reset and nothing to lose.
    type_key(&mut runtime);
    let spelled = runtime.view().editing_text.clone();
    assert!(!spelled.is_empty());
    runtime.set_dedicated_english(true).unwrap();
    assert_eq!(runtime.view().editing_text, spelled);
}

#[test]
fn repeated_dedicated_english_preserves_real_grid_candidates() {
    for grid in [KeyGrid::NineKey, KeyGrid::FourteenKey] {
        let directory = tempfile::tempdir().unwrap();
        let mut runtime = ai_answer_runtime(directory.path(), 5);
        runtime.set_key_grid(Some(grid)).unwrap();
        if grid == KeyGrid::FourteenKey {
            runtime.dispatch(Action::GridKey(b'n')).unwrap();
            runtime.dispatch(Action::GridKey(b'i')).unwrap();
        } else {
            type_characters(&mut runtime, "64");
        }
        let before = runtime.view();
        assert!(!before.editing_text.is_empty());
        assert!(!before.nine_key_spellings.is_empty());
        let expected = before.candidates[0].text.clone();

        runtime.set_dedicated_english(false).unwrap();

        let after = runtime.view();
        assert_eq!(after.editing_text, before.editing_text, "{grid:?}");
        assert_eq!(after.nine_key_spellings, before.nine_key_spellings);
        assert_eq!(texts(&after), texts(&before));
        let picked = runtime
            .dispatch(Action::Select(after.candidates[0].id))
            .unwrap();
        assert_eq!(picked.commit.as_deref(), Some(expected.as_str()));
    }
}

/// 键位几何由 runtime 持有：宿主空闲时重建引擎（`replace_engine`）之后新引擎照样拿到它，带触点的按键照样按落点给纠错整句计价。代次不符、坐标不是有限数或清除几何之后，这一键不带触点。合成词库里小鹤 mw gr xi 是没关系，r 按成左下方的邻键 f 就成了 gen。
#[test]
fn key_geometry_survives_an_engine_replacement() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.scheme = 1;
    rusqlite::Connection::open(
        std::path::Path::new(&options.dictionaries).join(msime_engine::assets::MAIN_DICTIONARY),
    )
    .unwrap()
    .execute_batch(
        "CREATE TABLE tbl_1_m(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_m VALUES('mei','m','没',1000);\
         CREATE TABLE tbl_1_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_g VALUES('gen','g','跟',1000),('guan','g','关',500);\
         CREATE TABLE tbl_1_x(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_x VALUES('xi','x','系',1000);\
         CREATE TABLE tbl_2_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_2_g VALUES('guan''xi','gx','关系',100000);",
    )
    .unwrap();
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    // QWERTY 字母键，键宽 10、键高 14，每排比上一排右移半个键。
    let mut keys = [[0.0f32; 4]; 26];
    for (letters, left, y) in [
        ("qwertyuiop", 5.0, 7.0),
        ("asdfghjkl", 10.0, 21.0),
        ("zxcvbnm", 20.0, 35.0),
    ] {
        for (column, letter) in letters.bytes().enumerate() {
            keys[usize::from(letter - b'a')] = [left + 10.0 * column as f32, y, 10.0, 14.0];
        }
    }
    let center = |key: u8| {
        let [x, y, _, _] = keys[usize::from(key - b'a')];
        (x, y)
    };
    runtime.set_key_geometry(Some(
        msime_engine::touch::KeyGeometry::new(9, &keys, None, &[]).unwrap(),
    ));
    assert_eq!(runtime.key_geometry_id(), Some(9));
    let (x, y) = center(b'f');
    assert_eq!(runtime.key_touch(b'f', 8, x, y), None);
    assert_eq!(runtime.key_touch(b'f', 9, f32::NAN, y), None);
    // f 那一键落在 f 和左上方的 r 之间。
    assert_eq!(
        runtime.key_touch(b'f', 9, x - 2.5, y - 7.0),
        Some(msime_engine::touch::KeyTouch {
            dx: -5,
            dy: -10,
            copy: 0
        })
    );
    let type_mwgfxi = |runtime: &mut Runtime<msime_engine::host::Session>| {
        runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
        for byte in *b"mwgfxi" {
            let (x, y) = center(byte);
            let (x, y) = if byte == b'f' {
                (x - 2.5, y - 7.0)
            } else {
                (x, y)
            };
            let touch = runtime.key_touch(byte, 9, x, y);
            runtime.set_key_touch(touch);
            runtime
                .dispatch(Action::Character {
                    value: byte,
                    shift: false,
                })
                .unwrap();
            runtime.set_key_touch(None);
        }
        // 落点支持的那一行在运行时重排之后仍然对得上自己的标记。
        let cached = &runtime.cached;
        let supported: Vec<&str> = cached
            .candidate_touch_supported
            .iter()
            .zip(&cached.candidates)
            .filter(|(supported, _)| **supported)
            .map(|(_, text)| text.as_str())
            .collect();
        assert!(
            cached.candidate_touch_supported.is_empty()
                || cached.candidate_touch_supported.len() == cached.candidates.len()
        );
        supported == ["没关系"]
    };

    runtime
        .replace_engine(msime_engine::host::Session::new(&options).unwrap(), 5)
        .unwrap();
    assert!(type_mwgfxi(&mut runtime));
    assert!(texts(&runtime.view()).contains(&"没关系".to_owned()));

    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    runtime.set_key_geometry(None);
    assert_eq!(runtime.key_geometry_id(), None);
    assert_eq!(runtime.key_touch(b'f', 9, x, y), None);
    assert!(!type_mwgfxi(&mut runtime));
}

/// 首选规则（#10018 PR3）经 runtime 到视图：引擎把落点支持、明显更优的双拼纠错整句放在第一位时，重排器不把它换下去（模型偏爱字面整句也一样），字面整句留在前三，视图只给第一位那一行标 `confident_correction`，序列化成 JSON 时也只有它带这个字段。默认参数（m_sp 无穷大）下一行都不标，JSON 与没有这个字段时相同。
#[test]
fn a_confident_shuangpin_correction_leads_the_view_and_only_it_is_marked() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.scheme = 1;
    options.autocorrect_transposition = true;
    options.autocorrect_neighbor = true;
    rusqlite::Connection::open(
        std::path::Path::new(&options.dictionaries).join(msime_engine::assets::MAIN_DICTIONARY),
    )
    .unwrap()
    .execute_batch(
        "CREATE TABLE tbl_1_m(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_m VALUES('mei','m','没',1000);\
         CREATE TABLE tbl_1_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_g VALUES('gen','g','跟',1000),('guan','g','关',500);\
         CREATE TABLE tbl_1_x(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_x VALUES('xi','x','系',1000);\
         CREATE TABLE tbl_2_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_2_g VALUES('guan''xi','gx','关系',100000);",
    )
    .unwrap();
    let mut keys = [[0.0f32; 4]; 26];
    for (letters, left, y) in [
        ("qwertyuiop", 5.0, 7.0),
        ("asdfghjkl", 10.0, 21.0),
        ("zxcvbnm", 20.0, 35.0),
    ] {
        for (column, letter) in letters.bytes().enumerate() {
            keys[usize::from(letter - b'a')] = [left + 10.0 * column as f32, y, 10.0, 14.0];
        }
    }
    let typed = |tuning: Option<msime_engine::touch::TouchTuning>| {
        let mut session = msime_engine::host::Session::new(&options).unwrap();
        if let Some(tuning) = tuning {
            session.set_touch_tuning(tuning);
        }
        let mut runtime = Runtime::new(session, 5).unwrap();
        // 模型偏爱字面整句「没跟系」的字：它若能重排，就会把字面整句提到第一位。
        let model = favouring_model(&['没', '跟', '关', '系'], &['跟']);
        runtime.set_reranker(Some(Reranker::new(std::sync::Arc::new(model))));
        runtime.focus(true).unwrap();
        runtime.set_key_geometry(Some(
            msime_engine::touch::KeyGeometry::new(9, &keys, None, &[]).unwrap(),
        ));
        for byte in *b"mwgfxi" {
            let [x, y, _, _] = keys[usize::from(byte - b'a')];
            // f 那一键落在 r 的键心上。
            let (x, y) = if byte == b'f' {
                (x - 5.0, y - 14.0)
            } else {
                (x, y)
            };
            let touch = runtime.key_touch(byte, 9, x, y);
            assert!(touch.is_some());
            runtime.set_key_touch(touch);
            runtime
                .dispatch(Action::Character {
                    value: byte,
                    shift: false,
                })
                .unwrap();
            runtime.set_key_touch(None);
        }
        runtime.view()
    };
    let marks = |view: &View| {
        view.candidates
            .iter()
            .map(|candidate| {
                let json = serde_json::to_value(candidate).unwrap();
                assert_eq!(
                    json.get("confident_correction").is_some(),
                    candidate.confident_correction
                );
                candidate.confident_correction
            })
            .collect::<Vec<_>>()
    };

    let tuning = msime_engine::touch::TouchTuning {
        lead_margin: 0.0,
        lead_penalty: 10.0,
        ..msime_engine::touch::TouchTuning::default()
    };
    let view = typed(Some(tuning));
    let words = texts(&view);
    assert_eq!(words[0], "没关系", "{words:?}");
    assert!(view.candidates[0].corrected);
    assert_eq!(view.candidates[0].annotation, "mwgfxi");
    assert!(words[..3].contains(&"没跟系".to_owned()), "{words:?}");
    let marked = marks(&view);
    assert!(marked[0] && marked[1..].iter().all(|marked| !marked));

    let view = typed(None);
    let words = texts(&view);
    assert_ne!(words[0], "没关系", "{words:?}");
    assert!(marks(&view).iter().all(|marked| !marked));
}

#[test]
fn dedicated_english_caret_does_not_turn_rejected_keys_into_candidate_picks() {
    for value in *b"1! " {
        let directory = tempfile::tempdir().unwrap();
        let session =
            msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        runtime.set_dedicated_english(true).unwrap();
        type_characters(&mut runtime, "synthetic");
        runtime
            .dispatch(Action::Command(Command::MoveLeft))
            .unwrap();
        let before = runtime.view();
        assert_eq!(before.caret_position, "synthetic".len() - 1);

        let result = character(&mut runtime, value);

        assert!(
            result.handled && result.commit.is_none(),
            "{value:?}: {result:?}"
        );
        assert_eq!(result.view.editing_text, before.editing_text);
        assert_eq!(result.view.caret_position, before.caret_position);
        assert_eq!(texts(&result.view), texts(&before));
        assert_eq!(
            runtime
                .dispatch(Action::SelectHighlighted)
                .unwrap()
                .commit
                .as_deref(),
            Some("synthetic")
        );
    }
}

#[test]
fn switching_language_clears_held_phrase_even_if_refresh_fails() {
    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: vec!["海滩".into()],
            remaining_after_select: Some("paobu".into()),
            ..Fixture::default()
        },
        5,
    )
    .unwrap();
    runtime.set_phrase_preedit(true);
    runtime.focus(true).unwrap();
    for value in *b"haitanpaobu" {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
    let selected = runtime.view().candidates[0].id;
    let held = runtime.dispatch(Action::Select(selected)).unwrap();
    assert_eq!(held.view.phrase_prefix, "海滩");
    assert_eq!(runtime.phrase_selections.len(), 1);
    runtime.engine.snapshot_fails = true;

    assert!(runtime.set_dedicated_english(true).is_err());

    assert!(runtime.engine.dedicated_english);
    assert!(runtime.phrase_prefix.is_empty());
    assert!(runtime.phrase_selections.is_empty());
}

#[test]
fn commit_context_precedes_mode_reset_for_every_selection_route() {
    for route in 0..6 {
        let mut runtime = runtime();
        runtime.focus(true).unwrap();
        runtime.engine.local_mode = "unicode".into();
        let view = type_key(&mut runtime).view;
        let id = view.candidates[0].id;
        let action = match route {
            0 => Action::Select(id),
            1 => Action::SelectEdge(id, CandidateEdge::FirstHan),
            2 => Action::SelectHighlighted,
            3 => Action::Finish,
            // 高亮的不是插件行时，失焦结束组字和 `Finish` 一样。
            4 => Action::FinishOnFocusLoss,
            _ => Action::Character {
                value: b'1',
                shift: false,
            },
        };
        let committed = runtime.dispatch(action).unwrap();
        assert!(committed.commit.is_some());
        assert_eq!(committed.commit_context.unwrap().local_mode, "unicode");
        assert_eq!(committed.view.local_mode, "none");
    }
}

#[test]
fn finish_preserves_engine_completion_of_remaining_segments() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime.dispatch(Action::NextPage).unwrap();
    let result = runtime.dispatch(Action::Finish).unwrap();
    assert_eq!(
        result.commit.as_deref(),
        Some("candidate-5-remaining-segments")
    );
    assert!(result.view.preedit.is_empty());
}
#[test]
fn stale_views_and_other_sessions_cannot_select() {
    let mut a = runtime();
    let mut b = runtime();
    a.focus(true).unwrap();
    b.focus(true).unwrap();
    let id = type_key(&mut a).view.candidates[0].id;
    type_key(&mut b);
    assert!(matches!(
        b.dispatch(Action::Select(id)),
        Err(RuntimeError::StaleCandidate)
    ));
    a.dispatch(Action::NextCandidate).unwrap();
    assert!(matches!(
        a.dispatch(Action::Select(id)),
        Err(RuntimeError::StaleCandidate)
    ));
}

#[test]
fn invalid_fixed_position_keeps_the_current_candidate_selectable() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let id = type_key(&mut runtime).view.candidates[0].id;

    for position in [0, 6] {
        assert!(matches!(
            runtime.dispatch(Action::FixCandidatePosition(id, position)),
            Err(RuntimeError::Engine(_))
        ));
        assert_eq!(runtime.generation(), id.generation);
    }

    let selected = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(selected.commit.as_deref(), Some("candidate-0"));
}
/// 固定到后面的槽位会把被操作的行挪走；高亮必须跟着它，下一次取消才会删同一条。
#[test]
fn fixing_a_candidate_to_a_later_slot_keeps_it_highlighted_and_cancel_acts_on_it() {
    for position in 2..=5u8 {
        let directory = tempfile::tempdir().unwrap();
        let mut options = real_engine_options(directory.path());
        options.learning = true;
        let database = std::path::Path::new(&options.dictionaries).join("msime-pinyin.db");
        rusqlite::Connection::open(database)
            .unwrap()
            .execute_batch(
                "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
                 INSERT INTO tbl_1_n VALUES('neng','n','恁',100),('neng','n','能',50),\
                 ('neng','n','嫩',10),('neng','n','内',5),('neng','n','那',1);",
            )
            .unwrap();
        let engine = msime_engine::host::Session::new(&options).unwrap();
        let mut runtime = Runtime::new(engine, 5).unwrap();
        runtime.focus(true).unwrap();
        type_characters(&mut runtime, "neng");

        let before = runtime.view();
        let target = before
            .candidates
            .iter()
            .find(|candidate| candidate.text == "恁")
            .expect("合成词库里有「恁」");
        assert!(
            target.id.index + 1 < usize::from(position),
            "起始位置不在目标槽位之后，移动才可观察"
        );
        let id = target.id;
        drop(before);

        runtime
            .dispatch(Action::FixCandidatePosition(id, position))
            .unwrap();
        let fixed = runtime.view();
        let moved = fixed
            .candidates
            .iter()
            .find(|candidate| candidate.text == "恁")
            .expect("固定后仍在候选里");
        assert_eq!(
            moved.id.index + 1,
            usize::from(position),
            "固定到第 {position} 位后应坐在对应行"
        );
        assert_eq!(moved.fixed_position, position);
        assert!(moved.highlighted, "被固定的那一行应保持高亮");
        let clear_id = moved.id;
        drop(fixed);

        runtime
            .dispatch(Action::ClearCandidatePosition(clear_id))
            .unwrap();
        let cleared = runtime.view();
        assert!(
            cleared
                .candidates
                .iter()
                .all(|candidate| candidate.fixed_position == 0),
            "第 {position} 位取消固定必须作用于同一行"
        );
    }
}

#[test]
fn focus_changes_end_the_engine_context() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    assert_eq!(runtime.engine.context_resets, 1);
    type_key(&mut runtime);
    runtime.focus(false).unwrap();
    assert_eq!(runtime.engine.context_resets, 2);
    runtime.focus(true).unwrap();
    assert_eq!(runtime.engine.context_resets, 3);
}
#[test]
fn cache_maintenance_reaches_engine_without_acquiring_focus() {
    let mut runtime = runtime();
    let idle = runtime.dispatch(Action::ResetCache).unwrap();
    assert!(idle.handled);
    assert!(idle.commit.is_none());
    assert_eq!(runtime.engine.cache_resets, 1);
    assert!(!runtime.focused);
    assert!(!type_key(&mut runtime).handled);

    runtime.focus(true).unwrap();
    let composed = type_key(&mut runtime);
    let refreshed = runtime.dispatch(Action::ResetCache).unwrap();
    assert_eq!(runtime.engine.cache_resets, 2);
    assert_eq!(refreshed.view.preedit, composed.view.preedit);
    assert!(refreshed.commit.is_none());

    runtime.focus(false).unwrap();
    assert!(runtime.dispatch(Action::ResetCache).unwrap().handled);
    assert_eq!(runtime.engine.cache_resets, 3);
    assert!(!runtime.focused);
    assert!(!type_key(&mut runtime).handled);
}
#[test]
fn unfocused_keys_pass_through_and_blur_cancels_composition() {
    let mut runtime = runtime();
    assert!(!type_key(&mut runtime).handled);
    runtime.focus(true).unwrap();
    let id = type_key(&mut runtime).view.candidates[0].id;
    assert!(runtime.focus(false).unwrap().view.preedit.is_empty());
    assert!(!type_key(&mut runtime).handled);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    assert!(matches!(
        runtime.dispatch(Action::Select(id)),
        Err(RuntimeError::StaleCandidate)
    ));
}
#[test]
fn character_width_conversion_preserves_non_ascii_and_roundtrips_ascii() {
    let full = crate::character_width::to_fullwidth("A 1!");
    assert_eq!(full, "Ａ　１！");
    assert_eq!(crate::character_width::to_halfwidth(&full), "A 1!");
    assert_eq!(crate::character_width::to_fullwidth("中文"), "中文");
}

/// `move_to_back` is the whole of the demotion rule that can be tested without an engine, and
/// the version this replaced shipped with no test at all — which is how it reached `develop`
/// dropping Japanese katakana and, separately, the model's own runner-up choices.
#[test]
fn demotion_moves_flagged_items_to_the_end_and_keeps_both_orders() {
    let mut items = vec!["a", "b", "c", "d", "e"];
    crate::move_to_back(&mut items, &[false, true, false, true, false]);
    assert_eq!(items, vec!["a", "c", "e", "b", "d"]);
}

#[test]
fn demotion_loses_nothing() {
    // The point of moving rather than removing: every candidate is still reachable by paging.
    let mut items: Vec<u32> = (0..9).collect();
    crate::move_to_back(
        &mut items,
        &[false, true, true, false, true, false, false, true, true],
    );
    let mut sorted = items.clone();
    sorted.sort_unstable();
    assert_eq!(sorted, (0..9).collect::<Vec<u32>>());
    assert_eq!(items.len(), 9);
}

#[test]
fn demotion_with_no_flags_is_identity() {
    let mut items = vec![1, 2, 3];
    crate::move_to_back(&mut items, &[false, false, false]);
    assert_eq!(items, vec![1, 2, 3]);
}

#[test]
fn a_short_flag_list_leaves_the_tail_in_place() {
    // Defensive: the parallel arrays are length-checked before this runs, but a mismatch must
    // not reorder anything it was not told about.
    let mut items = vec![1, 2, 3, 4];
    crate::move_to_back(&mut items, &[true]);
    assert_eq!(items, vec![2, 3, 4, 1]);
}

/// A runtime over an engine answering `rows` (text, source) in that order, with one key typed.
fn lattice_runtime(rows: &[(&str, u8)]) -> Runtime<Fixture> {
    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: rows.iter().map(|(text, _)| (*text).to_owned()).collect(),
            sources: rows.iter().map(|(_, source)| *source).collect(),
            codes: vec![String::new(); rows.len()],
            ..Fixture::default()
        },
        9,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime
}

fn candidate_texts(runtime: &mut Runtime<Fixture>) -> Vec<String> {
    runtime
        .all_candidates()
        .candidates
        .into_iter()
        .map(|candidate| candidate.text)
        .collect()
}

#[test]
fn a_long_sentence_keeps_three_readings_together_on_the_first_page() {
    let mut runtime = lattice_runtime(&[
        ("根据官方新闻稿", 8),
        ("根据", 0),
        ("跟", 0),
        ("根据官房新闻稿", 8),
        ("根据关防新闻稿", 8),
        ("根据官方新闻高", 8),
        ("根据官方新闻告", 8),
    ]);
    assert_eq!(
        candidate_texts(&mut runtime),
        [
            "根据官方新闻稿",
            "根据官房新闻稿",
            "根据关防新闻稿",
            "根据",
            "跟",
            "根据官方新闻高",
            "根据官方新闻告",
        ]
    );
}

#[test]
fn the_kept_readings_follow_the_first_one_wherever_it_sits() {
    let mut runtime = lattice_runtime(&[
        ("根据", 0),
        ("通过虚开发票", 8),
        ("跟", 0),
        ("通过需开发票", 8),
        ("通过虚开发飘", 8),
        ("通过需开发飘", 8),
    ]);
    assert_eq!(
        candidate_texts(&mut runtime),
        [
            "根据",
            "通过虚开发票",
            "通过需开发票",
            "通过虚开发飘",
            "跟",
            "通过需开发飘",
        ]
    );
}

#[test]
fn a_two_character_reading_keeps_only_the_first() {
    let mut runtime =
        lattice_runtime(&[("你好", 8), ("倪好", 8), ("你号", 8), ("你", 0), ("尼", 0)]);
    assert_eq!(
        candidate_texts(&mut runtime),
        ["你好", "你", "尼", "倪好", "你号"]
    );
}

#[test]
fn only_readings_as_wide_as_the_first_are_counted() {
    // A shorter lattice row is a reading of part of the key, not a runner-up for the whole of it.
    let mut runtime = lattice_runtime(&[
        ("根据官方新闻稿", 8),
        ("根据官方", 8),
        ("根据", 0),
        ("根据官房新闻稿", 8),
        ("根据关防新闻稿", 8),
        ("根据官方新闻高", 8),
    ]);
    assert_eq!(
        candidate_texts(&mut runtime),
        [
            "根据官方新闻稿",
            "根据官房新闻稿",
            "根据关防新闻稿",
            "根据官方",
            "根据",
            "根据官方新闻高",
        ]
    );
}

#[test]
fn single_character_lattice_rows_are_left_alone() {
    // Japanese kana: あ and ア are both Generated and both one character.
    let mut runtime = lattice_runtime(&[("あ", 8), ("ア", 8), ("阿", 0)]);
    assert_eq!(candidate_texts(&mut runtime), ["あ", "ア", "阿"]);
}

#[test]
fn a_regrouped_reading_commits_what_its_seat_shows() {
    let mut runtime = lattice_runtime(&[
        ("根据官方新闻稿", 8),
        ("根据", 0),
        ("根据官房新闻稿", 8),
        ("根据关防新闻稿", 8),
        ("根据官方新闻高", 8),
    ]);
    let view = runtime.view();
    assert_eq!(view.candidates[1].text, "根据官房新闻稿");
    assert_eq!(view.candidates[3].text, "根据");
    let transition = runtime
        .dispatch(Action::Select(view.candidates[1].id))
        .unwrap();
    assert_eq!(transition.commit.as_deref(), Some("根据官房新闻稿"));

    let mut runtime = lattice_runtime(&[
        ("根据官方新闻稿", 8),
        ("根据", 0),
        ("根据官房新闻稿", 8),
        ("根据关防新闻稿", 8),
        ("根据官方新闻高", 8),
    ]);
    let view = runtime.view();
    let transition = runtime
        .dispatch(Action::Select(view.candidates[3].id))
        .unwrap();
    assert_eq!(transition.commit.as_deref(), Some("根据"));
}

#[test]
fn regrouping_twice_changes_nothing() {
    // The settle pass runs the same regrouping over a list that already went through it.
    let mut runtime = lattice_runtime(&[
        ("根据官方新闻稿", 8),
        ("根据", 0),
        ("根据官房新闻稿", 8),
        ("根据关防新闻稿", 8),
        ("根据官方新闻高", 8),
    ]);
    let before = candidate_texts(&mut runtime);
    assert!(!runtime.demote_runner_up_readings());
    assert_eq!(candidate_texts(&mut runtime), before);
}

/// Records every rescoring context the runtime hands over.
struct RecordsContext {
    inner: Fixture,
    contexts: Vec<String>,
}

impl InputEngine for RecordsContext {
    fn set_rescoring_context(&mut self, context: &str) {
        self.contexts.push(context.to_owned());
    }
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        self.inner.snapshot()
    }
    fn character(&mut self, value: u8, shift: bool) -> Result<EngineResult, RuntimeError> {
        self.inner.character(value, shift)
    }
    fn command(&mut self, command: Command) -> Result<EngineResult, RuntimeError> {
        self.inner.command(command)
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.inner.select(index)
    }
    fn select_edge(
        &mut self,
        index: usize,
        edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        self.inner.select_edge(index, edge)
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.inner.finish(index)
    }
    fn punctuation(&mut self, value: u8) -> Result<EngineResult, RuntimeError> {
        self.inner.punctuation(value)
    }
}

fn recording_engine() -> RecordsContext {
    RecordsContext {
        inner: Fixture {
            local_mode: "none".into(),
            words: vec!["会议".into(), "回忆".into()],
            ..Fixture::default()
        },
        contexts: Vec::new(),
    }
}

#[test]
fn committed_text_reaches_the_engine_rescoring_context() {
    let mut runtime = Runtime::new(recording_engine(), 5).unwrap();
    runtime.focus(true).unwrap();
    assert_eq!(runtime.engine.contexts.last().map(String::as_str), Some(""));

    runtime.seed_context("明天开");
    assert_eq!(
        runtime.engine.contexts.last().map(String::as_str),
        Some("明天开")
    );

    runtime
        .dispatch(Action::Character {
            value: b'h',
            shift: false,
        })
        .unwrap();
    let transition = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(transition.commit.as_deref(), Some("会议"));
    assert_eq!(
        runtime.engine.contexts.last().map(String::as_str),
        Some("明天开会议")
    );
    assert_eq!(runtime.ai_context, "明天开会议");

    // Leaving the client ends the sentence for the Engine's models as it does for the AI provider.
    runtime.focus(false).unwrap();
    assert_eq!(runtime.engine.contexts.last().map(String::as_str), Some(""));
}

#[test]
fn clearing_the_context_starts_the_next_seed_from_nothing() {
    let mut runtime = Runtime::new(recording_engine(), 5).unwrap();
    runtime.focus(true).unwrap();
    runtime.seed_context("第一句");
    // Cancel keeps what was committed, which is why a per-case seed needs the explicit clear.
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(runtime.ai_context, "第一句");

    runtime.clear_context();
    assert!(runtime.ai_context.is_empty());
    assert_eq!(runtime.engine.contexts.last().map(String::as_str), Some(""));

    runtime.seed_context("第二句");
    assert_eq!(runtime.ai_context, "第二句");
    assert_eq!(
        runtime.engine.contexts.last().map(String::as_str),
        Some("第二句")
    );
}

#[test]
fn a_replacement_engine_inherits_the_committed_text() {
    let mut runtime = Runtime::new(recording_engine(), 5).unwrap();
    runtime.focus(true).unwrap();
    runtime.seed_context("上一句");
    runtime.replace_engine(recording_engine(), 5).unwrap();
    assert_eq!(runtime.engine.contexts, ["上一句"]);
}

// The real Engine, not the fixture. Unicode mode is the one place where a bare
// digit is input rather than a candidate index, and the two layers decide that
// separately: the Engine reports the digit as handled, and the runtime only
// falls through to selection for a digit the Engine refused. A regression in
// either one silently turns "U4e2d" into a candidate pick, and the Windows and
// macOS suites that would notice both need their own host to run.
fn real_engine_options(root: &std::path::Path) -> msime_engine::host::EngineOptions {
    let path = |name: &str| {
        let path = root.join(name);
        std::fs::create_dir_all(&path).unwrap();
        path.to_str().unwrap().to_owned()
    };
    msime_engine::host::EngineOptions {
        resources: path("resources"),
        user_data: path("user"),
        cache: path("cache"),
        dictionaries: path("dictionaries"),
        first_page_rows: 6,
        scheme: 0,
        enabled_schemes: msime_engine::SchemeSet::ALL,
        shuangpin_profile: 0,
        shuangpin_custom_profile: None,
        shuangpin_preedit_uses_raw: true,
        shuangpin_preedit_separated: false,
        force_cantonese_shuangpin: false,
        cantonese_output_conversion: None,
        cantonese_reading: false,
        single_character_only: false,
        caret_edit_suffix: false,
        learning: false,
        learn_english_on_enter: true,
        next_word_prediction: false,
        autocorrect_transposition: true,
        autocorrect_neighbor: true,
        fuzzy_pinyin_rules: 0,
        wubi_mixed_pinyin: false,
        wubi_z_wildcard: false,
        wubi_reverse_code: true,
        wubi_phrase_placement: 0,
        wubi_profile: 0,
        helpcode: false,
        strict_quanpin_helpcode: false,
        helpcode_demote_first: false,
        component_filter_backtick: false,
        show_helpcode: true,
        shuangpin_helpcode_modes: msime_engine::ShuangpinHelpcodeModes::default(),
        grid_helpcode: false,
        precise_nine_key: false,
        helpcode_schema: "ziranma".into(),
        helpcode_trigger_key: None,
        chinese_punctuation: true,
        paired_punctuation: true,
        punctuation_lock: 0,
        corner_quotes: false,
        hollow_brackets: false,
        enumeration_comma_backslash: true,
        enumeration_comma_slash: false,
        preserve_english_punctuation: msime_engine::PreservedEnglish::NONE,
        frequency_mode: "promote".into(),
        frequency_trigger_count: 1,
        frequency_linear_step: 1,
        mixed_candidates: true,
        mixed_english: true,
        english_minimum_prefix: 2,
        english_first_page_count: 1,
        mixed_emoji: false,
        mixed_kaomoji: false,
        mixed_symbols: false,
        mixed_japanese: false,
        multilingual_languages: Vec::new(),
        local_unicode: true,
        local_date_time: true,
        local_date_time_inline: true,
        local_date_time_menu: true,
        local_quick_phrase: true,
        local_emoji: true,
        local_kaomoji: true,
        local_super_jianpin: true,
        local_super_jianpin_slash: true,
        local_temporary_english: true,
        local_temporary_japanese: true,
        local_expression: false,
        local_command: false,
        local_mention: false,
        local_chaizi: false,
        local_symbol: true,
        local_shift_letter_entry: true,
        chaizi_traditional_output: false,
        command_table: Vec::new(),
        plugin_commands: Vec::new(),
        mention_entries: Vec::new(),
        quick_phrase_table: Vec::new(),
        quick_phrase_candidates: false,
        quick_phrase_frequency: true,
        quick_phrase_first: false,
        helpcode_table: None,
        helpcode_fallback_resources: None,
        custom_helpcode_root: None,
        sentence_association: msime_engine::SentenceAssociationOptions {
            word_lattice: true,
            neural_keyboard: false,
            show_next_on_duplicate: false,
            ..Default::default()
        },
        rescoring_context: String::new(),
        sentence_alternatives: true,
        vietnamese_input_method: 0,
        vietnamese_tone_style: 0,
        korean_layout: 0,
        cantonese_dictionary: String::new(),
        zhuyin_dictionary: String::new(),
        stroke_dictionary: String::new(),
        japanese_dictionary: String::new(),
        wubi_dictionary: String::new(),
    }
}

fn prediction_runtime() -> (tempfile::TempDir, Runtime) {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.next_word_prediction = true;
    let database = std::path::Path::new(&options.dictionaries).join("msime-pinyin.db");
    rusqlite::Connection::open(database)
        .unwrap()
        .execute_batch(
            "CREATE TABLE tbl_1_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_1_c VALUES('chi','c','吃',1000);
         CREATE TABLE tbl_2_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_2_c VALUES('chi''fan','cf','吃饭',100);
         INSERT INTO tbl_2_c VALUES('chi''hao','ch','吃好',90);",
        )
        .unwrap();
    let engine = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(engine, 6).unwrap();
    runtime.focus(true).unwrap();
    for value in b"chi" {
        runtime
            .dispatch(Action::Character {
                value: *value,
                shift: false,
            })
            .unwrap();
    }
    let id = runtime
        .view()
        .candidates
        .iter()
        .find(|row| row.text == "吃")
        .unwrap()
        .id;
    assert_eq!(
        runtime
            .dispatch(Action::Select(id))
            .unwrap()
            .commit
            .as_deref(),
        Some("吃")
    );
    (directory, runtime)
}

#[test]
fn next_word_prediction_is_idle_and_only_explicit_selection_commits_it() {
    let (_directory, mut runtime) = prediction_runtime();
    assert!(runtime.is_idle());
    assert!(!runtime.has_composition());
    assert!(runtime.view().prediction);
    let id = runtime
        .view()
        .candidates
        .iter()
        .find(|row| row.text == "饭")
        .unwrap()
        .id;
    assert_eq!(
        runtime
            .dispatch(Action::Select(id))
            .unwrap()
            .commit
            .as_deref(),
        Some("饭")
    );
}

#[test]
fn next_word_prediction_space_and_digits_pick_like_ordinary_candidates() {
    let space = |value| Action::Character {
        value,
        shift: false,
    };
    for (action, expected) in [
        (Action::SelectHighlighted, "饭"),
        (space(b' '), "饭"),
        (space(b'1'), "饭"),
        (space(b'2'), "好"),
    ] {
        let (_directory, mut runtime) = prediction_runtime();
        assert_eq!(runtime.view().candidates[0].text, "饭");
        let transition = runtime.dispatch(action).unwrap();
        assert!(transition.handled);
        assert_eq!(transition.commit.as_deref(), Some(expected));
    }
}

#[test]
fn next_word_prediction_space_opt_out_dismisses_and_passes_space_to_the_editor() {
    for action in [
        Action::SelectHighlighted,
        Action::Character {
            value: b' ',
            shift: false,
        },
    ] {
        let (_directory, mut runtime) = prediction_runtime();
        let id = runtime.view().candidates[0].id;
        runtime.set_prediction_space_selects(false);
        let transition = runtime.dispatch(action).unwrap();
        assert!(!transition.handled && transition.commit.is_none());
        assert!(!transition.view.prediction && transition.view.candidates.is_empty());
        assert!(matches!(
            runtime.dispatch(Action::Select(id)),
            Err(RuntimeError::StaleCandidate)
        ));
        for &value in b"chi" {
            runtime
                .dispatch(Action::Character {
                    value,
                    shift: false,
                })
                .unwrap();
        }
        let selected = runtime.dispatch(Action::SelectHighlighted).unwrap();
        assert_eq!(selected.commit.as_deref(), Some("吃"));
    }
}

#[test]
fn next_word_prediction_space_opt_out_keeps_tap_and_digit_selection() {
    for tap in [false, true] {
        let (_directory, mut runtime) = prediction_runtime();
        runtime.set_prediction_space_selects(false);
        let action = if tap {
            Action::Select(runtime.view().candidates[1].id)
        } else {
            Action::Character {
                value: b'2',
                shift: false,
            }
        };
        let selected = runtime.dispatch(action).unwrap();
        assert_eq!(selected.commit.as_deref(), Some("好"));
    }
}

#[test]
fn next_word_prediction_passes_return_and_digits_past_the_page_to_the_editor() {
    for action in [
        Action::Command(Command::CommitRaw),
        Action::Character {
            value: b'5',
            shift: false,
        },
        Action::Command(Command::Backspace),
        Action::Finish,
    ] {
        let (_directory, mut runtime) = prediction_runtime();
        let transition = runtime.dispatch(action).unwrap();
        assert!(!transition.handled && transition.commit.is_none());
        assert!(transition.view.candidates.is_empty());
    }
}

/// 联想候选栏上的关闭键（#10078）送 Cancel：建议清空、报已处理，宿主因此不往编辑器补任何字符。
#[test]
fn next_word_prediction_cancel_clears_suggestions_without_reaching_the_editor() {
    let (_directory, mut runtime) = prediction_runtime();
    let id = runtime.view().candidates[0].id;
    let transition = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(transition.handled && transition.commit.is_none());
    assert!(transition.view.candidates.is_empty());
    assert!(!transition.view.prediction);
    assert!(runtime.is_idle() && !runtime.has_composition());
    assert!(matches!(
        runtime.dispatch(Action::Select(id)),
        Err(RuntimeError::StaleCandidate)
    ));
}

#[test]
fn next_word_prediction_does_not_survive_focus_or_a_new_generation() {
    let (_directory, mut runtime) = prediction_runtime();
    let id = runtime.view().candidates[0].id;
    runtime
        .dispatch(Action::Character {
            value: b'n',
            shift: false,
        })
        .unwrap();
    assert!(matches!(
        runtime.dispatch(Action::Select(id)),
        Err(RuntimeError::StaleCandidate)
    ));
    let (_directory, mut runtime) = prediction_runtime();
    let transition = runtime.focus(false).unwrap();
    assert!(transition.commit.is_none() && transition.view.candidates.is_empty());
}

#[test]
fn next_word_prediction_privacy_gate_clears_and_suppresses_suggestions_immediately() {
    let (_directory, mut runtime) = prediction_runtime();
    let id = runtime.view().candidates[0].id;
    runtime.set_prediction_allowed(false).unwrap();
    assert!(runtime.view().candidates.is_empty());
    assert!(matches!(
        runtime.dispatch(Action::Select(id)),
        Err(RuntimeError::StaleCandidate)
    ));
    for value in b"chi" {
        runtime
            .dispatch(Action::Character {
                value: *value,
                shift: false,
            })
            .unwrap();
    }
    let id = runtime
        .view()
        .candidates
        .iter()
        .find(|row| row.text == "吃")
        .unwrap()
        .id;
    assert_eq!(
        runtime
            .dispatch(Action::Select(id))
            .unwrap()
            .commit
            .as_deref(),
        Some("吃")
    );
    assert!(runtime.view().candidates.is_empty());
}

#[test]
fn next_word_prediction_leaves_navigation_and_shortcuts_to_the_editor() {
    for (index, action) in [
        Action::NextCandidate,
        Action::PreviousCandidate,
        Action::NextPage,
        Action::PreviousPage,
        Action::FirstCandidateOrHome,
        Action::LastCandidate,
        Action::Command(Command::MoveRight),
        Action::Command(Command::ConversionLeft),
        Action::SegmentMoveLeft,
        Action::SegmentMoveRight,
    ]
    .into_iter()
    .enumerate()
    {
        let (_directory, mut runtime) = prediction_runtime();
        runtime.set_left_right_navigation(true);
        let transition = runtime.dispatch(action).unwrap();
        assert!(
            !transition.handled && transition.commit.is_none(),
            "action {index}"
        );
        assert!(transition.view.candidates.is_empty(), "action {index}");
    }
}

#[test]
fn next_word_prediction_is_not_held_as_a_phrase_piece() {
    let (_directory, mut runtime) = prediction_runtime();
    runtime.set_phrase_preedit(true);
    let composition_epoch = runtime.composition_epoch();
    let id = runtime.view().candidates[0].id;
    let transition = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(transition.commit.as_deref(), Some("饭"));
    assert!(transition.view.editing_text.is_empty());
    assert!(runtime.is_idle());
    assert_eq!(runtime.composition_epoch(), composition_epoch);
    assert!(runtime.focus(false).unwrap().commit.is_none());
}

#[test]
fn super_jianpin_capital_word_uses_literal_candidates_and_space_commit() {
    for scheme in [0, 1] {
        let directory = tempfile::tempdir().unwrap();
        let mut options = real_engine_options(directory.path());
        options.scheme = scheme;
        let session = msime_engine::host::Session::new(&options).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        for text in ["JIT", "JSON"] {
            for byte in text.bytes() {
                let transition = runtime
                    .dispatch(Action::Character {
                        value: byte,
                        shift: true,
                    })
                    .unwrap();
                assert!(transition.handled && transition.commit.is_none());
            }
            assert_eq!(runtime.view().local_mode, "none");
            assert_eq!(runtime.view().editing_text, text);
            assert_eq!(texts(&runtime.view()), [text]);
            let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
            assert_eq!(committed.commit.as_deref(), Some(text));
            assert!(committed.view.editing_text.is_empty());
        }
        for byte in b"JIT" {
            runtime
                .dispatch(Action::Character {
                    value: *byte,
                    shift: true,
                })
                .unwrap();
        }
        let erased = runtime
            .dispatch(Action::Command(Command::Backspace))
            .unwrap();
        assert_eq!(erased.view.editing_text, "JI");
        assert_eq!(erased.view.local_mode, "none");
        let committed = runtime
            .dispatch(Action::Command(Command::CommitRaw))
            .unwrap();
        assert_eq!(committed.commit.as_deref(), Some("JI"));
    }
}

#[test]
fn temporary_japanese_long_vowels_are_spelling_on_both_host_routes() {
    for scheme in [0, 1] {
        for punctuation_route in [false, true] {
            let directory = tempfile::tempdir().unwrap();
            let mut options = real_engine_options(directory.path());
            options.scheme = scheme;
            let session = msime_engine::host::Session::new(&options).unwrap();
            let mut runtime = Runtime::new(session, 6).unwrap();
            runtime.focus(true).unwrap();
            runtime
                .dispatch(Action::Character {
                    value: b'R',
                    shift: true,
                })
                .unwrap();
            for byte in b"ko-hi-" {
                let action = if punctuation_route && *byte == b'-' {
                    Action::Punctuation(*byte)
                } else {
                    Action::Character {
                        value: *byte,
                        shift: false,
                    }
                };
                let transition = runtime.dispatch(action).unwrap();
                assert!(transition.handled, "{scheme}, {punctuation_route}, {byte}");
                assert!(transition.commit.is_none(), "{transition:?}");
                assert_eq!(transition.view.local_mode, "temporary_japanese");
            }
            let view = runtime.view();
            assert_eq!(view.editing_text, "Rko-hi-");
            assert_eq!(view.scheme, scheme);
            let candidate = view
                .candidates
                .iter()
                .find(|row| row.text == "コーヒー")
                .unwrap();
            let transition = runtime.dispatch(Action::Select(candidate.id)).unwrap();
            assert_eq!(transition.commit.as_deref(), Some("コーヒー"));
            assert_eq!(transition.view.scheme, scheme);
            assert_eq!(transition.view.local_mode, "none");
        }
    }
}

/// #10731：辅助码前导键进了视图，宿主画按键原文时才能把它插回去；两位码齐了就从 JSON 里消失。
#[test]
fn helpcode_trigger_reaches_the_view_json() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.helpcode = true;
    options.helpcode_trigger_key = Some(b';');
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    let mut press = |value: u8| {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap()
    };
    press(b'n');
    let typed = press(b'i');
    assert!(serde_json::to_value(&typed.view).unwrap()["helpcode_trigger"].is_null());
    let entered = press(b';');
    assert!(entered.handled);
    assert_eq!(entered.view.editing_text, "ni");
    assert_eq!(entered.view.preedit, "ni;");
    assert_eq!(entered.view.preedit_caret, 3);
    assert_eq!(
        serde_json::to_value(&entered.view).unwrap()["helpcode_trigger"],
        serde_json::json!({"key": ";", "position": 2})
    );
    let one = press(b'f');
    assert_eq!(one.view.editing_text, "niF");
    assert_eq!(one.view.preedit, "ni';F");
    let two = press(b'r');
    assert_eq!(two.view.helpcode_trigger, None);
    assert!(serde_json::to_value(&two.view)
        .unwrap()
        .get("helpcode_trigger")
        .is_none());
}

#[test]
fn bare_shortcut_rejected_capitals_stay_in_the_runtime_composition() {
    for (entry, continuation) in [(b'U', b'V'), (b'U', b'I'), (b'K', b'A'), (b'T', b'A')] {
        let directory = tempfile::tempdir().unwrap();
        let session =
            msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        runtime
            .dispatch(Action::Character {
                value: entry,
                shift: true,
            })
            .unwrap();
        let transition = runtime
            .dispatch(Action::Character {
                value: continuation,
                shift: true,
            })
            .unwrap();
        let expected = String::from_utf8(vec![entry, continuation]).unwrap();
        assert!(transition.handled);
        assert!(transition.commit.is_none());
        assert_eq!(transition.view.local_mode, "none");
        assert_eq!(transition.view.editing_text, expected);
        let erased = runtime
            .dispatch(Action::Command(Command::Backspace))
            .unwrap();
        assert!(erased.commit.is_none());
        assert_eq!(erased.view.editing_text, (entry as char).to_string());
        assert_eq!(erased.view.local_mode, "none");
        let committed = runtime
            .dispatch(Action::Command(Command::CommitRaw))
            .unwrap();
        assert_eq!(
            committed.commit.as_deref(),
            Some((entry as char).to_string().as_str())
        );
    }
}

/// #10123：Shift 字母入口后只打了字母，模式不收的字母让整串留在 runtime 的组字里，驼峰英文不会中途上屏。
#[test]
fn camel_case_after_a_shortcut_entry_stays_in_the_runtime_composition() {
    for text in ["TextBlock", "TxB", "UbU", "Ui", "Uq", "KaA"] {
        let directory = tempfile::tempdir().unwrap();
        let session =
            msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        type_characters(&mut runtime, text);
        let view = runtime.view();
        assert_eq!(view.local_mode, "none", "{text}");
        assert_eq!(view.editing_text, text);
        let committed = runtime
            .dispatch(Action::Command(Command::CommitRaw))
            .unwrap();
        assert_eq!(committed.commit.as_deref(), Some(text));
    }
}

#[test]
fn rejected_local_key_commits_the_prefix_and_passes_the_current_key_to_the_host() {
    for (entry, spelling, rejected) in [
        (b'U', "0", b'I'),
        (b'U', "0", b'g'),
        (b'E', "", b'1'),
        (b'U', "", b'!'),
    ] {
        let directory = tempfile::tempdir().unwrap();
        let session =
            msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        runtime
            .dispatch(Action::Character {
                value: entry,
                shift: true,
            })
            .unwrap();
        type_characters(&mut runtime, spelling);
        let transition = runtime
            .dispatch(Action::Character {
                value: rejected,
                shift: rejected.is_ascii_uppercase(),
            })
            .unwrap();
        assert!(!transition.handled);
        assert_eq!(
            transition.commit.as_deref(),
            Some(format!("{}{spelling}", entry as char).as_str())
        );
        assert_eq!(transition.view.local_mode, "none");
        assert!(transition.view.editing_text.is_empty());
        assert!(transition.view.candidates.is_empty());
    }
}

#[test]
fn direct_local_caret_preserves_the_mode_through_runtime_edits() {
    let directory = tempfile::tempdir().unwrap();
    let session = msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
        .dispatch(Action::Character {
            value: b'U',
            shift: true,
        })
        .unwrap();
    type_characters(&mut runtime, "0041");
    runtime.set_caret(Some(0)).unwrap();

    let inserted = character(&mut runtime, b'+');

    assert!(
        inserted.handled && inserted.commit.is_none(),
        "{inserted:?}"
    );
    assert_eq!(inserted.view.editing_text, "U+0041");
    assert_eq!(inserted.view.caret_position, 2);
    assert_eq!(texts(&inserted.view)[0], "A");
    runtime.set_caret(Some(0)).unwrap();
    let deleted = runtime
        .dispatch(Action::Command(Command::DeleteForward))
        .unwrap();
    assert!(deleted.handled && deleted.commit.is_none());
    assert_eq!(deleted.view.editing_text, "U0041");
    assert_eq!(deleted.view.caret_position, 1);
    assert_eq!(texts(&deleted.view)[0], "A");
    let committed = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(committed.commit.as_deref(), Some("U0041"));
    assert!(committed.view.editing_text.is_empty());
}

#[test]
fn caret_rejected_local_keys_keep_the_commit_and_pass_the_key_to_the_host() {
    for (entry, spelling, rejected) in [(b'E', "ab", b'1'), (b'U', "0041", b'g')] {
        let directory = tempfile::tempdir().unwrap();
        let session =
            msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        runtime
            .dispatch(Action::Character {
                value: entry,
                shift: true,
            })
            .unwrap();
        for value in spelling.bytes() {
            runtime
                .dispatch(Action::Character {
                    value,
                    shift: false,
                })
                .unwrap();
        }
        runtime
            .dispatch(Action::Command(Command::MoveHome))
            .unwrap();

        let transition = runtime
            .dispatch(Action::Character {
                value: rejected,
                shift: false,
            })
            .unwrap();
        assert!(!transition.handled);
        assert_eq!(
            transition.commit,
            Some(format!("{}{spelling}", entry as char))
        );
        assert_eq!(transition.view.local_mode, "none");
        assert!(transition.view.editing_text.is_empty());
        assert!(transition.view.candidates.is_empty());
    }
}

#[test]
fn local_mode_punctuation_action_still_commits_the_prefix_with_chinese_punctuation() {
    let directory = tempfile::tempdir().unwrap();
    let session = msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
        .dispatch(Action::Character {
            value: b'U',
            shift: true,
        })
        .unwrap();
    let transition = runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    assert!(transition.handled);
    assert_eq!(transition.commit.as_deref(), Some("U。"));
    assert_eq!(transition.view.local_mode, "none");
}

#[test]
fn unicode_mode_digits_compose_a_code_point_rather_than_picking_a_candidate() {
    let directory = tempfile::tempdir().unwrap();
    let session = msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();

    let shift_u = runtime
        .dispatch(Action::Character {
            value: b'U',
            shift: true,
        })
        .unwrap();
    assert_eq!(shift_u.view.local_mode, "unicode");

    for value in *b"4e2d" {
        let transition = runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
        // A digit read as a candidate index would commit here and leave the mode.
        assert!(
            transition.commit.is_none(),
            "{} committed instead of extending the code point",
            value as char
        );
        assert_eq!(transition.view.local_mode, "unicode");
    }
    assert_eq!(runtime.view().editing_text, "U4e2d");
    assert!(runtime
        .view()
        .candidates
        .iter()
        .any(|candidate| candidate.text == "中"));
}

/// Korean syllables commit themselves as the next one starts, and every way out of a syllable - Space, Enter, a digit, punctuation, leaving the client - commits it rather than dropping it. With no candidates, the navigation keys have nothing to do and go back to the host.
#[test]
fn korean_syllables_commit_through_the_runtime_without_candidates() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.scheme = KOREAN_SCHEME;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    let character = |runtime: &mut Runtime, value: u8| {
        runtime
            .dispatch(Action::Character {
                value,
                shift: value.is_ascii_uppercase(),
            })
            .unwrap()
    };

    let mut committed = String::new();
    for value in *b"dkssud" {
        let transition = character(&mut runtime, value);
        assert!(transition.handled);
        committed.push_str(transition.commit.as_deref().unwrap_or_default());
    }
    assert_eq!(committed, "안");
    let view = runtime.view();
    assert_eq!(view.scheme, KOREAN_SCHEME);
    assert_eq!(runtime.scheme(), KOREAN_SCHEME);
    assert_eq!(view.preedit, "녕");
    assert_eq!(view.reading, "녕");
    assert_eq!(view.editing_text, "sud");
    assert!(view.candidates.is_empty());
    assert_eq!(view.page_count, 0);
    assert!(runtime.online_query().unwrap().is_none());
    assert!(!runtime.punctuation_host_context_available(false));

    // Candidate navigation has no list to move through and does not eat the key.
    for action in [
        Action::NextPage,
        Action::PreviousPage,
        Action::NextCandidate,
        Action::PreviousCandidate,
        Action::FirstCandidate,
        Action::LastCandidate,
    ] {
        let transition = runtime.dispatch(action).unwrap();
        assert!(!transition.handled);
        assert!(transition.commit.is_none());
        assert_eq!(transition.view.preedit, "녕");
    }

    // Space picks the highlighted candidate elsewhere; here it commits the syllable and passes through.
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(!space.handled);
    assert_eq!(space.commit.as_deref(), Some("녕"));
    assert_eq!(
        space.commit_context.as_ref().map(|context| context.scheme),
        Some(KOREAN_SCHEME)
    );
    assert_eq!(space.view.editing_text, "");

    // A digit is not a candidate key: it commits the syllable and the host inserts it.
    character(&mut runtime, b'r');
    character(&mut runtime, b'k');
    let digit = character(&mut runtime, b'1');
    assert!(!digit.handled);
    assert_eq!(digit.commit.as_deref(), Some("가"));

    // Punctuation typed as a character goes the punctuation route and stays ASCII.
    character(&mut runtime, b'r');
    character(&mut runtime, b'k');
    let period = character(&mut runtime, b'.');
    assert!(period.handled);
    assert_eq!(period.commit.as_deref(), Some("가."));
    character(&mut runtime, b'r');
    character(&mut runtime, b'k');
    let comma = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert_eq!(comma.commit.as_deref(), Some("가,"));
    let idle = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert!(!idle.handled && idle.commit.is_none());

    // Enter commits and passes through; Escape discards.
    character(&mut runtime, b'R');
    character(&mut runtime, b'k');
    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert!(!enter.handled);
    assert_eq!(enter.commit.as_deref(), Some("까"));
    character(&mut runtime, b'r');
    let escape = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(escape.handled && escape.commit.is_none());

    // Leaving the client commits the open syllable.
    character(&mut runtime, b'g');
    character(&mut runtime, b'k');
    let left = runtime.focus(false).unwrap();
    assert_eq!(left.commit.as_deref(), Some("하"));
    assert_eq!(left.view.editing_text, "");
    // Nothing composing: leaving commits nothing.
    runtime.focus(true).unwrap();
    assert!(runtime.focus(false).unwrap().commit.is_none());
    // Attaching a new client discards a syllable left open in the previous one instead of writing it into the new client.
    runtime.focus(true).unwrap();
    character(&mut runtime, b'g');
    character(&mut runtime, b'k');
    let attached = runtime.focus(true).unwrap();
    assert!(attached.commit.is_none());
    assert_eq!(attached.view.editing_text, "");
}

/// Tab and Shift+Tab page the candidate list, so with no candidates on screen the paging actions must not eat the key: the host has to insert the Tab or move focus as it would without the input method.
#[test]
fn idle_paging_passes_through_on_pinyin() {
    let assert_passes_through = |runtime: &mut Runtime<Fixture>| {
        for action in [Action::NextPage, Action::PreviousPage] {
            let transition = runtime.dispatch(action).unwrap();
            assert!(!transition.handled);
            assert!(transition.commit.is_none());
            assert!(transition.view.candidates.is_empty());
            assert_eq!(transition.view.preedit, "");
            assert_eq!(transition.view.reading, "");
            assert_eq!(transition.view.editing_text, "");
        }
    };

    // Focused with nothing typed.
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    assert_eq!(runtime.view().scheme, 0);
    assert_passes_through(&mut runtime);

    // Right after a commit the list is gone again, and paging must not reach back into it.
    let typed = type_key(&mut runtime);
    assert!(typed.handled);
    assert!(!typed.view.candidates.is_empty());
    let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("candidate-0"));
    assert!(committed.view.candidates.is_empty());
    assert_eq!(committed.view.reading, "");
    assert_passes_through(&mut runtime);
}

/// A host that draws half-composed phrases itself still receives every finished Korean syllable as a commit: the syllable is text, not a piece of a phrase.
#[test]
fn korean_syllables_are_never_held_as_a_phrase_prefix() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.scheme = KOREAN_SCHEME;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    assert_eq!(runtime.set_phrase_preedit(true), None);
    runtime.focus(true).unwrap();
    let mut commits = Vec::new();
    for value in *b"rksk" {
        let transition = runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
        assert!(transition.handled);
        assert_eq!(transition.view.phrase_prefix, "");
        commits.extend(transition.commit);
    }
    assert_eq!(commits, ["가"]);
    assert_eq!(runtime.view().preedit, "나");
}

fn korean_runtime(directory: &std::path::Path) -> Runtime {
    let mut options = real_engine_options(directory);
    options.scheme = KOREAN_SCHEME;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

#[test]
fn korean_romaja_focus_commits_the_reading_and_new_client_discards_old_keys() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.scheme = KOREAN_SCHEME;
    options.korean_layout = 1;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    assert_eq!(runtime.set_phrase_preedit(true), None);
    runtime.focus(true).unwrap();
    let mut committed = String::new();
    for value in *b"hangug" {
        let result = runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
        assert!(result.handled);
        assert!(result.view.phrase_prefix.is_empty());
        committed.push_str(result.commit.as_deref().unwrap_or_default());
    }
    assert_eq!(committed, "한");
    assert_eq!(runtime.view().preedit, "국");
    let blur = runtime.focus(false).unwrap();
    assert_eq!(blur.commit.as_deref(), Some("국"));
    assert!(blur.view.editing_text.is_empty());
    runtime.focus(true).unwrap();
    for value in *b"bang" {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
    assert_eq!(runtime.view().preedit, "방");
    let attached = runtime.focus(true).unwrap();
    assert!(attached.commit.is_none());
    assert!(attached.view.editing_text.is_empty());
    runtime
        .dispatch(Action::Character {
            value: b'a',
            shift: false,
        })
        .unwrap();
    assert_eq!(runtime.view().preedit, "ㅏ");
    assert!(runtime
        .dispatch(Action::Command(Command::Cancel))
        .unwrap()
        .view
        .preedit
        .is_empty());
}

/// Types `keys` and opens the Hanja list of the syllable they leave composing.
fn open_korean_hanja(runtime: &mut Runtime, keys: &str) -> Transition {
    for value in keys.bytes() {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
    let opened = runtime
        .dispatch(Action::Command(Command::ConvertHanja))
        .unwrap();
    assert!(opened.handled && opened.commit.is_none(), "{keys}");
    opened
}

fn texts(view: &View) -> Vec<String> {
    view.candidates
        .iter()
        .map(|candidate| candidate.text.clone())
        .collect()
}

/// The Hanja list pages and navigates like any candidate list: Space takes the highlighted row, a digit the row on the visible page, and the arrows move the highlight. The table's order is kept.
#[test]
fn a_korean_hanja_list_pages_and_selects_through_the_runtime() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = korean_runtime(directory.path());
    let opened = open_korean_hanja(&mut runtime, "gks");
    assert_eq!(texts(&opened.view)[..3], ["韓", "漢", "寒"]);
    assert_eq!(
        opened.view.candidates[0].annotation,
        "나라 이름 한, 한나라 한"
    );
    assert_eq!(opened.view.preedit, "한");
    assert!(opened.view.page_count > 2);
    assert!(opened.view.candidates[0].highlighted);

    // Next and previous candidate move the highlight; Space commits it.
    runtime.dispatch(Action::NextCandidate).unwrap();
    let moved = runtime.dispatch(Action::NextCandidate).unwrap();
    assert!(moved.handled);
    assert!(moved.view.candidates[2].highlighted);
    runtime.dispatch(Action::PreviousCandidate).unwrap();
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(space.handled);
    assert_eq!(space.commit.as_deref(), Some("漢"));
    assert_eq!(
        space.commit_context.as_ref().map(|context| context.scheme),
        Some(KOREAN_SCHEME)
    );
    assert_eq!(space.view.editing_text, "");
    assert!(space.view.candidates.is_empty());

    // A digit picks from the page on screen, so the Hangul is not committed first and the choice is not lost.
    open_korean_hanja(&mut runtime, "gks");
    let paged = runtime.dispatch(Action::NextPage).unwrap();
    assert_eq!(paged.view.page, 1);
    let second_on_page = paged.view.candidates[1].text.clone();
    let digit = runtime
        .dispatch(Action::Character {
            value: b'2',
            shift: false,
        })
        .unwrap();
    assert!(digit.handled);
    assert_eq!(digit.commit.as_deref(), Some(second_on_page.as_str()));
    assert_eq!(digit.view.editing_text, "");

    // A digit past the end of the page is swallowed and the syllable keeps composing.
    open_korean_hanja(&mut runtime, "rmf");
    let outside = runtime
        .dispatch(Action::Character {
            value: b'9',
            shift: false,
        })
        .unwrap();
    assert!(outside.handled && outside.commit.is_none());
    assert_eq!(outside.view.preedit, "글");
    // 0 is not a selection: it commits the Hangul and goes to the host.
    let zero = runtime
        .dispatch(Action::Character {
            value: b'0',
            shift: false,
        })
        .unwrap();
    assert!(!zero.handled);
    assert_eq!(zero.commit.as_deref(), Some("글"));
}

/// Escape and the trigger close the list and keep the syllable; a letter closes it and keeps composing. Every way of ending without a choice - punctuation, the host's finish key, leaving the client - commits the Hangul, whatever row is highlighted.
#[test]
fn closing_or_finishing_a_korean_hanja_list_keeps_the_hangul() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = korean_runtime(directory.path());

    open_korean_hanja(&mut runtime, "gks");
    let escape = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(escape.handled && escape.commit.is_none());
    assert_eq!(escape.view.preedit, "한");
    assert!(escape.view.candidates.is_empty());
    let toggled = runtime
        .dispatch(Action::Command(Command::ConvertHanja))
        .unwrap();
    assert!(!toggled.view.candidates.is_empty());
    let closed = runtime
        .dispatch(Action::Command(Command::ConvertHanja))
        .unwrap();
    assert!(closed.handled && closed.view.candidates.is_empty());
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    open_korean_hanja(&mut runtime, "gk");
    let letter = runtime
        .dispatch(Action::Character {
            value: b'r',
            shift: false,
        })
        .unwrap();
    assert!(letter.handled && letter.commit.is_none());
    assert_eq!(letter.view.preedit, "학");
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert_eq!(runtime.view().editing_text, "");

    // Punctuation with the second row highlighted.
    open_korean_hanja(&mut runtime, "gks");
    runtime.dispatch(Action::NextCandidate).unwrap();
    let period = runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    assert!(period.handled);
    assert_eq!(period.commit.as_deref(), Some("한."));
    assert!(period.view.candidates.is_empty());

    // The host's finish key with the second row highlighted.
    open_korean_hanja(&mut runtime, "gks");
    runtime.dispatch(Action::NextCandidate).unwrap();
    let finished = runtime.dispatch(Action::Finish).unwrap();
    assert_eq!(finished.commit.as_deref(), Some("한"));
    assert!(finished.view.candidates.is_empty());

    // Leaving the client.
    open_korean_hanja(&mut runtime, "gks");
    runtime.dispatch(Action::NextCandidate).unwrap();
    let left = runtime.focus(false).unwrap();
    assert_eq!(left.commit.as_deref(), Some("한"));
    assert_eq!(left.view.editing_text, "");
    assert!(left.view.candidates.is_empty());
}

/// Attaching a client discards what was composing in the previous one. A Cancel with the Hanja list open only closes the list, so the discard must not stop there and carry the syllable into the new client.
#[test]
fn attaching_a_client_discards_a_syllable_whose_hanja_list_is_open() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = korean_runtime(directory.path());
    open_korean_hanja(&mut runtime, "gks");
    let attached = runtime.focus(true).unwrap();
    assert!(attached.commit.is_none());
    assert_eq!(attached.view.editing_text, "");
    assert_eq!(attached.view.preedit, "");
    assert!(attached.view.candidates.is_empty());
    // The next key starts from nothing rather than finishing 한 into the new client.
    let typed = runtime
        .dispatch(Action::Character {
            value: b'r',
            shift: false,
        })
        .unwrap();
    assert!(typed.commit.is_none());
    assert_eq!(typed.view.preedit, "ㄱ");
}

/// The model reorders Chinese candidates; a Hanja list is a table in frequency order for one syllable and keeps that order, as does the runner-up demotion that only lattice readings are for.
#[test]
fn korean_lists_are_never_reranked_or_demoted() {
    let reordered = |scheme: u8, words: &[&str], sources: Vec<u8>, model: Option<SentenceModel>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme,
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).to_owned()).collect(),
                codes: vec!["gks".into(); words.len()],
                sources,
                ..Fixture::default()
            },
            5,
        )
        .unwrap();
        if let Some(model) = model {
            runtime.set_reranker(Some(Reranker::new(std::sync::Arc::new(model))));
        }
        runtime.focus(true).unwrap();
        runtime
            .dispatch(Action::Character {
                value: b'g',
                shift: false,
            })
            .unwrap();
        texts(&runtime.view())
    };
    let hanja = ["韓", "漢", "寒"];
    let favours_cold = || Some(favouring_model(&['韓', '漢', '寒'], &['寒']));
    // The same rows under a pinyin scheme are reranked, so the model would move 寒 up if Korean let it.
    assert_eq!(
        reordered(0, &hanja, vec![LATTICE_SOURCE; 3], favours_cold()),
        ["寒", "韓", "漢"]
    );
    assert_eq!(
        reordered(
            KOREAN_SCHEME,
            &hanja,
            vec![LATTICE_SOURCE; 3],
            favours_cold()
        ),
        hanja
    );
    // Lattice-sourced sentence rows are demoted behind the first under a pinyin scheme and left alone under Korean.
    // The runtime pages five rows, so the view is the first page.
    let sentences = ["韓國語", "漢國語", "寒國語", "閑國語", "限國語", "國", "語"];
    let sources = || {
        let mut sources = vec![LATTICE_SOURCE; 5];
        sources.extend([0, 0]);
        sources
    };
    assert_eq!(
        reordered(0, &sentences, sources(), None),
        ["韓國語", "漢國語", "寒國語", "國", "語"]
    );
    assert_eq!(
        reordered(KOREAN_SCHEME, &sentences, sources(), None),
        sentences[..5]
    );
}

/// An Engine whose digits end the composition with a commit and are left to the host, as Korean digits are with the Hanja list closed, while it still shows candidates.
struct DigitCommitsEngine {
    reading: String,
}

impl InputEngine for DigitCommitsEngine {
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        let words: Vec<String> = if self.reading.is_empty() {
            Vec::new()
        } else {
            vec!["甲".into(), "乙".into()]
        };
        let count = words.len();
        Ok(EngineSnapshot {
            prediction: false,
            scheme: KOREAN_SCHEME,
            nine_key: false,
            nine_key_spellings: Vec::new(),
            nine_key_reading: String::new(),
            nine_key_single_character: false,
            nine_key_strokes: String::new(),
            candidate_codes: vec![self.reading.clone(); count],
            candidate_annotations: vec![String::new(); count],
            candidate_sources: vec![0; count],
            candidate_positions: vec![0; count],
            candidate_corrected: vec![false; count],
            candidate_answers_key: vec![true; count],
            candidate_list_open: false,
            microsoft_shuangpin: false,
            shuangpin_profile: "xiaohe".into(),
            answered_by_pinyin_fallback: false,
            wubi_unique_four_code: false,
            local_mode: "none".into(),
            spelling_symbols: String::new(),
            dedicated_english: false,
            preedit: self.reading.clone(),
            reading: self.reading.clone(),
            display_reading: self.reading.clone(),
            editing_text: self.reading.clone(),
            caret_position: self.reading.len(),
            helpcode_trigger: None,
            segment_raw_boundaries: Vec::new(),
            candidates: words,
            ..EngineSnapshot::default()
        })
    }
    fn character(&mut self, value: u8, _shift: bool) -> Result<EngineResult, RuntimeError> {
        if value.is_ascii_digit() {
            return Ok(EngineResult {
                handled: false,
                has_commit: true,
                commit: std::mem::take(&mut self.reading),
                diagnostic: String::new(),
            });
        }
        self.reading.push(value as char);
        Ok(empty_result(true))
    }
    fn command(&mut self, _command: Command) -> Result<EngineResult, RuntimeError> {
        self.reading.clear();
        Ok(empty_result(true))
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.reading.clear();
        Ok(EngineResult {
            handled: true,
            has_commit: true,
            commit: ["甲", "乙"][index].to_owned(),
            diagnostic: String::new(),
        })
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.select(index)
    }
    fn punctuation(&mut self, _value: u8) -> Result<EngineResult, RuntimeError> {
        Ok(empty_result(false))
    }
    fn select_edge(
        &mut self,
        index: usize,
        _edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        self.select(index)
    }
}

/// 每页十个时数字键 0 选第十个；每页不到十个时 0 不是选词键，照旧交回宿主，和改动前一样。#6679
#[test]
fn zero_picks_the_tenth_candidate_only_on_a_page_of_ten() {
    let words: Vec<String> = (1..=12).map(|index| format!("词{index}")).collect();
    let type_h = |runtime: &mut Runtime<Fixture>| {
        runtime
            .dispatch(Action::Character {
                value: b'h',
                shift: false,
            })
            .unwrap();
    };
    let zero = Action::Character {
        value: b'0',
        shift: false,
    };

    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: words.clone(),
            ..Fixture::default()
        },
        10,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    type_h(&mut runtime);
    assert_eq!(runtime.view().candidates.len(), 10);
    let picked = runtime.dispatch(zero).unwrap();
    assert!(picked.handled);
    assert_eq!(picked.commit.as_deref(), Some("词10"));

    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words,
            ..Fixture::default()
        },
        9,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    type_h(&mut runtime);
    let passed = runtime
        .dispatch(Action::Character {
            value: b'0',
            shift: false,
        })
        .unwrap();
    assert!(!passed.handled);
    assert!(passed.commit.is_none());
    assert_eq!(runtime.view().candidates.len(), 9);
}

#[test]
fn page_size_accepts_one_to_ten() {
    assert!(matches!(
        Runtime::new(Fixture::default(), 0),
        Err(RuntimeError::InvalidPageSize)
    ));
    assert!(matches!(
        Runtime::new(Fixture::default(), 11),
        Err(RuntimeError::InvalidPageSize)
    ));
    let mut runtime = Runtime::new(Fixture::default(), 10).unwrap();
    assert!(runtime.set_page_size(10).is_ok());
    assert!(matches!(
        runtime.set_page_size(11),
        Err(RuntimeError::InvalidPageSize)
    ));
}

/// 引擎的首屏门槛问的是「首页放得下几行」，和分页同源。宿主在 fcitx5 的「9 个候选」这类菜单里改了每页候选数时不会重建引擎，不在这里下发，门槛就一直是重建时那一份：每页从 6 改成 9，有 6 到 8 个精确同音词的输入整组补全词都被丢掉，而窗口其实有 9 个座位。
#[test]
fn resizing_the_page_tells_the_engine_its_first_page_gate() {
    let mut runtime = Runtime::new(Fixture::default(), 6).unwrap();
    assert_eq!(runtime.engine.first_page_rows, 6);
    runtime.set_page_size(9).unwrap();
    assert_eq!(runtime.engine.first_page_rows, 9);
    runtime.set_page_size(3).unwrap();
    assert_eq!(runtime.engine.first_page_rows, 3);
}

/// 建立 runtime 和换引擎时同样要把分页交给引擎，不靠调用方在引擎选项里另设一份。原先只有 `set_page_size` 下发：直接 `Runtime::new(engine, 9)` 的示例、测试和评测工具（`convert_eval`、`parity.rs`）分页是 9，引擎的门槛却停在 `prepare_options` 的默认 6 行，有 6 到 8 个精确同音词的输入首页和任何宿主都不一样。
#[test]
fn constructing_or_replacing_the_engine_tells_it_the_first_page_gate() {
    let runtime = Runtime::new(Fixture::default(), 9).unwrap();
    assert_eq!(runtime.engine.first_page_rows, 9);
    let mut runtime =
        Runtime::new_with_touch_layout(Fixture::default(), 7, TouchKeyboardLayout::NineKey)
            .unwrap();
    assert_eq!(runtime.engine.first_page_rows, 7);
    runtime.replace_engine(Fixture::default(), 5).unwrap();
    assert_eq!(runtime.engine.first_page_rows, 5);
    runtime
        .replace_engine_with_touch_layout(Fixture::default(), 8, TouchKeyboardLayout::TwentySixKey)
        .unwrap();
    assert_eq!(runtime.engine.first_page_rows, 8);
    // 页数和原来相同时 `set_page_size` 什么也不做，换上来的引擎照样不能留在 0。
    runtime.replace_engine(Fixture::default(), 8).unwrap();
    assert_eq!(runtime.engine.first_page_rows, 8);
}

/// A digit the Engine already answered with a commit is not also a page selection: selecting would replace the commit, and the text it carried - a Korean syllable - would be lost.
#[test]
fn a_digit_that_already_committed_is_not_also_a_selection() {
    let mut runtime = Runtime::new(
        DigitCommitsEngine {
            reading: String::new(),
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    runtime
        .dispatch(Action::Character {
            value: b'x',
            shift: false,
        })
        .unwrap();
    assert_eq!(runtime.view().candidates.len(), 2);
    let digit = runtime
        .dispatch(Action::Character {
            value: b'1',
            shift: false,
        })
        .unwrap();
    assert!(!digit.handled);
    assert_eq!(digit.commit.as_deref(), Some("x"));
    assert!(digit.view.candidates.is_empty());
}

/// A digit the scheme spells with is never a page selection, even when the Engine lets it go with candidates showing; outside a local mode the spelling symbols are the scheme's own keys (a Zhuyin tone or phonetic key, a VNI mark).
#[test]
fn a_spelling_digit_the_engine_let_go_is_not_a_selection() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    runtime.engine.spelling_symbols = "0123456789".into();
    for value in *b"ab" {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
    assert!(!runtime.view().candidates.is_empty());
    let digit = runtime
        .dispatch(Action::Character {
            value: b'2',
            shift: false,
        })
        .unwrap();
    assert!(!digit.handled);
    assert!(digit.commit.is_none());
    assert_eq!(digit.view.editing_text, "ab");

    // The same digit picks the row once the scheme no longer spells with it; the next key's snapshot is where the runtime learns that.
    runtime.engine.spelling_symbols.clear();
    runtime
        .dispatch(Action::Character {
            value: b'c',
            shift: false,
        })
        .unwrap();
    let picked = runtime
        .dispatch(Action::Character {
            value: b'2',
            shift: false,
        })
        .unwrap();
    assert_eq!(picked.commit.as_deref(), Some("candidate-1"));
}

fn generated_mode_runtime(directory: &std::path::Path) -> Runtime {
    let mut options = real_engine_options(directory);
    options.local_expression = true;
    options.local_command = true;
    options.local_mention = true;
    options.mention_entries = vec![msime_engine::MentionEntry {
        phone: String::new(),
        text: "张三".into(),
        key: "zhang'san".into(),
    }];
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

fn character(runtime: &mut Runtime, value: u8) -> Transition {
    runtime
        .dispatch(Action::Character {
            value,
            shift: value.is_ascii_uppercase(),
        })
        .unwrap()
}

#[test]
fn literal_capitals_survive_runtime_space_selection_with_lowercase_chinese() {
    for (scheme, input, expected) in [
        (0, "Fnihao", "F你好"),
        (1, "Fnihc", "F你好"),
        (0, "NIHAO", "NIHAO"),
        (1, "NIHC", "NIHC"),
    ] {
        let directory = tempfile::tempdir().unwrap();
        let mut options = real_engine_options(directory.path());
        options.scheme = scheme;
        rusqlite::Connection::open(std::path::Path::new(&options.dictionaries).join(msime_engine::assets::MAIN_DICTIONARY))
            .unwrap()
            .execute_batch("CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER); INSERT INTO tbl_2_n VALUES('ni''hao','nh','你好',100);")
            .unwrap();
        let session = msime_engine::host::Session::new(&options).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        for value in input.bytes() {
            let transition = character(&mut runtime, value);
            assert!(transition.handled && transition.commit.is_none());
        }
        assert_eq!(runtime.view().candidates[0].text, expected);
        let selected = runtime.dispatch(Action::SelectHighlighted).unwrap();
        assert_eq!(selected.commit.as_deref(), Some(expected));
        assert!(selected.view.editing_text.is_empty());
    }
}

#[test]
fn mention_places_switch_on_live_and_carry_their_parent() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    character(&mut runtime, b'@');
    for value in *b"shenzhen" {
        character(&mut runtime, value);
    }
    assert!(runtime
        .view()
        .candidates
        .iter()
        .all(|candidate| candidate.text != "深圳市"));
    runtime.set_mention_places(true).unwrap();
    let view = runtime.view();
    assert_eq!(view.candidates[0].text, "深圳市");
    assert_eq!(view.candidates[0].annotation, "广东省");
    assert_eq!(view.candidates[0].code, "shen'zhen'shi");
    runtime.set_mention_places(false).unwrap();
    assert!(runtime
        .view()
        .candidates
        .iter()
        .all(|candidate| candidate.text != "深圳市"));
}

// The operators of the expression mode arrive as punctuation on hosts that classify Shift+= and Shift+8 that way. The runtime finishes a composition before it translates punctuation, which here would commit the half-typed expression; the Engine's `spelling_symbols` is what routes them back to the Engine as characters.
#[test]
fn expression_operators_sent_as_punctuation_extend_the_expression() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    let entered = character(&mut runtime, b'V');
    assert_eq!(entered.view.local_mode, "expression");
    assert_eq!(entered.view.spelling_symbols, "0123456789+-*/.()%^#$&");
    character(&mut runtime, b'1');
    for (action, value) in [
        (Action::Punctuation(b'+'), b'2'),
        (Action::PunctuationAscii(b'*'), b'3'),
        (Action::Punctuation(b'('), b'4'),
    ] {
        let transition = runtime.dispatch(action).unwrap();
        assert!(transition.handled && transition.commit.is_none());
        assert_eq!(transition.view.local_mode, "expression");
        // A digit is input here, never a candidate shortcut.
        let transition = character(&mut runtime, value);
        assert!(transition.commit.is_none(), "{value} picked a candidate");
    }
    runtime.dispatch(Action::Punctuation(b')')).unwrap();
    assert_eq!(runtime.view().editing_text, "V1+2*3(4)");
    assert!(runtime.online_query().unwrap().is_none());

    // A mark the mode does not spell with still ends the composition.
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    character(&mut runtime, b'V');
    for value in *b"2*3" {
        character(&mut runtime, value);
    }
    assert_eq!(runtime.view().candidates[0].text, "6");
    let committed = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("6，"));
    let context = committed.commit_context.unwrap();
    assert_eq!(context.local_mode, "expression");
    assert!(!context.typing_statistics);
    assert_eq!(committed.view.local_mode, "none");
}

// The apostrophe is no spelling symbol, so a host may send it as punctuation; after a unit it separates the target instead of finishing the expression.
#[test]
fn an_apostrophe_after_a_unit_separates_the_target_on_every_route() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    for action in [
        Action::Punctuation(b'\''),
        Action::PunctuationAscii(b'\''),
        Action::Character {
            value: b'\'',
            shift: false,
        },
    ] {
        character(&mut runtime, b'V');
        for value in *b"3jin" {
            character(&mut runtime, value);
        }
        let separated = runtime.dispatch(action).unwrap();
        assert!(separated.handled && separated.commit.is_none());
        character(&mut runtime, b'g');
        assert_eq!(runtime.view().editing_text, "V3jin'g");
        assert_eq!(runtime.view().candidates[0].text, "1500克");
        assert!(runtime.online_query().unwrap().is_none());
        assert!(runtime.command_translation().is_none());
        runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    }
    // Before any unit the apostrophe is still the mark that ends the expression.
    character(&mut runtime, b'V');
    character(&mut runtime, b'3');
    let highlighted = runtime.view().candidates[0].text.clone();
    let committed = runtime.dispatch(Action::PunctuationAscii(b'\'')).unwrap();
    assert_eq!(committed.commit, Some(format!("{highlighted}'")));
    assert_eq!(committed.view.local_mode, "none");
}

// `/fy` hands its English to the host as a request of its own and takes the answer back as a row that commits it, under the runtime's generation guard.
#[test]
fn the_translate_command_round_trips_through_the_runtime() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    character(&mut runtime, b'/');
    assert!(runtime.command_translation().is_none());
    for value in *b"fyhello" {
        character(&mut runtime, value);
    }
    runtime.dispatch(Action::Punctuation(b'\'')).unwrap();
    for value in *b"world" {
        character(&mut runtime, value);
    }
    assert!(runtime.online_query().unwrap().is_none());
    let query = runtime
        .command_translation()
        .expect("a translation request");
    assert_eq!(query.text, "hello world");
    assert_eq!(query.generation, runtime.generation());

    let mut stale = query.clone();
    stale.generation -= 1;
    assert!(!runtime
        .apply_command_translation(&stale, "你好世界")
        .unwrap());
    assert!(!runtime.apply_command_translation(&query, "").unwrap());
    let before = runtime.view().candidates[0].id;
    assert!(runtime
        .apply_command_translation(&query, "你好世界")
        .unwrap());
    let view = runtime.view();
    assert_eq!(view.candidates[0].text, "你好世界");
    assert_eq!(view.candidates[0].annotation, "翻译");
    assert_eq!(view.candidates[1].text, "hello world");
    assert!(view.candidates[0].translation.is_none());
    // The identity moved on, so the old page's first ID cannot pick the new first row.
    assert_ne!(view.candidates[0].id, before);
    // A second answer for the same request is stale.
    assert!(!runtime.apply_command_translation(&query, "你好").unwrap());
    // Answered, the text is not asked for again when the host plans requests for the new view.
    assert!(runtime.command_translation().is_none());
    let picked = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(picked.commit.as_deref(), Some("你好世界"));
    assert_eq!(picked.view.local_mode, "none");

    // A host that forwards the request through its candidate translation path hands the answer back the same way, and it still becomes the row rather than a gloss.
    character(&mut runtime, b'/');
    for value in *b"fycat" {
        character(&mut runtime, value);
    }
    let query = runtime
        .command_translation()
        .expect("a translation request");
    assert!(runtime.apply_translations(query.generation, [("cat".to_owned(), "猫".to_owned())]));
    let view = runtime.view();
    assert_eq!(view.candidates[0].text, "猫");
    assert!(view.candidates.iter().all(|row| row.translation.is_none()));
    // Glosses for other text stay glosses.
    let generation = runtime.generation();
    assert!(runtime.apply_translations(generation, [("猫".to_owned(), "cat".to_owned())]));
    assert_eq!(
        runtime.view().candidates[0].translation.as_deref(),
        Some("cat")
    );
}

#[test]
fn command_translation_does_not_change_engine_after_generation_exhaustion() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    character(&mut runtime, b'/');
    for value in *b"fyhello" {
        character(&mut runtime, value);
    }
    let mut query = runtime.command_translation().unwrap();
    runtime.generation = u64::MAX;
    query.generation = u64::MAX;
    let before = runtime.engine.snapshot().unwrap().candidates;

    assert!(matches!(
        runtime.apply_command_translation(&query, "合成译文"),
        Err(RuntimeError::IdentityExhausted)
    ));
    assert_eq!(runtime.engine.snapshot().unwrap().candidates, before);
}

// A mark on a bare `/` or `@` is punctuation on every route: the mode ends and nothing from its list is committed.
#[test]
fn a_mark_on_a_bare_slash_or_at_is_not_a_pick() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    for (open, action, expected) in [
        (b'/', Action::Punctuation(b'/'), "//"),
        (b'/', Action::Punctuation(b','), "/，"),
        (b'/', Action::PunctuationAscii(b','), "/,"),
        (
            b'/',
            Action::Character {
                value: b'/',
                shift: false,
            },
            "//",
        ),
        (b'@', Action::Punctuation(b'@'), "@@"),
    ] {
        assert_eq!(character(&mut runtime, open).view.editing_text.len(), 1);
        let ended = runtime.dispatch(action).unwrap();
        assert!(ended.handled);
        assert_eq!(ended.commit.as_deref(), Some(expected));
        assert_eq!(ended.view.local_mode, "none");
    }
    // Space still takes the first row, and Enter the literal prefix.
    character(&mut runtime, b'/');
    let first = runtime.view().candidates[0].text.clone();
    let picked = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(picked.commit, Some(first));
    character(&mut runtime, b'/');
    let raw = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(raw.commit.as_deref(), Some("/"));
    // A host flush (focus moving, the host inserting text) keeps the literal prefix too.
    for open in *b"/@" {
        character(&mut runtime, open);
        let flushed = runtime.dispatch(Action::Finish).unwrap();
        assert_eq!(
            flushed.commit.as_deref(),
            Some(&*char::from(open).to_string())
        );
        assert_eq!(flushed.view.local_mode, "none");
    }
}

// Whether `/` and `@` open a mode follows the punctuation mode, so the view the host and the punctuation route read changes with it at once rather than at the next key.
#[test]
fn punctuation_mode_changes_refresh_the_mode_symbols() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    assert_eq!(runtime.view().spelling_symbols, "/@");
    runtime.set_chinese_punctuation_enabled(false).unwrap();
    assert!(runtime.view().spelling_symbols.is_empty());
    runtime.set_chinese_punctuation_enabled(true).unwrap();
    assert_eq!(runtime.view().spelling_symbols, "/@");
    runtime.set_punctuation_lock(2).unwrap();
    assert!(runtime.view().spelling_symbols.is_empty());
    runtime.set_punctuation_lock(0).unwrap();
    let opened = runtime.dispatch(Action::Punctuation(b'/')).unwrap();
    assert_eq!(opened.view.local_mode, "command");
}

#[test]
fn slash_and_at_open_their_modes_only_with_nothing_composed() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    assert_eq!(runtime.view().spelling_symbols, "/@");

    // The explicit punctuation route opens the mode as the character route does.
    let opened = runtime.dispatch(Action::Punctuation(b'/')).unwrap();
    assert!(opened.handled && opened.commit.is_none());
    assert_eq!(opened.view.local_mode, "command");
    assert!(opened.view.spelling_symbols.is_empty());
    assert!(!opened.view.candidates.is_empty());
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();

    let opened = character(&mut runtime, b'@');
    assert_eq!(opened.view.local_mode, "mention");
    assert_eq!(opened.view.candidates[0].text, "张三");
    let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("张三"));
    assert!(!committed.commit_context.unwrap().typing_statistics);

    // A literal ASCII mark the host chose after weighing the surrounding text never opens a mode.
    let literal = runtime.dispatch(Action::PunctuationAscii(b'/')).unwrap();
    assert_eq!(literal.view.local_mode, "none");

    // With a composition `/` is punctuation: the composition is committed with the mark after it.
    for value in *b"ab" {
        character(&mut runtime, value);
    }
    assert!(!runtime.view().spelling_symbols.contains('/'));
    let finished = runtime.dispatch(Action::Punctuation(b'/')).unwrap();
    let commit = finished.commit.unwrap();
    assert!(commit.ends_with('/'), "{commit:?}");
    assert_eq!(finished.view.local_mode, "none");
    assert!(finished.commit_context.unwrap().typing_statistics);
}

#[test]
fn wubi_literal_marks_do_not_open_table_modes() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.scheme = 2;
    options.local_command = true;
    options.local_mention = true;
    options.command_table = vec![msime_engine::CommandTableEntry {
        trigger: "sig".into(),
        title: "签名".into(),
        template: "张三".into(),
    }];
    options.mention_entries = vec![msime_engine::MentionEntry {
        phone: String::new(),
        text: "张三".into(),
        key: "zhang'san".into(),
    }];
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    assert_eq!(runtime.view().spelling_symbols, "/@");

    let literal = runtime.dispatch(Action::PunctuationAscii(b'/')).unwrap();
    assert_eq!(literal.view.local_mode, "none");
    let opened = runtime.dispatch(Action::Punctuation(b'/')).unwrap();
    assert_eq!(opened.view.local_mode, "command");
}

#[test]
fn a_wubi_wildcard_four_code_never_tops_on_the_fifth_key() {
    for profile in [0, 1, 2] {
        for mixed in [false, true] {
            let directory = tempfile::tempdir().unwrap();
            let mut options = real_engine_options(directory.path());
            options.scheme = 2;
            options.wubi_profile = profile;
            options.wubi_z_wildcard = true;
            options.wubi_mixed_pinyin = mixed;
            options.mixed_english = false;
            rusqlite::Connection::open(
                std::path::Path::new(&options.dictionaries)
                    .join(msime_engine::assets::MAIN_DICTIONARY),
            )
            .unwrap()
            .execute_batch(
                "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
                 INSERT INTO wubi86 VALUES('wqty','合成甲',100),('wqry','合成乙',90);
                 CREATE TABLE wubi98(key TEXT,value TEXT,weight INTEGER);
                 INSERT INTO wubi98 SELECT * FROM wubi86;
                 CREATE TABLE wubixsj(key TEXT,value TEXT,weight INTEGER);
                 INSERT INTO wubixsj SELECT * FROM wubi86;",
            )
            .unwrap();
            let mut runtime =
                Runtime::new(msime_engine::host::Session::new(&options).unwrap(), 5).unwrap();
            runtime.focus(true).unwrap();
            for value in b"wqzy" {
                assert!(character(&mut runtime, *value).commit.is_none());
            }
            assert_eq!(runtime.view().editing_text, "wqzy");
            assert_eq!(runtime.view().candidates[0].text, "合成甲");
            let next = character(&mut runtime, b'e');
            assert!(next.commit.is_none(), "{next:?}");
            // 纯五笔保留四码上限；混输可以继续增长，但都不能把猜码当作已确认编码提交。
            assert!(next.view.editing_text.starts_with("wqzy"));
        }
    }
}

#[test]
fn mixed_wubi_continues_a_pinyin_reading_past_a_native_four_code() {
    for profile in [0, 1, 2] {
        for mixed in [false, true] {
            for (next, shift, continues) in [
                (b'i', false, true),
                (b'x', false, false),
                (b'I', true, false),
            ] {
                let directory = tempfile::tempdir().unwrap();
                let mut options = real_engine_options(directory.path());
                options.scheme = 2;
                options.wubi_profile = profile;
                options.wubi_mixed_pinyin = mixed;
                options.mixed_english = false;
                rusqlite::Connection::open(
                    std::path::Path::new(&options.dictionaries)
                        .join(msime_engine::assets::MAIN_DICTIONARY),
                )
                .unwrap()
                .execute_batch(
                    "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
                        INSERT INTO wubi86 VALUES('guiy','合成甲',100),('guiy','合成乙',90);
                        CREATE TABLE wubi98(key TEXT,value TEXT,weight INTEGER);
                        INSERT INTO wubi98 SELECT * FROM wubi86;
                        CREATE TABLE wubixsj(key TEXT,value TEXT,weight INTEGER);
                        INSERT INTO wubixsj SELECT * FROM wubi86;
                        CREATE TABLE tbl_2_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);
                        INSERT INTO tbl_2_g VALUES('gui''yi','gy','合成',1000);",
                )
                .unwrap();
                let mut runtime =
                    Runtime::new(msime_engine::host::Session::new(&options).unwrap(), 1).unwrap();
                runtime.focus(true).unwrap();
                for value in b"guiy" {
                    let typed = runtime
                        .dispatch(Action::Character {
                            value: *value,
                            shift: false,
                        })
                        .unwrap();
                    assert!(typed.commit.is_none());
                }
                assert!(runtime
                    .view()
                    .candidates
                    .iter()
                    .all(|row| row.text != "合成"));
                let typed = runtime
                    .dispatch(Action::Character { value: next, shift })
                    .unwrap();
                if mixed && continues {
                    assert!(typed.commit.is_none(), "{typed:?}");
                    assert_eq!(typed.view.editing_text, "guiyi");
                    assert!(typed.view.candidates.iter().any(|row| row.text == "合成"));
                    let id = typed
                        .view
                        .candidates
                        .iter()
                        .find(|row| row.text == "合成")
                        .unwrap()
                        .id;
                    let selected = runtime.dispatch(Action::Select(id)).unwrap();
                    assert_eq!(selected.commit.as_deref(), Some("合成"));
                } else {
                    assert!(typed.commit.as_deref().unwrap().starts_with("合成甲"));
                    assert_ne!(typed.view.editing_text, "guiyi");
                }
            }
        }
    }
}

/// #10696：四码唯一自动上屏和第五码顶字是两个开关。只关前者时，完整四码之后再敲字母仍按顶字上屏首选，看起来像自动上屏没关掉；两个都关、混输开着时，这串字母才整串留在组字里，回车按原样上屏，空格仍选首选。混输关着时纯五笔没有地方放第五个字母，照旧顶字，不丢键。
#[test]
fn wubi_fifth_letter_stays_in_the_composition_only_when_top_commit_is_off_and_mixed_is_on() {
    let start = |mixed: bool, unique: bool, top: bool| {
        let directory = tempfile::tempdir().unwrap();
        let mut options = real_engine_options(directory.path());
        options.scheme = 2;
        options.wubi_mixed_pinyin = mixed;
        options.mixed_english = false;
        rusqlite::Connection::open(
            std::path::Path::new(&options.dictionaries).join(msime_engine::assets::MAIN_DICTIONARY),
        )
        .unwrap()
        .execute_batch(
            "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
                INSERT INTO wubi86 VALUES('wqaa','合成甲',100),('eeee','合成乙',100);",
        )
        .unwrap();
        let mut runtime =
            Runtime::new(msime_engine::host::Session::new(&options).unwrap(), 5).unwrap();
        runtime.set_wubi_auto_commit_unique(unique);
        runtime.set_wubi_fifth_code_top_commit(top);
        runtime.focus(true).unwrap();
        (directory, runtime)
    };
    let type_key = |runtime: &mut Runtime<msime_engine::host::Session>, value: u8| {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap()
    };

    // 出厂设置（两个开关都开）：第四键就把唯一的词上屏。
    let (_directory, mut runtime) = start(true, true, true);
    let committed: Vec<_> = b"wqaa"
        .iter()
        .filter_map(|value| type_key(&mut runtime, *value).commit)
        .collect();
    assert_eq!(committed, ["合成甲"]);

    for mixed in [false, true] {
        for top in [false, true] {
            // 自动上屏关掉：四码停在候选里。
            let (_directory, mut runtime) = start(mixed, false, top);
            for value in b"wqaa" {
                assert!(type_key(&mut runtime, *value).commit.is_none());
            }
            assert_eq!(runtime.view().editing_text, "wqaa");
            assert_eq!(runtime.view().candidates[0].text, "合成甲");
            let fifth = type_key(&mut runtime, b'e');
            if mixed && !top {
                assert!(fifth.commit.is_none(), "{fifth:?}");
                assert_eq!(fifth.view.editing_text, "wqaae");
                let raw = runtime
                    .dispatch(Action::Command(Command::CommitRaw))
                    .unwrap();
                assert_eq!(raw.commit.as_deref(), Some("wqaae"));
            } else {
                // 顶字：首选上屏，第五个字母开始下一组编码。
                assert_eq!(
                    fifth.commit.as_deref(),
                    Some("合成甲"),
                    "mixed={mixed} top={top}"
                );
                assert_eq!(fifth.view.editing_text, "e");
            }
        }
    }
}

/// Android 设备验收「26 键五笔第五码顶字（混输开）」在运行时的对应：`wqiy` 的简拼前缀不挡顶字，`a` 选掉「你」并开始下一组编码。宿主开着 `phrase_preedit`（安卓、现代 Windows）时「你」留在暂存词段、不立即上屏，下一段选词时连同它一起上屏。
#[test]
fn a_fifth_letter_after_wqiy_commits_the_topped_word_even_with_phrase_preedit() {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.scheme = 2;
    options.wubi_mixed_pinyin = true;
    options.mixed_english = false;
    rusqlite::Connection::open(
        std::path::Path::new(&options.dictionaries).join(msime_engine::assets::MAIN_DICTIONARY),
    )
    .unwrap()
    .execute_batch(
        "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
            INSERT INTO wubi86 VALUES('wqiy','你',100),('aaaa','工',100),('aaaa','式',50),
            ('ggll','五',100),('ggll','吾',50);
            CREATE TABLE tbl_2_w(key TEXT,jp TEXT,value TEXT,weight INTEGER);
            INSERT INTO tbl_2_w VALUES('wan''qi','wq','晚期',1000);",
    )
    .unwrap();
    let mut runtime = Runtime::new(msime_engine::host::Session::new(&options).unwrap(), 1).unwrap();
    runtime.set_phrase_preedit(true);
    runtime.set_wubi_fifth_code_top_commit(true);
    runtime.focus(true).unwrap();
    let type_key = |runtime: &mut Runtime<msime_engine::host::Session>, value: u8| {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap()
    };
    for value in b"wqiy" {
        assert!(type_key(&mut runtime, *value).commit.is_none());
    }
    assert_eq!(runtime.view().candidates[0].text, "你");
    // 顶字是用户定下的字，不是造词中途的选词：直接上屏，`a` 开始下一组编码。
    let topped = type_key(&mut runtime, b'a');
    assert_eq!(topped.commit.as_deref(), Some("你"), "{topped:?}");
    assert_eq!(topped.view.phrase_prefix, "");
    assert_eq!(topped.view.editing_text, "a");
    assert_eq!(topped.view.candidates[0].text, "工");
    // 连续顶字：每个完整四码后的字母都顶一次，续打的码不会被截在四码外丢掉。
    for value in b"aaa" {
        assert!(type_key(&mut runtime, *value).commit.is_none());
    }
    let second = type_key(&mut runtime, b'g');
    assert_eq!(second.commit.as_deref(), Some("工"), "{second:?}");
    assert_eq!(second.view.editing_text, "g");
    for value in b"gll" {
        assert!(type_key(&mut runtime, *value).commit.is_none());
    }
    assert_eq!(runtime.view().editing_text, "ggll");
    // Esc 只取消还没上屏的这组编码，已经顶下来的字都在文档里。
    let cancelled = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(cancelled.commit.is_none(), "{cancelled:?}");
    assert_eq!(cancelled.view.phrase_prefix, "");
    assert_eq!(cancelled.view.editing_text, "");
}

#[test]
fn a_capital_after_a_complete_wubi_code_commits_the_word_and_keeps_the_letter() {
    let directory = tempfile::tempdir().unwrap();
    let dictionaries = directory.path().join("dictionaries");
    std::fs::create_dir_all(&dictionaries).unwrap();
    rusqlite::Connection::open(dictionaries.join(msime_engine::assets::MAIN_DICTIONARY))
        .unwrap()
        .execute_batch(
            "CREATE TABLE wubi86(key TEXT, value TEXT, weight INTEGER);\
             INSERT INTO wubi86 VALUES('gege','工',100),('gege','或',50);",
        )
        .unwrap();
    let wubi = |quick_phrase: bool| {
        let mut options = real_engine_options(directory.path());
        options.scheme = 2;
        options.local_quick_phrase = quick_phrase;
        let mut runtime =
            Runtime::new(msime_engine::host::Session::new(&options).unwrap(), 5).unwrap();
        runtime.focus(true).unwrap();
        type_characters(&mut runtime, "gege");
        assert_eq!(runtime.view().editing_text, "gege");
        assert_eq!(texts(&runtime.view())[..2], ["工", "或"]);
        runtime
    };

    let mut off = wubi(false);
    for value in *b"AK" {
        let topped = character(&mut off, value);
        let letter = char::from(value);
        assert!(topped.handled, "{letter}: {topped:?}");
        assert_eq!(
            topped.commit.as_deref(),
            Some(format!("工{letter}").as_str()),
            "{letter}"
        );
        assert_eq!(
            topped.commit_context.as_ref().map(|context| context.scheme),
            Some(2),
            "{letter}"
        );
        assert!(topped.view.editing_text.is_empty(), "{letter}: {topped:?}");
        assert_eq!(topped.view.local_mode, "none", "{letter}");
        type_characters(&mut off, "gege");
    }
    let next = character(&mut off, b'g');
    assert_eq!(next.commit.as_deref(), Some("工"));
    assert_eq!(next.view.editing_text, "g");

    let mut on = wubi(true);
    let opened = character(&mut on, b'K');
    assert!(opened.handled, "{opened:?}");
    assert_eq!(opened.commit.as_deref(), Some("工"));
    assert_eq!(opened.view.local_mode, "quick_phrase");
    assert_eq!(opened.view.editing_text, "K");
}

/// Without a settled model attached, the settle call is inert.
///
/// This is the shape every installation that ships one model is in, and the one where a mistake
/// would be invisible: a settle pass that quietly reordered candidates using the fast model would
/// look like the candidate window moving on its own after the user stopped typing.
#[test]
fn settling_without_a_second_model_changes_nothing() {
    let mut runtime = runtime();
    runtime.focus(true).expect("focus");
    for byte in b"nihao" {
        runtime
            .dispatch(Action::Character {
                value: *byte,
                shift: false,
            })
            .expect("type");
    }
    let before: Vec<String> = runtime
        .view()
        .candidates
        .iter()
        .map(|candidate| candidate.text.clone())
        .collect();
    assert!(!runtime.rerank_settled(), "no settled model, nothing to do");
    let after: Vec<String> = runtime
        .view()
        .candidates
        .iter()
        .map(|candidate| candidate.text.clone())
        .collect();
    assert_eq!(after, before);
}

/// An idle session has no candidates to settle on, and asking is not an error.
#[test]
fn settling_while_idle_is_inert() {
    let mut runtime = runtime();
    runtime.focus(true).expect("focus");
    assert!(!runtime.rerank_settled());
}

/// The desktop sentence model switch gates the settled rerank without detaching the model: off, a settle leaves the list and its generation alone; back on, the same attached model reorders. Needs a shipped sentence model in `MSIME_NEURAL_MODEL_DIR` or `MSIME_EVAL_RESOURCES` (the desktop one, else the keyboard one standing in).
#[test]
fn the_desktop_switch_gates_the_settled_rerank() {
    let directories: Vec<std::path::PathBuf> = ["MSIME_NEURAL_MODEL_DIR", "MSIME_EVAL_RESOURCES"]
        .into_iter()
        .filter_map(std::env::var_os)
        .map(Into::into)
        .collect();
    let Some(model) = [
        "sentence-model-desktop.safetensors",
        "sentence-model.safetensors",
    ]
    .into_iter()
    .flat_map(|name| {
        directories
            .iter()
            .map(move |directory| directory.join(name))
    })
    .find(|path| path.is_file()) else {
        eprintln!("skipping the_desktop_switch_gates_the_settled_rerank: no sentence model in MSIME_NEURAL_MODEL_DIR or MSIME_EVAL_RESOURCES");
        return;
    };
    let model = SentenceModel::load(&std::fs::read(&model).unwrap()).unwrap();
    // Two lattice readings the model tells apart: the lattice put the misspelt one first.
    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: vec!["输入发".into(), "输入法".into()],
            codes: vec!["shu'ru'fa".into(), "shu'ru'fa".into()],
            sources: vec![LATTICE_SOURCE, LATTICE_SOURCE],
            ..Fixture::default()
        },
        5,
    )
    .unwrap();
    runtime.set_settled_reranker(Some(Reranker::new(std::sync::Arc::new(model))));
    runtime.focus(true).unwrap();
    runtime
        .dispatch(Action::Character {
            value: b's',
            shift: false,
        })
        .unwrap();
    let texts = |runtime: &Runtime<Fixture>| -> Vec<String> {
        runtime
            .view()
            .candidates
            .iter()
            .map(|candidate| candidate.text.clone())
            .collect()
    };
    let before = texts(&runtime);
    assert_eq!(before, ["输入发", "输入法"]);
    let generation = runtime.view().generation;

    runtime.set_settled_rerank_enabled(false);
    assert!(!runtime.settled_rerank_enabled());
    assert!(!runtime.rerank_settled(), "switched off, nothing runs");
    assert_eq!(texts(&runtime), before);
    assert_eq!(runtime.view().generation, generation);

    runtime.set_settled_rerank_enabled(true);
    assert!(runtime.rerank_settled(), "switched back on, the model runs");
    assert_eq!(texts(&runtime), ["输入法", "输入发"]);
    assert!(runtime.view().generation > generation);
}

/// Typing `kiss` in kaomoji mode showed the catalog's 646th entry first: the reranker took the catalog rows for readings of the key and promoted the one it scored higher. Quick phrases, emoji and kaomoji keep their catalog's order, and are not promoted over the readings they are mixed into.
#[test]
fn the_reranker_leaves_catalog_rows_in_catalog_order() {
    let typed = |sources: Vec<u8>| -> Vec<String> {
        let mut runtime = Runtime::new(
            Fixture {
                local_mode: "none".into(),
                words: vec!["甲".into(), "乙".into()],
                codes: vec!["k".into(), "k".into()],
                sources,
                ..Fixture::default()
            },
            5,
        )
        .unwrap();
        let model = favouring_model(&['甲', '乙'], &['乙']);
        runtime.set_reranker(Some(Reranker::new(std::sync::Arc::new(model))));
        runtime.focus(true).unwrap();
        runtime
            .dispatch(Action::Character {
                value: b'k',
                shift: false,
            })
            .unwrap();
        runtime
            .view()
            .candidates
            .iter()
            .map(|candidate| candidate.text.clone())
            .collect()
    };
    // Two lattice readings are reranked, so the model would promote 乙 wherever it is allowed to.
    assert_eq!(typed(vec![LATTICE_SOURCE, LATTICE_SOURCE]), ["乙", "甲"]);
    for source in [5, 6, 7] {
        assert_eq!(typed(vec![source, source]), ["甲", "乙"], "source {source}");
        assert_eq!(
            typed(vec![LATTICE_SOURCE, source]),
            ["甲", "乙"],
            "source {source} mixed in"
        );
    }
}

/// A sentence model whose next-character distribution ignores the context: the final layer norm has zero gain, so every position's hidden state is its bias, and the tied embedding turns that into the same logits each time. Characters listed in `favoured` get a high logit and the rest of `characters` a low one, so the model prefers any candidate spelled with the favoured characters and nothing else about it is left to chance.
fn favouring_model(characters: &[char], favoured: &[char]) -> SentenceModel {
    const CONTEXT: usize = 16;
    let vocabulary: Vec<String> = ["<pad>", "<unk>", "<bos>"]
        .into_iter()
        .map(str::to_owned)
        .chain(characters.iter().map(char::to_string))
        .collect();
    let logits: Vec<f32> = [0.0, -8.0, 0.0]
        .into_iter()
        .chain(
            characters
                .iter()
                .map(|c| if favoured.contains(c) { 8.0 } else { -8.0 }),
        )
        .collect();
    let config = format!(
        r#"{{"vocab":{},"n_layer":0,"n_head":1,"n_embd":1,"context":{CONTEXT},"dropout":0.0}}"#,
        vocabulary.len()
    );
    let tensors: [(&str, usize, Vec<f32>); 4] = [
        ("tok.weight", vocabulary.len(), logits),
        ("pos.weight", CONTEXT, vec![0.0; CONTEXT]),
        ("ln_f.weight", 1, vec![0.0]),
        ("ln_f.bias", 1, vec![1.0]),
    ];
    let mut header = serde_json::Map::new();
    header.insert(
        "__metadata__".into(),
        serde_json::json!({
            "format": "chinese-ime-lm",
            "version": "1",
            "precision": "f32",
            "config": config,
            "vocab": serde_json::to_string(&vocabulary).unwrap(),
        }),
    );
    let mut data = Vec::new();
    for (name, rows, values) in tensors {
        let start = data.len();
        data.extend(values.iter().flat_map(|value| value.to_le_bytes()));
        header.insert(
            name.into(),
            serde_json::json!({"dtype": "F32", "shape": [rows, 1], "data_offsets": [start, data.len()]}),
        );
    }
    // The 1-D tensors are declared with their real shape.
    header["ln_f.weight"]["shape"] = serde_json::json!([1]);
    header["ln_f.bias"]["shape"] = serde_json::json!([1]);
    let header = serde_json::to_vec(&serde_json::Value::Object(header)).unwrap();
    let mut bytes = (header.len() as u64).to_le_bytes().to_vec();
    bytes.extend_from_slice(&header);
    bytes.extend_from_slice(&data);
    SentenceModel::load(&bytes).unwrap()
}

/// The Wubi mixed-pinyin list for `dyn`: the exact code hit 态, a longer code's row 太快 (dynn), and a pinyin fallback row that corrected dyn to dun. `answered_by_pinyin_fallback` stands in for a list with no Wubi rows at all.
struct WubiMixedEngine {
    scheme: u8,
    answered_by_pinyin_fallback: bool,
    reading: String,
    /// 快照报告光标后编辑正在生效（`EngineSnapshot::caret_edit_suffix`）。
    caret_edit_suffix: bool,
}

impl WubiMixedEngine {
    const WORDS: [&'static str; 3] = ["态", "太快", "顿"];
}

impl InputEngine for WubiMixedEngine {
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        let words: Vec<String> = if self.reading.is_empty() {
            Vec::new()
        } else {
            Self::WORDS.iter().map(|word| (*word).to_owned()).collect()
        };
        let count = words.len();
        Ok(EngineSnapshot {
            prediction: false,
            scheme: self.scheme,
            nine_key: false,
            nine_key_spellings: Vec::new(),
            nine_key_reading: String::new(),
            nine_key_single_character: false,
            nine_key_strokes: String::new(),
            candidate_codes: ["dyn", "dynn", "dun"]
                .into_iter()
                .take(count)
                .map(str::to_owned)
                .collect(),
            candidate_annotations: vec![String::new(); count],
            candidate_sources: vec![0; count],
            candidate_positions: vec![0; count],
            candidate_corrected: [false, false, true].into_iter().take(count).collect(),
            candidate_answers_key: vec![true; count],
            candidate_list_open: false,
            microsoft_shuangpin: false,
            shuangpin_profile: "xiaohe".into(),
            answered_by_pinyin_fallback: self.answered_by_pinyin_fallback && count > 0,
            wubi_unique_four_code: false,
            local_mode: "none".into(),
            spelling_symbols: String::new(),
            dedicated_english: false,
            preedit: self.reading.clone(),
            reading: String::new(),
            display_reading: String::new(),
            editing_text: self.reading.clone(),
            caret_position: self.reading.len(),
            helpcode_trigger: None,
            segment_raw_boundaries: Vec::new(),
            candidates: words,
            caret_edit_suffix: self.caret_edit_suffix && count > 0,
            ..EngineSnapshot::default()
        })
    }
    fn character(&mut self, value: u8, _shift: bool) -> Result<EngineResult, RuntimeError> {
        self.reading.push(value as char);
        Ok(empty_result(true))
    }
    fn command(&mut self, _command: Command) -> Result<EngineResult, RuntimeError> {
        let composing = !self.reading.is_empty();
        self.reading.clear();
        Ok(empty_result(composing))
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.reading.clear();
        Ok(EngineResult {
            handled: true,
            has_commit: true,
            commit: Self::WORDS[index].to_owned(),
            diagnostic: String::new(),
        })
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.select(index)
    }
    fn punctuation(&mut self, _value: u8) -> Result<EngineResult, RuntimeError> {
        Ok(empty_result(false))
    }
    fn select_edge(
        &mut self,
        index: usize,
        _edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        self.select(index)
    }
}

fn typed_dyn_with_reranker(scheme: u8, answered_by_pinyin_fallback: bool) -> Vec<String> {
    typed_dyn_favouring(scheme, answered_by_pinyin_fallback, &['太', '快'])
}

fn typed_dyn_favouring(
    scheme: u8,
    answered_by_pinyin_fallback: bool,
    favoured: &[char],
) -> Vec<String> {
    let mut runtime = Runtime::new(
        WubiMixedEngine {
            scheme,
            answered_by_pinyin_fallback,
            reading: String::new(),
            caret_edit_suffix: false,
        },
        5,
    )
    .unwrap();
    let model = favouring_model(&['态', '太', '快', '顿'], favoured);
    runtime.set_reranker(Some(Reranker::new(std::sync::Arc::new(model))));
    runtime.focus(true).unwrap();
    for value in *b"dyn" {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
    runtime
        .view()
        .candidates
        .iter()
        .map(|candidate| candidate.text.clone())
        .collect()
}

/// Typing `dyn` under Wubi with mixed pinyin showed 太快 above 态: the corrected pinyin row took the dictionary exemption away from the whole list and the model promoted the longer code's row. A list the Wubi table answered keeps the Engine's order.
#[test]
fn a_wubi_list_keeps_the_exact_code_hit_first_under_the_reranker() {
    assert_eq!(typed_dyn_with_reranker(2, false), ["态", "太快", "顿"]);
    // The same list under a pinyin scheme is reranked, so the model would promote 太快 if Wubi let it.
    assert_eq!(typed_dyn_with_reranker(0, false), ["太快", "态", "顿"]);
    // A Wubi code only the pinyin fallback answered is pinyin, and is reranked like pinyin.
    assert_eq!(typed_dyn_with_reranker(2, true), ["太快", "态", "顿"]);
}

/// 双拼的纠错整句不抢首选（#6034）：同一张带纠错行的表在双拼下，纠错行既不会被模型提到首位，也不会让词典命中失去豁免；全拼下两者都会发生。
#[test]
fn a_shuangpin_correction_is_never_promoted_and_keeps_the_dictionary_exemption() {
    let shuangpin = msime_engine::SchemeType::Shuangpin as u8;
    // 模型偏爱纠错行：全拼允许它领先，双拼不允许。
    assert_eq!(typed_dyn_favouring(0, false, &['顿']), ["顿", "态", "太快"]);
    assert_eq!(
        typed_dyn_favouring(shuangpin, false, &['顿']),
        ["态", "太快", "顿"]
    );
    // 模型偏爱另一条未纠错的行：全拼下纠错行撤掉了态的豁免，双拼下态仍是受信任的词典命中。
    assert_eq!(
        typed_dyn_with_reranker(shuangpin, false),
        ["态", "太快", "顿"]
    );
}

fn withholding_runtime(offered: usize, withheld: usize, page_size: u8) -> Runtime<Fixture> {
    Runtime::new(
        Fixture {
            scheme: 0,
            dedicated_english: false,
            key_grid: None,
            nine_key_spellings: Vec::new(),
            local_mode: "none".into(),
            words: (0..offered).map(|n| format!("candidate-{n}")).collect(),
            codes: Vec::new(),
            text: String::new(),
            snapshot_fails: false,
            balanced_openings: Vec::new(),
            cache_resets: 0,
            context_resets: 0,
            withheld: (offered..offered + withheld)
                .map(|n| format!("candidate-{n}"))
                .collect(),
            sources: Vec::new(),
            remaining_after_select: None,
            positions: Vec::new(),
            contests: Vec::new(),
            static_evidence: Vec::new(),
            reading: String::new(),
            spelling_symbols: String::new(),
            microsoft_shuangpin: false,
            first_page_rows: 0,
            grid_limit: 0,
            multilingual_conversion: None,
            edge_commits: None,
            grid_helpcode_constrained: false,
        },
        page_size,
    )
    .unwrap()
}

#[test]
fn paging_reaches_candidates_the_engine_withheld() {
    // Twelve offered at five a page is two full pages and a short third. Without the expansion the
    // third page is the end of the road, and the eight held back are unreachable by any key.
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    assert_eq!(runtime.view().page_count, 3);
    let second = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(second.page, 1);
    // Entering the short last page is where the expansion belongs: the page is filled before it is
    // shown, rather than appearing short and then growing under the user.
    let third = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(third.page, 2);
    assert_eq!(third.page_count, 4);
    assert_eq!(third.candidates.len(), 5);
    let fourth = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(fourth.page, 3);
    assert_eq!(
        fourth.candidates.first().map(|c| c.text.as_str()),
        Some("candidate-15")
    );
}

/// 停在不满的末页再按 `+`，展开会把隐藏的候选放出来，末页随之后移。展开之后这一页已经不是
/// 末页了，高亮必须真的前进，否则候选窗换了一帧、页码还停在旧页，数字键 1 选到的是翻页前
/// 那一页的第一个候选（#9517）。
#[test]
fn paging_past_the_short_last_page_moves_the_highlight() {
    // 三个候选、每页五个：只有一页，而且不满。按 `+` 会展开隐藏的七个，候选数从 3 变成 10，
    // 末页从第 0 页后移到第 1 页——这一页已经不再是末页，高亮必须跟着走。
    let mut runtime = withholding_runtime(3, 7, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    assert_eq!(runtime.view().page_count, 1);
    let past = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(
        past.page, 1,
        "展开长出了新页之后高亮必须前进，否则数字键选的是翻页前那一页"
    );
    // 候选窗看到的第一行，和按 1 选中的第一个候选必须是同一行。
    assert!(!past.candidates.is_empty());
    let shown_first = past.candidates[0].text.clone();
    let first = past.candidates[0].id;
    let committed = runtime.dispatch(Action::Select(first)).unwrap();
    assert_eq!(committed.commit.as_deref(), Some(shown_first.as_str()));
}

/// 云联想的回包在组字没变时改写候选。用户还停在第一条时，高亮留在新的第一条；
/// 已经按 `+` 翻到下一页时，高亮留在那一页，不弹回第一页。再打一个字母仍从第一页开始。
#[test]
fn a_late_cloud_candidate_keeps_the_page_the_user_opened() {
    let mut paged = cloud_page_runtime();
    let second = paged.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(second.page, 1);
    assert_eq!(second.candidates[0].text, "词5");
    push_cloud_candidate(&mut paged);
    paged.refresh().unwrap();
    let kept = paged.view();
    assert_eq!(kept.page, 1);
    assert!(kept
        .candidates
        .iter()
        .any(|candidate| candidate.text == "词5" && candidate.highlighted));
    assert!(kept
        .candidates
        .iter()
        .all(|candidate| candidate.text != "云联想"));
    assert_eq!(paged.cached.candidates[1], "云联想");

    let typed = paged
        .dispatch(Action::Character {
            value: b'b',
            shift: false,
        })
        .unwrap()
        .view;
    assert_eq!(typed.page, 0);
    assert!(typed.candidates[0].highlighted);

    let mut stayed = cloud_page_runtime();
    push_cloud_candidate(&mut stayed);
    stayed.refresh().unwrap();
    let home = stayed.view();
    assert_eq!(home.page, 0);
    assert_eq!(home.candidates[0].text, "词0");
    assert!(home.candidates[0].highlighted);
    assert_eq!(home.candidates[1].text, "云联想");
}

/// 高亮那一条若只剩更前一页上的副本，不跟回去。翻开的页留在原地。
#[test]
fn a_promoted_candidate_does_not_pull_an_open_page_back() {
    let mut runtime = cloud_page_runtime();
    runtime.dispatch(Action::NextPage).unwrap();
    runtime.engine.words = (0..12)
        .map(|n| match n {
            1 => "词5".to_owned(),
            5 => "词1".to_owned(),
            n => format!("词{n}"),
        })
        .collect();
    runtime.engine.codes = (0..12)
        .map(|n| match n {
            1 => "ci5".to_owned(),
            5 => "ci1".to_owned(),
            n => format!("ci{n}"),
        })
        .collect();
    runtime.engine.sources = vec![0; 12];
    runtime.refresh().unwrap();
    let view = runtime.view();
    assert_eq!(view.page, 1);
    assert_eq!(view.candidates[0].text, "词1");
    assert!(view.candidates[0].highlighted);
    assert!(view
        .candidates
        .iter()
        .all(|candidate| candidate.text != "词5"));
}

/// 静止重排把高亮那一条提到更前的页时，已翻开的页留在原地。
/// `rerank_settled` 若在挪动后把高亮置 0，这一页会回到第一页。
#[test]
fn a_settled_rerank_does_not_pull_an_open_page_back() {
    let words = [
        "甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸", "子", "丑",
    ];
    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: words.iter().map(|word| (*word).to_owned()).collect(),
            codes: (0..words.len()).map(|n| format!("c{n}")).collect(),
            sources: vec![msime_engine::ordering::LATTICE_SOURCE; words.len()],
            ..Fixture::default()
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let model = favouring_model(
        &[
            '甲', '乙', '丙', '丁', '戊', '己', '庚', '辛', '壬', '癸', '子', '丑',
        ],
        &['己'],
    );
    runtime.set_settled_reranker(Some(Reranker::new(std::sync::Arc::new(model))));
    let second = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(second.page, 1);
    assert_eq!(second.candidates[0].text, "己");

    assert!(runtime.rerank_settled());
    assert_eq!(runtime.cached.candidates[0], "己");
    let kept = runtime.view();
    assert_eq!(kept.page, 1);
    assert_eq!(kept.candidates[0].text, "戊");
    assert!(kept.candidates[0].highlighted);
    assert!(kept
        .candidates
        .iter()
        .all(|candidate| candidate.text != "己"));
}

fn cloud_page_runtime() -> Runtime<Fixture> {
    let count = 12;
    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: (0..count).map(|n| format!("词{n}")).collect(),
            codes: (0..count).map(|n| format!("ci{n}")).collect(),
            sources: vec![0; count],
            ..Fixture::default()
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime
}

fn push_cloud_candidate(runtime: &mut Runtime<Fixture>) {
    runtime.engine.words.push("云联想".into());
    runtime.engine.codes.push("yun".into());
    runtime.engine.sources.push(2);
}

#[test]
fn candidate_page_len_matches_the_published_page_without_building_rows() {
    let mut short = withholding_runtime(3, 4, 5);
    short.focus(true).unwrap();
    type_key(&mut short);
    assert_eq!(short.candidate_page_len(), 3);
    let next = short.dispatch(Action::NextPage).unwrap().view;
    // 展开后长出第二页，当前页只有剩余两行；轻量计数必须与发布页一致。
    assert_eq!(next.page, 1);
    assert_eq!(short.candidate_page_len(), 2);
    assert_eq!(short.candidate_page_len(), next.candidates.len());

    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    assert_eq!(runtime.candidate_page_len(), 5);
    runtime.dispatch(Action::NextPage).unwrap();
    assert_eq!(runtime.candidate_page_len(), 5);
    runtime.dispatch(Action::NextPage).unwrap();
    assert_eq!(runtime.candidate_page_len(), 5);
}

#[test]
fn translation_candidates_match_the_visible_page_without_full_rows() {
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let light = runtime.translation_candidates().unwrap();
    let view = runtime.view();
    assert_eq!(light.generation, view.generation);
    assert_eq!(light.scheme, view.scheme);
    assert_eq!(light.local_mode, view.local_mode);
    assert_eq!(light.candidates.len(), view.candidates.len());
    for (candidate, visible) in light.candidates.iter().zip(&view.candidates) {
        assert_eq!(candidate.text, visible.text);
        assert_eq!(candidate.source, visible.source);
    }
}

#[test]
fn the_full_list_holds_what_paging_would_have_reached() {
    // Twelve offered and eight held back. Paging to the last page releases the eight; a host that
    // opens the whole list instead never paged, so it used to see only the first twelve and the
    // panel that promises everything was short by the tail of the answer.
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    assert_eq!(runtime.all_candidates().candidates.len(), 20);
    // Asking again is stable: there is nothing left to release and the list does not shift.
    let repeated = runtime.all_candidates();
    assert_eq!(repeated.candidates.len(), 20);
    assert_eq!(
        repeated.candidates.last().map(|c| c.text.as_str()),
        Some("candidate-19")
    );
    // And it agrees with what paging reaches, which is the behaviour it is standing in for.
    let mut paged = withholding_runtime(12, 8, 5);
    paged.focus(true).unwrap();
    type_key(&mut paged);
    for _ in 0..3 {
        paged.dispatch(Action::NextPage).unwrap();
    }
    assert_eq!(paged.all_candidates().candidates.len(), 20);
}

#[test]
fn releasing_the_held_tail_publishes_a_new_generation() {
    // 放出的尾部会重排座位，旧代次的 ID 若仍有效就会按新座位选中别的候选。release 构建不执行 `debug_assert!` 里的表达式，所以要在 `--release` 下也跑这条。
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let before = runtime.view().generation;
    let full = runtime.all_candidates();
    assert_eq!(full.candidates.len(), 20);
    assert!(full.generation > before);
    assert_eq!(runtime.view().generation, full.generation);
}

#[test]
fn candidate_range_copies_one_batch_without_releasing_the_held_tail() {
    // 候选条每键只取一批：放出来的 12 行之内不向引擎要暂扣的 8 行，也不换代，首字母不必把整张声母表查出来。
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let view = runtime.view();
    let first = runtime.candidate_range(0, 48);
    assert_eq!(first.generation, view.generation);
    assert_eq!(first.total, 12);
    assert_eq!(first.candidates.len(), 12);
    let middle = runtime.candidate_range(3, 4);
    assert_eq!(middle.generation, view.generation);
    assert_eq!(
        middle
            .candidates
            .iter()
            .map(|candidate| candidate.id.index)
            .collect::<Vec<_>>(),
        vec![3, 4, 5, 6]
    );
    assert_eq!(runtime.view().generation, view.generation);
    assert!(runtime.candidate_range(5, 0).candidates.is_empty());
    assert_eq!(runtime.view().generation, view.generation);

    // 和视图里同一座位的那一行是同一个身份、同一个候选。
    assert_eq!(view.candidates.len(), 5);
    for (ranged, shown) in first.candidates.iter().zip(&view.candidates) {
        assert_eq!(ranged.id, shown.id);
        assert_eq!(ranged.text, shown.text);
    }
}

#[test]
fn candidate_range_past_the_released_rows_releases_the_tail_in_a_new_generation() {
    // 宿主把放出来的都建完了还要更多，才放出暂扣的尾部；座位可能重排，所以换一代，宿主据此从头取。
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let before = runtime.view().generation;
    let more = runtime.candidate_range(12, 48);
    assert!(more.generation > before);
    assert_eq!(more.total, 20);
    assert_eq!(more.candidates.len(), 8);
    assert_eq!(more.candidates[0].id.index, 12);
    assert_eq!(runtime.view().generation, more.generation);
    // 没有可放的了：同一代、一行不给，宿主据此停止追加。
    let exhausted = runtime.candidate_range(20, 48);
    assert_eq!(exhausted.generation, more.generation);
    assert_eq!(exhausted.total, 20);
    assert!(exhausted.candidates.is_empty());
    assert_eq!(
        runtime.candidate_range(0, 48).candidates.len(),
        runtime.all_candidates().candidates.len()
    );
}

#[test]
fn full_list_does_not_reorder_after_generation_identity_is_exhausted() {
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    runtime.generation = u64::MAX;
    let before = runtime.view();

    // Releasing the withheld tail would reorder seats but cannot allocate a new
    // generation. Keep the published IDs and their seat mapping stable instead.
    let full = runtime.all_candidates();
    assert_eq!(full.generation, u64::MAX);
    assert_eq!(full.candidates.len(), 12);
    assert_eq!(
        full.candidates
            .iter()
            .take(before.candidates.len())
            .map(|candidate| candidate.text.as_str())
            .collect::<Vec<_>>(),
        before
            .candidates
            .iter()
            .map(|candidate| candidate.text.as_str())
            .collect::<Vec<_>>()
    );
}

#[test]
fn clearing_online_candidates_does_not_change_engine_after_generation_exhaustion() {
    let directory = tempfile::tempdir().unwrap();
    let session = msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    type_characters(&mut runtime, "ni");
    let query = runtime.online_query().unwrap().unwrap();
    assert!(query.ai_eligible);
    assert!(runtime
        .apply_online_candidate(&query, "合成候选", 1)
        .unwrap());
    runtime.generation = u64::MAX;
    let before = runtime.engine.snapshot().unwrap().candidates;
    assert!(before.iter().any(|candidate| candidate == "合成候选"));

    assert!(matches!(
        runtime.clear_online_candidates(1),
        Err(RuntimeError::IdentityExhausted)
    ));
    assert_eq!(runtime.engine.snapshot().unwrap().candidates, before);
}

#[test]
fn online_candidates_do_not_change_engine_after_generation_exhaustion() {
    for batch in [true, false] {
        let directory = tempfile::tempdir().unwrap();
        let session =
            msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        type_characters(&mut runtime, "ni");
        let mut query = runtime.online_query().unwrap().unwrap();
        query.ai_assistant =
            Some(serde_json::from_value(json!({"enabled": true, "candidate_limit": 1})).unwrap());
        runtime.generation = u64::MAX;
        let before = runtime.engine.snapshot().unwrap().candidates;

        let result = if batch {
            runtime.apply_online_candidates(&query, &["合成候选".into()], 1)
        } else {
            runtime.apply_online_candidate(&query, "合成候选", 1)
        };
        assert!(matches!(result, Err(RuntimeError::IdentityExhausted)));
        assert_eq!(runtime.engine.snapshot().unwrap().candidates, before);
    }
}

#[test]
fn expansion_that_fills_the_current_page_does_not_advance_past_it() {
    // 展开只补满当前页、没有长出新页时留在原页；长出新页的场景由相邻的翻页回归覆盖。
    let mut runtime = withholding_runtime(3, 2, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    let filled = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(filled.page, 0);
    assert_eq!(filled.page_count, 1);
    assert_eq!(filled.candidates.len(), 5);
    assert_eq!(
        filled.candidates.first().map(|c| c.text.as_str()),
        Some("candidate-0")
    );
    // 所有候选已展开，再按下一页也不能越过唯一一页。
    assert_eq!(runtime.dispatch(Action::NextPage).unwrap().view.page, 0);
}

#[test]
fn walking_the_highlight_off_the_end_reaches_candidates_the_engine_withheld() {
    // Ten offered at five a page is two full pages, so the partial-last-page rule below never fires
    // and this exercises the end of the list on its own. Walking down one candidate at a time - an
    // arrow key, a wheel notch - used to stop dead on the tenth, while page-down on the same query
    // walked past it. The cap is the Engine's single-letter limit, and selection has to release it
    // for the same reason paging does.
    let mut runtime = withholding_runtime(10, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    for _ in 0..9 {
        runtime.dispatch(Action::NextCandidate).unwrap();
    }
    let last_offered = runtime.view();
    assert_eq!(last_offered.page_count, 2);
    let expanded = runtime.dispatch(Action::NextCandidate).unwrap().view;
    assert_eq!(expanded.page, 2);
    assert_eq!(expanded.page_count, 4);
    assert_eq!(
        expanded
            .candidates
            .iter()
            .find(|candidate| candidate.highlighted)
            .map(|candidate| candidate.text.as_str()),
        Some("candidate-10")
    );
}

#[test]
fn stepping_into_the_partial_last_page_fills_it_first() {
    // The page-down path already fills the short last page before entering it. Arriving at the same
    // page by selection has to look the same, or the page appears short and then grows under a
    // highlight that is already sitting in it.
    let mut runtime = withholding_runtime(12, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    for _ in 0..9 {
        runtime.dispatch(Action::NextCandidate).unwrap();
    }
    let entered = runtime.dispatch(Action::NextCandidate).unwrap().view;
    assert_eq!(entered.page, 2);
    assert_eq!(entered.candidates.len(), 5);
    assert_eq!(
        entered.candidates.first().map(|c| c.text.as_str()),
        Some("candidate-10")
    );
}

#[test]
fn the_highlight_stops_at_the_last_candidate_once_nothing_is_withheld() {
    // Expansion is not a wrap: when the Engine has nothing left, the selection stays where it is
    // rather than moving or reordering the list under it.
    let mut runtime = withholding_runtime(3, 0, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    for _ in 0..2 {
        runtime.dispatch(Action::NextCandidate).unwrap();
    }
    let end = runtime.dispatch(Action::NextCandidate).unwrap().view;
    assert_eq!(end.candidates.len(), 3);
    assert_eq!(
        end.candidates
            .iter()
            .position(|candidate| candidate.highlighted),
        Some(2)
    );
}

#[test]
fn walking_the_highlight_backwards_never_asks_for_more() {
    // Only forward motion runs into the cap. Asking the Engine to expand while moving up would
    // reorder the list the user is reading back through.
    let mut runtime = withholding_runtime(10, 8, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    for _ in 0..8 {
        runtime.dispatch(Action::NextCandidate).unwrap();
    }
    runtime.dispatch(Action::PreviousCandidate).unwrap();
    assert_eq!(runtime.view().page_count, 2);
}

#[test]
fn an_engine_withholding_nothing_pages_exactly_as_before() {
    let mut runtime = withholding_runtime(12, 0, 5);
    runtime.focus(true).unwrap();
    type_key(&mut runtime);
    for expected in [1, 2, 2, 2] {
        assert_eq!(
            runtime.dispatch(Action::NextPage).unwrap().view.page,
            expected
        );
    }
    assert_eq!(runtime.view().page_count, 3);
}

// The runtime seats online candidates and reranks the Engine's list, so the page a host renders is not in the Engine's order. A selection names a seat on that page; the Engine has to be asked for the candidate sitting there, not for whatever it holds at the same number. fcitx5-native-ai caught this as an AI candidate shown in slot 1 committing the Engine's own second candidate.
#[test]
fn selecting_a_reseated_candidate_commits_that_candidate() {
    let mut runtime = Runtime::new(
        Fixture {
            local_mode: "none".into(),
            words: vec!["本地一".into(), "本地二".into(), "AI".into()],
            codes: (0..3).map(|n| format!("code-{n}")).collect(),
            sources: vec![0, 0, 3],
            ..Fixture::default()
        },
        // 每页两个：AI 候选坐第一页最后一格，也就是引擎的第三个候选坐到第二格。
        2,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    let page = type_key(&mut runtime).view.candidates;
    assert_eq!(
        page.iter()
            .map(|candidate| candidate.text.as_str())
            .collect::<Vec<_>>(),
        vec!["本地一", "AI"]
    );

    let done = runtime.dispatch(Action::Select(page[1].id)).unwrap();
    assert_eq!(done.commit.as_deref(), Some("AI"));
}

// A phrase held over an emptied reading is still a composition: swapping the engine under it would
// retype the old scheme's reading into the new one on the next Backspace.
#[test]
fn a_held_phrase_over_an_emptied_reading_is_not_idle() {
    let mut runtime = phrase_runtime("haitanpaobu", vec![6]);
    let id = runtime.view().candidates[0].id;
    runtime.dispatch(Action::Select(id)).unwrap();
    let kept = runtime.dispatch(Action::SegmentBackspace).unwrap();
    assert_eq!(kept.view.phrase_prefix, "海滩");
    assert!(kept.view.editing_text.is_empty());
    assert!(!runtime.is_idle());
    let generation = runtime.view().generation;
    assert!(matches!(
        runtime.replace_engine(PhraseEngine::new(vec![6]), 5),
        Err(RuntimeError::CompositionActive)
    ));
    assert!(matches!(
        runtime.set_page_size(7),
        Err(RuntimeError::CompositionActive)
    ));
    assert!(matches!(
        runtime.set_nine_key_enabled(false),
        Err(RuntimeError::CompositionActive)
    ));
    assert_eq!(runtime.view().generation, generation);
    // Dropping the held piece ends the composition.
    runtime.dispatch(Action::SegmentBackspace).unwrap();
    assert!(runtime.is_idle());
}

/// Settling that moves nothing keeps the generation, so a host that redraws on a new generation
/// does not flicker on every pause.
#[test]
fn settling_that_moves_nothing_keeps_the_generation() {
    let mut runtime = runtime();
    runtime.focus(true).unwrap();
    let page = type_key(&mut runtime).view;
    assert!(!runtime.rerank_settled());
    assert_eq!(runtime.view().generation, page.generation);
}

#[test]
fn the_full_list_seats_online_candidates_as_paging_does_and_retires_page_ids() {
    // The released tail carries a cloud candidate. Paging seats it second; the panel has to agree,
    // and the page drawn before the release must not select by the reordered seats.
    let with_cloud = || {
        let mut runtime = withholding_runtime(12, 8, 5);
        runtime.engine.sources = (0..20).map(|n| if n == 15 { 2 } else { 0 }).collect();
        runtime.engine.codes = vec![String::new(); 20];
        runtime.focus(true).unwrap();
        runtime
    };
    let mut runtime = with_cloud();
    let page = type_key(&mut runtime).view;
    let panel = runtime.all_candidates();
    assert_eq!(panel.candidates.len(), 20);
    assert_eq!(panel.candidates[1].text, "candidate-15");
    assert_eq!(panel.generation, page.generation + 1);
    assert!(matches!(
        runtime.dispatch(Action::Select(page.candidates[1].id)),
        Err(RuntimeError::StaleCandidate)
    ));

    let mut paged = with_cloud();
    type_key(&mut paged);
    for _ in 0..3 {
        paged.dispatch(Action::NextPage).unwrap();
    }
    let texts = |snapshot: CandidateSnapshot| -> Vec<String> {
        snapshot.candidates.into_iter().map(|c| c.text).collect()
    };
    assert_eq!(texts(paged.all_candidates()), texts(panel));
}

/// An engine whose snapshot fails once a candidate has been committed.
struct FailsAfterCommit {
    inner: Fixture,
    committed: bool,
}

impl InputEngine for FailsAfterCommit {
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        if self.committed {
            return Err(RuntimeError::Engine("injected snapshot failure".into()));
        }
        self.inner.snapshot()
    }
    fn character(&mut self, value: u8, shift: bool) -> Result<EngineResult, RuntimeError> {
        self.inner.character(value, shift)
    }
    fn command(&mut self, command: Command) -> Result<EngineResult, RuntimeError> {
        self.inner.command(command)
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.committed = true;
        self.inner.select(index)
    }
    fn select_edge(
        &mut self,
        index: usize,
        edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        self.committed = true;
        self.inner.select_edge(index, edge)
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        let result = self.inner.finish(index)?;
        self.committed = result.has_commit;
        Ok(result)
    }
    fn punctuation(&mut self, value: u8) -> Result<EngineResult, RuntimeError> {
        self.inner.punctuation(value)
    }
}

#[test]
fn a_wubi_auto_commit_survives_a_failed_refresh() {
    let mut runtime = Runtime::new(
        FailsAfterCommit {
            inner: Fixture {
                scheme: 2,
                words: vec!["合成候选".into()],
                ..Fixture::default()
            },
            committed: false,
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    let mut last = None;
    for value in b"wqaa" {
        last = Some(
            runtime
                .dispatch(Action::Character {
                    value: *value,
                    shift: false,
                })
                .unwrap(),
        );
    }
    let last = last.unwrap();
    assert_eq!(last.commit.as_deref(), Some("合成候选"));
    assert!(last
        .diagnostic
        .as_deref()
        .is_some_and(|diagnostic| diagnostic.starts_with("Candidate refresh failed")));
}

#[test]
fn a_blur_commit_survives_a_failed_refresh() {
    let mut runtime = Runtime::new(
        FailsAfterCommit {
            inner: Fixture {
                scheme: KOREAN_SCHEME,
                words: vec!["合成音节".into()],
                local_mode: "none".into(),
                ..Fixture::default()
            },
            committed: false,
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    runtime
        .dispatch(Action::Character {
            value: b'k',
            shift: false,
        })
        .unwrap();

    let blurred = runtime.focus(false).unwrap();
    assert_eq!(
        blurred.commit.as_deref(),
        Some("合成音节-remaining-segments")
    );
    assert_eq!(
        blurred.commit_context.as_ref().unwrap().scheme,
        KOREAN_SCHEME
    );
    assert!(!blurred.view.focused);
    assert!(blurred
        .diagnostic
        .as_deref()
        .is_some_and(|diagnostic| diagnostic.starts_with("Candidate refresh failed")));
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

/// The scheme predicates the runtime reads give, for every existing scheme, exactly what the ordinal comparisons they replaced gave.
#[test]
fn scheme_predicates_reproduce_the_ordinal_rules_they_replace() {
    use super::runtime::{runtime_reorders_candidates, script_conversion};
    use msime_engine::SchemeType;
    for ordinal in 0..=4u8 {
        let scheme = SchemeType::from_u8(ordinal).unwrap();
        // Smart punctuation: neither Japanese nor Korean.
        assert_eq!(
            scheme.host_smart_punctuation(),
            ordinal != 3 && ordinal != KOREAN_SCHEME,
            "{ordinal}"
        );
        // Nine-key: quanpin only.
        assert_eq!(scheme.nine_key(), ordinal == 0, "{ordinal}");
        // Phrase holding, reranking and runner-up demotion: everything but Korean.
        assert_eq!(
            scheme.holds_phrase_progress(),
            ordinal != KOREAN_SCHEME,
            "{ordinal}"
        );
        assert_eq!(
            runtime_reorders_candidates(ordinal),
            ordinal != KOREAN_SCHEME,
            "{ordinal}"
        );
        // Committing on blur and the double Cancel of an open list: Korean only.
        assert_eq!(
            scheme.commits_on_blur(),
            ordinal == KOREAN_SCHEME,
            "{ordinal}"
        );
        assert_eq!(
            scheme.has_openable_candidate_list(),
            ordinal == KOREAN_SCHEME,
            "{ordinal}"
        );
        // The cloud gate refused Korean; Wubi never had a query the Engine called eligible.
        assert_eq!(
            scheme.cloud_eligible(),
            ordinal != 2 && ordinal != KOREAN_SCHEME,
            "{ordinal}"
        );
        // Only the schemes that open local modes listed idle spelling symbols (`/`, `@`).
        assert_eq!(scheme.opens_local_modes(), ordinal <= 1, "{ordinal}");
        assert_eq!(
            script_conversion(ordinal, "none"),
            ordinal <= 2,
            "{ordinal}"
        );
    }
    // The placeholder snapshot of a failed refresh names no scheme and keeps the treatment the ordinal comparisons gave it.
    assert!(runtime_reorders_candidates(255));
    assert!(!script_conversion(255, "none"));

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

fn scheme_runtime(scheme: u8, local_mode: &str) -> Runtime<Fixture> {
    let mut runtime = Runtime::new(
        Fixture {
            scheme,
            local_mode: local_mode.into(),
            words: vec!["甲".into(), "乙".into()],
            ..Fixture::default()
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    runtime
}

/// `chinese_text`, `script_conversion` and `candidate_list_open` for the existing schemes, and the host-facing checks that now read predicates.
#[test]
fn views_carry_the_scheme_traits_of_existing_schemes() {
    for scheme in 0..=4u8 {
        let mut runtime = scheme_runtime(scheme, "none");
        let view = runtime.view();
        assert_eq!(view.chinese_text, scheme <= 2, "{scheme}");
        assert_eq!(view.script_conversion, scheme <= 2, "{scheme}");
        assert!(!view.candidate_list_open, "{scheme}");
        assert_eq!(
            runtime.punctuation_host_context_available(false),
            scheme <= 2,
            "{scheme}"
        );
        assert!(!runtime.punctuation_host_context_available(true));
        assert_eq!(
            matches!(
                runtime.set_nine_key_enabled(true),
                Err(RuntimeError::InvalidNineKeyScheme)
            ),
            scheme != 0,
            "{scheme}"
        );
        if scheme == 0 {
            runtime.set_nine_key_enabled(false).unwrap();
        }

        type_key(&mut runtime);
        let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
        assert_eq!(committed.commit.as_deref(), Some("甲"));
        let context = committed.commit_context.unwrap();
        assert_eq!(context.scheme, scheme);
        assert_eq!(context.script_conversion, scheme <= 2, "{scheme}");
    }
}

/// A Chinese scheme's text is not converted inside the modes whose text is not Chinese, and a commit carries the mode it was made in even when committing leaves that mode.
#[test]
fn script_conversion_stays_off_in_unicode_and_temporary_japanese_modes() {
    for local_mode in ["unicode", "temporary_japanese"] {
        let mut runtime = scheme_runtime(0, local_mode);
        let typed = type_key(&mut runtime);
        assert!(typed.view.chinese_text);
        assert!(!typed.view.script_conversion, "{local_mode}");
        let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
        assert!(
            !committed.commit_context.unwrap().script_conversion,
            "{local_mode}"
        );
        // Selecting returned the fixture to no local mode.
        assert!(committed.view.script_conversion);
    }
    let typed = type_key(&mut scheme_runtime(0, "emoji"));
    assert!(typed.view.script_conversion);
}

/// The view reports an open Hanja list from the Engine rather than leaving hosts to infer it, and discarding the composition with the list open still takes two Cancels: the first closes the list.
#[test]
fn an_open_korean_hanja_list_is_reported_and_discarded_with_two_cancels() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = korean_runtime(directory.path());
    let typed = character(&mut runtime, b'g');
    assert!(!typed.view.candidate_list_open);
    assert!(!typed.view.chinese_text && !typed.view.script_conversion);
    let opened = open_korean_hanja(&mut runtime, "ks");
    assert!(opened.view.candidate_list_open);
    assert!(!opened.view.candidates.is_empty());

    // Escape only closes the list.
    let closed = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(!closed.view.candidate_list_open);
    assert_eq!(closed.view.preedit, "한");

    // Leaving the client with the list open commits the Hangul (commits on blur), whatever is highlighted.
    open_korean_hanja(&mut runtime, "");
    runtime.dispatch(Action::NextCandidate).unwrap();
    let left = runtime.focus(false).unwrap();
    assert_eq!(left.commit.as_deref(), Some("한"));
    assert!(!left.view.candidate_list_open);

    // Attaching a client discards: the first Cancel closes the list and the second takes the syllable.
    runtime.focus(true).unwrap();
    open_korean_hanja(&mut runtime, "gks");
    let attached = runtime.focus(true).unwrap();
    assert!(attached.commit.is_none());
    assert_eq!(attached.view.editing_text, "");
    assert!(!attached.view.candidate_list_open);
}

/// An Engine that spells with punctuation marks it lists in `spelling_symbols`, as Zhuyin's bopomofo keys are, recording every mark it is handed as a character.
struct SpellingMarksEngine {
    scheme: u8,
    symbols: String,
    text: String,
}

impl InputEngine for SpellingMarksEngine {
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        Ok(EngineSnapshot {
            prediction: false,
            scheme: self.scheme,
            nine_key: false,
            nine_key_spellings: Vec::new(),
            nine_key_reading: String::new(),
            nine_key_single_character: false,
            nine_key_strokes: String::new(),
            candidate_codes: Vec::new(),
            candidate_annotations: Vec::new(),
            candidate_sources: Vec::new(),
            candidate_positions: Vec::new(),
            candidate_corrected: Vec::new(),
            candidate_answers_key: Vec::new(),
            candidate_list_open: false,
            microsoft_shuangpin: false,
            shuangpin_profile: "xiaohe".into(),
            answered_by_pinyin_fallback: false,
            wubi_unique_four_code: false,
            local_mode: "none".into(),
            spelling_symbols: self.symbols.clone(),
            dedicated_english: false,
            preedit: self.text.clone(),
            reading: String::new(),
            display_reading: String::new(),
            editing_text: self.text.clone(),
            caret_position: self.text.len(),
            helpcode_trigger: None,
            segment_raw_boundaries: Vec::new(),
            candidates: Vec::new(),
            ..EngineSnapshot::default()
        })
    }
    fn character(&mut self, value: u8, _shift: bool) -> Result<EngineResult, RuntimeError> {
        if !self.symbols.as_bytes().contains(&value) {
            return Ok(empty_result(false));
        }
        self.text.push(char::from(value));
        Ok(empty_result(true))
    }
    fn command(&mut self, _command: Command) -> Result<EngineResult, RuntimeError> {
        self.text.clear();
        Ok(empty_result(true))
    }
    fn select(&mut self, _index: usize) -> Result<EngineResult, RuntimeError> {
        Ok(empty_result(false))
    }
    fn finish(&mut self, _index: usize) -> Result<EngineResult, RuntimeError> {
        Ok(EngineResult {
            handled: !self.text.is_empty(),
            has_commit: !self.text.is_empty(),
            commit: std::mem::take(&mut self.text),
            diagnostic: String::new(),
        })
    }
    fn punctuation(&mut self, _value: u8) -> Result<EngineResult, RuntimeError> {
        Ok(empty_result(false))
    }
    fn select_edge(
        &mut self,
        index: usize,
        _edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        self.select(index)
    }
}

/// The literal-mark route gives a scheme the marks it spells with, as the punctuation route does, while the keys that open a local mode with nothing composed stay literal.
#[test]
fn ascii_punctuation_reaches_a_scheme_that_spells_with_marks() {
    // A scheme that opens no local mode: its listed marks are spelling, idle or composing.
    let mut runtime = Runtime::new(
        SpellingMarksEngine {
            scheme: 3,
            symbols: ",.".into(),
            text: String::new(),
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    let idle = runtime.dispatch(Action::PunctuationAscii(b',')).unwrap();
    assert!(idle.handled && idle.commit.is_none());
    assert_eq!(idle.view.editing_text, ",");
    let composing = runtime.dispatch(Action::PunctuationAscii(b'.')).unwrap();
    assert!(composing.handled && composing.commit.is_none());
    assert_eq!(composing.view.editing_text, ",.");
    // A mark the scheme does not list still ends the composition with the literal mark.
    let ended = runtime.dispatch(Action::PunctuationAscii(b'!')).unwrap();
    assert_eq!(ended.commit.as_deref(), Some(",.!"));

    // A scheme whose idle symbols open modes: the literal route never opens one.
    let mut runtime = Runtime::new(
        SpellingMarksEngine {
            scheme: 0,
            symbols: "/".into(),
            text: String::new(),
        },
        5,
    )
    .unwrap();
    runtime.focus(true).unwrap();
    let literal = runtime.dispatch(Action::PunctuationAscii(b'/')).unwrap();
    assert!(literal.commit.is_none());
    assert_eq!(literal.view.editing_text, "");
}

const VIETNAMESE_SCHEME: u8 = 7;

/// A real Engine on the Vietnamese scheme with the given input method (0 Telex, 1 VNI), focused.
fn vietnamese_runtime(directory: &std::path::Path, input_method: u8) -> Runtime {
    let mut options = real_engine_options(directory);
    options.scheme = VIETNAMESE_SCHEME;
    options.vietnamese_input_method = input_method;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

/// Types `keys` as plain characters, each one composing without a commit.
fn compose_vietnamese(runtime: &mut Runtime, keys: &str) -> Transition {
    let mut last = None;
    for value in keys.bytes() {
        let transition = character(runtime, value);
        assert!(
            transition.handled && transition.commit.is_none(),
            "{keys}: {}",
            value as char
        );
        last = Some(transition);
    }
    last.unwrap()
}

/// A Telex word is shown with its diacritics and no candidates, and Space commits the word and then leaves the space itself to the host, so the text reads `việt ` in that order. The scheme is not Chinese: nothing is script-converted and the host has no smart punctuation to apply.
#[test]
fn a_telex_word_commits_before_the_space_that_ends_it() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = vietnamese_runtime(directory.path(), 0);
    assert!(!runtime.punctuation_host_context_available(false));

    let typed = compose_vietnamese(&mut runtime, "vieejt");
    assert_eq!(typed.view.scheme, VIETNAMESE_SCHEME);
    assert_eq!(typed.view.editing_text, "việt");
    assert_eq!(typed.view.caret_position, "việt".len());
    assert_eq!(typed.view.reading, "");
    assert!(typed.view.candidates.is_empty());
    assert!(!typed.view.candidate_list_open);
    assert!(!typed.view.chinese_text);
    assert!(!typed.view.script_conversion);
    assert!(!runtime.punctuation_host_context_available(false));
    assert!(runtime.online_query().unwrap().is_none());

    // Space commits the word and passes through, so the host inserts the space after it.
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(!space.handled);
    assert_eq!(space.commit.as_deref(), Some("việt"));
    let context = space.commit_context.unwrap();
    assert_eq!(context.scheme, VIETNAMESE_SCHEME);
    assert!(!context.script_conversion);
    assert_eq!(space.view.editing_text, "");

    // Punctuation ends the word and stays ASCII after it.
    compose_vietnamese(&mut runtime, "nam");
    let period = character(&mut runtime, b'.');
    assert!(period.handled);
    assert_eq!(period.commit.as_deref(), Some("nam."));
    compose_vietnamese(&mut runtime, "nam");
    let comma = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert_eq!(comma.commit.as_deref(), Some("nam,"));
    let idle = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert!(!idle.handled && idle.commit.is_none());

    // Enter commits the word and passes through.
    compose_vietnamese(&mut runtime, "xin");
    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert!(!enter.handled);
    assert_eq!(enter.commit.as_deref(), Some("xin"));
}

/// While a VNI word composes, a digit is a tone or vowel key and composes rather than picking a candidate; with nothing composing, a digit is the host's to type.
#[test]
fn vni_digits_compose_while_a_word_is_open() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = vietnamese_runtime(directory.path(), 1);

    let idle = character(&mut runtime, b'1');
    assert!(!idle.handled && idle.commit.is_none());
    assert_eq!(idle.view.editing_text, "");

    compose_vietnamese(&mut runtime, "a");
    assert_eq!(runtime.view().spelling_symbols, "0123456789");
    let digit = character(&mut runtime, b'1');
    assert!(digit.handled && digit.commit.is_none());
    assert_eq!(digit.view.editing_text, "á");

    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(!space.handled);
    assert_eq!(space.commit.as_deref(), Some("á"));

    let word = compose_vietnamese(&mut runtime, "vie65t");
    assert_eq!(word.view.editing_text, "việt");
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(space.commit.as_deref(), Some("việt"));
    assert_eq!(runtime.view().spelling_symbols, "");
}

/// Leaving the client commits the word as shown. The first Escape shows the raw keys again and keeps composing; the second drops the composition and commits nothing.
#[test]
fn vietnamese_blur_commits_and_escape_restores_then_cancels() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = vietnamese_runtime(directory.path(), 0);

    compose_vietnamese(&mut runtime, "vieejt");
    let left = runtime.focus(false).unwrap();
    assert_eq!(left.commit.as_deref(), Some("việt"));
    assert_eq!(left.view.editing_text, "");
    runtime.focus(true).unwrap();
    assert!(runtime.focus(false).unwrap().commit.is_none());

    // Attaching a new client discards a word left open in the previous one.
    runtime.focus(true).unwrap();
    compose_vietnamese(&mut runtime, "vieejt");
    let attached = runtime.focus(true).unwrap();
    assert!(attached.commit.is_none());
    assert_eq!(attached.view.editing_text, "");

    let typed = compose_vietnamese(&mut runtime, "coffee");
    assert_ne!(typed.view.editing_text, "coffee");
    let restored = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(restored.handled && restored.commit.is_none());
    assert_eq!(restored.view.editing_text, "coffee");
    let cancelled = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(cancelled.handled && cancelled.commit.is_none());
    assert_eq!(cancelled.view.editing_text, "");
    assert_eq!(runtime.view().editing_text, "");
}

/// Caps Lock (uppercase without Shift) and Shift both reach the word as uppercase, with the tone still placed on the right vowel; there is no case folding as in Korean.
#[test]
fn vietnamese_uppercase_comes_through() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = vietnamese_runtime(directory.path(), 0);

    for value in *b"VIEEJT" {
        let transition = runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
        assert!(transition.handled && transition.commit.is_none());
    }
    assert_eq!(runtime.view().editing_text, "VIỆT");
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(space.commit.as_deref(), Some("VIỆT"));

    let typed = compose_vietnamese(&mut runtime, "Vieejt");
    assert_eq!(typed.view.editing_text, "Việt");
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(space.commit.as_deref(), Some("Việt"));
}

const TIBETAN_SCHEME: u8 = 8;

/// 藏文方案上已获得焦点的真实 Engine。
fn tibetan_runtime(directory: &std::path::Path) -> Runtime {
    let mut options = real_engine_options(directory);
    options.scheme = TIBETAN_SCHEME;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

/// 把 `keys` 当作普通字符逐个输入，大写字母不带 Shift（威利转写的大写是拼写），每个键都只组字、不上屏。
fn compose_tibetan(runtime: &mut Runtime, keys: &str) -> Transition {
    let mut last = None;
    for value in keys.bytes() {
        let transition = runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
        assert!(
            transition.handled && transition.commit.is_none(),
            "{keys}: {}",
            value as char
        );
        last = Some(transition);
    }
    last.unwrap()
}

/// 威利原文组字时显示转换后的藏文、没有候选；空格键上屏藏文加音节点并吞掉空格，`/` 上屏藏文加垂符，空闲时 `/` 单独上屏垂符。方案不是中文：不做繁简转换，宿主也没有智能标点可用。
#[test]
fn a_tibetan_syllable_commits_with_its_tsheg_and_shad() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = tibetan_runtime(directory.path());
    assert!(!runtime.punctuation_host_context_available(false));
    assert_eq!(runtime.view().spelling_symbols, "'/");

    let typed = compose_tibetan(&mut runtime, "bkra");
    assert_eq!(typed.view.scheme, TIBETAN_SCHEME);
    assert_eq!(typed.view.editing_text, "བཀྲ");
    assert!(typed.view.candidates.is_empty());
    assert!(!typed.view.candidate_list_open);
    assert!(!typed.view.chinese_text);
    assert!(!typed.view.script_conversion);
    assert_eq!(typed.view.spelling_symbols, "'+-./");
    assert!(runtime.online_query().unwrap().is_none());

    // 空格键（宿主的确认命令）上屏音节和音节点，空格本身被吞掉。
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(space.handled);
    assert_eq!(space.commit.as_deref(), Some("བཀྲ་"));
    let context = space.commit_context.unwrap();
    assert_eq!(context.scheme, TIBETAN_SCHEME);
    assert!(!context.script_conversion);
    assert_eq!(space.view.editing_text, "");

    // 作为字符送来的空格也一样。
    compose_tibetan(&mut runtime, "bkra");
    let space = character(&mut runtime, b' ');
    assert!(space.handled);
    assert_eq!(space.commit.as_deref(), Some("བཀྲ་"));

    // 无论宿主走字符、标点还是 ASCII 标点路由，`/` 都交给 Engine 上屏垂符。
    compose_tibetan(&mut runtime, "shis");
    let shad = character(&mut runtime, b'/');
    assert!(shad.handled);
    assert_eq!(shad.commit.as_deref(), Some("ཤིས།"));
    compose_tibetan(&mut runtime, "shis");
    let shad = runtime.dispatch(Action::Punctuation(b'/')).unwrap();
    assert_eq!(shad.commit.as_deref(), Some("ཤིས།"));
    compose_tibetan(&mut runtime, "shis");
    let shad = runtime.dispatch(Action::PunctuationAscii(b'/')).unwrap();
    assert_eq!(shad.commit.as_deref(), Some("ཤིས།"));
    for action in [
        Action::Character {
            value: b'/',
            shift: false,
        },
        Action::Punctuation(b'/'),
        Action::PunctuationAscii(b'/'),
    ] {
        let alone = runtime.dispatch(action).unwrap();
        assert!(alone.handled);
        assert_eq!(alone.commit.as_deref(), Some("།"));
        assert_eq!(alone.view.local_mode, "none");
    }

    // 其他标点先上屏藏文，再跟半角标点；空闲时交回宿主。
    compose_tibetan(&mut runtime, "ka");
    let comma = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert_eq!(comma.commit.as_deref(), Some("ཀ,"));
    let idle = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert!(!idle.handled && idle.commit.is_none());

    // 回车只上屏藏文，不加音节点。
    compose_tibetan(&mut runtime, "ka");
    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert!(enter.handled);
    assert_eq!(enter.commit.as_deref(), Some("ཀ"));
}

/// 拼写符号在组字时是输入：`+` 叠写、`.` 消歧、`'` 小阿、`-` 分隔都进入原文；大写字母不论 Caps Lock 还是 Shift 都是拼写。
#[test]
fn tibetan_spelling_symbols_and_capitals_compose() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = tibetan_runtime(directory.path());

    let stacked = compose_tibetan(&mut runtime, "pad+ma");
    assert_eq!(stacked.view.editing_text, "པདྨ");
    runtime.dispatch(Action::SelectHighlighted).unwrap();

    let disambiguated = compose_tibetan(&mut runtime, "g.yag");
    assert_eq!(disambiguated.view.editing_text, "གཡག");
    runtime.dispatch(Action::SelectHighlighted).unwrap();

    // 空闲时 `'` 也是拼写符号，用来打以小阿开头的音节。
    let achung = compose_tibetan(&mut runtime, "'od");
    assert_eq!(achung.view.editing_text, "འོད");
    runtime.dispatch(Action::SelectHighlighted).unwrap();

    let retroflex = compose_tibetan(&mut runtime, "Ta");
    assert_eq!(retroflex.view.editing_text, "ཊ");
    runtime.dispatch(Action::SelectHighlighted).unwrap();
    let shifted = runtime
        .dispatch(Action::Character {
            value: b'D',
            shift: true,
        })
        .unwrap();
    assert!(shifted.handled && shifted.commit.is_none());
    let vowel = compose_tibetan(&mut runtime, "a");
    assert_eq!(vowel.view.editing_text, "ཌ");

    // 数字结束组字并交回宿主，不转成藏文数字。
    let digit = character(&mut runtime, b'1');
    assert!(!digit.handled);
    assert_eq!(digit.commit.as_deref(), Some("ཌ"));
    let idle = character(&mut runtime, b'1');
    assert!(!idle.handled && idle.commit.is_none());
}

/// 退格删一个威利原文按键；离开客户端时按显示上屏；第一次 Esc 显示回原文并继续组字，第二次丢弃组字。
#[test]
fn tibetan_backspace_blur_and_escape() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = tibetan_runtime(directory.path());

    compose_tibetan(&mut runtime, "sangs");
    let backspace = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert!(backspace.handled && backspace.commit.is_none());
    assert_eq!(backspace.view.editing_text, "སང");

    let left = runtime.focus(false).unwrap();
    assert_eq!(left.commit.as_deref(), Some("སང"));
    assert_eq!(left.view.editing_text, "");
    runtime.focus(true).unwrap();

    // 接入新客户端时丢弃上一个客户端里没打完的音节。
    compose_tibetan(&mut runtime, "bkra");
    let attached = runtime.focus(true).unwrap();
    assert!(attached.commit.is_none());
    assert_eq!(attached.view.editing_text, "");

    compose_tibetan(&mut runtime, "bkra");
    let restored = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(restored.handled && restored.commit.is_none());
    assert_eq!(restored.view.editing_text, "bkra");
    let cancelled = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(cancelled.handled && cancelled.commit.is_none());
    assert_eq!(cancelled.view.editing_text, "");
    assert_eq!(runtime.view().editing_text, "");
}

const CANTONESE_SCHEME: u8 = 5;

/// A `msime-cantonese.db` with a few Jyutping rows, written with the shipped schema.
fn cantonese_dictionary(directory: &std::path::Path) -> String {
    use msime_engine::language_dictionary::{FORMAT_VERSION, METADATA_FORMAT_VERSION, SCHEMA};
    let path = directory.join("msime-cantonese.db");
    let connection = rusqlite::Connection::open(&path).unwrap();
    connection.execute_batch(SCHEMA).unwrap();
    connection
        .execute(
            "INSERT INTO metadata VALUES (?1, ?2)",
            (METADATA_FORMAT_VERSION, FORMAT_VERSION.to_string()),
        )
        .unwrap();
    connection
        .execute_batch(
            "INSERT INTO syllables VALUES ('nei'),('hou'),('ngo'),('ngoi'),('oi'),('i');\
             INSERT INTO entries VALUES ('nei hou','你好',900),('nei hou','妳好',40),('nei','你',5000),('nei','妳',300),('hou','好',4000),('hou','號',500),('ngo','我',6000),('oi','愛',2500),('ngoi','外',1000);",
        )
        .unwrap();
    path.to_str().unwrap().to_owned()
}

/// A real Engine on the Cantonese scheme with the learning switch as given. Since #10758 Cantonese learns like Pinyin while the switch is on (frequency adjustment and words made from pieces), and writes nothing while it is off. Focused.
fn cantonese_runtime(directory: &std::path::Path, learning: bool) -> Runtime {
    let mut options = real_engine_options(directory);
    options.scheme = CANTONESE_SCHEME;
    options.learning = learning;
    options.cantonese_dictionary = cantonese_dictionary(directory);
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

/// Types `keys` as plain characters, each one composing without a commit.
fn compose_cantonese(runtime: &mut Runtime, keys: &str) -> Transition {
    let mut last = None;
    for value in keys.bytes() {
        let transition = character(runtime, value);
        assert!(
            transition.handled && transition.commit.is_none(),
            "{keys}: {}",
            value as char
        );
        last = Some(transition);
    }
    last.unwrap()
}

/// Every table of each SQLite file under `root`, with its row count, to show that nothing was written.
fn database_rows(root: &std::path::Path) -> Vec<(String, String, i64)> {
    let mut rows = Vec::new();
    let mut pending = vec![root.to_path_buf()];
    while let Some(directory) = pending.pop() {
        for entry in std::fs::read_dir(&directory).unwrap() {
            let path = entry.unwrap().path();
            if path.is_dir() {
                pending.push(path);
                continue;
            }
            if path.extension().and_then(|extension| extension.to_str()) != Some("db") {
                continue;
            }
            let connection = rusqlite::Connection::open_with_flags(
                &path,
                rusqlite::OpenFlags::SQLITE_OPEN_READ_ONLY,
            )
            .unwrap();
            let tables: Vec<String> = connection
                .prepare("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
                .unwrap()
                .query_map([], |row| row.get(0))
                .unwrap()
                .collect::<rusqlite::Result<_>>()
                .unwrap();
            for table in tables {
                let count = connection
                    .query_row(&format!("SELECT count(*) FROM \"{table}\""), [], |row| {
                        row.get(0)
                    })
                    .unwrap();
                rows.push((path.display().to_string(), table, count));
            }
        }
    }
    rows.sort();
    rows
}

/// Digits 1–9 pick from the visible page, and `'` is a syllable boundary the Engine takes while a word composes, on the character route and on both punctuation routes. The scheme is Chinese but its text is Traditional as stored, so nothing is script-converted.
#[test]
fn cantonese_digits_select_and_the_apostrophe_reaches_the_engine() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = cantonese_runtime(directory.path(), true);

    let typed = compose_cantonese(&mut runtime, "neihou");
    assert_eq!(typed.view.scheme, CANTONESE_SCHEME);
    assert_eq!(typed.view.editing_text, "nei hou");
    assert_eq!(texts(&typed.view), ["你好", "妳好", "你", "妳"]);
    assert!(typed.view.chinese_text);
    assert!(!typed.view.script_conversion);
    assert!(!typed.view.candidate_list_open);
    assert_eq!(typed.view.spelling_symbols, "'");

    let picked = character(&mut runtime, b'2');
    assert!(picked.handled);
    assert_eq!(picked.commit.as_deref(), Some("妳好"));
    let context = picked.commit_context.unwrap();
    assert_eq!(context.scheme, CANTONESE_SCHEME);
    assert!(!context.script_conversion);
    assert_eq!(picked.view.editing_text, "");
    assert!(picked.view.chinese_text);
    assert!(!picked.view.script_conversion);

    // A digit past the end of the page is swallowed rather than typed into the document.
    compose_cantonese(&mut runtime, "ngo");
    let beyond = character(&mut runtime, b'9');
    assert!(beyond.handled && beyond.commit.is_none());
    assert_eq!(beyond.view.editing_text, "ngo");
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();

    // `ngo'oi` keeps two syllables where the letters alone would read `ngoi` (外) first.
    for (route, action) in [
        (
            "character",
            Action::Character {
                value: b'\'',
                shift: false,
            },
        ),
        ("punctuation", Action::Punctuation(b'\'')),
        ("ascii punctuation", Action::PunctuationAscii(b'\'')),
    ] {
        compose_cantonese(&mut runtime, "ngo");
        let boundary = runtime.dispatch(action).unwrap();
        assert!(boundary.handled && boundary.commit.is_none(), "{route}");
        let typed = compose_cantonese(&mut runtime, "oi");
        assert_eq!(typed.view.editing_text, "ngo oi", "{route}");
        // 首位是两个音节组出的整句（#10557），第二位才是只覆盖 `ngo` 的「我」。
        assert_eq!(texts(&typed.view)[..2], ["我愛", "我"], "{route}");
        let picked = character(&mut runtime, b'2');
        assert_eq!(picked.commit.as_deref(), Some("我"), "{route}");
        let rest = character(&mut runtime, b'1');
        assert_eq!(rest.commit.as_deref(), Some("愛"), "{route}");
        assert_eq!(rest.view.editing_text, "", "{route}");
    }
}

/// A row covering only the leading syllables goes to the document at once, even for a host that draws held phrase pieces, and the rest keeps composing. With the learning switch off nothing the user picks is learned: the journal and the main dictionary keep their rows, and the same reading comes back in the same order. With the switch on Cantonese learns like Pinyin (#10758), which the Engine's own tests cover; here it only serves as the control.
#[test]
fn a_cantonese_partial_selection_commits_at_once_and_learns_nothing_with_learning_off() {
    // The control: the same two pieces picked with learning on make a word, so the comparison below would see a write. It runs in a directory of its own, because the learned rows are read back whatever the switch says and would reorder the candidates below. The baseline is taken after composing, because reading candidates can already create the journal with empty tables, so only the picks themselves can change the counts.
    let control = tempfile::tempdir().unwrap();
    let mut learning = cantonese_runtime(control.path(), true);
    learning.set_phrase_preedit(true);
    compose_cantonese(&mut learning, "neihou");
    let initial = database_rows(control.path());
    let piece = character(&mut learning, b'3');
    assert_eq!(piece.commit.as_deref(), Some("你"));
    let id = piece.view.candidates[1].id;
    let rest = learning.dispatch(Action::Select(id)).unwrap();
    assert_eq!(rest.commit.as_deref(), Some("號"));
    drop(learning);
    msime_engine::flush_personal_learning();
    // Some table must gain rows; a journal created with empty tables does not count as a write.
    let learned = database_rows(control.path());
    assert!(
        learned.iter().any(|(file, table, count)| {
            let previous = initial
                .iter()
                .find(|(before_file, before_table, _)| before_file == file && before_table == table)
                .map_or(0, |(_, _, before)| *before);
            *count > previous
        }),
        "the picks with learning on wrote no rows: {initial:?} -> {learned:?}"
    );

    let directory = tempfile::tempdir().unwrap();
    let mut runtime = cantonese_runtime(directory.path(), false);
    runtime.set_phrase_preedit(true);
    compose_cantonese(&mut runtime, "neihou");
    let before = database_rows(directory.path());
    let first = character(&mut runtime, b'3');
    assert!(first.handled);
    assert_eq!(first.commit.as_deref(), Some("你"));
    assert_eq!(first.view.phrase_prefix, "");
    assert_eq!(first.view.editing_text, "hou");
    assert_eq!(texts(&first.view), ["好", "號"]);
    let id = first.view.candidates[1].id;
    let second = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(second.commit.as_deref(), Some("號"));
    assert_eq!(second.view.phrase_prefix, "");
    assert_eq!(second.view.editing_text, "");

    // Picking the second row again and again does not lift it.
    for _ in 0..3 {
        compose_cantonese(&mut runtime, "neihou");
        assert_eq!(
            character(&mut runtime, b'2').commit.as_deref(),
            Some("妳好")
        );
    }
    let again = compose_cantonese(&mut runtime, "neihou");
    assert_eq!(texts(&again.view), ["你好", "妳好", "你", "妳"]);
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();

    drop(runtime);
    msime_engine::flush_personal_learning();
    assert_eq!(database_rows(directory.path()), before);
}

/// #10085：粤语双拼打 `sxcr` 后点「上」，经宿主点选候选同一条 `Action::Select` 路线上屏的是「上」，不是编码 `sx`；剩下的 `cr` 继续组字并给出「傳」。「粤语」自动识别和独立「粤语双拼」两个入口都走一遍。
#[test]
fn cantonese_shuangpin_tap_commits_the_word_and_keeps_the_rest_composing() {
    for force in [false, true] {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("msime-cantonese.db");
        {
            use msime_engine::language_dictionary::{
                FORMAT_VERSION, METADATA_FORMAT_VERSION, SCHEMA,
            };
            let connection = rusqlite::Connection::open(&path).unwrap();
            connection.execute_batch(SCHEMA).unwrap();
            connection
                .execute(
                    "INSERT INTO metadata VALUES (?1, ?2)",
                    (METADATA_FORMAT_VERSION, FORMAT_VERSION.to_string()),
                )
                .unwrap();
            connection
                .execute_batch(
                    "INSERT INTO syllables VALUES ('soeng'),('soek'),('cyun'),('cyut'),('cuk');\
                     INSERT INTO entries VALUES ('soeng cyun','相傳',978),('soeng','上',9000),('soeng','相',5000),('soek','削',200),('cyun','傳',3000),('cuk','速',2000);",
                )
                .unwrap();
        }
        let mut options = real_engine_options(directory.path());
        options.scheme = CANTONESE_SCHEME;
        options.cantonese_dictionary = path.to_str().unwrap().to_owned();
        options.force_cantonese_shuangpin = force;
        let session = msime_engine::host::Session::new(&options).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();

        let typed = compose_cantonese(&mut runtime, "sxcr");
        assert_eq!(typed.view.editing_text, "sx cr", "force={force}");
        assert_eq!(
            texts(&typed.view),
            ["相傳", "上", "相", "削"],
            "force={force}"
        );
        let id = typed.view.candidates[1].id;
        let picked = runtime.dispatch(Action::Select(id)).unwrap();
        assert_eq!(picked.commit.as_deref(), Some("上"), "force={force}");
        assert_eq!(picked.view.editing_text, "cr", "force={force}");
        assert_eq!(texts(&picked.view), ["傳", "速"], "force={force}");
        let id = picked.view.candidates[0].id;
        let rest = runtime.dispatch(Action::Select(id)).unwrap();
        assert_eq!(rest.commit.as_deref(), Some("傳"), "force={force}");
        assert_eq!(rest.view.editing_text, "", "force={force}");
    }
}

/// The sentence model and the runner-up demotion reorder Chinese lattice readings; a Cantonese or Stroke list comes from its own dictionary in its own order, so neither touches it.
#[test]
fn cantonese_lists_are_never_reranked_or_demoted() {
    let reordered = |scheme: u8, words: &[&str], sources: Vec<u8>, model: Option<SentenceModel>| {
        let mut runtime = Runtime::new(
            Fixture {
                scheme,
                local_mode: "none".into(),
                words: words.iter().map(|word| (*word).to_owned()).collect(),
                codes: vec!["neihou".into(); words.len()],
                sources,
                ..Fixture::default()
            },
            5,
        )
        .unwrap();
        if let Some(model) = model {
            runtime.set_reranker(Some(Reranker::new(std::sync::Arc::new(model))));
        }
        runtime.focus(true).unwrap();
        runtime
            .dispatch(Action::Character {
                value: b'n',
                shift: false,
            })
            .unwrap();
        texts(&runtime.view())
    };
    let rows = ["你", "妳", "尼"];
    let favours = || Some(favouring_model(&['你', '妳', '尼'], &['尼']));
    // The same rows under a pinyin scheme are reranked, so the model would move 尼 up if Cantonese let it.
    assert_eq!(
        reordered(0, &rows, vec![LATTICE_SOURCE; 3], favours()),
        ["尼", "你", "妳"]
    );
    assert_eq!(
        reordered(CANTONESE_SCHEME, &rows, vec![LATTICE_SOURCE; 3], favours()),
        rows
    );
    // Stroke lists come from msime-stroke.db in its own order as well.
    assert_eq!(
        reordered(STROKE_SCHEME, &rows, vec![LATTICE_SOURCE; 3], favours()),
        rows
    );
    let sentences = ["你好嗎", "妳好嗎", "尼好嗎", "你號嗎", "妳號嗎", "你", "好"];
    let sources = || {
        let mut sources = vec![LATTICE_SOURCE; 5];
        sources.extend([0, 0]);
        sources
    };
    assert_eq!(
        reordered(0, &sentences, sources(), None),
        ["你好嗎", "妳好嗎", "尼好嗎", "你", "好"]
    );
    assert_eq!(
        reordered(CANTONESE_SCHEME, &sentences, sources(), None),
        sentences[..5]
    );
}

const ZHUYIN_SCHEME: u8 = 6;

/// A `msime-zhuyin.db` with a few bopomofo rows, written with the shipped schema.
fn zhuyin_dictionary(directory: &std::path::Path) -> String {
    use msime_engine::language_dictionary::{FORMAT_VERSION, METADATA_FORMAT_VERSION, SCHEMA};
    let path = directory.join("msime-zhuyin.db");
    let connection = rusqlite::Connection::open(&path).unwrap();
    connection.execute_batch(SCHEMA).unwrap();
    connection
        .execute(
            "INSERT INTO metadata VALUES (?1, ?2)",
            (METADATA_FORMAT_VERSION, FORMAT_VERSION.to_string()),
        )
        .unwrap();
    connection
        .execute_batch(
            "INSERT INTO syllables VALUES ('ㄋㄧˇ'),('ㄌㄧˇ'),('ㄏㄠˇ'),('ㄊㄞˊ'),('ㄨㄢ'),('ㄇㄚ˙'),('ㄇㄚ'),('ㄝ');\
             INSERT INTO entries VALUES ('ㄋㄧˇ','你',1000),('ㄋㄧˇ','妳',300),('ㄌㄧˇ','李',1200),('ㄏㄠˇ','好',2000),('ㄏㄠˇ','郝',10),('ㄋㄧˇ ㄏㄠˇ','你好',500),('ㄊㄞˊ','台',900),('ㄊㄞˊ','臺',400),('ㄨㄢ','彎',500),('ㄨㄢ','灣',300),('ㄊㄞˊ ㄨㄢ','臺灣',800),('ㄊㄞˊ ㄨㄢ','台灣',600),('ㄇㄚ˙','嗎',800),('ㄇㄚ','媽',700),('ㄝ','欸',50);",
        )
        .unwrap();
    path.to_str().unwrap().to_owned()
}

/// A real Engine on the Zhuyin scheme, focused.
fn zhuyin_runtime(directory: &std::path::Path) -> Runtime {
    let mut options = real_engine_options(directory);
    options.scheme = ZHUYIN_SCHEME;
    options.zhuyin_dictionary = zhuyin_dictionary(directory);
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

/// Types `keys` as plain characters, each one composing without a commit.
fn compose_zhuyin(runtime: &mut Runtime, keys: &str) -> Transition {
    let mut last = None;
    for value in keys.bytes() {
        let transition = character(runtime, value);
        assert!(
            transition.handled && transition.commit.is_none(),
            "{keys}: {}",
            value as char
        );
        last = Some(transition);
    }
    last.unwrap()
}

/// 注音九键：方案 6 接受九键模式，数字和声调字母拼音节，空格命令是一声；候选读音和全拼九键一样按代次校验，选读音只钉住读音、不提交。
#[test]
fn zhuyin_nine_key_spells_with_digits_and_scopes_reading_choices_by_generation() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());
    runtime.set_nine_key_enabled(true).unwrap();
    let idle = runtime.view();
    assert!(idle.nine_key);
    assert_eq!(idle.spelling_symbols, "1234567890");

    let typed = compose_zhuyin(&mut runtime, "28c39c17");
    assert_eq!(typed.view.preedit, "你好17");
    assert_eq!(typed.view.spelling_symbols, "1234567890 ");
    // 空格命令在九键下也是一声。
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(space.handled && space.commit.is_none());
    assert_eq!(space.view.preedit, "你好媽");
    assert_eq!(space.view.editing_text, "28c39c17 ");
    assert_eq!(space.view.nine_key_spellings, ["ㄋㄧˇ", "ㄌㄧˇ"]);
    assert!(space.view.candidates.is_empty());

    let generation = space.view.generation;
    let id = |generation, index| NineKeySpellingId {
        session: space.view.session,
        generation,
        index,
    };
    assert!(matches!(
        runtime.dispatch(Action::ChooseNineKeySpelling(id(generation - 1, 0))),
        Err(RuntimeError::StaleNineKeySpelling)
    ));
    assert!(matches!(
        runtime.dispatch(Action::ChooseNineKeySpelling(id(generation, 2))),
        Err(RuntimeError::StaleNineKeySpelling)
    ));
    let chosen = runtime
        .dispatch(Action::ChooseNineKeySpelling(id(generation, 1)))
        .unwrap();
    assert!(chosen.handled && chosen.commit.is_none());
    assert_eq!(chosen.view.preedit, "李好媽");
    assert!(chosen.view.nine_key_spellings.is_empty());

    assert!(matches!(
        runtime.set_nine_key_enabled(false),
        Err(RuntimeError::CompositionActive)
    ));
    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(enter.commit.as_deref(), Some("李好媽"));
    runtime.set_nine_key_enabled(false).unwrap();
    assert!(!runtime.view().nine_key);
    assert_eq!(runtime.view().spelling_symbols, "125890,./;-");
}

/// The Dachen keys that are digits and marks spell even with nothing composed, on the character route and on both punctuation routes, while a tone key with nothing to complete is the host's to type. The scheme is Chinese but writes Traditional as stored, and the bopomofo keys overlap the host's smart punctuation, so the host has none.
#[test]
fn zhuyin_idle_phonetic_keys_compose_and_idle_tone_keys_type_themselves() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());
    assert!(!runtime.punctuation_host_context_available(false));
    let idle = runtime.view();
    assert_eq!(idle.scheme, ZHUYIN_SCHEME);
    assert_eq!(idle.spelling_symbols, "125890,./;-");
    assert!(idle.chinese_text);
    assert!(!idle.script_conversion);

    for (route, action) in [
        (
            "character 1",
            Action::Character {
                value: b'1',
                shift: false,
            },
        ),
        (
            "character ,",
            Action::Character {
                value: b',',
                shift: false,
            },
        ),
        (
            "character -",
            Action::Character {
                value: b'-',
                shift: false,
            },
        ),
        ("punctuation ,", Action::Punctuation(b',')),
        ("punctuation -", Action::Punctuation(b'-')),
        ("ascii punctuation ,", Action::PunctuationAscii(b',')),
        ("ascii punctuation -", Action::PunctuationAscii(b'-')),
    ] {
        let typed = runtime.dispatch(action).unwrap();
        assert!(typed.handled && typed.commit.is_none(), "{route}");
        assert_eq!(typed.view.editing_text.len(), 1, "{route}");
        assert!(!typed.view.preedit.is_empty(), "{route}");
        assert!(typed.view.spelling_symbols.contains(' '), "{route}");
        let cleared = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
        assert!(cleared.handled && cleared.commit.is_none(), "{route}");
        assert_eq!(cleared.view.editing_text, "", "{route}");
    }

    for value in *b"3467" {
        let typed = character(&mut runtime, value);
        assert!(
            !typed.handled && typed.commit.is_none(),
            "{}",
            value as char
        );
        assert_eq!(typed.view.editing_text, "", "{}", value as char);
    }
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(!space.handled && space.commit.is_none());
}

/// `su3cl3` converts to 你好 with the caret held at the end, and Enter commits the conversion and keeps the key. Nothing is script-converted on the way out.
#[test]
fn zhuyin_enter_commits_the_conversion() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());

    let typed = compose_zhuyin(&mut runtime, "su3cl3");
    assert_eq!(typed.view.editing_text, "su3cl3");
    assert_eq!(typed.view.caret_position, "su3cl3".len());
    assert_eq!(typed.view.preedit, "你好");
    assert!(typed.view.candidates.is_empty());
    assert!(!typed.view.candidate_list_open);
    assert_eq!(typed.view.spelling_symbols, "1234567890,./;- ");

    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert!(enter.handled);
    assert_eq!(enter.commit.as_deref(), Some("你好"));
    let context = enter.commit_context.unwrap();
    assert_eq!(context.scheme, ZHUYIN_SCHEME);
    assert!(!context.script_conversion);
    assert_eq!(enter.view.editing_text, "");
    assert_eq!(enter.view.spelling_symbols, "125890,./;-");
}

/// Space is a spelling key while the Engine lists it: with a syllable pending it is the first tone, and with none pending it opens the list, whether the host sends it as a character or as its Space command. Once the list is open it takes the highlighted row on either route, and it never commits on its own.
#[test]
fn zhuyin_space_is_the_first_tone_and_opens_the_list() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());

    for (route, space) in [
        (
            "character",
            (|| Action::Character {
                value: b' ',
                shift: false,
            }) as fn() -> Action,
        ),
        ("command", || Action::SelectHighlighted),
    ] {
        compose_zhuyin(&mut runtime, "j0");
        let toned = runtime.dispatch(space()).unwrap();
        assert!(toned.handled && toned.commit.is_none(), "{route}");
        assert_eq!(toned.view.preedit, "彎", "{route}");
        assert!(!toned.view.candidate_list_open, "{route}");
        assert!(toned.view.candidates.is_empty(), "{route}");

        let opened = runtime.dispatch(space()).unwrap();
        assert!(opened.handled && opened.commit.is_none(), "{route}");
        assert!(opened.view.candidate_list_open, "{route}");
        assert_eq!(texts(&opened.view), ["彎", "灣"], "{route}");
        assert_eq!(opened.view.spelling_symbols, "0,./;-", "{route}");
        assert_eq!(opened.view.preedit, "彎", "{route}");

        // With the list open Space takes the highlighted row into the conversion and commits nothing.
        runtime.dispatch(Action::NextCandidate).unwrap();
        let picked = runtime.dispatch(space()).unwrap();
        assert!(picked.handled && picked.commit.is_none(), "{route}");
        assert!(!picked.view.candidate_list_open, "{route}");
        assert!(picked.view.candidates.is_empty(), "{route}");
        assert_eq!(picked.view.preedit, "灣", "{route}");
        let enter = runtime
            .dispatch(Action::Command(Command::CommitRaw))
            .unwrap();
        assert_eq!(enter.commit.as_deref(), Some("灣"), "{route}");
    }
}

/// The Down key's command opens the list over the conversion. A digit picks a row on the visible page without committing, `0` is the bopomofo ㄢ and closes the list rather than picking, and Escape closes the list before a second one clears the composition.
#[test]
fn zhuyin_list_digits_select_without_commit_and_escape_steps_back() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());

    compose_zhuyin(&mut runtime, "w96");
    let opened = runtime
        .dispatch(Action::Command(Command::ConvertHanja))
        .unwrap();
    assert!(opened.handled && opened.commit.is_none());
    assert!(opened.view.candidate_list_open);
    assert_eq!(texts(&opened.view), ["台", "臺"]);

    let picked = character(&mut runtime, b'2');
    assert!(picked.handled && picked.commit.is_none());
    assert!(!picked.view.candidate_list_open);
    assert_eq!(picked.view.preedit, "臺");
    assert_eq!(picked.view.editing_text, "w96");

    // `0` with the list open spells ㄢ after the conversion instead of choosing a row.
    runtime
        .dispatch(Action::Command(Command::ConvertHanja))
        .unwrap();
    let zero = character(&mut runtime, b'0');
    assert!(zero.handled && zero.commit.is_none());
    assert!(!zero.view.candidate_list_open);
    assert!(zero.view.candidates.is_empty());
    assert_eq!(zero.view.preedit, "臺ㄢ");

    // Space on a lone ㄢ is not a syllable: it is consumed and changes nothing.
    let toned = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(toned.handled && toned.commit.is_none());
    assert_eq!(toned.view.preedit, "臺ㄢ");

    // A digit past the end of the open page is swallowed and leaves the list as it was.
    let reopened = runtime
        .dispatch(Action::Command(Command::ConvertHanja))
        .unwrap();
    assert!(reopened.view.candidate_list_open);
    let beyond = character(&mut runtime, b'9');
    assert!(beyond.handled && beyond.commit.is_none());
    assert!(beyond.view.candidate_list_open);
    assert_eq!(texts(&beyond.view), texts(&reopened.view));
    assert_eq!(beyond.view.preedit, reopened.view.preedit);

    let closed = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(closed.handled && closed.commit.is_none());
    assert!(!closed.view.candidate_list_open);
    assert!(!closed.view.editing_text.is_empty());
    let cleared = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(cleared.handled && cleared.commit.is_none());
    assert_eq!(cleared.view.editing_text, "");
    assert_eq!(runtime.view().preedit, "");
}

/// A Shift punctuation key commits the conversion followed by its full-width mark, through the character route and the punctuation route alike, whatever the host's punctuation context.
#[test]
fn zhuyin_shift_punctuation_commits_then_inserts_the_full_width_mark() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());

    compose_zhuyin(&mut runtime, "su3cl3");
    let comma = runtime
        .dispatch(Action::Character {
            value: b'<',
            shift: true,
        })
        .unwrap();
    assert!(comma.handled);
    assert_eq!(comma.commit.as_deref(), Some("你好，"));
    assert_eq!(comma.view.editing_text, "");
    assert!(!comma.commit_context.unwrap().script_conversion);

    compose_zhuyin(&mut runtime, "su3");
    let question = runtime.dispatch(Action::Punctuation(b'?')).unwrap();
    assert!(question.handled);
    assert_eq!(question.commit.as_deref(), Some("你？"));
    assert_eq!(question.view.editing_text, "");
}

/// Leaving the client commits the conversion, and attaching a new one discards a conversion left open in the previous one.
#[test]
fn zhuyin_blur_commits_the_conversion() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());

    compose_zhuyin(&mut runtime, "su3cl3");
    let left = runtime.focus(false).unwrap();
    assert_eq!(left.commit.as_deref(), Some("你好"));
    assert_eq!(left.view.editing_text, "");
    runtime.focus(true).unwrap();
    assert!(runtime.focus(false).unwrap().commit.is_none());

    runtime.focus(true).unwrap();
    compose_zhuyin(&mut runtime, "su3");
    runtime
        .dispatch(Action::Command(Command::ConvertHanja))
        .unwrap();
    let attached = runtime.focus(true).unwrap();
    assert!(attached.commit.is_none());
    assert_eq!(attached.view.editing_text, "");
    assert!(!attached.view.candidate_list_open);
}

/// A host that draws held phrase pieces still sees the Zhuyin spelling symbols: the View hides them only behind a held piece, and a Zhuyin pick from the open list joins the conversion rather than starting a phrase, so no piece is ever held.
#[test]
fn zhuyin_spelling_symbols_stay_visible_with_phrase_preedit() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = zhuyin_runtime(directory.path());
    runtime.set_phrase_preedit(true);
    assert_eq!(runtime.view().spelling_symbols, "125890,./;-");

    let typed = compose_zhuyin(&mut runtime, "su3cl3");
    assert_eq!(typed.view.spelling_symbols, "1234567890,./;- ");
    let opened = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(opened.view.candidate_list_open);
    assert_eq!(opened.view.spelling_symbols, "0,./;-");
    assert_eq!(texts(&opened.view), ["你好", "好", "郝"]);

    let picked = character(&mut runtime, b'3');
    assert!(picked.handled && picked.commit.is_none());
    assert_eq!(picked.view.phrase_prefix, "");
    assert_eq!(picked.view.preedit, "你郝");
    assert_eq!(picked.view.spelling_symbols, "1234567890,./;- ");

    // A phonetic mark still spells on every route, where a held piece would have turned it into punctuation.
    let mark = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert!(mark.handled && mark.commit.is_none());
    assert_eq!(mark.view.phrase_prefix, "");
    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(enter.commit.as_deref(), Some("你郝"));
    assert_eq!(enter.view.phrase_prefix, "");
}

const STROKE_SCHEME: u8 = 9;

/// A `msime-stroke.db` with a few single characters keyed by their stroke letters, written with the shipped schema. `土` has two codes, as characters with variant stroke orders do in the real data. The weights are made up.
fn stroke_dictionary(directory: &std::path::Path) -> String {
    use msime_engine::language_dictionary::{FORMAT_VERSION, METADATA_FORMAT_VERSION, SCHEMA};
    let path = directory.join("msime-stroke.db");
    let connection = rusqlite::Connection::open(&path).unwrap();
    connection.execute_batch(SCHEMA).unwrap();
    connection
        .execute(
            "INSERT INTO metadata VALUES (?1, ?2)",
            (METADATA_FORMAT_VERSION, FORMAT_VERSION.to_string()),
        )
        .unwrap();
    connection
        .execute_batch(
            "INSERT INTO syllables VALUES ('h'),('s'),('p'),('n'),('z');\
             INSERT INTO entries VALUES ('h','一',9000),('hh','二',5000),('hhh','三',4000),('hs','十',4500),('hsh','土',2000),('hshh','土',10),('hhsh','王',2500),('hpn','大',5500),('pn','人',6000),('szh','口',3500);",
        )
        .unwrap();
    path.to_str().unwrap().to_owned()
}

/// A real Engine on the Stroke scheme with learning on, so a learning path the scheme failed to skip would write. Focused.
fn stroke_runtime(directory: &std::path::Path) -> Runtime {
    let mut options = real_engine_options(directory);
    options.scheme = STROKE_SCHEME;
    options.learning = true;
    options.stroke_dictionary = stroke_dictionary(directory);
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

/// Types `keys` as plain characters, each one composing without a commit.
fn compose_stroke(runtime: &mut Runtime, keys: &str) -> Transition {
    let mut last = None;
    for value in keys.bytes() {
        let transition = character(runtime, value);
        assert!(
            transition.handled && transition.commit.is_none(),
            "{keys}: {}",
            value as char
        );
        last = Some(transition);
    }
    last.unwrap()
}

/// The stroke letters compose on the character route and the preedit draws their glyphs while editing_text keeps the letters; exact matches lead and completions follow, each character once. Digits 1-9 pick from the visible page, since the scheme spells with no digit or symbol. The text is written as stored, so nothing is script-converted.
#[test]
fn stroke_letters_compose_and_digits_select() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = stroke_runtime(directory.path());
    let idle = runtime.view();
    assert_eq!(idle.scheme, STROKE_SCHEME);
    assert_eq!(idle.spelling_symbols, "");
    assert!(idle.chinese_text);
    assert!(!idle.script_conversion);

    let typed = compose_stroke(&mut runtime, "hs");
    assert_eq!(typed.view.scheme, STROKE_SCHEME);
    assert_eq!(typed.view.editing_text, "hs");
    assert_eq!(typed.view.caret_position, 2);
    assert_eq!(typed.view.preedit, "一丨");
    assert_eq!(typed.view.reading, "一丨");
    assert_eq!(texts(&typed.view), ["十", "土"]);
    assert_eq!(typed.view.spelling_symbols, "");
    assert!(!typed.view.candidate_list_open);
    assert!(typed.view.chinese_text);
    assert!(!typed.view.script_conversion);

    let picked = character(&mut runtime, b'2');
    assert!(picked.handled);
    assert_eq!(picked.commit.as_deref(), Some("土"));
    let context = picked.commit_context.unwrap();
    assert_eq!(context.scheme, STROKE_SCHEME);
    assert!(!context.script_conversion);
    assert_eq!(picked.view.editing_text, "");
    assert_eq!(picked.view.preedit, "");

    // A digit past the end of the page is swallowed rather than typed into the document.
    compose_stroke(&mut runtime, "szh");
    let beyond = character(&mut runtime, b'9');
    assert!(beyond.handled && beyond.commit.is_none());
    assert_eq!(beyond.view.editing_text, "szh");
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
}

/// With nothing composed only h s p n z start a composition: the wildcard, the other letters and the digits go back to the host to type. While composing the wildcard appends a stroke that matches any one, other letters are swallowed without touching the composition, Backspace drops the last stroke and Escape clears it all.
#[test]
fn stroke_wildcard_and_other_letters_follow_the_composition() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = stroke_runtime(directory.path());

    for value in *b"xa1" {
        let typed = character(&mut runtime, value);
        assert!(
            !typed.handled && typed.commit.is_none(),
            "{}",
            value as char
        );
        assert_eq!(typed.view.editing_text, "", "{}", value as char);
    }

    compose_stroke(&mut runtime, "hs");
    for value in *b"aqy" {
        let swallowed = character(&mut runtime, value);
        assert!(
            swallowed.handled && swallowed.commit.is_none(),
            "{}",
            value as char
        );
        assert_eq!(swallowed.view.editing_text, "hs", "{}", value as char);
        assert_eq!(swallowed.view.preedit, "一丨", "{}", value as char);
    }

    let wildcard = character(&mut runtime, b'x');
    assert!(wildcard.handled && wildcard.commit.is_none());
    assert_eq!(wildcard.view.editing_text, "hsx");
    assert_eq!(wildcard.view.preedit, "一丨＊");
    assert_eq!(texts(&wildcard.view), ["土"]);

    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert!(back.handled && back.commit.is_none());
    assert_eq!(back.view.editing_text, "hs");
    assert_eq!(texts(&back.view), ["十", "土"]);

    // A wildcard in the middle matches any one stroke there.
    let middle = compose_stroke(&mut runtime, "xh");
    assert_eq!(middle.view.preedit, "一丨＊一");
    assert_eq!(texts(&middle.view), ["土"]);

    let cleared = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(cleared.handled && cleared.commit.is_none());
    assert_eq!(cleared.view.editing_text, "");
    assert!(cleared.view.candidates.is_empty());
}

/// Space takes the highlighted row, Enter commits the typed letters, and a composition with no match commits its letters on Space as well. Leaving the client commits nothing.
#[test]
fn stroke_space_picks_and_enter_commits_the_letters() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = stroke_runtime(directory.path());

    compose_stroke(&mut runtime, "hh");
    runtime.dispatch(Action::NextCandidate).unwrap();
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(space.handled);
    assert_eq!(space.commit.as_deref(), Some("三"));
    assert_eq!(space.commit_context.unwrap().scheme, STROKE_SCHEME);
    assert_eq!(space.view.editing_text, "");

    compose_stroke(&mut runtime, "pn");
    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert!(enter.handled);
    assert_eq!(enter.commit.as_deref(), Some("pn"));
    assert_eq!(enter.view.editing_text, "");

    let unmatched = compose_stroke(&mut runtime, "zzz");
    assert!(unmatched.view.candidates.is_empty());
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(space.handled);
    assert_eq!(space.commit.as_deref(), Some("zzz"));
    assert_eq!(space.view.editing_text, "");

    compose_stroke(&mut runtime, "hs");
    let left = runtime.focus(false).unwrap();
    assert!(left.commit.is_none());
}

/// Punctuation while composing commits the top row followed by the full-width mark.
#[test]
fn stroke_punctuation_commits_the_top_row_then_the_mark() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = stroke_runtime(directory.path());

    compose_stroke(&mut runtime, "pn");
    let comma = runtime
        .dispatch(Action::Character {
            value: b',',
            shift: false,
        })
        .unwrap();
    assert!(comma.handled);
    assert_eq!(comma.commit.as_deref(), Some("人，"));
    assert_eq!(comma.view.editing_text, "");

    compose_stroke(&mut runtime, "hpn");
    let question = runtime.dispatch(Action::Punctuation(b'?')).unwrap();
    assert!(question.handled);
    assert_eq!(question.commit.as_deref(), Some("大？"));
    assert_eq!(question.view.editing_text, "");

    // The apostrophe separates no syllables under Stroke, so it is punctuation like the rest: the Windows Server and the Linux hosts send it here rather than as composition input.
    compose_stroke(&mut runtime, "pn");
    let apostrophe = runtime.dispatch(Action::Punctuation(b'\'')).unwrap();
    assert!(apostrophe.handled);
    let written = apostrophe.commit.unwrap();
    assert!(
        written.starts_with('人') && written.chars().count() == 2,
        "{written}"
    );
    assert_eq!(apostrophe.view.editing_text, "");
}

/// Picking a lower row again and again does not lift it, and nothing the user picks is written to any database.
#[test]
fn stroke_selections_learn_nothing() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = stroke_runtime(directory.path());
    let first = compose_stroke(&mut runtime, "hh");
    assert_eq!(texts(&first.view), ["二", "三", "王"]);
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    let before = database_rows(directory.path());

    for _ in 0..3 {
        compose_stroke(&mut runtime, "hh");
        assert_eq!(character(&mut runtime, b'3').commit.as_deref(), Some("王"));
    }
    let again = compose_stroke(&mut runtime, "hh");
    assert_eq!(texts(&again.view), ["二", "三", "王"]);
    runtime.dispatch(Action::Command(Command::Cancel)).unwrap();

    drop(runtime);
    msime_engine::flush_personal_learning();
    assert_eq!(database_rows(directory.path()), before);
}

// ---- 网址模式 ----

/// 用真实引擎（空词库）建一个指定方案的 runtime。
fn url_runtime(directory: &std::path::Path, scheme: u8) -> Runtime {
    let mut options = real_engine_options(directory);
    options.scheme = scheme;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

fn type_characters(runtime: &mut Runtime, text: &str) {
    for value in text.bytes() {
        let transition = character(runtime, value);
        assert!(
            transition.handled && transition.commit.is_none(),
            "{:?} of {text:?}: {transition:?}",
            value as char
        );
    }
}

// runtime 在把标点交给引擎前会先结束组字；只有引擎在 `spelling_symbols` 里列出的触发键才改走 `character`，所以 `www` 后的 `.` 能进入网址模式而不是先上屏。
#[test]
fn url_mode_opens_on_the_punctuation_route() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "www");
    assert_eq!(runtime.view().spelling_symbols, ".@#$%&");
    let opened = runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    assert!(opened.handled && opened.commit.is_none(), "{opened:?}");
    assert_eq!(opened.view.local_mode, "url");
    assert_eq!(opened.view.editing_text, "www.");
    type_characters(&mut runtime, "google");
    let dot = runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    assert!(dot.handled && dot.commit.is_none(), "{dot:?}");
    type_characters(&mut runtime, "com");
    let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("www.google.com"));
    let context = committed.commit_context.unwrap();
    assert_eq!(context.local_mode, "url");
    // 网址是用户打出来的，计入打字统计。
    assert!(context.typing_statistics);
    assert_eq!(committed.view.local_mode, "none");
    assert!(committed.view.editing_text.is_empty());
}

// 宿主把 `:` 当作字符送来（Character 路由）时同样进入网址模式。
#[test]
fn url_mode_opens_on_the_character_route() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "https");
    let colon = character(&mut runtime, b':');
    assert!(colon.handled && colon.commit.is_none(), "{colon:?}");
    assert_eq!(colon.view.local_mode, "url");
    type_characters(&mut runtime, "//x.com:8080/a?b=1");
    let enter = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(enter.commit.as_deref(), Some("https://x.com:8080/a?b=1"));
}

// 字面标点路由（PunctuationAscii）不负责入口：宿主在这条路由上要的是字面符号，组字中的 `.` 照旧结束组字。进入网址模式后，这条路由上的网址符号都是输入。
#[test]
fn url_mode_takes_symbols_on_the_punctuation_ascii_route() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "www");
    let literal = runtime.dispatch(Action::PunctuationAscii(b'.')).unwrap();
    assert!(literal
        .commit
        .as_deref()
        .is_some_and(|text| text.ends_with('.')));
    assert_eq!(literal.view.local_mode, "none");

    type_characters(&mut runtime, "www");
    runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    type_characters(&mut runtime, "a");
    for value in *b"./?=&#" {
        let transition = runtime.dispatch(Action::PunctuationAscii(value)).unwrap();
        assert!(
            transition.handled && transition.commit.is_none(),
            "{:?}: {transition:?}",
            value as char
        );
    }
    assert_eq!(runtime.view().editing_text, "www.a./?=&#");
    assert_eq!(runtime.view().local_mode, "url");
}

#[test]
fn url_digit_is_input_not_a_pick() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "www");
    runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    for value in *b"1234567890" {
        let transition = character(&mut runtime, value);
        assert!(
            transition.handled && transition.commit.is_none(),
            "{value} picked a candidate: {transition:?}"
        );
    }
    assert_eq!(runtime.view().editing_text, "www.1234567890");
    assert_eq!(runtime.view().local_mode, "url");
}

// 网址不收的符号结束网址：先上屏网址，再接上中文标点。
#[test]
fn url_mark_outside_the_url_commits_it_before_the_mark() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "www");
    runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    type_characters(&mut runtime, "a");
    let quote = character(&mut runtime, b'"');
    assert_eq!(quote.commit.as_deref(), Some("www.a\u{201c}"));
    assert_eq!(quote.view.local_mode, "none");
}

// 五笔码长上限是 4，`http` 后的 `s` 本会被拒绝；这里直接进入网址模式，空码的 `http` 也不会被顶字上屏。
#[test]
fn url_https_opens_on_the_fifth_wubi_letter() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 2);
    type_characters(&mut runtime, "http");
    assert_eq!(runtime.view().editing_text, "http");
    let s = character(&mut runtime, b's');
    assert!(s.handled && s.commit.is_none(), "{s:?}");
    assert_eq!(s.view.local_mode, "url");
    assert_eq!(s.view.editing_text, "https");
    let colon = runtime.dispatch(Action::Punctuation(b':')).unwrap();
    assert!(colon.handled && colon.commit.is_none(), "{colon:?}");
    assert_eq!(runtime.view().editing_text, "https:");
}

// 删掉触发键退回组字。
#[test]
fn url_backspace_past_the_trigger_returns_to_the_composition() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "www");
    runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    let back = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert!(back.handled && back.commit.is_none());
    assert_eq!(back.view.local_mode, "none");
    assert_eq!(back.view.editing_text, "www");
    assert_eq!(back.view.spelling_symbols, ".@#$%&");
}

// 空格上屏网址本身，不在末尾带空格；Esc 丢弃网址不上屏，回到没有本地模式的状态。
#[test]
fn url_space_commits_the_url_alone_and_escape_discards_it() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "www");
    runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    type_characters(&mut runtime, "a");
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert!(space.handled, "{space:?}");
    assert_eq!(space.commit.as_deref(), Some("www.a"));
    assert_eq!(space.view.local_mode, "none");
    assert!(space.view.editing_text.is_empty());

    type_characters(&mut runtime, "www");
    runtime.dispatch(Action::Punctuation(b'.')).unwrap();
    type_characters(&mut runtime, "a");
    let escape = runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    assert!(escape.commit.is_none(), "{escape:?}");
    assert_eq!(escape.view.local_mode, "none");
    assert!(escape.view.editing_text.is_empty());
}

// 邮箱后缀显示着时，数字仍是网址的一部分而不是选候选；空格上屏的是打的网址，点选后缀才上屏整个邮箱。
#[test]
fn url_email_suffixes_leave_digits_and_space_to_the_address() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "abc");
    assert_eq!(runtime.view().spelling_symbols, "@#$%&");
    let at = runtime.dispatch(Action::Punctuation(b'@')).unwrap();
    assert!(at.handled && at.commit.is_none(), "{at:?}");
    assert_eq!(at.view.local_mode, "url");
    assert_eq!(texts(&at.view)[..3], ["abc@", "abc@qq.com", "abc@163.com"]);
    let digit = character(&mut runtime, b'1');
    assert!(digit.handled && digit.commit.is_none(), "{digit:?}");
    assert_eq!(
        texts(&digit.view),
        [
            "abc@1",
            "abc@163.com",
            "abc@126.com",
            "abc@139.com",
            "abc@189.cn"
        ]
    );
    let space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(space.commit.as_deref(), Some("abc@1"));

    type_characters(&mut runtime, "abc");
    runtime.dispatch(Action::Punctuation(b'@')).unwrap();
    let id = runtime.view().candidates[1].id;
    let picked = runtime.dispatch(Action::Select(id)).unwrap();
    assert_eq!(picked.commit.as_deref(), Some("abc@qq.com"));
    assert_eq!(picked.view.local_mode, "none");
}

// 选中组字里的 `https://` 不上屏，以它进入网址模式；选中补全了顶级域名的行同样不上屏。
#[test]
fn url_completions_picked_through_the_runtime_keep_composing() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = url_runtime(directory.path(), 0);
    type_characters(&mut runtime, "htt");
    let view = runtime.view();
    let at = texts(&view)
        .iter()
        .position(|text| text == "https://")
        .unwrap();
    let picked = runtime
        .dispatch(Action::Select(view.candidates[at].id))
        .unwrap();
    assert!(picked.handled && picked.commit.is_none(), "{picked:?}");
    assert_eq!(picked.view.local_mode, "url");
    assert_eq!(picked.view.editing_text, "https://");
    type_characters(&mut runtime, "example");
    let id = runtime.view().candidates[1].id;
    let tld = runtime.dispatch(Action::Select(id)).unwrap();
    assert!(tld.handled && tld.commit.is_none(), "{tld:?}");
    assert_eq!(tld.view.editing_text, "https://example.com");
    let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("https://example.com"));
}

/// 整句改字：左右键在整句的汉字之间移动，选中的候选替换光标处那一段，确认后上屏改好的整句。
#[test]
fn the_sentence_is_corrected_in_place_and_committed_whole() {
    let directory = tempfile::tempdir().unwrap();
    let dictionaries = directory.path().join("dictionaries");
    std::fs::create_dir_all(&dictionaries).unwrap();
    rusqlite::Connection::open(dictionaries.join(msime_engine::assets::MAIN_DICTIONARY))
        .unwrap()
        .execute_batch(
            "CREATE TABLE tbl_1_w(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_w VALUES('wo','w','我',9000);\
             CREATE TABLE tbl_1_q(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_q VALUES('qu','q','去',9000);\
             CREATE TABLE tbl_1_b(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_b VALUES('bei','b','被',9000),('bei','b','北',5000);\
             CREATE TABLE tbl_1_j(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_j VALUES('jing','j','经',9000),('jing','j','京',3000);\
             CREATE TABLE tbl_2_b(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_2_b VALUES('bei''jing','bj','背景',30000),('bei''jing','bj','北京',20000);",
        )
        .unwrap();
    let options = real_engine_options(directory.path());
    let mut runtime = Runtime::new(msime_engine::host::Session::new(&options).unwrap(), 5).unwrap();
    runtime.focus(true).unwrap();
    type_characters(&mut runtime, "woqubeijing");
    assert_eq!(texts(&runtime.view())[0], "我去背景");
    assert!(runtime.view().conversion.is_empty());

    let entered = runtime
        .dispatch(Action::Command(Command::ConversionLeft))
        .unwrap();
    assert_eq!(entered.view.conversion, "我去背景");
    assert_eq!(
        (
            entered.view.conversion_focus_start,
            entered.view.conversion_focus_end
        ),
        (3, 4)
    );
    let json = serde_json::to_value(&entered.view).unwrap();
    assert_eq!(json["conversion"], "我去背景");
    assert_eq!(json["conversion_focus_start"], 3);

    // 换了焦点，高亮回到第一个候选。
    runtime.dispatch(Action::NextCandidate).unwrap();
    let moved = runtime
        .dispatch(Action::Command(Command::ConversionLeft))
        .unwrap();
    assert_eq!(texts(&moved.view)[..2], ["背景", "北京"]);
    assert_eq!(moved.view.candidates[0].id.index, 0);
    assert_eq!(runtime.highlighted, 0);

    // 数字 2 选「北京」：替换这一段，不上屏。
    let picked = character(&mut runtime, b'2');
    assert!(picked.commit.is_none());
    assert_eq!(picked.view.conversion, "我去北京");
    assert_eq!(picked.view.conversion_focus_start, 4);
    assert!(picked.view.candidates.is_empty());
    let committed = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(committed.commit.as_deref(), Some("我去北京"));
    assert!(committed.view.conversion.is_empty());
    assert!(committed.view.editing_text.is_empty());

    // 回车上屏改好的汉字；它不是拼出来的英文单词，不去学英文词库（这里没有英文词库，学了就会报诊断）。
    type_characters(&mut runtime, "woqubeijing");
    runtime
        .dispatch(Action::Command(Command::ConversionLeft))
        .unwrap();
    runtime
        .dispatch(Action::Command(Command::ConversionLeft))
        .unwrap();
    character(&mut runtime, b'2');
    let entered = runtime
        .dispatch(Action::Command(Command::CommitRaw))
        .unwrap();
    assert_eq!(entered.commit.as_deref(), Some("我去北京"));
    assert_eq!(entered.diagnostic, None);
}

/// 读音 ni 有六个本地候选的真 Engine，每页 `page_size` 个候选。
fn ai_answer_runtime(root: &std::path::Path, page_size: u8) -> Runtime {
    let dictionaries = root.join("dictionaries");
    std::fs::create_dir_all(&dictionaries).unwrap();
    rusqlite::Connection::open(dictionaries.join(msime_engine::assets::MAIN_DICTIONARY))
        .unwrap()
        .execute_batch(
            "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_n VALUES('ni','n','你',100),('ni','n','拟',90),('ni','n','妮',80),\
             ('ni','n','倪',70),('ni','n','泥',60),('ni','n','尼',50);",
        )
        .unwrap();
    let session = msime_engine::host::Session::new(&real_engine_options(root)).unwrap();
    let mut runtime = Runtime::new(session, page_size).unwrap();
    runtime.focus(true).unwrap();
    runtime
}

#[test]
fn moving_the_caret_invalidates_candidates_from_the_previous_prefix() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = ai_answer_runtime(directory.path(), 5);
    rusqlite::Connection::open(
        directory
            .path()
            .join("dictionaries")
            .join(msime_engine::assets::MAIN_DICTIONARY),
    )
    .unwrap()
    .execute_batch(
        "CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_h VALUES('hao','h','好',100);\
         CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_2_n VALUES('ni''hao','nh','你好',1000);",
    )
    .unwrap();

    for caret in [Some(2), None] {
        type_characters(&mut runtime, "nihao");
        if caret.is_none() {
            runtime.set_caret(Some(2)).unwrap();
        }
        let before = runtime.view();
        assert_eq!(
            before.candidates[0].text,
            if caret.is_some() { "你好" } else { "你" }
        );
        let old = before.candidates[0].id;

        runtime.set_caret(caret).unwrap();

        let after = runtime.view();
        assert_ne!(before.candidates[0].text, after.candidates[0].text);
        let stale = runtime.dispatch(Action::Select(old));
        assert!(
            matches!(stale, Err(RuntimeError::StaleCandidate)),
            "{stale:?}"
        );
        assert_eq!(runtime.view().editing_text, "nihao");
        let selected = runtime
            .dispatch(Action::Select(after.candidates[0].id))
            .unwrap();
        assert_eq!(
            selected.commit.as_deref(),
            Some(after.candidates[0].text.as_str())
        );
        assert_eq!(
            selected.view.editing_text,
            if caret.is_some() { "hao" } else { "" }
        );
        runtime.dispatch(Action::Command(Command::Cancel)).unwrap();
    }
}

#[test]
fn moving_the_caret_does_not_change_engine_after_generation_exhaustion() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = ai_answer_runtime(directory.path(), 5);
    type_characters(&mut runtime, "ni");
    runtime.generation = u64::MAX;
    let before = runtime.engine.snapshot().unwrap();

    assert!(matches!(
        runtime.set_caret(Some(1)),
        Err(RuntimeError::IdentityExhausted)
    ));
    assert_eq!(runtime.engine.snapshot().unwrap(), before);
    assert_eq!(runtime.view().caret_position, 2);
}

fn apply_ai_answer(runtime: &mut Runtime, words: &[&str]) -> bool {
    let mut query = runtime.online_query().unwrap().unwrap();
    query.ai_assistant =
        Some(serde_json::from_value(json!({"enabled": true, "candidate_limit": 3})).unwrap());
    let words: Vec<String> = words.iter().map(|word| (*word).to_owned()).collect();
    runtime.apply_online_candidates(&query, &words, 1).unwrap()
}

/// #6888：真 Engine 上的 AI 回答。等回答时没有占位行，第一页全是本地候选；回答到达后第一条 AI 候选坐第一页最后一格，前面的候选一个都不挪，原来在最后一格的候选是第二页的第一个；翻页回来它还在那里，数字键按的就是画出来的那一格。
#[test]
fn the_ai_answer_takes_the_last_slot_of_the_first_page_without_moving_the_rest() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = ai_answer_runtime(directory.path(), 5);
    type_characters(&mut runtime, "ni");
    let before = runtime.view();
    assert_eq!(texts(&before), ["你", "拟", "妮", "倪", "泥"]);
    assert!(before
        .candidates
        .iter()
        .all(|candidate| candidate.source != 3 && candidate.source != 12));

    assert!(apply_ai_answer(
        &mut runtime,
        &["合成一", "合成二", "合成三"]
    ));
    let after = runtime.view();
    assert_eq!(texts(&after), ["你", "拟", "妮", "倪", "合成一"]);
    assert_eq!(after.candidates[4].source, 3);
    let all: Vec<String> = runtime
        .all_candidates()
        .candidates
        .into_iter()
        .map(|candidate| candidate.text)
        .collect();
    assert_eq!(
        all,
        [
            "你",
            "拟",
            "妮",
            "倪",
            "合成一",
            "泥",
            "尼",
            "合成二",
            "合成三"
        ]
    );

    let second = runtime.dispatch(Action::NextPage).unwrap().view;
    assert_eq!(texts(&second)[0], "泥");
    let first = runtime.dispatch(Action::PreviousPage).unwrap().view;
    assert_eq!(texts(&first), texts(&after));
    let digit = character(&mut runtime, b'5');
    assert_eq!(digit.commit.as_deref(), Some("合成一"));
}

/// 第一页排不满时 AI 候选紧跟在本地候选之后，什么都不挪；回答的词都已在列表里时列表不变。
#[test]
fn a_short_first_page_takes_the_ai_answer_after_its_last_row() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = ai_answer_runtime(directory.path(), 9);
    type_characters(&mut runtime, "ni");
    let before = texts(&runtime.view());
    assert_eq!(before, ["你", "拟", "妮", "倪", "泥", "尼"]);

    assert!(apply_ai_answer(&mut runtime, &["妮"]));
    assert_eq!(texts(&runtime.view()), before);

    assert!(apply_ai_answer(&mut runtime, &["合成一", "合成二"]));
    assert_eq!(
        texts(&runtime.view()),
        ["你", "拟", "妮", "倪", "泥", "尼", "合成一", "合成二"]
    );
}

/// #6888：重排模型不拿 AI 候选和已退役的占位行比较。在线座位总会把 AI 行放回第一页最后一格和列表末尾，若让它们参与，回答一到就可能抢走本来要提到首位的本地候选，本地候选的次序随之改变。
#[test]
fn the_reranker_never_weighs_ai_rows_or_their_placeholder() {
    use msime_engine::ordering::{rerank_pick, ParallelOrderRows};
    let mut reranker = Reranker::new(std::sync::Arc::new(favouring_model(
        &['寒', '韓', '漢'],
        &['漢'],
    )));
    let texts: Vec<String> = ["寒", "韓", "漢"].map(str::to_owned).to_vec();
    let answers = vec![true; 3];
    let corrected = vec![false; 3];
    for (source, expected) in [(LATTICE_SOURCE, Some(2)), (3, None), (12, None)] {
        let sources = vec![LATTICE_SOURCE, LATTICE_SOURCE, source];
        let rows = ParallelOrderRows::new(&texts, &sources, &answers, &corrected);
        assert_eq!(
            rerank_pick(&mut reranker, "", 0, true, &rows),
            expected,
            "source {source}"
        );
    }
}

#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
mod candidate_transform;
mod clipboard_commands;
#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
mod plugin_commands;
/// 拼音拆不开、英文完全匹配时引擎把英文放在首位（如 `hello`），句子模型不把它偏爱的中文行转到英文前面。英文行不算词典命中，若不挡住，开了句子模型的用户就看不到引擎的这个安排。首行换成整句时模型照常提它偏爱的行。
#[test]
fn the_reranker_leaves_a_leading_english_word_in_place() {
    use msime_engine::ordering::{rerank_pick, ParallelOrderRows};
    let mut reranker = Reranker::new(std::sync::Arc::new(favouring_model(
        &['何', '咯', '和'],
        &['和'],
    )));
    let texts: Vec<String> = ["hello", "何咯", "和"].map(str::to_owned).to_vec();
    let answers = vec![true; 3];
    let corrected = vec![false; 3];
    for (leader, expected) in [(LATTICE_SOURCE, Some(2)), (4, None)] {
        let sources = vec![leader, LATTICE_SOURCE, 0];
        let rows = ParallelOrderRows::new(&texts, &sources, &answers, &corrected);
        assert_eq!(
            rerank_pick(&mut reranker, "", 0, true, &rows),
            expected,
            "leader source {leader}"
        );
    }
}

/// 日文混输行领先时句子模型不重排；它在别的位置时模型也不拿它比较、不把它提到首位。
#[test]
fn the_reranker_leaves_mixed_japanese_rows_alone() {
    use msime_engine::ordering::{rerank_pick, ParallelOrderRows};
    let mut reranker = Reranker::new(std::sync::Arc::new(favouring_model(
        &['何', '咯', '和'],
        &['和'],
    )));
    let texts: Vec<String> = ["へっぉ", "何咯", "和"].map(str::to_owned).to_vec();
    let answers = vec![true; 3];
    let corrected = vec![false; 3];
    for (leader, expected) in [(LATTICE_SOURCE, Some(2)), (13, None)] {
        let sources = vec![leader, LATTICE_SOURCE, 0];
        let rows = ParallelOrderRows::new(&texts, &sources, &answers, &corrected);
        assert_eq!(
            rerank_pick(&mut reranker, "", 0, true, &rows),
            expected,
            "leader source {leader}"
        );
    }
    let texts: Vec<String> = ["何咯", "和"].map(str::to_owned).to_vec();
    for (second, expected) in [(0, Some(1)), (13, None)] {
        let sources = vec![LATTICE_SOURCE, second];
        let rows = ParallelOrderRows::new(&texts, &sources, &answers[..2], &corrected[..2]);
        assert_eq!(
            rerank_pick(&mut reranker, "", 0, true, &rows),
            expected,
            "second source {second}"
        );
    }
}

mod caret_edit;
mod facts;
mod super_jianpin_slash;

/// View 报告宿主设下的标点样式，缺省是弯引号、实心括号；换样式不动组字和候选。
#[test]
fn view_reports_the_applied_punctuation_marks() {
    let mut runtime = runtime();
    let json = serde_json::to_value(runtime.view()).unwrap();
    assert_eq!(
        json["punctuation_marks"],
        serde_json::json!({
            "quotes": "curly",
            "brackets": "solid",
            "enumeration_comma_backslash": true,
            "enumeration_comma_slash": false,
            "preserve_english_punctuation": [],
        })
    );
    let before = runtime.view().generation;
    runtime.set_punctuation_marks(PunctuationMarks {
        quotes: QuoteMarks::Corner,
        brackets: msime_client_core::preferences::BracketStyle::Hollow,
        ..PunctuationMarks::default()
    });
    let view = runtime.view();
    assert_eq!(view.generation, before);
    assert_eq!(
        serde_json::to_value(&view).unwrap()["punctuation_marks"],
        serde_json::json!({
            "quotes": "corner",
            "brackets": "hollow",
            "enumeration_comma_backslash": true,
            "enumeration_comma_slash": false,
            "preserve_english_punctuation": [],
        })
    );
}

#[allow(unsafe_code)]
pub(crate) mod allocations;
mod online_gloss_retention;

mod online_slot_allocations;

mod parallel_order_allocations;

mod static_evidence;

mod rerank_declined;

mod model_contests;

mod candidate_scorer;

mod prediction_rerank;

mod date_time_menu_order;
mod deferred_scorer;
mod grid_helpcode;
mod sentence_pool;
mod sentence_readings;
mod sentence_start;

mod settled_async;

mod online_slot_order_equivalence;

mod translation_reply_allocations;

#[test]
fn cloud_switch_invalidates_candidate_ids_in_both_directions() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = ai_answer_runtime(directory.path(), 5);
    type_characters(&mut runtime, "ni");
    for enabled in [true, false] {
        let before = runtime.view();
        let old = before.candidates[2].id;
        runtime.set_cloud_candidates_enabled(enabled).unwrap();
        let after = runtime.view();
        assert_eq!(after.candidates.iter().any(|row| row.text == "☁"), enabled);
        assert!(after.generation > before.generation);
        assert!(matches!(
            runtime.dispatch(Action::Select(old)),
            Err(RuntimeError::StaleCandidate)
        ));
        assert_eq!(runtime.view().editing_text, "ni");
    }
    let after = runtime.view();
    let selected = runtime
        .dispatch(Action::Select(after.candidates[0].id))
        .unwrap();
    assert_eq!(
        selected.commit.as_deref(),
        Some(after.candidates[0].text.as_str())
    );
}

#[test]
fn cloud_switch_repeated_value_preserves_candidate_ids() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = ai_answer_runtime(directory.path(), 5);
    type_characters(&mut runtime, "ni");
    for enabled in [true, false] {
        runtime.set_cloud_candidates_enabled(enabled).unwrap();
        let before = runtime.view();
        runtime.set_cloud_candidates_enabled(enabled).unwrap();
        assert_eq!(
            serde_json::to_value(runtime.view()).unwrap(),
            serde_json::to_value(before).unwrap()
        );
    }
}

#[test]
fn cloud_switch_does_not_change_engine_after_generation_exhaustion() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = ai_answer_runtime(directory.path(), 5);
    type_characters(&mut runtime, "ni");
    runtime.generation = u64::MAX;
    let before = runtime.engine.snapshot().unwrap();
    assert!(matches!(
        runtime.set_cloud_candidates_enabled(true),
        Err(RuntimeError::IdentityExhausted)
    ));
    assert_eq!(runtime.engine.snapshot().unwrap(), before);
    runtime.set_cloud_candidates_enabled(false).unwrap();
    assert_eq!(runtime.engine.snapshot().unwrap(), before);
}

#[test]
fn contacts_stay_first_and_adjacent_with_online_rows() {
    for page_size in [1, 2, 9] {
        let mut runtime = runtime();
        runtime.engine.words = vec![
            "合成甲".into(),
            "合成甲 202-555-0101".into(),
            "字典词".into(),
            "云词".into(),
            "智能词".into(),
            "synthetic".into(),
        ];
        runtime.engine.sources = vec![16, 16, 0, 2, 3, 4];
        runtime.engine.codes = vec!["a".into(); 6];
        runtime.engine.positions = vec![0, 0, 0, 0, 0, 1];
        runtime.set_page_size(page_size).unwrap();
        runtime.focus(true).unwrap();
        type_key(&mut runtime);
        let rows = runtime.all_candidates().candidates;
        assert_eq!(rows[0].text, "合成甲");
        assert_eq!(rows[1].text, "合成甲 202-555-0101", "page size {page_size}");
        let selected = runtime
            .dispatch(Action::SelectAnyCandidate(rows[1].id))
            .unwrap();
        assert_eq!(selected.commit.as_deref(), Some("合成甲 202-555-0101"));
    }
}

#[test]
fn english_online_runtime_keeps_local_order_places_ai_and_commits_the_answer() {
    for dedicated in [true, false] {
        let directory = tempfile::tempdir().unwrap();
        let options = real_engine_options(directory.path());
        let english = std::path::Path::new(&options.dictionaries).join("msime-english.db");
        msime_engine::ensure_english_schema(&english).unwrap();
        let connection = rusqlite::Connection::open(english).unwrap();
        for (index, word) in ["Hello", "Help", "Helmet", "Hero", "Heron", "Hedge", "Herd"]
            .iter()
            .enumerate()
        {
            connection
                .execute(
                    "INSERT INTO english_words VALUES(?1,?2,?3)",
                    rusqlite::params![word.to_lowercase(), word, 100 - index as i64],
                )
                .unwrap();
        }
        drop(connection);
        let session = msime_engine::host::Session::new(&options).unwrap();
        let mut runtime = Runtime::new(session, 5).unwrap();
        runtime.focus(true).unwrap();
        if dedicated {
            runtime.set_dedicated_english(true).unwrap();
        } else {
            runtime
                .dispatch(Action::Character {
                    value: b'Y',
                    shift: true,
                })
                .unwrap();
        }
        type_characters(&mut runtime, "he");
        assert!(runtime.online_query().unwrap().is_none());
        let local = texts(&runtime.view());
        assert!(local.len() >= 5, "dedicated={dedicated}: {local:?}");
        runtime.seed_context("Synthetic preceding sentence.");
        runtime.set_english_online_candidates_enabled(true).unwrap();
        let mut query = runtime.online_query().unwrap().unwrap();
        assert_eq!(query.mode, msime_engine::OnlineInputMode::English);
        assert_eq!(query.ai_context, "Synthetic preceding sentence.");
        query.ai_assistant =
            Some(serde_json::from_value(json!({"enabled": true, "candidate_limit": 2})).unwrap());
        assert!(runtime
            .apply_online_candidates(&query, &["Helpful".into(), "Health".into()], 1)
            .unwrap());
        let page = texts(&runtime.view());
        assert_eq!(&page[..4], &local[..4]);
        assert_eq!(page[4], "Helpful");
        let chosen = runtime.view().candidates[4].id;
        let transition = runtime.dispatch(Action::Select(chosen)).unwrap();
        assert_eq!(transition.commit.as_deref(), Some("Helpful"));
        assert!(!runtime.apply_online_candidate(&query, "Health", 1).unwrap());
    }
}

#[test]
fn english_online_runtime_revocation_and_blur_reject_pending_answers() {
    let directory = tempfile::tempdir().unwrap();
    let session = msime_engine::host::Session::new(&real_engine_options(directory.path())).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime.set_dedicated_english(true).unwrap();
    runtime.set_english_online_candidates_enabled(true).unwrap();
    type_characters(&mut runtime, "accessability");
    let query = runtime.online_query().unwrap().unwrap();
    assert!(runtime
        .apply_online_candidate(&query, "accessibility", 1)
        .unwrap());
    runtime
        .set_english_online_candidates_enabled(false)
        .unwrap();
    assert!(runtime.online_query().unwrap().is_none());
    assert!(!texts(&runtime.view()).contains(&"accessibility".into()));
    runtime.set_english_online_candidates_enabled(true).unwrap();
    assert!(!runtime
        .apply_online_candidate(&query, "accessibility", 1)
        .unwrap());
    let query = runtime.online_query().unwrap().unwrap();
    runtime.focus(false).unwrap();
    assert!(!runtime
        .apply_online_candidate(&query, "accessibility", 1)
        .unwrap());
}

#[test]
fn literal_symbol_survives_runtime_punctuation_without_early_commit() {
    for scheme in [0, 1] {
        for symbol in *b"#$%&" {
            for action in [
                Action::Character {
                    value: symbol,
                    shift: false,
                },
                Action::Punctuation(symbol),
                Action::PunctuationAscii(symbol),
            ] {
                let directory = tempfile::tempdir().unwrap();
                let mut options = real_engine_options(directory.path());
                options.scheme = scheme;
                let session = msime_engine::host::Session::new(&options).unwrap();
                let mut runtime = Runtime::new(session, 5).unwrap();
                runtime.focus(true).unwrap();
                character(&mut runtime, b'C');
                let added = runtime.dispatch(action).unwrap();
                assert!(added.handled && added.commit.is_none(), "{added:?}");
                let expected = format!("C{}", char::from(symbol));
                assert_eq!(added.view.editing_text, expected);
                assert_eq!(added.view.candidates.len(), 1);
                assert_eq!(added.view.candidates[0].text, expected);
                let selected = runtime.dispatch(Action::SelectHighlighted).unwrap();
                assert_eq!(selected.commit.as_deref(), Some(expected.as_str()));
                assert!(selected.view.editing_text.is_empty());
            }
        }
    }
}

mod multilingual;
mod quick_phrase_cursor;

/// 五笔 14 键的真实引擎：拼音主词库给词频，码表在同一个工作副本里。
fn wubi_grid_runtime(root: &std::path::Path) -> Runtime {
    let dictionaries = root.join("dictionaries");
    std::fs::create_dir_all(&dictionaries).unwrap();
    rusqlite::Connection::open(dictionaries.join(msime_engine::assets::MAIN_DICTIONARY))
        .unwrap()
        .execute_batch(
            "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_n VALUES('ni','n','你',3000000);\
             CREATE TABLE tbl_1_d(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_d VALUES('duo','d','多',1500000);\
             CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
             INSERT INTO tbl_1_h VALUES('hao','h','好',2000000);\
             CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);\
             INSERT INTO wubi86 VALUES('qq','多',20),('wq','你',10),('wqiy','你',20),('qqiy','铄',20),\
             ('vb','好',10),('xxxx','纟',10);",
        )
        .unwrap();
    let mut options = real_engine_options(root);
    options.scheme = 2;
    let session = msime_engine::host::Session::new(&options).unwrap();
    let mut runtime = Runtime::new(session, 5).unwrap();
    runtime.focus(true).unwrap();
    runtime.set_key_grid(Some(KeyGrid::FourteenKey)).unwrap();
    runtime
}

fn grid_keys(runtime: &mut Runtime, letters: &[u8]) -> Transition {
    let mut last = None;
    for &letter in letters {
        last = Some(runtime.dispatch(Action::GridKey(letter)).unwrap());
    }
    last.expect("至少一个键")
}

#[test]
fn wubi_fourteen_key_reports_the_grid_and_the_top_code() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = wubi_grid_runtime(directory.path());
    let view = grid_keys(&mut runtime, b"wq").view;
    assert_eq!(view.key_grid, "fourteen_key");
    assert_eq!(view.candidates[0].text, "你");
    assert_eq!(view.nine_key_reading, "wq");
    assert!(view.nine_key_spellings.is_empty());
    assert_eq!(view.editing_text, "qq");
}

/// 四码之后的一键先顶首选，再开始下一组编码；「第五码顶字」关着也一样，因为 14 键没有混输拼音可以容纳这一键。
#[test]
fn wubi_fourteen_key_tops_the_first_candidate_on_a_fifth_key() {
    for top_commit in [true, false] {
        let directory = tempfile::tempdir().unwrap();
        let mut runtime = wubi_grid_runtime(directory.path());
        runtime.set_wubi_fifth_code_top_commit(top_commit);
        grid_keys(&mut runtime, b"wqiy");
        let topped = runtime.dispatch(Action::GridKey(b'v')).unwrap();
        assert_eq!(topped.commit.as_deref(), Some("你"), "{top_commit}");
        assert_eq!(topped.view.editing_text, "c");
        let next = runtime.dispatch(Action::GridKey(b'b')).unwrap();
        assert_eq!(next.view.candidates[0].text, "好");
    }
}

#[test]
fn wubi_fourteen_key_auto_commits_a_unique_fourth_code() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = wubi_grid_runtime(directory.path());
    let committed = grid_keys(&mut runtime, b"zxzx");
    assert_eq!(committed.commit.as_deref(), Some("纟"));
    assert!(committed.view.editing_text.is_empty());

    runtime.set_wubi_auto_commit_unique(false);
    let kept = grid_keys(&mut runtime, b"zxzx");
    assert!(kept.commit.is_none());
    assert_eq!(kept.view.editing_text, "xxxx");
}

/// 14 键的组码不是可上屏的字母：原样上屏从高亮行结束组字，与全拼 14 键相同。
#[test]
fn wubi_fourteen_key_commit_raw_finishes_from_the_highlighted_row() {
    for command in [Command::CommitRaw, Command::CommitRawWithoutLearning] {
        let directory = tempfile::tempdir().unwrap();
        let mut runtime = wubi_grid_runtime(directory.path());
        grid_keys(&mut runtime, b"wq");
        let highlighted = runtime.dispatch(Action::NextCandidate).unwrap().view;
        let expected = highlighted.candidates[1].text.clone();
        assert_eq!(expected, "多");
        let committed = runtime.dispatch(Action::Command(command)).unwrap();
        assert_eq!(committed.commit.as_deref(), Some("多"), "{command:?}");
        assert!(committed.view.editing_text.is_empty());
    }
}

#[test]
fn the_fourteen_key_grid_is_offered_to_quanpin_and_wubi_only() {
    let directory = tempfile::tempdir().unwrap();
    let mut runtime = wubi_grid_runtime(directory.path());
    runtime.set_key_grid(None).unwrap();
    assert!(runtime.set_key_grid(Some(KeyGrid::FourteenKey)).is_ok());
    assert!(matches!(
        runtime.set_key_grid(Some(KeyGrid::EighteenKey)),
        Err(RuntimeError::InvalidNineKeyScheme)
    ));
}

mod corrected_completion;

#[path = "tests/traditional_spellings.rs"]
mod traditional_spellings;
