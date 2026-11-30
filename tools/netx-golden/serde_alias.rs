// 用项目固定的 serde 派生器记录别名字段与错误诊断，不重写其解析规则。
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};

#[derive(Deserialize, Serialize)]
struct Plain {
    #[serde(alias = "camelValue", alias = "alt_value")]
    value: u64,
    #[serde(default, alias = "flag")]
    enabled: bool,
    #[serde(alias = "label")]
    name: Option<String>,
}

#[derive(Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct Strict {
    #[serde(alias = "camelValue", alias = "alt_value")]
    value: u64,
    #[serde(default, alias = "flag")]
    enabled: bool,
    #[serde(alias = "label")]
    name: Option<String>,
}

fn record<T: serde::de::DeserializeOwned + Serialize>(body: &str) -> Value {
    match serde_json::from_str::<T>(body) {
        Ok(value) => json!({"value":value}),
        Err(error) => json!({"error":error.to_string()}),
    }
}

fn main() {
    let inputs: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let outputs: Vec<Value> = inputs
        .iter()
        .map(|row| {
            let body = row["body"].as_str().expect("合成文档");
            if row["deny"].as_bool().expect("字段规则") {
                record::<Strict>(body)
            } else {
                record::<Plain>(body)
            }
        })
        .collect();
    serde_json::to_writer(std::io::stdout().lock(), &outputs).expect("记录结果");
}
