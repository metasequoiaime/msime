//! 作用域文件锁：打开锁文件和取共享、独占锁，语义与 client-base 的 `file_lock` 相同，锁的是同一个文件、用的是同一种锁，所以两边互相排斥。
//!
//! engine-runtime 不能依赖 client-base，这里照引擎词库维护租约（`crates/engine/src/access.rs`）的做法另留一份按目标分开的实现：标准库的文件锁只出现在标有 `#[cfg(not(target_os = "android"))]` 的函数里，Android 上标准库没有可用的 `File::lock`（直接失败而不是等待），那里用 rustix 的 `flock` 孪生函数。`scripts/test-file-locking-goes-through-client-core.py` 按函数的这条属性认出它们。Unix 上标准库的文件锁就是 `flock`，Windows 上是 `LockFileEx`，与 client-base 的一致。

use std::fs::{File, OpenOptions};
use std::io;
use std::path::Path;

/// 取得的作用域文件锁，共享或独占。Unix 上在守卫结束时显式解锁，复制或继承下去的描述符不能延长互斥；其他平台靠关闭文件释放，与 client-base 的 `ScopedFileLock` 相同。
#[must_use]
#[derive(Debug)]
pub struct FileLock {
    file: File,
}

impl FileLock {
    /// 等到取得共享锁为止。
    pub fn shared(file: File) -> io::Result<Self> {
        lock_shared(&file)?;
        Ok(Self { file })
    }

    /// 等到取得独占锁为止。
    pub fn exclusive(file: File) -> io::Result<Self> {
        lock_exclusive(&file)?;
        Ok(Self { file })
    }

    /// 不等待地取共享锁；`None` 表示有人持着独占锁。
    pub fn try_shared(file: File) -> io::Result<Option<Self>> {
        Ok(try_shared(&file)?.then_some(Self { file }))
    }

    /// 不等待地取独占锁；`None` 表示有人持着锁（共享或独占）。
    pub fn try_exclusive(file: File) -> io::Result<Option<Self>> {
        Ok(try_exclusive(&file)?.then_some(Self { file }))
    }

    /// 持锁的那个文件，用来读写锁文件自身的数据；调用方不得手动解锁。
    pub fn file(&self) -> &File {
        &self.file
    }
}

#[cfg(unix)]
impl Drop for FileLock {
    fn drop(&mut self) {
        // The lock belongs to the open file description, which a forked child may still share; unlock explicitly so that copy does not keep it.
        let _ = unlock(&self.file);
    }
}

/// 读写打开锁文件，不在时建出来（权限按进程的 umask），与 client-base 的 `file_lock::open_lock_file` 相同：路径上任何一级是符号链接（受信任的系统别名除外）就拒绝，最后一级不跟随符号链接，打开的不是只有一个硬链接的普通文件也拒绝。
pub fn open_lock_file(path: &Path) -> io::Result<File> {
    ensure_regular(secure_lock_file_options(path)?.open(path)?)
}

/// [`open_lock_file`]，但新建的文件在 Unix 上只有属主能读写（0600），与 client-base 的 `file_lock::open_private_lock_file` 相同。
pub fn open_private_lock_file(path: &Path) -> io::Result<File> {
    let options = secure_lock_file_options(path)?;
    #[cfg(unix)]
    let options = {
        use std::os::unix::fs::OpenOptionsExt;
        let mut options = options;
        options.mode(0o600);
        options
    };
    ensure_regular(options.open(path)?)
}

/// 只读打开已有的锁文件，不建、不跟随符号链接，与 client-base 的 `file_lock::open_existing_lock_file_read_only` 相同：给对锁文件所在目录没有写权限、只取共享锁的一方用，flock 不要求描述符可写，取到的锁与读写打开的一方是同一把。文件不在是 `NotFound`。
pub fn open_existing_lock_file_read_only(path: &Path) -> io::Result<File> {
    msime_path_trust::reject_symlinked_components(path)?;
    let mut options = OpenOptions::new();
    options.read(true);
    no_follow(&mut options);
    ensure_regular(options.open(path)?)
}

fn secure_lock_file_options(path: &Path) -> io::Result<OpenOptions> {
    msime_path_trust::reject_symlinked_components(path)?;
    let mut options = OpenOptions::new();
    options.read(true).write(true).create(true).truncate(false);
    no_follow(&mut options);
    Ok(options)
}

fn no_follow(options: &mut OpenOptions) {
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        // A user-controlled FIFO must not block the caller while it is opened.
        options.custom_flags(libc::O_NOFOLLOW | libc::O_CLOEXEC | libc::O_NONBLOCK);
    }
    #[cfg(windows)]
    {
        use std::os::windows::fs::OpenOptionsExt;
        const FILE_FLAG_OPEN_REPARSE_POINT: u32 = 0x0020_0000;
        options.custom_flags(FILE_FLAG_OPEN_REPARSE_POINT);
    }
    #[cfg(not(any(unix, windows)))]
    let _ = options;
}

fn ensure_regular(file: File) -> io::Result<File> {
    if !file.metadata()?.is_file() || !super::links::has_single_link(&file)? {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "lock file is not a single-link regular file",
        ));
    }
    Ok(file)
}

#[cfg(not(target_os = "android"))]
fn lock_shared(file: &File) -> io::Result<()> {
    file.lock_shared()
}

#[cfg(target_os = "android")]
fn lock_shared(file: &File) -> io::Result<()> {
    blocking_flock(file, rustix::fs::FlockOperation::LockShared)
}

#[cfg(not(target_os = "android"))]
fn lock_exclusive(file: &File) -> io::Result<()> {
    file.lock()
}

#[cfg(target_os = "android")]
fn lock_exclusive(file: &File) -> io::Result<()> {
    blocking_flock(file, rustix::fs::FlockOperation::LockExclusive)
}

#[cfg(target_os = "android")]
fn blocking_flock(file: &File, operation: rustix::fs::FlockOperation) -> io::Result<()> {
    loop {
        match rustix::fs::flock(file, operation) {
            Ok(()) => return Ok(()),
            Err(rustix::io::Errno::INTR) => continue,
            Err(error) => return Err(error.into()),
        }
    }
}

/// 假是被占用，不是出错；从不等待。
#[cfg(not(target_os = "android"))]
fn try_shared(file: &File) -> io::Result<bool> {
    match file.try_lock_shared() {
        Ok(()) => Ok(true),
        Err(std::fs::TryLockError::WouldBlock) => Ok(false),
        Err(std::fs::TryLockError::Error(error)) => Err(error),
    }
}

#[cfg(target_os = "android")]
fn try_shared(file: &File) -> io::Result<bool> {
    try_flock(file, rustix::fs::FlockOperation::NonBlockingLockShared)
}

/// 假是被占用，不是出错；从不等待。
#[cfg(not(target_os = "android"))]
fn try_exclusive(file: &File) -> io::Result<bool> {
    match file.try_lock() {
        Ok(()) => Ok(true),
        Err(std::fs::TryLockError::WouldBlock) => Ok(false),
        Err(std::fs::TryLockError::Error(error)) => Err(error),
    }
}

#[cfg(target_os = "android")]
fn try_exclusive(file: &File) -> io::Result<bool> {
    try_flock(file, rustix::fs::FlockOperation::NonBlockingLockExclusive)
}

#[cfg(target_os = "android")]
fn try_flock(file: &File, operation: rustix::fs::FlockOperation) -> io::Result<bool> {
    match rustix::fs::flock(file, operation) {
        Ok(()) => Ok(true),
        Err(rustix::io::Errno::WOULDBLOCK | rustix::io::Errno::INTR) => Ok(false),
        Err(error) => Err(error.into()),
    }
}

#[cfg(all(unix, not(target_os = "android")))]
fn unlock(file: &File) -> io::Result<()> {
    file.unlock()
}

#[cfg(target_os = "android")]
fn unlock(file: &File) -> io::Result<()> {
    rustix::fs::flock(file, rustix::fs::FlockOperation::Unlock).map_err(Into::into)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[cfg(unix)]
    #[test]
    fn shared_locks_coexist_and_exclude_an_exclusive_one() {
        let root = tempfile::tempdir().unwrap();
        let path = root.path().join("scope.lock");
        let first = FileLock::try_shared(open_lock_file(&path).unwrap())
            .unwrap()
            .unwrap();
        let second = FileLock::try_shared(open_lock_file(&path).unwrap())
            .unwrap()
            .unwrap();
        assert!(FileLock::try_exclusive(open_lock_file(&path).unwrap())
            .unwrap()
            .is_none());
        drop(first);
        drop(second);
        let exclusive = FileLock::exclusive(open_lock_file(&path).unwrap()).unwrap();
        assert!(FileLock::try_shared(open_lock_file(&path).unwrap())
            .unwrap()
            .is_none());
        drop(exclusive);
        assert!(FileLock::try_exclusive(open_lock_file(&path).unwrap())
            .unwrap()
            .is_some());
    }

    #[cfg(unix)]
    #[test]
    fn a_private_lock_file_is_created_owner_only() {
        use std::os::unix::fs::PermissionsExt;

        let root = tempfile::tempdir().unwrap();
        let path = root.path().join("lease.lock");
        let file = open_private_lock_file(&path).unwrap();
        assert_eq!(file.metadata().unwrap().permissions().mode() & 0o777, 0o600);
    }

    #[cfg(unix)]
    #[test]
    fn the_read_only_open_shares_the_lock_and_creates_nothing() {
        let root = tempfile::tempdir().unwrap();
        let path = root.path().join("scope.lock");
        assert_eq!(
            open_existing_lock_file_read_only(&path).unwrap_err().kind(),
            io::ErrorKind::NotFound
        );
        assert!(!path.exists());
        let writer = FileLock::exclusive(open_lock_file(&path).unwrap()).unwrap();
        assert!(
            FileLock::try_shared(open_existing_lock_file_read_only(&path).unwrap())
                .unwrap()
                .is_none()
        );
        drop(writer);
        let reader = FileLock::try_shared(open_existing_lock_file_read_only(&path).unwrap())
            .unwrap()
            .unwrap();
        assert!(FileLock::try_exclusive(open_lock_file(&path).unwrap())
            .unwrap()
            .is_none());
        drop(reader);
    }

    #[cfg(unix)]
    #[test]
    fn lock_files_refuse_symlinks_and_hard_links() {
        use std::os::unix::fs::symlink;

        let outside = tempfile::tempdir().unwrap();
        let root = tempfile::tempdir().unwrap();
        let target = outside.path().join("outside.lock");
        std::fs::write(&target, b"synthetic-lock-target").unwrap();
        let linked = root.path().join("symlinked.lock");
        symlink(&target, &linked).unwrap();
        assert!(open_lock_file(&linked).is_err());
        assert!(open_private_lock_file(&linked).is_err());
        assert!(open_existing_lock_file_read_only(&linked).is_err());
        let hard = root.path().join("hard.lock");
        std::fs::hard_link(&target, &hard).unwrap();
        assert!(open_lock_file(&hard).is_err());
        assert!(open_private_lock_file(&hard).is_err());
        assert!(open_existing_lock_file_read_only(&hard).is_err());
        assert_eq!(std::fs::read(&target).unwrap(), b"synthetic-lock-target");
    }

    #[cfg(unix)]
    #[test]
    fn a_finished_guard_releases_the_lock_held_through_a_duplicate() {
        let root = tempfile::tempdir().unwrap();
        let path = root.path().join("scope.lock");
        let held = FileLock::exclusive(open_lock_file(&path).unwrap()).unwrap();
        let duplicate = held.file().try_clone().unwrap();
        drop(held);
        assert!(FileLock::try_exclusive(open_lock_file(&path).unwrap())
            .unwrap()
            .is_some());
        drop(duplicate);
    }
}
