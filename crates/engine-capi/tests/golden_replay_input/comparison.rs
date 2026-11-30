//! G1 独立比较入口；Core 与旧 v1 的比较器保持原样。

use super::*;

pub(super) fn compare(name: &str, expected: &Value, actual: &Value) -> Vec<String> {
    let mut differences = Vec::new();
    diff_values(
        "",
        expected,
        actual,
        DiffOptions::default(),
        &mut differences,
    );
    if boundaries::G1_EXCEPTIONS
        .iter()
        .any(|(reviewed, _)| *reviewed == name)
    {
        // 通用 diff 在长度不同处只打印摘要；例外必须额外比较两侧完整数组，不能遗漏摘要没列出的字段或被截断的日志列。
        let observed = differing_arrays(expected, actual);
        let empty = Map::new();
        let reviewed = array_contracts()
            .get(name)
            .map(|value| value.as_object().unwrap())
            .unwrap_or(&empty);
        let paths = observed
            .keys()
            .chain(reviewed.keys())
            .collect::<BTreeSet<_>>();
        for path in paths {
            if observed.get(path) != reviewed.get(path) {
                differences.push(format!("{path}: 完整 Core/G1 数组与已审阅值不同"));
            }
        }
    }
    differences
}

fn array_contracts() -> &'static Value {
    static CONTRACTS: std::sync::OnceLock<Value> = std::sync::OnceLock::new();
    CONTRACTS.get_or_init(|| serde_json::from_str(include_str!("array_contracts.json")).unwrap())
}

fn differing_arrays(expected: &Value, actual: &Value) -> Map<String, Value> {
    fn collect(path: &str, expected: &Value, actual: &Value, arrays: &mut Map<String, Value>) {
        match (expected, actual) {
            (Value::Object(first), Value::Object(second)) => {
                for (key, value) in first {
                    if let Some(other) = second.get(key) {
                        let child = if path.is_empty() {
                            key.clone()
                        } else {
                            format!("{path}.{key}")
                        };
                        collect(&child, value, other, arrays);
                    }
                }
            }
            (Value::Array(first), Value::Array(second)) => {
                if first.len() != second.len() {
                    arrays.insert(path.to_owned(), json!({"core":expected,"input":actual}));
                } else {
                    for (index, (value, other)) in first.iter().zip(second).enumerate() {
                        collect(&format!("{path}[{index}]"), value, other, arrays);
                    }
                }
            }
            _ => {}
        }
    }
    let mut arrays = Map::new();
    collect("", expected, actual, &mut arrays);
    arrays
}

#[test]
fn every_full_array_contract_belongs_to_a_reviewed_scenario_and_a_size_mismatch() {
    for (name, paths) in array_contracts().as_object().unwrap() {
        assert!(boundaries::G1_EXCEPTIONS
            .iter()
            .any(|(reviewed, _)| *reviewed == name));
        let paths = paths.as_object().unwrap();
        assert!(!paths.is_empty(), "{name}");
        for (path, pair) in paths {
            assert!(!path.is_empty(), "{name}");
            assert_eq!(pair.as_object().unwrap().len(), 2, "{name}: {path}");
            assert_ne!(
                pair["core"].as_array().unwrap().len(),
                pair["input"].as_array().unwrap().len(),
                "{name}: {path}"
            );
        }
    }
}

pub(super) fn capture(
    name: &str,
    expected: &Value,
    actual: &Value,
    unavailable: &Option<(usize, String)>,
    differences: &[String],
) {
    if let Some(directory) = std::env::var_os("MSIME_GOLDEN_INPUT_REPLAYS") {
        let directory = PathBuf::from(directory);
        std::fs::create_dir_all(&directory).unwrap();
        let document = json!({"core":expected,"input":actual,"unavailable":unavailable,"differences":differences});
        std::fs::write(
            directory.join(name).with_extension("json"),
            serde_json::to_vec_pretty(&document).unwrap(),
        )
        .unwrap();
    }
}

#[test]
fn a_length_mismatch_cannot_hide_changed_candidate_fields_on_either_side() {
    let _engine = engine_lock();
    let name = "online_cloud_and_ai_slots";
    let selected = replay::selected_scenarios_from(Some(name));
    let spec = read_json(&selected[0]);
    let work = tempfile::tempdir().unwrap();
    let expected = core_document(&spec, &work.path().join("core"));
    let actual = document(&spec, &work.path().join("input"));
    let differences = compare(name, &expected, &actual);
    assert!(boundaries::expected_differences(name, &differences));
    for (field, value) in [
        ("source", json!(999)),
        ("code", json!("unexpected code")),
        ("annotation", json!("unexpected annotation")),
        ("corrected", json!(true)),
        ("fixed_position", json!(42)),
    ] {
        let mut changed_input = actual.clone();
        changed_input["steps"][1]["view"]["candidates"][0][field] = value.clone();
        assert!(
            !boundaries::expected_differences(name, &compare(name, &expected, &changed_input)),
            "input field {field} was hidden by candidate count"
        );
        let mut changed_core = expected.clone();
        changed_core["steps"][1]["view"]["candidates"][0][field] = value;
        assert!(
            !boundaries::expected_differences(name, &compare(name, &changed_core, &actual)),
            "core field {field} was hidden by candidate count"
        );
    }
}
