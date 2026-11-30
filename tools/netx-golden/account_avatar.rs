// 调用原头像 URL 与本地文件检查；合成文件由调用方创建，不连接网络。
use msime_client_services::account::{
    account_avatar_is_uploaded, account_avatar_url_allowed, read_account_avatar_upload,
};
use serde_json::{json, Value};

fn main() {
    let input: Value = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let result = if let Some(urls) = input["urls"].as_array() {
        Value::Array(urls.iter().map(|value| {
            let value=value.as_str().expect("合成地址");
            json!({"allowed":account_avatar_url_allowed(value),"uploaded":account_avatar_is_uploaded(value)})
        }).collect())
    } else {
        match read_account_avatar_upload(std::path::Path::new(
            input["path"].as_str().expect("合成路径"),
        )) {
            Ok(image) => json!({"type":image.content_type,"data_url":image.data_url()}),
            Err(error) => json!({"error":error.code()}),
        }
    };
    serde_json::to_writer(std::io::stdout().lock(), &result).expect("记录结果");
}
