//! Extension methods for dictionaries and vocabulary.
//!
//! A settings app holds paths, not documents: the HostOptions file the launcher named, the preferences directory and the account directory. These methods take those paths and do what the Tauri settings commands of the same features did with their state (`dictionary_request`, `dictionary_sync`, the 背单词 commands), so the reading of the HostOptions document, the folder the dictionary sync keeps its state in and the error codes the pages act on live here once instead of in each settings app.
//!
//! - `dictionary.settings {host_options, action}`: one settings-page dictionary action (`list`, `browse`, `edit`, `import`, `export`, `count`, `retry`, `dismiss_failure`, `reset`, `updates`, `wubi_codes`, ...) through [`crate::settings_dictionary::request`], which releases the input hosts before a write, batches a large import and answers a refusal with the page's code.
//! - `dictionary.sync {host_options, account_directory, action}`: one action of the 「我的词条」 WebDAV sync (`msime_client_dictionary_sync`), its state in the `dictionary-sync` folder of the account directory, the folder the input method uses too.
//! - `vocabulary.review {host_options, directory, day, action}`: one 背单词 action (`msime_client_vocabulary_review`), with the bundled books read beside the HostOptions document's resources and, on desktops, the word book plugins of `<directory>/plugins`.
//!
//! The desktop settings host replaces the first two on macOS with versions that also wake the input method when the release goes up (`msime-settings-host` `macos_quiesce`); the rest of the behaviour is this file's.

use crate::dispatch::{
    envelope_err, envelope_ok, invalid_params, register, Arg, Enc, Flags, Method, Origin, Request,
};
use msime_client_services::vocabulary::library::WordbookLibraryError;
use msime_client_services::vocabulary::session::{self, ReviewAction, ReviewSessionError};
use serde::Deserialize;
use serde_json::Value;
use std::io::Read;
use std::path::{Path, PathBuf};

/// The longest path accepted in a request, as the exports accept.
const MAX_PATH_BYTES: usize = 16 * 1024;

/// The largest HostOptions document read, the bound the Tauri settings shell put on `runtime-options.json`.
const MAX_HOST_OPTIONS_BYTES: u64 = 2 << 20;

/// The folder of the account directory that holds the dictionary sync's state, its key ring and their locks (the Tauri `platform::dictionary_sync::DIRECTORY`). Not the account directory itself: the cloud clipboard relay keeps files of the same names there.
pub(crate) const DICTIONARY_SYNC_FOLDER: &str = "dictionary-sync";

/// The codes `msime_client_dictionary_sync` and its device key ring give that the settings pages word; any other failure is `dictionary_sync_unavailable`, as the Tauri command answered.
const DICTIONARY_SYNC_CODES: &[&str] = &[
    "invalid_dictionary_sync",
    "dictionary_sync_not_configured",
    "dictionary_sync_unauthorized",
    "dictionary_sync_unavailable",
    "dictionary_sync_rate_limited",
    "dictionary_sync_too_large",
    "dictionary_sync_rollback",
    "dictionary_sync_unsupported",
    "dictionary_sync_corrupt",
    "dictionary_sync_storage",
    "clipboard_device_pending",
    "clipboard_device_limit",
    "clipboard_key_conflict",
    "clipboard_keystore_conflict",
    "clipboard_identity_missing",
    "not_found",
];

/// A dictionary sync failure as the page's code.
pub(crate) fn dictionary_sync_code(code: &str) -> &'static str {
    DICTIONARY_SYNC_CODES
        .iter()
        .find(|known| **known == code)
        .copied()
        .unwrap_or("dictionary_sync_unavailable")
}

/// Why a HostOptions document could not be used.
#[derive(Debug, PartialEq, Eq)]
pub(crate) enum HostOptionsError {
    /// The path is relative or too long: the caller's mistake.
    Path,
    /// The file is missing, not a regular file, too large, or not a JSON object.
    Unreadable,
}

/// The HostOptions document at `path`, read the way the Tauri settings shell read `runtime-options.json`: an absolute path to a regular file (a symbolic link is refused), at most [`MAX_HOST_OPTIONS_BYTES`], holding a JSON object. The Linux desktop publishes the candidate skin catalog into the same file and the Host API refuses that field, so it is dropped here as the IBus and Fcitx5 hosts drop it.
pub(crate) fn read_host_options(path: &str) -> Result<Value, HostOptionsError> {
    if path.len() > MAX_PATH_BYTES || !Path::new(path).is_absolute() {
        return Err(HostOptionsError::Path);
    }
    let metadata = std::fs::symlink_metadata(path).map_err(|_| HostOptionsError::Unreadable)?;
    if !metadata.file_type().is_file() {
        return Err(HostOptionsError::Unreadable);
    }
    let mut bytes = Vec::new();
    std::fs::File::open(path)
        .and_then(|file| {
            file.take(MAX_HOST_OPTIONS_BYTES + 1)
                .read_to_end(&mut bytes)
        })
        .map_err(|_| HostOptionsError::Unreadable)?;
    if bytes.len() as u64 > MAX_HOST_OPTIONS_BYTES {
        return Err(HostOptionsError::Unreadable);
    }
    let mut document: Value =
        serde_json::from_slice(&bytes).map_err(|_| HostOptionsError::Unreadable)?;
    let Some(object) = document.as_object_mut() else {
        return Err(HostOptionsError::Unreadable);
    };
    object.remove("candidate_skin_catalog");
    Ok(document)
}

/// The document for `request`, or the envelope to answer with: invalid params for a bad path, `unreadable` for a file that cannot be used.
fn host_options(request: &Request<'_>, path: &str, unreadable: &str) -> Result<Value, String> {
    read_host_options(path).map_err(|error| match error {
        HostOptionsError::Path => invalid_params(request.method, "host_options must be absolute"),
        HostOptionsError::Unreadable => envelope_err(unreadable, Value::Null),
    })
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct SettingsParams {
    host_options: String,
    action: Value,
}

/// `dictionary.settings`: the action's value, or the page's code (`dictionary_busy`, `dictionary_too_large`, ..., `storage`). An unreadable HostOptions document is `storage`, as the Tauri command answered.
fn settings(request: &Request<'_>) -> String {
    dictionary_settings_announcing(request, || {})
}

/// [`settings`], running `announce` once when the release of the input hosts first goes up.
pub fn dictionary_settings_announcing(request: &Request<'_>, announce: impl FnMut()) -> String {
    let params: SettingsParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let options = match host_options(request, &params.host_options, "storage") {
        Ok(options) => options,
        Err(envelope) => return envelope,
    };
    match crate::settings_dictionary::request(&options, &params.action, announce) {
        Ok(value) => envelope_ok(value),
        Err(code) => envelope_err(code, Value::Null),
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct SyncParams {
    host_options: String,
    account_directory: String,
    action: Value,
}

/// `dictionary.sync`: the action's value, or one of [`DICTIONARY_SYNC_CODES`]. Every action but `status` reaches the network.
fn sync(request: &Request<'_>) -> String {
    dictionary_sync_announcing(request, || {})
}

/// [`sync`], with `announce` run when the sync first asks the input method to release a busy dictionary.
pub fn dictionary_sync_announcing(request: &Request<'_>, announce: fn()) -> String {
    let params: SyncParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let account = Path::new(&params.account_directory);
    if params.account_directory.len() > MAX_PATH_BYTES || !account.is_absolute() {
        return invalid_params(request.method, "account_directory must be absolute");
    }
    let Some(directory) = account
        .join(DICTIONARY_SYNC_FOLDER)
        .to_str()
        .map(str::to_owned)
    else {
        return invalid_params(request.method, "account_directory is not UTF-8");
    };
    let options = match host_options(request, &params.host_options, "storage") {
        Ok(options) => options,
        Err(envelope) => return envelope,
    };
    let body = serde_json::json!({
        "options": options,
        "directory": directory,
        "action": params.action,
    });
    let Ok(bytes) = serde_json::to_vec(&body) else {
        return envelope_err("invalid_dictionary_sync", Value::Null);
    };
    match crate::dictionary_webdav::request_json_announcing(&bytes, announce) {
        Ok(value) => envelope_ok(value),
        Err(code) => envelope_err(dictionary_sync_code(&code), Value::Null),
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct VocabularyParams {
    host_options: String,
    directory: String,
    day: String,
    action: ReviewAction,
}

/// The code the Tauri 背单词 commands answered for a failure; the page acts on these.
fn vocabulary_code(error: &ReviewSessionError) -> &'static str {
    match error {
        ReviewSessionError::InvalidDay => "invalid",
        ReviewSessionError::Import(_) => "wordbook_unreadable",
        ReviewSessionError::Library(WordbookLibraryError::LibraryFull) => "wordbook_full",
        ReviewSessionError::Library(WordbookLibraryError::InvalidWordbook) => "invalid",
        ReviewSessionError::Library(WordbookLibraryError::UnknownWordbook)
        | ReviewSessionError::UnknownWordbook => "wordbook_missing",
        ReviewSessionError::BuiltinNotRemovable => "wordbook_builtin",
        ReviewSessionError::PackNotRemovable => "wordbook_pack",
        _ => "storage",
    }
}

/// Where a host keeps the word book plugins it lists: the `plugins` folder of the preferences directory on the desktops, as their plugin pages install them; the phone hosts list none.
fn wordbook_plugins(directory: &Path) -> Option<PathBuf> {
    cfg!(any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    ))
    .then(|| directory.join("plugins"))
}

/// `vocabulary.review`: the whole review status after the action, or `invalid`, `wordbook_unreadable`, `wordbook_full`, `wordbook_missing`, `wordbook_builtin`, `wordbook_pack` or `storage`. The bundled books are the `wordbooks` folder beside the document's resources ([`crate::bundled_resource_root`]); a document without them leaves the imported books alone. `day` is the caller's local day: this process cannot tell the user's timezone any better than the caller.
fn vocabulary(request: &Request<'_>) -> String {
    let params: VocabularyParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let directory = Path::new(&params.directory);
    if params.directory.len() > MAX_PATH_BYTES || !directory.is_absolute() {
        return invalid_params(request.method, "directory must be absolute");
    }
    let options = match host_options(request, &params.host_options, "storage") {
        Ok(options) => options,
        Err(envelope) => return envelope,
    };
    let Some(resources) = crate::bundled_resource_root(&options) else {
        return envelope_err("storage", Value::Null);
    };
    let plugins = wordbook_plugins(directory);
    match session::apply(
        directory,
        &resources,
        plugins.as_deref(),
        &params.day,
        params.action,
    ) {
        Ok(status) => match serde_json::to_value(status) {
            Ok(value) => envelope_ok(value),
            Err(_) => envelope_err("storage", Value::Null),
        },
        Err(error) => envelope_err(vocabulary_code(&error), Value::Null),
    }
}

/// The described arguments of `dictionary.settings`, shared with the macOS override.
pub const DICTIONARY_SETTINGS_ARGS: &[Arg] = &[
    Arg::new("host_options", Enc::Text),
    Arg::new("action", Enc::Json),
];

/// The described arguments of `dictionary.sync`, shared with the macOS override.
pub const DICTIONARY_SYNC_ARGS: &[Arg] = &[
    Arg::new("host_options", Enc::Text),
    Arg::new("account_directory", Enc::Text),
    Arg::new("action", Enc::Json),
];

/// Register this domain's extension methods.
pub(crate) fn register_all() {
    register(
        Method::new(
            "dictionary.settings",
            Origin::HostApiExt,
            Flags::JOB_ALLOWED,
            settings,
        )
        .with_args(DICTIONARY_SETTINGS_ARGS),
    );
    register(
        Method::new(
            "dictionary.sync",
            Origin::HostApiExt,
            Flags::JOB_ALLOWED,
            sync,
        )
        .with_args(DICTIONARY_SYNC_ARGS),
    );
    register(
        Method::new(
            "vocabulary.review",
            Origin::HostApiExt,
            Flags::NONE,
            vocabulary,
        )
        .with_args(&[
            Arg::new("host_options", Enc::Text),
            Arg::new("directory", Enc::Text),
            Arg::new("day", Enc::Text),
            Arg::new("action", Enc::Json),
        ]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dispatch::call;
    use serde_json::json;

    fn answer(method: &str, params: Value) -> Value {
        serde_json::from_str(&call(method, params.to_string().as_bytes())).expect("envelope")
    }

    fn write_options(directory: &Path, document: &Value) -> String {
        let path = directory.join("runtime-options.json");
        std::fs::write(&path, document.to_string()).unwrap();
        path.to_str().unwrap().to_owned()
    }

    fn described(name: &str) -> Value {
        let described = answer("dispatch.describe", Value::Null);
        described["value"]["methods"]
            .as_array()
            .unwrap()
            .iter()
            .find(|method| method["name"] == name)
            .cloned()
            .unwrap_or_else(|| panic!("{name} is described"))
    }

    #[test]
    fn the_host_options_document_is_a_bounded_regular_json_object_without_the_skin_catalog() {
        let state = tempfile::tempdir().unwrap();
        let path = write_options(
            state.path(),
            &json!({"api_version": 1, "candidate_skin_catalog": {"skins": []}}),
        );
        assert_eq!(read_host_options(&path), Ok(json!({"api_version": 1})));
        assert_eq!(
            read_host_options("relative/runtime-options.json"),
            Err(HostOptionsError::Path)
        );
        let missing = state.path().join("missing.json");
        assert_eq!(
            read_host_options(missing.to_str().unwrap()),
            Err(HostOptionsError::Unreadable)
        );
        // A folder, an array, text that is not JSON and a file past the bound are all unusable.
        assert_eq!(
            read_host_options(state.path().to_str().unwrap()),
            Err(HostOptionsError::Unreadable)
        );
        let array = state.path().join("array.json");
        std::fs::write(&array, "[]").unwrap();
        assert_eq!(
            read_host_options(array.to_str().unwrap()),
            Err(HostOptionsError::Unreadable)
        );
        let text = state.path().join("text.json");
        std::fs::write(&text, "not json").unwrap();
        assert_eq!(
            read_host_options(text.to_str().unwrap()),
            Err(HostOptionsError::Unreadable)
        );
        let large = state.path().join("large.json");
        std::fs::write(
            &large,
            format!(
                "{{\"padding\":\"{}\"}}",
                "a".repeat(MAX_HOST_OPTIONS_BYTES as usize)
            ),
        )
        .unwrap();
        assert_eq!(
            read_host_options(large.to_str().unwrap()),
            Err(HostOptionsError::Unreadable)
        );
    }

    #[cfg(unix)]
    #[test]
    fn a_host_options_link_is_refused() {
        let state = tempfile::tempdir().unwrap();
        let path = write_options(state.path(), &json!({"api_version": 1}));
        let link = state.path().join("link.json");
        std::os::unix::fs::symlink(&path, &link).unwrap();
        assert_eq!(
            read_host_options(link.to_str().unwrap()),
            Err(HostOptionsError::Unreadable)
        );
    }

    #[test]
    fn a_settings_action_without_usable_options_is_storage_and_bad_params_are_refused() {
        let state = tempfile::tempdir().unwrap();
        let missing = state.path().join("missing.json");
        let listed = answer(
            "dictionary.settings",
            json!({"host_options": missing.to_str().unwrap(), "action": {"operation": "list", "offset": 0, "limit": 100}}),
        );
        assert_eq!(listed["ok"], false, "{listed}");
        assert_eq!(listed["error"], "storage");
        // A document the Host API does not accept is the host's storage failure too, never a dispatch error.
        let empty = write_options(state.path(), &json!({}));
        let refused = answer(
            "dictionary.settings",
            json!({"host_options": empty, "action": {"operation": "list", "offset": 0, "limit": 100}}),
        );
        assert_eq!(refused["ok"], false, "{refused}");
        assert_eq!(refused["error"], "storage");
        for params in [
            json!({"host_options": "relative.json", "action": {"operation": "list"}}),
            json!({"action": {"operation": "list"}}),
            json!({"host_options": empty, "action": {}, "extra": 1}),
        ] {
            let answer = answer("dictionary.settings", params.clone());
            assert_eq!(answer["error"], "dispatch_invalid_params", "{params}");
        }
    }

    #[test]
    fn the_sync_state_lives_in_the_account_directorys_dictionary_sync_folder() {
        let state = tempfile::tempdir().unwrap();
        let account = state.path().join("account");
        let missing = state.path().join("missing.json");
        let unreadable = answer(
            "dictionary.sync",
            json!({"host_options": missing.to_str().unwrap(), "account_directory": account.to_str().unwrap(), "action": {"operation": "status"}}),
        );
        assert_eq!(unreadable["error"], "storage", "{unreadable}");
        // A document that is no HostOptions is the sync's own invalid request.
        let empty = write_options(state.path(), &json!({}));
        let invalid = answer(
            "dictionary.sync",
            json!({"host_options": empty, "account_directory": account.to_str().unwrap(), "action": {"operation": "status"}}),
        );
        assert_eq!(invalid["error"], "invalid_dictionary_sync", "{invalid}");
        let relative = answer(
            "dictionary.sync",
            json!({"host_options": empty, "account_directory": "account", "action": {"operation": "status"}}),
        );
        assert_eq!(relative["error"], "dispatch_invalid_params", "{relative}");
        assert_eq!(
            account.join(DICTIONARY_SYNC_FOLDER),
            state.path().join("account/dictionary-sync")
        );
    }

    #[test]
    fn sync_codes_pass_through_and_unknown_ones_become_unavailable() {
        assert_eq!(
            dictionary_sync_code("dictionary_sync_rollback"),
            "dictionary_sync_rollback"
        );
        assert_eq!(dictionary_sync_code("not_found"), "not_found");
        assert_eq!(
            dictionary_sync_code("something new"),
            "dictionary_sync_unavailable"
        );
    }

    #[test]
    fn vocabulary_reads_and_writes_the_directory_with_the_books_beside_the_resources() {
        let state = tempfile::tempdir().unwrap();
        let resources = state.path().join("EngineResources");
        std::fs::create_dir_all(&resources).unwrap();
        let options = write_options(
            state.path(),
            &json!({"resources": resources.to_str().unwrap()}),
        );
        let directory = state.path().join("preferences");
        std::fs::create_dir_all(&directory).unwrap();
        let review = |day: &str, action: Value| {
            answer(
                "vocabulary.review",
                json!({"host_options": options, "directory": directory.to_str().unwrap(), "day": day, "action": action}),
            )
        };
        let loaded = review("2026-11-15", json!({"operation": "load"}));
        assert_eq!(loaded["ok"], true, "{loaded}");
        assert_eq!(loaded["value"]["wordbooks"], json!([]));
        let imported = review(
            "2026-11-15",
            json!({"operation": "import", "name": "测试", "text": "apple,苹果\nbanana,香蕉\n"}),
        );
        assert_eq!(imported["ok"], true, "{imported}");
        let books = imported["value"]["wordbooks"].as_array().unwrap();
        assert_eq!(books.len(), 1);
        assert_eq!(books[0]["name"], "测试");
        assert_eq!(books[0]["total"], 2);
        assert_eq!(imported["value"]["settings"]["wordbook"], books[0]["id"]);
        let id = books[0]["id"].as_str().unwrap().to_owned();
        // The queue is the page's, camelCase as the Tauri commands answered.
        assert!(imported["value"]["answeredToday"].is_number());
        let removed = review("2026-11-15", json!({"operation": "remove", "wordbook": id}));
        assert_eq!(removed["ok"], true, "{removed}");
        assert_eq!(removed["value"]["wordbooks"], json!([]));
        let missing = review(
            "2026-11-15",
            json!({"operation": "remove", "wordbook": "nope"}),
        );
        assert_eq!(missing["error"], "wordbook_missing", "{missing}");
        let bad_day = review("15/11/2026", json!({"operation": "load"}));
        assert_eq!(bad_day["error"], "invalid", "{bad_day}");
        let unreadable = review(
            "2026-11-15",
            json!({"operation": "import", "name": "空", "text": ""}),
        );
        assert_eq!(unreadable["ok"], false, "{unreadable}");
    }

    #[test]
    fn vocabulary_refuses_relative_directories_and_unknown_actions() {
        let state = tempfile::tempdir().unwrap();
        let options = write_options(state.path(), &json!({"resources": "/r/EngineResources"}));
        for params in [
            json!({"host_options": options, "directory": "relative", "day": "2026-11-15", "action": {"operation": "load"}}),
            json!({"host_options": options, "directory": "/d", "day": "2026-11-15", "action": {"operation": "dance"}}),
            json!({"host_options": options, "directory": "/d", "action": {"operation": "load"}}),
        ] {
            let answer = answer("vocabulary.review", params.clone());
            assert_eq!(answer["error"], "dispatch_invalid_params", "{params}");
        }
        // A document without absolute resources has no books to offer: storage, as an unreadable one.
        let bare = write_options(state.path(), &json!({}));
        let refused = answer(
            "vocabulary.review",
            json!({"host_options": bare, "directory": state.path().to_str().unwrap(), "day": "2026-11-15", "action": {"operation": "load"}}),
        );
        assert_eq!(refused["error"], "storage", "{refused}");
    }

    #[test]
    fn each_method_is_described_with_its_arguments_and_job_mode() {
        let settings = described("dictionary.settings");
        assert_eq!(settings["shape"], "multi");
        assert_eq!(
            settings["args"],
            json!([{"name": "host_options", "enc": "text"}, {"name": "action", "enc": "json"}])
        );
        assert_eq!(settings["job"], "allowed");
        let sync = described("dictionary.sync");
        assert_eq!(
            sync["args"],
            json!([{"name": "host_options", "enc": "text"}, {"name": "account_directory", "enc": "text"}, {"name": "action", "enc": "json"}])
        );
        assert_eq!(sync["job"], "allowed");
        let vocabulary = described("vocabulary.review");
        assert_eq!(
            vocabulary["args"],
            json!([{"name": "host_options", "enc": "text"}, {"name": "directory", "enc": "text"}, {"name": "day", "enc": "text"}, {"name": "action", "enc": "json"}])
        );
        assert_eq!(vocabulary["job"], "never");
        for method in [settings, sync, vocabulary] {
            assert_eq!(method["store"], false);
            assert_eq!(method["writes_preferences"], false);
        }
    }
}
