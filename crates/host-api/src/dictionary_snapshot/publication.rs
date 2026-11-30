use super::{activate_with_publisher, response, ActivationRoot};
use serde::Serialize;
use std::ffi::c_char;
use std::path::{Path, PathBuf};

/// 维护租约内同步调用。JSON 与 Unix 目录描述符只在回调期间借用，1 表示已发布。
pub type SnapshotPublisher = unsafe extern "C" fn(*const u8, usize) -> i32;

#[derive(Serialize)]
struct BoundRoot {
    path: PathBuf,
    #[cfg(unix)]
    fd: std::os::fd::RawFd,
}

impl BoundRoot {
    fn new(root: &ActivationRoot) -> Result<Self, &'static str> {
        let path = canonical_path(&root.path)?;
        #[cfg(unix)]
        {
            use std::os::fd::{AsFd, AsRawFd};
            use std::os::unix::fs::MetadataExt;
            let named = path
                .metadata()
                .map_err(|_| "snapshot activation unavailable")?;
            let bound = root
                .directory
                .metadata()
                .map_err(|_| "snapshot activation unavailable")?;
            if (named.dev(), named.ino()) != (bound.dev(), bound.ino()) {
                return Err("snapshot activation directory changed");
            }
            Ok(Self {
                path,
                fd: root.directory.as_fd().as_raw_fd(),
            })
        }
        #[cfg(not(unix))]
        Ok(Self { path })
    }
}

fn canonical_path(path: &Path) -> Result<PathBuf, &'static str> {
    path.canonicalize()
        .map_err(|_| "snapshot activation unavailable")
}

#[derive(Serialize)]
struct PublicationRoots {
    resources: PathBuf,
    roots: [BoundRoot; 3],
}

impl PublicationRoots {
    fn new(roots: &[ActivationRoot], resources: &Path) -> Result<Self, &'static str> {
        let [user, cache, dictionaries] = roots else {
            return Err("snapshot activation directories unavailable");
        };
        Ok(Self {
            resources: canonical_path(resources)?,
            roots: [
                BoundRoot::new(user)?,
                BoundRoot::new(cache)?,
                BoundRoot::new(dictionaries)?,
            ],
        })
    }
}

/// 复核版本并合并 Engine 学习数据后，在维护租约内向 Go 借出已打开的目录。
///
/// # Safety
/// `expected` 指向 `length` 个可读字节。回调不得关闭或留存借用的描述符、
/// 留存输入指针、跨 C 边界展开栈，或重入快照与 Engine 入口。
#[no_mangle]
pub unsafe extern "C" fn msime_client_snapshot_activate_with_publisher(
    handle: u64,
    expected: *const u8,
    length: usize,
    publish: Option<SnapshotPublisher>,
) -> *mut c_char {
    response(|| {
        if expected.is_null() || length != 64 {
            return Err("invalid snapshot version".into());
        }
        let publish = publish.ok_or("missing snapshot publisher")?;
        let expected = std::str::from_utf8(unsafe { std::slice::from_raw_parts(expected, length) })
            .map_err(|_| "invalid snapshot version")?;
        activate_with_publisher(
            handle,
            expected,
            |active, staged, resources, staged_resources| {
                let active = PublicationRoots::new(active, resources)?;
                let staged = PublicationRoots::new(staged, staged_resources)?;
                let request = serde_json::to_vec(&(active, staged))
                    .map_err(|_| "invalid snapshot publication directories")?;
                let result = unsafe { publish(request.as_ptr(), request.len()) };
                msime_engine::close_cached_databases();
                if result != 1 {
                    return Err("snapshot activation failed");
                }
                Ok(())
            },
        )
        .map_err(Into::into)
    })
}
