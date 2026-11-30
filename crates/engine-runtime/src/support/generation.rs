//! 下载词库的代次租约（[`GenerationLease`]），由 P1C-29 从 client-providers 的 `dictionary_updates.rs` 搬入：G1 会话和 host-api 的会话一样，在 Engine 打开资源文件之前占用自己读的那个下载代次，设置宿主回收旧版本时不会删掉会话还在读的目录。
//!
//! 锁的是 `<state>/dictionary-updates/generations/<代次>.lock`，用 [`crate::support::lock`] 取共享锁：与 client-base 的 `file_lock` 锁的是同一个文件、同一种锁（Unix 上是 `flock`，Windows 上是 `LockFileEx`），所以 client-providers 的 `remove_old_versions` 取独占锁时照样被会话持着的共享锁挡住。client-providers 在原来的路径上 re-export 这里的 [`lease`]、[`lease_read_only`] 和 [`GenerationLease`]，它的 `root` 委托给 [`root`]。

use crate::support::lock::{self, FileLock};
use std::path::{Path, PathBuf};

/// 词库独立更新在状态目录下的目录名。
pub const ROOT_DIRECTORY: &str = "dictionary-updates";
/// 下载代次（和各版本的清单、锁文件）在 [`ROOT_DIRECTORY`] 下的目录名。
pub const GENERATIONS_DIRECTORY: &str = "generations";

/// 词库独立更新的目录：`<state>/dictionary-updates`。
pub fn root(state: &Path) -> PathBuf {
    state.join(ROOT_DIRECTORY)
}

/// `name` 是不是一个下载代次的目录名：64 个十六进制字符。
pub fn is_generation(name: &str) -> bool {
    name.len() == 64 && name.bytes().all(|b| b.is_ascii_hexdigit())
}

/// 会话占用一个下载代次的凭证：持有期间这个版本的 `generations/<代次>.lock` 上有一把共享锁，client-providers 的 `check` 回收旧版本时取不到独占锁就不删它。锁文件只建不换：清单 `<代次>.json` 重装同一版本时会被整份替换，锁在它上面会落到旧文件上。
#[must_use]
#[derive(Debug)]
pub struct GenerationLease {
    _lock: FileLock,
}

/// 输入宿主建会话时调用，凭证跟着会话一起结束。会话的资源不是下载代次（随包资源、鸿蒙键盘自己的镜像）或者锁文件建不了时为 `None`，不影响建会话。
pub fn lease(state: &Path, resources: &Path) -> Option<GenerationLease> {
    let (generations, name) = generation_of(state, resources)?;
    let file = lock::open_private_lock_file(&generations.join(format!("{name}.lock"))).ok()?;
    Some(GenerationLease {
        _lock: FileLock::try_shared(file).ok()??,
    })
}

/// [`lease`]，但只读打开已有的 `<代次>.lock`，不建：给对状态目录没有写权限的输入宿主用（iOS 键盘没有完全访问）。锁文件是装这个代次的 App 建的；不在时为 `None`，调用方不能在没有凭证的情况下用这个代次。
pub fn lease_read_only(state: &Path, resources: &Path) -> Option<GenerationLease> {
    let (generations, name) = generation_of(state, resources)?;
    let file =
        lock::open_existing_lock_file_read_only(&generations.join(format!("{name}.lock"))).ok()?;
    Some(GenerationLease {
        _lock: FileLock::try_shared(file).ok()??,
    })
}

/// `resources` 规范化之后正好是 `state` 下 `generations/` 里的一个代次目录时，返回规范化的 `generations/` 和代次名。
fn generation_of(state: &Path, resources: &Path) -> Option<(PathBuf, String)> {
    let generations = std::fs::canonicalize(root(state).join(GENERATIONS_DIRECTORY)).ok()?;
    let resources = std::fs::canonicalize(resources).ok()?;
    let name = resources.file_name()?.to_str()?;
    if resources.parent()? != generations || !is_generation(name) {
        return None;
    }
    let name = name.to_owned();
    Some((generations, name))
}
