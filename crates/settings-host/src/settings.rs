//! The `settings.*` methods every desktop platform shares: what the Tauri settings commands of the same names answered, computed here from explicit paths instead of Tauri state.

use crate::registry::{host_paths_resolver, register_desktop, system_input_status};
use crate::HostParams;
use msime_client_core::edition::Edition;
use msime_client_core::host_surface::{HostCapabilities, HostPlatform};
use msime_client_core::oobe::OobeState;
use msime_client_core::preferences::{
    PreferencesError, PreferencesStore, ShuangpinCustomProfile, ShuangpinProfile,
};
use msime_client_services::vocabulary::library::WordbookLibraryError;
#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
use msime_host_api::dispatch;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde::Serialize;
use serde_json::{json, Value};
use std::ffi::OsString;
use std::io::Read;
use std::path::{Path, PathBuf};

/// Longest path accepted in a request, as the exports accept.
const MAX_PATH_BYTES: usize = 16_384;
/// Largest HostOptions document read, as `msime_client_vocabulary_due_count` accepts.
const MAX_HOST_OPTIONS_BYTES: u64 = 1024 * 1024;

/// The error code the Tauri settings commands answered for a preferences failure; the pages act on these.
pub(crate) fn preferences_error_code(error: &PreferencesError) -> &'static str {
    match error {
        PreferencesError::Conflict => "conflict",
        PreferencesError::InvalidPageSize => "invalid",
        PreferencesError::InvalidFrequency => "frequency_invalid",
        PreferencesError::InvalidMixedInput => "mixed_input_invalid",
        PreferencesError::InvalidFloatingToolbar => "floating_toolbar_invalid",
        PreferencesError::ConflictingKeyBindings => "key_conflict",
        PreferencesError::InvalidPlugins => "plugins_invalid",
        PreferencesError::InvalidGameCompatibility => "game_compatibility_invalid",
        PreferencesError::InvalidAppInputModeRules => "app_input_mode_rules_invalid",
        PreferencesError::InvalidVimModeApps => "vim_mode_apps_invalid",
        PreferencesError::InvalidCloudClipboardRelay => "cloud_clipboard_relay_invalid",
        PreferencesError::InvalidCloudClipboardWebDav => "cloud_clipboard_webdav_invalid",
        PreferencesError::InvalidDictionarySyncWebDav => "dictionary_sync_webdav_invalid",
        PreferencesError::UnsupportedFormat | PreferencesError::Json(_) => "format",
        _ => "storage",
    }
}

/// The error code the Tauri vocabulary commands answered for a word book library failure.
fn wordbook_error_code(error: &WordbookLibraryError) -> &'static str {
    match error {
        WordbookLibraryError::LibraryFull => "wordbook_full",
        WordbookLibraryError::InvalidWordbook => "invalid",
        WordbookLibraryError::UnknownWordbook => "wordbook_missing",
        WordbookLibraryError::Import(_) => "wordbook_unreadable",
        _ => "storage",
    }
}

fn error(code: &str) -> String {
    envelope_err(code, Value::Null)
}

fn ok(value: impl Serialize) -> String {
    match serde_json::to_value(value) {
        Ok(value) => envelope_ok(value),
        Err(_) => error("storage"),
    }
}

/// An absolute directory from a request, or the invalid params envelope.
fn directory(request: &Request<'_>, value: &str) -> Result<PathBuf, String> {
    if value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute() {
        Ok(PathBuf::from(value))
    } else {
        Err(invalid_params(request.method, "directory must be absolute"))
    }
}

/// The HostOptions document init named, when it names one and it reads as JSON.
fn host_options_document() -> Option<Value> {
    read_host_options(&crate::host_params()?.host_options_path?)
}

/// A HostOptions document, when the file reads as JSON within the size limit.
fn read_host_options(path: &Path) -> Option<Value> {
    let mut text = Vec::new();
    std::fs::File::open(path)
        .ok()?
        .take(MAX_HOST_OPTIONS_BYTES)
        .read_to_end(&mut text)
        .ok()?;
    serde_json::from_slice(&text).ok()
}

/// The edition the settings speak for: the one init named, else the HostOptions document's (no document is full), else the one the preferences store recorded.
fn edition(store: &PreferencesStore) -> &'static Edition {
    if let Some(edition) = crate::host_params().and_then(|params| params.edition) {
        return edition;
    }
    match host_options_document() {
        Some(document) => Edition::of_host_options(&document).unwrap_or_else(|| store.edition()),
        None => Edition::full(),
    }
}

/// The macOS release, read from the file the system keeps it in (see the Tauri `macos_product_version`): nothing rather than a guess when the value is not a release number.
#[cfg(any(target_os = "macos", test))]
fn product_version_from_plist(plist: &str) -> Option<String> {
    let rest = plist.split_once("<key>ProductVersion</key>")?.1;
    let value = rest
        .split_once("<string>")?
        .1
        .split_once("</string>")?
        .0
        .trim();
    (!value.is_empty()
        && value.len() <= 32
        && value
            .bytes()
            .all(|byte| byte.is_ascii_digit() || byte == b'.'))
    .then(|| value.to_owned())
}

#[cfg(target_os = "macos")]
fn os_version() -> Option<String> {
    product_version_from_plist(
        &std::fs::read_to_string("/System/Library/CoreServices/SystemVersion.plist").ok()?,
    )
}

#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn os_version() -> Option<String> {
    let read = |path: &str| std::fs::read_to_string(path).ok();
    read("/etc/os-release")
        .or_else(|| read("/usr/lib/os-release"))
        .as_deref()
        .and_then(msime_client_core::host_surface::environment::os_release_name)
}

#[cfg(not(any(
    target_os = "macos",
    all(target_os = "linux", not(target_env = "ohos"))
)))]
fn os_version() -> Option<String> {
    None
}

/// The status file the running Linux host writes about the desktop's candidate panel (`{"host": ..., "limit": ..., "renderer": ...}` in the session's runtime directory); `None` while no host has written one.
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn candidate_panel_status_document() -> Option<String> {
    use msime_client_core::host_surface::CandidatePanelLimit;
    const READ_LIMIT: u64 = 4096;
    let path = CandidatePanelLimit::status_file(std::env::var_os("XDG_RUNTIME_DIR").as_deref())?;
    // The host writes a regular file; anything else in its place is not its report.
    if !std::fs::symlink_metadata(&path).ok()?.is_file() {
        return None;
    }
    let mut document = String::new();
    std::fs::File::open(&path)
        .ok()?
        .take(READ_LIMIT)
        .read_to_string(&mut document)
        .ok()?;
    Some(document)
}

/// What the running Linux host reported about the desktop's candidate panel.
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn candidate_panel_limit() -> Option<msime_client_core::host_surface::CandidatePanelLimit> {
    msime_client_core::host_surface::CandidatePanelLimit::from_host_status(
        &candidate_panel_status_document()?,
    )
}

#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
fn candidate_panel_limit() -> Option<msime_client_core::host_surface::CandidatePanelLimit> {
    None
}

/// `spd-say` of speech-dispatcher on `PATH`, which the word book card's speaker runs on Linux (the Tauri `read_aloud::available`). Only absolute directories count: an empty or relative entry names the current directory, which the settings app cannot trust.
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn read_aloud_available() -> bool {
    use std::os::unix::fs::PermissionsExt;
    let Some(path) = std::env::var_os("PATH") else {
        return false;
    };
    std::env::split_paths(&path)
        .filter(|directory| directory.is_absolute())
        .map(|directory| directory.join("spd-say"))
        .any(|candidate| {
            std::fs::metadata(candidate).is_ok_and(|metadata| {
                metadata.is_file() && metadata.permissions().mode() & 0o111 != 0
            })
        })
}

/// What only a running Linux desktop can tell, as the Tauri command fills it in: the candidate panel's native canvas (`apply_linux_native_canvas`), and for the about page the distribution, kernel, desktop session, input method framework and device model, and whether the word book card can read aloud. Nothing elsewhere.
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn apply_linux_environment(capabilities: &mut HostCapabilities) {
    use msime_client_core::host_surface::environment;
    let status = candidate_panel_status_document();
    if status
        .as_deref()
        .is_some_and(msime_client_core::host_surface::linux_native_canvas_renderer)
    {
        capabilities.apply_linux_native_canvas();
    }
    let read = |path: &str| std::fs::read_to_string(path).ok();
    capabilities.kernel_version = read("/proc/sys/kernel/osrelease")
        .as_deref()
        .and_then(environment::kernel_release);
    capabilities.desktop_session = environment::desktop_session(
        std::env::var("XDG_CURRENT_DESKTOP").ok().as_deref(),
        std::env::var("XDG_SESSION_TYPE").ok().as_deref(),
    );
    capabilities.input_method_framework = status
        .as_deref()
        .and_then(environment::input_method_framework_from_host_status);
    capabilities.device_model = environment::device_model(
        read("/sys/class/dmi/id/sys_vendor").as_deref(),
        read("/sys/class/dmi/id/product_name").as_deref(),
    );
    capabilities.read_aloud = read_aloud_available();
}

#[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
fn apply_linux_environment(_capabilities: &mut HostCapabilities) {}

/// Cantonese, Zhuyin and Stroke each read a dictionary the package installs beside the Engine resources, which the HostOptions document names in `language_dictionaries` only when one is there; without it host-api falls back from the scheme, so the page must not offer it (the Tauri `drop_uninstalled_language_schemes`). `beside_resources` is Windows, whose `runtime-options.json` is written once at first run: a document without the key still means the `language-dictionaries` directory next to its absolute `resources`.
fn drop_uninstalled_language_schemes(
    capabilities: &mut HostCapabilities,
    host_options: Option<&Value>,
    beside_resources: bool,
) {
    use msime_client_core::preferences::InputScheme;
    let named = host_options
        .and_then(|document| document.get("language_dictionaries"))
        .and_then(Value::as_str)
        .map(PathBuf::from);
    let beside = || {
        host_options
            .and_then(|document| document.get("resources"))
            .and_then(Value::as_str)
            .map(Path::new)
            .filter(|resources| resources.is_absolute())
            .and_then(Path::parent)
            .map(|parent| parent.join("language-dictionaries"))
    };
    let directory = match named {
        Some(directory) => Some(directory),
        None if beside_resources => beside(),
        None => None,
    }
    .filter(|directory| directory.is_absolute());
    capabilities.input_schemes.retain(|scheme| {
        let dictionary = match scheme {
            InputScheme::Cantonese => "msime-cantonese.db",
            InputScheme::Zhuyin => "msime-zhuyin.db",
            InputScheme::Stroke => "msime-stroke.db",
            _ => return true,
        };
        directory
            .as_deref()
            .is_some_and(|directory| directory.join(dictionary).is_file())
    });
}

/// Where the language dictionaries are downloaded as a resource pack, a scheme whose dictionary the lock file does not pin could never be used, so it is not offered (the Tauri `drop_unpinned_language_schemes`).
fn drop_unpinned_language_schemes(capabilities: &mut HostCapabilities) {
    use msime_client_core::preferences::InputScheme;
    use msime_client_providers::resource_packs::ResourcePack;
    let pinned = ResourcePack::LanguageDictionaries.schemes();
    capabilities.input_schemes.retain(|scheme| {
        let name = match scheme {
            InputScheme::Cantonese => "cantonese",
            InputScheme::Zhuyin => "zhuyin",
            InputScheme::Stroke => "stroke",
            _ => return true,
        };
        pinned.contains(&name)
    });
}

/// The capabilities `settings.host_capabilities` answers, as the Tauri `host_capabilities` command computes them: the platform's, with what the running process finds out filled in, the language schemes narrowed to the dictionaries this install can use, and everything narrowed to the edition: the one init named, else the HostOptions document's.
fn capabilities(
    platform: HostPlatform,
    edition: Option<&'static Edition>,
    host_options: Option<&Value>,
) -> HostCapabilities {
    let mut capabilities = HostCapabilities::for_platform(platform);
    capabilities.system_fonts = msime_host_api::system_fonts::supported();
    capabilities.os_version = os_version();
    capabilities.arch = Some(std::env::consts::ARCH.to_owned());
    capabilities.candidate_panel_limit = candidate_panel_limit();
    apply_linux_environment(&mut capabilities);
    // macOS, and Windows and Linux installs that left the language dictionaries out, download them as a resource pack, so those schemes stay selectable before the download unless the lock file does not pin them; an install that ships them offers what it ships.
    let downloads_language_dictionaries = cfg!(target_os = "macos")
        || ((cfg!(target_os = "windows") || cfg!(target_os = "linux"))
            && host_options
                .is_none_or(|document| !msime_host_api::packaged_language_dictionaries(document)));
    if downloads_language_dictionaries {
        drop_unpinned_language_schemes(&mut capabilities);
    } else {
        drop_uninstalled_language_schemes(
            &mut capabilities,
            host_options,
            cfg!(target_os = "windows"),
        );
    }
    if let Some(edition) = edition.or_else(|| host_options.and_then(Edition::of_host_options)) {
        capabilities.narrow_to_edition(edition);
    }
    capabilities
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct PlatformParams {
    platform: String,
}

/// `settings.host_capabilities {platform}`: what the Tauri `host_capabilities` command answers (see [`capabilities`]), for the edition init named and the HostOptions document it named.
fn host_capabilities(request: &Request<'_>) -> String {
    let params: PlatformParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let Ok(platform) = HostPlatform::parse(&params.platform) else {
        return invalid_params(request.method, "unknown platform");
    };
    let edition = crate::host_params().and_then(|params| params.edition);
    ok(capabilities(
        platform,
        edition,
        host_options_document().as_ref(),
    ))
}

/// The directories the settings app reads and writes: `settings.host_paths`' value.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub(crate) struct HostPaths {
    /// The shared preferences, and the state root of everything else the input method keeps.
    pub(crate) preferences_directory: PathBuf,
    /// Where the account session file the input method also reads lives.
    pub(crate) account_directory: PathBuf,
    /// The Engine resources; `None` when the HostOptions document names none.
    pub(crate) resources: Option<PathBuf>,
    /// The settings app's own state.
    pub(crate) state_directory: PathBuf,
}

/// An absolute path member of the HostOptions document.
fn absolute_member(document: &Value, key: &str) -> Option<PathBuf> {
    let value = document.get(key)?.as_str()?;
    (value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute()).then(|| PathBuf::from(value))
}

/// An absolute directory from the environment.
fn absolute_env(env: &dyn Fn(&str) -> Option<OsString>, key: &str) -> Option<PathBuf> {
    env(key)
        .map(PathBuf::from)
        .filter(|path| path.is_absolute())
}

/// The desktop default of `settings.host_paths`, from the HostOptions document every desktop launcher hands over: its `preferences_directory` is the state root the input method and the Tauri settings share, which is also the settings app's state, and its `resources` are the Engine resources. The account session lives where the Tauri settings keep it: on macOS in the settings bundle's Application Support directory (`~/Library/Application Support/<settings_bundle_id>`), on Windows in the per-user `%LOCALAPPDATA%\<user_data_directory>\account` the Server also reads, and on Linux in the shared state directory. The edition is the one init named, else the document's, else full.
fn desktop_host_paths(
    platform: HostPlatform,
    edition: Option<&'static Edition>,
    document: &Value,
    env: &dyn Fn(&str) -> Option<OsString>,
) -> Result<HostPaths, &'static str> {
    let preferences_directory = absolute_member(document, "preferences_directory")
        .ok_or("the HostOptions document names no absolute preferences_directory")?;
    let edition = edition
        .or_else(|| Edition::of_host_options(document))
        .ok_or("the HostOptions document names an unknown edition")?;
    let account_directory = match platform {
        HostPlatform::Macos => absolute_env(env, "HOME")
            .ok_or("HOME is not an absolute directory")?
            .join("Library/Application Support")
            .join(
                &edition
                    .macos()
                    .ok_or("the edition has no macOS identifiers")?
                    .settings_bundle_id,
            ),
        HostPlatform::Windows => absolute_env(env, "LOCALAPPDATA")
            .ok_or("LOCALAPPDATA is not an absolute directory")?
            .join(
                &edition
                    .windows()
                    .ok_or("the edition has no Windows identifiers")?
                    .user_data_directory,
            )
            .join("account"),
        HostPlatform::Linux => preferences_directory.clone(),
        _ => return Err("not a desktop platform"),
    };
    Ok(HostPaths {
        account_directory,
        resources: absolute_member(document, "resources"),
        state_directory: preferences_directory.clone(),
        preferences_directory,
    })
}

/// The desktop default of `settings.host_paths` for the params init recorded.
pub(crate) fn default_host_paths(params: &HostParams) -> Result<HostPaths, &'static str> {
    let path = params
        .host_options_path
        .as_deref()
        .ok_or("init named no HostOptions document")?;
    let document = read_host_options(path).ok_or("the HostOptions document cannot be read")?;
    desktop_host_paths(params.platform, params.edition, &document, &|key| {
        std::env::var_os(key)
    })
}

/// `settings.host_paths` → `{preferences_directory, account_directory, resources, state_directory}`: what a platform module installed with `registry::set_host_paths_resolver` answers, else the desktop default. Fails with `host_paths_unavailable {detail}` before init or when neither can tell.
fn host_paths(request: &Request<'_>) -> String {
    match request.parse::<Value>() {
        Ok(Value::Null) => {}
        Ok(Value::Object(object)) if object.is_empty() => {}
        _ => return invalid_params(request.method, "host_paths takes no params"),
    }
    let Some(params) = crate::host_params() else {
        return envelope_err(
            "host_paths_unavailable",
            json!({"detail": "the settings host is not initialized"}),
        );
    };
    let resolve = host_paths_resolver().unwrap_or(default_host_paths);
    match resolve(&params) {
        Ok(paths) => ok(paths),
        Err(detail) => envelope_err("host_paths_unavailable", json!({ "detail": detail })),
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct DirectoryParams {
    directory: String,
}

/// `settings.restored_draft {directory}`: the preferences the restore-defaults button would write, without writing them; the page puts them in its draft.
fn restored_draft(request: &Request<'_>) -> String {
    let params: DirectoryParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let directory = match directory(request, &params.directory) {
        Ok(directory) => directory,
        Err(envelope) => return envelope,
    };
    let store = PreferencesStore::new(&directory);
    let edition = edition(&store);
    match store.load() {
        Ok(snapshot) => ok(snapshot.preferences.restored_to_defaults_for(edition)),
        Err(failure) => error(preferences_error_code(&failure)),
    }
}

/// `settings.save_preferences {directory, expected_revision, snapshot}`: `save_preferences` itself. A separate name so that platform post hooks (the Linux runtime options sync) run on the settings app's saves only. On Linux it is `linux_runtime::save_preferences`, which has to hold the preferences from before the save to roll back one whose runtime options the hosts could not read, something a post hook cannot do.
fn save_preferences(request: &Request<'_>) -> String {
    #[cfg(all(target_os = "linux", not(target_env = "ohos")))]
    {
        crate::linux_runtime::save_preferences(request)
    }
    #[cfg(not(all(target_os = "linux", not(target_env = "ohos"))))]
    {
        dispatch::call("save_preferences", request.params)
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct StylesheetParams {
    directory: String,
    id: String,
    relative: String,
}

/// `settings.read_skin_stylesheet {directory, id, relative}`: a stylesheet of the installed skin `id`, under `<directory>/skins`.
fn read_skin_stylesheet(request: &Request<'_>) -> String {
    let params: StylesheetParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let directory = match directory(request, &params.directory) {
        Ok(directory) => directory,
        Err(envelope) => return envelope,
    };
    match msime_client_services::skin::catalog::read_stylesheet(
        directory.join("skins"),
        &params.id,
        &params.relative,
    ) {
        Ok(stylesheet) => envelope_ok(Value::String(stylesheet)),
        Err(_) => error("storage"),
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ProfileParams {
    profile: ShuangpinCustomProfile,
}

/// `settings.validate_shuangpin_custom_profile {profile}`: what is wrong with the custom shuangpin table being edited, null when it is usable.
fn validate_shuangpin_custom_profile(request: &Request<'_>) -> String {
    match request.parse::<ProfileParams>() {
        Ok(params) => ok(msime_host_api::custom_shuangpin_profile_problem(
            &params.profile,
        )),
        Err(envelope) => envelope,
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct TableParams {
    name: ShuangpinProfile,
}

/// `settings.builtin_shuangpin_table {name}`: a built-in shuangpin scheme as a custom table, the starting point for editing one; null for `custom`.
fn builtin_shuangpin_table(request: &Request<'_>) -> String {
    match request.parse::<TableParams>() {
        Ok(params) => ok(msime_host_api::builtin_shuangpin_custom_profile(
            params.name,
        )),
        Err(envelope) => envelope,
    }
}

/// `settings.export_personal_vocabulary {directory}`: the personal word book as CSV text, null when there is none yet.
fn export_personal_vocabulary(request: &Request<'_>) -> String {
    let params: DirectoryParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let directory = match directory(request, &params.directory) {
        Ok(directory) => directory,
        Err(envelope) => return envelope,
    };
    match msime_client_services::vocabulary::personal::export(&directory) {
        Ok(text) => ok(text),
        Err(failure) => error(wordbook_error_code(&failure)),
    }
}

/// `settings.oobe_status {directory}`: the first-run facts this process can establish. Resources are ready when the HostOptions document init named says so; the preferences are saved when the document in `directory` loads; the system input source facts come from the platform's probe and stay unknown without one. The desktop installers record no "welcome seen" fact, so that one is always unknown.
fn oobe_status(request: &Request<'_>) -> String {
    let params: DirectoryParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let directory = match directory(request, &params.directory) {
        Ok(directory) => directory,
        Err(envelope) => return envelope,
    };
    let system = system_input_status();
    ok(OobeState {
        resources_ready: Some(
            host_options_document()
                .is_some_and(|document| msime_host_api::runtime_resources_ready(&document)),
        ),
        system_enabled: system.enabled,
        system_current: system.current,
        preferences_saved: Some(PreferencesStore::new(&directory).load().is_ok()),
        onboarding_seen: None,
    })
}

pub(crate) fn register() {
    let method = |name: &str, flags: Flags, handler: fn(&Request<'_>) -> String| {
        Method::new(name, Origin::SettingsHost, flags, handler)
    };
    register_desktop(
        method("settings.host_capabilities", Flags::NONE, host_capabilities)
            .with_args(&[Arg::new("platform", Enc::Text)]),
    );
    register_desktop(method("settings.host_paths", Flags::NONE, host_paths).without_params());
    register_desktop(
        method("settings.restored_draft", Flags::NONE, restored_draft)
            .with_args(&[Arg::new("directory", Enc::Text)]),
    );
    register_desktop(
        method(
            "settings.save_preferences",
            Flags::WRITES_PREFERENCES,
            save_preferences,
        )
        .with_args(&[
            Arg::new("directory", Enc::Text),
            Arg::new("expected_revision", Enc::U64),
            Arg::new("snapshot", Enc::Json),
        ]),
    );
    register_desktop(
        method(
            "settings.read_skin_stylesheet",
            Flags::NONE,
            read_skin_stylesheet,
        )
        .with_args(&[
            Arg::new("directory", Enc::Text),
            Arg::new("id", Enc::Text),
            Arg::new("relative", Enc::Text),
        ]),
    );
    register_desktop(
        method(
            "settings.validate_shuangpin_custom_profile",
            Flags::NONE,
            validate_shuangpin_custom_profile,
        )
        .with_args(&[Arg::new("profile", Enc::Json)]),
    );
    register_desktop(
        method(
            "settings.builtin_shuangpin_table",
            Flags::NONE,
            builtin_shuangpin_table,
        )
        .with_args(&[Arg::new("name", Enc::Text)]),
    );
    register_desktop(
        method(
            "settings.export_personal_vocabulary",
            Flags::NONE,
            export_personal_vocabulary,
        )
        .with_args(&[Arg::new("directory", Enc::Text)]),
    );
    register_desktop(
        method("settings.oobe_status", Flags::NONE, oobe_status)
            .with_args(&[Arg::new("directory", Enc::Text)]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_plist_reports_a_release_number_or_nothing() {
        let plist = |version: &str| {
            format!("<dict><key>ProductName</key><string>macOS</string><key>ProductVersion</key><string>{version}</string></dict>")
        };
        assert_eq!(
            product_version_from_plist(&plist("26.1")).as_deref(),
            Some("26.1")
        );
        assert_eq!(
            product_version_from_plist(&plist(" 15.7.2 ")).as_deref(),
            Some("15.7.2")
        );
        assert_eq!(product_version_from_plist(&plist("beta")), None);
        assert_eq!(product_version_from_plist(&plist("")), None);
        assert_eq!(product_version_from_plist("<dict></dict>"), None);
    }

    fn this_platform() -> HostPlatform {
        if cfg!(target_os = "macos") {
            HostPlatform::Macos
        } else if cfg!(target_os = "windows") {
            HostPlatform::Windows
        } else {
            HostPlatform::Linux
        }
    }

    #[test]
    fn capabilities_are_narrowed_to_the_init_edition_else_the_documents() {
        let japanese = Edition::by_id("japanese").expect("japanese edition");
        let narrowed = capabilities(this_platform(), Some(japanese), Some(&json!({})));
        assert_eq!(
            narrowed.edition.as_ref().map(|info| info.id.as_str()),
            Some("japanese")
        );
        assert!(!narrowed.input_schemes.is_empty());
        assert!(narrowed
            .input_schemes
            .iter()
            .all(|scheme| japanese.offers(*scheme)));
        assert!(
            !narrowed.floating_toolbar_handwriting,
            "an edition without handwriting offers no toolbar button for it"
        );

        let tibetan = Edition::by_id("tibetan").expect("tibetan edition");
        let from_document =
            capabilities(this_platform(), None, Some(&json!({"edition": "tibetan"})));
        assert_eq!(
            from_document.edition.as_ref().map(|info| info.id.as_str()),
            Some("tibetan")
        );
        assert!(from_document
            .input_schemes
            .iter()
            .all(|scheme| tibetan.offers(*scheme)));

        // The init edition wins over the document's.
        let both = capabilities(
            this_platform(),
            Some(japanese),
            Some(&json!({"edition": "tibetan"})),
        );
        assert_eq!(
            both.edition.as_ref().map(|info| info.id.as_str()),
            Some("japanese")
        );

        // Full, from no edition anywhere or an unknown one, is not narrowed.
        for document in [None, Some(json!({})), Some(json!({"edition": "no-such"}))] {
            let full = capabilities(this_platform(), None, document.as_ref());
            assert!(full.edition.is_none(), "{document:?}");
        }
    }

    #[test]
    fn language_schemes_need_their_installed_dictionary() {
        use msime_client_core::preferences::InputScheme;
        let directory = tempfile::tempdir().unwrap();
        let dictionaries = directory.path().join("language-dictionaries");
        std::fs::create_dir(&dictionaries).unwrap();
        std::fs::write(dictionaries.join("msime-cantonese.db"), b"").unwrap();
        let schemes = |document: &Value, beside_resources: bool| {
            let mut capabilities = HostCapabilities::for_platform(HostPlatform::Windows);
            capabilities.input_schemes = vec![
                InputScheme::Quanpin,
                InputScheme::Cantonese,
                InputScheme::Zhuyin,
                InputScheme::Stroke,
            ];
            drop_uninstalled_language_schemes(&mut capabilities, Some(document), beside_resources);
            capabilities.input_schemes
        };
        let installed = vec![InputScheme::Quanpin, InputScheme::Cantonese];
        let named = json!({"language_dictionaries": dictionaries.to_string_lossy()});
        assert_eq!(schemes(&named, false), installed);
        let beside = json!({"resources": directory.path().join("resources").to_string_lossy()});
        assert_eq!(schemes(&beside, true), installed);
        assert_eq!(
            schemes(&beside, false),
            vec![InputScheme::Quanpin],
            "only Windows looks beside the resources"
        );
    }

    #[test]
    fn host_paths_come_from_the_host_options_document() {
        let document =
            json!({"preferences_directory": "/state/msime", "resources": "/opt/msime/resources"});
        let env = |key: &str| match key {
            "HOME" => Some(OsString::from("/Users/someone")),
            "LOCALAPPDATA" => Some(OsString::from("/c/Users/someone/AppData/Local")),
            _ => None,
        };
        let full = Edition::full();
        let macos = desktop_host_paths(HostPlatform::Macos, None, &document, &env).unwrap();
        assert_eq!(macos.preferences_directory, Path::new("/state/msime"));
        assert_eq!(macos.state_directory, Path::new("/state/msime"));
        assert_eq!(
            macos.resources.as_deref(),
            Some(Path::new("/opt/msime/resources"))
        );
        assert_eq!(
            macos.account_directory,
            Path::new("/Users/someone/Library/Application Support")
                .join(&full.macos().unwrap().settings_bundle_id)
        );
        let windows = desktop_host_paths(HostPlatform::Windows, None, &document, &env).unwrap();
        assert_eq!(
            windows.account_directory,
            Path::new("/c/Users/someone/AppData/Local")
                .join(&full.windows().unwrap().user_data_directory)
                .join("account")
        );
        let linux = desktop_host_paths(HostPlatform::Linux, None, &document, &env).unwrap();
        assert_eq!(linux.account_directory, Path::new("/state/msime"));

        // The edition picks the macOS directory: the init's, else the document's.
        let wubi = Edition::by_id("wubi").unwrap();
        let edition_document = json!({"preferences_directory": "/state/msime", "edition": "wubi"});
        for (edition, document) in [(Some(wubi), &document), (None, &edition_document)] {
            let paths = desktop_host_paths(HostPlatform::Macos, edition, document, &env).unwrap();
            assert_eq!(
                paths.account_directory.file_name().unwrap(),
                wubi.macos().unwrap().settings_bundle_id.as_str()
            );
        }

        let no_resources = json!({"preferences_directory": "/state/msime"});
        assert_eq!(
            desktop_host_paths(HostPlatform::Linux, None, &no_resources, &env)
                .unwrap()
                .resources,
            None
        );
        for (document, env_home) in [
            (json!({}), true),
            (json!({"preferences_directory": "relative"}), true),
            (
                json!({"preferences_directory": "/s", "edition": "no-such"}),
                true,
            ),
            (json!({"preferences_directory": "/s"}), false),
        ] {
            let env = |key: &str| (env_home && key == "HOME").then(|| OsString::from("/Users/x"));
            assert!(
                desktop_host_paths(HostPlatform::Macos, None, &document, &env).is_err(),
                "{document}"
            );
        }
        assert!(desktop_host_paths(HostPlatform::Ios, None, &document, &env).is_err());
    }

    #[test]
    fn preference_failures_keep_the_codes_the_pages_know() {
        assert_eq!(
            preferences_error_code(&PreferencesError::Conflict),
            "conflict"
        );
        assert_eq!(
            preferences_error_code(&PreferencesError::UnsupportedFormat),
            "format"
        );
        assert_eq!(
            preferences_error_code(&PreferencesError::InvalidPlugins),
            "plugins_invalid"
        );
        assert_eq!(
            wordbook_error_code(&WordbookLibraryError::LibraryFull),
            "wordbook_full"
        );
        assert_eq!(
            wordbook_error_code(&WordbookLibraryError::InvalidEntry),
            "storage"
        );
    }
}
