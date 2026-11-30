//! 从真实 RustHost 插件文件刷新路径录制 G5 对照视图；正常运行严格比较提交的录制。
#![allow(unsafe_code)]

use msime_client_core::preferences::{DefaultImeMode, InputScheme, Preferences};
use msime_host_api as host;
use serde_json::{json, Value};
use std::ffi::{c_char, CStr};
use std::path::Path;

fn take(raw: *mut c_char) -> Value {
    assert!(!raw.is_null());
    let value = unsafe { serde_json::from_slice(CStr::from_ptr(raw).to_bytes()) }.unwrap();
    unsafe { host::msime_client_string_free(raw) };
    value
}
fn normalize(value: &mut Value) {
    match value {
        Value::Object(fields) => {
            for (key, value) in fields {
                if (key == "session" || key == "session_id") && value.is_u64() {
                    *value = json!(0);
                } else {
                    normalize(value);
                }
            }
        }
        Value::Array(values) => values.iter_mut().for_each(normalize),
        _ => {}
    }
}
fn plugin(root: &Path, kind: &str, body: &str) {
    let path = root.join("state/plugins").join(kind).join("synthetic");
    std::fs::create_dir_all(&path).unwrap();
    std::fs::write(path.join("plugin.toml"), format!("schema_version = 1\nkind = \"{kind}\"\nid = \"synthetic\"\nname = \"合成插件\"\nversion = \"1\"\nlicense = \"CC0-1.0\"\n{body}")).unwrap();
}
fn install(root: &Path) {
    plugin(
        root,
        "command_table",
        "[[commands]]\ntrigger = \"sig\"\ntitle = \"签名\"\ntemplate = \"合成签名\"\n",
    );
    plugin(
        root,
        "phrase_table",
        "[[phrases]]\nkey = \"dh\"\ntext = \"合成电话\"\n",
    );
    plugin(root, "helpcode", "[helpcode]\ntable = \"table.txt\"\n");
    std::fs::write(
        root.join("state/plugins/helpcode/synthetic/table.txt"),
        "你=ab\n好=cd\n",
    )
    .unwrap();
    let entries = [msime_client_services::plugins::mentions::MentionEntry {
        text: "合成联系人".into(),
        key: "he'cheng".into(),
        phone: String::new(),
    }];
    msime_client_services::plugins::mentions::MentionStore::new(root.join("state/plugins"))
        .save(&entries)
        .unwrap();
}
fn tables() -> Value {
    json!({"command_table":[{"trigger":"sig","title":"签名","template":"合成签名"}],"mention_entries":[{"text":"合成联系人","key":"he'cheng","phone":""}],"quick_phrase_table":[{"key":"dh","text":"合成电话"}],"helpcode_table":{"你":"ab","好":"cd"}})
}

#[test]
fn plugin_tables_match_the_recorded_rust_host_views() {
    let directory = tempfile::tempdir().unwrap();
    let root = directory.path();
    for name in ["resources", "dictionaries", "user", "cache", "state"] {
        std::fs::create_dir(root.join(name)).unwrap();
    }
    for name in ["resources", "dictionaries"] {
        for (database, sql) in [
            (
                "msime-pinyin.db",
                include_str!("../../engine-capi/tests/fixture/msime-pinyin.sql"),
            ),
            (
                "msime-english.db",
                include_str!("../../engine-capi/tests/fixture/msime-english.sql"),
            ),
        ] {
            rusqlite::Connection::open(root.join(name).join(database))
                .unwrap()
                .execute_batch(sql)
                .unwrap();
        }
    }
    let output = std::env::var_os("MSIME_TABLES_FIXTURE_OUT");
    let fixture_path = Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("../engine-capi/tests/fixtures/tables/plugin_tables.json");
    let expected: Option<Value> = output
        .is_none()
        .then(|| serde_json::from_slice(&std::fs::read(&fixture_path).unwrap()).unwrap());
    let preferences = expected
        .as_ref()
        .map(|fixture| fixture["preferences"].clone())
        .unwrap_or_else(|| {
            let mut preferences = Preferences {
                default_ime_mode: DefaultImeMode::Chinese,
                scheme: InputScheme::Quanpin,
                ..Preferences::default()
            };
            preferences.local_modes.command = true;
            preferences.local_modes.mention = true;
            preferences.local_modes.quick_phrase = true;
            preferences.quanpin_helpcode.show_in_candidate_window = true;
            preferences.plugins.command_tables = vec!["synthetic".into()];
            preferences.plugins.phrase_tables = vec!["synthetic".into()];
            preferences.plugins.helpcode_pack_quanpin = "synthetic".into();
            serde_json::to_value(preferences).unwrap()
        });
    let options = json!({"api_version":1,"resources":root.join("resources"),"dictionaries":root.join("dictionaries"),"user_data":root.join("user"),"cache":root.join("cache"),"preferences_directory":root.join("state"),"preferences":preferences,"keyboard_reranker":false});
    let text = options.to_string();
    let created = take(unsafe { host::msime_client_create(text.as_ptr(), text.len()) });
    assert_eq!(created["ok"], true, "{created}");
    let handle = created["value"]["session"].as_u64().unwrap();
    // 会话先创建、文件后安装，强制真实 focus 刷新四张表；C ABI 对照也从空表起步，代次无需归一化。
    install(root);
    let mut steps = Vec::new();
    let mut record = |op: Value, response: Value| {
        assert_eq!(response["ok"], true, "{response}");
        let view = take(host::msime_client_view(handle));
        assert_eq!(view["ok"], true, "{view}");
        let mut view = view["value"].clone();
        normalize(&mut view);
        match op["text"].as_str() {
            Some("/sig") => assert_eq!(view["candidates"][0]["text"], "合成签名"),
            Some("@hc") => assert_eq!(view["candidates"][0]["text"], "合成联系人"),
            Some("Kdh") => assert_eq!(view["candidates"][0]["text"], "合成电话"),
            Some("nihao") => {
                let candidates = view["candidates"].as_array().unwrap();
                assert!(candidates.iter().any(
                    |candidate| candidate["text"] == "你" && candidate["annotation"] == "(AB)"
                ));
                assert!(candidates
                    .iter()
                    .any(|candidate| candidate["text"] == "你好"
                        && candidate["annotation"] == "(AC)"));
            }
            _ => {}
        }
        steps.push(json!({"operation":op,"view":view}));
    };
    record(
        json!({"focus":true}),
        take(host::msime_client_focus(handle, true)),
    );
    for keys in [b"/sig".as_slice(), b"@hc", b"Kdh", b"nihao"] {
        let mut response = Value::Null;
        for &byte in keys {
            response = take(host::msime_client_character(
                handle,
                byte,
                byte.is_ascii_uppercase(),
            ));
            assert_eq!(response["ok"], true, "{response}");
        }
        // 完整触发词后记录视图，不把裸 `/` 的内建日期/时间候选录成随墙钟变化的 G5 预期。
        record(json!({"text":std::str::from_utf8(keys).unwrap()}), response);
        record(
            json!({"command":3}),
            take(host::msime_client_command(handle, 3)),
        );
    }
    assert_eq!(take(host::msime_client_destroy(handle))["ok"], true);
    let actual = json!({"version":1,"preferences":preferences,"tables":tables(),"steps":steps});
    if let Some(output) = output {
        std::fs::create_dir_all(&output).unwrap();
        std::fs::write(
            Path::new(&output).join("plugin_tables.json"),
            serde_json::to_vec_pretty(&actual).unwrap(),
        )
        .unwrap();
    } else {
        assert_eq!(Some(actual), expected);
    }
}
