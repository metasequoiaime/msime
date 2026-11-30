// 使用固定 reqwest 和原业务代理配置记录本地合成 HTTP 行为；由调用方提供回环地址、测试根和显式环境，不访问真实服务。
#[path = "../../crates/client-services/src/proxy.rs"]
mod original_proxy;

use msime_client_core::network::{self, NetworkPreferences, ProxyMode};
use reqwest::blocking::Client;
use serde_json::{json, Value};
use std::io::Read;
use std::time::Duration;

fn main() {
    let input: Value =
        serde_json::from_reader(std::io::stdin().lock()).expect("synthetic HTTP case");
    let profile = &input["profile"];
    let mode = match input["network"]["mode"].as_str().unwrap_or("system") {
        "system" => ProxyMode::System,
        "none" => ProxyMode::None,
        "custom" => ProxyMode::Custom,
        "custom_required" => ProxyMode::CustomRequired,
        _ => panic!("unknown synthetic proxy mode"),
    };
    network::install(&NetworkPreferences {
        proxy_mode: mode,
        proxy_server: input["network"]["server"].as_str().unwrap_or("").to_owned(),
    });
    let builder = Client::builder();
    let configured = match profile["endpoint"]
        .as_str()
        .filter(|value| !value.is_empty())
    {
        Some(endpoint) => original_proxy::configure_blocking_for(
            builder,
            &endpoint.parse().expect("synthetic endpoint"),
        ),
        None => original_proxy::configure_blocking(builder),
    };
    let Ok(mut builder) = configured else {
        println!("{}", json!({"error": "build", "status": null, "body": ""}));
        return;
    };
    let redirects = profile["redirect_limit"].as_u64().unwrap_or(0) as usize;
    builder = builder
        .redirect(if redirects == 0 {
            reqwest::redirect::Policy::none()
        } else {
            reqwest::redirect::Policy::limited(redirects)
        })
        .https_only(profile["https_only"].as_bool().unwrap_or(false));
    if let Some(agent) = profile["user_agent"]
        .as_str()
        .filter(|value| !value.is_empty())
    {
        builder = builder.user_agent(agent);
    }
    if let Some(milliseconds) = profile["total_timeout_ms"]
        .as_u64()
        .filter(|value| *value != 0)
    {
        builder = builder.timeout(Duration::from_millis(milliseconds));
    }
    if let Some(root) = input["root_pem"].as_str().filter(|value| !value.is_empty()) {
        builder = builder.add_root_certificate(
            reqwest::Certificate::from_pem(root.as_bytes()).expect("synthetic root"),
        );
    }
    if let Some(addresses) = input["resolve"].as_object() {
        for (host, address) in addresses {
            builder = builder.resolve(
                host,
                address
                    .as_str()
                    .expect("synthetic address")
                    .parse()
                    .expect("synthetic socket address"),
            );
        }
    }
    let Ok(client) = builder.build() else {
        println!("{}", json!({"error": "build", "status": null, "body": ""}));
        return;
    };
    let mut request = client.request(
        input["method"]
            .as_str()
            .unwrap_or("GET")
            .parse()
            .expect("synthetic method"),
        input["url"].as_str().expect("synthetic URL"),
    );
    if let Some(headers) = input["headers"].as_object() {
        for (name, value) in headers {
            request = request.header(name, value.as_str().expect("synthetic header"));
        }
    }
    if let Some(body) = input["body"].as_str() {
        request = request.body(body.to_owned());
    }
    match request.send() {
        Err(_) => println!("{}", json!({"error": "send", "status": null, "body": ""})),
        Ok(mut response) => {
            let status = response.status().as_u16();
            let mut bytes = Vec::new();
            let error = if response.read_to_end(&mut bytes).is_ok() {
                ""
            } else {
                "read"
            };
            println!(
                "{}",
                json!({"error": error, "status": status, "body": String::from_utf8(bytes).expect("synthetic UTF-8 body")})
            );
        }
    }
}
