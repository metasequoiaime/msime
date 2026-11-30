//! macOS application methods for the per-application lists of the input page (app exceptions, Vim mode apps and the cross-commit spacing exclusions), which name applications by bundle identifier.
//!
//! - `macos.application_info {path}` -> `{bundle_identifier, display_name}`: the application the user picked. The settings app picks the `.app` with its own file picker (NSGo's `PickFiles`), because `host_macos::pick_application` must run on the AppKit main thread, which belongs to NSGo in the settings process. A path that is no application bundle (no bundle identifier) fails with `not_application`, as the Tauri `pick_application` did.
//! - `macos.application_names {bundle_identifiers}` -> `{names: {id: name}}`: the names of the installed applications among the identifiers, as the Tauri `application_names` answered, so the lists show names instead of bundle identifiers. Identifiers of applications not installed here are left out.

use crate::registry::register_desktop;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde_json::{json, Map, Value};
use std::path::Path;

/// Longest path accepted, as the settings methods accept.
const MAX_PATH_BYTES: usize = 16_384;
/// The preferences keep at most 32 rules per list; more identifiers can only come from a broken page, so they are not looked up (the Tauri command's bound).
const MAX_NAMES: usize = 64;
/// Longest identifier looked up: the preferences refuse rule identifiers over 64 bytes, so anything longer is no rule of theirs.
const MAX_IDENTIFIER_BYTES: usize = 256;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct InfoParams {
    path: String,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct NamesParams {
    bundle_identifiers: Vec<String>,
}

/// `macos.application_info {path}`: the bundle identifier and the name Finder shows of the application at an absolute path.
fn application_info(request: &Request<'_>) -> String {
    let params: InfoParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    if params.path.len() > MAX_PATH_BYTES || !Path::new(&params.path).is_absolute() {
        return msime_host_api::dispatch::invalid_params(request.method, "path must be absolute");
    }
    info_at(
        &params.path,
        msime_host_macos::bundle_identifier_at,
        msime_host_macos::display_name_at,
    )
}

/// The answer for `path`, given how to read its bundle identifier and display name: a bundle without an identifier can only be a broken package or no application at all, which no rule can name; a missing display name falls back to the identifier.
fn info_at(
    path: &str,
    bundle_identifier: impl Fn(&str) -> Option<String>,
    display_name: impl Fn(&str) -> Option<String>,
) -> String {
    let Some(identifier) = bundle_identifier(path).filter(|id| !id.trim().is_empty()) else {
        return envelope_err("not_application", Value::Null);
    };
    let name = display_name(path)
        .filter(|name| !name.trim().is_empty())
        .unwrap_or_else(|| identifier.clone());
    envelope_ok(json!({"bundle_identifier": identifier, "display_name": name}))
}

/// `macos.application_names {bundle_identifiers}`: the names of the installed applications among the identifiers.
fn application_names(request: &Request<'_>) -> String {
    let params: NamesParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    names_of(
        &params.bundle_identifiers,
        msime_host_macos::application_name,
    )
}

/// The names `lookup` finds for the identifiers, at most [`MAX_NAMES`] of them.
fn names_of(identifiers: &[String], lookup: impl Fn(&str) -> Option<String>) -> String {
    let mut names = Map::new();
    for identifier in identifiers.iter().take(MAX_NAMES) {
        if identifier.is_empty()
            || identifier.len() > MAX_IDENTIFIER_BYTES
            || names.contains_key(identifier)
        {
            continue;
        }
        if let Some(name) = lookup(identifier).filter(|name| !name.trim().is_empty()) {
            names.insert(identifier.clone(), Value::String(name));
        }
    }
    envelope_ok(json!({"names": names}))
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    register_desktop(
        Method::new(
            "macos.application_info",
            Origin::SettingsHost,
            Flags::NONE,
            application_info,
        )
        .with_args(&[Arg::new("path", Enc::Text)]),
    );
    register_desktop(
        Method::new(
            "macos.application_names",
            Origin::SettingsHost,
            Flags::NONE,
            application_names,
        )
        .with_args(&[Arg::new("bundle_identifiers", Enc::Json)]),
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).expect("envelope is JSON")
    }

    fn call(method: &str, params: Value) -> Value {
        let answer = envelope(&crate::init(
            json!({"platform": "macos"}).to_string().as_bytes(),
        ));
        assert_eq!(answer["ok"], true, "{answer}");
        envelope(&msime_host_api::dispatch::call(
            method,
            params.to_string().as_bytes(),
        ))
    }

    #[test]
    fn info_names_the_application_and_falls_back_to_its_identifier() {
        let answer = envelope(&info_at(
            "/Applications/Terminal.app",
            |_| Some("com.apple.Terminal".into()),
            |_| Some("终端".into()),
        ));
        assert_eq!(answer["value"]["bundle_identifier"], "com.apple.Terminal");
        assert_eq!(answer["value"]["display_name"], "终端");
        let unnamed = envelope(&info_at(
            "/Applications/Terminal.app",
            |_| Some("com.apple.Terminal".into()),
            |_| Some("  ".into()),
        ));
        assert_eq!(unnamed["value"]["display_name"], "com.apple.Terminal");
    }

    #[test]
    fn info_refuses_what_is_no_application() {
        for identifier in [None, Some(String::new()), Some(" ".to_owned())] {
            let answer = envelope(&info_at("/tmp/x", |_| identifier.clone(), |_| None));
            assert_eq!(answer["ok"], false);
            assert_eq!(answer["error"], "not_application");
        }
    }

    #[test]
    fn names_skip_unknown_duplicate_and_oversized_identifiers() {
        let ids: Vec<String> = [
            "com.apple.Terminal",
            "com.example.gone",
            "com.apple.Terminal",
            "",
        ]
        .into_iter()
        .map(str::to_owned)
        .chain(std::iter::once("x".repeat(MAX_IDENTIFIER_BYTES + 1)))
        .collect();
        let answer = envelope(&names_of(&ids, |id| {
            (id == "com.apple.Terminal").then(|| "终端".to_owned())
        }));
        assert_eq!(
            answer["value"]["names"],
            json!({"com.apple.Terminal": "终端"})
        );
    }

    #[test]
    fn names_look_up_at_most_the_bound() {
        let ids: Vec<String> = (0..MAX_NAMES + 10).map(|i| format!("app.{i}")).collect();
        let answer = envelope(&names_of(&ids, |id| Some(id.to_owned())));
        assert_eq!(
            answer["value"]["names"].as_object().map(Map::len),
            Some(MAX_NAMES)
        );
    }

    #[test]
    fn the_methods_answer_through_the_dispatcher() {
        let calculator = "/System/Applications/Calculator.app";
        let answer = call("macos.application_info", json!({"path": calculator}));
        assert_eq!(answer["ok"], true, "{answer}");
        assert_eq!(answer["value"]["bundle_identifier"], "com.apple.calculator");
        assert!(answer["value"]["display_name"]
            .as_str()
            .is_some_and(|name| !name.is_empty()));

        let folder = call("macos.application_info", json!({"path": "/System"}));
        assert_eq!(folder["error"], "not_application", "{folder}");

        let relative = call("macos.application_info", json!({"path": "Calculator.app"}));
        assert_eq!(relative["error"], "dispatch_invalid_params", "{relative}");

        let names = call(
            "macos.application_names",
            json!({"bundle_identifiers": ["com.apple.calculator", "com.example.not-installed-here"]}),
        );
        assert_eq!(names["ok"], true, "{names}");
        assert!(names["value"]["names"]["com.apple.calculator"].is_string());
        assert!(names["value"]["names"]
            .get("com.example.not-installed-here")
            .is_none());
    }

    #[test]
    fn the_methods_are_described_with_their_arguments() {
        let described = call("dispatch.describe", Value::Null);
        let methods = described["value"]["methods"].as_array().unwrap();
        let find = |name: &str| {
            methods
                .iter()
                .find(|method| method["name"] == name)
                .unwrap_or_else(|| panic!("{name} is described"))
                .clone()
        };
        assert_eq!(
            find("macos.application_info")["args"],
            json!([{"name": "path", "enc": "text"}])
        );
        assert_eq!(
            find("macos.application_names")["args"],
            json!([{"name": "bundle_identifiers", "enc": "json"}])
        );
    }
}
