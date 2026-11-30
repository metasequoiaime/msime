// 在调用方提供的合成临时目录中直接调用原会话存储；用于 Go/Rust 互读、原始字节和刷新锁验收。
use msime_client_services::account::{
    has_saved_anonymous_identity, AccountError, AccountSessionFileLayout, AccountSessionStorage,
    AnonymousIdentitySource, AnonymousSessionStorage, FileAccountSessionStorage,
    SavedAccountSession,
};
use serde::Serialize;
use serde_json::{json, Value};
use std::io::{BufRead, Read, Write};

fn outcome<T: Serialize>(result: Result<T, AccountError>) -> Value {
    match result {
        Ok(value) => json!({"value": value}),
        Err(error) => json!({"error": error.code()}),
    }
}

fn main() {
    let stdin = std::io::stdin();
    let mut reader = stdin.lock();
    let mut line = String::new();
    reader.read_line(&mut line).expect("合成输入行");
    let input: Value = serde_json::from_str(&line).expect("合成文件操作");
    let layout = match input["layout"].as_str().unwrap_or("native") {
        "native" => AccountSessionFileLayout::Native,
        "apple" => AccountSessionFileLayout::Apple,
        _ => panic!("未知合成布局"),
    };
    let directory = input["directory"].as_str().expect("合成目录");
    let store = FileAccountSessionStorage::new(directory, layout);
    let anonymous = AnonymousSessionStorage::new(directory);
    let result = match input["op"].as_str().expect("操作") {
        "load" => outcome(store.load()),
        "save" => {
            let saved: SavedAccountSession =
                serde_json::from_value(input["session"].clone()).expect("合成会话");
            outcome(store.save(&saved))
        }
        "clear" => outcome(store.clear()),
        "anonymous_load" => outcome(anonymous.load()),
        "anonymous_save" => {
            let saved: SavedAccountSession =
                serde_json::from_value(input["session"].clone()).expect("合成匿名会话");
            outcome(anonymous.save(&saved))
        }
        "anonymous_clear" => outcome(anonymous.clear()),
        "identity_saved" => outcome(has_saved_anonymous_identity(
            AnonymousIdentitySource::Directory(std::path::Path::new(directory)),
        )),
        "load_key" => outcome(store.load_clipboard_keystore()),
        "save_key" => {
            outcome(store.save_clipboard_keystore(input["key"].as_str().expect("合成密钥串")))
        }
        "lock" => outcome(store.with_refresh_lock(|| {
            println!("locked");
            std::io::stdout()
                .flush()
                .map_err(|_| AccountError::Storage)?;
            reader
                .read_exact(&mut [0])
                .map_err(|_| AccountError::Storage)?;
            Ok(())
        })),
        _ => panic!("未知合成文件操作"),
    };
    serde_json::to_writer(std::io::stdout().lock(), &result).expect("记录合成文件结果");
}
