//! 词库快照发布所需的维护租约与已打开目录。

use std::path::{Path, PathBuf};

use serde::Serialize;
use sha2::{Digest, Sha256};

use crate::{access, DictionaryAccess, EngineError, Result, RuntimePaths, SchemeSet, SchemeType};
use crate::{Session, SessionOptions};

use super::snapshot::carry_learning;

#[derive(Serialize)]
struct BoundDirectory {
    path: PathBuf,
    #[cfg(unix)]
    fd: std::os::fd::RawFd,
    #[cfg(unix)]
    #[serde(skip)]
    file: std::fs::File,
}

impl BoundDirectory {
    fn open(path: &Path, lease: Option<&DictionaryAccess>) -> Result<Self> {
        msime_path_trust::reject_symlinked_components(path)?;
        let directory = match lease {
            Some(lease) => lease.directory(path)?,
            None => access::open_root(path)?,
        };
        #[cfg(unix)]
        let bound = {
            use std::os::fd::AsRawFd;
            Self {
                path: path.canonicalize()?,
                fd: directory.as_raw_fd(),
                file: directory,
            }
        };
        #[cfg(not(unix))]
        let bound = Self {
            path: directory.canonicalize()?,
        };
        bound.check(path)?;
        Ok(bound)
    }

    fn check(&self, path: &Path) -> Result<()> {
        if self.path != path.canonicalize()? {
            return Err(EngineError::failed("snapshot activation directory changed"));
        }
        #[cfg(unix)]
        {
            use std::os::unix::fs::MetadataExt;
            let named = std::fs::metadata(path)?;
            let bound = self.file.metadata()?;
            if (named.dev(), named.ino()) != (bound.dev(), bound.ino()) {
                return Err(EngineError::failed("snapshot activation directory changed"));
            }
        }
        Ok(())
    }
}

/// 换入时提供给宿主的资源路径与三个可写根；Unix 目录描述符只供回调借用。
#[derive(Serialize)]
pub struct PublicationRoots {
    resources: PathBuf,
    roots: [BoundDirectory; 3],
}

impl PublicationRoots {
    fn open(paths: &RuntimePaths, lease: Option<&DictionaryAccess>) -> Result<Self> {
        Ok(Self {
            resources: paths.resources.canonicalize()?,
            roots: [
                BoundDirectory::open(&paths.user_data, lease)?,
                BoundDirectory::open(&paths.cache, None)?,
                BoundDirectory::open(&paths.dictionaries, lease)?,
            ],
        })
    }

    fn check(&self, paths: &RuntimePaths) -> Result<()> {
        if self.resources != paths.resources.canonicalize()? {
            return Err(EngineError::failed("snapshot resources changed"));
        }
        for (root, path) in
            self.roots
                .iter()
                .zip([&paths.user_data, &paths.cache, &paths.dictionaries])
        {
            root.check(path)?;
        }
        Ok(())
    }
}

fn live_digest(paths: &RuntimePaths, roots: &PublicationRoots) -> Result<String> {
    let [user, cache, dictionaries] = &roots.roots;
    let mut hash = Sha256::new();
    hash.update(b"msime-host-dictionary-version-v1");
    for path in [
        &roots.resources,
        &user.path,
        &cache.path,
        &dictionaries.path,
    ] {
        let text = path
            .to_str()
            .ok_or_else(|| EngineError::invalid("invalid snapshot path"))?;
        hash.update((text.len() as u64).to_be_bytes());
        hash.update(text.as_bytes());
    }
    hash.update(crate::dictionary_state_revision(paths)?);
    Ok(hex::encode(hash.finalize()))
}

/// 复核活动代次、携带输入记录，并在独占租约内把目录交给发布者。
/// 发布者借用目录，只能在调用期间移动文件，失败时负责回滚。
pub fn activate(
    active: &RuntimePaths,
    staged: &RuntimePaths,
    expected: &str,
    schemes: SchemeSet,
    keep_local_learning: bool,
    publish: impl FnOnce(&[PublicationRoots; 2]) -> Result<()>,
) -> Result<()> {
    active.validate()?;
    staged.validate()?;
    let lease = access::maintenance(active)?;
    let current = PublicationRoots::open(active, Some(&lease))?;
    let replacement = PublicationRoots::open(staged, None)?;
    if current.resources != replacement.resources {
        return Err(EngineError::invalid("snapshot resources differ"));
    }
    for incoming in &replacement.roots {
        for live in
            std::iter::once(&current.resources).chain(current.roots.iter().map(|root| &root.path))
        {
            if incoming.path.starts_with(live) || live.starts_with(&incoming.path) {
                return Err(EngineError::invalid(
                    "snapshot staging overlaps active paths",
                ));
            }
        }
    }
    if live_digest(active, &current)? != expected {
        return Err(EngineError::failed("snapshot source changed"));
    }
    let mut options = SessionOptions::new(staged.clone());
    options.enabled_schemes = schemes;
    options.scheme = (0..=u8::MAX)
        .map_while(SchemeType::from_u8)
        .find(|scheme| schemes.contains(*scheme))
        .ok_or_else(|| EngineError::invalid("snapshot has no enabled schemes"))?;
    // 先探测替换后的会话；写入前后均关闭 SQLite，以便 Windows 移动文件。
    let probe = Session::new(options);
    let probe = match probe {
        Ok(probe) => probe,
        Err(error) => {
            crate::close_cached_databases();
            return Err(error);
        }
    };
    drop(probe);
    crate::close_cached_databases();
    let carried = carry_learning(active, staged, schemes, keep_local_learning);
    crate::close_cached_databases();
    carried.map_err(EngineError::failed)?;
    current.check(active)?;
    replacement.check(staged)?;
    publish(&[current, replacement])
}
