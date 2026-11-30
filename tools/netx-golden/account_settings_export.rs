// 调用本机原库的公开桌面导出入口，默认值由原库自行生成，补丁只含合成偏好。
use msime_client_core::preferences::Preferences;
use msime_client_services::account::settings_sync::export_desktop_settings;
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
    } else {
        *target = patch.clone();
    }
}

fn main() {
    let input: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output: Vec<Value> = input
        .iter()
        .map(|row| {
            let mut value = serde_json::to_value(Preferences::default()).expect("原默认偏好");
            merge(&mut value, row);
            let preferences: Preferences = serde_json::from_value(value).expect("合成偏好");
            json!({"settings": export_desktop_settings(&preferences)})
        })
        .collect();
    serde_json::to_writer(std::io::stdout().lock(), &output).expect("记录结果");
}
