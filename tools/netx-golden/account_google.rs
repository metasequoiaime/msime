// 直接调用原 Google 回环公开函数；只处理合成输入，不打开浏览器或连接网络。
use msime_client_services::account::{google_loopback_plan, google_loopback_reply, GoogleCallback};
use serde_json::{json, Value};

fn main() {
    let rows: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output: Vec<Value> = rows
        .iter()
        .map(|row| {
            let text = |key: &str| row[key].as_str().unwrap_or("");
            match text("op") {
                "plan" => match google_loopback_plan(
                    text("url"),
                    text("target"),
                    row["expires"].as_u64().expect("寿命"),
                ) {
                    Ok(plan) => json!({"state": plan.state, "wait": plan.wait.as_secs()}),
                    Err(error) => json!({"error": error.code()}),
                },
                "reply" => {
                    let head = format!(
                        "{} {} HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
                        text("method"),
                        text("uri")
                    );
                    let reply = google_loopback_reply(Some(&head), text("state"), None);
                    let outcome = match reply.outcome {
                        GoogleCallback::Ignored => json!({"ignored": true}),
                        GoogleCallback::Code(code) => json!({"code": code}),
                        GoogleCallback::Failed(error) => json!({"error": error.code()}),
                    };
                    json!({"outcome": outcome, "response": reply.response})
                }
                _ => panic!("未知操作"),
            }
        })
        .collect();
    serde_json::to_writer(std::io::stdout().lock(), &output).expect("记录结果");
}
