// 原公开 iOS 模型与两阶段设置映射；共享偏好的初始值由原库生成。
use msime_client_core::{ios_keyboard::IosKeyboardPreferences, preferences::Preferences};
use msime_client_services::account::{
    ios_settings::{local_account_preferences, IosPreferencePlan},
    AccountPreferences,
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

fn delta(before: &Value, shared: &Preferences) -> Value {
    let mut after = serde_json::to_value(shared).expect("合成偏好");
    after
        .as_object_mut()
        .unwrap()
        .retain(|key, value| before.get(key) != Some(value));
    after
}

fn main() {
    let rows: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output: Vec<Value> = rows
        .iter()
        .map(|row| {
            let native = match serde_json::from_str::<IosKeyboardPreferences>(
                row["native"].as_str().expect("合成原生设置"),
            ) {
                Ok(value) => value,
                Err(_) => return json!({"decode_error":true}),
            };
            if row["op"] == "native" {
                return json!({"valid":native.is_valid(),"value":native});
            }
            let mut document = serde_json::to_value(Preferences::default()).unwrap();
            merge(&mut document, &row["shared"]);
            let mut shared: Preferences = serde_json::from_value(document).expect("合成共享偏好");
            let before = serde_json::to_value(&shared).unwrap();
            if row["op"] == "export" {
                return match local_account_preferences(
                    &native,
                    &shared,
                    shared.custom_theme.keyboard.as_ref(),
                ) {
                    Ok(settings) => json!({"settings":settings}),
                    Err(error) => json!({"error":error.code()}),
                };
            }
            let cloud = match serde_json::from_str::<AccountPreferences>(
                row["cloud"].as_str().expect("合成云设置"),
            ) {
                Ok(value) => value,
                Err(_) => return json!({"decode_error":true}),
            };
            let plan = match IosPreferencePlan::from_cloud(&cloud) {
                Ok(value) => value,
                Err(error) => return json!({"error":error.code()}),
            };
            let requested = match plan.requested_native(&native) {
                Ok(value) => value,
                Err(error) => return json!({"error":error.code()}),
            };
            let actual = if let Some(value) = row["actual"].as_str() {
                match serde_json::from_str::<IosKeyboardPreferences>(value) {
                    Ok(value) => value,
                    Err(_) => return json!({"decode_error":true}),
                }
            } else {
                requested.clone()
            };
            match plan.apply_shared(&actual, &mut shared) {
                Ok(()) => json!({"native":requested,"shared":delta(&before,&shared)}),
                Err(error) => {
                    json!({"error":error.code(),"shared_after_error":delta(&before,&shared)})
                }
            }
        })
        .collect();
    serde_json::to_writer(
        std::io::stdout().lock(),
        &json!({"defaults":Preferences::default(),"output":output}),
    )
    .expect("记录结果");
}
