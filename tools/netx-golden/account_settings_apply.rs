// 原库独立生成默认偏好，并调用本机公开应用入口；只记录变化字段和跳过键。
use msime_client_core::preferences::Preferences;
use msime_client_services::account::{
    settings_sync::apply_desktop_settings, AccountPreferenceSchema, AccountPreferences,
};
use serde_json::{json, Value};

fn merge(target: &mut Value, patch: &Value) {
    if let (Some(target), Some(patch)) = (target.as_object_mut(), patch.as_object()) {
        for (key, value) in patch {
            match target.get_mut(key) {
                Some(current) if current.is_object() && value.is_object() => merge(current, value),
                _ => {
                    target.insert(key.clone(), value.clone());
                }
            }
        }
    }
}

fn main() {
    let input: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output: Vec<Value> = input.iter().map(|row| {
        let mut original = serde_json::to_value(Preferences::default()).expect("原默认偏好");
        merge(&mut original, &row["local"]);
        let local: Preferences = serde_json::from_value(original).expect("合成偏好");
        let before = serde_json::to_value(&local).expect("应用前偏好");
        let cloud: AccountPreferences = serde_json::from_value(json!({"revision":row["revision"].as_i64().unwrap_or(0),"settings":row["settings"]})).expect("合成云设置");
        let mut fields = serde_json::Map::new();
        for (key, value) in &cloud.settings { fields.insert(key.clone(), json!({"type":value.kind()})); }
        if let Some(overrides) = row["fields"].as_object() { for (key, value) in overrides { fields.insert(key.clone(), json!({"type":value})); } }
        if let Some(omitted) = row["omitted"].as_array() { for key in omitted { fields.remove(key.as_str().expect("合成键名")); } }
        let schema: AccountPreferenceSchema = serde_json::from_value(json!({"fields":fields,"maximum_bytes":1048576,"update_mode":"replace","revision_required":true})).expect("合成字段表");
        match apply_desktop_settings(&local, &cloud, &schema) {
            Err(error) => json!({"error":error.code()}),
            Ok(applied) => {
                let mut changed = serde_json::to_value(applied.preferences).expect("应用后偏好");
                changed.as_object_mut().unwrap().retain(|key, value| before.get(key) != Some(value));
                json!({"changed":changed,"skipped":applied.skipped})
            }
        }
    }).collect();
    serde_json::to_writer(
        std::io::stdout().lock(),
        &json!({"defaults":Preferences::default(),"output":output}),
    )
    .expect("记录结果");
}
