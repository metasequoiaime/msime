// 链接固定版本的原账号实现，记录合成协议输入的结果；不访问网络或账号存储。
use msime_client_services::account::{
    client_agent, valid_client_agent, AccountError, AccountFailure, SavedAccountSession,
};
use serde_json::{json, Value};

fn main() {
    let inputs: Vec<Value> =
        serde_json::from_reader(std::io::stdin().lock()).expect("合成账号用例");
    let outputs: Vec<Value> = inputs.iter().map(|input| {
        match input["op"].as_str().expect("操作") {
            "response" => {
                let status = input["status"].as_u64().expect("状态") as u16;
                let body = input["body"].as_str().expect("正文").as_bytes();
                let retry = input["retry"].as_str();
                let error = AccountError::from_http_response(status, body);
                let failure = AccountFailure::from_http_response(status, body, retry);
                json!({"error": error.to_string(), "code": error.code(), "community": error.community_code(), "message": error.moderation_message(), "failure": failure.code(), "status": failure.status, "server": failure.server_code, "retry": failure.retry_after_seconds, "network": failure.network_failure, "unauthorized": failure.is_unauthorized()})
            }
            "agent" => {
                match client_agent(input["platform"].as_str().unwrap_or(""), input["version"].as_str().unwrap_or(""), input["device"].as_str(), input["system"].as_str(), input["edition"].as_str().unwrap_or("")) {
                    Ok(agent) => json!({"agent": agent}),
                    Err(error) => json!({"error": error.code()}),
                }
            }
            "valid_agent" => json!({"valid": valid_client_agent(input["agent"].as_str().expect("User-Agent"))}),
            "native_session" => {
                let session = serde_json::from_str::<Value>(input["body"].as_str().expect("会话文档"))
                    .and_then(serde_json::from_value::<SavedAccountSession>);
                match session {
                    Ok(session) => json!({"session": serde_json::to_string(&session).expect("原会话编码")}),
                    Err(_) => json!({"error": "account_storage"}),
                }
            }
            _ => panic!("未知合成操作"),
        }
    }).collect();
    serde_json::to_writer(std::io::stdout().lock(), &outputs).expect("记录合成结果");
}
