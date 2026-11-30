//! Extension methods for AI, voice and translation providers: the credential checks of the settings pages, as jobs the page can cancel.
//!
//! - `providers.test_api_credential {service, config, options?}` → `{ok, message}`: one 「测试配置」 check.
//! - `providers.ai_models {provider, endpoint, token?, options?}` → the model ids the AI service offers.
//! - `providers.ai_test {provider, endpoint, model, prompt, text, token?, options?}` → the reply to one polish request.
//!
//! Everywhere but Linux they call the functions the `test_api_credential`, `ai_models` and `ai_test` exports call (`credential::test_service`, `ai::settings::fetch_models` and `test_polish`), with the token the page holds. On Linux the credentials live in the user's provider services' owner-only files (`msime_client_providers::credentials_file`), so the settings process has nothing to authenticate with: the checks go to the provider socket instead, as the Tauri shell's same-named commands do, and a token in the request is refused. `options` is the runtime options document the sockets are configured in (the HostOptions the launcher passed); `MSIME_IBUS_OPTIONS` takes precedence, as it does for the Tauri shell.
//!
//! A check can take up to about 45 seconds. Started as a job, the call runs on a thread of its own while the job watches its cancel flag: `job.cancel` ends the job at once with `cancelled`, and the abandoned request finishes in the background without anyone reading its answer. A direct call simply blocks.

#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
use crate::dispatch::envelope_ok;
use crate::dispatch::{
    envelope_err, invalid_params, register, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
use serde_json::json;
use serde_json::Value;
use std::sync::mpsc::{self, RecvTimeoutError};
use std::time::Duration;

/// How often a job waiting on a check looks at its cancel flag.
const CANCEL_POLL: Duration = Duration::from_millis(50);

/// The checks a job can run, keyed by the service name the page sends (`ApiCredentialTestService`).
const SERVICES: [&str; 7] = [
    "translation.tencent",
    "translation.niutrans",
    "translation.custom",
    "translation.ai",
    "voice.asr",
    "voice.polish",
    "ai.assistant",
];

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct CredentialParams {
    service: String,
    config: Value,
    #[serde(default)]
    options: Option<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ModelsParams {
    provider: String,
    endpoint: String,
    #[serde(default)]
    token: Option<String>,
    #[serde(default)]
    options: Option<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct PolishParams {
    provider: String,
    endpoint: String,
    model: String,
    prompt: String,
    text: String,
    #[serde(default)]
    token: Option<String>,
    #[serde(default)]
    options: Option<String>,
}

/// What a check answered, or why it has no answer.
enum Outcome<T> {
    Done(T),
    /// The job was cancelled before the check answered.
    Cancelled,
    /// The check could not run (no thread, or it panicked).
    Failed,
}

/// Run `work`: inline for a direct call; for a job, on a thread of its own while the job watches its cancel flag.
fn cooperative<T: Send + 'static>(
    request: &Request<'_>,
    work: impl FnOnce() -> T + Send + 'static,
) -> Outcome<T> {
    let Some(job) = request.job else {
        return Outcome::Done(work());
    };
    let (sender, receiver) = mpsc::channel();
    let spawned = std::thread::Builder::new()
        .name("msime-provider-check".into())
        .spawn(move || {
            let _ = sender.send(work());
        });
    if spawned.is_err() {
        return Outcome::Failed;
    }
    loop {
        match receiver.recv_timeout(CANCEL_POLL) {
            Ok(value) => return Outcome::Done(value),
            Err(RecvTimeoutError::Timeout) if job.is_cancelled() => return Outcome::Cancelled,
            Err(RecvTimeoutError::Timeout) => {}
            Err(RecvTimeoutError::Disconnected) => return Outcome::Failed,
        }
    }
}

/// The envelope of an outcome whose value is already an envelope.
fn finish(outcome: Outcome<String>) -> String {
    match outcome {
        Outcome::Done(envelope) => envelope,
        Outcome::Cancelled => envelope_err("cancelled", Value::Null),
        Outcome::Failed => envelope_err("internal runtime failure", Value::Null),
    }
}

/// An absolute `options` path, or the reason it is refused.
fn options_path(method: &str, options: Option<String>) -> Result<Option<String>, String> {
    match options {
        Some(path) if !std::path::Path::new(&path).is_absolute() || path.len() > 4096 => {
            Err(invalid_params(method, "options must be an absolute path"))
        }
        options => Ok(options),
    }
}

/// `providers.test_api_credential`.
fn test_api_credential(request: &Request<'_>) -> String {
    let params: CredentialParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    if !SERVICES.contains(&params.service.as_str()) || !params.config.is_object() {
        return invalid_params(request.method, "unknown service or config is not an object");
    }
    let options = match options_path(request.method, params.options) {
        Ok(options) => options,
        Err(envelope) => return envelope,
    };
    let service = params.service;
    let config = params.config;
    finish(cooperative(request, move || {
        credential_check(&service, &config, options.as_deref())
    }))
}

/// `providers.ai_models`.
fn ai_models(request: &Request<'_>) -> String {
    let params: ModelsParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let options = match options_path(request.method, params.options) {
        Ok(options) => options,
        Err(envelope) => return envelope,
    };
    if socket::ROUTED && params.token.is_some() {
        return invalid_params(
            request.method,
            "the token stays with the provider service here",
        );
    }
    finish(cooperative(request, move || {
        models(
            &params.provider,
            &params.endpoint,
            params.token.as_deref().unwrap_or_default(),
            options.as_deref(),
        )
    }))
}

/// `providers.ai_test`.
fn ai_test(request: &Request<'_>) -> String {
    let mut params: PolishParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let options = match options_path(request.method, params.options.take()) {
        Ok(options) => options,
        Err(envelope) => return envelope,
    };
    if socket::ROUTED && params.token.is_some() {
        return invalid_params(
            request.method,
            "the token stays with the provider service here",
        );
    }
    finish(cooperative(request, move || {
        polish(&params, options.as_deref())
    }))
}

/// The token a request carries: none for a service that does not authenticate (Ollama, `ai::provider_uses_token`), whatever the page sent.
#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
fn request_token<'a>(provider: &str, token: &'a str) -> &'a str {
    if msime_client_providers::ai::provider_uses_token(provider) {
        token
    } else {
        ""
    }
}

#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
fn credential_check(service: &str, config: &Value, _options: Option<&str>) -> String {
    let result = msime_client_providers::credential::test_service(service, config);
    envelope_ok(json!({"ok": result.ok, "message": result.message}))
}

#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn credential_check(service: &str, config: &Value, options: Option<&str>) -> String {
    socket::test_credential(&socket::runtime_document(options), service, config)
}

#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
fn models(provider: &str, endpoint: &str, token: &str, _options: Option<&str>) -> String {
    match msime_client_providers::ai::settings::fetch_models(
        endpoint,
        request_token(provider, token),
    ) {
        Ok(models) => envelope_ok(json!(models)),
        Err(error) => envelope_err(error.code(), Value::Null),
    }
}

#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn models(provider: &str, endpoint: &str, _token: &str, options: Option<&str>) -> String {
    socket::ai_models(&socket::runtime_document(options), provider, endpoint)
}

#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
fn polish(params: &PolishParams, _options: Option<&str>) -> String {
    match msime_client_providers::ai::settings::test_polish(
        &params.endpoint,
        &params.model,
        &params.prompt,
        request_token(
            &params.provider,
            params.token.as_deref().unwrap_or_default(),
        ),
        &params.text,
    ) {
        Ok(reply) => envelope_ok(json!(reply)),
        Err(error) => envelope_err(error.code(), Value::Null),
    }
}

#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn polish(params: &PolishParams, options: Option<&str>) -> String {
    socket::ai_test(
        &socket::runtime_document(options),
        &params.provider,
        &params.endpoint,
        &params.model,
        &params.prompt,
        &params.text,
    )
}

/// The provider sockets: where the Linux checks go (`credential_provider_socket` of the Tauri shell). Built on Linux, and by the tests on every Unix host so they run on any development machine.
#[cfg(any(all(target_os = "linux", not(target_env = "ohos")), all(test, unix)))]
mod socket {
    use crate::dispatch::{envelope_err, envelope_ok};
    use msime_input_runtime::UnixSocketProvider;
    use serde_json::{json, Value};
    use std::io::Read;
    use std::path::{Path, PathBuf};

    /// Whether the checks of this build go through the provider sockets.
    pub(super) const ROUTED: bool = cfg!(all(target_os = "linux", not(target_env = "ohos")));

    /// The largest runtime options document read, as the Tauri shell reads it.
    const MAX_RUNTIME_OPTIONS_BYTES: u64 = 2 << 20;

    /// The runtime options document the sockets are configured in: `MSIME_IBUS_OPTIONS` when it is absolute, else `options`. A missing or unreadable document is empty, which leaves the environment and the session directory to name the sockets.
    pub(super) fn runtime_document(options: Option<&str>) -> Value {
        let path = std::env::var_os("MSIME_IBUS_OPTIONS")
            .map(PathBuf::from)
            .filter(|path| path.is_absolute())
            .or_else(|| options.map(PathBuf::from));
        path.and_then(|path| read_document(&path))
            .unwrap_or_else(|| Value::Object(Default::default()))
    }

    /// The JSON object at `path`, when it is a regular file (not a symlink) within the size limit.
    pub(super) fn read_document(path: &Path) -> Option<Value> {
        let metadata = std::fs::symlink_metadata(path).ok()?;
        if !metadata.is_file() {
            return None;
        }
        let mut bytes = Vec::new();
        std::fs::File::open(path)
            .ok()?
            .take(MAX_RUNTIME_OPTIONS_BYTES + 1)
            .read_to_end(&mut bytes)
            .ok()?;
        if bytes.len() as u64 > MAX_RUNTIME_OPTIONS_BYTES {
            return None;
        }
        serde_json::from_slice::<Value>(&bytes)
            .ok()
            .filter(Value::is_object)
    }

    /// A socket the document names under `key`, else the absolute path in the environment variable, else the one the session directory holds.
    fn configured(
        document: &Value,
        key: &str,
        environment: &str,
        discovered: &str,
    ) -> Option<PathBuf> {
        document
            .get(key)
            .and_then(Value::as_str)
            .map(PathBuf::from)
            .filter(|path| path.is_absolute())
            .or_else(|| {
                std::env::var_os(environment)
                    .map(PathBuf::from)
                    .filter(|path| path.is_absolute())
            })
            .or_else(|| {
                std::env::var_os("XDG_RUNTIME_DIR")
                    .map(PathBuf::from)
                    .filter(|directory| directory.is_absolute())
                    .and_then(|directory| discover_in(&directory, discovered))
            })
    }

    /// `<runtime directory>/<this edition's client directory>/<filename>` when the directory is this user's alone and the entry is this user's socket.
    pub(super) fn discover_in(runtime_directory: &Path, filename: &str) -> Option<PathBuf> {
        use std::os::unix::fs::{FileTypeExt, MetadataExt};
        let directory = runtime_directory.join(
            &msime_client_core::edition::Edition::linux_package_identity_or_full().client_directory,
        );
        let path = directory.join(filename);
        let directory_metadata = std::fs::symlink_metadata(&directory).ok()?;
        let socket_metadata = std::fs::symlink_metadata(&path).ok()?;
        // SAFETY: geteuid takes no arguments, cannot fail and touches no memory of ours.
        let uid = unsafe { libc::geteuid() };
        if !directory_metadata.file_type().is_dir()
            || directory_metadata.uid() != uid
            || directory_metadata.mode() & 0o077 != 0
            || !socket_metadata.file_type().is_socket()
            || socket_metadata.uid() != uid
        {
            return None;
        }
        Some(path)
    }

    /// The socket of the provider that answers checks of `service`.
    pub(super) fn for_service(document: &Value, service: &str) -> Option<PathBuf> {
        if service.starts_with("voice.") {
            return configured(
                document,
                "voice_provider_socket",
                "MSIME_VOICE_PROVIDER_SOCKET",
                "voice.sock",
            );
        }
        if service.starts_with("translation.") {
            return configured(
                document,
                "translation_provider_socket",
                "MSIME_TRANSLATION_PROVIDER_SOCKET",
                "translation.sock",
            )
            .or_else(|| online(document));
        }
        (service == "ai.assistant").then(|| online(document))?
    }

    fn online(document: &Value) -> Option<PathBuf> {
        configured(
            document,
            "online_provider_socket",
            "MSIME_ONLINE_PROVIDER_SOCKET",
            "online.sock",
        )
    }

    pub(super) fn test_credential(document: &Value, service: &str, config: &Value) -> String {
        match for_service(document, service)
            .and_then(|path| UnixSocketProvider::new(path).test_credential(service, config))
        {
            Some(result) => envelope_ok(json!({"ok": result.ok, "message": result.message})),
            None => envelope_err("unavailable", Value::Null),
        }
    }

    pub(super) fn ai_models(document: &Value, provider: &str, endpoint: &str) -> String {
        match for_service(document, "ai.assistant")
            .and_then(|path| UnixSocketProvider::new(path).ai_models(provider, endpoint))
        {
            Some(models) => envelope_ok(json!(models)),
            None => envelope_err("ai_models_unavailable", Value::Null),
        }
    }

    pub(super) fn ai_test(
        document: &Value,
        provider: &str,
        endpoint: &str,
        model: &str,
        prompt: &str,
        text: &str,
    ) -> String {
        match for_service(document, "ai.assistant").and_then(|path| {
            UnixSocketProvider::new(path).ai_test(provider, endpoint, model, prompt, text)
        }) {
            Some(reply) => envelope_ok(json!(reply)),
            None => envelope_err("ai_test_unavailable", Value::Null),
        }
    }
}

/// Without the sockets (every target but Linux, outside the tests) nothing is routed.
#[cfg(not(any(all(target_os = "linux", not(target_env = "ohos")), all(test, unix))))]
mod socket {
    pub(super) const ROUTED: bool = false;
}

/// Register this domain's extension methods.
pub(crate) fn register_all() {
    let flags = Flags::JOB_ALLOWED.union(Flags::CANCELLABLE);
    register(
        Method::new(
            "providers.test_api_credential",
            Origin::HostApiExt,
            flags,
            test_api_credential,
        )
        .with_args(&[
            Arg::new("service", Enc::Text),
            Arg::new("config", Enc::Json),
            Arg::new("options", Enc::OptText),
        ]),
    );
    register(
        Method::new("providers.ai_models", Origin::HostApiExt, flags, ai_models).with_args(&[
            Arg::new("provider", Enc::Text),
            Arg::new("endpoint", Enc::Text),
            Arg::new("token", Enc::OptText),
            Arg::new("options", Enc::OptText),
        ]),
    );
    register(
        Method::new("providers.ai_test", Origin::HostApiExt, flags, ai_test).with_args(&[
            Arg::new("provider", Enc::Text),
            Arg::new("endpoint", Enc::Text),
            Arg::new("model", Enc::Text),
            Arg::new("prompt", Enc::Text),
            Arg::new("text", Enc::Text),
            Arg::new("token", Enc::OptText),
            Arg::new("options", Enc::OptText),
        ]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dispatch::call;

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).expect("envelope is JSON")
    }

    #[test]
    fn refuses_what_no_check_can_answer() {
        crate::dispatch::ensure_initialized();
        let unknown = envelope(&call(
            "providers.test_api_credential",
            br#"{"service":"translation.unknown","config":{}}"#,
        ));
        assert_eq!(unknown["error"], "dispatch_invalid_params");
        let relative = envelope(&call(
            "providers.ai_models",
            br#"{"provider":"openai","endpoint":"https://a.example/v1","options":"relative.json"}"#,
        ));
        assert_eq!(relative["error"], "dispatch_invalid_params");
        let extra = envelope(&call(
            "providers.ai_test",
            br#"{"provider":"openai","endpoint":"e","model":"m","prompt":"p","text":"t","secret":"s"}"#,
        ));
        assert_eq!(extra["error"], "dispatch_invalid_params");
    }

    #[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
    #[test]
    fn answers_a_direct_check_from_the_page_config() {
        crate::dispatch::ensure_initialized();
        // A custom endpoint that fails validation is answered without the network, with the message the page shows.
        let reply = envelope(&call(
            "providers.test_api_credential",
            br#"{"service":"translation.custom","config":{"endpoint":"http://example.com/translate","api_key":""}}"#,
        ));
        assert_eq!(reply["ok"], true, "{reply}");
        assert_eq!(reply["value"]["ok"], false, "{reply}");
        assert!(reply["value"]["message"]
            .as_str()
            .is_some_and(|m| !m.is_empty()));
        // An endpoint the AI settings refuse fails with the settings' own code.
        let models = envelope(&call(
            "providers.ai_models",
            br#"{"provider":"openai","endpoint":"http://example.com/v1","token":"t"}"#,
        ));
        assert_eq!(models["ok"], false, "{models}");
        assert!(models["error"]
            .as_str()
            .is_some_and(|code| code.starts_with("ai_")));
    }

    #[test]
    fn a_cancelled_job_ends_before_the_check_answers() {
        crate::dispatch::ensure_initialized();
        let (release, wait) = mpsc::channel::<()>();
        let ctx = crate::dispatch::JobCtx::new(1, None);
        let request = Request {
            method: "providers.test_api_credential",
            params: b"null",
            job: Some(&ctx),
        };
        let started = std::time::Instant::now();
        let outcome = std::thread::scope(|scope| {
            scope.spawn(|| {
                std::thread::sleep(Duration::from_millis(120));
                ctx.mark_cancelled();
            });
            cooperative(&request, move || {
                let _ = wait.recv_timeout(Duration::from_secs(10));
                "late"
            })
        });
        assert!(matches!(outcome, Outcome::Cancelled));
        assert!(started.elapsed() < Duration::from_secs(5));
        let _ = release.send(());
        let direct = Request {
            method: "providers.test_api_credential",
            params: b"null",
            job: None,
        };
        assert!(matches!(cooperative(&direct, || 7), Outcome::Done(7)));
    }

    mod sockets {
        use super::super::socket;
        use serde_json::{json, Value};
        use std::io::{BufRead, BufReader, Write};
        use std::os::unix::fs::PermissionsExt;
        use std::os::unix::net::UnixListener;

        /// A provider that answers one line with `reply` and hands back the request it read.
        fn provider(path: &std::path::Path, reply: Value) -> std::thread::JoinHandle<Value> {
            let listener = UnixListener::bind(path).unwrap();
            std::thread::spawn(move || {
                let (stream, _) = listener.accept().unwrap();
                let mut reader = BufReader::new(stream.try_clone().unwrap());
                let mut line = String::new();
                reader.read_line(&mut line).unwrap();
                let mut stream = stream;
                stream.write_all(format!("{reply}\n").as_bytes()).unwrap();
                serde_json::from_str(&line).unwrap()
            })
        }

        fn private_directory() -> tempfile::TempDir {
            let directory = tempfile::tempdir().unwrap();
            std::fs::set_permissions(directory.path(), std::fs::Permissions::from_mode(0o700))
                .unwrap();
            directory
        }

        #[test]
        fn routes_each_service_to_the_socket_the_options_name() {
            let directory = private_directory();
            let online = directory.path().join("online.sock");
            let translation = directory.path().join("translation.sock");
            let document = json!({
                "online_provider_socket": online,
                "translation_provider_socket": translation,
                "voice_provider_socket": "relative.sock",
            });
            assert_eq!(
                socket::for_service(&document, "ai.assistant"),
                Some(online.clone())
            );
            assert_eq!(
                socket::for_service(&document, "translation.tencent"),
                Some(translation)
            );
            let only_online = json!({"online_provider_socket": online});
            // A relative path is no configuration; without the environment or a session socket nothing answers voice checks.
            if std::env::var_os("MSIME_VOICE_PROVIDER_SOCKET").is_none()
                && std::env::var_os("XDG_RUNTIME_DIR").is_none()
            {
                assert_eq!(socket::for_service(&document, "voice.asr"), None);
                assert_eq!(
                    socket::for_service(&only_online, "translation.niutrans"),
                    Some(online)
                );
            }
            assert_eq!(socket::for_service(&only_online, "unknown"), None);
        }

        #[test]
        fn asks_the_provider_and_relays_its_answer() {
            let directory = private_directory();
            let path = directory.path().join("online.sock");
            let document = json!({"online_provider_socket": path});

            let served = provider(&path, json!({"ok": true, "message": "配置可用。"}));
            let answer: Value = serde_json::from_str(&socket::test_credential(
                &document,
                "ai.assistant",
                &json!({"provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "m"}),
            ))
            .unwrap();
            assert_eq!(
                answer,
                json!({"ok": true, "value": {"ok": true, "message": "配置可用。"}})
            );
            let request = served.join().unwrap();
            assert_eq!(request["kind"], "credential_test");
            assert_eq!(request["query"]["service"], "ai.assistant");
            assert!(request["query"]["config"].get("token").is_none());

            std::fs::remove_file(&path).unwrap();
            let served = provider(
                &path,
                json!({"models": ["deepseek-chat", "deepseek-reasoner"]}),
            );
            let answer: Value = serde_json::from_str(&socket::ai_models(
                &document,
                "deepseek",
                "https://api.deepseek.com/chat/completions",
            ))
            .unwrap();
            assert_eq!(
                answer["value"],
                json!(["deepseek-chat", "deepseek-reasoner"])
            );
            assert_eq!(served.join().unwrap()["kind"], "ai_models");

            std::fs::remove_file(&path).unwrap();
            let served = provider(&path, json!({"text": "润色后的文字"}));
            let answer: Value = serde_json::from_str(&socket::ai_test(
                &document,
                "deepseek",
                "https://api.deepseek.com/chat/completions",
                "deepseek-chat",
                "请润色",
                "原文",
            ))
            .unwrap();
            let request = served.join().unwrap();
            assert_eq!(request["kind"], "ai_test");
            assert_eq!(request["query"]["text"], "原文");
            assert_eq!(answer["ok"], answer["value"].is_string(), "{answer}");
        }

        #[test]
        fn without_a_provider_the_checks_are_unavailable() {
            let directory = private_directory();
            let document = json!({"online_provider_socket": directory.path().join("missing.sock")});
            let answer: Value = serde_json::from_str(&socket::test_credential(
                &document,
                "ai.assistant",
                &json!({}),
            ))
            .unwrap();
            assert_eq!(answer, json!({"ok": false, "error": "unavailable"}));
            let answer: Value = serde_json::from_str(&socket::ai_models(
                &document,
                "deepseek",
                "https://a.example/v1",
            ))
            .unwrap();
            assert_eq!(answer["error"], "ai_models_unavailable");
        }

        #[test]
        fn reads_only_a_regular_options_object() {
            let directory = private_directory();
            let file = directory.path().join("options.json");
            std::fs::write(&file, br#"{"online_provider_socket":"/run/x/online.sock"}"#).unwrap();
            assert_eq!(
                socket::read_document(&file).unwrap()["online_provider_socket"],
                "/run/x/online.sock"
            );
            if std::env::var_os("MSIME_IBUS_OPTIONS").is_none() {
                assert_eq!(
                    socket::runtime_document(file.to_str())["online_provider_socket"],
                    "/run/x/online.sock"
                );
                assert_eq!(socket::runtime_document(None), json!({}));
            }
            let link = directory.path().join("link.json");
            std::os::unix::fs::symlink(&file, &link).unwrap();
            assert_eq!(socket::read_document(&link), None);
            std::fs::write(&file, b"[1]").unwrap();
            assert_eq!(socket::read_document(&file), None);
        }

        #[test]
        fn discovers_only_this_users_private_session_socket() {
            let runtime = private_directory();
            let client = runtime.path().join(
                &msime_client_core::edition::Edition::linux_package_identity_or_full()
                    .client_directory,
            );
            std::fs::create_dir(&client).unwrap();
            std::fs::set_permissions(&client, std::fs::Permissions::from_mode(0o700)).unwrap();
            let _listener = UnixListener::bind(client.join("online.sock")).unwrap();
            assert_eq!(
                socket::discover_in(runtime.path(), "online.sock"),
                Some(client.join("online.sock"))
            );
            std::fs::set_permissions(&client, std::fs::Permissions::from_mode(0o755)).unwrap();
            assert_eq!(socket::discover_in(runtime.path(), "online.sock"), None);
            assert_eq!(socket::discover_in(runtime.path(), "voice.sock"), None);
        }
    }
}
