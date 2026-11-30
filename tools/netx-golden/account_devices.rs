// 调用冻结原库的公开账号设备接口，只连接合成回环服务。
use msime_client_core::network::{self, NetworkPreferences, ProxyMode};
use msime_client_services::account::{AccountApi, AccountFailure, BackendAccountClient};
use serde::Serialize;
use serde_json::{json, Value};

fn detailed<T: Serialize>(result: Result<T, AccountFailure>) -> Value {
    match result {
        Ok(value) => json!({"value": value}),
        Err(error) => json!({"error": error.code(), "kind": error.error.code(), "status": error.status, "server": error.server_code, "retry": error.retry_after_seconds, "network": error.network_failure}),
    }
}

fn main() {
    let input: Value = serde_json::from_reader(std::io::stdin().lock()).expect("合成设备请求");
    network::install(&NetworkPreferences { proxy_mode: ProxyMode::None, proxy_server: String::new() });
    let client = BackendAccountClient::loopback_with_agent(input["origin"].as_str().expect("回环源站"), "MSIME/Android").expect("合成客户端");
    let token = input["token"].as_str().unwrap_or("");
    let result = match input["op"].as_str().expect("合成操作") {
        "list_devices" => detailed(client.devices(token)),
        "revoke_device" => detailed(client.revoke_device(input["device_id"].as_str().unwrap_or(""), token)),
        _ => panic!("未知合成操作"),
    };
    serde_json::to_writer(std::io::stdout().lock(), &result).expect("记录结果");
}
