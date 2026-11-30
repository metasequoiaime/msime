//! Extension methods for input settings (schemes, habits, shortcuts).
//!
//! `input.resource_packs` is the desktop settings' list of on-demand resource packs: the `resource_packs` export lists every pack the lock files pin, while a desktop install only offers the ones it can use and does not already ship (the Tauri `resource_packs` command's `offered_by`). The rule lives here, next to the export, so the NSGo settings on all three desktop platforms answer exactly what the Tauri settings answered.

#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
mod desktop {
    use crate::dispatch::{envelope_err, envelope_ok, invalid_params, register};
    use crate::dispatch::{Arg, Enc, Flags, Method, Origin, Request};
    use msime_client_core::edition::Edition;
    use msime_client_core::preferences::InputScheme;
    use msime_client_providers::resource_packs::{self, ResourcePack};
    use serde::Deserialize;
    use serde_json::Value;
    use std::io::Read;
    use std::path::{Path, PathBuf};

    /// Largest HostOptions document read, as the settings host reads it.
    const MAX_HOST_OPTIONS_BYTES: u64 = 1024 * 1024;
    /// Longest path accepted in a request.
    const MAX_PATH_BYTES: usize = 4096;
    /// The edition component holding the Chinese main dictionary.
    const CHINESE_MAIN_COMPONENT: &str = "chinese-main";

    /// The desktop platform the settings run on.
    #[derive(Clone, Copy, Debug, PartialEq, Eq)]
    pub(super) enum DesktopPlatform {
        Macos,
        Windows,
        Linux,
    }

    impl DesktopPlatform {
        fn current() -> DesktopPlatform {
            if cfg!(target_os = "macos") {
                DesktopPlatform::Macos
            } else if cfg!(target_os = "windows") {
                DesktopPlatform::Windows
            } else {
                DesktopPlatform::Linux
            }
        }
    }

    /// What decides which packs this install offers, as the Tauri settings' `Installation`.
    #[derive(Clone, Copy, Debug, PartialEq, Eq)]
    pub(super) struct Installation {
        pub(super) platform: DesktopPlatform,
        /// A handwriting model is there without the pack: the HostOptions document or `MSIME_HANDWRITING_MODEL` names one, or the install layout ships one.
        pub(super) handwriting_model: bool,
        /// Windows Ink has a Chinese recognizer; false elsewhere.
        pub(super) ink_chinese_recognizer: bool,
        /// The install layout ships the settled model beside the resources.
        pub(super) settled_model: bool,
        /// The install layout ships the Cantonese, Zhuyin and stroke dictionaries.
        pub(super) language_dictionaries: bool,
        /// The resource directory ships the Wubi table `msime-wubi.db`.
        pub(super) wubi_dictionary: bool,
        /// The English phonetic table ships beside the resources.
        pub(super) pronunciations: bool,
        /// The target-language pronunciation tables ship beside the resources.
        pub(super) target_pronunciations: bool,
        /// The installed input method carries its local voice runtime (always on Windows and Linux).
        pub(super) voice_runtime: bool,
    }

    impl Installation {
        /// This machine's installation for the HostOptions document, `None` before the runtime options exist (first run on Linux), which counts as shipping everything, as the Tauri settings count it.
        fn current(document: Option<&Value>, edition: &Edition) -> Installation {
            Installation {
                platform: DesktopPlatform::current(),
                handwriting_model: configured_handwriting_model(document)
                    || bundled_handwriting_model(),
                ink_chinese_recognizer: ink_chinese_recognizer(),
                settled_model: document.and_then(crate::packaged_settled_model).is_some(),
                language_dictionaries: document.is_none_or(crate::packaged_language_dictionaries),
                wubi_dictionary: document.is_none_or(crate::packaged_wubi_dictionary),
                pronunciations: document.is_none_or(bundled_pronunciations),
                target_pronunciations: document.is_none_or(bundled_target_pronunciations),
                voice_runtime: bundled_voice_runtime(edition),
            }
        }
    }

    /// The handwriting model the HostOptions document or the environment names.
    fn configured_handwriting_model(document: Option<&Value>) -> bool {
        document
            .and_then(|value| value.get("handwriting_model"))
            .and_then(Value::as_str)
            .is_some_and(|value| !value.is_empty())
            || std::env::var_os("MSIME_HANDWRITING_MODEL").is_some_and(|value| !value.is_empty())
    }

    /// The handwriting model the install layout ships, found where the desktop installers put it (the Tauri settings' `discover_packaged_file`): beside the executable on Windows, under the prefix's `share` and the XDG data directories on Linux. macOS always offers the pack, so it never asks.
    fn bundled_handwriting_model() -> bool {
        let client_directory = &Edition::linux_package_identity_or_full().client_directory;
        let relative = format!("{client_directory}/handwriting/handwriting-zh_CN.model");
        packaged_file_candidates(&relative, "handwriting/handwriting-zh_CN.model")
            .iter()
            .any(|path| path.is_file())
    }

    fn packaged_file_candidates(relative: &str, beside_executable: &str) -> Vec<PathBuf> {
        let mut candidates = Vec::new();
        #[cfg(target_os = "linux")]
        {
            let data_home = std::env::var_os("XDG_DATA_HOME")
                .map(PathBuf::from)
                .filter(|path| path.is_absolute())
                .or_else(|| {
                    std::env::var_os("HOME")
                        .map(PathBuf::from)
                        .filter(|path| path.is_absolute())
                        .map(|path| path.join(".local/share"))
                });
            if let Some(root) = data_home {
                candidates.push(root.join(relative));
            }
        }
        if let Ok(executable) = std::env::current_exe() {
            if let Some(directory) = executable.parent() {
                candidates.push(directory.join(beside_executable));
                if let Some(prefix) = directory.parent() {
                    candidates.push(prefix.join("share").join(relative));
                }
            }
        }
        #[cfg(target_os = "linux")]
        {
            let directories = std::env::var_os("XDG_DATA_DIRS")
                .filter(|value| !value.is_empty())
                .unwrap_or_else(|| "/usr/local/share:/usr/share".into());
            candidates.extend(
                std::env::split_paths(&directories)
                    .filter(|path| path.is_absolute())
                    .map(|path| path.join(relative)),
            );
        }
        candidates
    }

    #[cfg(target_os = "windows")]
    fn ink_chinese_recognizer() -> bool {
        msime_host_windows::ink::has_chinese_recognizer()
    }

    #[cfg(not(target_os = "windows"))]
    fn ink_chinese_recognizer() -> bool {
        false
    }

    /// The directory above the HostOptions document's resources, where the release packages put the pronunciation tables.
    fn resources_parent(document: &Value) -> Option<&Path> {
        document
            .get("resources")
            .and_then(Value::as_str)
            .map(Path::new)
            .and_then(Path::parent)
    }

    fn bundled_pronunciations(document: &Value) -> bool {
        resources_parent(document)
            .is_some_and(|root| root.join("pronunciations").join("en-phonetic.db").is_file())
    }

    fn bundled_target_pronunciations(document: &Value) -> bool {
        resources_parent(document).is_some_and(|root| {
            root.join("target-pronunciations")
                .join("target-pronunciations-NOTICE.txt")
                .is_file()
        })
    }

    /// Whether the input method bundle installed for this edition carries the sherpa-onnx runtime: the user's `~/Library/Input Methods` copy first, then the system one, as the Tauri settings' `installed_bundle_path` looks. A missing bundle counts as not carrying it. It only reads file metadata.
    #[cfg(target_os = "macos")]
    fn bundled_voice_runtime(edition: &Edition) -> bool {
        let Some(identity) = edition.macos() else {
            return false;
        };
        let name = identity.input_method_bundle_name();
        let user = std::env::var_os("HOME")
            .map(PathBuf::from)
            .filter(|home| home.is_absolute())
            .map(|home| home.join("Library/Input Methods").join(&name));
        let system = Path::new("/Library/Input Methods").join(&name);
        let bundle = user
            .into_iter()
            .chain(std::iter::once(system))
            .find(|bundle| {
                std::fs::symlink_metadata(bundle)
                    .is_ok_and(|metadata| metadata.is_dir() && !metadata.file_type().is_symlink())
            });
        bundle.is_some_and(|bundle| {
            bundle
                .join("Contents/Frameworks")
                .join(resource_packs::MACOS_VOICE_RUNTIME_LIBRARY)
                .is_file()
        })
    }

    #[cfg(not(target_os = "macos"))]
    fn bundled_voice_runtime(_edition: &Edition) -> bool {
        true
    }

    fn has_chinese_main(edition: &Edition) -> bool {
        edition
            .resources
            .components
            .iter()
            .any(|component| component == CHINESE_MAIN_COMPONENT)
    }

    /// Whether this install offers `pack`, rule for rule the Tauri settings' `offered_by`.
    pub(super) fn offered_by(
        pack: ResourcePack,
        edition: &Edition,
        installation: &Installation,
    ) -> bool {
        match pack {
            ResourcePack::LocalTranslation => false,
            ResourcePack::Japanese => true,
            ResourcePack::LanguageDictionaries => match installation.platform {
                DesktopPlatform::Macos => true,
                DesktopPlatform::Windows | DesktopPlatform::Linux => {
                    !edition.language_dictionaries.is_empty() && !installation.language_dictionaries
                }
            },
            ResourcePack::Handwriting => {
                edition.features.handwriting
                    && match installation.platform {
                        DesktopPlatform::Macos => true,
                        DesktopPlatform::Windows => {
                            !installation.ink_chinese_recognizer && !installation.handwriting_model
                        }
                        DesktopPlatform::Linux => !installation.handwriting_model,
                    }
            }
            ResourcePack::SettledModel => has_chinese_main(edition) && !installation.settled_model,
            ResourcePack::GrammarWanxiang
            | ResourcePack::GrammarBaguwen
            | ResourcePack::GrammarBaguwenCompact => has_chinese_main(edition),
            ResourcePack::GrammarBaishuang => false,
            ResourcePack::Pronunciations => {
                installation.platform == DesktopPlatform::Linux && !installation.pronunciations
            }
            ResourcePack::TargetPronunciations => {
                installation.platform == DesktopPlatform::Linux
                    && !installation.target_pronunciations
            }
            ResourcePack::OfflineGlosses
            | ResourcePack::VoiceRuntime
            | ResourcePack::AndroidOcrModule
            | ResourcePack::RerankModelSmall => false,
            ResourcePack::Wubi => {
                edition.input_schemes.contains(&InputScheme::Wubi) && !installation.wubi_dictionary
            }
            ResourcePack::MacosVoiceRuntime => {
                installation.platform == DesktopPlatform::Macos && !installation.voice_runtime
            }
        }
    }

    #[derive(Deserialize)]
    #[serde(deny_unknown_fields)]
    struct ListParams {
        state_root: String,
        #[serde(default)]
        edition: Option<String>,
        #[serde(default)]
        host_options_path: Option<String>,
    }

    fn absolute(path: &str) -> Option<&Path> {
        (path.len() <= MAX_PATH_BYTES && Path::new(path).is_absolute()).then(|| Path::new(path))
    }

    /// The HostOptions document at `path`, when it reads as JSON within the size limit.
    fn read_host_options(path: &Path) -> Option<Value> {
        let mut text = Vec::new();
        std::fs::File::open(path)
            .ok()?
            .take(MAX_HOST_OPTIONS_BYTES)
            .read_to_end(&mut text)
            .ok()?;
        serde_json::from_slice(&text).ok()
    }

    /// `input.resource_packs {state_root, edition?, host_options_path?}` → the `resource_packs` statuses of the packs this install offers. `edition` is the running edition's id (the settings' `HostCapabilities.edition.id`); without it the HostOptions document's edition counts, and full without a document. A document that cannot be read counts as none: the install is then taken to ship everything, as before the runtime options exist.
    fn list(request: &Request<'_>) -> String {
        let params: ListParams = match request.parse() {
            Ok(params) => params,
            Err(envelope) => return envelope,
        };
        let Some(state_root) = absolute(&params.state_root) else {
            return invalid_params(request.method, "state_root must be an absolute directory");
        };
        let document = match params.host_options_path.as_deref() {
            None => None,
            Some(path) => match absolute(path) {
                Some(path) => read_host_options(path),
                None => {
                    return invalid_params(request.method, "host_options_path must be absolute")
                }
            },
        };
        let edition = match params.edition.as_deref() {
            Some(id) => match Edition::by_id(id) {
                Some(edition) => edition,
                None => return invalid_params(request.method, "unknown edition"),
            },
            None => document
                .as_ref()
                .and_then(Edition::of_host_options)
                .unwrap_or_else(Edition::full),
        };
        let installation = Installation::current(document.as_ref(), edition);
        let mut statuses = resource_packs::list(state_root);
        statuses.retain(|status| {
            ResourcePack::from_id(status.id)
                .is_some_and(|pack| offered_by(pack, edition, &installation))
        });
        match serde_json::to_value(statuses) {
            Ok(value) => envelope_ok(value),
            Err(_) => envelope_err("internal runtime failure", Value::Null),
        }
    }

    pub(super) fn register_all() {
        register(
            Method::new(
                "input.resource_packs",
                Origin::HostApiExt,
                Flags::NONE,
                list,
            )
            .with_args(&[
                Arg::new("state_root", Enc::Text),
                Arg::new("edition", Enc::OptText),
                Arg::new("host_options_path", Enc::OptText),
            ]),
        );
    }
}

/// Register this domain's extension methods.
pub(crate) fn register_all() {
    #[cfg(any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    ))]
    desktop::register_all();
}

#[cfg(all(
    test,
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
mod tests {
    use super::desktop::{offered_by, DesktopPlatform, Installation};
    use crate::dispatch::call;
    use msime_client_core::edition::Edition;
    use msime_client_providers::resource_packs::ResourcePack;
    use serde_json::{json, Value};

    fn installation(platform: DesktopPlatform) -> Installation {
        Installation {
            platform,
            handwriting_model: false,
            ink_chinese_recognizer: false,
            settled_model: false,
            language_dictionaries: false,
            wubi_dictionary: false,
            pronunciations: false,
            target_pronunciations: false,
            voice_runtime: true,
        }
    }

    fn call_json(method: &str, params: Value) -> Value {
        serde_json::from_str(&call(method, params.to_string().as_bytes())).expect("envelope")
    }

    fn listed(value: &Value) -> Vec<String> {
        value["value"]
            .as_array()
            .expect("a list")
            .iter()
            .map(|status| status["id"].as_str().unwrap().to_owned())
            .collect()
    }

    #[test]
    fn the_scheme_packs_follow_what_the_install_ships() {
        let full = Edition::full();
        for platform in [
            DesktopPlatform::Macos,
            DesktopPlatform::Windows,
            DesktopPlatform::Linux,
        ] {
            let bare = installation(platform);
            assert!(offered_by(ResourcePack::Japanese, full, &bare));
            assert!(offered_by(ResourcePack::Wubi, full, &bare));
            let shipped = Installation {
                wubi_dictionary: true,
                language_dictionaries: true,
                ..bare
            };
            assert!(!offered_by(ResourcePack::Wubi, full, &shipped));
            assert_eq!(
                offered_by(ResourcePack::LanguageDictionaries, full, &shipped),
                platform == DesktopPlatform::Macos,
                "{platform:?}"
            );
        }
    }

    #[test]
    fn platform_only_packs_stay_on_their_platform() {
        let full = Edition::full();
        let mac = installation(DesktopPlatform::Macos);
        let windows = installation(DesktopPlatform::Windows);
        let linux = installation(DesktopPlatform::Linux);
        assert!(offered_by(ResourcePack::Pronunciations, full, &linux));
        assert!(!offered_by(ResourcePack::Pronunciations, full, &mac));
        assert!(!offered_by(ResourcePack::MacosVoiceRuntime, full, &mac));
        let no_runtime = Installation {
            voice_runtime: false,
            ..mac
        };
        assert!(offered_by(
            ResourcePack::MacosVoiceRuntime,
            full,
            &no_runtime
        ));
        assert!(!offered_by(
            ResourcePack::MacosVoiceRuntime,
            full,
            &Installation {
                voice_runtime: false,
                ..windows
            }
        ));
        let ink = Installation {
            ink_chinese_recognizer: true,
            ..windows
        };
        assert!(offered_by(ResourcePack::Handwriting, full, &windows));
        assert!(!offered_by(ResourcePack::Handwriting, full, &ink));
        for pack in [
            ResourcePack::LocalTranslation,
            ResourcePack::GrammarBaishuang,
            ResourcePack::OfflineGlosses,
            ResourcePack::VoiceRuntime,
            ResourcePack::AndroidOcrModule,
            ResourcePack::RerankModelSmall,
        ] {
            assert!(!offered_by(pack, full, &linux), "{pack:?}");
        }
    }

    #[test]
    fn an_edition_without_wubi_never_offers_its_table() {
        let Some(edition) = Edition::all().iter().find(|edition| {
            !edition
                .input_schemes
                .contains(&msime_client_core::preferences::InputScheme::Wubi)
        }) else {
            return;
        };
        assert!(!offered_by(
            ResourcePack::Wubi,
            edition,
            &installation(DesktopPlatform::Linux)
        ));
    }

    #[test]
    fn the_method_lists_only_offered_packs() {
        let state = tempfile::tempdir().unwrap();
        let options = state.path().join("host-options.json");
        let resources = state.path().join("resources");
        std::fs::create_dir_all(&resources).unwrap();
        std::fs::write(
            &options,
            json!({"preferences_directory": state.path(), "resources": resources}).to_string(),
        )
        .unwrap();
        let answer = call_json(
            "input.resource_packs",
            json!({"state_root": state.path(), "host_options_path": options}),
        );
        assert_eq!(answer["ok"], true, "{answer}");
        let ids = listed(&answer);
        assert!(ids.contains(&"japanese".to_owned()), "{ids:?}");
        for never in [
            "local-translation",
            "offline-glosses",
            "voice-runtime",
            "rerank-model-small",
        ] {
            assert!(!ids.iter().any(|id| id == never), "{never} listed: {ids:?}");
        }
        for status in answer["value"].as_array().unwrap() {
            assert_eq!(status["state"], "missing", "{status}");
        }
    }

    #[test]
    fn the_method_checks_its_params() {
        let relative = call_json("input.resource_packs", json!({"state_root": "relative"}));
        assert_eq!(relative["error"], "dispatch_invalid_params", "{relative}");
        let state = tempfile::tempdir().unwrap();
        let unknown = call_json(
            "input.resource_packs",
            json!({"state_root": state.path(), "edition": "no-such-edition"}),
        );
        assert_eq!(unknown["error"], "dispatch_invalid_params", "{unknown}");
        let extra = call_json(
            "input.resource_packs",
            json!({"state_root": state.path(), "pack": "wubi"}),
        );
        assert_eq!(extra["error"], "dispatch_invalid_params", "{extra}");
    }
}
