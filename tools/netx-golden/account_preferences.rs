// 调用原云设置模型、校验与合并；不读本机偏好，不连接后端。
use msime_client_services::account::page::PreferenceSchemaResponse;
use msime_client_services::account::{
    merge_account_preferences, validate_account_preferences, validate_preference_schema,
    AccountPreferenceSchema, AccountPreferenceValue, AccountPreferences,
};
use serde_json::{json, Value};
use std::collections::BTreeMap;

fn result<T: serde::Serialize>(
    value: Result<T, msime_client_services::account::AccountError>,
) -> Value {
    match value {
        Ok(value) => json!({"value":value}),
        Err(error) => json!({"error":error.code()}),
    }
}

fn main() {
    let input: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output: Vec<Value> = input
        .iter()
        .map(|row| {
            let text = |key: &str| row[key].as_str().unwrap_or("");
            match text("op") {
                "preferences" => match serde_json::from_str::<AccountPreferences>(text("body")) {
                    Ok(value) => result(validate_account_preferences(&value).map(|()| value)),
                    Err(_) => json!({"decode_error":true}),
                },
                "schema" => match serde_json::from_str::<AccountPreferenceSchema>(text("body")) {
                    Ok(value) => result(validate_preference_schema(&value).map(|()| value)),
                    Err(_) => json!({"decode_error":true}),
                },
                "schema_page" => {
                    match serde_json::from_str::<AccountPreferenceSchema>(text("body")) {
                        Ok(value) => result(Ok(PreferenceSchemaResponse::from(value))),
                        Err(_) => json!({"decode_error":true}),
                    }
                }
                "merge" => match (
                    serde_json::from_str::<AccountPreferences>(text("body")),
                    serde_json::from_str::<BTreeMap<String, AccountPreferenceValue>>(text(
                        "replacing",
                    )),
                    serde_json::from_str::<AccountPreferenceSchema>(text("schema")),
                ) {
                    (Ok(base), Ok(replacing), Ok(schema)) => {
                        result(merge_account_preferences(&base, &replacing, &schema))
                    }
                    _ => json!({"decode_error":true}),
                },
                _ => panic!("未知合成操作"),
            }
        })
        .collect();
    serde_json::to_writer(std::io::stdout().lock(), &output).expect("记录结果");
}
