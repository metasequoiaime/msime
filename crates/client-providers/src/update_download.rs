//! 把更新检查选出的安装包下载到本机并校验，供宿主在设置里「下载并安装」。
//!
//! 只负责下载：地址由发布页推出来，只认本仓库的发布；字节数和 SHA-256 来自同一次更新检查，缺一个都不下载，交由用户自己去发布页。换源和断点续传沿用 [`local_models::download_partial`]，国内先走项目镜像。校验签名、请求提权和启动安装程序是各平台宿主的事。
//!
//! 文件放在宿主给的更新目录下的 `installers/`，里面只留最近下载的那一个；没下完的部分在 `.partial-installer/`，下次接着下。

use crate::file_lock::{open_private_directory, open_private_lock_file_at, ScopedFileLock};
use crate::resources::Artifact;
use crate::voice::local_models::{self, Fetcher, HttpFetcher, LocalModelError};
use sha2::{Digest, Sha256};
use std::ffi::OsStr;
use std::fs::{self, File};
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicBool, Ordering};

const RELEASE_PAGE: &str = "https://github.com/metasequoiaime/msime/releases/tag/";
const RELEASE_DOWNLOAD: &str = "https://github.com/metasequoiaime/msime/releases/download/";
/// 下完的安装包所在的子目录。
const INSTALLERS: &str = "installers";
/// 没下完的部分所在目录 `.partial-installer` 的 id。
const PARTIALS: &str = "installer";
const LOCK_FILE: &str = "update-download.lock";
/// 完整版安装包约 230 MB；远超它的长度不会是本项目的安装包。
const MAX_INSTALLER_BYTES: u64 = 1 << 30;

/// 一次更新检查选出的安装包。字段直接取自检查结果，`release_url` 是发布页。
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Installer {
    pub release_url: String,
    pub name: String,
    pub size: u64,
    pub sha256: String,
}

#[derive(Debug, thiserror::Error, PartialEq, Eq)]
pub enum UpdateDownloadError {
    /// 发布页不属于本仓库，或者文件名、长度、摘要不合法。
    #[error("update_download_invalid")]
    Invalid,
    /// 另一个进程正在往同一个目录下载。
    #[error("update_download_busy")]
    Busy,
    #[error("update_download_cancelled")]
    Cancelled,
    /// 所有源都连不上、中断或返回了错误状态。
    #[error("update_download_network")]
    Network,
    /// 下到的字节与更新检查给出的长度或 SHA-256 不符。
    #[error("update_download_integrity")]
    Integrity,
    /// 更新目录建不起来、写不进去或磁盘满了。
    #[error("update_download_storage")]
    Storage,
}

impl From<io::Error> for UpdateDownloadError {
    fn from(_: io::Error) -> Self {
        Self::Storage
    }
}

impl From<LocalModelError> for UpdateDownloadError {
    fn from(error: LocalModelError) -> Self {
        match error {
            LocalModelError::Cancelled => Self::Cancelled,
            LocalModelError::Network(_) | LocalModelError::HttpStatus(_) => Self::Network,
            LocalModelError::SizeMismatch(_) | LocalModelError::ChecksumMismatch(_) => {
                Self::Integrity
            }
            LocalModelError::InvalidMirror => Self::Invalid,
            _ => Self::Storage,
        }
    }
}

impl Installer {
    /// 由发布页推出这个附件的下载地址，并检查其余字段。
    fn artifact(&self) -> Result<Artifact, UpdateDownloadError> {
        let component = |text: &str| {
            text.bytes()
                .next()
                .is_some_and(|byte| byte.is_ascii_alphanumeric())
                && text.len() <= 160
                && text
                    .bytes()
                    .all(|byte| byte.is_ascii_alphanumeric() || matches!(byte, b'.' | b'_' | b'-'))
        };
        let tag = self
            .release_url
            .strip_prefix(RELEASE_PAGE)
            .filter(|tag| component(tag))
            .ok_or(UpdateDownloadError::Invalid)?;
        if !component(&self.name)
            || self.name.ends_with('.')
            || !(1..=MAX_INSTALLER_BYTES).contains(&self.size)
            || !crate::is_lower_hex(&self.sha256, 64)
        {
            return Err(UpdateDownloadError::Invalid);
        }
        Ok(Artifact {
            name: self.name.clone(),
            url: format!("{RELEASE_DOWNLOAD}{tag}/{}", self.name),
            sha256: self.sha256.clone(),
            size: self.size,
        })
    }
}

/// 下载并校验安装包，返回 `<directory>/installers/<name>`。阻塞到结束，只能在工作线程上调用。
///
/// `directory` 是宿主的更新目录，没有时建立。`mirrors` 是用户填的镜像前缀，排在项目镜像之前，GitHub 原地址在最后。`progress` 收到已有的字节数，续传时从已有的部分算起；`cancel` 在每个数据块之间检查，取消后没下完的部分留着。已经下好同一个文件时只重新核对摘要，不联网。
pub fn download(
    directory: &Path,
    installer: &Installer,
    mirrors: &[&str],
    progress: &mut dyn FnMut(u64),
    cancel: &AtomicBool,
) -> Result<PathBuf, UpdateDownloadError> {
    let fetcher = HttpFetcher::new()?;
    download_with(directory, installer, mirrors, &fetcher, progress, cancel)
}

fn download_with(
    directory: &Path,
    installer: &Installer,
    mirrors: &[&str],
    fetcher: &dyn Fetcher,
    progress: &mut dyn FnMut(u64),
    cancel: &AtomicBool,
) -> Result<PathBuf, UpdateDownloadError> {
    let artifact = installer.artifact()?;
    let installers = directory.join(INSTALLERS);
    if !directory.is_absolute() || !crate::storage::create_directory_and_check(&installers)? {
        return Err(UpdateDownloadError::Storage);
    }
    let root = open_private_directory(directory)?;
    let _lock =
        ScopedFileLock::try_exclusive(open_private_lock_file_at(&root, OsStr::new(LOCK_FILE))?)?
            .ok_or(UpdateDownloadError::Busy)?;
    let target = installers.join(&artifact.name);
    if matches_installer(&target, &artifact, cancel)? {
        progress(artifact.size);
        return Ok(target);
    }
    // 旧版本的安装包和续不上的部分各有两百多 MB，开始下新的之前先删掉。
    for entry in fs::read_dir(&installers)? {
        let _ = fs::remove_file(entry?.path());
    }
    local_models::retain_partials(directory, PARTIALS, std::slice::from_ref(&artifact))?;
    let prefixes = crate::resource_packs::download_prefixes(mirrors);
    let mut verified = local_models::download_partial(
        directory, PARTIALS, &artifact, &prefixes, fetcher, cancel, progress,
    )?;
    let mut staged = tempfile::NamedTempFile::new_in(&installers)?;
    read_chunks(&mut verified, cancel, &mut |chunk| staged.write_all(chunk))?;
    staged.as_file().sync_all()?;
    staged
        .persist(&target)
        .map_err(|_| UpdateDownloadError::Storage)?;
    Ok(target)
}

/// 逐块读完 `input` 交给 `sink`，块与块之间检查取消。
fn read_chunks(
    input: &mut dyn Read,
    cancel: &AtomicBool,
    sink: &mut dyn FnMut(&[u8]) -> io::Result<()>,
) -> Result<(), UpdateDownloadError> {
    let mut buffer = vec![0u8; 256 * 1024];
    loop {
        if cancel.load(Ordering::Relaxed) {
            return Err(UpdateDownloadError::Cancelled);
        }
        let read = input.read(&mut buffer)?;
        if read == 0 {
            return Ok(());
        }
        sink(&buffer[..read])?;
    }
}

/// `path` 是不是已经下好的同一个安装包：普通文件，长度和 SHA-256 都相符。
fn matches_installer(
    path: &Path,
    artifact: &Artifact,
    cancel: &AtomicBool,
) -> Result<bool, UpdateDownloadError> {
    match fs::symlink_metadata(path) {
        Ok(metadata) if metadata.is_file() && metadata.len() == artifact.size => {}
        _ => return Ok(false),
    }
    let Ok(mut file) = File::open(path) else {
        return Ok(false);
    };
    let mut hasher = Sha256::new();
    read_chunks(&mut file, cancel, &mut |chunk| {
        hasher.update(chunk);
        Ok(())
    })?;
    Ok(hex::encode(hasher.finalize()) == artifact.sha256)
}

#[cfg(test)]
mod tests;
