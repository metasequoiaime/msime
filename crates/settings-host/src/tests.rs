use super::*;
use msime_client_core::preferences::PreferencesStore;

fn platform_name() -> &'static str {
    if cfg!(target_os = "macos") {
        "macos"
    } else if cfg!(target_os = "windows") {
        "windows"
    } else {
        "linux"
    }
}

fn envelope(text: &str) -> Value {
    serde_json::from_str(text).expect("envelope is JSON")
}

/// Init the way the settings app does; every test shares the same params.
fn initialized() {
    let answer = envelope(&init(
        json!({"platform": platform_name()}).to_string().as_bytes(),
    ));
    assert_eq!(answer["ok"], true, "{answer}");
}

fn call(method: &str, params: Value) -> Value {
    initialized();
    envelope(&dispatch::call(method, params.to_string().as_bytes()))
}

#[test]
fn init_refuses_what_it_cannot_serve() {
    for request in [
        json!({"platform": "ios"}),
        json!({"platform": "nowhere"}),
        json!({"platform": platform_name(), "edition": "no-such-edition"}),
        json!({"platform": platform_name(), "host_options_path": "relative/options.json"}),
        json!({"platform": platform_name(), "unknown": 1}),
        json!([]),
    ] {
        let answer = envelope(&init(request.to_string().as_bytes()));
        assert_eq!(answer["error"], "dispatch_invalid_params", "{request}");
    }
    assert_eq!(envelope(&init(b""))["error"], "dispatch_invalid_params");
}

#[test]
fn describe_after_init_names_the_settings_host_and_its_methods() {
    let described = call("dispatch.describe", Value::Null);
    let value = &described["value"];
    assert_eq!(value["settings_host"], 1);
    assert_eq!(value["platform"], platform_name());
    assert_eq!(value["abi"], 3);
    let names: Vec<&str> = value["methods"]
        .as_array()
        .unwrap()
        .iter()
        .map(|method| method["name"].as_str().unwrap())
        .collect();
    for name in [
        "settings.host_capabilities",
        "settings.host_paths",
        "settings.restored_draft",
        "settings.save_preferences",
        "settings.read_skin_stylesheet",
        "settings.validate_shuangpin_custom_profile",
        "settings.builtin_shuangpin_table",
        "settings.export_personal_vocabulary",
        "settings.oobe_status",
        "save_preferences",
        "events.poll",
    ] {
        assert!(names.contains(&name), "{name}");
    }
    let save = value["methods"]
        .as_array()
        .unwrap()
        .iter()
        .find(|method| method["name"] == "settings.save_preferences")
        .unwrap();
    assert_eq!(save["writes_preferences"], true);
    assert_eq!(save["shape"], "multi");
}

#[test]
fn capabilities_are_the_platform_s_with_what_the_process_found() {
    let answer = call(
        "settings.host_capabilities",
        json!({"platform": platform_name()}),
    );
    assert_eq!(answer["ok"], true, "{answer}");
    let value = &answer["value"];
    assert_eq!(value["platform"], platform_name());
    assert_eq!(value["arch"], std::env::consts::ARCH);
    assert_eq!(
        value["system_fonts"],
        msime_host_api::system_fonts::supported()
    );
    if cfg!(target_os = "macos") {
        assert!(value["os_version"].is_string(), "{value}");
    }
    assert_eq!(
        call("settings.host_capabilities", json!({"platform": "beos"}))["error"],
        "dispatch_invalid_params"
    );
}

#[test]
fn host_paths_need_the_host_options_document() {
    // The shared init names no HostOptions document; `default_host_paths` with one is covered beside `desktop_host_paths`. macOS then reads the standard locator under HOME instead (`macos_shell`, tested there with a synthetic HOME), which this test must not read.
    if !cfg!(target_os = "macos") {
        let answer = call("settings.host_paths", Value::Null);
        assert_eq!(answer["error"], "host_paths_unavailable", "{answer}");
        assert!(answer["detail"].is_string());
    }
    assert_eq!(
        call("settings.host_paths", json!({"x": 1}))["error"],
        "dispatch_invalid_params"
    );

    let directory = tempfile::tempdir().unwrap();
    let state = directory.path().join("state");
    let options = directory.path().join("runtime-options.json");
    std::fs::write(
        &options,
        json!({"preferences_directory": state.to_string_lossy(), "resources": directory.path().join("resources").to_string_lossy()}).to_string(),
    )
    .unwrap();
    let paths = settings::default_host_paths(&HostParams {
        platform: compiled_platform().unwrap(),
        edition: None,
        host_options_path: Some(options),
    })
    .unwrap();
    assert_eq!(paths.preferences_directory, state);
    assert_eq!(paths.state_directory, state);
    assert_eq!(
        paths.resources.as_deref(),
        Some(directory.path().join("resources").as_path())
    );
    assert!(settings::default_host_paths(&HostParams {
        platform: compiled_platform().unwrap(),
        edition: None,
        host_options_path: Some(directory.path().join("missing.json")),
    })
    .is_err());
}

#[test]
fn preferences_round_trip_through_the_settings_methods() {
    let directory = tempfile::tempdir().unwrap();
    let path = directory.path().to_str().unwrap();
    let draft = call("settings.restored_draft", json!({ "directory": path }));
    assert_eq!(draft["ok"], true, "{draft}");
    assert!(draft["value"].is_object());

    let loaded = PreferencesStore::new(directory.path()).load().unwrap();
    let snapshot = json!({
        "format_version": 1,
        "revision": loaded.revision,
        "preferences": serde_json::to_value(&loaded.preferences).unwrap(),
    });
    let saved = call(
        "settings.save_preferences",
        json!({"directory": path, "expected_revision": loaded.revision, "snapshot": snapshot}),
    );
    assert_eq!(saved["ok"], true, "{saved}");
    let revision = saved["value"]["revision"].as_u64().unwrap();
    assert!(revision > loaded.revision);
    let stale = call(
        "settings.save_preferences",
        json!({"directory": path, "expected_revision": loaded.revision, "snapshot": snapshot}),
    );
    assert_eq!(stale["ok"], false, "{stale}");

    let oobe = call("settings.oobe_status", json!({ "directory": path }));
    assert_eq!(oobe["value"]["preferences_saved"], true, "{oobe}");
    assert_eq!(oobe["value"]["onboarding_seen"], Value::Null);
    assert_eq!(
        call("settings.restored_draft", json!({"directory": "relative"}))["error"],
        "dispatch_invalid_params"
    );
}

#[test]
fn shuangpin_tables_come_from_the_engine() {
    let table = call(
        "settings.builtin_shuangpin_table",
        json!({"name": "xiaohe"}),
    );
    assert!(table["value"].is_object(), "{table}");
    assert_eq!(
        call(
            "settings.builtin_shuangpin_table",
            json!({"name": "custom"})
        ),
        json!({"ok": true, "value": null})
    );
    let problem = call(
        "settings.validate_shuangpin_custom_profile",
        json!({ "profile": table["value"] }),
    );
    assert_eq!(
        problem,
        json!({"ok": true, "value": null}),
        "a built-in table is usable"
    );
    assert_eq!(
        call("settings.builtin_shuangpin_table", json!({"name": "nope"}))["error"],
        "dispatch_invalid_params"
    );
}

#[test]
fn vocabulary_and_skins_read_from_the_given_directory() {
    let directory = tempfile::tempdir().unwrap();
    let path = directory.path().to_str().unwrap();
    assert_eq!(
        call(
            "settings.export_personal_vocabulary",
            json!({ "directory": path })
        ),
        json!({"ok": true, "value": null})
    );
    assert_eq!(
        call(
            "settings.read_skin_stylesheet",
            json!({"directory": path, "id": "missing", "relative": "style.css"})
        ),
        json!({"ok": false, "error": "storage"})
    );
}

#[test]
fn the_c_entry_points_forward_to_the_dispatcher() {
    assert_eq!(msime_settings_host_abi(), 1);
    let request = json!({ "platform": platform_name() }).to_string();
    let read = |raw: *mut c_char| -> Value {
        assert!(!raw.is_null());
        // SAFETY: a non-null result of this library, released once below.
        let text = unsafe { std::ffi::CStr::from_ptr(raw) }
            .to_str()
            .unwrap()
            .to_owned();
        // SAFETY: the pointer came from this library.
        unsafe { msime_settings_host_string_free(raw) };
        envelope(&text)
    };
    // SAFETY: the buffer outlives the call and the length matches it.
    let initialized = read(unsafe { msime_settings_host_init(request.as_ptr(), request.len()) });
    assert_eq!(initialized["value"]["settings_host"], 1);
    // SAFETY: as above.
    let refused = read(unsafe { msime_settings_host_init(std::ptr::null(), 4) });
    assert_eq!(refused["error"], "dispatch_invalid_params");
    let method = b"settings.builtin_shuangpin_table";
    let params = br#"{"name":"custom"}"#;
    // SAFETY: as above.
    let answer = read(unsafe {
        msime_settings_host_call(method.as_ptr(), method.len(), params.as_ptr(), params.len())
    });
    assert_eq!(answer, json!({"ok": true, "value": null}));
    // SAFETY: null is accepted.
    unsafe { msime_settings_host_string_free(std::ptr::null_mut()) };
}

#[test]
fn app_info_reports_the_release_date_the_build_resolved() {
    let answer = call("support.app_info", Value::Null);
    assert_eq!(answer["ok"], true, "{answer}");
    // build.rs takes MSIME_RELEASE_DATE first, as host-api does, so with or without it the answer is what the build script baked; the empty string means it found none.
    let baked = env!("MSIME_APP_RELEASE_DATE");
    let expected = if baked.is_empty() {
        Value::Null
    } else {
        json!(baked)
    };
    assert_eq!(answer["value"]["release_date"], expected, "{answer}");
}
