//! 将真实宿主 golden 夹具铺成可搬运文件；Go 回放不打开 SQLite，也不自行解释词库格式。

#![allow(unsafe_code)]

#[allow(dead_code)]
#[path = "../tests/view_json_bytes/driver.rs"]
mod driver;

use serde_json::{json, Value};
use std::ffi::CStr;
use std::path::Path;

fn merge(base: &mut Value, patch: &Value) {
    match (base.as_object_mut(), patch.as_object()) {
        (Some(base), Some(patch)) => {
            for (key, value) in patch {
                match base.get_mut(key) {
                    Some(slot) if slot.is_object() && value.is_object() => merge(slot, value),
                    _ => {
                        base.insert(key.clone(), value.clone());
                    }
                }
            }
        }
        _ => *base = patch.clone(),
    }
}

fn write(path: &Path, value: &Value) {
    std::fs::write(path, serde_json::to_vec_pretty(value).unwrap()).unwrap();
}

fn main() {
    let destination = std::env::args_os()
        .nth(1)
        .expect("usage: stage_golden <empty destination>");
    let destination = Path::new(&destination);
    std::fs::create_dir_all(destination).unwrap();
    assert!(
        std::fs::read_dir(destination).unwrap().next().is_none(),
        "destination must be empty"
    );
    let destination = std::fs::canonicalize(destination).unwrap();
    let raw = msime_host_api::msime_client_default_preferences();
    assert!(!raw.is_null());
    // 字符串只在本次同步调用后读取一次，并由原 ABI 释放；默认值来自真实旧宿主。
    let mut defaults: Value = unsafe {
        let parsed = serde_json::from_slice(CStr::from_ptr(raw).to_bytes());
        msime_host_api::msime_client_string_free(raw);
        parsed.unwrap()
    };
    assert_eq!(defaults["ok"], true);
    // 原录制由 macOS full 宿主产生；显式还原它的打字配置，不能用 Linux 的 AI 出厂关替代录制前提，也不能改变 Linux 产品默认值。
    let recorded = msime_engine_runtime::prefs::typing::TypingPreferences::defaults(
        msime_engine_runtime::prefs::edition::EditionTyping::full(),
        msime_engine_runtime::platform::Platform::Macos,
    );
    for (key, value) in serde_json::to_value(recorded).unwrap().as_object().unwrap() {
        defaults["value"][key] = value.clone();
    }
    let source = Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/golden");
    let mut scenarios: Vec<_> = std::fs::read_dir(source.join("scenarios"))
        .unwrap()
        .map(|entry| entry.unwrap().path())
        .filter(|path| {
            path.extension()
                .is_some_and(|extension| extension == "json")
        })
        .collect();
    scenarios.sort();
    assert_eq!(scenarios.len(), 233);
    let mut manifest = Vec::new();
    for path in scenarios {
        let scenario: Value = serde_json::from_slice(&std::fs::read(&path).unwrap()).unwrap();
        let name = scenario["name"].as_str().unwrap();
        assert_eq!(path.file_stem().unwrap(), name);
        let root = destination.join(name);
        driver::stage(&root, &scenario);
        let mut preferences = defaults["value"].clone();
        if let Some(patch) = scenario["options"].get("preferences") {
            merge(&mut preferences, patch);
        }
        let mut host = json!({"api_version":1,"resources":"$ROOT/resources","user_data":"$ROOT/user","cache":"$ROOT/cache","dictionaries":"$ROOT/dictionaries","preferences":preferences});
        if let Some(extra) = scenario["options"]["host"].as_object() {
            for (key, value) in extra {
                host[key] = value.clone();
            }
        }
        let mut capabilities = json!({});
        for name in [
            "phrase_preedit",
            "read_only_state",
            "quick_phrase_candidates",
            "korean_romaja",
            "selection_statistics",
            "keyboard_reranker",
            "pause_rerank",
        ] {
            if let Some(value) = host.get(name) {
                capabilities[name] = value.clone();
            }
        }
        let mut input = json!({"api_version":1,"paths":{"resources":host["resources"],"user_data":host["user_data"],"cache":host["cache"],"dictionaries":host["dictionaries"]},"preferences":{"doc":{"format_version":1,"revision":0,"preferences":host["preferences"]}},"surface":scenario["surface"],"statistics":true,"host":capabilities});
        if let Some(state) = host.get("preferences_directory") {
            input["paths"]["state"] = state.clone();
        }
        let tables = host
            .get("preferences_directory")
            .and_then(Value::as_str)
            .and_then(|directory| {
                if host["preferences"]["local_modes"]["quick_phrase"] != true {
                    return None;
                }
                let enabled: Vec<String> =
                    serde_json::from_value(host["preferences"]["plugins"]["phrase_tables"].clone())
                        .unwrap();
                let directory = directory.replace("$ROOT", root.to_str().unwrap());
                let rows = msime_client_services::plugins::phrase_table::enabled_phrases(
                    &Path::new(&directory).join("plugins"),
                    None,
                    &enabled,
                );
                (!rows.is_empty()).then(|| json!({"quick_phrase_table":rows}))
            });
        let deferred = scenario["steps"]
            .as_array()
            .unwrap()
            .iter()
            .find_map(|step| {
                let op = step["op"].as_str().unwrap();
                matches!(
                    op,
                    "glide"
                        | "smart_punctuation"
                        | "set_display_page"
                        | "english_completions"
                        | "set_nine_key_filter"
                )
                .then_some(op)
            });
        write(
            &root.join("replay.json"),
            &json!({"scenario":scenario,"host":host,"input":input,"tables":tables}),
        );
        std::fs::copy(
            source.join("expected").join(format!("{name}.json")),
            root.join("expected.json"),
        )
        .unwrap();
        manifest.push(json!({"name":name,"deferred":deferred}));
    }
    write(
        &destination.join("manifest.json"),
        &json!({"format_version":1,"recording":{"platform":"macos","edition":"full"},"scenarios":manifest}),
    );
    println!("staged {} host scenarios", manifest.len());
}
