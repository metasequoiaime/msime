//! 安装包装在资源目录旁边的可选数据表（英文音标、外语读音、单字和单词的英文释义）去哪里找。
//!
//! 它们不属于词库发布，放在 `resources` 的兄弟目录里。词库在线更新后，会话的资源目录换成状态目录下的 `dictionary-updates/generations/<代次>/`，那里只有词库文件，旁边没有这些表，要回到更新记录里的安装包目录去找。

use msime_client_providers::dictionary_updates;
use std::path::{Path, PathBuf};

/// `relative` 指的表：先找活动资源旁的；活动资源是下载的词库代次时再找安装包资源旁的；最后找宿主显式给出的补充目录（资源包的根）。
pub(crate) fn find(
    resources: &Path,
    supplementary_resources: Option<&Path>,
    relative: &Path,
) -> Option<PathBuf> {
    let installed = |root: &Path| Some(root.join(relative)).filter(|path| path.is_file());
    resources
        .parent()
        .and_then(installed)
        .or_else(|| {
            bundled_beside_update(resources)
                .iter()
                .find_map(|bundled| installed(bundled.parent()?))
        })
        .or_else(|| supplementary_resources.and_then(installed))
}

/// `resources` 在 `dictionary-updates/` 下时，更新记录里的安装包资源目录；否则为空。
///
/// 这里只要安装位置，不按词库锁校验记录：应用升级换锁后，已经开着的会话仍可能用着旧代次。
fn bundled_beside_update(resources: &Path) -> Vec<PathBuf> {
    resources
        .ancestors()
        .find(|path| {
            path.file_name()
                .is_some_and(|name| name == "dictionary-updates")
        })
        .and_then(Path::parent)
        .map(dictionary_updates::recorded_bundled_directories)
        .unwrap_or_default()
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    const TABLE: &str = "word-glosses/zh-en.db";

    fn table(root: &Path) -> PathBuf {
        let path = root.join(TABLE);
        std::fs::create_dir_all(path.parent().unwrap()).unwrap();
        std::fs::write(&path, b"").unwrap();
        path
    }

    #[test]
    fn an_updated_dictionary_still_finds_the_tables_of_the_installation() {
        let root = tempfile::tempdir().unwrap();
        let state = root.path().join("state");
        let generation = state.join("dictionary-updates/generations/generation");
        std::fs::create_dir_all(&generation).unwrap();
        let bundled = root.path().join("server/resources");
        let beside_bundle = table(&root.path().join("server"));
        let packs = root.path().join("resource-packs");
        let downloaded = table(&packs);
        let find = |resources: &Path, packs| find(resources, packs, Path::new(TABLE));

        assert_eq!(find(&bundled, Some(&packs)), Some(beside_bundle.clone()));
        // 没有更新记录时只剩补充目录。
        assert_eq!(find(&generation, None), None);
        assert_eq!(find(&generation, Some(&packs)), Some(downloaded.clone()));

        msime_client_core::file_lock::replace_private_file(
            state.join("dictionary-updates/installed.json"),
            &serde_json::to_vec(
                &json!({"active": {"bundled_resources": bundled}, "previous": null}),
            )
            .unwrap(),
        )
        .unwrap();
        assert_eq!(find(&generation, None), Some(beside_bundle.clone()));
        assert_eq!(find(&generation, Some(&packs)), Some(beside_bundle));
        // 不在下载代次里的资源目录不看更新记录。
        assert_eq!(find(&state.join("custom/resources"), None), None);

        std::fs::remove_dir_all(root.path().join("server")).unwrap();
        assert_eq!(find(&generation, Some(&packs)), Some(downloaded));
    }
}
