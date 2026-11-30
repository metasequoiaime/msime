//! host-api 与 engine-runtime 之间的偏好边界：engine-runtime 只认打字子集 [`TypingPreferences`] 和版本的打字子集 [`EditionTyping`]，host-api 在调用它的地方把 client-core 的 `Preferences` 和 `Edition` 转过去。
//!
//! 转换走 typing-fields.json 生成的 `typing_preferences_from!`：打字子集里的字段在 `Preferences` 里缺了或换了类型，这里就编译不过。

use msime_client_core::edition::Edition;
use msime_client_core::preferences::Preferences;
use msime_engine_runtime::prefs::edition::EditionTyping;
use msime_engine_runtime::prefs::typing::TypingPreferences;

/// `preferences` 的打字子集。
// The per-key code that moves into engine-runtime (P1C-18 onward) is the first caller outside the tests.
#[cfg_attr(not(test), allow(dead_code))]
pub(crate) fn typing_preferences(preferences: &Preferences) -> TypingPreferences {
    msime_engine_runtime::typing_preferences_from!(preferences)
}

/// `edition` 在 engine-runtime 里的打字子集：两边读的是同一份 `shared/contracts/editions.json`，按 id 对上。
#[cfg_attr(not(test), allow(dead_code))]
pub(crate) fn edition_typing(edition: &Edition) -> &'static EditionTyping {
    EditionTyping::by_id(&edition.id)
        .expect("engine-runtime embeds the same editions.json as client-core")
}

#[cfg(test)]
mod tests {
    use super::*;
    use msime_client_core::host_surface::offered_input_schemes;
    use msime_client_core::preferences::{
        InputScheme, PreferencesStore, TouchKeyboardScheme, TouchKeyboardSchemePreferences,
    };
    use msime_engine_runtime::platform::compiled_platform;
    use msime_engine_runtime::prefs::types::TouchSchemeOffers;
    use msime_engine_runtime::prefs::typing::{TYPING_FIELDS_JSON, TYPING_FIELD_KEYS};
    use serde_json::{json, Map, Value};
    use std::collections::BTreeSet;
    use std::path::{Path, PathBuf};

    fn repository() -> PathBuf {
        Path::new(env!("CARGO_MANIFEST_DIR")).join("../..")
    }

    fn typing_value(preferences: &Preferences) -> Map<String, Value> {
        match serde_json::to_value(typing_preferences(preferences)).unwrap() {
            Value::Object(object) => object,
            other => panic!("TypingPreferences serialized as {other}"),
        }
    }

    /// The released preference documents (`crates/client-core/tests/fixtures/released-preferences`), by file stem.
    fn released_documents() -> Vec<(String, Vec<u8>)> {
        let directory = repository().join("crates/client-core/tests/fixtures/released-preferences");
        let mut documents: Vec<(String, Vec<u8>)> = std::fs::read_dir(&directory)
            .unwrap_or_else(|error| panic!("{}: {error}", directory.display()))
            .map(|entry| entry.unwrap().path())
            .filter(|path| {
                path.extension()
                    .is_some_and(|extension| extension == "json")
            })
            .map(|path| {
                (
                    path.file_stem().unwrap().to_str().unwrap().to_owned(),
                    std::fs::read(&path).unwrap(),
                )
            })
            .collect();
        documents.sort_by(|left, right| left.0.cmp(&right.0));
        assert_eq!(documents.len(), 6, "{}", directory.display());
        documents
    }

    /// 每份已发布的偏好文档在每个版本下经 `PreferencesStore::load` 读入后，打字子集的 JSON 就是 `Preferences` 的 JSON 投影到这些键上的结果。`Preferences` 按 `skip_serializing_if` 不写出的键取它的出厂值，也就是 `Preferences::default()` 的打字子集里的那个值。
    #[test]
    fn released_documents_project_onto_the_typing_keys() {
        let factory = typing_value(&Preferences::default());
        for (release, document) in released_documents() {
            for edition in Edition::all() {
                let directory = tempfile::tempdir().unwrap();
                std::fs::write(directory.path().join("preferences.json"), &document).unwrap();
                let preferences = PreferencesStore::for_edition(directory.path(), edition)
                    .load()
                    .unwrap_or_else(|error| panic!("{release} under {}: {error}", edition.id))
                    .preferences;
                let full = match serde_json::to_value(&preferences).unwrap() {
                    Value::Object(object) => object,
                    other => panic!("Preferences serialized as {other}"),
                };
                let typing = typing_value(&preferences);
                assert_eq!(
                    typing.keys().map(String::as_str).collect::<BTreeSet<_>>(),
                    TYPING_FIELD_KEYS.into_iter().collect::<BTreeSet<_>>(),
                    "{release} under {}",
                    edition.id
                );
                for key in TYPING_FIELD_KEYS {
                    let expected = full.get(key).unwrap_or(&factory[key]);
                    assert_eq!(
                        &typing[key], expected,
                        "{release} under {}: {key}",
                        edition.id
                    );
                }
            }
        }
    }

    /// The factory values typing-fields.json gives each edition on the platform the tests run on are those of `Preferences::for_edition`.
    #[test]
    fn defaults_are_the_edition_defaults_of_preferences() {
        let platform = compiled_platform();
        for edition in Edition::all() {
            assert_eq!(
                TypingPreferences::defaults(edition_typing(edition), platform),
                typing_preferences(&Preferences::for_edition(edition)),
                "{} on {platform:?}",
                edition.id
            );
        }
        assert_eq!(
            typing_preferences(&Preferences::for_edition(Edition::full())),
            typing_preferences(&Preferences::default())
        );
    }

    /// The edition subset in engine-runtime answers every question the way client-core's `Edition` does.
    #[test]
    fn edition_typing_agrees_with_the_client_core_edition() {
        assert_eq!(
            EditionTyping::all()
                .iter()
                .map(|edition| edition.id.as_str())
                .collect::<Vec<_>>(),
            Edition::all()
                .iter()
                .map(|edition| edition.id.as_str())
                .collect::<Vec<_>>()
        );
        assert_eq!(EditionTyping::full().id, Edition::full().id);
        for edition in Edition::all() {
            let typing = edition_typing(edition);
            assert_eq!(typing.id, edition.id);
            assert_eq!(
                typing.input_schemes, edition.input_schemes,
                "{}",
                edition.id
            );
            assert_eq!(
                typing.default_scheme, edition.default_scheme,
                "{}",
                edition.id
            );
            assert_eq!(
                typing.preference_defaults.wubi_mixed_pinyin,
                edition.preference_defaults.wubi_mixed_pinyin,
                "{}",
                edition.id
            );
            let features = edition.features;
            assert_eq!(
                (
                    typing.features.temporary_japanese,
                    typing.features.neural_keyboard,
                    typing.features.offline_glosses,
                    typing.features.handwriting,
                ),
                (
                    features.temporary_japanese,
                    features.neural_keyboard,
                    features.offline_glosses,
                    features.handwriting,
                ),
                "{}",
                edition.id
            );
            assert_eq!(
                typing.offered_input_schemes(),
                offered_input_schemes(edition),
                "{}",
                edition.id
            );
            for scheme in [
                InputScheme::Quanpin,
                InputScheme::Shuangpin,
                InputScheme::Wubi,
                InputScheme::Japanese,
                InputScheme::Korean,
                InputScheme::Cantonese,
                InputScheme::Zhuyin,
                InputScheme::Vietnamese,
                InputScheme::Tibetan,
                InputScheme::Stroke,
            ] {
                assert_eq!(
                    typing.offers(scheme),
                    edition.offers(scheme),
                    "{} {scheme:?}",
                    edition.id
                );
            }
            for scheme in TouchKeyboardScheme::ALL {
                assert_eq!(
                    TouchSchemeOffers::offers_touch_scheme(typing, scheme),
                    edition.offers_touch_scheme(scheme),
                    "{} {scheme:?}",
                    edition.id
                );
            }
            assert_eq!(
                TouchSchemeOffers::input_scheme_count(typing),
                TouchSchemeOffers::input_scheme_count(edition)
            );
            assert_eq!(
                TouchKeyboardSchemePreferences::for_edition(typing),
                TouchKeyboardSchemePreferences::for_edition(edition),
                "{}",
                edition.id
            );
            assert_eq!(
                TouchKeyboardSchemePreferences::legacy_for_edition(typing),
                TouchKeyboardSchemePreferences::legacy_for_edition(edition),
                "{}",
                edition.id
            );
        }
    }

    /// The defaults in typing-fields.json come from Rust. On every platform the tests run on: the value an entry resolves to for full is that of `Preferences::default()`, and `by_edition` names exactly the editions whose `Preferences::for_edition` value differs from it, with that value. `default.default` is recorded on macOS, so there every entry without a macOS `by_platform` value has exactly that value.
    ///
    /// With `MSIME_TYPING_FIELDS_DEFAULTS_OUT=<file>` (a relative path is taken from the repository root) the test also writes what Rust gives on this platform: `{platform, default, by_edition}`, every key of every edition. That is how the values in typing-fields.json are produced; see its README.
    #[test]
    fn typing_fields_defaults_match_rust() {
        let platform = compiled_platform();
        let factory = typing_value(&Preferences::default());
        let editions: Vec<(&str, Map<String, Value>)> = Edition::all()
            .iter()
            .map(|edition| {
                (
                    edition.id.as_str(),
                    typing_value(&Preferences::for_edition(edition)),
                )
            })
            .collect();
        if let Some(out) = std::env::var_os("MSIME_TYPING_FIELDS_DEFAULTS_OUT") {
            let out = PathBuf::from(out);
            let out = if out.is_absolute() {
                out
            } else {
                repository().join(out)
            };
            let generated = json!({
                "platform": platform,
                "default": factory,
                "by_edition": editions
                    .iter()
                    .map(|(id, values)| ((*id).to_owned(), Value::Object(values.clone())))
                    .collect::<Map<String, Value>>(),
            });
            std::fs::write(&out, serde_json::to_vec_pretty(&generated).unwrap())
                .unwrap_or_else(|error| panic!("{}: {error}", out.display()));
        }
        let document: Value = serde_json::from_str(TYPING_FIELDS_JSON).unwrap();
        for field in document["fields"].as_array().unwrap() {
            let key = field["key"].as_str().unwrap();
            let default = &field["default"];
            let on_platform = default
                .get("by_platform")
                .and_then(|values| values.get(platform.as_str()));
            assert_eq!(
                on_platform.unwrap_or(&default["default"]),
                &factory[key],
                "{key} on {platform:?}"
            );
            for (edition, values) in &editions {
                let recorded = default
                    .get("by_edition")
                    .and_then(|values| values.get(*edition));
                if values[key] == factory[key] {
                    assert_eq!(
                        recorded, None,
                        "{key}: by_edition names {edition}, whose value is the factory value"
                    );
                } else {
                    assert_eq!(recorded, Some(&values[key]), "{key} for {edition}");
                }
            }
        }
    }
}
