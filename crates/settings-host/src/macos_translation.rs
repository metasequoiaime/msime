//! macOS translation methods (`macos.*`): the system's on-device translation languages the 标点与翻译 page reports and the System Settings pane that downloads them.
//!
//! - `macos.on_device_translation_languages` → the target codes (`en`, `ja`, …) whose Simplified Chinese pair the input method found downloadable but not yet downloaded, so its on-device glosses of whole phrases stay empty until the user downloads them. The input method's Swift backend records them in its defaults domain under `MSIMEOnDeviceTranslationDownloadableLanguages`, as the Tauri `on_device_translation_downloadable_languages` command read them; a missing key is none.
//! - `macos.open_translation_language_settings` → null: opens 系统设置 > 通用 > 语言与地区, where translation languages are downloaded (System Settings has no URL for the sheet itself). Fails with `unavailable` when System Settings does not open.

use crate::registry::register_desktop;
use msime_client_core::edition::Edition;
use msime_host_api::dispatch::{envelope_err, envelope_ok, Flags, Method, Origin, Request};
use serde_json::{json, Value};
use std::io::Read;
use std::path::Path;

/// The defaults key the input method writes the downloadable pairs under.
const DOWNLOADABLE_DEFAULTS_KEY: &str = "MSIMEOnDeviceTranslationDownloadableLanguages";

/// The System Settings pane of 语言与地区.
const LANGUAGE_SETTINGS_URL: &str =
    "x-apple.systempreferences:com.apple.Localization-Settings.extension";

/// Largest HostOptions document read, as the other macOS modules read it.
const MAX_HOST_OPTIONS_BYTES: u64 = 1024 * 1024;

/// The edition the settings speak for (the one init named, else the HostOptions document's, else full), whose input method owns the defaults domain.
fn edition() -> &'static Edition {
    let params = crate::host_params();
    if let Some(edition) = params.as_ref().and_then(|params| params.edition) {
        return edition;
    }
    params
        .and_then(|params| params.host_options_path)
        .and_then(|path| read_host_options(&path))
        .and_then(|document| Edition::of_host_options(&document))
        .unwrap_or_else(Edition::full)
}

fn read_host_options(path: &Path) -> Option<Value> {
    let mut text = Vec::new();
    std::fs::File::open(path)
        .ok()?
        .take(MAX_HOST_OPTIONS_BYTES)
        .read_to_end(&mut text)
        .ok()?;
    serde_json::from_slice(&text).ok()
}

/// The choosable target languages in the defaults value, in order and once each: anything else in it is not the settings page's to report.
fn parse_downloadable(value: &str) -> Vec<String> {
    let mut codes: Vec<String> = Vec::with_capacity(7);
    for code in value.trim().split(',').map(str::trim) {
        if code != "zh"
            && msime_client_core::translation::is_supported_translation_language(code)
            && !codes.iter().any(|known| known == code)
        {
            codes.push(code.to_owned());
        }
    }
    codes
}

fn on_device_translation_languages(_request: &Request<'_>) -> String {
    let Some(identity) = edition().macos() else {
        return envelope_err("unavailable", Value::Null);
    };
    let output = match std::process::Command::new("defaults")
        .args([
            "read",
            identity.input_method_bundle_id.as_str(),
            DOWNLOADABLE_DEFAULTS_KEY,
        ])
        .stdin(std::process::Stdio::null())
        .stderr(std::process::Stdio::null())
        .output()
    {
        Ok(output) => output,
        Err(_) => return envelope_err("unavailable", Value::Null),
    };
    // The key is removed once every pair it listed is downloaded, and never written before the input method first asks.
    if !output.status.success() {
        return envelope_ok(json!([]));
    }
    envelope_ok(json!(parse_downloadable(&String::from_utf8_lossy(
        &output.stdout
    ))))
}

fn open_translation_language_settings(_request: &Request<'_>) -> String {
    match std::process::Command::new("open")
        .arg(LANGUAGE_SETTINGS_URL)
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::null())
        .stderr(std::process::Stdio::null())
        .status()
    {
        Ok(status) if status.success() => envelope_ok(Value::Null),
        _ => envelope_err("unavailable", Value::Null),
    }
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    register_desktop(
        Method::new(
            "macos.on_device_translation_languages",
            Origin::SettingsHost,
            Flags::NONE,
            on_device_translation_languages,
        )
        .without_params(),
    );
    register_desktop(
        Method::new(
            "macos.open_translation_language_settings",
            Origin::SettingsHost,
            Flags::NONE,
            open_translation_language_settings,
        )
        .without_params(),
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reports_only_choosable_targets_once() {
        // `defaults read` prints a string value followed by a newline.
        assert_eq!(parse_downloadable("en,ja\n"), ["en", "ja"]);
        assert_eq!(parse_downloadable(" en , en ,zh-Hant,,xx,zh\n"), ["en"]);
        assert!(parse_downloadable("").is_empty());
    }

    #[test]
    fn registers_both_methods_without_params() {
        let init: Value = serde_json::from_str(&crate::init(br#"{"platform":"macos"}"#)).unwrap();
        assert_eq!(init["ok"], true, "{init}");
        let described: Value = serde_json::from_str(&msime_host_api::dispatch::call(
            "dispatch.describe",
            b"null",
        ))
        .unwrap();
        let methods = described["value"]["methods"].as_array().unwrap();
        for name in [
            "macos.on_device_translation_languages",
            "macos.open_translation_language_settings",
        ] {
            let method = methods
                .iter()
                .find(|method| method["name"] == name)
                .unwrap_or_else(|| panic!("{name} is not described"));
            assert_eq!(method["shape"], "void", "{name}");
            assert_eq!(method["job"], "never", "{name}");
        }
    }
}
