//! 全拼纠错控件读取的有效值，以及一次显式修改所需的同组字段。

use super::{PreferencesError, QuanpinPreferences};
use serde_json::{json, Map, Value};

/// 旧文档缺少漏打或多打字段时，经同一兼容规则计算各自的有效值。
pub fn effective_values(current: &QuanpinPreferences) -> Value {
    json!({
        "autocorrect_neighbor": current.autocorrect_neighbor,
        "autocorrect_transposition": current.autocorrect_transposition,
        "autocorrect_missing": current.autocorrect_missing_enabled(),
        "autocorrect_extra": current.autocorrect_extra_enabled(),
    })
}

/// 生成单项修改的同组补丁。旧项改变时保留尚未明确设置的新项有效值。
/// 宿主必须按产生这个补丁的偏好修订号保存。
pub fn update(
    current: &QuanpinPreferences,
    key: &str,
    enabled: bool,
) -> Result<Map<String, Value>, PreferencesError> {
    let mut fields = Map::new();
    match key {
        "autocorrect_neighbor" | "autocorrect_transposition" => {
            if current.autocorrect_missing.is_none() {
                fields.insert(
                    "autocorrect_missing".into(),
                    Value::Bool(current.autocorrect_missing_enabled()),
                );
            }
            if current.autocorrect_extra.is_none() {
                fields.insert(
                    "autocorrect_extra".into(),
                    Value::Bool(current.autocorrect_extra_enabled()),
                );
            }
        }
        "autocorrect_missing" | "autocorrect_extra" => {}
        _ => return Err(PreferencesError::InvalidPatch),
    }
    fields.insert(key.into(), Value::Bool(enabled));
    Ok(fields)
}
