//! 硬链接计数检查；client-base 的 `file_lock` 原样接回 [`has_single_link`]，旧路径照旧可用。

use std::fs::File;
use std::io;

/// 已打开的文件是否只有一个硬链接。私有文件被硬链接到别处时，写它就会改到链接另一端的文件，打开后用这个拒绝。
///
/// 放在这个公开模块里，是为了工作区各处共用同一份按平台的实现：Windows 上标准库的 `number_of_links` 还是不稳定特性，此前四个 crate 各抄一份，在 Windows 上一起编译失败。
#[cfg(unix)]
pub fn has_single_link(file: &File) -> io::Result<bool> {
    use std::os::unix::fs::MetadataExt;
    Ok(file.metadata()?.nlink() == 1)
}

/// 已打开的文件是否只有一个硬链接；见 Unix 版的说明。
#[cfg(windows)]
pub fn has_single_link(file: &File) -> io::Result<bool> {
    Ok(winapi_util::file::information(file)?.number_of_links() == 1)
}

/// 没有硬链接计数可读的平台一律按单链接处理。
#[cfg(not(any(unix, windows)))]
pub fn has_single_link(_: &File) -> io::Result<bool> {
    Ok(true)
}
