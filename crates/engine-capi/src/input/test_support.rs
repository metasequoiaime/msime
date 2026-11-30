//! ABI 和 owner 守卫测试共用的真实 SQLite 夹具，全部沿用已提交的合成词库。
use serde_json::{json, Value};
use tempfile::TempDir;

pub struct Fixture {
    // 部分测试只持有目录所有权，不直接读取路径；目录仍要活到会话关闭之后。
    #[allow(dead_code)]
    pub root: TempDir,
    pub document: Value,
}

impl Fixture {
    pub fn new() -> Self {
        let root = tempfile::tempdir().unwrap();
        for name in ["resources", "dictionaries", "user", "cache", "state"] {
            std::fs::create_dir(root.path().join(name)).unwrap();
        }
        for name in ["resources", "dictionaries"] {
            let directory = root.path().join(name);
            rusqlite::Connection::open(directory.join("msime-pinyin.db"))
                .unwrap()
                .execute_batch(include_str!("../../tests/fixture/msime-pinyin.sql"))
                .unwrap();
            rusqlite::Connection::open(directory.join("msime-english.db"))
                .unwrap()
                .execute_batch(include_str!("../../tests/fixture/msime-english.sql"))
                .unwrap();
        }
        let preferences = serde_json::to_value(
            msime_engine_runtime::prefs::typing::TypingPreferences::defaults(
                msime_engine_runtime::prefs::edition::EditionTyping::full(),
                msime_engine_runtime::platform::compiled_platform(),
            ),
        )
        .unwrap();
        let document = json!({"api_version":1,"paths":{"resources":root.path().join("resources"),"dictionaries":root.path().join("dictionaries"),"user_data":root.path().join("user"),"cache":root.path().join("cache"),"state":root.path().join("state")},"preferences":{"doc":{"format_version":1,"revision":1,"preferences":preferences}},"surface":"desktop","statistics":false,"host":{"keyboard_reranker":false}});
        Self { root, document }
    }
}
