//! Extension methods for about, feedback, diagnostics and updates.
//!
//! `support.app_info` (no params) -> `{version, release_date}`: the version of the app these settings belong to, which the about page shows and sends with `update_check`, feedback and diagnostics. The NSGo settings app is versioned with the input method it configures, not on its own, so the version is the one the release workflow tags the platform with: `MSIME_VERSION` when the release script sets it while compiling (as it does for `msime-mcp`), else the platform's `platforms/<os>/version.txt`. `release_date` is `YYYY-MM-DD`, or null when the build had none, as the Tauri shell's `app_release_date` reports it: `MSIME_RELEASE_DATE` when the release script set it while compiling this crate, else the date the library that embeds the dispatcher resolved at its own build and handed over with [`set_release_date`] (msime-settings-host's build script follows the Tauri one: `MSIME_RELEASE_DATE`, then `platforms/<os>/release-date.txt`, then the HEAD commit date). The fallback lives in the embedding library rather than here because a build script watching git HEAD would rebuild this crate, and everything above it, after every commit.
//!
//! The other methods the about, feedback and maintenance pages use (`notices`, `notice_dismiss`, `update_check`, `update_pending`, `telemetry_consent`, `diagnostic_bundle`, `account`, `markdown_to_html`, `export_settings`, `import_settings`) are built-in exports in the dispatch table and need no extension.

use crate::dispatch::{envelope_ok, invalid_params, register, Flags, Method, Origin, Request};
use serde_json::{json, Value};
use std::sync::OnceLock;

/// The release date the embedding library resolved at its build; see [`set_release_date`].
static EMBEDDED_RELEASE_DATE: OnceLock<&'static str> = OnceLock::new();

/// Hand over the release date the library embedding the dispatcher resolved at its own build, which `support.app_info` reports when this crate was built without `MSIME_RELEASE_DATE`. Anything that is not `YYYY-MM-DD` (an empty string when the build found none) reports null. The first call wins.
pub fn set_release_date(date: &'static str) {
    let _ = EMBEDDED_RELEASE_DATE.set(date);
}

/// The platform's release version file, the one the release workflow tags from.
#[cfg(target_os = "macos")]
const PLATFORM_VERSION: Option<&str> =
    Some(include_str!("../../../../../platforms/macos/version.txt"));
#[cfg(target_os = "windows")]
const PLATFORM_VERSION: Option<&str> =
    Some(include_str!("../../../../../platforms/windows/version.txt"));
#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
const PLATFORM_VERSION: Option<&str> =
    Some(include_str!("../../../../../platforms/linux/version.txt"));
#[cfg(all(target_os = "linux", target_env = "ohos"))]
const PLATFORM_VERSION: Option<&str> =
    Some(include_str!("../../../../../platforms/harmony/version.txt"));
#[cfg(target_os = "ios")]
const PLATFORM_VERSION: Option<&str> =
    Some(include_str!("../../../../../platforms/ios/version.txt"));
#[cfg(target_os = "android")]
const PLATFORM_VERSION: Option<&str> =
    Some(include_str!("../../../../../platforms/android/version.txt"));
#[cfg(not(any(
    target_os = "macos",
    target_os = "windows",
    target_os = "linux",
    target_os = "ios",
    target_os = "android"
)))]
const PLATFORM_VERSION: Option<&str> = None;

/// The first non-empty of the explicit release version, the platform's version file and the crate's own version.
fn app_version(explicit: Option<&str>, platform: Option<&str>) -> String {
    [explicit, platform]
        .into_iter()
        .flatten()
        .map(str::trim)
        .find(|version| !version.is_empty())
        .unwrap_or(env!("CARGO_PKG_VERSION"))
        .to_owned()
}

/// `value` when it is a `YYYY-MM-DD` date, as the Tauri build script accepts `MSIME_RELEASE_DATE`.
fn release_date(value: Option<&str>) -> Option<String> {
    let value = value?.trim();
    let bytes = value.as_bytes();
    let digits = |range: std::ops::Range<usize>| bytes[range].iter().all(u8::is_ascii_digit);
    let shaped = bytes.len() == 10
        && bytes[4] == b'-'
        && bytes[7] == b'-'
        && digits(0..4)
        && digits(5..7)
        && digits(8..10);
    if !shaped {
        return None;
    }
    let month: u32 = value[5..7].parse().ok()?;
    let day: u32 = value[8..10].parse().ok()?;
    ((1..=12).contains(&month) && (1..=31).contains(&day)).then(|| value.to_owned())
}

/// The explicit release date when it is one, else the embedded one.
fn app_release_date(explicit: Option<&str>, embedded: Option<&str>) -> Option<String> {
    release_date(explicit).or_else(|| release_date(embedded))
}

fn app_info(request: &Request<'_>) -> String {
    match request.parse::<Value>() {
        Ok(Value::Null) => {}
        Ok(Value::Object(object)) if object.is_empty() => {}
        Ok(_) => return invalid_params(request.method, "takes no params"),
        Err(envelope) => return envelope,
    }
    envelope_ok(json!({
        "version": app_version(option_env!("MSIME_VERSION"), PLATFORM_VERSION),
        "release_date": app_release_date(
            option_env!("MSIME_RELEASE_DATE"),
            EMBEDDED_RELEASE_DATE.get().copied(),
        ),
    }))
}

/// Register this domain's extension methods.
pub(crate) fn register_all() {
    register(
        Method::new(
            "support.app_info",
            Origin::HostApiExt,
            Flags::NONE,
            app_info,
        )
        .without_params(),
    );
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dispatch::call;

    #[test]
    fn the_version_is_the_release_one_before_the_crate_one() {
        assert_eq!(app_version(Some(" 1.2.3 \n"), Some("0.9.0\n")), "1.2.3");
        assert_eq!(app_version(Some(""), Some("0.9.0\n")), "0.9.0");
        assert_eq!(app_version(None, Some(" \n")), env!("CARGO_PKG_VERSION"));
        assert_eq!(app_version(None, None), env!("CARGO_PKG_VERSION"));
    }

    #[test]
    fn a_release_date_is_a_calendar_date_or_nothing() {
        assert_eq!(
            release_date(Some("2026-10-19")),
            Some("2026-10-19".to_owned())
        );
        assert_eq!(
            release_date(Some(" 2026-10-19\n")),
            Some("2026-10-19".to_owned())
        );
        for value in [
            "2026-13-01",
            "2026-00-10",
            "2026-1-19",
            "20261019",
            "abcd-ef-gh",
            "",
        ] {
            assert_eq!(release_date(Some(value)), None, "{value}");
        }
        assert_eq!(release_date(None), None);
    }

    #[test]
    fn the_explicit_release_date_comes_before_the_embedded_one() {
        assert_eq!(
            app_release_date(Some("2026-11-01"), Some("2026-10-19")),
            Some("2026-11-01".to_owned())
        );
        assert_eq!(
            app_release_date(None, Some("2026-10-19")),
            Some("2026-10-19".to_owned())
        );
        assert_eq!(
            app_release_date(Some(""), Some("2026-10-19")),
            Some("2026-10-19".to_owned())
        );
        assert_eq!(app_release_date(None, Some("")), None);
        assert_eq!(app_release_date(None, Some("2026-1-9")), None);
        assert_eq!(app_release_date(None, None), None);
    }

    #[test]
    fn app_info_answers_the_platform_version() {
        let answer: Value = serde_json::from_str(&call("support.app_info", b"null")).unwrap();
        assert_eq!(answer["ok"], true, "{answer}");
        let version = answer["value"]["version"].as_str().unwrap();
        assert!(!version.is_empty() && version == version.trim(), "{answer}");
        if option_env!("MSIME_VERSION").is_none() {
            if let Some(platform) = PLATFORM_VERSION {
                assert_eq!(version, platform.trim());
            }
        }
        let refused: Value =
            serde_json::from_str(&call("support.app_info", br#"{"x":1}"#)).unwrap();
        assert_eq!(refused["error"], "dispatch_invalid_params", "{refused}");
    }
}
