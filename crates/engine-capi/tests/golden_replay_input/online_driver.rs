//! Core 候选来源编号与正式 G3 种类是不同的契约，不按数值碰巧相等做转换。

use super::*;

pub(super) fn source(value: &Value) -> CandidateSource {
    if let Some(number) = value.as_u64() {
        CandidateSource::from_u8(number as u8).expect("candidate source")
    } else {
        match value.as_str().unwrap() {
            "cloud" => CandidateSource::CloudSuggestion,
            "ai" => CandidateSource::AiSuggestion,
            _ => panic!("unknown online source"),
        }
    }
}

// Core 的来源 2/3 对应 G3 的种类 0/1；其它来源没有正式在线入口，不能当成 cloud。
pub(super) fn kind(source: CandidateSource) -> Option<u32> {
    match source {
        CandidateSource::CloudSuggestion => Some(MSIME_ENGINE_ONLINE_CLOUD),
        CandidateSource::AiSuggestion => Some(MSIME_ENGINE_ONLINE_AI),
        _ => None,
    }
}

#[test]
fn only_cloud_and_ai_sources_have_formal_online_kinds() {
    assert_eq!(kind(source(&json!(2))), Some(MSIME_ENGINE_ONLINE_CLOUD));
    assert_eq!(kind(source(&json!(3))), Some(MSIME_ENGINE_ONLINE_AI));
    for value in [0, 1, 6, 12, 15, 16] {
        assert_eq!(kind(source(&json!(value))), None, "source {value}");
    }
}

#[test]
fn a_non_online_core_source_cannot_be_promoted_to_a_cloud_answer() {
    let _engine = engine_lock();
    let scenarios = replay::selected_scenarios_from(Some("online_quanpin_slots"));
    assert_eq!(scenarios.len(), 1);
    let spec = read_json(&scenarios[0]);
    let work = tempfile::tempdir().unwrap();
    let (document, unavailable) = partial_document(&spec, work.path());
    assert_eq!(
        unavailable,
        Some((6, "apply_online_candidates source=0".to_owned()))
    );
    assert_eq!(document["steps"].as_array().unwrap().len(), 6);
}
