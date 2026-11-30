//! 保持旧公开路径的租约与回收方的独占文件锁互斥；完整旧代次回收场景另由 dictionary_updates 单元测试覆盖。
use msime_client_base::file_lock::{self, ScopedFileLock};
use msime_client_providers::dictionary_updates::{lease, lease_read_only, GenerationLease};

#[test]
fn reexported_generation_lease_excludes_the_cleanup_lock() {
    let state = tempfile::tempdir().unwrap();
    let folder = state.path().join("dictionary-updates/generations");
    let name = "b".repeat(64);
    let resources = folder.join(&name);
    std::fs::create_dir_all(&resources).unwrap();
    let path = folder.join(format!("{name}.lock"));
    for read_only in [false, true] {
        let session: GenerationLease = if read_only {
            lease_read_only(state.path(), &resources)
        } else {
            lease(state.path(), &resources)
        }
        .unwrap();
        assert!(
            ScopedFileLock::try_exclusive(file_lock::open_private_lock_file(&path).unwrap())
                .unwrap()
                .is_none()
        );
        drop(session);
        assert!(
            ScopedFileLock::try_exclusive(file_lock::open_private_lock_file(&path).unwrap())
                .unwrap()
                .is_some()
        );
    }
}
