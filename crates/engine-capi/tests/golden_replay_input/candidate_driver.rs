//! Core 的按词操作必须先找到正式候选身份；找不到时不能制造索引或提前中止整次回放。

use super::*;

#[test]
fn a_missing_named_candidate_stops_at_the_exact_operation_and_keeps_the_prefix() {
    let _engine = engine_lock();
    for (name, step, operation) in [
        ("remove_english_mixed", 2, "remove candidate word=help"),
        ("temp_japanese_mode", 5, "select candidate word=か"),
    ] {
        let selected = replay::selected_scenarios_from(Some(name));
        let spec = read_json(&selected[0]);
        let work = tempfile::tempdir().unwrap();
        let (actual, unavailable) = partial_document(&spec, work.path());
        assert_eq!(unavailable, Some((step, operation.to_owned())));
        let steps = actual["steps"].as_array().unwrap();
        assert_eq!(steps.len(), step);
        assert!(actual.get("final_journal").is_none());
        assert_ne!(steps.last().unwrap()["op"], spec["steps"][step - 1]["op"]);
        let before = &steps.last().unwrap()["view"];
        if name == "remove_english_mixed" {
            assert_eq!(before["preedit"], "he");
            assert_eq!(before["candidates"], json!([]));
        } else {
            assert_eq!(before["preedit"], "Rka");
            assert_eq!(before["local_mode"], "none");
            assert_eq!(before["candidates"][0]["word"], "Rka");
        }
    }
}

#[test]
fn an_invalid_numeric_candidate_remains_a_formal_error_and_does_not_stop_replay() {
    let _engine = engine_lock();
    let selected = replay::selected_scenarios_from(Some("qp_nihao_select_and_commit"));
    let spec = read_json(&selected[0]);
    let work = tempfile::tempdir().unwrap();
    let (actual, unavailable) = partial_document(&spec, work.path());
    assert!(unavailable.is_none());
    assert_eq!(
        actual["steps"].as_array().unwrap().len(),
        spec["steps"].as_array().unwrap().len() + 1
    );
    assert_eq!(
        actual["steps"][6]["result"]["error"],
        "candidate belongs to an expired view or another session"
    );
}
