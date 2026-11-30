// 独立调用 Cargo.lock 固定的 hyper-util；复用宿主已经构建的 hyper-util 和 serde_json rlib，不增加 Cargo 依赖。不执行网络请求或读取原生系统配置。
use hyper_util::client::proxy::matcher::Matcher;
use serde_json::{json, Value};

fn main() {
    let record: Value =
        serde_json::from_reader(std::io::stdin().lock()).expect("synthetic case JSON");
    let field = |name: &str| record[name].as_str().expect("synthetic case string");
    let matcher = match field("mode") {
        "builder" => Matcher::builder()
            .all(field("all"))
            .http(field("http"))
            .https(field("https"))
            .no(field("no_proxy"))
            .build(),
        "env" => Matcher::from_env(),
        _ => panic!("unknown matcher source"),
    };
    let target = field("target").parse().expect("synthetic target URI");
    if let Some(intercept) = matcher.intercept(&target) {
        println!(
            "{}",
            json!({"proxy": intercept.uri().to_string(), "basic_auth": intercept.basic_auth().map(|header| header.to_str().expect("synthetic proxy auth")), "host": intercept.uri().host(), "port": intercept.uri().port_u16()})
        );
    } else {
        println!(
            "{}",
            json!({"proxy": null, "basic_auth": null, "host": null, "port": null})
        );
    }
}
