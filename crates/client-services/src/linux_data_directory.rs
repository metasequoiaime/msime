//! Linux 数据目录的搬迁：把共享状态目录里的数据移到用户选的位置并改写入口配置，Tauri 外壳和设置宿主调用同一份。
//!
//! On Linux the default state root (`$XDG_CONFIG_HOME/msime-client`) is also where every consumer finds its locator: the IBus launcher, the Fcitx5 addon, the clipboard monitor unit and the settings launcher all read `runtime-options.json` from that fixed path, and the provider services read their credential files from the same directory. A move therefore never relocates that directory itself. It moves the state entries (dictionaries, learning data, cache, preferences, skins, clipboard history) into the chosen directory and rewrites the path-bearing values of the locators in place, keeping every other key (provider sockets, models) the setup wrote.
//!
//! The IBus and Fcitx5 hosts write the learning data under `user/` while a session is open, so the whole move runs with them held off it ([`hold_hosts_off`]): the quiesce lease asks them to close their sessions and the exclusive dictionary lock proves they did and keeps new ones out until the locators point at the copy and the old entries are gone. The input method framework is restarted before the hold is released.

use crate::dictionary::access::DictionaryAccess;
use crate::dictionary::quiesce::{is_lease_file, Lease, RETRY_BUDGET, RETRY_INTERVAL};
use crate::linux_setup::check_directory_ancestors;
use crate::storage;
use serde::Serialize;
use serde_json::Value;
use std::collections::HashSet;
use std::ffi::{CStr, CString, OsStr, OsString};
use std::fs;
use std::io::{self, Read};
use std::os::fd::AsFd;
use std::os::unix::ffi::OsStrExt;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::time::{Duration, Instant};

/// The file that marks a directory as one this input method made, so a later move may remove it.
pub const DATA_DIRECTORY_MARKER: &str = ".metasequoiaime-data";
const OPTIONS_FILE: &str = "runtime-options.json";
const MAX_OPTIONS_BYTES: u64 = 1024 * 1024;
const INITIAL_OPTIONS_READ_CAPACITY: usize = 8 * 1024;
/// Files that belong to the fixed configuration directory rather than to the movable state: the locator and the provider credentials the systemd services read from `$XDG_CONFIG_HOME/msime-client`.
const PINNED_FILES: [&str; 4] = [
    OPTIONS_FILE,
    "ai-provider.json",
    "tencent-provider.json",
    "voice-provider.json",
];
const STAGING_PREFIX: &str = ".msime-data-migration-";
const DATA_MARKER_CONTENTS: &[u8] = b"Metasequoia IME user data directory.\n";

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum MoveError {
    InvalidSource,
    InvalidTarget,
    TargetNotEmpty,
    /// An input session kept the user directory open.
    Busy,
    Copy,
    Publish,
}

impl MoveError {
    /// The error code the settings pages show their messages for.
    pub fn code(self) -> &'static str {
        match self {
            MoveError::InvalidTarget => "data_directory_invalid",
            MoveError::TargetNotEmpty => "data_directory_not_empty",
            MoveError::InvalidSource => "data_directory_unavailable",
            MoveError::Busy => "data_directory_busy",
            MoveError::Copy | MoveError::Publish => "data_directory_move_failed",
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct MoveOutcome {
    pub retained_old_data: bool,
}

struct LocatorBackup {
    path: PathBuf,
    contents: Vec<u8>,
}

fn is_pinned(name: &OsStr) -> bool {
    let Some(name) = name.to_str() else {
        return false;
    };
    // A provider credential save in flight writes `<file>.new` before its rename.
    PINNED_FILES
        .iter()
        .any(|pinned| name == *pinned || name.strip_suffix(".new") == Some(pinned))
}

/// `$XDG_CONFIG_HOME/msime-client`, or `~/.config/msime-client`. A relative `XDG_CONFIG_HOME` is invalid per the base directory specification and is ignored the same way the setup script ignores it. 目录名随本安装包所属的版本（full 是 msime-client）。
pub fn default_root() -> Option<PathBuf> {
    let base = crate::linux_setup::config_home(
        std::env::var_os("XDG_CONFIG_HOME").as_deref(),
        std::env::var_os("HOME").as_deref(),
    )?;
    Some(base.join(
        &msime_client_core::edition::Edition::linux_package_identity_or_full().client_directory,
    ))
}

/// Replace `path` atomically with `contents`, keeping the permissions of the file it replaces, through its opened parent so a replaced path cannot redirect the write.
fn atomic_write(path: &Path, contents: &[u8]) -> io::Result<()> {
    let parent = path
        .parent()
        .ok_or_else(|| io::Error::from(io::ErrorKind::InvalidInput))?;
    check_directory_ancestors(parent)?;
    let file_name = path
        .file_name()
        .ok_or_else(|| io::Error::from(io::ErrorKind::InvalidInput))?;
    let directory = storage::open_private_directory(parent)?;
    let existing = storage::open_private_file_at(&directory, file_name)?;
    let mode = existing.metadata()?.permissions().mode();
    drop(existing);
    atomic_write_at(&directory, file_name, contents, mode)
}

fn atomic_write_at(
    directory: &fs::File,
    file_name: &OsStr,
    contents: &[u8],
    mode: u32,
) -> io::Result<()> {
    storage::write_private_file_at_with_permissions(
        directory,
        file_name,
        contents,
        Some(&fs::Permissions::from_mode(mode)),
    )
}

/// A staging directory of an earlier move, or the trash of a cleanup that could not finish. It is never state to carry along, nor user content that makes a directory non-empty.
fn is_staging(name: &OsStr) -> bool {
    name.to_str()
        .is_some_and(|name| name.starts_with(STAGING_PREFIX))
}

/// The state entries of `source`: everything except the pinned configuration files, the ownership marker and leftover staging directories.
fn state_entries(source: &Path) -> Result<Vec<OsString>, MoveError> {
    let mut entries = Vec::new();
    for entry in fs::read_dir(source).map_err(|_| MoveError::InvalidSource)? {
        let name = entry.map_err(|_| MoveError::InvalidSource)?.file_name();
        if is_pinned(&name) || name == DATA_DIRECTORY_MARKER || is_staging(&name) {
            continue;
        }
        entries.push(name);
    }
    entries.sort();
    Ok(entries)
}

/// A target may already hold the marker and leftover staging directories. The default root, as a target when moving back, may also hold its pinned files, and nothing else.
fn target_is_empty(target: &Path, default_root: &Path) -> Result<bool, MoveError> {
    for entry in fs::read_dir(target).map_err(|_| MoveError::InvalidTarget)? {
        let entry = entry.map_err(|_| MoveError::InvalidTarget)?;
        // The marker and staging names are normally tolerated so an interrupted move can be resumed. They must still be real entries: a linked marker or staging entry is not a valid data directory, even though publication replaces the marker atomically.
        if entry
            .file_type()
            .map_err(|_| MoveError::InvalidTarget)?
            .is_symlink()
        {
            return Err(MoveError::InvalidTarget);
        }
        let name = entry.file_name();
        if name == DATA_DIRECTORY_MARKER
            || is_staging(&name)
            || (target == default_root && is_pinned(&name))
        {
            continue;
        }
        return Ok(false);
    }
    Ok(true)
}

/// Replace the `source` prefix of every absolute path string in `document` with `target`. Strings that are not paths under `source` (resources, models, sockets, preference values) are left alone.
fn rebase_paths(document: &mut Value, source: &Path, target: &Path) {
    match document {
        Value::String(text) => {
            let path = Path::new(text.as_str());
            if !path.is_absolute() {
                return;
            }
            if let Ok(rest) = path.strip_prefix(source) {
                let rebased = if rest.as_os_str().is_empty() {
                    target.to_path_buf()
                } else {
                    target.join(rest)
                };
                if let Some(rebased) = rebased.to_str() {
                    *text = rebased.to_owned();
                }
            }
        }
        Value::Array(values) => values
            .iter_mut()
            .for_each(|value| rebase_paths(value, source, target)),
        Value::Object(values) => values
            .values_mut()
            .for_each(|value| rebase_paths(value, source, target)),
        _ => {}
    }
}

fn rebased_locator(
    path: &Path,
    source: &Path,
    written_source: &Path,
    target: &Path,
) -> Result<(LocatorBackup, Vec<u8>), MoveError> {
    let parent = path.parent().ok_or(MoveError::Publish)?;
    check_directory_ancestors(parent).map_err(|_| MoveError::Publish)?;
    if fs::symlink_metadata(path)
        .map(|metadata| metadata.file_type().is_symlink())
        .unwrap_or(false)
    {
        return Err(MoveError::Publish);
    }
    let directory = storage::open_private_directory(parent).map_err(|_| MoveError::Publish)?;
    let file =
        storage::open_private_file_at(&directory, path.file_name().ok_or(MoveError::Publish)?)
            .map_err(|_| MoveError::Publish)?;
    let mut contents =
        Vec::with_capacity((MAX_OPTIONS_BYTES as usize).min(INITIAL_OPTIONS_READ_CAPACITY));
    file.take(MAX_OPTIONS_BYTES + 1)
        .read_to_end(&mut contents)
        .map_err(|_| MoveError::Publish)?;
    if contents.len() as u64 > MAX_OPTIONS_BYTES {
        return Err(MoveError::Publish);
    }
    let mut document: Value = serde_json::from_slice(&contents).map_err(|_| MoveError::Publish)?;
    if !document.is_object() {
        return Err(MoveError::Publish);
    }
    rebase_paths(&mut document, written_source, target);
    if written_source != source {
        rebase_paths(&mut document, source, target);
    }
    let rewritten = serde_json::to_vec_pretty(&document).map_err(|_| MoveError::Publish)?;
    Ok((
        LocatorBackup {
            path: path.to_path_buf(),
            contents,
        },
        rewritten,
    ))
}

fn remove_entry(path: &Path) -> io::Result<()> {
    let metadata = fs::symlink_metadata(path)?;
    if metadata.is_dir() && !metadata.file_type().is_symlink() {
        fs::remove_dir_all(path)
    } else {
        fs::remove_file(path)
    }
}

/// `path` as a canonical real directory, or `error` when it is relative, behind a symbolic-link ancestor, not a directory or a link itself.
fn validate_directory(path: &Path, error: MoveError) -> Result<PathBuf, MoveError> {
    if !path.is_absolute() {
        return Err(error);
    }
    check_directory_ancestors(path).map_err(|_| error)?;
    let metadata = fs::symlink_metadata(path).map_err(|_| error)?;
    if !metadata.is_dir() || metadata.file_type().is_symlink() {
        return Err(error);
    }
    fs::canonicalize(path).map_err(|_| error)
}

fn has_ownership_marker(directory: &Path) -> bool {
    fs::symlink_metadata(directory.join(DATA_DIRECTORY_MARKER))
        .map(|metadata| metadata.is_file())
        .unwrap_or(false)
}

/// Write the ownership marker into `directory`, replacing whatever is at its name, a symbolic link included, without following it.
fn write_data_marker(directory: &Path) -> io::Result<()> {
    check_directory_ancestors(directory)?;
    let opened = storage::open_private_directory(directory)?;
    storage::write_private_file_at(
        &opened,
        OsStr::new(DATA_DIRECTORY_MARKER),
        DATA_MARKER_CONTENTS,
    )
}

/// Copy one data-tree entry while preserving its permissions, skipping entries `skip` names (the quiesce lease and its lock). Symbolic links, devices and other special files refuse the copy.
fn copy_entry(source: &Path, destination: &Path, skip: &dyn Fn(&OsStr) -> bool) -> io::Result<()> {
    let source_parent = source.parent().unwrap_or_else(|| Path::new("."));
    let source_name = source
        .file_name()
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidInput, "source has no name"))?;
    let destination_parent = destination.parent().unwrap_or_else(|| Path::new("."));
    let destination_name = destination
        .file_name()
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidInput, "destination has no name"))?;
    let source_directory = storage::open_private_directory(source_parent)?;
    let destination_directory = storage::open_private_directory(destination_parent)?;
    let source_name = CString::new(source_name.as_bytes())
        .map_err(|_| io::Error::new(io::ErrorKind::InvalidInput, "source name contains NUL"))?;
    let destination_name = CString::new(destination_name.as_bytes()).map_err(|_| {
        io::Error::new(io::ErrorKind::InvalidInput, "destination name contains NUL")
    })?;
    copy_entry_at(
        &source_directory,
        &source_name,
        &destination_directory,
        &destination_name,
        skip,
    )
}

fn copy_entry_at(
    source_parent: &impl AsFd,
    source_name: &CStr,
    destination_parent: &impl AsFd,
    destination_name: &CStr,
    skip: &dyn Fn(&OsStr) -> bool,
) -> io::Result<()> {
    let directory_flags = rustix::fs::OFlags::RDONLY
        | rustix::fs::OFlags::DIRECTORY
        | rustix::fs::OFlags::NOFOLLOW
        | rustix::fs::OFlags::CLOEXEC
        | rustix::fs::OFlags::NONBLOCK;
    let source_directory = match rustix::fs::openat(
        source_parent,
        source_name,
        directory_flags,
        rustix::fs::Mode::empty(),
    ) {
        Ok(directory) => Some(directory),
        Err(error) if error == rustix::io::Errno::NOTDIR => None,
        Err(error) if error == rustix::io::Errno::LOOP => {
            return Err(io::Error::new(
                io::ErrorKind::InvalidInput,
                "source entry is a symbolic link",
            ));
        }
        Err(error) => return Err(error.into()),
    };
    if let Some(source_directory) = source_directory {
        let stat = rustix::fs::fstat(&source_directory)?;
        rustix::fs::mkdirat(
            destination_parent,
            destination_name,
            rustix::fs::Mode::from_raw_mode(0o700),
        )?;
        let destination_directory = rustix::fs::openat(
            destination_parent,
            destination_name,
            directory_flags,
            rustix::fs::Mode::empty(),
        )?;
        let mut entries = rustix::fs::Dir::new(source_directory)?;
        while let Some(entry) = entries.read() {
            let entry = entry?;
            let name = entry.file_name();
            if matches!(name.to_bytes(), b"." | b"..") {
                continue;
            }
            if skip(OsStr::from_bytes(name.to_bytes())) {
                continue;
            }
            copy_entry_at(&entries.fd()?, name, &destination_directory, name, skip)?;
        }
        rustix::fs::fchmod(
            &destination_directory,
            rustix::fs::Mode::from_raw_mode(stat.st_mode & 0o7777),
        )?;
        return Ok(());
    }

    let source_file = rustix::fs::openat(
        source_parent,
        source_name,
        rustix::fs::OFlags::RDONLY
            | rustix::fs::OFlags::NOFOLLOW
            | rustix::fs::OFlags::CLOEXEC
            | rustix::fs::OFlags::NONBLOCK,
        rustix::fs::Mode::empty(),
    )
    .map_err(|error| {
        if error == rustix::io::Errno::LOOP {
            io::Error::new(
                io::ErrorKind::InvalidInput,
                "source entry is a symbolic link",
            )
        } else {
            error.into()
        }
    })?;
    let mut source_file: fs::File = source_file.into();
    let stat = rustix::fs::fstat(&source_file)?;
    if !rustix::fs::FileType::from_raw_mode(stat.st_mode).is_file() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "source entry is not a regular file",
        ));
    }
    let destination = rustix::fs::openat(
        destination_parent,
        destination_name,
        rustix::fs::OFlags::WRONLY
            | rustix::fs::OFlags::CREATE
            | rustix::fs::OFlags::EXCL
            | rustix::fs::OFlags::CLOEXEC,
        rustix::fs::Mode::from_raw_mode(0o600),
    )?;
    let mut destination: fs::File = destination.into();
    io::copy(&mut source_file, &mut destination)?;
    rustix::fs::fchmod(
        &destination,
        rustix::fs::Mode::from_raw_mode(stat.st_mode & 0o7777),
    )?;
    destination.sync_all()
}

fn rollback(target: &Path, placed: &[OsString], wrote_marker: bool, backups: &[LocatorBackup]) {
    for backup in backups {
        let _ = atomic_write(&backup.path, &backup.contents);
    }
    for name in placed {
        let _ = remove_entry(&target.join(name));
    }
    if wrote_marker {
        let _ = fs::remove_file(target.join(DATA_DIRECTORY_MARKER));
    }
}

fn cleanup_source(source: &Path, default_root: &Path, moved: &[OsString]) -> bool {
    if source != default_root && !has_ownership_marker(source) {
        return false;
    }
    // Take every entry out of place with one rename before deleting it, so a host still configured for the old paths finds no directory at all rather than one being emptied under it, which it could open and start a new library in.
    let Ok(trash) = tempfile::Builder::new()
        .prefix(STAGING_PREFIX)
        .tempdir_in(source)
    else {
        return false;
    };
    let mut complete = true;
    for name in moved {
        complete &= fs::rename(source.join(name), trash.path().join(name)).is_ok();
    }
    let trash = trash.keep();
    if fs::remove_dir_all(&trash).is_err() {
        restore_survivors(source, &trash, moved);
        complete = false;
    }
    if complete && source != default_root {
        // Only an owned directory that is now empty apart from the marker is removed; anything the user put there stays.
        let _ = fs::remove_file(source.join(DATA_DIRECTORY_MARKER));
        let _ = fs::remove_dir(source);
    }
    complete
}

/// Put back under its own name whatever a failed cleanup could not delete, so the old data the settings page reports as retained is where the user will look for it rather than inside a hidden staging directory.
fn restore_survivors(source: &Path, trash: &Path, moved: &[OsString]) {
    for name in moved {
        let _ = fs::rename(trash.join(name), source.join(name));
    }
    let _ = fs::remove_dir(trash);
}

/// A move that has passed every check that does not need the hosts to let go: both directories are valid and distinct, the target is empty and every locator parses. Nothing has been written yet.
pub struct MovePlan {
    source: PathBuf,
    target: PathBuf,
    default_root: PathBuf,
    rewrites: Vec<(LocatorBackup, Vec<u8>)>,
}

/// Check a move of the state entries of `source` into `target` before any host is asked to let go, so a bad pick never interrupts typing. `None` when they are the same directory and there is nothing to do. `written_source` is the state root as the locators spell it, which may differ from its canonical form.
pub fn plan_move(
    source: &Path,
    written_source: &Path,
    target: &Path,
    default_root: &Path,
    locators: &[PathBuf],
) -> Result<Option<MovePlan>, MoveError> {
    let source = validate_directory(source, MoveError::InvalidSource)?;
    let target = validate_directory(target, MoveError::InvalidTarget)?;
    let default_root = fs::canonicalize(default_root).map_err(|_| MoveError::InvalidSource)?;
    if source == target {
        return Ok(None);
    }
    if target.parent().is_none()
        || target.starts_with(&source)
        || source.starts_with(&target)
        || (target != default_root && target.starts_with(&default_root))
    {
        return Err(MoveError::InvalidTarget);
    }
    if !target_is_empty(&target, &default_root)? {
        return Err(MoveError::TargetNotEmpty);
    }

    let mut unique = HashSet::with_capacity(locators.len());
    let mut rewrites = Vec::with_capacity(locators.len());
    for locator in locators {
        if unique.insert(fs::canonicalize(locator).unwrap_or_else(|_| locator.clone())) {
            rewrites.push(rebased_locator(locator, &source, written_source, &target)?);
        }
    }
    Ok(Some(MovePlan {
        source,
        target,
        default_root,
        rewrites,
    }))
}

impl MovePlan {
    /// Copy the state entries into the target, rewrite the locators to point at it, and only then remove the old owned entries. Run it with the hosts held off the source: while the lease is up they open no session there and save no preference there, so nothing they write is left behind in the old directory.
    pub fn execute(self) -> Result<MoveOutcome, MoveError> {
        let MovePlan {
            source,
            target,
            default_root,
            rewrites,
        } = self;
        let entries = state_entries(&source)?;

        // Stage inside the target so the final renames stay on one filesystem, and a failed copy leaves nothing but the staging directory behind.
        let staging = tempfile::Builder::new()
            .prefix(STAGING_PREFIX)
            .tempdir_in(&target)
            .map_err(|_| MoveError::Copy)?;
        for name in &entries {
            copy_entry(
                &source.join(name),
                &staging.path().join(name),
                &is_lease_file,
            )
            .map_err(|_| MoveError::Copy)?;
        }
        let wrote_marker = target != default_root && !has_ownership_marker(&target);
        if wrote_marker && write_data_marker(&target).is_err() {
            return Err(MoveError::Copy);
        }
        let mut placed = Vec::with_capacity(entries.len());
        for name in &entries {
            if fs::rename(staging.path().join(name), target.join(name)).is_err() {
                rollback(&target, &placed, wrote_marker, &[]);
                return Err(MoveError::Copy);
            }
            placed.push(name.clone());
        }
        drop(staging);

        let mut backups = Vec::with_capacity(rewrites.len());
        for (backup, rewritten) in rewrites {
            let path = backup.path.clone();
            backups.push(backup);
            if atomic_write(&path, &rewritten).is_err() {
                rollback(&target, &placed, wrote_marker, &backups);
                return Err(MoveError::Publish);
            }
        }

        Ok(MoveOutcome {
            retained_old_data: !cleanup_source(&source, &default_root, &entries),
        })
    }
}

/// The whole move: check it, hold the hosts off the source, copy, publish and clean up, then restart the input method while they are still held, so an engine that has not yet read the new locator is replaced instead of reopening the old paths. Returns whether the restart went through. A failed restart does not undo a completed move: both hosts also read the locator again before they open a session.
pub fn move_holding_hosts<Held>(
    plan: Option<MovePlan>,
    hold: impl FnOnce() -> Result<Held, MoveError>,
    restart: impl FnOnce() -> bool,
) -> Result<(MoveOutcome, bool), MoveError> {
    let Some(plan) = plan else {
        return Ok((
            MoveOutcome {
                retained_old_data: false,
            },
            true,
        ));
    };
    let held = hold()?;
    let outcome = plan.execute()?;
    let restarted = restart();
    drop(held);
    Ok((outcome, restarted))
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum HoldError {
    /// A session still held the dictionaries when the budget ran out.
    Busy,
    /// The lease could not be written or the lock files could not be opened.
    Unavailable,
}

/// Both hosts kept off the user directory: the lease that asked them to close their sessions, and the exclusive dictionary lock that proves they did and keeps any session from opening while it is held, even after the lease has expired. Dropping it releases the lock first and then removes the lease.
pub struct HostsHeldOff<Access = DictionaryAccess> {
    _access: Access,
    _lease: Lease,
}

/// 在返回的守卫存活期间让两个宿主都不碰 `user_data`，用于替换整个目录而不是经 Engine 编辑的工作，比如搬移数据根目录。与 `dictionary::quiesce::QuiescedHosts` 不同，这里先挂上租约，并一直挂到守卫被丢弃。没有运行的宿主不持有锁，所以不会让这里一直忙。`user_data` 不存在时返回 `Ok(None)`：不可能有会话开在它上面。
pub fn hold_hosts_off(
    user_data: &Path,
    dictionaries: &Path,
) -> Result<Option<HostsHeldOff>, HoldError> {
    hold_with(user_data, RETRY_BUDGET, || {
        DictionaryAccess::try_maintenance(user_data, dictionaries)
    })
}

fn hold_with<Access>(
    user_data: &Path,
    budget: Duration,
    mut try_exclusive: impl FnMut() -> io::Result<Option<Access>>,
) -> Result<Option<HostsHeldOff<Access>>, HoldError> {
    if !user_data.is_absolute() {
        return Err(HoldError::Unavailable);
    }
    match fs::symlink_metadata(user_data) {
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(_) => return Err(HoldError::Unavailable),
        Ok(_) => {}
    }
    let lease = Lease::acquire(user_data).map_err(|_| HoldError::Unavailable)?;
    let deadline = Instant::now() + budget;
    loop {
        match try_exclusive() {
            Ok(Some(access)) => {
                return Ok(Some(HostsHeldOff {
                    _access: access,
                    _lease: lease,
                }))
            }
            Ok(None) if Instant::now() < deadline => std::thread::sleep(RETRY_INTERVAL),
            Ok(None) => return Err(HoldError::Busy),
            Err(_) => return Err(HoldError::Unavailable),
        }
    }
}

/// Hold both hosts off `user_data` for a move, in the terms the settings page reports: a session that would not let go is `Busy`, a user directory that cannot be leased or locked is `InvalidSource`.
pub fn hold_hosts_for_move(
    user_data: &Path,
    dictionaries: &Path,
) -> Result<Option<HostsHeldOff>, MoveError> {
    hold_hosts_off(user_data, dictionaries).map_err(|error| match error {
        HoldError::Busy => MoveError::Busy,
        HoldError::Unavailable => MoveError::InvalidSource,
    })
}

fn absolute_option(document: &Value, key: &str) -> Option<PathBuf> {
    document
        .get(key)
        .and_then(Value::as_str)
        .map(PathBuf::from)
        .filter(|path| path.is_absolute())
}

fn same_directory(first: &Path, second: &Path) -> bool {
    fs::canonicalize(first).ok() == fs::canonicalize(second).ok()
}

#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct DataDirectoryStatus {
    path: String,
    is_default: bool,
}

#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct DataDirectoryMoveResult {
    path: String,
    is_default: bool,
    retained_old_data: bool,
    /// False when the input method framework could not be restarted after the move; the settings page tells the user to restart it.
    input_method_restarted: bool,
}

impl DataDirectoryMoveResult {
    /// Whether the input method framework restarted after the move.
    pub fn input_method_restarted(&self) -> bool {
        self.input_method_restarted
    }
}

/// Where the state lives now, as `document` (the runtime options this process reads) spells it, and whether that is `default_root` (the caller's [`default_root`]).
pub fn data_directory_status(
    document: &Value,
    default_root: &Path,
) -> Result<DataDirectoryStatus, &'static str> {
    let path =
        absolute_option(document, "preferences_directory").ok_or("data_directory_unavailable")?;
    Ok(DataDirectoryStatus {
        is_default: same_directory(&path, default_root),
        path: path.to_string_lossy().into_owned(),
    })
}

/// Move the state `document` (the runtime options this process reads, from the file at `options`) points at into `target`: plan it, hold the hosts off with `hold` (`hold_hosts_for_move` takes the user directory and the dictionaries), move, and restart the input method with `restart` while they are still held. `default` is the fixed configuration root ([`default_root`]); the locators rewritten are `options` and the per-user locator in `default` every input method reads, normally the same file. Errors are the codes of [`MoveError::code`]. Blocks for the whole copy.
pub fn move_data_directory<Held>(
    document: &Value,
    options: Option<&Path>,
    target: &Path,
    default: &Path,
    hold: impl FnOnce(&Path, &Path) -> Result<Held, MoveError>,
    restart: impl FnOnce() -> bool,
) -> Result<DataDirectoryMoveResult, &'static str> {
    let written_source =
        absolute_option(document, "preferences_directory").ok_or("data_directory_unavailable")?;
    // Where the hosts look for the lease and take their dictionary locks. Sessions lock the dictionary generation as well as the user directory; one that is missing cannot be opened, so the user directory alone covers it.
    let user_data = absolute_option(document, "user_data").ok_or("data_directory_unavailable")?;
    let dictionaries = absolute_option(document, "dictionaries")
        .filter(|path| path.is_dir())
        .unwrap_or_else(|| user_data.clone());
    if !target.is_absolute() {
        return Err(MoveError::InvalidTarget.code());
    }
    let mut locators: Vec<PathBuf> = options.map(Path::to_path_buf).into_iter().collect();
    let default_locator = default.join(OPTIONS_FILE);
    if default_locator.is_file() {
        locators.push(default_locator);
    }
    if locators.is_empty() {
        return Err("data_directory_unavailable");
    }
    let is_default = same_directory(target, default);
    let plan = plan_move(&written_source, &written_source, target, default, &locators)
        .map_err(MoveError::code)?;
    let (outcome, restarted) =
        move_holding_hosts(plan, || hold(&user_data, &dictionaries), restart)
            .map_err(MoveError::code)?;
    Ok(DataDirectoryMoveResult {
        path: fs::canonicalize(target)
            .unwrap_or_else(|_| target.to_path_buf())
            .to_string_lossy()
            .into_owned(),
        is_default,
        retained_old_data: outcome.retained_old_data,
        input_method_restarted: restarted,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dictionary::quiesce::{LEASE_LOCK_NAME, LEASE_NAME};
    use serde_json::json;
    use tempfile::tempdir;

    struct Layout {
        _root: tempfile::TempDir,
        default: PathBuf,
        target: PathBuf,
        locator: PathBuf,
    }

    fn setup() -> Layout {
        let root = tempdir().unwrap();
        let base = fs::canonicalize(root.path()).unwrap();
        let default = base.join("config/msime-client");
        let target = base.join("chosen-empty");
        fs::create_dir_all(default.join("user")).unwrap();
        fs::create_dir_all(&target).unwrap();
        fs::write(default.join("preferences.json"), b"synthetic-preferences").unwrap();
        fs::write(default.join("user/msime_user.db"), b"synthetic-dictionary").unwrap();
        fs::write(default.join("ai-provider.json"), b"synthetic-credential").unwrap();
        let locator = default.join(OPTIONS_FILE);
        let document = json!({
            "resources": base.join("resources"),
            "user_data": default.join("user"),
            "cache": default.join("cache"),
            "preferences_directory": default,
            "dictionaries": [{"path": default.join("user/msime_user.db")}],
            "online_provider_socket": "/run/user/1000/msime-client/online.sock",
        });
        fs::write(&locator, serde_json::to_vec_pretty(&document).unwrap()).unwrap();
        Layout {
            _root: root,
            default,
            target,
            locator,
        }
    }

    fn locator_document(layout: &Layout) -> Value {
        serde_json::from_slice(&fs::read(&layout.locator).unwrap()).unwrap()
    }

    /// Check and run a move with no hosts to hold off, as the tests of the copy itself need.
    fn relocate_state(
        source: &Path,
        written_source: &Path,
        target: &Path,
        default_root: &Path,
        locators: &[PathBuf],
    ) -> Result<MoveOutcome, MoveError> {
        match plan_move(source, written_source, target, default_root, locators)? {
            Some(plan) => plan.execute(),
            None => Ok(MoveOutcome {
                retained_old_data: false,
            }),
        }
    }

    /// 租约本身或正在暂存的租约。常驻的协调锁 `LEASE_LOCK_NAME` 按设计在租约撤下后仍留在目录里，不算租约；`is_lease_file` 把它也算进去，是为了迁移时不把它拷进新目录。
    fn has_lease(directory: &Path) -> bool {
        fs::read_dir(directory).unwrap().any(|entry| {
            let name = entry.unwrap().file_name();
            is_lease_file(&name) && name != LEASE_LOCK_NAME
        })
    }

    /// An input host with a session open on `user`, closing it once the lease appears, as both hosts do on their timers.
    fn host_session(user: &Path) -> std::thread::JoinHandle<()> {
        let session = DictionaryAccess::try_session(user, user).unwrap().unwrap();
        let user = user.to_path_buf();
        std::thread::spawn(move || {
            let deadline = Instant::now() + Duration::from_secs(30);
            while !has_lease(&user) {
                assert!(Instant::now() < deadline, "the lease never appeared");
                std::thread::sleep(Duration::from_millis(5));
            }
            drop(session);
        })
    }

    fn hold(user: &Path) -> impl FnOnce() -> Result<Option<HostsHeldOff>, MoveError> + '_ {
        move || hold_hosts_for_move(user, user)
    }

    #[test]
    fn linux_data_directory_busy_hosts_fail_the_move_before_anything_is_copied_or_restarted() {
        let layout = setup();
        let before = fs::read(&layout.locator).unwrap();
        let plan = plan_move(
            &layout.default,
            &layout.default,
            &layout.target,
            &layout.default,
            std::slice::from_ref(&layout.locator),
        )
        .unwrap();
        let result = move_holding_hosts(
            plan,
            || Err::<(), _>(MoveError::Busy),
            || unreachable!("nothing moved, so nothing to restart"),
        );
        assert_eq!(result, Err(MoveError::Busy));
        assert_eq!(MoveError::Busy.code(), "data_directory_busy");
        assert!(fs::read_dir(&layout.target).unwrap().next().is_none());
        assert_eq!(fs::read(&layout.locator).unwrap(), before);
        assert_eq!(
            fs::read(layout.default.join("user/msime_user.db")).unwrap(),
            b"synthetic-dictionary"
        );
        assert!(layout.default.join("preferences.json").is_file());
    }

    #[test]
    fn linux_data_directory_a_session_that_stays_open_makes_the_move_busy_and_leaves_the_source_as_it_was(
    ) {
        let layout = setup();
        let user = layout.default.join("user");
        let before = fs::read(&layout.locator).unwrap();
        // A host that never answers the lease.
        let _session = DictionaryAccess::try_session(&user, &user)
            .unwrap()
            .unwrap();
        let plan = plan_move(
            &layout.default,
            &layout.default,
            &layout.target,
            &layout.default,
            std::slice::from_ref(&layout.locator),
        )
        .unwrap();
        let result = move_holding_hosts(plan, hold(&user), || unreachable!("nothing moved"));
        assert_eq!(result.err(), Some(MoveError::Busy));
        assert!(!has_lease(&user));
        assert!(fs::read_dir(&layout.target).unwrap().next().is_none());
        assert_eq!(fs::read(&layout.locator).unwrap(), before);
        assert!(user.join("msime_user.db").is_file());
    }

    #[test]
    fn linux_data_directory_the_hosts_stay_off_the_old_directory_until_the_restart_and_the_copy_carries_no_lease(
    ) {
        let layout = setup();
        // An unowned source keeps its entries, so the old user directory can be watched through the whole move.
        let source = layout.default.parent().unwrap().join("external-source");
        let user = source.join("user");
        fs::create_dir_all(&user).unwrap();
        fs::write(user.join("msime_user.db"), b"synthetic-dictionary").unwrap();
        let document = json!({"user_data": user, "preferences_directory": source});
        fs::write(
            &layout.locator,
            serde_json::to_vec_pretty(&document).unwrap(),
        )
        .unwrap();
        let host = host_session(&user);
        let plan = plan_move(
            &source,
            &source,
            &layout.target,
            &layout.default,
            std::slice::from_ref(&layout.locator),
        )
        .unwrap();
        let mut restarts = 0;
        let (outcome, restarted) = move_holding_hosts(plan, hold(&user), || {
            restarts += 1;
            assert!(has_lease(&user));
            assert!(DictionaryAccess::try_session(&user, &user)
                .unwrap()
                .is_none());
            assert_eq!(
                locator_document(&layout)["user_data"],
                json!(layout.target.join("user"))
            );
            true
        })
        .unwrap();
        host.join().unwrap();
        assert_eq!(restarts, 1);
        assert!(restarted);
        assert!(outcome.retained_old_data);
        assert!(!has_lease(&user));
        let moved = layout.target.join("user");
        assert!(!has_lease(&moved));
        assert!(!moved.join(LEASE_LOCK_NAME).exists());
        assert_eq!(
            fs::read(moved.join("msime_user.db")).unwrap(),
            b"synthetic-dictionary"
        );
        assert!(DictionaryAccess::try_session(&moved, &moved)
            .unwrap()
            .is_some());
    }

    #[test]
    fn linux_data_directory_an_owned_source_is_gone_before_the_hosts_are_let_back_and_a_failed_restart_is_reported(
    ) {
        let layout = setup();
        let user = layout.default.join("user");
        let host = host_session(&user);
        let plan = plan_move(
            &layout.default,
            &layout.default,
            &layout.target,
            &layout.default,
            std::slice::from_ref(&layout.locator),
        )
        .unwrap();
        let (outcome, restarted) = move_holding_hosts(plan, hold(&user), || {
            // A host still on the old paths finds no user directory to open, rather than one it could start an empty library in.
            assert!(!user.exists());
            false
        })
        .unwrap();
        host.join().unwrap();
        assert!(!restarted);
        assert!(!outcome.retained_old_data);
        assert!(!user.exists());
        assert!(!has_lease(&layout.target.join("user")));
        assert!(!layout.target.join("user").join(LEASE_LOCK_NAME).exists());
        let leftovers: Vec<_> = fs::read_dir(&layout.default)
            .unwrap()
            .map(|entry| entry.unwrap().file_name())
            .filter(|name| name.to_string_lossy().starts_with(STAGING_PREFIX))
            .collect();
        assert!(leftovers.is_empty(), "{leftovers:?}");
        assert_eq!(
            fs::read(layout.target.join("user/msime_user.db")).unwrap(),
            b"synthetic-dictionary"
        );
    }

    #[test]
    fn linux_data_directory_a_user_directory_that_cannot_be_held_is_reported_unavailable_before_anything_is_copied(
    ) {
        let layout = setup();
        let before = fs::read(&layout.locator).unwrap();
        // Not absolute, or not a directory the lease can be written into.
        let not_a_directory = layout.default.join("preferences.json");
        for user in [Path::new("relative/user"), not_a_directory.as_path()] {
            let plan = plan_move(
                &layout.default,
                &layout.default,
                &layout.target,
                &layout.default,
                std::slice::from_ref(&layout.locator),
            )
            .unwrap();
            let result = move_holding_hosts(
                plan,
                || hold_hosts_for_move(user, user),
                || unreachable!("nothing moved"),
            );
            assert_eq!(result.err(), Some(MoveError::InvalidSource));
        }
        assert_eq!(
            MoveError::InvalidSource.code(),
            "data_directory_unavailable"
        );
        assert!(fs::read_dir(&layout.target).unwrap().next().is_none());
        assert_eq!(fs::read(&layout.locator).unwrap(), before);
        assert!(layout.default.join("user/msime_user.db").is_file());
    }

    #[test]
    fn linux_data_directory_a_hold_waits_for_the_session_to_close_and_keeps_the_lease_until_dropped(
    ) {
        let directory = tempdir().unwrap();
        let user = directory.path().to_path_buf();
        let host = host_session(&user);
        let held = hold_with(&user, Duration::from_secs(30), || {
            DictionaryAccess::try_maintenance(&user, &user)
        })
        .unwrap()
        .unwrap();
        host.join().unwrap();
        // While held, the lease is up and no session can open, whether or not a host still honours the lease.
        assert!(user.join(LEASE_NAME).exists());
        assert!(DictionaryAccess::try_session(&user, &user)
            .unwrap()
            .is_none());
        drop(held);
        assert!(!user.join(LEASE_NAME).exists());
        let deadline = Instant::now() + Duration::from_secs(30);
        while DictionaryAccess::try_session(&user, &user)
            .unwrap()
            .is_none()
        {
            assert!(Instant::now() < deadline, "the lock stayed held");
            std::thread::sleep(Duration::from_millis(1));
        }
    }

    #[test]
    fn linux_data_directory_a_missing_user_directory_needs_no_hold_and_a_relative_one_is_refused() {
        let directory = tempdir().unwrap();
        let missing = directory.path().join("user");
        let result = hold_with(
            &missing,
            Duration::from_secs(2),
            || -> io::Result<Option<()>> { unreachable!("nothing to lock") },
        );
        assert!(matches!(result, Ok(None)));
        assert!(!missing.exists());
        let relative = hold_with(Path::new("relative/user"), Duration::from_secs(2), || {
            Ok(Some(()))
        });
        assert_eq!(relative.err(), Some(HoldError::Unavailable));
    }

    #[test]
    fn linux_data_directory_what_a_failed_cleanup_could_not_delete_goes_back_under_its_own_name() {
        let layout = setup();
        let source = &layout.default;
        let trash = source.join(format!("{STAGING_PREFIX}trash"));
        // The state of a cleanup whose delete stopped part way: the dictionary survived, the preferences did not.
        fs::create_dir_all(&trash).unwrap();
        fs::rename(source.join("user"), trash.join("user")).unwrap();
        fs::remove_file(source.join("preferences.json")).unwrap();
        restore_survivors(
            source,
            &trash,
            &[OsString::from("preferences.json"), OsString::from("user")],
        );
        assert_eq!(
            fs::read(source.join("user/msime_user.db")).unwrap(),
            b"synthetic-dictionary"
        );
        assert!(!source.join("preferences.json").exists());
        assert!(!trash.exists());
    }

    #[test]
    fn linux_data_directory_a_leftover_staging_directory_is_neither_moved_nor_in_the_way_of_moving_back(
    ) {
        let layout = setup();
        let locators = [layout.locator.clone()];
        let leftover = layout.default.join(format!("{STAGING_PREFIX}stale"));
        fs::create_dir(&leftover).unwrap();
        fs::write(leftover.join("preferences.json"), b"stale").unwrap();
        relocate_state(
            &layout.default,
            &layout.default,
            &layout.target,
            &layout.default,
            &locators,
        )
        .unwrap();
        assert!(fs::read_dir(&layout.target)
            .unwrap()
            .all(|entry| !is_staging(&entry.unwrap().file_name())));
        assert!(leftover.join("preferences.json").is_file());
        let outcome = relocate_state(
            &layout.target,
            &layout.target,
            &layout.default,
            &layout.default,
            &locators,
        )
        .unwrap();
        assert!(!outcome.retained_old_data);
        assert_eq!(
            fs::read(layout.default.join("user/msime_user.db")).unwrap(),
            b"synthetic-dictionary"
        );
    }

    #[test]
    fn linux_data_directory_moving_onto_the_same_directory_holds_nothing() {
        let layout = setup();
        let plan = plan_move(
            &layout.default,
            &layout.default,
            &layout.default,
            &layout.default,
            std::slice::from_ref(&layout.locator),
        )
        .unwrap();
        assert!(plan.is_none());
        let (outcome, restarted) = move_holding_hosts(
            plan,
            || -> Result<(), MoveError> { unreachable!("nothing to hold") },
            || unreachable!("nothing to restart"),
        )
        .unwrap();
        assert!(!outcome.retained_old_data);
        assert!(restarted);
    }

    #[test]
    fn linux_data_directory_moves_state_and_rebases_only_the_state_paths_of_the_fixed_locator() {
        let layout = setup();
        let outcome = relocate_state(
            &layout.default,
            &layout.default,
            &layout.target,
            &layout.default,
            std::slice::from_ref(&layout.locator),
        )
        .unwrap();
        assert!(!outcome.retained_old_data);
        assert_eq!(
            fs::read(layout.target.join("user/msime_user.db")).unwrap(),
            b"synthetic-dictionary"
        );
        assert!(layout.target.join(DATA_DIRECTORY_MARKER).is_file());
        assert!(!layout.default.join("preferences.json").exists());
        assert!(!layout.default.join("user").exists());
        // The locator and the provider credentials stay where the services look for them.
        assert!(layout.locator.is_file());
        assert!(layout.default.join("ai-provider.json").is_file());
        assert!(!layout.target.join("ai-provider.json").exists());
        assert!(!layout.target.join(OPTIONS_FILE).exists());
        let document = locator_document(&layout);
        assert_eq!(document["preferences_directory"], json!(layout.target));
        assert_eq!(document["user_data"], json!(layout.target.join("user")));
        assert_eq!(
            document["dictionaries"][0]["path"],
            json!(layout.target.join("user/msime_user.db"))
        );
        assert_eq!(
            document["online_provider_socket"],
            "/run/user/1000/msime-client/online.sock"
        );
        assert_ne!(
            document["resources"],
            json!(layout.target.join("resources"))
        );
    }

    #[test]
    fn linux_data_directory_moving_back_to_the_default_root_removes_the_owned_custom_directory() {
        let layout = setup();
        let locators = [layout.locator.clone()];
        relocate_state(
            &layout.default,
            &layout.default,
            &layout.target,
            &layout.default,
            &locators,
        )
        .unwrap();
        let outcome = relocate_state(
            &layout.target,
            &layout.target,
            &layout.default,
            &layout.default,
            &locators,
        )
        .unwrap();
        assert!(!outcome.retained_old_data);
        assert!(!layout.target.exists());
        assert_eq!(
            fs::read(layout.default.join("preferences.json")).unwrap(),
            b"synthetic-preferences"
        );
        assert!(!layout.default.join(DATA_DIRECTORY_MARKER).exists());
        assert_eq!(
            locator_document(&layout)["preferences_directory"],
            json!(layout.default)
        );
    }

    #[test]
    fn linux_data_directory_refuses_nonempty_nested_and_symlinked_targets_without_touching_anything(
    ) {
        let layout = setup();
        let locators = [layout.locator.clone()];
        let before = fs::read(&layout.locator).unwrap();
        fs::write(layout.target.join("unrelated.txt"), b"keep").unwrap();
        assert_eq!(
            relocate_state(
                &layout.default,
                &layout.default,
                &layout.target,
                &layout.default,
                &locators
            ),
            Err(MoveError::TargetNotEmpty)
        );
        let nested = layout.default.join("user/nested");
        fs::create_dir(&nested).unwrap();
        assert_eq!(
            relocate_state(
                &layout.default,
                &layout.default,
                &nested,
                &layout.default,
                &locators
            ),
            Err(MoveError::InvalidTarget)
        );
        let link = layout.default.parent().unwrap().join("linked-target");
        std::os::unix::fs::symlink(&layout.target, &link).unwrap();
        assert_eq!(
            relocate_state(
                &layout.default,
                &layout.default,
                &link,
                &layout.default,
                &locators
            ),
            Err(MoveError::InvalidTarget)
        );
        assert_eq!(fs::read(&layout.locator).unwrap(), before);
        assert!(layout.default.join("preferences.json").is_file());
        assert_eq!(
            fs::read(layout.target.join("unrelated.txt")).unwrap(),
            b"keep"
        );
    }

    #[test]
    fn linux_data_directory_refuses_a_symlinked_marker_without_following_it() {
        let layout = setup();
        let outside = layout._root.path().join("outside-marker");
        fs::write(&outside, b"keep").unwrap();
        std::os::unix::fs::symlink(&outside, layout.target.join(DATA_DIRECTORY_MARKER)).unwrap();
        assert_eq!(
            relocate_state(
                &layout.default,
                &layout.default,
                &layout.target,
                &layout.default,
                std::slice::from_ref(&layout.locator),
            ),
            Err(MoveError::InvalidTarget)
        );
        assert_eq!(fs::read(&outside).unwrap(), b"keep");
        assert!(layout.default.join("preferences.json").is_file());
    }

    #[test]
    fn linux_data_directory_refuses_a_symlinked_locator_without_replacing_it() {
        let layout = setup();
        let outside = layout._root.path().join("outside-locator");
        fs::write(&outside, fs::read(&layout.locator).unwrap()).unwrap();
        fs::remove_file(&layout.locator).unwrap();
        std::os::unix::fs::symlink(&outside, &layout.locator).unwrap();
        assert_eq!(
            relocate_state(
                &layout.default,
                &layout.default,
                &layout.target,
                &layout.default,
                std::slice::from_ref(&layout.locator),
            ),
            Err(MoveError::Publish)
        );
        assert!(fs::symlink_metadata(&layout.locator)
            .unwrap()
            .file_type()
            .is_symlink());
        assert_eq!(
            fs::read(&outside).unwrap(),
            fs::read(&layout.locator).unwrap()
        );
        assert!(layout.default.join("preferences.json").is_file());
        assert!(layout.target.read_dir().unwrap().next().is_none());
    }

    #[test]
    fn linux_data_directory_unreadable_locator_aborts_before_any_state_is_copied() {
        let layout = setup();
        fs::write(&layout.locator, b"not json").unwrap();
        assert_eq!(
            relocate_state(
                &layout.default,
                &layout.default,
                &layout.target,
                &layout.default,
                std::slice::from_ref(&layout.locator),
            ),
            Err(MoveError::Publish)
        );
        assert!(fs::read_dir(&layout.target).unwrap().next().is_none());
        assert!(layout.default.join("preferences.json").is_file());
    }

    #[test]
    fn linux_data_directory_oversized_locator_aborts_before_any_state_is_copied() {
        let layout = setup();
        fs::write(
            &layout.locator,
            vec![b'x'; (MAX_OPTIONS_BYTES + 1) as usize],
        )
        .unwrap();
        assert_eq!(
            relocate_state(
                &layout.default,
                &layout.default,
                &layout.target,
                &layout.default,
                std::slice::from_ref(&layout.locator),
            ),
            Err(MoveError::Publish)
        );
        assert!(fs::read_dir(&layout.target).unwrap().next().is_none());
    }

    #[test]
    fn linux_data_directory_unowned_custom_source_is_copied_but_never_deleted() {
        let layout = setup();
        let source = layout.default.parent().unwrap().join("external-source");
        fs::create_dir(&source).unwrap();
        fs::write(source.join("preferences.json"), b"synthetic").unwrap();
        let outcome = relocate_state(
            &source,
            &source,
            &layout.target,
            &layout.default,
            std::slice::from_ref(&layout.locator),
        )
        .unwrap();
        assert!(outcome.retained_old_data);
        assert!(source.join("preferences.json").is_file());
        assert!(layout.target.join("preferences.json").is_file());
    }

    #[test]
    fn linux_data_directory_pinned_files_include_in_flight_credential_writes() {
        assert!(is_pinned(OsStr::new("voice-provider.json.new")));
        assert!(is_pinned(OsStr::new(OPTIONS_FILE)));
        assert!(!is_pinned(OsStr::new("preferences.json")));
        assert!(!is_pinned(OsStr::new("skins")));
    }

    #[test]
    fn linux_data_directory_atomic_write_at_stays_in_the_open_directory_after_its_path_is_replaced()
    {
        let root = tempdir().unwrap();
        let original = root.path().join("original");
        let outside = root.path().join("outside");
        fs::create_dir(&original).unwrap();
        fs::create_dir(&outside).unwrap();
        let directory = storage::open_private_directory(&original).unwrap();
        let moved = root.path().join("moved");
        fs::rename(&original, &moved).unwrap();
        std::os::unix::fs::symlink(&outside, &original).unwrap();

        atomic_write_at(
            &directory,
            OsStr::new(OPTIONS_FILE),
            b"synthetic-locator",
            0o640,
        )
        .unwrap();

        assert_eq!(
            fs::read(moved.join(OPTIONS_FILE)).unwrap(),
            b"synthetic-locator"
        );
        assert_eq!(
            fs::metadata(moved.join(OPTIONS_FILE))
                .unwrap()
                .permissions()
                .mode()
                & 0o777,
            0o640
        );
        assert!(!outside.join(OPTIONS_FILE).exists());
    }

    #[test]
    fn linux_data_directory_copies_nested_directories_and_permissions_but_no_links_or_leases() {
        let root = tempdir().unwrap();
        let source = root.path().join("source");
        fs::create_dir_all(source.join("nested")).unwrap();
        fs::write(source.join("nested/file.txt"), b"synthetic").unwrap();
        fs::set_permissions(
            source.join("nested/file.txt"),
            fs::Permissions::from_mode(0o640),
        )
        .unwrap();
        fs::set_permissions(source.join("nested"), fs::Permissions::from_mode(0o750)).unwrap();
        fs::write(source.join(LEASE_NAME), b"1").unwrap();
        let destination = root.path().join("destination");
        copy_entry(&source, &destination, &is_lease_file).unwrap();
        assert_eq!(
            fs::read(destination.join("nested/file.txt")).unwrap(),
            b"synthetic"
        );
        assert_eq!(
            fs::metadata(destination.join("nested/file.txt"))
                .unwrap()
                .permissions()
                .mode()
                & 0o777,
            0o640
        );
        assert_eq!(
            fs::metadata(destination.join("nested"))
                .unwrap()
                .permissions()
                .mode()
                & 0o777,
            0o750
        );
        assert!(!destination.join(LEASE_NAME).exists());
        std::os::unix::fs::symlink(source.join("nested"), source.join("link")).unwrap();
        assert!(copy_entry(&source, &root.path().join("again"), &is_lease_file).is_err());
    }

    #[test]
    fn linux_data_directory_status_and_move_read_the_runtime_options_and_report_the_result() {
        let layout = setup();
        let document = locator_document(&layout);
        let status = data_directory_status(&document, &layout.default).unwrap();
        assert_eq!(
            serde_json::to_value(&status).unwrap(),
            json!({"path": layout.default, "isDefault": true})
        );
        assert!(
            !data_directory_status(&document, &layout.target)
                .unwrap()
                .is_default
        );
        assert_eq!(
            data_directory_status(
                &json!({"preferences_directory": "relative"}),
                &layout.default
            ),
            Err("data_directory_unavailable")
        );
        assert_eq!(
            move_data_directory(
                &json!({"preferences_directory": layout.default}),
                Some(&layout.locator),
                &layout.target,
                &layout.default,
                |_, _| -> Result<(), MoveError> { unreachable!("no user directory") },
                || unreachable!("nothing moved"),
            ),
            Err("data_directory_unavailable")
        );
        assert_eq!(
            move_data_directory(
                &document,
                Some(&layout.locator),
                Path::new("relative"),
                &layout.default,
                |_, _| -> Result<(), MoveError> { unreachable!("refused first") },
                || unreachable!("nothing moved"),
            ),
            Err("data_directory_invalid")
        );
        let mut held = Vec::new();
        let moved = move_data_directory(
            &document,
            Some(&layout.locator),
            &layout.target,
            &layout.default,
            |user, dictionaries| -> Result<(), MoveError> {
                held.push((user.to_path_buf(), dictionaries.to_path_buf()));
                Ok(())
            },
            || false,
        )
        .unwrap();
        // `dictionaries` is not a directory in the layout, so the user directory covers it.
        assert_eq!(
            held,
            [(layout.default.join("user"), layout.default.join("user"))]
        );
        assert!(!moved.input_method_restarted());
        assert_eq!(
            serde_json::to_value(&moved).unwrap(),
            json!({
                "path": layout.target,
                "isDefault": false,
                "retainedOldData": false,
                "inputMethodRestarted": false,
            })
        );
        assert_eq!(
            locator_document(&layout)["user_data"],
            json!(layout.target.join("user"))
        );
    }
}
