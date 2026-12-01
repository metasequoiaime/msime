use msime_client_core::preferences::Preferences;
use msime_host_api::{
    msime_client_create, msime_client_destroy, msime_client_string_free,
    msime_client_update_preferences,
};
use serde_json::json;
use std::ffi::CStr;

// 只在真实 C ABI 的指针读取与配对释放中局部允许 unsafe。
#[allow(unsafe_code)]
fn call(document: &serde_json::Value) -> serde_json::Value {
    let bytes = serde_json::to_vec(document).unwrap();
    // 字节在调用期间有效，返回值只由本次 ABI 配对释放。
    unsafe {
        let raw = msime_client_create(bytes.as_ptr(), bytes.len());
        assert!(!raw.is_null());
        let reply = CStr::from_ptr(raw).to_bytes().to_vec();
        msime_client_string_free(raw);
        serde_json::from_slice(&reply).unwrap()
    }
}

// TIP 建完会话紧接着套用户当前的偏好快照（`HostSessionStart.h` 的 `create_host_session`）。快照和 runtime-options.json 里的偏好不同，空闲的会话就地重建 Engine。
#[allow(unsafe_code)]
fn update_preferences(session: u64, preferences: &serde_json::Value) -> serde_json::Value {
    let snapshot =
        json!({"format_version": 1, "revision": 1, "preferences": preferences}).to_string();
    unsafe {
        let raw = msime_client_update_preferences(session, snapshot.as_ptr(), snapshot.len());
        assert!(!raw.is_null());
        let reply = CStr::from_ptr(raw).to_bytes().to_vec();
        msime_client_string_free(raw);
        serde_json::from_slice(&reply).unwrap()
    }
}

// 销毁也必须在创建会话的同一线程上完成。
#[allow(unsafe_code)]
fn destroy(session: u64) -> serde_json::Value {
    unsafe {
        let raw = msime_client_destroy(session);
        assert!(!raw.is_null());
        let reply = CStr::from_ptr(raw).to_bytes().to_vec();
        msime_client_string_free(raw);
        serde_json::from_slice(&reply).unwrap()
    }
}

#[test]
fn session_creation_and_rebuild_fit_a_96_kib_thread_stack() {
    const CHILD: &str = "MSIME_HOST_OPTIONS_SMALL_STACK_CHILD";
    const COMPLETE: &str = "HOST_OPTIONS_SMALL_STACK_OK";
    if std::env::var_os(CHILD).is_none() {
        // 栈溢出会终止进程；隔离在子进程里，父测试仍能报告真实失败。
        let output = std::process::Command::new(std::env::current_exe().unwrap())
            .args([
                "--exact",
                "session_creation_and_rebuild_fit_a_96_kib_thread_stack",
                "--nocapture",
            ])
            .env(CHILD, "1")
            .output()
            .unwrap();
        assert!(
            output.status.success(),
            "small-stack child failed: {}\n{}",
            output.status,
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(String::from_utf8_lossy(&output.stdout).contains(COMPLETE));
        return;
    }

    // Unreal 编辑器闪屏线程整条栈 128 KiB，栈底 12 KiB 是保护区，TIP 进来时 MSCTF、user32 和 UE 的窗口过程已经用掉约 8 KiB（#11893 第四轮的 dmp）；96 KiB 比它剩给我们的还紧一些。建会话的构造链和重建 Engine 那条链在 release 下各自就要 100 KiB 上下。这条测试钉的是：建会话和紧接着因偏好不同而重建 Engine 在这么小的线程栈上都要跑得通，靠的是 C ABI 的总入口 `response` 在剩余栈不够时切到自己的栈上，而不是靠不断削帧。
    let defaults = serde_json::to_value(Preferences::default()).unwrap();
    let document = json!({
        "api_version": 999,
        "resources": "synthetic-resources",
        "user_data": "synthetic-user",
        "cache": "synthetic-cache",
        "dictionaries": "synthetic-dictionaries",
        "preferences": defaults,
    });
    let root = tempfile::tempdir().unwrap();
    for name in ["resources", "user", "cache", "dictionaries"] {
        std::fs::create_dir(root.path().join(name)).unwrap();
    }
    // 空资源目录会跳过 SQLite 打开路径；使用合成词库覆盖真实装机时的构造深度。
    for directory in ["resources", "dictionaries"] {
        rusqlite::Connection::open(root.path().join(directory).join("msime-pinyin.db"))
            .unwrap()
            .execute_batch(
                "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
                 INSERT INTO tbl_2_n VALUES('ni','n','合成',100);
                 CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);",
            )
            .unwrap();
    }
    let mut valid = document.clone();
    valid["api_version"] = json!(1);
    for (field, directory) in [
        ("resources", "resources"),
        ("user_data", "user"),
        ("cache", "cache"),
        ("dictionaries", "dictionaries"),
    ] {
        valid[field] = json!(root.path().join(directory));
    }
    std::thread::Builder::new()
        .stack_size(96 * 1024)
        .spawn(move || {
            // API 版本在完整配置解析后检查；用拒绝路径避免访问真实词库和用户目录。
            assert_eq!(
                call(&document),
                json!({"ok": false, "error": "unsupported host API version"})
            );
            // 不能只验解析后的拒绝路径：真实编辑器还会在同一小栈上构造引擎会话。
            let created = call(&valid);
            assert_eq!(created["ok"], true, "{created}");
            let session = created["value"]["session"].as_u64().unwrap();
            // #11893 第四轮：建会话切了栈，紧接着的这次更新在宿主栈上重建 Engine，照样溢出。
            let mut preferences = serde_json::to_value(Preferences::default()).unwrap();
            preferences["learning"] = json!(false);
            let updated = update_preferences(session, &preferences);
            assert_eq!(updated["ok"], true, "{updated}");
            assert_eq!(destroy(session)["ok"], true);
            let mut unknown_edition = document;
            unknown_edition["edition"] = json!("synthetic-unknown-edition");
            assert_eq!(
                call(&unknown_edition),
                json!({"ok": false, "error": "invalid options document"})
            );
        })
        .unwrap()
        .join()
        .unwrap();
    println!("{COMPLETE}");
}
