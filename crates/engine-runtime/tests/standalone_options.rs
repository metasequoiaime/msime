//! 用 host-api 已录制的选项快照验证独立会话；只解析快照中的输入步骤，不从期望选项反推输入。
use msime_engine_runtime::platform::Platform;
use msime_engine_runtime::prefs::{edition::EditionTyping, typing::TypingPreferences};
use msime_engine_runtime::session::standalone::{SessionUse, StandaloneSession};
use serde_json::{json, Value};
use std::path::{Path, PathBuf};

const PINYIN: &str = "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER); INSERT INTO tbl_2_n VALUES('ni''hao','nh','本地',100),('ni''hao','nh','拟好',80); CREATE TABLE tbl_2_z(key TEXT,jp TEXT,value TEXT,weight INTEGER); INSERT INTO tbl_2_z VALUES('zheng''fu','zf','政府',100),('zheng''fu','zf','正负',80); CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER); CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER); CREATE INDEX idx_quick_parases_key_weight ON quick_parases(key,weight DESC);";
fn repository() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../..")
}
fn stage(root: &Path, read_only: bool) -> Value {
    for name in ["resources", "dictionaries", "user", "cache"] {
        std::fs::create_dir(root.join(name)).unwrap();
    }
    let resources = root.join("resources");
    for dir in [resources.clone(), root.join("dictionaries")] {
        rusqlite::Connection::open(dir.join("msime-pinyin.db"))
            .unwrap()
            .execute_batch(PINYIN)
            .unwrap();
    }
    std::fs::write(resources.join("msime-wubi.db"), b"").unwrap();
    json!({"api_version":1,"paths":{"resources":resources,"user_data":root.join("user"),"cache":root.join("cache"),"dictionaries":if read_only {resources.clone()} else {root.join("dictionaries")}},"surface":"desktop","statistics":false,"host":{"keyboard_reranker":false,"read_only_state":read_only}})
}
fn defaults() -> Value {
    serde_json::to_value(TypingPreferences::defaults(
        EditionTyping::full(),
        // 快照录制于 macOS；输入文档保留录制平台的出厂值，Linux 回放不替换文档里的选择。
        Platform::Macos,
    ))
    .unwrap()
}
fn merge(base: &mut Value, patch: &Value) {
    if let (Some(base), Some(patch)) = (base.as_object_mut(), patch.as_object()) {
        for (key, value) in patch {
            if let Some(slot) = base.get_mut(key) {
                merge(slot, value);
            } else {
                base.insert(key.clone(), value.clone());
            }
        }
    } else {
        *base = patch.clone();
    }
}
fn expected_options(section: &str) -> &str {
    section
        .split_once("options:\n")
        .unwrap()
        .1
        .split("\n## ")
        .next()
        .unwrap()
        .trim_end()
}
fn assert_options(session: &StandaloneSession, root: &Path, expected: &str, label: &str) {
    let actual = format!("{:#?}", session.input().options)
        .replace(root.to_str().unwrap(), "$ROOT")
        .replace(
            std::fs::canonicalize(root).unwrap().to_str().unwrap(),
            "$ROOT",
        );
    let difference = actual
        .lines()
        .zip(expected.lines())
        .find(|(left, right)| left != right);
    assert!(
        actual == expected,
        "{label}: first differing line {difference:?}"
    );
}
#[test]
fn released_preferences_match_every_recorded_creation_variant() {
    let fixtures = repository().join("crates/client-core/tests/fixtures/released-preferences");
    let mut count = 0;
    for entry in std::fs::read_dir(fixtures).unwrap() {
        let path = entry.unwrap().path();
        if path.extension().and_then(|x| x.to_str()) != Some("json") {
            continue;
        }
        let release = path.file_stem().unwrap().to_str().unwrap();
        let released: Value = serde_json::from_slice(&std::fs::read(&path).unwrap()).unwrap();
        for edition in EditionTyping::all() {
            let name = format!("create-{release}-{}", edition.id);
            let snapshot = std::fs::read_to_string(
                repository()
                    .join("crates/host-api/tests/golden/engine-options")
                    .join(format!("{name}.txt")),
            )
            .unwrap();
            for variant in snapshot.split("## variant ").skip(1) {
                let (header, body) = variant.split_once('\n').unwrap();
                let (variant, keys) = header.split_once(' ').unwrap();
                let keys: Value = serde_json::from_str(keys).unwrap();
                let root = tempfile::tempdir().unwrap();
                let mut document = stage(root.path(), variant == "read_only_state");
                merge(&mut document["host"], &keys);
                let mut prefs = defaults();
                merge(&mut prefs, &released["preferences"]);
                document["edition"] = json!(edition.id);
                document["preferences"] =
                    json!({"doc":{"format_version":1,"revision":0,"preferences":prefs}});
                let (session, _) = StandaloneSession::open(
                    &serde_json::to_vec(&document).unwrap(),
                    SessionUse::Input,
                )
                .unwrap();
                assert_options(
                    &session,
                    root.path(),
                    expected_options(body),
                    &format!("{name}/{variant}"),
                );
                count += 1;
            }
        }
    }
    assert_eq!(count, 216);
}

#[test]
fn host_json_rejects_unknown_fields_versions_and_ambiguous_preferences() {
    let root = tempfile::tempdir().unwrap();
    let base = stage(root.path(), false);
    for patch in [
        json!({"unknown":true}),
        json!({"api_version":2}),
        json!({"preferences":{"dir":"/synthetic","doc":{}}}),
        json!({"host":{"unknown":true}}),
    ] {
        let mut document = base.clone();
        document["preferences"] =
            json!({"doc":{"format_version":1,"revision":0,"preferences":defaults()}});
        merge(&mut document, &patch);
        assert!(
            StandaloneSession::open(&serde_json::to_vec(&document).unwrap(), SessionUse::Input)
                .is_err(),
            "{patch}"
        );
    }
}

#[test]
fn reload_rejects_stale_initial_and_conflicting_revisions() {
    let root = tempfile::tempdir().unwrap();
    let mut document = stage(root.path(), false);
    document["preferences"] =
        json!({"doc":{"format_version":1,"revision":10,"preferences":defaults()}});
    let (mut session, _) =
        StandaloneSession::open(&serde_json::to_vec(&document).unwrap(), SessionUse::Input)
            .unwrap();
    let original = format!("{:?}", session.input().options);
    for revision in [9, 10] {
        let mut prefs = defaults();
        prefs["learning"] = json!(false);
        let snapshot = serde_json::to_vec(
            &json!({"format_version":1,"revision":revision,"preferences":prefs}),
        )
        .unwrap();
        assert!(session.reload(Some(&snapshot)).is_err());
        assert_eq!(format!("{:?}", session.input().options), original);
    }
    assert!(session.reload(None).is_err());
    let mut prefs = defaults();
    prefs["learning"] = json!(false);
    let snapshot =
        serde_json::to_vec(&json!({"format_version":1,"revision":11,"preferences":prefs})).unwrap();
    session.reload(Some(&snapshot)).unwrap();
    assert!(!session.input().options.learning);
    session.reload(Some(&snapshot)).unwrap();
}

/// 这些快照包含尚未交给独立会话的宿主状态，不能宣称逐字节匹配；列表由目录清点断言，新增快照必须先明确归属。
const HOST_STATE_CASES: &[(&str, &str)] = &[
    (
        "rebuild-idle",
        "从创建起即装载测试宿主写在磁盘上的名单，后续还装载插件辅助码表、指令表和短语表；由后续 tables_set 工作包接入",
    ),
    (
        "diagnostics-idle-swap",
        "直接调用 HostSession::refresh_resource_packs；独立会话由调用方提供 resolved 路径，不执行资源包扫描",
    ),
];

fn set_leaf(document: &mut Value, path: &str, value: Option<Value>) {
    let fields: Vec<_> = path.split('.').collect();
    let mut parent = document;
    for field in &fields[..fields.len() - 1] {
        if !parent[*field].is_object() {
            parent[*field] = json!({});
        }
        parent = &mut parent[*field];
    }
    let key = fields[fields.len() - 1];
    if let Some(value) = value {
        parent[key] = value;
    } else {
        parent.as_object_mut().unwrap().remove(key);
    }
}

#[test]
fn recorded_rebuild_steps_match_the_options_after_each_patch() {
    use msime_engine_runtime::session::actions;
    let directory = repository().join("crates/host-api/tests/golden/engine-options");
    let mut files: Vec<_> = std::fs::read_dir(&directory)
        .unwrap()
        .map(|entry| entry.unwrap().path())
        .filter(|path| {
            path.extension().and_then(|x| x.to_str()) == Some("txt")
                && !path
                    .file_stem()
                    .unwrap()
                    .to_str()
                    .unwrap()
                    .starts_with("create-")
        })
        .collect();
    files.sort();
    assert_eq!(files.len(), 8);
    let mut exceptions = Vec::new();
    let mut compared = 0;
    for file in files {
        let case = file.file_stem().unwrap().to_str().unwrap();
        if let Some((_, reason)) = HOST_STATE_CASES.iter().find(|(name, _)| *name == case) {
            assert!(!reason.is_empty());
            exceptions.push(case.to_owned());
            if case != "rebuild-idle" {
                continue;
            }
        }
        let snapshot = std::fs::read_to_string(&file).unwrap();
        let mut current: Option<(tempfile::TempDir, StandaloneSession)> = None;
        let mut prefs = defaults();
        let mut plugin_state = case == "rebuild-idle";
        for (step, section) in snapshot.split("### ").skip(1).enumerate() {
            let (label, body) = section.split_once('\n').unwrap();
            if let Some(extra) = label.strip_prefix("create ") {
                let extra: Value = serde_json::from_str(extra).unwrap();
                let root = tempfile::tempdir().unwrap();
                let mut document = stage(root.path(), extra["read_only_state"] == true);
                for key in [
                    "read_only_state",
                    "korean_romaja",
                    "quick_phrase_candidates",
                ] {
                    if let Some(value) = extra.get(key) {
                        document["host"][key] = value.clone();
                    }
                }
                if let Some(model) = extra.get("sentence_model").and_then(Value::as_str) {
                    document["resolved"] = json!({"sentence_model":model.replace("$ROOT",root.path().to_str().unwrap())});
                }
                prefs = defaults();
                if case.starts_with("diagnostics-") {
                    if case != "diagnostics-create" || step != 2 {
                        std::fs::create_dir(root.path().join("state")).unwrap();
                        document["paths"]["state"] = json!(root.path().join("state"));
                    }
                    prefs["sentence_association"]["neural_desktop"] =
                        json!(case == "diagnostics-create" && step != 4);
                    if case == "diagnostics-rerank-switch-on" {
                        prefs["sentence_association"]["neural_keyboard"] = json!(false);
                    }
                    prefs["keyboard_reranker_migrated"] = json!(true);
                }
                if case == "rebuild-deferred" || case == "rebuild-idle" {
                    for name in ["msime-others.db", "msime-english.db", "msime-japanese.dat"] {
                        std::fs::write(root.path().join("resources").join(name), b"fixture")
                            .unwrap();
                    }
                }
                if case == "rebuild-idle" {
                    std::fs::create_dir(root.path().join("state")).unwrap();
                    document["paths"]["state"] = json!(root.path().join("state"));
                    let language = root.path().join("language-dictionaries");
                    std::fs::create_dir(&language).unwrap();
                    let connection =
                        rusqlite::Connection::open(language.join("msime-cantonese.db")).unwrap();
                    use msime_engine::language_dictionary::{
                        FORMAT_VERSION, METADATA_FORMAT_VERSION, SCHEMA,
                    };
                    connection.execute_batch(SCHEMA).unwrap();
                    connection
                        .execute(
                            "INSERT INTO metadata VALUES (?1,?2)",
                            (METADATA_FORMAT_VERSION, FORMAT_VERSION.to_string()),
                        )
                        .unwrap();
                    connection.execute_batch("INSERT INTO syllables VALUES ('nei'),('hou'); INSERT INTO entries VALUES ('nei hou','你好',900);").unwrap();
                    document["resolved"] = json!({"language_dictionaries":{"cantonese":language.join("msime-cantonese.db")}});
                }
                document["preferences"] =
                    json!({"doc":{"format_version":1,"revision":0,"preferences":prefs}});
                let (session, _) = StandaloneSession::open(
                    &serde_json::to_vec(&document).unwrap(),
                    SessionUse::Input,
                )
                .unwrap();
                current = Some((root, session));
            } else {
                let (_, session) = current.as_mut().unwrap();
                if label.starts_with("update_preferences ") {
                    for patch in body.lines().filter_map(|line| line.strip_prefix("patch: ")) {
                        let (key, change) = patch.split_once(": ").unwrap();
                        let (_, after) = change.split_once(" -> ").unwrap();
                        set_leaf(
                            &mut prefs,
                            key,
                            if after == "<absent>" {
                                None
                            } else {
                                Some(serde_json::from_str(after).unwrap())
                            },
                        );
                    }
                    let revision = label
                        .split_once("(revision ")
                        .unwrap()
                        .1
                        .strip_suffix(')')
                        .unwrap()
                        .parse::<u64>()
                        .unwrap();
                    let bytes = serde_json::to_vec(
                        &json!({"format_version":1,"revision":revision,"preferences":prefs}),
                    )
                    .unwrap();
                    session.reload(Some(&bytes)).unwrap();
                    if label.starts_with("update_preferences helpcode_pack ") {
                        plugin_state = true;
                    }
                } else if let Some(value) = label.strip_prefix("focus ") {
                    session.focus(value.starts_with("true")).unwrap();
                } else if let Some(value) = label.strip_prefix("set_key_grid ") {
                    session
                        .input_mut()
                        .set_key_grid(value.parse().unwrap())
                        .unwrap();
                } else if let Some(value) = label.strip_prefix("set_nine_key_mode ") {
                    session
                        .input_mut()
                        .set_nine_key_mode(value == "true")
                        .unwrap();
                } else if let Some(value) = label.strip_prefix("set_candidate_page_size ") {
                    session
                        .input_mut()
                        .set_candidate_page_size(value.parse().unwrap())
                        .unwrap();
                } else if let Some(text) = label.strip_prefix("type ") {
                    let text: String = serde_json::from_str(text).unwrap();
                    for byte in text.bytes() {
                        session
                            .dispatch(actions::character(byte, false), None)
                            .unwrap();
                    }
                } else if label.starts_with("command ") {
                    let code = label
                        .rsplit_once('(')
                        .unwrap()
                        .1
                        .strip_suffix(')')
                        .unwrap()
                        .parse::<u32>()
                        .unwrap();
                    let (action, class) = actions::command(code).unwrap();
                    session.dispatch(action, class).unwrap();
                } else {
                    panic!("unhandled recorded step {case}/{label}");
                }
            }
            let (root, session) = current.as_ref().unwrap();
            if !plugin_state {
                assert_options(
                    session,
                    root.path(),
                    expected_options(body),
                    &format!("{case}/{label}"),
                );
                compared += 1;
            }
        }
    }
    exceptions.sort();
    let mut expected: Vec<_> = HOST_STATE_CASES
        .iter()
        .map(|(name, _)| name.to_string())
        .collect();
    expected.sort();
    assert_eq!(exceptions, expected);
    assert_eq!(compared, 55, "recorded steps compared");
}

#[test]
fn feedback_effects_and_lifecycle_events_belong_to_each_session() {
    use msime_engine_runtime::session::standalone::{TypingEffect, MAX_BUFFERED_EVENTS};
    use msime_engine_runtime::{lifecycle, typing_effect};
    let root = tempfile::tempdir().unwrap();
    let mut document = stage(root.path(), false);
    document["preferences"] =
        json!({"doc":{"format_version":1,"revision":0,"preferences":defaults()}});
    let bytes = serde_json::to_vec(&document).unwrap();
    let (mut first, _) = StandaloneSession::open(&bytes, SessionUse::Input).unwrap();
    let (second, _) = StandaloneSession::open(&bytes, SessionUse::Input).unwrap();
    first.set_typing_effect(TypingEffect {
        style: 1,
        combo_counter: true,
        tier_sound: true,
    });
    assert_eq!(first.typing_effect(0) & typing_effect::ANSWER_COUNT, 1);
    assert_eq!(first.typing_effect(0) & typing_effect::ANSWER_COUNT, 2);
    assert_eq!(second.typing_effect(0) & typing_effect::ANSWER_COUNT, 0);
    first.set_lifecycle(lifecycle::FEEDBACK);
    first.focus(true).unwrap();
    assert!(!first.take_events().is_empty());
    assert!(first.take_events().is_empty());
    for _ in 0..MAX_BUFFERED_EVENTS + 10 {
        first.lifecycle_key(0);
    }
    assert!(first.take_events().len() <= MAX_BUFFERED_EVENTS);
}

#[test]
fn reload_rereads_the_preferences_directory() {
    let root = tempfile::tempdir().unwrap();
    let mut document = stage(root.path(), false);
    let directory = root.path().join("state");
    std::fs::create_dir(&directory).unwrap();
    let path = directory.join("preferences.json");
    let mut prefs = defaults();
    std::fs::write(
        &path,
        serde_json::to_vec(&json!({"format_version":1,"revision":20,"preferences":prefs})).unwrap(),
    )
    .unwrap();
    document["preferences"] = json!({"dir": directory});
    let (mut session, _) =
        StandaloneSession::open(&serde_json::to_vec(&document).unwrap(), SessionUse::Input)
            .unwrap();
    prefs["learning"] = json!(false);
    std::fs::write(
        &path,
        serde_json::to_vec(&json!({"format_version":1,"revision":21,"preferences":prefs})).unwrap(),
    )
    .unwrap();
    session.reload(None).unwrap();
    assert!(!session.input().options.learning);
    assert_eq!(session.input().requested.as_ref().unwrap().revision, 21);
}
