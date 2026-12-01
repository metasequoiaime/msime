//! 编译期固定的翻译权重，复用资源包的下载、离线导入、取消和摘要校验。

use crate::resources::ResourceSet;
use std::sync::OnceLock;

/// 冷加载权重前核验固定摘要；每个读取块都检查取消，不加载清单之外的路径。
pub fn verified_model(
    state_root: &std::path::Path,
    cancelled: &dyn Fn() -> bool,
) -> Result<std::path::PathBuf, super::LocalModelError> {
    if cancelled() {
        return Err(super::LocalModelError::Cancelled);
    }
    let pack = super::ResourcePack::LocalTranslation;
    let name = &pack.set().artifacts[0].name;
    let path =
        super::installed_file(state_root, pack, name).ok_or(super::LocalModelError::InvalidRoot)?;
    let directory = path.parent().ok_or(super::LocalModelError::InvalidRoot)?;
    let set = super::installed_set(state_root, pack).ok_or(super::LocalModelError::InvalidRoot)?;
    super::verify_artifacts_with_cancel(directory, set, cancelled)?;
    Ok(path)
}

/// 锁文件：`source_commit` 和 `artifacts` 是下载用的那一版；`accepted_revisions` 是同一个文件在上游其他提交里的字节，导入和已装的模型也接受它们。
///
/// 上游每改一次聊天模板就重传一次 GGUF（模板写在文件头的元数据里），权重张量不变；我们的提示词不用这份模板（`local-translation` 的 `prompt.rs`）。国内用户从镜像站下的是上游当时的最新版，和下载用的那一版字节不同，只认一版时导入总是失败（#11909）。每一版仍按完整的长度和 SHA-256 校验，不接受锁文件之外的字节。
#[derive(serde::Deserialize)]
#[serde(deny_unknown_fields)]
struct TranslationLock {
    source_commit: String,
    artifacts: Vec<crate::resources::Artifact>,
    #[serde(default)]
    accepted_revisions: Vec<ResourceSet>,
}

/// 接受的每一版：下载用的那一版排第一，其余是锁文件的 `accepted_revisions`。每一版都是同名的那几个文件。
pub(super) fn accepted_sets() -> &'static [ResourceSet] {
    static SETS: OnceLock<Vec<ResourceSet>> = OnceLock::new();
    SETS.get_or_init(|| {
        let lock: TranslationLock = serde_json::from_str(include_str!(
            "../../../../resources/local-translation-model.lock.json"
        ))
        .expect("local translation model lock is valid");
        let mut sets = vec![ResourceSet {
            source_commit: lock.source_commit,
            artifacts: lock.artifacts,
        }];
        sets.extend(lock.accepted_revisions);
        let names = |set: &ResourceSet| {
            let mut names: Vec<String> = set
                .artifacts
                .iter()
                .map(|artifact| artifact.name.clone())
                .collect();
            names.sort_unstable();
            names
        };
        for set in &sets {
            set.validate()
                .expect("local translation model artifacts are valid");
            assert_eq!(
                names(set),
                names(&sets[0]),
                "every accepted local translation revision pins the same files"
            );
        }
        sets
    })
}

pub(super) fn set() -> &'static ResourceSet {
    &accepted_sets()[0]
}

#[cfg(test)]
mod tests {
    use super::super::*;

    #[test]
    fn verification_stops_during_hashing() {
        let root = tempfile::tempdir().unwrap();
        let bytes = vec![7u8; 32_768];
        fs::write(root.path().join("synthetic.gguf"), &bytes).unwrap();
        let set = ResourceSet {
            source_commit: "a".repeat(40),
            artifacts: vec![crate::resources::Artifact {
                name: "synthetic.gguf".into(),
                url: "https://example.invalid/synthetic.gguf".into(),
                size: bytes.len() as u64,
                sha256: hex::encode(Sha256::digest(&bytes)),
            }],
        };
        let calls = std::cell::Cell::new(0);
        assert!(matches!(
            verify_artifacts_with_cancel(root.path(), &set, &|| {
                calls.set(calls.get() + 1);
                calls.get() > 2
            }),
            Err(LocalModelError::Cancelled)
        ));
        assert_eq!(calls.get(), 3);
        verify_artifacts(root.path(), &set).unwrap();
    }

    /// 上游每改一次聊天模板就重传一次 GGUF，镜像站给的是当时的最新版（#11909）。锁文件接受的其他版本都是同名文件、钉在各自的完整提交上，字节各不相同；下载仍用第一版。
    #[test]
    fn the_lock_accepts_the_current_upstream_revision() {
        let pack = ResourcePack::LocalTranslation;
        let sets = pack.accepted_sets();
        assert!(std::ptr::eq(&sets[0], pack.set()));
        let current = sets
            .iter()
            .find(|set| set.source_commit == "7de4409f84a9d70e3a5e87b81e84883d49f77b58")
            .expect("the upstream revision mirrors serve is accepted");
        assert_eq!(current.artifacts.len(), 1);
        assert_eq!(current.artifacts[0].name, pack.set().artifacts[0].name);
        assert_eq!(current.artifacts[0].size, 573_126_848);
        assert_eq!(
            current.artifacts[0].sha256,
            "70891ec70dc7ab4205745a38307867c2881b99239f20327927633abfe4bc9ec6"
        );
        let mut digests: Vec<&str> = sets
            .iter()
            .map(|set| set.artifacts[0].sha256.as_str())
            .collect();
        digests.sort_unstable();
        digests.dedup();
        assert_eq!(digests.len(), sets.len());
        // 下载大小和导入提示仍按第一版。
        assert_eq!(pack.size(), pack.set().artifacts[0].size);
    }

    fn revision(commit: char, bytes: &[u8]) -> ResourceSet {
        ResourceSet {
            source_commit: commit.to_string().repeat(40),
            artifacts: vec![crate::resources::Artifact {
                name: "synthetic.gguf".into(),
                url: format!("https://example.invalid/{commit}/synthetic.gguf"),
                size: bytes.len() as u64,
                sha256: hex::encode(Sha256::digest(bytes)),
            }],
        }
    }

    /// 所选文件是后面某一版的字节时，导入装的就是那一版，`msime-model.json` 记的也是那一版，之后按它判断已安装和冷加载校验。哪一版的长度都不对时，报下载用的那一版缺哪个文件。
    #[test]
    fn import_takes_whichever_accepted_revision_the_file_is() {
        let root = tempfile::tempdir().unwrap();
        let pinned = b"GGUF pinned revision".to_vec();
        let newer = b"GGUF newer revision with a longer template".to_vec();
        let sets = [revision('a', &pinned), revision('b', &newer)];
        let file = root.path().join("downloaded-from-a-mirror.gguf");
        fs::write(&file, &newer).unwrap();
        let cancel = AtomicBool::new(false);
        let (set, _) = import_source(&sets, std::slice::from_ref(&file), &cancel).unwrap();
        assert!(std::ptr::eq(set, &sets[1]));

        let manifest = ResourcePack::LocalTranslation.manifest_for(set);
        assert!(std::ptr::eq(
            matching_set_in(&sets, &manifest).unwrap(),
            &sets[1]
        ));
        let mut other = manifest.clone();
        other["artifacts"][0]["sha256"] = Value::String("0".repeat(64));
        assert!(matching_set_in(&sets, &other).is_none());

        fs::write(&file, b"GGUF some other quantization").unwrap();
        match import_source(&sets, &[file], &cancel) {
            Err(LocalModelError::MissingImportFile(name)) => assert_eq!(name, "synthetic.gguf"),
            other => panic!("{:?}", other.map(|(set, _)| set.source_commit.clone())),
        }
    }

    /// 长度对得上某一版、内容却不是它时不装，报摘要不对，不当成「缺文件」再去试别的版本。
    #[test]
    fn a_file_of_the_right_length_with_other_bytes_is_rejected() {
        let root = tempfile::tempdir().unwrap();
        let newer = b"GGUF newer revision".to_vec();
        let sets = [revision('a', b"GGUF pinned"), revision('b', &newer)];
        let first = root.path().join("first.gguf");
        let second = root.path().join("second.gguf");
        let tampered = vec![b'x'; newer.len()];
        fs::write(&first, &tampered).unwrap();
        fs::write(&second, &tampered).unwrap();
        assert!(matches!(
            import_source(&sets, &[first, second], &AtomicBool::new(false)),
            Err(LocalModelError::ChecksumMismatch(_))
        ));
    }

    #[test]
    fn translation_pack_is_missing_until_verified_import() {
        let root = tempfile::tempdir().unwrap();
        let pack = ResourcePack::LocalTranslation;
        assert_eq!(ResourcePack::from_id("local-translation"), Some(pack));
        assert_eq!(pack.size(), 573_123_200);
        assert!(pack.schemes().is_empty());
        assert!(verify_installed(root.path(), pack).is_err());
        let file = root.path().join("synthetic.gguf");
        fs::write(&file, b"GGUFsynthetic untrusted weights").unwrap();
        assert!(import(
            root.path(),
            pack,
            &[file],
            &mut |_| {},
            &AtomicBool::new(false)
        )
        .is_err());
        assert!(verify_installed(root.path(), pack).is_err());
        assert!(installed_file(root.path(), pack, &pack.set().artifacts[0].name).is_none());
    }
}
