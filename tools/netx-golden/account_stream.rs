// 调用冻结原库的公开流式客户端与取消登记表，不复制解析实现。
use msime_client_core::network::{self, NetworkPreferences, ProxyMode};
use msime_client_services::account::{AccountApi, AccountChatMessage, AccountFailure, BackendAccountClient, ChatStreamCancel, ChatStreamRequests};
use serde_json::{json, Value};
use std::collections::BTreeMap;

fn failure(error: AccountFailure) -> Value {
    json!({"error": error.code(), "kind": error.error.code(), "status": error.status, "server": error.server_code, "retry": error.retry_after_seconds, "network": error.network_failure})
}

fn registry(input: &Value) -> Value {
    let requests = ChatStreamRequests::default();
    let mut handles: BTreeMap<String, ChatStreamCancel> = BTreeMap::new();
    let mut results = Vec::new();
    for command in input["commands"].as_array().expect("合成登记命令") {
        let id = command["id"].as_str().unwrap_or("");
        let label = command["handle"].as_str().unwrap_or(id);
        let value = match command["op"].as_str().expect("合成登记操作") {
            "begin" => match requests.begin(id) {
                Ok(cancel) => { let value = cancel.is_cancelled(); handles.insert(label.to_owned(), cancel); json!({"value": value}) },
                Err(error) => failure(error),
            },
            "cancel" => match requests.cancel(id) { Ok(value) => json!({"value": value}), Err(error) => failure(error) },
            "finish" => { requests.finish(id); json!({"value": null}) },
            "check" => json!({"value": handles.get(label).expect("已登记的合成把手").is_cancelled()}),
            _ => panic!("未知合成登记操作"),
        };
        results.push(value);
    }
    json!(results)
}

fn main() {
    let input: Value = serde_json::from_reader(std::io::stdin().lock()).expect("合成流式请求");
    let result = if input["kind"] == "registry" { registry(&input) } else {
        network::install(&NetworkPreferences { proxy_mode: ProxyMode::None, proxy_server: String::new() });
        let client = BackendAccountClient::loopback_with_agent(input["origin"].as_str().expect("回环源站"), "MSIME/Android").expect("合成客户端");
        let messages: Vec<AccountChatMessage> = if input["messages"].is_null() { Vec::new() } else { serde_json::from_value(input["messages"].clone()).expect("合成消息") };
        let cancel = ChatStreamCancel::default();
        let after = input["cancel_after"].as_u64();
        if after == Some(0) { cancel.cancel(); }
        let mut deltas = Vec::new();
        let result = client.chat_stream_detailed(&messages, input["model"].as_str().unwrap_or(""), input["token"].as_str().unwrap_or(""), &cancel, &mut |delta| {
            deltas.push(delta.to_owned());
            if after == Some(deltas.len() as u64) { cancel.cancel(); }
        });
        let mut value = match result { Ok(reply) => json!({"value": reply}), Err(error) => failure(error) };
        value["deltas"] = json!(deltas);
        value
    };
    serde_json::to_writer(std::io::stdout().lock(), &result).expect("记录原流式结果");
}
