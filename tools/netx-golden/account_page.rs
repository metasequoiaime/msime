// 直接序列化原账号页转换和昵称规则，不读取文件或令牌。
use msime_client_services::account::{
    name::present_name, page, AccountChallenge, AccountProfile, AccountUser,
};
use serde_json::Value;

fn main() {
    let input: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output: Vec<Value> = input
        .iter()
        .map(|row| {
            let text = |name: &str| row[name].as_str().unwrap_or("");
            match text("op") {
                "name" => serde_json::to_value(present_name(text("name"), text("id"))).unwrap(),
                "user" => serde_json::to_value(page::UserResponse::from(
                    serde_json::from_value::<AccountUser>(row["value"].clone()).unwrap(),
                ))
                .unwrap(),
                "status" => serde_json::to_value(page::StatusResponse {
                    user: serde_json::from_value::<Option<AccountUser>>(row["value"].clone())
                        .unwrap()
                        .map(Into::into),
                })
                .unwrap(),
                "profile" => serde_json::to_value(page::ProfileResponse::from(
                    serde_json::from_value::<AccountProfile>(row["value"].clone()).unwrap(),
                ))
                .unwrap(),
                "providers" => serde_json::to_value(page::providers_response(
                    serde_json::from_value(row["value"].clone()).unwrap(),
                ))
                .unwrap(),
                "providers_without_apple" => {
                    serde_json::to_value(page::providers_response_without_apple(
                        serde_json::from_value(row["value"].clone()).unwrap(),
                    ))
                    .unwrap()
                }
                "challenge" => serde_json::to_value(page::ChallengeResponse::from(
                    serde_json::from_value::<AccountChallenge>(row["value"].clone()).unwrap(),
                ))
                .unwrap(),
                _ => panic!("未知合成操作"),
            }
        })
        .collect();
    serde_json::to_writer(std::io::stdout().lock(), &output).expect("记录结果");
}
