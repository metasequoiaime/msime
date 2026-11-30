//! Contracts for the account-backed cloud services.
//!
//! Every module here defines data and validation only; the network call and the
//! credentials that authorise it are injected by the platform host, so nothing
//! in this crate ever opens a socket.

pub use msime_engine_runtime::codec::clipboard_e2e;
/// 云候选编解码器在 `msime_engine_runtime::codec::cloud_candidates`，这里原样接回，`msime_client_core::cloud::candidates::X` 的路径不变，进程内的云候选缓存只有那一份。
pub use msime_engine_runtime::codec::cloud_candidates as candidates;
pub mod clipboard_log;
pub mod dictionary;
pub mod dictionary_sync;
pub use msime_engine_runtime::codec::learning_e2e;
pub use msime_engine_runtime::codec::sse;
pub mod snapshot_queue;
pub mod snapshot_validation;
pub mod transport;

/// 两种 E2E 驱动在运行时共享同一个 JSON 入口，旧宿主路径保持可用。
pub use msime_engine_runtime::codec::e2e_drive_json;

/// 这条测试用到 `Preferences` 和设置文档导出，二者留在本 crate，所以它随 re-export 留在这里，只走公开路径。
#[cfg(test)]
mod candidates_tests {
    use super::candidates::*;

    fn custom(name: &str) -> CloudCandidatePreferences {
        CloudCandidatePreferences {
            source: CloudCandidateSource::Custom,
            endpoint: format!("https://{name}.example.invalid/candidates?q={{query}}"),
            cache_enabled: false,
            ..Default::default()
        }
    }

    #[test]
    fn cache_is_scoped_to_provider_credentials_language_and_query_and_can_be_disabled() {
        let mut config = custom("cache-scoping");
        config.cache_enabled = true;
        let request = build_request(&config, "nihao", false).unwrap();
        assert!(request.cached_response.is_none());
        assert_eq!(
            parse_response(&request, r#"{"candidates":[{"text":"你好"}]}"#.as_bytes()),
            Some("你好".into())
        );
        let cached = build_request(&config, "nihao", false).unwrap();
        assert_eq!(
            parse_response(&cached, cached.cached_response.as_ref().unwrap().as_bytes()),
            Some("你好".into())
        );
        assert!(build_request(&config, "nihao", true)
            .unwrap()
            .cached_response
            .is_none());
        assert!(build_request(&config, "ni", false)
            .unwrap()
            .cached_response
            .is_none());
        config.headers_json = r#"{"Authorization":"Bearer another-synthetic-token"}"#.into();
        assert!(build_request(&config, "nihao", false)
            .unwrap()
            .cached_response
            .is_none());
        let empty = build_request(&config, "empty", false).unwrap();
        assert!(parse_response(&empty, b"{\"candidates\":[]}").is_none());
        assert!(build_request(&config, "empty", false)
            .unwrap()
            .cached_response
            .is_some());
        config.cache_enabled = false;
        assert!(build_request(&config, "empty", false)
            .unwrap()
            .cached_response
            .is_none());
        let preferences = crate::preferences::Preferences {
            cloud_candidate_provider: config,
            ..Default::default()
        };
        assert!(!preferences
            .redacted_for_diagnostics()
            .to_string()
            .contains("another-synthetic-token"));
        let exported = crate::settings_document::export_document(&preferences);
        assert!(!format!("{exported:?}").contains("another-synthetic-token"));
    }
}
