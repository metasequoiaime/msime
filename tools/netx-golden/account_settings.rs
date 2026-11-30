// 直接调用原设置同步的公开过滤函数；设置文档完全由合成输入提供。
use msime_client_core::edition::{
    filter_downloaded_account_settings, filter_uploaded_account_settings, Edition,
};
use msime_client_services::account::AccountPreferenceValue;
use serde_json::{json, Value};
use std::collections::BTreeMap;

fn main() {
    let input: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output: Vec<Value> = input
        .iter()
        .map(|row| {
            let edition = row["edition"].as_str().and_then(Edition::by_id);
            let mut settings: BTreeMap<String, AccountPreferenceValue> =
                serde_json::from_value(row["settings"].clone()).expect("合成设置");
            match row["op"].as_str().expect("合成操作") {
                "upload" => filter_uploaded_account_settings(edition, &mut settings),
                "download" => filter_downloaded_account_settings(edition, &mut settings),
                _ => panic!("未知合成操作"),
            }
            json!({"settings":settings})
        })
        .collect();
    serde_json::to_writer(std::io::stdout().lock(), &output).expect("记录结果");
}
