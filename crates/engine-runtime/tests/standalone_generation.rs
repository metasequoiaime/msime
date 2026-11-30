//! 独立会话与下载代次回收方使用同一把锁，租约跟随会话释放。
use msime_engine_runtime::session::standalone::{SessionUse, StandaloneSession};
use msime_engine_runtime::support::{
    generation,
    lock::{self, FileLock},
};
use serde_json::json;
use std::path::Path;

fn host(root: &Path, resources: &Path, read_only: bool) -> serde_json::Value {
    let preferences = msime_engine_runtime::prefs::typing::TypingPreferences::defaults(
        msime_engine_runtime::prefs::edition::EditionTyping::full(),
        msime_engine_runtime::platform::compiled_platform(),
    );
    for name in ["user", "cache", "dictionaries"] {
        std::fs::create_dir_all(root.join(name)).unwrap();
    }
    rusqlite::Connection::open(resources.join("msime-pinyin.db")).unwrap().execute_batch("CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER); CREATE TABLE tbl_2_z(key TEXT,jp TEXT,value TEXT,weight INTEGER); CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER); CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);").unwrap();
    json!({"api_version":1,"paths":{"resources":resources,"user_data":root.join("user"),"cache":root.join("cache"),"dictionaries":if read_only { resources.to_owned() } else { root.join("dictionaries") },"state":root},"preferences":{"doc":{"format_version":1,"revision":0,"preferences":preferences}},"surface":"desktop","host":{"read_only_state":read_only,"keyboard_reranker":false},"statistics":false})
}

#[test]
fn a_downloaded_generation_is_locked_until_the_session_is_dropped() {
    for read_only in [false, true] {
        let root = tempfile::tempdir().unwrap();
        let name = "a".repeat(64);
        let folder = generation::root(root.path()).join("generations");
        let resources = folder.join(&name);
        std::fs::create_dir_all(&resources).unwrap();
        let document = host(root.path(), &resources, read_only);
        let path = folder.join(format!("{name}.lock"));
        drop(lock::open_private_lock_file(&path).unwrap());
        #[cfg(unix)]
        if read_only {
            use std::os::unix::fs::PermissionsExt;
            std::fs::set_permissions(&folder, std::fs::Permissions::from_mode(0o500)).unwrap();
        }
        let (session, _) =
            StandaloneSession::open(&serde_json::to_vec(&document).unwrap(), SessionUse::Input)
                .unwrap();
        assert!(session.holds_generation_lease());
        assert!(
            FileLock::try_exclusive(lock::open_existing_lock_file_read_only(&path).unwrap())
                .unwrap()
                .is_none()
        );
        drop(session);
        assert!(
            FileLock::try_exclusive(lock::open_existing_lock_file_read_only(&path).unwrap())
                .unwrap()
                .is_some()
        );
        #[cfg(unix)]
        if read_only {
            use std::os::unix::fs::PermissionsExt;
            std::fs::set_permissions(&folder, std::fs::Permissions::from_mode(0o700)).unwrap();
        }
    }
}

#[test]
fn bundled_resources_do_not_take_a_downloaded_generation_lease() {
    let root = tempfile::tempdir().unwrap();
    let resources = root.path().join("resources");
    std::fs::create_dir(&resources).unwrap();
    let document = host(root.path(), &resources, false);
    let (session, _) =
        StandaloneSession::open(&serde_json::to_vec(&document).unwrap(), SessionUse::Preview)
            .unwrap();
    assert!(!session.holds_generation_lease());
    assert!(!generation::root(root.path()).exists());
}

#[test]
fn dictionary_maintenance_excludes_creation_and_session_drop_releases_access() {
    use msime_engine::DictionaryAccess;
    use msime_engine_runtime::session::standalone::StandaloneError;
    let root = tempfile::tempdir().unwrap();
    let resources = root.path().join("resources");
    std::fs::create_dir(&resources).unwrap();
    let document = host(root.path(), &resources, false);
    let bytes = serde_json::to_vec(&document).unwrap();
    let user = root.path().join("user");
    let dictionaries = root.path().join("dictionaries");
    let maintenance = DictionaryAccess::try_maintenance(&user, &dictionaries)
        .unwrap()
        .unwrap();
    assert!(matches!(
        StandaloneSession::open(&bytes, SessionUse::Input),
        Err(StandaloneError::DictionaryBusy)
    ));
    drop(maintenance);
    let (session, _) = StandaloneSession::open(&bytes, SessionUse::Input).unwrap();
    assert!(DictionaryAccess::try_maintenance(&user, &dictionaries)
        .unwrap()
        .is_none());
    drop(session);
    assert!(DictionaryAccess::try_maintenance(&user, &dictionaries)
        .unwrap()
        .is_some());
}
