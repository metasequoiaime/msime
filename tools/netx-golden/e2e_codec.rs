// 直接调用迁移前 client-core 的公开 E2E 入口，输入均为合成密钥串，不执行网络或文件 I/O。
use msime_client_core::cloud::{self, clipboard_e2e, learning_e2e};
use serde_json::{json, Value};

fn main() {
    let rows: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let result: Vec<Value> = rows.iter().map(|row| {
        let text = |name: &str| row[name].as_str().unwrap_or("");
        match text("kind") {
                "drive" => {
                    let mut payload = text("payload").to_owned();
                    if let Some(quotes) = row["body_quotes"].as_u64() {
                        let mut input: Value = serde_json::from_str(&payload).expect("合成恢复指令");
                        input["response"]["body"] = json!(json!({"enabled":false,"key_id":null,"wrap":null,"devices":[],"padding":"\"".repeat(quotes as usize)}).to_string());
                        payload = input.to_string();
                    }
                    match cloud::e2e_drive_json(payload.as_bytes()) {
                Ok(value) => json!({"value":value}),
                Err(error) => json!({"error":error}),
                    }
                },
            "valid" => json!({"value":match text("domain") {
                "clipboard" => clipboard_e2e::Keystore::parse(text("value")).is_some(),
                "learning" => learning_e2e::Keystore::parse(text("value")).is_some(),
                _ => panic!("未知域"),
            }}),
            "other_identity" => {
                let stored = row["stored"].as_str().map(str::to_owned);
                json!({"value":match text("domain") {
                    "clipboard" => clipboard_e2e::Keystore::other_identity(stored, text("value")),
                    "learning" => learning_e2e::Keystore::other_identity(stored, text("value")),
                    _ => panic!("未知域"),
                }})
            },
            _ => panic!("未知操作"),
        }
    }).collect();
    serde_json::to_writer(std::io::stdout().lock(), &result).expect("合成输出");
}
