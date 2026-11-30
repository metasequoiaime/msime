//! Extension methods for candidate and keyboard skins.
//!
//! `skin.catalog {preferences_directory}` lists the candidate skins installed for a preferences directory. Every host keeps them in the `skins` folder of its preferences directory (the Tauri shell's `SkinDirectoryState`, iOS `ExternalCandidateSkin.defaultRoot`, Android `CandidateSkinResolver`), and the answer names that folder as `directory`, the root the settings pages then pass to `skin_resource`, `skin_delete`, `skin_import`, `skin_toolbar_stylesheet` and `resolve_theme`. So the rule lives here once and no page derives a skin path of its own.

use crate::dispatch::{
    envelope_err, envelope_ok, invalid_params, register, Arg, Enc, Flags, Method, Origin, Request,
};
use serde::Deserialize;
use serde_json::Value;
use std::path::Path;

/// The folder of a preferences directory that holds the installed candidate skins.
pub(crate) const SKINS_FOLDER: &str = "skins";

/// The longest preferences directory accepted, the bound `msime_client_skin_catalog` puts on its root.
const MAX_DIRECTORY_BYTES: usize = 16 * 1024;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct CatalogParams {
    preferences_directory: String,
}

/// `skin.catalog`: `{directory, packages, issues}`, the scan `msime_client_skin_catalog` makes of `<preferences_directory>/skins` with the root it scanned. A missing or unreadable root is an empty catalog, as the export answers; a relative or oversized preferences directory is refused.
fn catalog(request: &Request<'_>) -> String {
    let params: CatalogParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    if params.preferences_directory.len() > MAX_DIRECTORY_BYTES {
        return invalid_params(request.method, "preferences_directory is too long");
    }
    let preferences = Path::new(&params.preferences_directory);
    if !preferences.is_absolute() {
        return invalid_params(request.method, "preferences_directory must be absolute");
    }
    let root = preferences.join(SKINS_FOLDER);
    let Some(directory) = root.to_str().map(str::to_owned) else {
        return invalid_params(request.method, "preferences_directory is not UTF-8");
    };
    match serde_json::to_value(msime_client_services::skin::catalog::scan(&root)) {
        Ok(Value::Object(mut answer)) => {
            answer.insert("directory".into(), Value::String(directory));
            envelope_ok(Value::Object(answer))
        }
        _ => envelope_err("storage", Value::Null),
    }
}

/// Register this domain's extension methods.
pub(crate) fn register_all() {
    register(
        Method::new("skin.catalog", Origin::HostApiExt, Flags::NONE, catalog)
            .with_args(&[Arg::new("preferences_directory", Enc::Text)]),
    );
}

#[cfg(test)]
mod tests {
    use crate::dispatch::call;
    use serde_json::{json, Value};

    fn catalog(params: Value) -> Value {
        serde_json::from_str(&call("skin.catalog", params.to_string().as_bytes()))
            .expect("envelope is JSON")
    }

    const MANIFEST: &str = "schema_version = 1\nid = 'sample'\nname = 'Sample'\nversion = '1.0'\n\
        base = 'night'\n[supports]\nlayouts = ['vertical']\nthemes = ['dark']\n\
        [candidate_window]\nmin_width_dip = 10\n[candidate_window.decoration]\n\
        top_inset_dip = 0\nwidth_dip = 0\n";

    #[test]
    fn lists_the_skins_folder_of_the_preferences_directory_and_names_it() {
        let state = tempfile::tempdir().unwrap();
        let root = state.path().join("skins");
        let preferences = state.path().to_str().unwrap();
        // No skins folder yet: an empty catalog that still names where skins go.
        let empty = catalog(json!({"preferences_directory": preferences}));
        assert_eq!(empty["ok"], true, "{empty}");
        assert_eq!(empty["value"]["directory"], root.to_str().unwrap());
        assert_eq!(empty["value"]["packages"], json!([]));
        assert_eq!(empty["value"]["issues"], json!([]));

        std::fs::create_dir_all(root.join("sample")).unwrap();
        std::fs::write(root.join("sample/skin.toml"), MANIFEST).unwrap();
        std::fs::create_dir_all(root.join("broken")).unwrap();
        std::fs::write(root.join("broken/skin.toml"), "not a manifest").unwrap();
        let listed = catalog(json!({"preferences_directory": preferences}));
        assert_eq!(listed["ok"], true, "{listed}");
        assert_eq!(listed["value"]["packages"][0]["id"], "sample");
        assert_eq!(listed["value"]["packages"][0]["base"], "night");
        assert_eq!(listed["value"]["issues"][0]["folder"], "broken");
        // The same scan the export makes, plus the root.
        let mut scanned =
            serde_json::to_value(msime_client_services::skin::catalog::scan(&root)).unwrap();
        scanned["directory"] = json!(root.to_str().unwrap());
        assert_eq!(listed["value"], scanned);
    }

    #[test]
    fn refuses_a_relative_or_malformed_preferences_directory() {
        for params in [
            json!({"preferences_directory": "relative/prefs"}),
            json!({"preferences_directory": 7}),
            json!({}),
            json!({"preferences_directory": "/prefs", "extra": true}),
            json!({"preferences_directory": format!("/{}", "a".repeat(16 * 1024))}),
        ] {
            let answer = catalog(params.clone());
            assert_eq!(answer["ok"], false, "{params} -> {answer}");
            assert_eq!(answer["error"], "dispatch_invalid_params", "{params}");
            assert_eq!(answer["method"], "skin.catalog");
        }
    }

    #[test]
    fn is_described_as_one_text_argument_that_never_runs_as_a_job() {
        let described: Value =
            serde_json::from_str(&call("dispatch.describe", b"null")).expect("envelope");
        let method = described["value"]["methods"]
            .as_array()
            .unwrap()
            .iter()
            .find(|method| method["name"] == "skin.catalog")
            .cloned()
            .expect("skin.catalog is described");
        assert_eq!(method["shape"], "multi");
        assert_eq!(
            method["args"],
            json!([{"name": "preferences_directory", "enc": "text"}])
        );
        assert_eq!(method["job"], "never");
        assert_eq!(method["store"], false);
        assert_eq!(method["writes_preferences"], false);
    }
}
