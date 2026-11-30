// 调用原账号客户端的公开操作；只连接调用方提供的合成回环服务，不读写会话存储。
use msime_client_core::network::{self, NetworkPreferences, ProxyMode};
use msime_client_services::account::{
    AccountApi, AccountAvatarImage, AccountError, AccountFailure, AccountPreferenceValue,
    AccountPreferences, BackendAccountClient,
};
use serde::Serialize;
use serde_json::{json, Value};

fn ordinary<T: Serialize>(result: Result<T, AccountError>) -> Value {
    match result {
        Ok(value) => json!({"value": value}),
        Err(error) => json!({"error": error.code()}),
    }
}

fn detailed<T: Serialize>(result: Result<T, AccountFailure>) -> Value {
    match result {
        Ok(value) => json!({"value": value}),
        Err(error) => {
            json!({"error": error.code(), "kind": error.error.code(), "status": error.status, "server": error.server_code, "retry": error.retry_after_seconds, "network": error.network_failure})
        }
    }
}

fn main() {
    let input: Value = serde_json::from_reader(std::io::stdin().lock()).expect("合成请求");
    network::install(&NetworkPreferences {
        proxy_mode: ProxyMode::None,
        proxy_server: String::new(),
    });
    let client = BackendAccountClient::loopback_with_agent(
        input["origin"].as_str().expect("回环源站"),
        "MSIME/Android",
    )
    .expect("合成客户端");
    let text = |name: &str| input[name].as_str().unwrap_or("");
    let result = match text("op") {
        "chat_models" => ordinary(client.chat_models(text("token"))),
        "chat_models_detailed" => detailed(client.chat_models_detailed(text("token"))),
        "chat" | "chat_detailed" => {
            let mut messages: Vec<msime_client_services::account::AccountChatMessage> = if input["messages"].is_null() { Vec::new() } else { serde_json::from_value(input["messages"].clone()).expect("合成消息") };
            if input["large_chat"].as_bool().unwrap_or(false) {
                messages = (0..16).map(|_| msime_client_services::account::AccountChatMessage { role: "user".into(), content: format!("x{}", "\t".repeat(16 * 1024 - 1)) }).collect();
            }
            if text("op") == "chat" { ordinary(client.chat(&messages, text("model"), text("token"))) } else { detailed(client.chat_detailed(&messages, text("model"), text("token"))) }
        }
        "phrases" => detailed(client.phrases(text("token"))),
        "put_phrases" => {
            let mut value: msime_client_services::account::AccountPhrases =
                serde_json::from_str(text("phrases")).expect("合成常用语");
            if input["large_phrases"].as_bool().unwrap_or(false) {
                value.phrases = (0..200).map(|i| msime_client_services::account::AccountPhrase {
                    id: i.to_string(), text: "长".repeat(2000), group: String::new(), position: 0,
                }).collect();
            }
            detailed(client.put_phrases(&value, text("token")))
        }
        "download_link" => detailed(client.download_link(text("platform"), text("token"))),
        "clipboard_e2e" => ordinary(client.clipboard_e2e(&serde_json::from_value(input["clipboard_request"].clone()).expect("合成传输指令"), text("token"))),
        "set_clipboard_enabled" => ordinary(client.set_clipboard_enabled(input["enabled"].as_bool().unwrap_or(false), text("token"))),
        "delete_clipboard" => ordinary(client.delete_clipboard(input["clipboard_id"].as_str(), text("token"))),
        "pin_clipboard" => ordinary(client.pin_clipboard(text("clipboard_id"), input["pinned"].as_bool().unwrap_or(false), text("token"))),
        "set_clipboard_retention" => ordinary(client.set_clipboard_retention(input["days"].as_u64().unwrap_or(0) as u32, text("token"))),
        "preference_schema" => ordinary(client.preference_schema(text("token"))),
        "preference_schema_detailed" => detailed(client.preference_schema_detailed(text("token"))),
        "preferences" => ordinary(client.preferences(text("token"))),
        "preferences_detailed" => detailed(client.preferences_detailed(text("token"))),
        "put_preferences" | "put_preferences_detailed" => {
            let mut value: AccountPreferences =
                serde_json::from_str(text("preferences")).expect("合成偏好");
            if input["large_preferences"].as_bool().unwrap_or(false) {
                value.settings.insert(
                    "padding".into(),
                    AccountPreferenceValue::String("x".repeat(1024 * 1024)),
                );
            }
            if text("op") == "put_preferences" {
                ordinary(client.put_preferences(&value, text("token")))
            } else {
                detailed(client.put_preferences_detailed(&value, text("token")))
            }
        }
        "upload_avatar" => ordinary(client.upload_avatar(
            &AccountAvatarImage {
                content_type: match text("image_type") {
                    "image/png" => "image/png",
                    "image/jpeg" => "image/jpeg",
                    "image/webp" => "image/webp",
                    "image/gif" => "image/gif",
                    _ => "",
                },
                bytes: input["image"].as_array().map_or_else(Vec::new, |values| {
                    values
                        .iter()
                        .map(|v| v.as_u64().expect("合成字节") as u8)
                        .collect()
                }),
            },
            text("token"),
        )),
        "delete_avatar" => ordinary(client.delete_avatar(text("token"))),
        "providers" => ordinary(client.providers()),
        "challenge" => ordinary(client.challenge(text("provider"), text("target"))),
        "challenge_detailed" => {
            detailed(client.challenge_detailed(text("provider"), text("target")))
        }
        "login" => ordinary(client.login(text("challenge"), text("credential"))),
        "refresh" => ordinary(client.refresh(text("token"))),
        "apple_web_challenge" => {
            ordinary(client.apple_web_challenge(text("code_challenge"), text("app")))
        }
        "apple_web_login" => ordinary(client.apple_web_login(text("grant"), text("verifier"))),
        "link_challenge" => {
            detailed(client.link_challenge(text("provider"), text("target"), text("token")))
        }
        "link_login" => {
            detailed(client.link_login(text("challenge"), text("credential"), text("token")))
        }
        "apple_web_link_challenge" => detailed(client.apple_web_link_challenge(
            text("code_challenge"),
            text("app"),
            text("token"),
        )),
        "apple_web_link_login" => {
            detailed(client.apple_web_link_login(text("grant"), text("verifier"), text("token")))
        }
        "profile" => ordinary(client.profile(text("token"))),
        "rename" => ordinary(client.rename(text("name"), text("token"))),
        "logout" => ordinary(client.logout(text("token"), input["all"].as_bool().unwrap_or(false))),
        "delete" => ordinary(client.delete_account(text("token"))),
        "delete_detailed" => detailed(client.delete_account_detailed(text("token"))),
        _ => panic!("未知合成操作"),
    };
    serde_json::to_writer(std::io::stdout().lock(), &result).expect("记录合成结果");
}
