//! 文件戳：会话按它判断包清单、授权文件和设置文件变没变，不必每次都读文件。由 P1C-20 从 host-api 的 `key_sound` 搬来，host-api 的 `key_sound` 原样 re-export。

use std::path::PathBuf;
use std::time::SystemTime;

/// What a pack's manifest looked like when its settings were taken: its modification time, length and (on Unix) inode, or `None` when there was none. Importing a pack again writes a new manifest and removing it takes the manifest away, so a changed stamp is how a session notices either without reading the pack.
pub type PackStamp = Option<(Option<SystemTime>, u64, u64)>;

pub fn stamp(path: Option<PathBuf>) -> PackStamp {
    let metadata = std::fs::symlink_metadata(path?).ok()?;
    #[cfg(unix)]
    let inode = std::os::unix::fs::MetadataExt::ino(&metadata);
    #[cfg(not(unix))]
    let inode = 0;
    Some((metadata.modified().ok(), metadata.len(), inode))
}
