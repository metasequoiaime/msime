//! 完整旧宿主回放核实的剩余差异；每项仍由主驱动实际执行并检查全部字段。

use super::*;

fn contracts() -> &'static BTreeMap<String, Vec<String>> {
    static CONTRACTS: std::sync::OnceLock<BTreeMap<String, Vec<String>>> =
        std::sync::OnceLock::new();
    CONTRACTS.get_or_init(|| serde_json::from_str(include_str!("host_differences.json")).unwrap())
}

pub(super) fn expected_differences(name: &str, differences: &[String]) -> bool {
    contracts()
        .get(name)
        .is_some_and(|expected| differences == expected)
}

#[test]
fn verified_host_differences_reject_missing_extra_and_changed_fields() {
    for (name, exact) in contracts() {
        assert!(boundaries::G1_EXCEPTIONS
            .iter()
            .any(|(reviewed, _)| reviewed == name));
        assert!(!exact.is_empty(), "{name}");
        assert!(boundaries::expected_differences(name, exact));
        assert!(!expected_differences("another_scenario", exact));
        assert!(!expected_differences(name, &exact[1..]));
        let mut extra = exact.clone();
        extra.push("steps[0].view.scheme: expected 0, got 2".into());
        assert!(!expected_differences(name, &extra));
        for index in 0..exact.len() {
            let mut changed = exact.clone();
            changed[index].push_str(" unexpected value");
            assert!(!expected_differences(name, &changed));
        }
    }
}

#[test]
fn an_out_of_range_finish_keeps_its_exact_prefix_and_stop_point() {
    let name = "ri_finish_helpcode_dedicated_english";
    let operation = "finish out-of-range index";
    assert!(boundaries::expected_unavailable_at(name, 5, operation));
    assert!(!boundaries::expected_unavailable_at(name, 4, operation));
    assert!(!boundaries::expected_unavailable_at(name, 6, operation));
    assert!(!boundaries::expected_unavailable_at(name, 5, "finish"));
    let exact = &contracts()[name];
    assert!(boundaries::expected_prefix_differences(name, exact));
    assert!(!boundaries::expected_prefix_differences(name, &[]));
    let mut changed = exact.clone();
    changed[0].push_str(" unexpected value");
    assert!(!boundaries::expected_prefix_differences(name, &changed));
}
