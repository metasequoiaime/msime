//! 正式模式切换报错必须保留在步骤结果中，不能由驱动断言提前结束场景。

use super::*;

#[test]
fn a_mode_change_during_composition_records_the_formal_error_and_keeps_the_view() {
    let _engine = engine_lock();
    let selected = replay::selected_scenarios_from(Some("nine_key_session"));
    let mut spec = read_json(&selected[0]);
    // 复用原词库夹具，明确先形成组字；空闲的字符 6 不形成组字，不能复现这个边界。
    spec["steps"] = json!([
        {"op":"type", "arg":"ni"},
        {"op":"set_nine_key_enabled", "arg":true}
    ]);
    let work = tempfile::tempdir().unwrap();
    let actual = document(&spec, work.path());
    let steps = actual["steps"].as_array().unwrap();
    assert_eq!(steps.len(), 3);
    assert_eq!(
        steps[2]["result"],
        json!({"error":"cannot replace an engine while composition is active"})
    );
    assert_eq!(steps[2]["view"], steps[1]["view"]);
}
