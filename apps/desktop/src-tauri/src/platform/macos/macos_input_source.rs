//! Install the packaged macOS InputMethodKit bundle without making the
//! settings application own input-method state.
//!
//! The settings app is the public UI for this action, but the input source
//! remains a separate bundle with its existing IMK process boundary.  Copying
//! is deliberately staged and atomic so a failed update never removes a
//! working input source.

use std::ffi::OsStr;
use std::fs;
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};

// 输入法 bundle 带的标识、文件名和可执行文件名，随本设置应用所属的版本而变（版本表 `platforms.macos`，见 `crate::platform::macos::macos_identity`）。full 的 bundle id 是 MetasequoiaIME 的那个而不是本客户端新起的：客户端原地接替那个输入源，而不是与它并列。`validate_bundle` 在打包的 Info.plist 里找这个 bundle id，所以它与 platforms/macos/Info.plist.in（及 scripts/edition_bundle.py 生成的其他版本的 plist）不一致时，拒绝的是正确的 bundle，而不是接受一个错误的。版本表保证任何一个版本的 bundle id 都不出现在另一个版本的 Info.plist 里。
pub(crate) fn input_source_bundle_id() -> &'static str {
    &crate::platform::macos::macos_identity().input_method_bundle_id
}
pub(crate) fn input_source_bundle_name() -> &'static str {
    static NAME: std::sync::OnceLock<String> = std::sync::OnceLock::new();
    NAME.get_or_init(|| crate::platform::macos::macos_identity().input_method_bundle_name())
}
fn input_source_executable() -> &'static str {
    &crate::platform::macos::macos_identity().input_method_name
}
const INITIAL_COMMAND_OUTPUT_CAPACITY: usize = 8 * 1024;
const MAX_INFO_PLIST_BYTES: u64 = 1024 * 1024;
const MAX_LAUNCH_SERVICES_DUMP_BYTES: usize = 8 * 1024 * 1024;
const MAX_INPUT_SOURCE_PREFERENCES_BYTES: usize = 1024 * 1024;
const MAX_PLUTIL_VERSION_BYTES: usize = 1024;
/// 所有用户共享的输入法目录；写入必须经过系统 Installer 的管理员授权。
const SYSTEM_INPUT_METHODS: &str = "/Library/Input Methods";
// root 更新助手（crates/macos-system-updater，标签是它的 `LABEL`）装好后在系统里的位置。系统目录归 root，登录用户的进程换不了里面的输入法，装好之后的更新交给它，不再每次要管理员密码。
const SYSTEM_UPDATER_TOOL: &str = "/Library/PrivilegedHelperTools/app.msime.system-updater";
const SYSTEM_UPDATER_JOB: &str = "/Library/LaunchDaemons/app.msime.system-updater.plist";
const SYSTEM_UPDATER_INBOX: &str = "/Library/Application Support/app.msime.system-updater/inbox";
// 助手要把 200 多 MB 的 bundle 拷进自己的目录再做深度签名校验，实测是几秒的事；留足余量，等不到就按需要授权处理。
const SYSTEM_UPDATER_WAIT: std::time::Duration = std::time::Duration::from_secs(90);

#[derive(Debug)]
pub(crate) enum InstallError {
    SourceUnavailable,
    InvalidBundle,
    HomeUnavailable,
    Io,
    Registration,
    AuthorizationRequired,
    Cancelled,
    /// A first install whose registration the system did not accept: the bundle is left in place, because there is nothing to roll back to and the login session's input source list only picks up an identifier that is new to it at the next login.
    ///
    /// 更新也会报它：登记失败、而替换之前查到本登录会话的注册表里本来就没有这个标识符（首次安装后还没重新登录就打开了更新版的设置应用）。旧版本这次登录同样列不出来，回滚换不来任何东西，所以留下新版本，与首次安装一样提示重新登录。
    RegistrationPending,
}

// Staging and backup directories are named by process id, so two installs in one process - the start-time refresh and the settings page's button, or an uninstall - would work on the same paths; every install and removal holds this for its whole run.
static INSTALL_LOCK: std::sync::Mutex<()> = std::sync::Mutex::new(());

fn bounded_command_output(command: &mut Command, maximum: usize) -> Option<Vec<u8>> {
    let mut child = command
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    bounded_child_output(&mut child, maximum)
}

fn bounded_child_output(child: &mut std::process::Child, maximum: usize) -> Option<Vec<u8>> {
    let stdout = child.stdout.take()?;
    let mut bytes = Vec::with_capacity(maximum.min(INITIAL_COMMAND_OUTPUT_CAPACITY));
    let read = stdout
        .take((maximum.saturating_add(1)) as u64)
        .read_to_end(&mut bytes);
    let oversized = bytes.len() > maximum;
    if read.is_err() || oversized {
        let _ = child.kill();
    }
    let status = child.wait().ok()?;
    if read.is_err() || oversized || !status.success() {
        return None;
    }
    Some(bytes)
}

/// Hold off every other install, refresh or removal of the input method in this process until the guard is dropped.
pub(crate) fn install_lock() -> std::sync::MutexGuard<'static, ()> {
    INSTALL_LOCK
        .lock()
        .unwrap_or_else(|poison| poison.into_inner())
}

fn is_symlink(path: &Path) -> io::Result<bool> {
    Ok(fs::symlink_metadata(path)?.file_type().is_symlink())
}

fn validate_bundle(source: &Path) -> Result<(), InstallError> {
    let metadata = fs::symlink_metadata(source).map_err(|_| InstallError::SourceUnavailable)?;
    if !metadata.is_dir() || metadata.file_type().is_symlink() {
        return Err(InstallError::InvalidBundle);
    }
    for directory in [source.join("Contents"), source.join("Contents/MacOS")] {
        let metadata = fs::symlink_metadata(&directory).map_err(|_| InstallError::InvalidBundle)?;
        if !metadata.is_dir() || metadata.file_type().is_symlink() {
            return Err(InstallError::InvalidBundle);
        }
    }
    let info = source.join("Contents/Info.plist");
    let executable = source
        .join("Contents/MacOS")
        .join(input_source_executable());
    if is_symlink(&info).map_err(|_| InstallError::InvalidBundle)?
        || is_symlink(&executable).map_err(|_| InstallError::InvalidBundle)?
        || !info.is_file()
        || !executable.is_file()
    {
        return Err(InstallError::InvalidBundle);
    }
    let plist = crate::shared::bounded_body::read_bounded(
        crate::shared::atomic_file::open_private(&info).map_err(|_| InstallError::InvalidBundle)?,
        MAX_INFO_PLIST_BYTES as usize,
    )
    .map_err(|_| InstallError::InvalidBundle)?;
    if !String::from_utf8_lossy(&plist).contains(input_source_bundle_id()) {
        return Err(InstallError::InvalidBundle);
    }
    Ok(())
}

/// Whether a symlink at `link`, somewhere below `root`, resolves lexically to a path that is still below `root`.
///
/// A framework is mostly symlinks (`Sparkle.framework/Sparkle -> Versions/Current/Sparkle`, `Versions/Current -> B`), and the bundle's code signature seals them as links: copying their targets instead leaves a framework codesign calls ambiguous, so the input method cannot be launched. They are therefore recreated as links, but only relative ones that stay inside the bundle, so an installed bundle can never point at anything outside itself.
fn link_stays_inside(root: &Path, link: &Path, target: &Path) -> bool {
    use std::path::Component;
    let Some(parent) = link.parent() else {
        return false;
    };
    let Ok(parent) = parent.strip_prefix(root) else {
        return false;
    };
    let mut depth = parent.components().count();
    for component in target.components() {
        match component {
            Component::Normal(_) => depth += 1,
            Component::CurDir => {}
            Component::ParentDir if depth > 0 => depth -= 1,
            _ => return false,
        }
    }
    true
}

fn copy_tree(source: &Path, destination: &Path) -> Result<(), InstallError> {
    copy_tree_within(source, source, destination)
}

fn copy_tree_within(root: &Path, source: &Path, destination: &Path) -> Result<(), InstallError> {
    if let Some(parent) = source.parent() {
        crate::shared::atomic_file::check_directory_ancestors(parent)
            .map_err(|_| InstallError::Io)?;
    }
    if let Some(parent) = destination.parent() {
        crate::shared::atomic_file::check_directory_ancestors(parent)
            .map_err(|_| InstallError::Io)?;
    }
    let metadata = fs::symlink_metadata(source).map_err(|_| InstallError::Io)?;
    if metadata.file_type().is_symlink() {
        let target = fs::read_link(source).map_err(|_| InstallError::Io)?;
        if !link_stays_inside(root, source, &target) {
            return Err(InstallError::InvalidBundle);
        }
        return std::os::unix::fs::symlink(&target, destination).map_err(|_| InstallError::Io);
    }
    if metadata.is_dir() {
        fs::create_dir(destination).map_err(|_| InstallError::Io)?;
        for entry in fs::read_dir(source).map_err(|_| InstallError::Io)? {
            let entry = entry.map_err(|_| InstallError::Io)?;
            copy_tree_within(root, &entry.path(), &destination.join(entry.file_name()))?;
        }
        fs::set_permissions(destination, metadata.permissions()).map_err(|_| InstallError::Io)?;
        return Ok(());
    }
    if !metadata.is_file() {
        return Err(InstallError::InvalidBundle);
    }
    let mut input =
        crate::shared::atomic_file::open_private(source).map_err(|_| InstallError::Io)?;
    if !input.metadata().map_err(|_| InstallError::Io)?.is_file() {
        return Err(InstallError::InvalidBundle);
    }
    let mut output = fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .open(destination)
        .map_err(|_| InstallError::Io)?;
    io::copy(&mut input, &mut output).map_err(|_| InstallError::Io)?;
    output
        .set_permissions(metadata.permissions())
        .map_err(|_| InstallError::Io)?;
    output.sync_all().map_err(|_| InstallError::Io)
}

/// 把暂存副本的目录改成 0755、文件改成 0644（带执行位的改成 0755），符号链接不动。
///
/// 系统目录的副本由 Installer 以 root:wheel 写入，却由登录用户的进程读取：输入法自己、系统设置和 `codesign` 都以普通用户身份打开它。`copy_tree` 原样保留源 bundle 的权限，源里任何一个 0700 目录或 0600 文件（0.55.0 的包里音标和英文释义三个目录就是这样）装进系统目录后普通用户都读不了，签名校验报 the code cannot be read by the verifier（#10329）。权限不在签名封印里，改了不影响签名。
fn make_readable_by_everyone(path: &Path) -> Result<(), InstallError> {
    use std::os::unix::fs::PermissionsExt;
    let metadata = fs::symlink_metadata(path).map_err(|_| InstallError::Io)?;
    if metadata.file_type().is_symlink() {
        return Ok(());
    }
    let mode = if metadata.is_dir() {
        for entry in fs::read_dir(path).map_err(|_| InstallError::Io)? {
            make_readable_by_everyone(&entry.map_err(|_| InstallError::Io)?.path())?;
        }
        0o755
    } else if metadata.permissions().mode() & 0o111 != 0 {
        0o755
    } else {
        0o644
    };
    fs::set_permissions(path, fs::Permissions::from_mode(mode)).map_err(|_| InstallError::Io)
}

fn remove_staging(path: &Path) -> Result<(), InstallError> {
    let metadata = match fs::symlink_metadata(path) {
        Ok(metadata) => metadata,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(()),
        Err(_) => return Err(InstallError::Io),
    };
    if metadata.file_type().is_symlink() {
        return Err(InstallError::InvalidBundle);
    }
    if metadata.is_dir() {
        fs::remove_dir_all(path).map_err(|_| InstallError::Io)
    } else {
        fs::remove_file(path).map_err(|_| InstallError::Io)
    }
}

/// Install a validated bundle below `input_methods`, replacing an existing directory only after the complete copy has succeeded and registration has accepted the staged replacement. A failed registration restores the old bundle before returning the error; with no old bundle it keeps the new one and returns `RegistrationPending`, as `scripts/install.sh` does.
///
/// 有旧版本时，替换之前先用 `listed_before` 查一次本登录会话的注册表（传入的是 `source`，查的是标识符，与哪份 bundle 无关）。登记失败而那时查到的是 `Some(false)`，说明旧版本这次登录本来就列不出来，回滚没有意义：留下新版本、删掉备份，返回 `RegistrationPending`。查到在注册表里或无从判断时照旧回滚。替换之后再查不行：登记后有一段分钟级的注册表空窗，那时查不到不说明什么。
fn install_bundle_at_with_registration<L, F>(
    source: &Path,
    input_methods: &Path,
    listed_before: L,
    register: F,
) -> Result<PathBuf, InstallError>
where
    L: FnOnce(&Path) -> Option<bool>,
    F: FnOnce(&Path) -> Result<(), InstallError>,
{
    validate_bundle(source)?;
    fs::create_dir_all(input_methods).map_err(|_| InstallError::Io)?;
    let target = input_methods.join(input_source_bundle_name());
    match fs::symlink_metadata(&target) {
        Ok(metadata) if metadata.file_type().is_symlink() || !metadata.is_dir() => {
            return Err(InstallError::InvalidBundle);
        }
        Ok(_) => {}
        Err(error) if error.kind() == io::ErrorKind::NotFound => {}
        Err(_) => return Err(InstallError::Io),
    }
    let pid = std::process::id();
    let staging = input_methods.join(format!(".{}.installing-{pid}", input_source_bundle_name()));
    let backup = input_methods.join(format!(".{}.previous-{pid}", input_source_bundle_name()));
    remove_staging(&staging)?;
    if fs::symlink_metadata(&backup).is_ok() {
        return Err(InstallError::Io);
    }
    copy_tree(source, &staging)?;

    let had_previous = fs::symlink_metadata(&target).is_ok();
    let missing_before = had_previous && listed_before(source) == Some(false);
    if had_previous {
        fs::rename(&target, &backup).map_err(|_| {
            let _ = remove_staging(&staging);
            InstallError::Io
        })?;
    }
    if fs::rename(&staging, &target).is_err() {
        let _ = remove_staging(&staging);
        if had_previous {
            let _ = fs::rename(&backup, &target);
        }
        return Err(InstallError::Io);
    }
    if let Err(error) = register(&target) {
        // An identifier that was not in the input source list when the login session began cannot join it before the next login, however the bundle is signed (see platforms/macos/README.md). Deleting the only copy would leave nothing for that login to find.
        if !had_previous {
            return Err(InstallError::RegistrationPending);
        }
        if missing_before {
            fs::remove_dir_all(&backup).map_err(|_| InstallError::Io)?;
            return Err(InstallError::RegistrationPending);
        }
        if fs::remove_dir_all(&target).is_err() {
            return Err(InstallError::Io);
        }
        if had_previous && fs::rename(&backup, &target).is_err() {
            return Err(InstallError::Io);
        }
        return Err(error);
    }
    if had_previous {
        fs::remove_dir_all(&backup).map_err(|_| InstallError::Io)?;
    }
    Ok(target)
}

/// Whether `bundle` is a real directory (not a symlink) whose Info.plist names this product's identifier. The identifier is plain ASCII, which both XML and binary property lists store verbatim.
fn carries_product_identifier(bundle: &Path) -> bool {
    let Ok(metadata) = fs::symlink_metadata(bundle) else {
        return false;
    };
    if !metadata.is_dir() {
        return false;
    }
    let info = bundle.join("Contents/Info.plist");
    if is_symlink(&info).unwrap_or(true) {
        return false;
    }
    let Ok(file) = crate::shared::atomic_file::open_private(&info) else {
        return false;
    };
    let Ok(plist) = crate::shared::bounded_body::read_bounded(file, MAX_INFO_PLIST_BYTES as usize)
    else {
        return false;
    };
    let plist = String::from_utf8_lossy(&plist);
    plist.contains(input_source_bundle_id())
}

/// Copies of this input method in `input_methods`.
fn product_bundles_in(input_methods: &Path) -> Vec<PathBuf> {
    let bundle = input_methods.join(input_source_bundle_name());
    if carries_product_identifier(&bundle) {
        vec![bundle]
    } else {
        Vec::new()
    }
}

/// 两个安装位置都有副本时才报冲突，单独的系统安装是正常安装。
pub(crate) fn system_bundles() -> Vec<PathBuf> {
    let Ok(user) = home_input_methods() else {
        return Vec::new();
    };
    conflicting_system_bundles_in(&user, Path::new(SYSTEM_INPUT_METHODS))
}

fn conflicting_system_bundles_in(user: &Path, system: &Path) -> Vec<PathBuf> {
    if user.join(input_source_bundle_name()).exists() {
        product_bundles_in(system)
    } else {
        Vec::new()
    }
}

/// Install a validated bundle below `input_methods`, replacing an existing
/// directory only after the complete copy has succeeded.
#[cfg(test)]
pub(crate) fn install_bundle_at(
    source: &Path,
    input_methods: &Path,
) -> Result<PathBuf, InstallError> {
    install_bundle_at_with_registration(source, input_methods, |_| None, |_| Ok(()))
}

fn source_candidates(resource_directory: Option<&Path>, current_directory: &Path) -> Vec<PathBuf> {
    let manifest_root = Path::new(env!("CARGO_MANIFEST_DIR"));
    let repository_root = manifest_root.join("../../..");
    let mut candidates = Vec::with_capacity(3);
    if let Some(resource_directory) = resource_directory {
        candidates.push(resource_directory.join(input_source_bundle_name()));
    }
    candidates.push(
        current_directory
            .join("target/macos")
            .join(input_source_bundle_name()),
    );
    candidates.push(
        repository_root
            .join("target/macos")
            .join(input_source_bundle_name()),
    );
    candidates
}

fn find_source(
    resource_directory: Option<&Path>,
    current_directory: &Path,
) -> Result<PathBuf, InstallError> {
    source_candidates(resource_directory, current_directory)
        .into_iter()
        .find(|candidate| validate_bundle(candidate).is_ok())
        .ok_or(InstallError::SourceUnavailable)
}

fn home_input_methods() -> Result<PathBuf, InstallError> {
    let home = std::env::var_os("HOME").ok_or(InstallError::HomeUnavailable)?;
    let home = PathBuf::from(home);
    if !home.is_absolute() {
        return Err(InstallError::HomeUnavailable);
    }
    Ok(home.join("Library/Input Methods"))
}

pub(crate) fn installed_bundle_path() -> Result<PathBuf, InstallError> {
    installed_bundle_path_in(&home_input_methods()?, Path::new(SYSTEM_INPUT_METHODS))
}

/// 设置窗口不承担全局监听；只通知已安装且声明该能力的原生宿主注册或撤销后台项。
pub(crate) fn configure_global_voice(enabled: bool) -> Result<(), String> {
    let bundle = installed_bundle_path().map_err(|_| "input_method_missing")?;
    if !bundle
        .join("Contents/Library/LaunchAgents/app.msime.global-voice.plist")
        .is_file()
    {
        return Err("input_method_update_required".into());
    }
    let executable = bundle
        .join("Contents/MacOS")
        .join(input_source_executable());
    let child = std::process::Command::new(executable)
        .args([
            "--configure-global-voice",
            if enabled { "enable" } else { "disable" },
        ])
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::null())
        .stderr(std::process::Stdio::null())
        .spawn()
        .map_err(|_| "input_method_start_failed")?;
    // 原生 helper 的登记与拉起各有十秒预算，父进程保留五秒收尾余量。
    super::super::desktop::global_voice_setup::wait_for_background_setup(
        child,
        super::super::desktop::global_voice_setup::BACKGROUND_SETUP_TIMEOUT,
    )
}

fn installed_bundle_path_in(
    user_input_methods: &Path,
    system_input_methods: &Path,
) -> Result<PathBuf, InstallError> {
    let user = user_input_methods.join(input_source_bundle_name());
    let system = system_input_methods.join(input_source_bundle_name());
    for bundle in [&user, &system] {
        crate::shared::atomic_file::check_directory_ancestors(bundle.parent().unwrap())
            .map_err(|_| InstallError::InvalidBundle)?;
        match fs::symlink_metadata(bundle) {
            Ok(metadata) if metadata.is_dir() && !metadata.file_type().is_symlink() => {
                return Ok(bundle.to_path_buf());
            }
            Ok(_) => return Err(InstallError::InvalidBundle),
            Err(error) if error.kind() == io::ErrorKind::NotFound => {}
            Err(_) => return Err(InstallError::Io),
        }
    }
    // 两处都没有时指向系统目录：只有装在那里的输入法才算安全输入源，新的安装不再落到用户目录。已有的用户副本仍然优先，上面已经返回了它。
    Ok(system)
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
#[serde(rename_all = "snake_case")]
pub(crate) enum InstallationScope {
    User,
    System,
}

pub(crate) fn installation_scope(target: &Path) -> InstallationScope {
    if target.parent() == Some(Path::new(SYSTEM_INPUT_METHODS)) {
        InstallationScope::System
    } else {
        InstallationScope::User
    }
}

fn install_with_authorization<F>(
    scope: InstallationScope,
    allow_authorization: bool,
    install: F,
) -> Result<(), InstallError>
where
    F: FnOnce() -> Result<(), InstallError>,
{
    if scope == InstallationScope::System && !allow_authorization {
        return Err(InstallError::AuthorizationRequired);
    }
    install()
}

fn command_succeeds(command: &mut Command) -> bool {
    command
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status()
        .is_ok_and(|status| status.success())
}

fn build_system_package(source: &Path, work: &Path) -> Result<PathBuf, InstallError> {
    validate_bundle(source)?;
    let version = bundle_version(source).ok_or(InstallError::InvalidBundle)?;
    let root = work.join("payload");
    fs::create_dir(&root).map_err(|_| InstallError::Io)?;
    let staged = root.join(input_source_bundle_name());
    copy_tree(source, &staged)?;
    make_readable_by_everyone(&staged)?;
    validate_bundle(&staged)?;
    // 签名封印必须在保留框架相对链接的暂存副本上成立，再把它交给 Installer。
    if !command_succeeds(
        Command::new("/usr/bin/codesign")
            .args(["--verify", "--deep", "--strict"])
            .arg(&staged),
    ) {
        return Err(InstallError::InvalidBundle);
    }
    let components = work.join("components.plist");
    if !command_succeeds(
        Command::new("/usr/bin/pkgbuild")
            .arg("--analyze")
            .arg("--root")
            .arg(&root)
            .arg(&components),
    ) {
        return Err(InstallError::Io);
    }
    let name = plist_string(&components, "0.RootRelativeBundlePath");
    if name.as_deref().map(str::trim) != Some(input_source_bundle_name())
        || plist_string(&components, "1.RootRelativeBundlePath").is_some()
    {
        // 固定只有一个顶层输入法组件；嵌入框架由该组件一起原子替换。
        return Err(InstallError::InvalidBundle);
    }
    for (key, kind, value) in [
        ("BundleIsRelocatable", "bool", "false"),
        ("BundleOverwriteAction", "string", "upgrade"),
        ("BundleIsVersionChecked", "bool", "true"),
    ] {
        if !command_succeeds(
            Command::new("/usr/bin/plutil")
                .args(["-replace", &format!("0.{key}"), &format!("-{kind}"), value])
                .arg(&components),
        ) {
            return Err(InstallError::Io);
        }
    }
    let package = work.join("input-method.pkg");
    if !command_succeeds(
        Command::new("/usr/bin/pkgbuild")
            .arg("--root")
            .arg(&root)
            .arg("--component-plist")
            .arg(&components)
            .arg("--identifier")
            .arg(format!("{}.system-install", input_source_bundle_id()))
            .arg("--version")
            .arg(version.build.to_string())
            .args([
                "--ownership",
                "recommended",
                "--install-location",
                SYSTEM_INPUT_METHODS,
            ])
            .arg(&package),
    ) {
        return Err(InstallError::Io);
    }
    Ok(package)
}

// 路径经 argv 传入，再由 AppleScript 按 shell 规则引用；管理员命令和目标不可由页面指定。第 2、3 个参数是随设置应用分发的更新助手和它的 launchd 任务，有就在同一次授权里装上并载入。助手装不上不算安装失败：输入法已经装好，只是以后的更新还要再授权。
const SYSTEM_INSTALL_SCRIPT: &str = r#"on run argv
    set command to "/usr/sbin/installer -pkg " & quoted form of (item 1 of argv) & " -target / >/dev/null 2>&1"
    if (count of argv) is 3 then
        set command to command & " && { /bin/mkdir -p /Library/PrivilegedHelperTools \"/Library/Application Support/app.msime.system-updater/inbox\" && /bin/chmod 1777 \"/Library/Application Support/app.msime.system-updater/inbox\" && /usr/bin/install -o root -g wheel -m 755 " & quoted form of (item 2 of argv) & " /Library/PrivilegedHelperTools/app.msime.system-updater && /usr/bin/install -o root -g wheel -m 644 " & quoted form of (item 3 of argv) & " /Library/LaunchDaemons/app.msime.system-updater.plist && { /bin/launchctl bootout system/app.msime.system-updater; /bin/launchctl bootstrap system /Library/LaunchDaemons/app.msime.system-updater.plist || { /bin/sleep 2; /bin/launchctl bootstrap system /Library/LaunchDaemons/app.msime.system-updater.plist; }; }; true; } >/dev/null 2>&1"
    end if
    try
        do shell script command with administrator privileges
        return "installed"
    on error number errorNumber
        if errorNumber is -128 then return "cancelled"
        return "failed"
    end try
end run"#;

/// 随设置应用分发的更新助手和它的 launchd 任务：`Contents/MacOS/msime-system-updater` 与 `Contents/Resources/app.msime.system-updater.plist`。开发构建没有它们，系统安装照常进行，只是不装助手。
fn packaged_system_updater(resource_directory: &Path) -> Option<(PathBuf, PathBuf)> {
    let tool = resource_directory
        .parent()?
        .join("MacOS/msime-system-updater");
    let job = resource_directory.join("app.msime.system-updater.plist");
    let regular = |path: &Path| fs::symlink_metadata(path).is_ok_and(|metadata| metadata.is_file());
    (regular(&tool) && regular(&job)).then_some((tool, job))
}

fn system_install_result(output: Option<&[u8]>) -> Result<(), InstallError> {
    match output.map(|bytes| bytes.trim_ascii()) {
        Some(b"installed") => Ok(()),
        Some(b"cancelled") => Err(InstallError::Cancelled),
        _ => Err(InstallError::Io),
    }
}

fn install_system_bundle(
    source: &Path,
    target: &Path,
    updater: Option<&(PathBuf, PathBuf)>,
) -> Result<(), InstallError> {
    let work = tempfile::Builder::new()
        .prefix("msime-system-install-")
        .tempdir()
        .map_err(|_| InstallError::Io)?;
    let package = build_system_package(source, work.path())?;
    let mut command = Command::new("/usr/bin/osascript");
    command.args(["-e", SYSTEM_INSTALL_SCRIPT]).arg(&package);
    if let Some((tool, job)) = updater {
        command.arg(tool).arg(job);
    }
    let output = bounded_command_output(&mut command, 128);
    system_install_result(output.as_deref())?;
    validate_bundle(target)?;
    // 系统目录事务已经完成。登记持续失败也保留已签名的新副本。
    register_system_bundle(target)
}

/// The path LaunchServices records bundles through, when it is where macOS keeps it.
const LSREGISTER: &str = "/System/Library/Frameworks/CoreServices.framework/Frameworks/\
LaunchServices.framework/Support/lsregister";

/// Refresh the LaunchServices record for a bundle that was just replaced in place.
///
/// Without it the record still describes the previous copy at that path: the system then refuses to
/// launch the input method when its source is selected, `lsappinfo` reports a null bundle identifier
/// for the process, and the bundle's own `--register-input-source` returns success without the
/// source appearing in the list. All three were observed on the machine this was written on, and one
/// `-f` on the installed path clears them. Best-effort: the install itself has already succeeded, and
/// a machine without the tool is not a reason to fail it.
fn refresh_launch_services(bundle: &Path) {
    if !Path::new(LSREGISTER).exists() {
        return;
    }
    let _ = std::process::Command::new(LSREGISTER)
        .arg("-f")
        .arg(bundle)
        .status();
}

fn launch_services_paths_for_identifier(dump: &str, identifier: &str) -> Vec<PathBuf> {
    let mut path = None;
    let mut matches = Vec::new();
    for line in dump.lines() {
        if let Some(raw) = line.strip_prefix("path:") {
            let raw = raw.trim();
            let raw = raw
                .strip_suffix(')')
                .and_then(|raw| raw.rsplit_once(" (0x").map(|(path, _)| path))
                .unwrap_or(raw);
            path = Some(PathBuf::from(raw));
        } else if line
            .strip_prefix("identifier:")
            .is_some_and(|value| value.trim() == identifier)
        {
            if let Some(path) = path.take() {
                matches.push(path);
            }
        }
    }
    matches
}

/// Remove stale LaunchServices records for this input method before registering its replacement.
///
/// Each build directory is a bundle as far as LaunchServices is concerned. When a developer
/// installs from the settings page, old worktree bundles remain registered under the same
/// identifier and macOS presents each record as another copy of the input source. Keep the bundle
/// being installed and unregister every competing record; missing paths are safe to unregister as
/// well because `lsregister -u` only removes the registry entry.
fn remove_competing_launch_services_records(bundle: &Path) {
    if !Path::new(LSREGISTER).exists() {
        return;
    }
    let mut command = Command::new(LSREGISTER);
    command.arg("-dump");
    let Some(output) = bounded_command_output(&mut command, MAX_LAUNCH_SERVICES_DUMP_BYTES) else {
        return;
    };
    let installed = bundle
        .canonicalize()
        .ok()
        .unwrap_or_else(|| bundle.to_path_buf());
    let dump = String::from_utf8_lossy(&output);
    for stale in launch_services_paths_for_identifier(&dump, input_source_bundle_id()) {
        let same_bundle = stale == bundle
            || stale
                .canonicalize()
                .map(|path| path == installed)
                .unwrap_or(false);
        if same_bundle {
            continue;
        }
        let _ = std::process::Command::new(LSREGISTER)
            .arg("-u")
            .arg(stale)
            .status();
    }
}

fn register_installed_bundle(bundle: &Path) -> Result<(), InstallError> {
    remove_competing_launch_services_records(bundle);
    register_once(bundle)
}

fn register_once(bundle: &Path) -> Result<(), InstallError> {
    refresh_launch_services(bundle);
    let executable = bundle
        .join("Contents/MacOS")
        .join(input_source_executable());
    let status = std::process::Command::new(executable)
        .arg("--register-input-source")
        .status()
        .map_err(|_| InstallError::Registration)?;
    if status.success() {
        Ok(())
    } else {
        Err(InstallError::Registration)
    }
}

/// 设置应用装到系统目录后，登记进程退出成功仍可能在别的进程里查不到输入源（#12302）。
/// 每次都用新进程复查。用户目录有自己的回滚规则，不用登记后的短暂空窗判断要不要回滚。
fn register_system_bundle(bundle: &Path) -> Result<(), InstallError> {
    remove_competing_launch_services_records(bundle);
    register_system_bundle_with(
        || register_once(bundle),
        || registry_lookup(bundle),
        || std::thread::sleep(REGISTRY_PROBE_PAUSE),
    )
}

fn register_system_bundle_with(
    mut register: impl FnMut() -> Result<(), InstallError>,
    mut probe: impl FnMut() -> Option<bool>,
    pause: impl FnMut(),
) -> Result<(), InstallError> {
    let listed = registered_after_retries(
        || {
            if register().is_err() {
                return Some(false);
            }
            probe()
        },
        REGISTRY_PROBE_ATTEMPTS,
        pause,
    );
    // 查询超时或旧版本不认识参数时仍以登记命令的结果为准。
    if listed == Some(false) {
        Err(InstallError::RegistrationPending)
    } else {
        Ok(())
    }
}

/// `--input-source-registered` 的退出码，与 platforms/macos 的 `MSIMEInputSourceRegistryExitCode` 一致；其余退出码（含 1）都当作无从判断。
const REGISTRY_LISTED_EXIT: i32 = 0;
const REGISTRY_MISSING_EXIT: i32 = 3;
/// 查询只做一次 TIS 查找，正常不到一秒。上限防的是一个不认识这个参数的旧版输入法：它会当成普通启动，起 IMK 服务后一直运行。
const REGISTRY_PROBE_TIMEOUT: std::time::Duration = std::time::Duration::from_secs(5);
/// 报「不在注册表里」之前多查几次：登记后的注册表空窗里 `TISCreateInputSourceList` 会暂时查不到（platforms/macos/README.md）。
const REGISTRY_PROBE_ATTEMPTS: usize = 3;
const REGISTRY_PROBE_PAUSE: std::time::Duration = std::time::Duration::from_secs(1);

/// 本登录会话的输入源注册表里有没有已装的输入法：跑一次已装 bundle 的 `--input-source-registered`，它只读。查不到时隔一会儿再查，几次都查不到才是 `Some(false)`；没装、bundle 不对、跑不起来或超时都是 `None`。
///
/// 首次安装后同一个登录会话里再打开设置应用，已装版本与内嵌版本相同，启动检查报 `up_to_date`，单看这一点分不出「登记好了等用户添加」和「这次登录看不到它、要重新登录」，状态请求用它来区分。
pub(crate) fn input_source_registered() -> Option<bool> {
    let bundle = installed_bundle_path().ok()?;
    validate_bundle(&bundle).ok()?;
    registered_after_retries(
        || registry_lookup(&bundle),
        REGISTRY_PROBE_ATTEMPTS,
        || std::thread::sleep(REGISTRY_PROBE_PAUSE),
    )
}

/// 跑 `bundle` 里输入法可执行文件的 `--input-source-registered` 查一次，不重试。查的是本登录会话的注册表里有没有这个标识符，所以设置应用内嵌的那份和已装的那份查出来一样。
fn registry_lookup(bundle: &Path) -> Option<bool> {
    let executable = bundle
        .join("Contents/MacOS")
        .join(input_source_executable());
    registry_probe_exit_code(&executable, REGISTRY_PROBE_TIMEOUT)
        .and_then(registered_from_exit_code)
}

fn registered_from_exit_code(code: i32) -> Option<bool> {
    match code {
        REGISTRY_LISTED_EXIT => Some(true),
        REGISTRY_MISSING_EXIT => Some(false),
        _ => None,
    }
}

/// 最多查 `attempts` 次，两次之间 `pause`：查到或无从判断就立即返回，只有每次都查不到才是 `Some(false)`。
fn registered_after_retries(
    mut probe: impl FnMut() -> Option<bool>,
    attempts: usize,
    mut pause: impl FnMut(),
) -> Option<bool> {
    let mut answer = None;
    for attempt in 0..attempts {
        if attempt > 0 {
            pause();
        }
        answer = probe();
        if answer != Some(false) {
            break;
        }
    }
    answer
}

/// 带上 `--input-source-registered` 跑 `executable`，返回退出码；起不来、被信号结束或超时（超时会杀掉它）为 `None`。
fn registry_probe_exit_code(executable: &Path, timeout: std::time::Duration) -> Option<i32> {
    let mut child = Command::new(executable)
        .arg("--input-source-registered")
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let deadline = std::time::Instant::now() + timeout;
    loop {
        match child.try_wait() {
            Ok(Some(status)) => return status.code(),
            Ok(None) if std::time::Instant::now() < deadline => {
                std::thread::sleep(std::time::Duration::from_millis(20));
            }
            Ok(None) | Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return None;
            }
        }
    }
}

fn install_unlocked(resource_directory: Option<&Path>, target: &Path) -> Result<(), InstallError> {
    let source = find_source(
        resource_directory,
        &std::env::current_dir().map_err(|_| InstallError::SourceUnavailable)?,
    )?;
    if installation_scope(target) == InstallationScope::System {
        let updater = resource_directory.and_then(packaged_system_updater);
        let result = install_system_bundle(&source, target, updater.as_ref());
        if result.is_ok() || matches!(result, Err(InstallError::RegistrationPending)) {
            stop_running_copies(target);
            refresh_system_input_source_lists();
        }
        return result;
    }
    let input_methods = target.parent().ok_or(InstallError::InvalidBundle)?;
    let result = install_bundle_at_with_registration(
        &source,
        input_methods,
        registry_lookup,
        register_installed_bundle,
    );
    if after_install_refreshes(&result) {
        stop_running_copies(target);
        refresh_system_input_source_lists();
    }
    result.map(|_| ())
}

/// 任务文件里记的助手版本（`EnvironmentVariables.MSIME_SYSTEM_UPDATER_VERSION`），读不出来时为 None。
fn system_updater_version(job: &Path) -> Option<u64> {
    plist_string(job, "EnvironmentVariables.MSIME_SYSTEM_UPDATER_VERSION")?
        .trim()
        .parse()
        .ok()
}

/// 系统安装的更新助手是不是该换了：没装（早先的系统安装没有它）或者比设置应用随附的旧。助手自己只在管理员授权的安装里更换，所以这时要提示授权修复。不是打包运行、没有随附的助手时没有可换的，不算。
fn system_updater_outdated_with(packaged_job: Option<&Path>, installed_job: &Path) -> bool {
    let Some(packaged) = packaged_job.and_then(system_updater_version) else {
        return false;
    };
    system_updater_version(installed_job).is_none_or(|installed| installed < packaged)
}

pub(crate) fn system_updater_outdated(resource_directory: &Path) -> bool {
    let packaged = packaged_system_updater(resource_directory);
    let tool_installed =
        fs::symlink_metadata(SYSTEM_UPDATER_TOOL).is_ok_and(|metadata| metadata.is_file());
    system_updater_outdated_with(
        packaged.as_ref().map(|(_, job)| job.as_path()),
        // 程序不在时任务文件说什么都不算数。
        if tool_installed {
            Path::new(SYSTEM_UPDATER_JOB)
        } else {
            Path::new("")
        },
    )
}

/// 把 `source` 交给更新助手：先用点开头的名字拷进收件目录，拷完再改名。助手不碰点开头的条目，所以它看到的总是一份拷完的 bundle。返回提交在收件目录里的路径。
fn submit_to_system_updater(source: &Path, inbox: &Path) -> Result<PathBuf, InstallError> {
    validate_bundle(source)?;
    let stamp = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map_or(0, |elapsed| elapsed.as_nanos());
    let name = format!("{}-{stamp}.app", std::process::id());
    let staging = inbox.join(format!(".{name}"));
    let submission = inbox.join(&name);
    let result = copy_tree(source, &staging)
        .and_then(|()| fs::rename(&staging, &submission).map_err(|_| InstallError::Io));
    if result.is_err() {
        let _ = fs::remove_dir_all(&staging);
    }
    result.map(|()| submission)
}

/// 不经授权更新系统目录里的输入法：交给更新助手，等它把 `target` 换成 `source` 的构建。助手没装、它拒绝了这份 bundle 或者迟迟没换，都报需要授权，由「修复」走管理员授权的那条路。
///
/// 助手只装构建号更大的 bundle，所以不更大时不必提交：同版本不同修订的重打包、读不出版本的已装副本都属于这种情况。
fn update_through_system_updater(
    source: &Path,
    target: &Path,
    inbox: &Path,
    wait: std::time::Duration,
) -> Result<(), InstallError> {
    let wanted = bundle_version(source).ok_or(InstallError::InvalidBundle)?;
    if !bundle_version(target).is_some_and(|installed| installed.build < wanted.build) {
        return Err(InstallError::AuthorizationRequired);
    }
    let submission =
        submit_to_system_updater(source, inbox).map_err(|_| InstallError::AuthorizationRequired)?;
    let updated =
        || bundle_version(target).is_some_and(|installed| installed.build == wanted.build);
    let deadline = std::time::Instant::now() + wait;
    loop {
        if updated() {
            return Ok(());
        }
        // 助手处理完一份提交，装上也好、拒绝也好，都会把它从收件目录删掉。提交没了而已装的那份没换，就是被拒绝了，不必等到时限。删除在交换之后，所以先再读一次版本。
        if fs::symlink_metadata(&submission).is_err() {
            return if updated() {
                Ok(())
            } else {
                Err(InstallError::AuthorizationRequired)
            };
        }
        if std::time::Instant::now() >= deadline {
            // 没人来取（助手没在运行）：把提交收回。留在收件目录里的话，每次启动检查都会再攒下一份两百多 MB 的 bundle。
            let _ = fs::remove_dir_all(&submission);
            return Err(InstallError::AuthorizationRequired);
        }
        std::thread::sleep(std::time::Duration::from_millis(250));
    }
}

/// 启动检查对系统安装的处理：不弹授权。更新助手在时由它静默替换，然后和授权安装一样停掉旧进程、刷新输入源列表并重新登记。
fn refresh_system_install_silently(source: &Path, target: &Path) -> Result<(), InstallError> {
    let installed =
        |path: &str| fs::symlink_metadata(path).is_ok_and(|metadata| metadata.is_file());
    if !installed(SYSTEM_UPDATER_TOOL) || !installed(SYSTEM_UPDATER_JOB) {
        return Err(InstallError::AuthorizationRequired);
    }
    update_through_system_updater(
        source,
        target,
        Path::new(SYSTEM_UPDATER_INBOX),
        SYSTEM_UPDATER_WAIT,
    )?;
    // 顺序与授权安装一致（`install_system_bundle` 之后才在 `install_unlocked` 里停进程）：先登记再停旧进程。反过来的话，系统会在 LaunchServices 记录还指着旧副本时重新拉起输入法。
    validate_bundle(target)?;
    let registered = register_system_bundle(target);
    stop_running_copies(target);
    refresh_system_input_source_lists();
    registered
}

/// 装好之后要不要停掉旧进程、刷新系统设置的输入源缓存。`RegistrationPending` 也要：bundle 已经留在原处，而登记后查不到源不一定是「新标识符要等下次登录」，也可能只是 platforms/macos/README.md 记的那段登记后分钟级的注册表空窗；那时源过一会儿就进了注册表，系统设置「添加」对话框读的却仍是登录时写下的旧缓存，不清掉就要等到下次登录才列得出来。
fn after_install_refreshes(result: &Result<PathBuf, InstallError>) -> bool {
    matches!(result, Ok(_) | Err(InstallError::RegistrationPending))
}

/// The keyboard settings extension that hosts System Settings' 「添加」 dialog: its bundle identifier names its per-user cache directory.
const KEYBOARD_SETTINGS_EXTENSION_ID: &str = "com.apple.Keyboard-Settings.extension";
const KEYBOARD_SETTINGS_EXTENSION_EXECUTABLE: &str =
    "/System/Library/ExtensionKit/Extensions/KeyboardSettings.appex/Contents/MacOS/KeyboardSettings";
/// The input source cache files a process keeps in its own directory under the per-user cache directory (`getconf DARWIN_USER_CACHE_DIR`), `com.apple.IntlDataCache.le.kbdx` and its siblings.
const INPUT_SOURCE_CACHE_PREFIX: &str = "com.apple.IntlDataCache.le";

fn pkill(signal: Option<&str>, arguments: &[&OsStr]) {
    let mut command = Command::new("/usr/bin/pkill");
    if let Some(signal) = signal {
        command.arg(signal);
    }
    let _ = command
        .args(arguments)
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status();
}

/// Make the system's input source pickers show the input modes and icons of the bundle that was just installed, as `scripts/install.sh` does, so that a mode an update adds can be added without logging out.
///
/// System Settings' 「添加」 dialog runs in the keyboard settings extension, which reads the input source list from its own `com.apple.IntlDataCache.le*` files in the per-user cache directory. The system writes them at login and not when an input method is replaced, so a mode an update adds (藏 and 笔画 after 0.51.1) is registered - `TISCreateInputSourceList` returns it - yet missing from the dialog. With the files gone, the extension's next launch rebuilds them from the current registry and the new modes are listed; measured on macOS 27.0.1. A running extension keeps the list it already read, and an open System Settings does not start a new one for the pane it is showing, so both are stopped: System Settings holds no unsaved state, and the next time it is opened it starts the extension afresh.
///
/// The Ctrl+Space switcher beside the caret (CursorUIViewService) and the held-shortcut switcher (TextInputSwitcher) read the list and its icons once per process; both ignore SIGTERM, and launchd starts each again when it is next needed.
///
/// Best-effort, like `refresh_launch_services`: the install has already succeeded, and if this does nothing the new modes appear after the next login as before.
fn refresh_system_input_source_lists() {
    pkill(None, &[OsStr::new("-x"), OsStr::new("System Settings")]);
    pkill(
        None,
        &[
            OsStr::new("-f"),
            OsStr::new(&literal_process_pattern(Path::new(
                KEYBOARD_SETTINGS_EXTENSION_EXECUTABLE,
            ))),
        ],
    );
    if let Some(output) = bounded_command_output(
        Command::new("/usr/bin/getconf").arg("DARWIN_USER_CACHE_DIR"),
        4096,
    ) {
        let cache = PathBuf::from(String::from_utf8_lossy(&output).trim())
            .join(KEYBOARD_SETTINGS_EXTENSION_ID);
        clear_input_source_cache(&cache);
    }
    pkill(
        Some("-KILL"),
        &[OsStr::new("-x"), OsStr::new("CursorUIViewService")],
    );
    pkill(
        Some("-KILL"),
        &[OsStr::new("-x"), OsStr::new("TextInputSwitcher")],
    );
}

/// A pattern for `pkill -f` that matches `path` literally: the text is an extended regular expression, and a bundle path holds at least the `.` of `.app`.
fn literal_process_pattern(path: &Path) -> String {
    let mut pattern = String::new();
    for character in path.to_string_lossy().chars() {
        if "\\.^$*+?()[]{}|".contains(character) {
            pattern.push('\\');
        }
        pattern.push(character);
    }
    pattern
}

fn clear_input_source_cache(cache: &Path) {
    if !cache.is_absolute() || crate::shared::atomic_file::check_directory_ancestors(cache).is_err()
    {
        return;
    }
    let Ok(metadata) = fs::symlink_metadata(cache) else {
        return;
    };
    if !metadata.is_dir() || metadata.file_type().is_symlink() {
        return;
    }
    #[cfg(unix)]
    {
        let Ok(descriptor) = crate::shared::atomic_file::open_private_directory(cache) else {
            return;
        };
        let Ok(mut directory) = rustix::fs::Dir::new(descriptor) else {
            return;
        };
        clear_input_source_cache_directory(&mut directory);
    }
    #[cfg(not(unix))]
    {
        for entry in fs::read_dir(cache).into_iter().flatten().flatten() {
            if entry
                .file_name()
                .to_string_lossy()
                .starts_with(INPUT_SOURCE_CACHE_PREFIX)
            {
                let _ = fs::remove_file(entry.path());
            }
        }
    }
}

#[cfg(unix)]
fn clear_input_source_cache_directory(directory: &mut rustix::fs::Dir) {
    while let Some(entry) = directory.read() {
        let Ok(entry) = entry else {
            continue;
        };
        if !entry
            .file_name()
            .to_bytes()
            .starts_with(INPUT_SOURCE_CACHE_PREFIX.as_bytes())
        {
            continue;
        }
        let Ok(descriptor) = directory.fd() else {
            continue;
        };
        let _ = rustix::fs::unlinkat(descriptor, entry.file_name(), rustix::fs::AtFlags::empty());
    }
}

/// 仅停止当前用户的旧输入法进程，让系统在下次请求时启动新版本；其他登录用户自行重启。
fn stop_running_copies(bundle: &Path) {
    let executable = bundle
        .join("Contents/MacOS")
        .join(input_source_executable());
    let _ = Command::new("/usr/bin/pkill")
        .arg("-u")
        .arg(rustix::process::getuid().as_raw().to_string())
        .arg("-f")
        .arg(literal_process_pattern(&executable))
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status();
}

/// Whether a launch's HostOptions override makes it a development run, which must not refresh the installed input method.
///
/// The input method passes the standard locator whenever it opens a settings page, and that launch has to refresh like any other, or a user who only ever opens settings from the input method's menu stays on the old input method indefinitely. Only a different file - the one a development host passes - holds the refresh back.
pub(crate) fn development_options_override(
    options_override: Option<&OsStr>,
    standard_options: Option<&Path>,
) -> bool {
    match options_override {
        None => false,
        Some(path) => standard_options != Some(Path::new(path)),
    }
}

/// The version an input method bundle declares: `CFBundleShortVersionString` first, then `CFBundleVersion`.
///
/// 短版本号是发布版本，按数字逐段比较并忽略末尾零（0.50 等于 0.50.0）。构建号用于排列同一发布版本的构建；发布 bundle 还带有 `MSIMEInputSourceRevision`，资源变化时即使构建号相同也能触发刷新。
#[derive(Debug, Clone)]
pub(crate) struct BundleVersion {
    short: Vec<u64>,
    build: u64,
    revision: Option<String>,
    text: String,
}

impl BundleVersion {
    fn parse_with_revision(short: &str, build: &str, revision: Option<String>) -> Option<Self> {
        let short = short.trim();
        let build = build.trim();
        let mut components = short
            .split('.')
            .map(|component| component.parse::<u64>().ok())
            .collect::<Option<Vec<_>>>()?;
        while components.last() == Some(&0) {
            components.pop();
        }
        Some(Self {
            short: components,
            build: build.parse().ok()?,
            revision: revision.filter(|value| !value.is_empty()),
            text: format!("{short} ({build})"),
        })
    }

    /// The version as the user reads it, e.g. `0.50.0 (7289)`.
    pub(crate) fn label(&self) -> &str {
        &self.text
    }
}

impl PartialEq for BundleVersion {
    fn eq(&self, other: &Self) -> bool {
        self.cmp(other) == std::cmp::Ordering::Equal
    }
}

impl Eq for BundleVersion {}

impl PartialOrd for BundleVersion {
    fn partial_cmp(&self, other: &Self) -> Option<std::cmp::Ordering> {
        Some(self.cmp(other))
    }
}

impl Ord for BundleVersion {
    fn cmp(&self, other: &Self) -> std::cmp::Ordering {
        self.short
            .cmp(&other.short)
            .then(self.build.cmp(&other.build))
    }
}

fn plist_string(info: &Path, key: &str) -> Option<String> {
    let file = crate::shared::atomic_file::open_private(info).ok()?;
    let plist =
        crate::shared::bounded_body::read_bounded(file, MAX_INFO_PLIST_BYTES as usize).ok()?;
    let mut command = Command::new("/usr/bin/plutil");
    command
        .args(["-extract", key, "raw", "-o", "-", "-"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null());
    let mut child = command.spawn().ok()?;
    let mut stdin = child.stdin.take()?;
    if stdin.write_all(&plist).is_err() {
        let _ = child.kill();
        let _ = child.wait();
        return None;
    }
    drop(stdin);
    let output = bounded_child_output(&mut child, MAX_PLUTIL_VERSION_BYTES)?;
    String::from_utf8(output).ok()
}

/// Read a bundle's version through `plutil`, which accepts both XML and binary property lists. Missing or non-numeric values give `None`.
pub(crate) fn bundle_version(bundle: &Path) -> Option<BundleVersion> {
    let info = bundle.join("Contents/Info.plist");
    let short = plist_string(&info, "CFBundleShortVersionString")?;
    let build = plist_string(&info, "CFBundleVersion")?;
    let revision = plist_string(&info, "MSIMEInputSourceRevision");
    BundleVersion::parse_with_revision(&short, &build, revision)
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(crate) enum Refresh {
    Install,
    Update,
    UpToDate,
    /// Nothing of this product is installed yet and the caller asked to leave a first install to the user, who starts it from the settings app's install window.
    Deferred,
}

/// What the start-time check does with the bundle the settings app carries.
///
/// 从不降级：已装的那份完全可能比正在打开的设置应用随附的新，比如装了新版之后又打开了留在别处的旧版设置应用、用 `scripts/install.sh` 装了更新的构建，或者带 `SUFeedURL` 的构建经 Sparkle 更新过，这时替换会把用户退回旧版本。已装 bundle 的版本读不出来时，换成读得出版本的随附副本，因为没有任何迹象说它更新；随附副本的版本读不出来时，从不替换已经装好的任何东西。
pub(crate) fn refresh_decision(
    bundled: Option<&BundleVersion>,
    installed: Option<&BundleVersion>,
    installed_exists: bool,
) -> Refresh {
    if !installed_exists {
        return Refresh::Install;
    }
    match (bundled, installed) {
        (None, _) => Refresh::UpToDate,
        (Some(_), None) => Refresh::Update,
        (Some(bundled), Some(installed)) if bundled > installed => Refresh::Update,
        // 预发布包在发布工作流之外重打时可能沿用相同的营销版本和构建号。嵌入的源码修订覆盖了随输入法分发的资源，因此不能因为数字版本恰好相同就留下旧 bundle。
        (Some(bundled), Some(installed))
            if bundled == installed
                && bundled.revision.is_some()
                && bundled.revision != installed.revision =>
        {
            Refresh::Update
        }
        _ => Refresh::UpToDate,
    }
}

#[derive(Debug)]
pub(crate) struct RefreshOutcome {
    pub(crate) refresh: Refresh,
    pub(crate) bundled: Option<BundleVersion>,
    pub(crate) installed: Option<BundleVersion>,
}

/// The start-time check against explicit paths, with the installation step injected so tests never register anything.
fn ensure_current_with<F>(
    source: &Path,
    target: &Path,
    defer_first_install: bool,
    install_source: F,
) -> Result<RefreshOutcome, InstallError>
where
    F: FnOnce() -> Result<(), InstallError>,
{
    refresh_with(source, target, defer_first_install, false, install_source)
}

/// The settings page's repair against explicit paths, with the installation step injected so tests never register anything.
fn repair_with<F>(
    source: &Path,
    target: &Path,
    install_source: F,
) -> Result<RefreshOutcome, InstallError>
where
    F: FnOnce() -> Result<(), InstallError>,
{
    refresh_with(source, target, false, true, install_source)
}

/// The start-time check and the repair share everything but what an installed copy of the same version means: current to the check, possibly damaged to the repair.
fn refresh_with<F>(
    source: &Path,
    target: &Path,
    defer_first_install: bool,
    replace_same_version: bool,
    install_source: F,
) -> Result<RefreshOutcome, InstallError>
where
    F: FnOnce() -> Result<(), InstallError>,
{
    validate_bundle(source)?;
    match fs::symlink_metadata(target) {
        Ok(metadata) if metadata.file_type().is_symlink() => {
            return Err(InstallError::InvalidBundle)
        }
        Ok(_) => {}
        Err(error) if error.kind() == io::ErrorKind::NotFound => {}
        Err(_) => return Err(InstallError::Io),
    }
    let bundled = bundle_version(source);
    let installed = bundle_version(target);
    let refresh = match refresh_decision(bundled.as_ref(), installed.as_ref(), target.exists()) {
        Refresh::UpToDate if replace_same_version && bundled.is_some() && bundled == installed => {
            Refresh::Update
        }
        refresh => refresh,
    };
    if refresh == Refresh::UpToDate {
        return Ok(RefreshOutcome {
            refresh,
            bundled,
            installed,
        });
    }
    if refresh == Refresh::Install && defer_first_install && !any_product_bundle_beside(target) {
        return Ok(RefreshOutcome {
            refresh: Refresh::Deferred,
            bundled,
            installed: None,
        });
    }
    install_source()?;
    Ok(RefreshOutcome {
        refresh,
        installed: bundle_version(target),
        bundled,
    })
}

/// Install the packaged input method when it is missing and refresh it when the packaged copy is newer, the way the Windows installer registers its TSF DLLs on every install and upgrade.
///
/// Only the bundle inside a packaged app's own `Contents/Resources` is considered - never a `target/macos` build, nor the copy tauri-build places next to a `cargo run` binary - so running a development build does not replace the input method a developer has installed. `SourceUnavailable` means the resource directory is not a packaged app's, or that build carries no input method at all.
///
/// With `defer_first_install`, a machine that has never had this input method is left as it is and reported as `Refresh::Deferred`.
pub(crate) fn ensure_current(
    resource_directory: &Path,
    defer_first_install: bool,
) -> Result<RefreshOutcome, InstallError> {
    if !is_packaged_resource_directory(resource_directory) {
        return Err(InstallError::SourceUnavailable);
    }
    let _guard = install_lock();
    let source = resource_directory.join(input_source_bundle_name());
    let target = installed_bundle_path()?;
    ensure_current_with(
        &source,
        &target,
        defer_first_install,
        || match installation_scope(&target) {
            InstallationScope::System => refresh_system_install_silently(&source, &target),
            InstallationScope::User => install_unlocked(Some(resource_directory), &target),
        },
    )
}

/// The settings page's 「修复输入源」: like `ensure_current` it installs a missing copy, replaces an older one and never downgrades, but it also reinstalls a copy of the same version. A readable version says nothing about the rest of the bundle - a cleaner tool or a partial copy can leave the Info.plist intact and the executable, framework or signature broken - and the old 「安装 / 更新」 button this replaces overwrote such a copy.
pub(crate) fn repair(resource_directory: &Path) -> Result<RefreshOutcome, InstallError> {
    if !is_packaged_resource_directory(resource_directory) {
        return Err(InstallError::SourceUnavailable);
    }
    let _guard = install_lock();
    let source = resource_directory.join(input_source_bundle_name());
    let target = installed_bundle_path()?;
    repair_with(&source, &target, || {
        install_with_authorization(installation_scope(&target), true, || {
            install_unlocked(Some(resource_directory), &target)
        })
    })
}

/// 首次安装按给定范围安装（设置应用一律传系统范围）；已安装副本继续沿用其位置，避免生成第二份。
pub(crate) fn first_install(
    resource_directory: &Path,
    scope: InstallationScope,
) -> Result<RefreshOutcome, InstallError> {
    if !is_packaged_resource_directory(resource_directory) {
        return Err(InstallError::SourceUnavailable);
    }
    let _guard = install_lock();
    let source = resource_directory.join(input_source_bundle_name());
    let installed = installed_bundle_path()?;
    let target = if installed.exists() || scope == InstallationScope::User {
        installed
    } else {
        Path::new(SYSTEM_INPUT_METHODS).join(input_source_bundle_name())
    };
    ensure_current_with(&source, &target, false, || {
        install_with_authorization(installation_scope(&target), true, || {
            install_unlocked(Some(resource_directory), &target)
        })
    })
}

/// 「迁移到系统目录」：把装在用户目录的输入法换成 `/Library/Input Methods` 里的一份，再移走用户副本。装在用户目录的输入法不算安全输入源，安全输入期间会被 macOS 停用；启用的输入源按 bundle 标识记在系统偏好里，标识没变，所以换位置之后不用重新添加，个人数据也不在 bundle 里。
pub(crate) fn migrate_to_system(resource_directory: &Path) -> Result<RefreshOutcome, InstallError> {
    if !is_packaged_resource_directory(resource_directory) {
        return Err(InstallError::SourceUnavailable);
    }
    let _guard = install_lock();
    let bundled = resource_directory.join(input_source_bundle_name());
    let user = home_input_methods()?.join(input_source_bundle_name());
    let system = Path::new(SYSTEM_INPUT_METHODS).join(input_source_bundle_name());
    let updater = packaged_system_updater(resource_directory);
    let outcome = migrate_to_system_with(
        &bundled,
        &user,
        &system,
        |source| install_system_bundle(source, &system, updater.as_ref()),
        stop_running_copies,
    )?;
    // 用户副本移走之后再登记一次：安装时那次登记是在两份并存的情况下做的。
    let registered = register_system_bundle(&system);
    stop_running_copies(&system);
    refresh_system_input_source_lists();
    registered?;
    Ok(outcome)
}

/// 迁移时装进系统目录的那一份：用户副本比设置应用随附的新（Sparkle 更新过它）而且完好时用它，否则用随附的。拿随附的旧版本去换会把用户悄悄退回旧版本。
fn migration_source<'a>(bundled: &'a Path, user: &'a Path) -> &'a Path {
    let newer = match (bundle_version(user), bundle_version(bundled)) {
        (Some(installed), Some(bundled)) => installed > bundled,
        _ => false,
    };
    if newer && validate_bundle(user).is_ok() {
        user
    } else {
        bundled
    }
}

/// The migration against explicit paths, with the privileged install and the process stop injected so tests never ask for authorization.
fn migrate_to_system_with<I, S>(
    bundled: &Path,
    user: &Path,
    system: &Path,
    install: I,
    stop: S,
) -> Result<RefreshOutcome, InstallError>
where
    I: FnOnce(&Path) -> Result<(), InstallError>,
    S: FnOnce(&Path),
{
    validate_bundle(bundled)?;
    match fs::symlink_metadata(user) {
        Ok(metadata) if metadata.is_dir() && !metadata.file_type().is_symlink() => {}
        // 没有用户副本就没有可迁移的；链接不是我们装的，不去动它指向的东西。
        _ => return Err(InstallError::InvalidBundle),
    }
    match install(migration_source(bundled, user)) {
        Ok(()) | Err(InstallError::RegistrationPending) => {}
        Err(error) => return Err(error),
    }
    // 系统副本装好之后才动用户副本：授权被取消或安装失败时上面已经返回，原来的安装原样留着。
    validate_bundle(system).map_err(|_| InstallError::InvalidBundle)?;
    stop(user);
    fs::remove_dir_all(user).map_err(|_| InstallError::Io)?;
    Ok(RefreshOutcome {
        refresh: Refresh::Install,
        bundled: bundle_version(bundled),
        installed: bundle_version(system),
    })
}

/// Whether the directory `target` would be installed into holds a copy of this input method.
fn any_product_bundle_beside(target: &Path) -> bool {
    target
        .parent()
        .is_some_and(|input_methods| !product_bundles_in(input_methods).is_empty())
}

/// 用户和系统目录均未安装时才显示首次安装窗口；这里只读检查，不请求授权。
pub(crate) fn first_install_pending(resource_directory: &Path) -> bool {
    installed_bundle_path()
        .map(|target| first_install_pending_for(resource_directory, &target))
        .unwrap_or(false)
}

/// 首次安装窗口也覆盖安装目录里残留的损坏 bundle。启动检查会把这种目录判成需要安装，不能因为路径存在就把用户送进没有「立即安装」按钮的设置页。
fn first_install_pending_for(resource_directory: &Path, target: &Path) -> bool {
    if !is_packaged_resource_directory(resource_directory)
        || validate_bundle(&resource_directory.join(input_source_bundle_name())).is_err()
    {
        return false;
    }
    match fs::symlink_metadata(target) {
        Err(error) if error.kind() == io::ErrorKind::NotFound => true,
        Ok(metadata) if metadata.is_dir() && !metadata.file_type().is_symlink() => {
            validate_bundle(target).is_err() && !any_product_bundle_beside(target)
        }
        _ => false,
    }
}

/// Whether `resource_directory` is the `Contents/Resources` of an `.app` bundle. A development run's resource directory is the cargo output directory, where tauri-build has copied the development input method with its framework symlinks flattened.
pub(crate) fn is_packaged_resource_directory(resource_directory: &Path) -> bool {
    resource_directory.file_name() == Some("Resources".as_ref())
        && resource_directory
            .parent()
            .filter(|contents| contents.file_name() == Some("Contents".as_ref()))
            .and_then(Path::parent)
            .and_then(Path::extension)
            == Some("app".as_ref())
}

/// Whether an enabled input source list, as JSON, has any entry for this input method.
/// Whether the list still has this input method itself, the `Keyboard Input Method` entry, rather than any entry of it. System Settings shows the input method's modes only while that entry is there, and removing the last visible mode there can drop it and leave a mode entry behind, which no page shows and so nobody can remove (measured on macOS 27: an orphaned `.Cantonese` entry with no parent entry, while Input Sources listed nothing of 水杉输入法).
fn input_method_in_input_source_list(json: &[u8]) -> Option<bool> {
    let list: serde_json::Value = serde_json::from_slice(json).ok()?;
    Some(list.as_array()?.iter().any(|entry| {
        entry.get("Bundle ID").and_then(serde_json::Value::as_str) == Some(input_source_bundle_id())
            && entry
                .get("InputSourceKind")
                .and_then(serde_json::Value::as_str)
                == Some("Keyboard Input Method")
    }))
}

/// Whether System Settings still shows this input method, so an uninstall has to wait for the user to remove it there. `None` when no list can be read.
pub(crate) fn input_method_listed() -> Option<bool> {
    input_method_enabled_from_installed_bundle().or_else(|| {
        preferred_input_source_list(ENABLED_INPUT_SOURCE_LISTS.iter().map(|(domain, key)| {
            input_method_in_input_source_list(&preference_list_json(domain, key)?)
        }))
    })
}

fn enabled_in_input_source_list(json: &[u8]) -> Option<bool> {
    let list: serde_json::Value = serde_json::from_slice(json).ok()?;
    Some(list.as_array()?.iter().any(|entry| {
        entry.get("Bundle ID").and_then(serde_json::Value::as_str) == Some(input_source_bundle_id())
    }))
}

/// The preference lists macOS records enabled input sources in. Current releases keep third-party input methods in `com.apple.inputsources` and leave them out of the HIToolbox list, which only still carries Apple's own sources; older releases kept everything in the HIToolbox list.
const ENABLED_INPUT_SOURCE_LISTS: [(&str, &str); 2] = [
    (
        "com.apple.inputsources",
        "AppleEnabledThirdPartyInputSources",
    ),
    ("com.apple.HIToolbox", "AppleEnabledInputSources"),
];

/// Enabled when any list has this input method; `None` only when no list could be read, since a release that does not use one of them simply has no such key.
fn enabled_in_any_list(lists: impl IntoIterator<Item = Option<bool>>) -> Option<bool> {
    lists
        .into_iter()
        .flatten()
        .reduce(|any, enabled| any || enabled)
}

/// 优先采用第一个可读的输入源列表。当前 macOS 以现代第三方列表为准；旧版 HIToolbox 列表只在现代列表不可读时回退使用。
fn preferred_input_source_list(lists: impl IntoIterator<Item = Option<bool>>) -> Option<bool> {
    lists.into_iter().flatten().next()
}

/// Whether the user has this input method in the System Settings input source list. `None` when the list cannot be read.
///
/// Read through `defaults export`, which asks cfprefsd, rather than the plist file itself: the file lags behind a registration that has only just enabled the source.
pub(crate) fn input_source_enabled() -> Option<bool> {
    enabled_in_any_list(
        ENABLED_INPUT_SOURCE_LISTS
            .iter()
            .map(|(domain, key)| enabled_in_preference_list(domain, key)),
    )
}

fn enabled_in_preference_list(domain: &str, key: &str) -> Option<bool> {
    enabled_in_input_source_list(&preference_list_json(domain, key)?)
}

/// 输入法列表里本输入法各个模式的标识符，例如 `app.msime.inputmethod.MetasequoiaIME.Cantonese`。
fn enabled_modes_in_input_source_list(json: &[u8]) -> Option<Vec<String>> {
    let list: serde_json::Value = serde_json::from_slice(json).ok()?;
    Some(
        list.as_array()?
            .iter()
            .filter(|entry| {
                entry.get("Bundle ID").and_then(serde_json::Value::as_str)
                    == Some(input_source_bundle_id())
            })
            .filter_map(|entry| entry.get("Input Mode")?.as_str().map(str::to_owned))
            .collect(),
    )
}

/// 本输入法已启用的模式，按标识符排序去重；都读不到时为 `None`。
///
/// macOS 27 不允许进程启用键盘输入模式（`TISEnableInputSource` 返回 noErr 而状态不变），粤、注、越这几个按需模式只能由用户自己在系统设置里添加，设置页靠它告诉用户哪几个还没加。
///
/// 先问已装的输入法（`--enabled-input-modes`，它查 TIS）：偏好列表只记用户在系统设置里亲手加的模式，随输入法一起默认启用的中、双、五、日、韩、英只有一条不带 `Input Mode` 的 bundle 记录（macOS 27.0 上实测），单看偏好列表会把它们全报成没加。问不到（还没装、旧版输入法不认识这个参数、超时）才退回偏好列表。
pub(crate) fn enabled_input_modes() -> Option<Vec<String>> {
    let mut modes =
        enabled_modes_from_installed_bundle().or_else(enabled_modes_in_preference_lists)?;
    modes.sort();
    modes.dedup();
    Some(modes)
}

/// `--enabled-input-modes` 的输出上限：十来个标识符，每个不到一百字节。
const ENABLED_MODES_PROBE_MAX_BYTES: usize = 16 * 1024;

/// 跑已装 bundle 的 `--enabled-input-modes`，它只读。没装、bundle 不对、跑不起来、超时或退出码不是 0 都是 `None`。
fn enabled_modes_from_installed_bundle() -> Option<Vec<String>> {
    let bundle = installed_bundle_path().ok()?;
    validate_bundle(&bundle).ok()?;
    let executable = bundle
        .join("Contents/MacOS")
        .join(input_source_executable());
    let output = probe_output(
        &executable,
        "--enabled-input-modes",
        REGISTRY_PROBE_TIMEOUT,
        ENABLED_MODES_PROBE_MAX_BYTES,
    )?;
    enabled_modes_from_probe_output(&output)
}

/// 跑已装 bundle 的 `--input-source-enabled`，读取 TIS 当前的顶层输入源状态。系统设置刚移除输入源时，`defaults export` 可能还返回旧的偏好缓存；TIS 是设置页实际展示的状态，所以卸载判定优先用它。
fn input_method_enabled_from_installed_bundle() -> Option<bool> {
    let bundle = installed_bundle_path().ok()?;
    validate_bundle(&bundle).ok()?;
    let executable = bundle
        .join("Contents/MacOS")
        .join(input_source_executable());
    let output = probe_output(
        &executable,
        "--input-source-enabled",
        REGISTRY_PROBE_TIMEOUT,
        INPUT_SOURCE_ENABLED_PROBE_MAX_BYTES,
    )?;
    input_method_enabled_from_probe_output(&output)
}

const INPUT_SOURCE_ENABLED_PROBE_MAX_BYTES: usize = 16;

fn input_method_enabled_from_probe_output(output: &[u8]) -> Option<bool> {
    match std::str::from_utf8(output).ok()?.trim() {
        "true" => Some(true),
        "false" => Some(false),
        _ => None,
    }
}

/// 每行一个标识符；只留本输入法的模式，即以 bundle 标识加「.」开头的那些。
fn enabled_modes_from_probe_output(output: &[u8]) -> Option<Vec<String>> {
    let prefix = format!("{}.", input_source_bundle_id());
    Some(
        std::str::from_utf8(output)
            .ok()?
            .lines()
            .map(str::trim)
            .filter(|line| line.starts_with(&prefix))
            .map(str::to_owned)
            .collect(),
    )
}

/// 跑 `executable argument`，在 `timeout` 内退出且退出码为 0 时返回它的标准输出。输出不超过管道缓冲，子进程不会因为写满而卡住，所以等它退出之后再读。
fn probe_output(
    executable: &Path,
    argument: &str,
    timeout: std::time::Duration,
    maximum: usize,
) -> Option<Vec<u8>> {
    let mut child = Command::new(executable)
        .arg(argument)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let deadline = std::time::Instant::now() + timeout;
    loop {
        match child.try_wait() {
            Ok(Some(_)) => return bounded_child_output(&mut child, maximum),
            Ok(None) if std::time::Instant::now() < deadline => {
                std::thread::sleep(std::time::Duration::from_millis(20));
            }
            Ok(None) | Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return None;
            }
        }
    }
}

/// 用户在系统设置里加入输入法列表的本输入法模式；两份列表都读不到时为 `None`。
fn enabled_modes_in_preference_lists() -> Option<Vec<String>> {
    ENABLED_INPUT_SOURCE_LISTS
        .iter()
        .filter_map(|(domain, key)| {
            enabled_modes_in_input_source_list(&preference_list_json(domain, key)?)
        })
        .reduce(|mut all, modes| {
            all.extend(modes);
            all
        })
}

/// 偏好域里一个列表的 JSON 形式；读不到或没有这个键时为 `None`。
fn preference_list_json(domain: &str, key: &str) -> Option<Vec<u8>> {
    use std::io::Write;
    let mut command = Command::new("/usr/bin/defaults");
    command.args(["export", domain, "-"]);
    let exported = bounded_command_output(&mut command, MAX_INPUT_SOURCE_PREFERENCES_BYTES)?;
    let mut plutil = Command::new("/usr/bin/plutil")
        .args(["-extract", key, "json", "-o", "-", "-"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    plutil.stdin.take()?.write_all(&exported).ok()?;
    bounded_child_output(&mut plutil, MAX_INPUT_SOURCE_PREFERENCES_BYTES)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;
    use tempfile::tempdir;

    fn fixture(root: &Path, id: &str, executable_contents: &[u8]) -> PathBuf {
        let bundle = root.join("fixture.app");
        fs::create_dir_all(bundle.join("Contents/MacOS")).unwrap();
        fs::write(
            bundle.join("Contents/Info.plist"),
            format!("CFBundleIdentifier={id}"),
        )
        .unwrap();
        let executable = bundle.join(format!("Contents/MacOS/{}", input_source_executable()));
        fs::write(&executable, executable_contents).unwrap();
        fs::set_permissions(&executable, fs::Permissions::from_mode(0o755)).unwrap();
        bundle
    }

    #[test]
    fn system_installation_is_selected_without_creating_a_user_copy() {
        let root = tempdir().unwrap();
        let source = fixture(
            &root.path().join("payload"),
            input_source_bundle_id(),
            b"synthetic",
        );
        let user = root.path().join("user/Library/Input Methods");
        let system = root.path().join("system/Library/Input Methods");
        let installed = install_bundle_at(&source, &system).unwrap();

        assert_eq!(installed_bundle_path_in(&user, &system).unwrap(), installed);
        assert!(!user.exists());
    }

    #[test]
    fn user_installation_stays_preferred_when_both_locations_exist() {
        let root = tempdir().unwrap();
        let source = fixture(
            &root.path().join("payload"),
            input_source_bundle_id(),
            b"synthetic",
        );
        let user = root.path().join("user/Library/Input Methods");
        let system = root.path().join("system/Library/Input Methods");
        let user_bundle = install_bundle_at(&source, &user).unwrap();
        let system_bundle = install_bundle_at(&source, &system).unwrap();

        assert_eq!(
            installed_bundle_path_in(&user, &system).unwrap(),
            user_bundle
        );
        assert!(system_bundle.is_dir());
    }

    #[test]
    fn missing_installations_default_to_the_system_location() {
        let root = tempdir().unwrap();
        let user = root.path().join("user/Library/Input Methods");
        let system = root.path().join("system/Library/Input Methods");
        // 装在用户目录的输入法在安全输入期间会被 macOS 停用，所以新的安装不再默认落在那里。
        assert_eq!(
            installed_bundle_path_in(&user, &system).unwrap(),
            system.join(input_source_bundle_name())
        );
        assert!(!user.exists() && !system.exists());
    }

    #[test]
    fn installation_lookup_refuses_a_symlinked_user_bundle() {
        let root = tempdir().unwrap();
        let source = fixture(
            &root.path().join("payload"),
            input_source_bundle_id(),
            b"synthetic",
        );
        let user = root.path().join("user/Library/Input Methods");
        let system = root.path().join("system/Library/Input Methods");
        fs::create_dir_all(&user).unwrap();
        std::os::unix::fs::symlink(&source, user.join(input_source_bundle_name())).unwrap();
        assert!(matches!(
            installed_bundle_path_in(&user, &system),
            Err(InstallError::InvalidBundle)
        ));
    }

    #[test]
    fn system_installation_only_conflicts_when_a_user_copy_exists() {
        let root = tempdir().unwrap();
        let source = fixture(
            &root.path().join("payload"),
            input_source_bundle_id(),
            b"synthetic",
        );
        let user = root.path().join("user");
        let system = root.path().join("system");
        let bundle = install_bundle_at(&source, &system).unwrap();
        assert!(conflicting_system_bundles_in(&user, &system).is_empty());
        install_bundle_at(&source, &user).unwrap();
        assert_eq!(conflicting_system_bundles_in(&user, &system), vec![bundle]);
    }

    #[test]
    fn background_system_refresh_never_requests_authorization_or_writes() {
        let called = std::cell::Cell::new(false);
        let result = install_with_authorization(InstallationScope::System, false, || {
            called.set(true);
            Ok(())
        });
        assert!(matches!(result, Err(InstallError::AuthorizationRequired)));
        assert!(!called.get());
    }

    #[test]
    fn explicit_system_install_preserves_authorization_cancellation() {
        let result = install_with_authorization(InstallationScope::System, true, || {
            Err(InstallError::Cancelled)
        });
        assert!(matches!(result, Err(InstallError::Cancelled)));
        assert!(install_with_authorization(InstallationScope::User, false, || Ok(())).is_ok());
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn system_package_uses_fixed_destination_atomic_upgrade_and_no_scripts() {
        let root = tempdir().unwrap();
        let source = versioned_fixture(
            &root.path().join("source"),
            "1.2.3",
            "123",
            &fs::read("/usr/bin/true").unwrap(),
        );
        let info = source.join("Contents/Info.plist");
        let plist = fs::read_to_string(&info).unwrap().replace("</dict>", &format!("<key>CFBundleExecutable</key><string>{}</string><key>CFBundlePackageType</key><string>APPL</string></dict>", input_source_executable()));
        fs::write(info, plist).unwrap();
        // 0.55.0 的包里音标和释义目录是 0700、文件是 0600，装进系统目录后普通用户读不了（#10329）。
        let glosses = source.join("Contents/Resources/word-glosses");
        fs::create_dir_all(&glosses).unwrap();
        fs::write(glosses.join("zh-en.db"), b"synthetic").unwrap();
        fs::set_permissions(glosses.join("zh-en.db"), fs::Permissions::from_mode(0o600)).unwrap();
        fs::set_permissions(&glosses, fs::Permissions::from_mode(0o700)).unwrap();
        assert!(Command::new("/usr/bin/codesign")
            .args(["--force", "--sign", "-", "--timestamp=none"])
            .arg(&source)
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status()
            .unwrap()
            .success());
        let work = root.path().join("work");
        fs::create_dir(&work).unwrap();
        let package = build_system_package(&source, &work).unwrap();
        let mode = |path: &Path| fs::symlink_metadata(path).unwrap().permissions().mode() & 0o7777;
        assert_eq!(mode(&source.join("Contents/Resources/word-glosses")), 0o700);
        let expanded = root.path().join("expanded");
        assert!(Command::new("/usr/sbin/pkgutil")
            .arg("--expand-full")
            .arg(&package)
            .arg(&expanded)
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status()
            .unwrap()
            .success());
        let info = fs::read_to_string(expanded.join("PackageInfo")).unwrap();
        assert!(info.contains("install-location=\"/Library/Input Methods\""));
        assert!(
            !info.contains("<scripts") && info.contains("<relocate/>"),
            "{info}"
        );
        assert!(!expanded.join("Scripts").exists());
        assert!(expanded
            .join("Payload")
            .join(input_source_bundle_name())
            .join("Contents/MacOS")
            .join(input_source_executable())
            .is_file());
        let payload = expanded.join("Payload").join(input_source_bundle_name());
        assert_eq!(
            mode(&payload.join("Contents/Resources/word-glosses")),
            0o755
        );
        assert_eq!(
            mode(&payload.join("Contents/Resources/word-glosses/zh-en.db")),
            0o644
        );
        assert_eq!(
            mode(
                &payload
                    .join("Contents/MacOS")
                    .join(input_source_executable())
            ),
            0o755
        );
        let components = work.join("components.plist");
        assert_eq!(
            plist_string(&components, "0.BundleIsRelocatable")
                .as_deref()
                .map(str::trim),
            Some("false")
        );
        assert_eq!(
            plist_string(&components, "0.BundleOverwriteAction")
                .as_deref()
                .map(str::trim),
            Some("upgrade")
        );
        assert_eq!(
            plist_string(&components, "0.BundleIsVersionChecked")
                .as_deref()
                .map(str::trim),
            Some("true")
        );
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn system_package_rejects_unsigned_payload_before_authorization() {
        let root = tempdir().unwrap();
        let source = versioned_fixture(&root.path().join("source"), "1.2.3", "123", b"unsigned");
        assert!(matches!(
            build_system_package(&source, root.path()),
            Err(InstallError::InvalidBundle)
        ));
    }

    #[test]
    fn bounded_command_output_rejects_oversized_stdout() {
        let mut command = Command::new("/bin/sh");
        command.args(["-c", "printf 12345"]);
        assert!(bounded_command_output(&mut command, 4).is_none());
    }

    #[test]
    fn bounded_child_output_rejects_oversized_stdout_after_stdin() {
        let mut child = Command::new("/bin/sh")
            .args(["-c", "cat >/dev/null; printf 12345"])
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .spawn()
            .unwrap();
        child
            .stdin
            .take()
            .unwrap()
            .write_all(b"synthetic-input")
            .unwrap();
        assert!(bounded_child_output(&mut child, 4).is_none());
    }

    #[cfg(unix)]
    #[test]
    fn input_source_cache_cleanup_refuses_a_symlinked_directory() {
        use std::os::unix::fs::symlink;

        let outside = tempdir().unwrap();
        let cached = outside.path().join("com.apple.IntlDataCache.le.synthetic");
        fs::write(&cached, b"synthetic-cache").unwrap();
        let root = tempdir().unwrap();
        let linked = root.path().join("Keyboard-Settings");
        symlink(outside.path(), &linked).unwrap();

        clear_input_source_cache(&linked);

        assert_eq!(fs::read(&cached).unwrap(), b"synthetic-cache");
    }

    #[cfg(unix)]
    #[test]
    fn input_source_cache_cleanup_stays_with_an_open_directory_after_replacement() {
        use std::os::unix::fs::symlink;

        let root = tempdir().unwrap();
        let cache = root.path().join("Keyboard-Settings");
        fs::create_dir(&cache).unwrap();
        let cached = cache.join("com.apple.IntlDataCache.le.synthetic");
        fs::write(&cached, b"synthetic-cache").unwrap();
        let outside = tempdir().unwrap();
        let outside_cached = outside.path().join("com.apple.IntlDataCache.le.outside");
        fs::write(&outside_cached, b"synthetic-outside").unwrap();

        let descriptor = rustix::fs::open(
            &cache,
            rustix::fs::OFlags::RDONLY
                | rustix::fs::OFlags::DIRECTORY
                | rustix::fs::OFlags::CLOEXEC
                | rustix::fs::OFlags::NONBLOCK,
            rustix::fs::Mode::empty(),
        )
        .unwrap();
        let mut directory = rustix::fs::Dir::new(descriptor).unwrap();
        let moved = root.path().join("moved");
        fs::rename(&cache, &moved).unwrap();
        symlink(outside.path(), &cache).unwrap();

        clear_input_source_cache_directory(&mut directory);

        assert!(!moved.join("com.apple.IntlDataCache.le.synthetic").exists());
        assert_eq!(fs::read(&outside_cached).unwrap(), b"synthetic-outside");
    }

    #[cfg(target_os = "macos")]
    fn versioned_fixture(root: &Path, short: &str, build: &str, contents: &[u8]) -> PathBuf {
        let bundle = fixture(root, input_source_bundle_id(), contents);
        fs::write(
            bundle.join("Contents/Info.plist"),
            format!(
                "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\"><dict><key>CFBundleIdentifier</key><string>{id}</string><key>CFBundleVersion</key><string>{build}</string><key>CFBundleShortVersionString</key><string>{short}</string></dict></plist>\n",
                id = input_source_bundle_id()
            ),
        )
        .unwrap();
        bundle
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn a_submission_reaches_the_updater_inbox_under_its_final_name_only() {
        let root = tempdir().unwrap();
        let source = versioned_fixture(root.path(), "0.60.0", "60", b"new");
        let inbox = root.path().join("inbox");
        fs::create_dir(&inbox).unwrap();

        submit_to_system_updater(&source, &inbox).unwrap();
        let names: Vec<String> = fs::read_dir(&inbox)
            .unwrap()
            .map(|entry| entry.unwrap().file_name().to_string_lossy().into_owned())
            .collect();
        assert_eq!(names.len(), 1, "{names:?}");
        // 助手不碰点开头的条目；留下一个就等于这次提交永远不会被处理。
        assert!(
            !names[0].starts_with('.') && names[0].ends_with(".app"),
            "{names:?}"
        );
        assert_eq!(
            bundle_version(&inbox.join(&names[0])).map(|version| version.build),
            Some(60)
        );
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn a_silent_system_update_succeeds_once_the_updater_has_swapped_the_bundle() {
        let root = tempdir().unwrap();
        fs::create_dir(root.path().join("new")).unwrap();
        fs::create_dir(root.path().join("installed")).unwrap();
        let source = versioned_fixture(&root.path().join("new"), "0.60.0", "60", b"new");
        let target = versioned_fixture(&root.path().join("installed"), "0.59.0", "59", b"old");
        let inbox = root.path().join("inbox");
        fs::create_dir(&inbox).unwrap();

        // 代替 root 助手：等提交出现，把已装的那份换成它。
        let helper = {
            let (inbox, target) = (inbox.clone(), target.clone());
            std::thread::spawn(move || {
                // 有上限：提交没出现时让断言失败，而不是让测试挂住。
                for _ in 0..500 {
                    let submitted = fs::read_dir(&inbox)
                        .unwrap()
                        .flatten()
                        .map(|entry| entry.path())
                        .find(|path| !path.file_name().unwrap().to_string_lossy().starts_with('.'));
                    if let Some(submitted) = submitted {
                        fs::remove_dir_all(&target).unwrap();
                        fs::rename(submitted, &target).unwrap();
                        return;
                    }
                    std::thread::sleep(std::time::Duration::from_millis(20));
                }
            })
        };
        let result = update_through_system_updater(
            &source,
            &target,
            &inbox,
            std::time::Duration::from_secs(20),
        );
        helper.join().unwrap();
        assert!(result.is_ok(), "{result:?}");
        assert_eq!(
            bundle_version(&target).map(|version| version.build),
            Some(60)
        );
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn a_silent_system_update_asks_for_authorization_when_the_updater_would_not_or_did_not_install()
    {
        let root = tempdir().unwrap();
        fs::create_dir(root.path().join("new")).unwrap();
        fs::create_dir(root.path().join("installed")).unwrap();
        let source = versioned_fixture(&root.path().join("new"), "0.60.0", "60", b"new");
        let inbox = root.path().join("inbox");
        fs::create_dir(&inbox).unwrap();

        // 同一个构建号（修复、同版本重打包）：助手不会装，所以不提交。
        let same = versioned_fixture(&root.path().join("installed"), "0.60.0", "60", b"old");
        let result = update_through_system_updater(
            &source,
            &same,
            &inbox,
            std::time::Duration::from_secs(20),
        );
        assert!(matches!(result, Err(InstallError::AuthorizationRequired)));
        assert!(fs::read_dir(&inbox).unwrap().next().is_none());

        // 提交了但没人来换（助手拒绝了，或者没在运行）：等到时限后报需要授权，已装的那份不动。
        let older = versioned_fixture(&root.path().join("installed"), "0.59.0", "59", b"old");
        let result = update_through_system_updater(
            &source,
            &older,
            &inbox,
            std::time::Duration::from_millis(300),
        );
        assert!(matches!(result, Err(InstallError::AuthorizationRequired)));
        assert_eq!(
            bundle_version(&older).map(|version| version.build),
            Some(59)
        );
        // 没人取走的提交被收回，不在收件目录里越攒越多。
        assert!(fs::read_dir(&inbox).unwrap().next().is_none());

        // 助手拒绝了（删掉提交而没有换）：不等到时限。
        let rejecting = {
            let inbox = inbox.clone();
            std::thread::spawn(move || {
                for _ in 0..500 {
                    let submitted = fs::read_dir(&inbox)
                        .unwrap()
                        .flatten()
                        .map(|entry| entry.path())
                        .find(|path| !path.file_name().unwrap().to_string_lossy().starts_with('.'));
                    if let Some(submitted) = submitted {
                        fs::remove_dir_all(submitted).unwrap();
                        return;
                    }
                    std::thread::sleep(std::time::Duration::from_millis(20));
                }
            })
        };
        let started = std::time::Instant::now();
        let result = update_through_system_updater(
            &source,
            &older,
            &inbox,
            std::time::Duration::from_secs(60),
        );
        rejecting.join().unwrap();
        assert!(matches!(result, Err(InstallError::AuthorizationRequired)));
        assert!(started.elapsed() < std::time::Duration::from_secs(30));

        // 收件目录不存在：助手没装好。
        let result = update_through_system_updater(
            &source,
            &older,
            &root.path().join("missing"),
            std::time::Duration::from_secs(20),
        );
        assert!(matches!(result, Err(InstallError::AuthorizationRequired)));
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn the_updater_needs_replacing_when_it_is_missing_or_older_than_the_packaged_one() {
        let root = tempdir().unwrap();
        let job = |name: &str, version: &str| {
            let path = root.path().join(name);
            fs::write(
                &path,
                format!(
                    "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\"><dict><key>Label</key><string>app.msime.system-updater</string><key>EnvironmentVariables</key><dict><key>MSIME_SYSTEM_UPDATER_VERSION</key><string>{version}</string></dict></dict></plist>\n"
                ),
            )
            .unwrap();
            path
        };
        let packaged = job("packaged.plist", "2");
        assert_eq!(system_updater_version(&packaged), Some(2));
        assert!(system_updater_outdated_with(
            Some(&packaged),
            &job("older.plist", "1")
        ));
        assert!(!system_updater_outdated_with(
            Some(&packaged),
            &job("same.plist", "2")
        ));
        // 已装的比随附的新：新版设置应用装过，又打开了留在别处的旧版，不往回换。
        assert!(!system_updater_outdated_with(
            Some(&packaged),
            &job("newer.plist", "3")
        ));
        // 早先的系统安装没有助手。
        assert!(system_updater_outdated_with(
            Some(&packaged),
            &root.path().join("missing.plist")
        ));
        // 开发构建不带助手，没有可换的。
        assert!(!system_updater_outdated_with(
            None,
            &job("installed.plist", "1")
        ));
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn the_shipped_updater_job_declares_its_version() {
        let job = Path::new(env!("CARGO_MANIFEST_DIR")).join(
            "../../../platforms/macos/resources/system-updater/app.msime.system-updater.plist",
        );
        assert!(system_updater_version(&job).is_some_and(|version| version >= 1));
    }

    /// 系统设置「登录项与扩展」按 `AssociatedBundleIdentifiers` 把助手记在应用名下，没有时只显示 Developer ID 的团队名（#11999）。六个版本共用一个助手和一个任务文件，所以要列出每个版本的设置应用和输入法，本版本的也在其中。
    #[cfg(target_os = "macos")]
    #[test]
    fn the_shipped_updater_job_is_attributed_to_every_editions_apps() {
        let job = Path::new(env!("CARGO_MANIFEST_DIR")).join(
            "../../../platforms/macos/resources/system-updater/app.msime.system-updater.plist",
        );
        let output = Command::new("/usr/bin/plutil")
            .args(["-extract", "AssociatedBundleIdentifiers", "json", "-o", "-"])
            .arg(&job)
            .output()
            .unwrap();
        assert!(
            output.status.success(),
            "the updater's launchd job has no AssociatedBundleIdentifiers"
        );
        let associated: Vec<String> = serde_json::from_slice(&output.stdout).unwrap();
        let expected: Vec<String> = msime_client_core::edition::Edition::all()
            .iter()
            .filter_map(|edition| edition.macos())
            .flat_map(|macos| {
                [
                    macos.settings_bundle_id.clone(),
                    macos.input_method_bundle_id.clone(),
                ]
            })
            .collect();
        assert_eq!(associated, expected);
        assert!(associated.contains(&crate::platform::macos::macos_identity().settings_bundle_id));
        assert!(associated.contains(&input_source_bundle_id().to_owned()));
    }

    #[test]
    fn the_packaged_updater_is_found_beside_the_app_executable_and_only_when_complete() {
        let root = tempdir().unwrap();
        let resources = root.path().join("MSIME.app/Contents/Resources");
        fs::create_dir_all(&resources).unwrap();
        fs::create_dir_all(root.path().join("MSIME.app/Contents/MacOS")).unwrap();
        assert!(packaged_system_updater(&resources).is_none());
        let tool = root
            .path()
            .join("MSIME.app/Contents/MacOS/msime-system-updater");
        fs::write(&tool, b"tool").unwrap();
        assert!(packaged_system_updater(&resources).is_none());
        let job = resources.join("app.msime.system-updater.plist");
        fs::write(&job, b"job").unwrap();
        assert_eq!(packaged_system_updater(&resources), Some((tool, job)));
    }

    /// 随附的和用户目录里的各放一份带版本的 bundle，返回 (随附, 用户, 系统) 的路径；系统目录是空的。
    #[cfg(target_os = "macos")]
    fn migration_fixture(
        root: &Path,
        bundled_build: &str,
        user_build: &str,
    ) -> (PathBuf, PathBuf, PathBuf) {
        for directory in ["bundled", "user", "system"] {
            fs::create_dir(root.join(directory)).unwrap();
        }
        let bundled = versioned_fixture(&root.join("bundled"), "0.60.0", bundled_build, b"bundled");
        let user = versioned_fixture(&root.join("user"), "0.60.0", user_build, b"user");
        (bundled, user, root.join("system/fixture.app"))
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn migration_installs_the_system_copy_before_it_removes_the_user_copy() {
        let root = tempdir().unwrap();
        let (bundled, user, system) = migration_fixture(root.path(), "60", "59");
        let stopped = std::cell::RefCell::new(Vec::new());

        let outcome = migrate_to_system_with(
            &bundled,
            &user,
            &system,
            |source| {
                // 安装那一刻用户副本还在：授权失败时要原样留着它。
                assert!(user.is_dir());
                copy_tree(source, &system)
            },
            |path| stopped.borrow_mut().push(path.to_path_buf()),
        )
        .unwrap();
        assert!(!user.exists());
        assert_eq!(*stopped.borrow(), [user.clone()]);
        assert_eq!(
            bundle_version(&system).map(|version| version.build),
            Some(60)
        );
        assert_eq!(outcome.installed.map(|version| version.build), Some(60));
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn migration_keeps_a_user_copy_that_is_newer_than_the_bundled_one() {
        let root = tempdir().unwrap();
        // Sparkle 已经把用户副本更新到比设置应用随附的新。
        let (bundled, user, system) = migration_fixture(root.path(), "60", "61");

        migrate_to_system_with(
            &bundled,
            &user,
            &system,
            |source| copy_tree(source, &system),
            |_| {},
        )
        .unwrap();
        assert_eq!(
            bundle_version(&system).map(|version| version.build),
            Some(61)
        );
        assert!(!user.exists());
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn a_cancelled_or_failed_migration_leaves_the_user_copy_in_place() {
        for failure in [InstallError::Cancelled, InstallError::Io] {
            let root = tempdir().unwrap();
            let (bundled, user, system) = migration_fixture(root.path(), "60", "59");
            let stopped = std::cell::Cell::new(false);
            let expected = std::mem::discriminant(&failure);

            let result = migrate_to_system_with(
                &bundled,
                &user,
                &system,
                |_| Err(failure),
                |_| stopped.set(true),
            );
            assert_eq!(
                result.as_ref().err().map(std::mem::discriminant),
                Some(expected)
            );
            assert_eq!(bundle_version(&user).map(|version| version.build), Some(59));
            assert!(!stopped.get());
            assert!(!system.exists());
        }
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn migration_refuses_when_there_is_no_real_user_copy_or_the_install_left_nothing() {
        let root = tempdir().unwrap();
        let (bundled, user, system) = migration_fixture(root.path(), "60", "59");

        // 安装报成功但系统目录里没有可用的 bundle：不能删掉用户唯一的那份。
        let result = migrate_to_system_with(&bundled, &user, &system, |_| Ok(()), |_| {});
        assert!(matches!(result, Err(InstallError::InvalidBundle)));
        assert!(user.is_dir());

        fs::remove_dir_all(&user).unwrap();
        std::os::unix::fs::symlink(&bundled, &user).unwrap();
        let called = std::cell::Cell::new(false);
        let result = migrate_to_system_with(
            &bundled,
            &user,
            &system,
            |_| {
                called.set(true);
                Ok(())
            },
            |_| {},
        );
        assert!(matches!(result, Err(InstallError::InvalidBundle)));
        assert!(!called.get());
        assert!(bundled.is_dir());
    }

    fn version(short: &str, build: &str) -> BundleVersion {
        BundleVersion::parse_with_revision(short, build, None).unwrap()
    }

    #[test]
    fn rejects_oversized_info_plist() {
        let root = tempdir().unwrap();
        let bundle = fixture(root.path(), input_source_bundle_id(), b"synthetic");
        let mut plist = vec![b'x'; 1024 * 1024 + 1];
        plist.extend_from_slice(input_source_bundle_id().as_bytes());
        fs::write(bundle.join("Contents/Info.plist"), plist).unwrap();

        assert!(matches!(
            validate_bundle(&bundle),
            Err(InstallError::InvalidBundle)
        ));
    }

    #[test]
    fn refresh_installs_when_missing_and_never_downgrades() {
        let current = version("0.50.0", "100");
        assert_eq!(
            refresh_decision(Some(&current), None, false),
            Refresh::Install
        );
        assert_eq!(refresh_decision(None, None, false), Refresh::Install);
        assert_eq!(
            refresh_decision(Some(&version("0.50.0", "101")), Some(&current), true),
            Refresh::Update
        );
        assert_eq!(
            refresh_decision(Some(&version("0.51", "1")), Some(&current), true),
            Refresh::Update
        );
        assert_eq!(
            refresh_decision(Some(&version("0.50", "100")), Some(&current), true),
            Refresh::UpToDate
        );
        // A Sparkle update leaves the installed copy newer than the bundled one.
        assert_eq!(
            refresh_decision(
                Some(&version("0.50.0", "200")),
                Some(&version("0.50.1", "150")),
                true
            ),
            Refresh::UpToDate
        );
        assert_eq!(
            refresh_decision(Some(&current), Some(&version("0.50.0", "101")), true),
            Refresh::UpToDate
        );
        assert_eq!(
            refresh_decision(None, Some(&current), true),
            Refresh::UpToDate
        );
        assert_eq!(
            refresh_decision(Some(&current), None, true),
            Refresh::Update
        );
    }

    #[test]
    fn only_a_nonstandard_options_override_is_a_development_run() {
        let standard = Path::new(
            "/Users/dev/Library/Application Support/app.msime.macos/runtime-options.json",
        );
        assert!(!development_options_override(None, Some(standard)));
        assert!(!development_options_override(
            Some(standard.as_os_str()),
            Some(standard)
        ));
        assert!(development_options_override(
            Some(OsStr::new("/Users/dev/msime/target/dev-options.json")),
            Some(standard),
        ));
        // Without a standard locator to compare with, any override is treated as development.
        assert!(development_options_override(
            Some(standard.as_os_str()),
            None
        ));
    }

    #[test]
    fn process_pattern_escapes_regex_characters() {
        assert_eq!(
            literal_process_pattern(Path::new(
                "/Users/a (b)/Input Methods/水杉输入法.app/Contents/MacOS/水杉输入法"
            )),
            "/Users/a \\(b\\)/Input Methods/水杉输入法\\.app/Contents/MacOS/水杉输入法"
        );
    }

    #[test]
    fn version_components_compare_numerically() {
        assert!(version("0.10.0", "1") > version("0.9.9", "999"));
        assert_eq!(version("1.0", "7").label(), "1.0 (7)");
        assert!(BundleVersion::parse_with_revision("0.50.x", "1", None).is_none());
        assert!(BundleVersion::parse_with_revision("0.50.0", "", None).is_none());
    }

    #[test]
    fn a_changed_source_revision_refreshes_an_equal_build() {
        let installed =
            BundleVersion::parse_with_revision("0.54.2", "54002001", Some("old-source".to_owned()))
                .unwrap();
        let bundled =
            BundleVersion::parse_with_revision("0.54.2", "54002001", Some("new-source".to_owned()))
                .unwrap();
        assert_eq!(
            refresh_decision(Some(&bundled), Some(&installed), true),
            Refresh::Update
        );
        assert_eq!(
            refresh_decision(Some(&installed), Some(&installed), true),
            Refresh::UpToDate
        );
        // 没有修订标记的旧 bundle 不应被同样没有标记的新 bundle 反复替换。
        let unmarked = version("0.54.2", "54002001");
        assert_eq!(
            refresh_decision(Some(&unmarked), Some(&installed), true),
            Refresh::UpToDate
        );
    }

    // `bundle_version` reads the plist through `/usr/bin/plutil`, which exists only on macOS. The
    // module is built and tested on every Unix for its file handling, but a test that needs a real
    // version read can only run where `plutil` does; elsewhere every read is `None` by design.
    #[cfg(target_os = "macos")]
    #[test]
    fn reads_bundle_version_from_info_plist() {
        let root = tempdir().unwrap();
        let bundle = versioned_fixture(root.path(), "0.50.0", "7289", b"x");
        assert_eq!(bundle_version(&bundle), Some(version("0.50.0", "7289")));

        let unversioned = tempdir().unwrap();
        let bundle = fixture(unversioned.path(), input_source_bundle_id(), b"x");
        fs::write(
            bundle.join("Contents/Info.plist"),
            "<?xml version=\"1.0\"?><plist version=\"1.0\"><dict><key>CFBundleShortVersionString</key><string>0.50.0</string></dict></plist>",
        )
        .unwrap();
        assert_eq!(bundle_version(&bundle), None);
        assert_eq!(bundle_version(&root.path().join("missing.app")), None);

        let linked_root = tempdir().unwrap();
        let linked = versioned_fixture(linked_root.path(), "0.50.0", "7289", b"x");
        let outside = linked_root.path().join("outside.plist");
        fs::copy(linked.join("Contents/Info.plist"), &outside).unwrap();
        fs::remove_file(linked.join("Contents/Info.plist")).unwrap();
        std::os::unix::fs::symlink(&outside, linked.join("Contents/Info.plist")).unwrap();
        assert_eq!(bundle_version(&linked), None);
    }

    // `bundle_version` reads the plist through `/usr/bin/plutil`, which exists only on macOS. The
    // module is built and tested on every Unix for its file handling, but a test that needs a real
    // version read can only run where `plutil` does; elsewhere every read is `None` by design.
    #[cfg(target_os = "macos")]
    #[test]
    fn ensure_current_replaces_only_an_older_install() {
        let root = tempdir().unwrap();
        let destination = root.path().join("Library/Input Methods");
        let target = destination.join(input_source_bundle_name());
        let executable = target.join(format!("Contents/MacOS/{}", input_source_executable()));

        let first_root = tempdir().unwrap();
        let first = versioned_fixture(first_root.path(), "0.50.0", "10", b"first");
        let outcome = ensure_current_with(&first, &target, false, || {
            install_bundle_at(&first, &destination).map(|_| ())
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::Install);
        assert_eq!(outcome.installed, Some(version("0.50.0", "10")));

        let same_root = tempdir().unwrap();
        let same = versioned_fixture(same_root.path(), "0.50.0", "10", b"same");
        let outcome = ensure_current_with(&same, &target, false, || {
            panic!("an equal version must not install")
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::UpToDate);
        assert_eq!(fs::read(&executable).unwrap(), b"first");

        let older_root = tempdir().unwrap();
        let older = versioned_fixture(older_root.path(), "0.50.0", "9", b"older");
        let outcome = ensure_current_with(&older, &target, false, || {
            panic!("an older version must not install")
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::UpToDate);
        assert_eq!(fs::read(&executable).unwrap(), b"first");

        let newer_root = tempdir().unwrap();
        let newer = versioned_fixture(newer_root.path(), "0.50.0", "11", b"newer");
        let outcome = ensure_current_with(&newer, &target, false, || {
            install_bundle_at(&newer, &destination).map(|_| ())
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::Update);
        assert_eq!(outcome.bundled, Some(version("0.50.0", "11")));
        assert_eq!(outcome.installed, Some(version("0.50.0", "11")));
        assert_eq!(fs::read(&executable).unwrap(), b"newer");
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn repair_reinstalls_the_same_version_but_never_downgrades() {
        let root = tempdir().unwrap();
        let destination = root.path().join("Library/Input Methods");
        let target = destination.join(input_source_bundle_name());
        let executable = target.join(format!("Contents/MacOS/{}", input_source_executable()));

        let first_root = tempdir().unwrap();
        let first = versioned_fixture(first_root.path(), "0.50.0", "10", b"first");
        let outcome = repair_with(&first, &target, || {
            install_bundle_at(&first, &destination).map(|_| ())
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::Install);

        // An installed copy of the same version may be damaged beyond its Info.plist.
        let same_root = tempdir().unwrap();
        let same = versioned_fixture(same_root.path(), "0.50.0", "10", b"same");
        let outcome = repair_with(&same, &target, || {
            install_bundle_at(&same, &destination).map(|_| ())
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::Update);
        assert_eq!(fs::read(&executable).unwrap(), b"same");

        let older_root = tempdir().unwrap();
        let older = versioned_fixture(older_root.path(), "0.50.0", "9", b"older");
        let outcome =
            repair_with(&older, &target, || panic!("a repair must not downgrade")).unwrap();
        assert_eq!(outcome.refresh, Refresh::UpToDate);
        assert_eq!(fs::read(&executable).unwrap(), b"same");
    }

    #[test]
    fn ensure_current_reports_a_missing_bundled_copy() {
        let root = tempdir().unwrap();
        let result = ensure_current_with(
            &root.path().join(input_source_bundle_name()),
            &root.path().join("installed.app"),
            false,
            || panic!("nothing to install"),
        );
        assert!(matches!(result, Err(InstallError::SourceUnavailable)));
    }

    #[test]
    fn ensure_current_leaves_a_first_install_to_the_user_when_asked() {
        let root = tempdir().unwrap();
        let source = fixture(root.path(), input_source_bundle_id(), b"bundled");
        let destination = root.path().join("Library/Input Methods");
        let target = destination.join(input_source_bundle_name());

        let outcome = ensure_current_with(&source, &target, true, || {
            panic!("a deferred first install must not install")
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::Deferred);
        assert_eq!(outcome.installed, None);
        assert!(!target.exists());

        // The install window's button runs the same check without deferring.
        let outcome = ensure_current_with(&source, &target, false, || {
            install_bundle_at(&source, &destination).map(|_| ())
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::Install);
        assert!(target.exists());
    }

    #[test]
    fn first_install_window_is_pending_for_a_corrupt_existing_bundle() {
        let root = tempdir().unwrap();
        let resource_directory = root.path().join("MSIME.app/Contents/Resources");
        fs::create_dir_all(&resource_directory).unwrap();
        let source_fixture = fixture(root.path(), input_source_bundle_id(), b"bundled");
        let source = resource_directory.join(input_source_bundle_name());
        fs::rename(source_fixture, &source).unwrap();
        let target = root
            .path()
            .join("Library/Input Methods")
            .join(input_source_bundle_name());
        fs::create_dir_all(&target).unwrap();
        fs::write(target.join("Contents"), b"incomplete").unwrap();

        assert!(first_install_pending_for(&resource_directory, &target));
    }

    #[test]
    fn ensure_current_defers_beside_the_upstream_input_method() {
        let root = tempdir().unwrap();
        let source = fixture(root.path(), input_source_bundle_id(), b"bundled");
        let destination = root.path().join("Library/Input Methods");
        fs::create_dir_all(&destination).unwrap();
        let target = destination.join(input_source_bundle_name());
        plist_bundle(
            &destination,
            "MetasequoiaIME.app",
            "org.example.inputmethod.Upstream",
        );

        let outcome = ensure_current_with(&source, &target, true, || {
            panic!("another product's bundle is not this one")
        })
        .unwrap();
        assert_eq!(outcome.refresh, Refresh::Deferred);
    }

    #[test]
    fn ensure_current_rejects_a_symlinked_installed_bundle() {
        let root = tempdir().unwrap();
        let source = fixture(root.path(), input_source_bundle_id(), b"bundled");
        let external = fixture(root.path(), input_source_bundle_id(), b"external");
        let target = root.path().join(input_source_bundle_name());
        std::os::unix::fs::symlink(&external, &target).unwrap();

        let result = ensure_current_with(&source, &target, false, || {
            panic!("a symlinked installed bundle must not be treated as current")
        });
        assert!(matches!(result, Err(InstallError::InvalidBundle)));
    }

    #[test]
    fn enabled_list_matches_this_bundle_only() {
        let enabled = br#"[{"InputSourceKind":"Keyboard Layout","KeyboardLayout Name":"ABC"},{"Bundle ID":"app.msime.inputmethod.MetasequoiaIME","Input Mode":"app.msime.inputmethod.MetasequoiaIME.Hans","InputSourceKind":"Input Mode"}]"#;
        assert_eq!(enabled_in_input_source_list(enabled), Some(true));
        let absent = br#"[{"Bundle ID":"com.apple.inputmethod.Kotoeri.RomajiTyping"}]"#;
        assert_eq!(enabled_in_input_source_list(absent), Some(false));
        assert_eq!(enabled_in_input_source_list(b"not json"), None);
    }

    #[test]
    fn listed_means_the_input_method_entry_not_an_orphaned_mode() {
        let listed = br#"[{"Bundle ID":"app.msime.inputmethod.MetasequoiaIME","InputSourceKind":"Keyboard Input Method"},{"Bundle ID":"app.msime.inputmethod.MetasequoiaIME","Input Mode":"app.msime.inputmethod.MetasequoiaIME.Cantonese","InputSourceKind":"Input Mode"}]"#;
        assert_eq!(input_method_in_input_source_list(listed), Some(true));
        // What System Settings left after the user removed every visible entry: a mode whose input method entry is gone.
        let orphan = br#"[{"InputSourceKind":"Keyboard Layout","KeyboardLayout Name":"ABC"},{"Bundle ID":"app.msime.inputmethod.MetasequoiaIME","Input Mode":"app.msime.inputmethod.MetasequoiaIME.Cantonese","InputSourceKind":"Input Mode"}]"#;
        assert_eq!(input_method_in_input_source_list(orphan), Some(false));
        let other =
            br#"[{"Bundle ID":"com.example.other","InputSourceKind":"Keyboard Input Method"}]"#;
        assert_eq!(input_method_in_input_source_list(other), Some(false));
        assert_eq!(input_method_in_input_source_list(b"not json"), None);
    }

    #[test]
    fn enabled_modes_lists_this_bundles_input_modes_only() {
        let list = br#"[{"Bundle ID":"app.msime.inputmethod.MetasequoiaIME","InputSourceKind":"Keyboard Input Method"},{"Bundle ID":"app.msime.inputmethod.MetasequoiaIME","Input Mode":"app.msime.inputmethod.MetasequoiaIME.Cantonese","InputSourceKind":"Input Mode"},{"Bundle ID":"com.example.other","Input Mode":"com.example.other.hans","InputSourceKind":"Input Mode"},{"Bundle ID":"app.msime.inputmethod.MetasequoiaIME","Input Mode":"app.msime.inputmethod.MetasequoiaIME.Hans","InputSourceKind":"Input Mode"}]"#;
        assert_eq!(
            enabled_modes_in_input_source_list(list),
            Some(vec![
                "app.msime.inputmethod.MetasequoiaIME.Cantonese".to_owned(),
                "app.msime.inputmethod.MetasequoiaIME.Hans".to_owned(),
            ])
        );
        assert_eq!(enabled_modes_in_input_source_list(b"[]"), Some(Vec::new()));
        assert_eq!(enabled_modes_in_input_source_list(b"not json"), None);
    }

    #[test]
    fn enabled_when_any_readable_list_has_this_bundle() {
        // Current macOS lists third-party sources only in com.apple.inputsources, so the HIToolbox list alone reads as not enabled.
        assert_eq!(enabled_in_any_list([Some(true), Some(false)]), Some(true));
        assert_eq!(enabled_in_any_list([None, Some(true)]), Some(true));
        assert_eq!(enabled_in_any_list([None, Some(false)]), Some(false));
        assert_eq!(enabled_in_any_list([None, None]), None);
    }

    #[test]
    fn uninstall_listing_prefers_the_current_third_party_list() {
        assert_eq!(
            preferred_input_source_list([Some(false), Some(true)]),
            Some(false)
        );
        assert_eq!(preferred_input_source_list([None, Some(true)]), Some(true));
        assert_eq!(preferred_input_source_list([None, None]), None);
    }

    #[test]
    fn launch_services_parser_keeps_only_paths_for_the_requested_identifier() {
        let dump = "path: /old/水杉输入法.app (0x10)\nidentifier:                 app.msime.inputmethod.MetasequoiaIME\npath: /other.app (0x11)\nidentifier:                 com.example.other\npath: /new/水杉输入法.app (0x12)\nidentifier:                 app.msime.inputmethod.MetasequoiaIME\n";
        assert_eq!(
            launch_services_paths_for_identifier(dump, input_source_bundle_id()),
            vec![
                PathBuf::from("/old/水杉输入法.app"),
                PathBuf::from("/new/水杉输入法.app")
            ]
        );
    }

    fn plist_bundle(input_methods: &Path, name: &str, id: &str) -> PathBuf {
        let bundle = input_methods.join(name);
        fs::create_dir_all(bundle.join("Contents/MacOS")).unwrap();
        fs::write(
            bundle.join("Contents/Info.plist"),
            format!("<key>CFBundleIdentifier</key><string>{id}</string>"),
        )
        .unwrap();
        bundle
    }

    #[test]
    fn finds_copies_of_this_input_method_by_name_and_identifier() {
        let root = tempdir().unwrap();
        let system = root.path().join("Library/Input Methods");
        assert!(
            product_bundles_in(&system).is_empty(),
            "a missing directory has none"
        );
        fs::create_dir_all(&system).unwrap();
        let current = plist_bundle(
            &system,
            input_source_bundle_name(),
            input_source_bundle_id(),
        );
        plist_bundle(&system, "Other.app", input_source_bundle_id());
        assert_eq!(product_bundles_in(&system), vec![current]);
        fs::remove_dir_all(system.join(input_source_bundle_name())).unwrap();
        plist_bundle(&system, input_source_bundle_name(), "com.example.other");
        assert!(product_bundles_in(&system).is_empty());
    }

    #[test]
    fn installs_atomically_and_preserves_executable_mode() {
        let root = tempdir().unwrap();
        let source = fixture(root.path(), input_source_bundle_id(), b"new");
        let destination = root.path().join("Library/Input Methods");
        let installed = install_bundle_at(&source, &destination).unwrap();
        assert_eq!(
            fs::read(installed.join(format!("Contents/MacOS/{}", input_source_executable())))
                .unwrap(),
            b"new"
        );
        assert_eq!(
            fs::metadata(installed.join(format!("Contents/MacOS/{}", input_source_executable())))
                .unwrap()
                .permissions()
                .mode()
                & 0o111,
            0o111
        );

        let replacement = fixture(root.path(), input_source_bundle_id(), b"replacement");
        install_bundle_at(&replacement, &destination).unwrap();
        assert_eq!(
            fs::read(
                destination
                    .join(input_source_bundle_name())
                    .join(format!("Contents/MacOS/{}", input_source_executable()))
            )
            .unwrap(),
            b"replacement"
        );
        assert!(!destination
            .join(format!(
                ".{}.installing-{}",
                input_source_bundle_name(),
                std::process::id()
            ))
            .exists());
    }

    #[test]
    fn rejects_wrong_bundle_without_touching_existing_install() {
        let root = tempdir().unwrap();
        let destination = root.path().join("Library/Input Methods");
        let existing = fixture(root.path(), input_source_bundle_id(), b"existing");
        install_bundle_at(&existing, &destination).unwrap();
        let wrong = fixture(root.path(), "org.example.other", b"wrong");
        assert!(matches!(
            install_bundle_at(&wrong, &destination),
            Err(InstallError::InvalidBundle)
        ));
        assert_eq!(
            fs::read(
                destination
                    .join(input_source_bundle_name())
                    .join(format!("Contents/MacOS/{}", input_source_executable()))
            )
            .unwrap(),
            b"existing"
        );
    }

    #[test]
    fn rejects_symlinked_bundle_contents() {
        let root = tempdir().unwrap();
        let source = fixture(root.path(), input_source_bundle_id(), b"new");
        let link = source.join("Contents/Info.plist.link-target");
        fs::write(&link, b"outside").unwrap();
        fs::remove_file(source.join("Contents/Info.plist")).unwrap();
        std::os::unix::fs::symlink(&link, source.join("Contents/Info.plist")).unwrap();
        assert!(matches!(
            validate_bundle(&source),
            Err(InstallError::InvalidBundle)
        ));
    }

    #[cfg(unix)]
    #[test]
    fn refuses_a_symlinked_file_destination_without_writing_through_it() {
        use std::os::unix::fs::symlink;

        let root = tempdir().unwrap();
        let source = root.path().join("source");
        fs::write(&source, b"synthetic-source").unwrap();
        let outside = root.path().join("outside");
        fs::write(&outside, b"synthetic-outside").unwrap();
        let destination = root.path().join("destination");
        symlink(&outside, &destination).unwrap();

        assert!(copy_tree_within(root.path(), &source, &destination).is_err());
        assert_eq!(fs::read(&outside).unwrap(), b"synthetic-outside");
    }

    #[cfg(unix)]
    #[test]
    fn rejects_symlinked_bundle_directory_ancestors() {
        use std::os::unix::fs::symlink;

        let root = tempdir().unwrap();
        let source = fixture(root.path(), input_source_bundle_id(), b"new");
        let contents = source.join("Contents");
        let real_contents = root.path().join("RealContents");
        fs::rename(&contents, &real_contents).unwrap();
        symlink(&real_contents, &contents).unwrap();

        assert!(matches!(
            validate_bundle(&source),
            Err(InstallError::InvalidBundle)
        ));
    }

    // The packaged input method carries Sparkle.framework, whose signature seals its symlinks as links; flattening them breaks the signature and the input method no longer launches.
    #[test]
    fn keeps_framework_symlinks_as_links() {
        let root = tempdir().unwrap();
        let source = fixture(root.path(), input_source_bundle_id(), b"new");
        let framework = source.join("Contents/Frameworks/Sparkle.framework");
        fs::create_dir_all(framework.join("Versions/B")).unwrap();
        fs::write(framework.join("Versions/B/Sparkle"), b"binary").unwrap();
        std::os::unix::fs::symlink("B", framework.join("Versions/Current")).unwrap();
        std::os::unix::fs::symlink("Versions/Current/Sparkle", framework.join("Sparkle")).unwrap();
        let destination = root.path().join("Library/Input Methods");
        let installed = install_bundle_at(&source, &destination).unwrap();
        let framework = installed.join("Contents/Frameworks/Sparkle.framework");
        assert_eq!(
            fs::read_link(framework.join("Versions/Current")).unwrap(),
            PathBuf::from("B")
        );
        assert_eq!(
            fs::read_link(framework.join("Sparkle")).unwrap(),
            PathBuf::from("Versions/Current/Sparkle")
        );
        assert_eq!(fs::read(framework.join("Sparkle")).unwrap(), b"binary");
    }

    #[test]
    fn rejects_symlinks_that_leave_the_bundle_without_touching_existing_install() {
        let root = tempdir().unwrap();
        let destination = root.path().join("Library/Input Methods");
        let existing = fixture(root.path(), input_source_bundle_id(), b"existing");
        install_bundle_at(&existing, &destination).unwrap();
        for target in ["../../../outside", "/etc/hosts"] {
            let source_root = tempdir().unwrap();
            let source = fixture(source_root.path(), input_source_bundle_id(), b"new");
            std::os::unix::fs::symlink(target, source.join("Contents/escape")).unwrap();
            assert!(
                matches!(
                    install_bundle_at(&source, &destination),
                    Err(InstallError::InvalidBundle)
                ),
                "{target}"
            );
        }
        assert_eq!(
            fs::read(
                destination
                    .join(input_source_bundle_name())
                    .join(format!("Contents/MacOS/{}", input_source_executable()))
            )
            .unwrap(),
            b"existing"
        );
    }

    #[test]
    fn only_a_packaged_app_resource_directory_counts() {
        assert!(is_packaged_resource_directory(Path::new(
            "/Applications/MSIME.app/Contents/Resources"
        )));
        assert!(!is_packaged_resource_directory(Path::new(
            "/Users/dev/msime/target/debug"
        )));
        assert!(!is_packaged_resource_directory(Path::new(
            "/Users/dev/msime/target/debug/Resources"
        )));
        assert!(!is_packaged_resource_directory(Path::new(
            "/Users/dev/Other.app/Resources"
        )));
        let result = ensure_current(Path::new("/Users/dev/msime/target/debug"), true);
        assert!(matches!(result, Err(InstallError::SourceUnavailable)));
    }

    #[test]
    fn first_install_keeps_the_bundle_when_registration_is_pending() {
        let new_root = tempdir().unwrap();
        let destination_root = tempdir().unwrap();
        let new_source = fixture(new_root.path(), input_source_bundle_id(), b"new");
        let destination = destination_root.path().join("Library/Input Methods");

        let result = install_bundle_at_with_registration(
            &new_source,
            &destination,
            |_| None,
            |_| Err(InstallError::Registration),
        );
        assert!(matches!(result, Err(InstallError::RegistrationPending)));
        assert_eq!(
            fs::read(
                destination
                    .join(input_source_bundle_name())
                    .join(format!("Contents/MacOS/{}", input_source_executable()))
            )
            .unwrap(),
            b"new"
        );
        assert!(!destination
            .join(format!(
                ".{}.installing-{}",
                input_source_bundle_name(),
                std::process::id()
            ))
            .exists());
    }

    #[test]
    fn a_pending_registration_still_refreshes_the_system_lists() {
        let target = PathBuf::from("/synthetic/Input Methods/bundle.app");
        assert!(after_install_refreshes(&Ok(target)));
        assert!(after_install_refreshes(&Err(
            InstallError::RegistrationPending
        )));
        assert!(!after_install_refreshes(&Err(InstallError::Registration)));
        assert!(!after_install_refreshes(&Err(InstallError::Io)));
        assert!(!after_install_refreshes(&Err(InstallError::InvalidBundle)));
    }

    #[test]
    fn enabled_modes_probe_keeps_this_bundles_modes_only() {
        let bundle = input_source_bundle_id();
        let output =
            format!("{bundle}.Hans\n{bundle}.Roman\n\n{bundle}\ncom.example.other.Hans\n{bundle}.Japanese\n");
        assert_eq!(
            enabled_modes_from_probe_output(output.as_bytes()),
            Some(vec![
                format!("{bundle}.Hans"),
                format!("{bundle}.Roman"),
                format!("{bundle}.Japanese"),
            ])
        );
        assert_eq!(enabled_modes_from_probe_output(b""), Some(Vec::new()));
        assert_eq!(enabled_modes_from_probe_output(&[0xff, 0xfe]), None);
    }

    #[test]
    fn input_source_enabled_probe_accepts_only_a_boolean_answer() {
        assert_eq!(
            input_method_enabled_from_probe_output(b"true\n"),
            Some(true)
        );
        assert_eq!(
            input_method_enabled_from_probe_output(b"false\n"),
            Some(false)
        );
        assert_eq!(input_method_enabled_from_probe_output(b"1\n"), None);
        assert_eq!(input_method_enabled_from_probe_output(b"not json"), None);
        assert_eq!(input_method_enabled_from_probe_output(&[0xff]), None);
    }

    #[test]
    fn probe_output_needs_a_successful_exit_within_the_timeout() {
        let timeout = std::time::Duration::from_secs(5);
        let script = |body: &str| {
            let directory = tempdir().unwrap();
            let path = directory.path().join("probe");
            fs::write(&path, format!("#!/bin/sh\n{body}\n")).unwrap();
            fs::set_permissions(&path, fs::Permissions::from_mode(0o755)).unwrap();
            (directory, path)
        };
        let (_directory, listing) =
            script(r#"[ "$1" = --enabled-input-modes ] && printf 'a\nb\n'"#);
        assert_eq!(
            probe_output(&listing, "--enabled-input-modes", timeout, 1024),
            Some(b"a\nb\n".to_vec())
        );
        let (_directory, failing) = script("printf a; exit 1");
        assert_eq!(
            probe_output(&failing, "--enabled-input-modes", timeout, 1024),
            None
        );
        // An input method too old to know the argument starts as a normal InputMethodKit server and never exits.
        let (_directory, hanging) = script("exec sleep 30");
        let started = std::time::Instant::now();
        assert_eq!(
            probe_output(
                &hanging,
                "--enabled-input-modes",
                std::time::Duration::from_millis(200),
                1024
            ),
            None
        );
        assert!(started.elapsed() < std::time::Duration::from_secs(10));
    }

    #[test]
    fn registry_probe_exit_codes_match_the_input_method() {
        assert_eq!(registered_from_exit_code(0), Some(true));
        assert_eq!(registered_from_exit_code(3), Some(false));
        assert_eq!(registered_from_exit_code(1), None);
        assert_eq!(registered_from_exit_code(2), None);
    }

    #[test]
    fn system_install_waits_for_registration_visible_to_another_process() {
        let mut registrations = 0;
        let mut probes = 0;
        let mut pauses = 0;
        let result = register_system_bundle_with(
            || {
                registrations += 1;
                if registrations == 1 {
                    return Err(InstallError::Registration);
                }
                Ok(())
            },
            || {
                probes += 1;
                Some(probes == 2)
            },
            || pauses += 1,
        );
        assert!(result.is_ok());
        assert_eq!((registrations, probes, pauses), (3, 2, 2));
    }

    #[test]
    fn system_install_distinguishes_missing_and_unknown_registration() {
        for (answer, attempts) in [(Some(false), 3), (Some(true), 1), (None, 1)] {
            let mut registrations = 0;
            let result = register_system_bundle_with(
                || {
                    registrations += 1;
                    Ok(())
                },
                || answer,
                || {},
            );
            assert_eq!(registrations, attempts);
            if answer == Some(false) {
                assert!(matches!(result, Err(InstallError::RegistrationPending)));
            } else {
                assert!(result.is_ok());
            }
        }
        let result = register_system_bundle_with(
            || Err(InstallError::Registration),
            || panic!("登记命令失败时不能把已有输入源误当作登记成功"),
            || {},
        );
        assert!(matches!(result, Err(InstallError::RegistrationPending)));
    }

    #[test]
    fn registry_probe_retries_only_a_missing_answer() {
        let mut answers = vec![Some(true), Some(false)];
        let mut pauses = 0;
        assert_eq!(
            registered_after_retries(|| answers.pop().unwrap(), 3, || pauses += 1),
            Some(true)
        );
        assert_eq!(pauses, 1);

        let mut probes = 0;
        let mut pauses = 0;
        assert_eq!(
            registered_after_retries(
                || {
                    probes += 1;
                    Some(false)
                },
                3,
                || pauses += 1
            ),
            Some(false)
        );
        assert_eq!((probes, pauses), (3, 2));

        let mut probes = 0;
        assert_eq!(
            registered_after_retries(
                || {
                    probes += 1;
                    None
                },
                3,
                || {}
            ),
            None
        );
        assert_eq!(probes, 1);
        assert_eq!(registered_after_retries(|| Some(true), 0, || {}), None);
    }

    #[test]
    fn registry_probe_passes_its_argument_and_reads_the_exit_code() {
        let root = tempdir().unwrap();
        let bundle = fixture(
            root.path(),
            input_source_bundle_id(),
            b"#!/bin/sh\n[ \"$#\" -eq 1 ] && [ \"$1\" = \"--input-source-registered\" ] && exit 3\nexit 9\n",
        );
        let executable = bundle.join(format!("Contents/MacOS/{}", input_source_executable()));
        assert_eq!(
            registry_probe_exit_code(&executable, std::time::Duration::from_secs(10)),
            Some(3)
        );
        assert_eq!(
            registry_probe_exit_code(
                &root.path().join("missing"),
                std::time::Duration::from_secs(10)
            ),
            None
        );
    }

    #[test]
    fn registry_probe_stops_an_input_method_that_does_not_exit() {
        let root = tempdir().unwrap();
        // exec 让被杀的就是 sleep 本身，不留孤儿进程。
        let bundle = fixture(
            root.path(),
            input_source_bundle_id(),
            b"#!/bin/sh\nexec /bin/sleep 30\n",
        );
        let executable = bundle.join(format!("Contents/MacOS/{}", input_source_executable()));
        let started = std::time::Instant::now();
        assert_eq!(
            registry_probe_exit_code(&executable, std::time::Duration::from_millis(200)),
            None
        );
        assert!(started.elapsed() < std::time::Duration::from_secs(10));
    }

    #[test]
    fn registration_failure_restores_previous_install() {
        let old_root = tempdir().unwrap();
        let new_root = tempdir().unwrap();
        let destination_root = tempdir().unwrap();
        let old_source = fixture(old_root.path(), input_source_bundle_id(), b"old");
        let new_source = fixture(new_root.path(), input_source_bundle_id(), b"new");
        let destination = destination_root.path().join("Library/Input Methods");
        install_bundle_at(&old_source, &destination).unwrap();

        let result = install_bundle_at_with_registration(
            &new_source,
            &destination,
            |_| None,
            |_| Err(InstallError::Registration),
        );
        assert!(matches!(result, Err(InstallError::Registration)));
        assert_eq!(
            fs::read(
                destination
                    .join(input_source_bundle_name())
                    .join(format!("Contents/MacOS/{}", input_source_executable()))
            )
            .unwrap(),
            b"old"
        );
        assert!(!destination
            .join(format!(
                ".{}.previous-{}",
                input_source_bundle_name(),
                std::process::id()
            ))
            .exists());
    }

    /// 首次安装后没重新登录就打开了更新版的设置应用：替换前注册表里本来就没有这个标识符，登记失败时留下新版本、报 `RegistrationPending`，而不是回滚后报失败。
    #[test]
    fn an_update_in_a_session_still_waiting_for_a_login_keeps_the_new_bundle() {
        let old_root = tempdir().unwrap();
        let new_root = tempdir().unwrap();
        let destination_root = tempdir().unwrap();
        let old_source = fixture(old_root.path(), input_source_bundle_id(), b"old");
        let new_source = fixture(new_root.path(), input_source_bundle_id(), b"new");
        let destination = destination_root.path().join("Library/Input Methods");
        install_bundle_at(&old_source, &destination).unwrap();

        let mut looked_up = None;
        let result = install_bundle_at_with_registration(
            &new_source,
            &destination,
            |bundle| {
                // 替换之前查：此时槽位里还是旧版本。
                looked_up = Some((
                    bundle.to_path_buf(),
                    fs::read(
                        destination
                            .join(input_source_bundle_name())
                            .join(format!("Contents/MacOS/{}", input_source_executable())),
                    )
                    .unwrap(),
                ));
                Some(false)
            },
            |_| Err(InstallError::Registration),
        );
        assert!(matches!(result, Err(InstallError::RegistrationPending)));
        assert_eq!(looked_up, Some((new_source.clone(), b"old".to_vec())));
        assert_eq!(
            fs::read(
                destination
                    .join(input_source_bundle_name())
                    .join(format!("Contents/MacOS/{}", input_source_executable()))
            )
            .unwrap(),
            b"new"
        );
        assert!(!destination
            .join(format!(
                ".{}.previous-{}",
                input_source_bundle_name(),
                std::process::id()
            ))
            .exists());
    }

    /// 替换前查到在注册表里或无从判断时，登记失败照旧回滚；登记成功时查到什么都不影响结果。首次安装不查。
    #[test]
    fn only_a_registry_known_to_be_missing_keeps_a_failed_update() {
        for listed in [Some(true), None] {
            let old_root = tempdir().unwrap();
            let new_root = tempdir().unwrap();
            let destination_root = tempdir().unwrap();
            let old_source = fixture(old_root.path(), input_source_bundle_id(), b"old");
            let new_source = fixture(new_root.path(), input_source_bundle_id(), b"new");
            let destination = destination_root.path().join("Library/Input Methods");
            install_bundle_at(&old_source, &destination).unwrap();

            let result = install_bundle_at_with_registration(
                &new_source,
                &destination,
                |_| listed,
                |_| Err(InstallError::Registration),
            );
            assert!(matches!(result, Err(InstallError::Registration)));
            assert_eq!(
                fs::read(
                    destination
                        .join(input_source_bundle_name())
                        .join(format!("Contents/MacOS/{}", input_source_executable()))
                )
                .unwrap(),
                b"old"
            );
        }

        let old_root = tempdir().unwrap();
        let new_root = tempdir().unwrap();
        let destination_root = tempdir().unwrap();
        let old_source = fixture(old_root.path(), input_source_bundle_id(), b"old");
        let new_source = fixture(new_root.path(), input_source_bundle_id(), b"new");
        let destination = destination_root.path().join("Library/Input Methods");
        install_bundle_at(&old_source, &destination).unwrap();
        assert!(install_bundle_at_with_registration(
            &new_source,
            &destination,
            |_| Some(false),
            |_| Ok(())
        )
        .is_ok());

        let fresh_root = tempdir().unwrap();
        let fresh_destination = fresh_root.path().join("Library/Input Methods");
        let result = install_bundle_at_with_registration(
            &new_source,
            &fresh_destination,
            |_| panic!("a first install has no previous bundle to keep or restore"),
            |_| Err(InstallError::Registration),
        );
        assert!(matches!(result, Err(InstallError::RegistrationPending)));
    }

    #[test]
    fn refuses_a_regular_file_at_the_bundle_slot_without_replacing_it() {
        let new_root = tempdir().unwrap();
        let destination_root = tempdir().unwrap();
        let new_source = fixture(new_root.path(), input_source_bundle_id(), b"new");
        let destination = destination_root.path().join("Library/Input Methods");
        fs::create_dir_all(&destination).unwrap();
        let target = destination.join(input_source_bundle_name());
        fs::write(&target, b"synthetic stray file").unwrap();

        let result =
            install_bundle_at_with_registration(&new_source, &destination, |_| None, |_| Ok(()));

        assert!(matches!(result, Err(InstallError::InvalidBundle)));
        assert_eq!(fs::read(&target).unwrap(), b"synthetic stray file");
        assert!(!destination
            .join(format!(
                ".{}.installing-{}",
                input_source_bundle_name(),
                std::process::id()
            ))
            .exists());
    }

    #[cfg(unix)]
    #[test]
    fn refuses_a_dangling_bundle_slot_link() {
        use std::os::unix::fs::symlink;

        let new_root = tempdir().unwrap();
        let destination_root = tempdir().unwrap();
        let new_source = fixture(new_root.path(), input_source_bundle_id(), b"new");
        let destination = destination_root.path().join("Library/Input Methods");
        fs::create_dir_all(&destination).unwrap();
        let target = destination.join(input_source_bundle_name());
        symlink(destination.join("missing.app"), &target).unwrap();

        let result =
            install_bundle_at_with_registration(&new_source, &destination, |_| None, |_| Ok(()));

        assert!(matches!(result, Err(InstallError::InvalidBundle)));
        assert!(target.read_link().is_ok());
    }
}
