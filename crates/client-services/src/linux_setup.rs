//! Linux 输入法框架（IBus、Fcitx5）的首次配置、词库更新与状态查询，Tauri 外壳和设置宿主调用同一份。
//!
//! The packaged `msime-linux-setup` script owns the whole preparation: it verifies the dictionary lock, optionally downloads what is missing, runs `msime-linux-prepare`, enables the user units and adds the input method to the running Fcitx5 or IBus input method list, falling back to printing the manual steps. This module only locates that script, runs it for the state directory the settings already read, and hands its output to the caller line by line, so the terminal and the graphical paths cannot drift apart. The callers turn the lines into their own events: Tauri emits `linux-setup-output` and `linux-setup-stage`, the settings host emits `linux_setup.output` and `linux_setup.stage` on its job.
use serde::{Deserialize, Serialize};
use std::ffi::{OsStr, OsString};
use std::fs;
use std::io::{BufRead, BufReader, ErrorKind, Read};
use std::os::unix::fs::MetadataExt;
use std::os::unix::process::CommandExt;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::Mutex;
use std::time::{Duration, Instant};

use msime_client_core::edition::Edition;

/// 本安装包所属版本的首次配置命令名（full 是 `msime-linux-setup`，其他版本是 `msime-linux-<id>-setup`）：设置应用只配置自己的版本。
pub fn setup_program_name() -> String {
    Edition::linux_package_identity_or_full().setup_program()
}

/// The first download is about 320 MB; a stalled mirror must still end the run rather than leave the page busy forever.
pub const SETUP_TIMEOUT: Duration = Duration::from_secs(30 * 60);
const MAX_LINE_BYTES: usize = 2048;
const MAX_LINES: usize = 2000;
/// 安装包的 postinst 会在首次配置之前为每个登录用户注册匿名账号，所以状态目录在首次配置时通常已经存在、里面只有这几份文件：身份、会话，以及 Rust 刷新匿名令牌时与设置应用共用的 `account-refresh.lock`。`msime-linux-setup` 接受只含这些文件的目录（脚本里的 `ANONYMOUS_ACCOUNT_FILES`），`msime-linux-prepare` 的 `installer_account_state` 也一样，三处清单必须一致。
const ANONYMOUS_ACCOUNT_FILES: [&str; 3] = [
    "anonymous-account.json",
    "anonymous-session.json",
    "account-refresh.lock",
];
/// 设置应用运行脚本时设置这个环境变量，脚本据此额外打印机读的阶段行和结果行（脚本里的 `report`）；在终端里运行时不打印。
const REPORT_ENV: &str = "MSIME_LINUX_SETUP_REPORT";
const STAGE_PREFIX: &str = "msime-setup-stage: ";
const RESULT_PREFIX: &str = "msime-setup-result: ";
const NOTE_PREFIX: &str = "msime-setup-note: ";
/// 结果卡片上最多放几条提示；脚本现在最多报告两条，多出来的仍在详细输出里。
const MAX_NOTES: usize = 8;
/// The stages `msime-linux-setup` reports, in the order a first setup passes them; `update` is the switch to the new dictionary generation of an update.
pub const STAGES: [&str; 6] = [
    "verify", "download", "prepare", "services", "register", "update",
];
/// 宿主启动时发现自行下载的词库落后于当前版本，引导脚本（`msime-linux-first-run-guide --reason dictionary-outdated`）留下的标记；设置应用据此提供「立即更新」，更新成功后删掉它。
const DICTIONARY_OUTDATED_MARKER: &str = "dictionary-outdated";
/// `--status --json` may wait on the D-Bus services of both frameworks.
const STATUS_TIMEOUT: Duration = Duration::from_secs(40);
/// `--list-downloads --json` only reads the packaged lock file.
const DOWNLOADS_TIMEOUT: Duration = Duration::from_secs(10);
/// How long a launched settings tool must keep running, or exit successfully, to count as opened.
const LAUNCH_CHECK: Duration = Duration::from_millis(300);
const GNOME_SETTINGS: &str = "gnome-control-center";

#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct LinuxSetupStatus {
    prepared: bool,
    state_directory: Option<String>,
    /// 目录已存在、没有 runtime options，且不只有安装流程创建的匿名账号文件；脚本拒绝覆盖这样的目录。
    directory_occupied: bool,
    setup_available: bool,
    /// 宿主报告过自行下载的词库落后于当前版本（见 `DICTIONARY_OUTDATED_MARKER`），设置应用要先提供更新。
    dictionary_outdated: bool,
    /// 这次配置把输入法加入输入法列表的结果；只有刚跑完的配置才有。
    registration: Option<LinuxSetupRegistration>,
    /// 刚跑完的配置要用户留意的提示（GNOME Wayland 的 GTK_IM_MODULE、玲珑与 IBus、Fcitx5 托盘），配置成功时也显示在结果卡片上。
    notes: Vec<String>,
}

impl LinuxSetupStatus {
    /// Whether the runtime options this status was read for exist as a real file.
    pub fn prepared(&self) -> bool {
        self.prepared
    }

    /// Whether the host reported the downloaded dictionary as older than this version.
    pub fn dictionary_outdated(&self) -> bool {
        self.dictionary_outdated
    }
}

/// `msime-linux-setup` 最后报告的输入法列表情况：正在运行的框架（`fcitx5`、`ibus`，都没在运行时为空）以及水杉输入法是否已在它的列表里。
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct LinuxSetupRegistration {
    host: Option<String>,
    registered: bool,
}

/// 安装器从本版本锁文件导出的只读下载清单；地址和摘要不在设置应用里另维护一份。
#[derive(Debug, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct LinuxDictionaryDownloads {
    directory: String,
    artifacts: Vec<LinuxDictionaryDownload>,
}

#[derive(Debug, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct LinuxDictionaryDownload {
    name: String,
    url: Option<String>,
    mirror_url: Option<String>,
    size: u64,
    sha256: String,
}

/// 脚本输出里的一行：机读的阶段、结果或提示，或者给人看的输出。
#[derive(Debug, PartialEq, Eq)]
enum ReportLine {
    Stage(&'static str),
    Result(LinuxSetupRegistration),
    Note(String),
    Output,
}

/// 脚本跑完后交给页面的机读结果。
#[derive(Debug, Default)]
struct SetupReport {
    registration: Option<LinuxSetupRegistration>,
    notes: Vec<String>,
}

/// 认出脚本的机读行。只认 stdout 上、阶段名在已知清单里、结果的框架是 `fcitx5` 或 `ibus`、提示是非空字符串的行；其余一律当作普通输出照常显示。提示行不进输出区：脚本已经另外打印了给人看的同一段文字。
fn report_line(line: &SetupLine) -> ReportLine {
    if line.error {
        return ReportLine::Output;
    }
    if let Some(stage) = line.text.strip_prefix(STAGE_PREFIX) {
        return serde_json::from_str::<String>(stage)
            .ok()
            .and_then(|stage| STAGES.into_iter().find(|known| *known == stage))
            .map_or(ReportLine::Output, ReportLine::Stage);
    }
    if let Some(note) = line.text.strip_prefix(NOTE_PREFIX) {
        return serde_json::from_str::<String>(note)
            .ok()
            .map(|note| note.trim().to_owned())
            .filter(|note| !note.is_empty())
            .map_or(ReportLine::Output, ReportLine::Note);
    }
    if let Some(result) = line.text.strip_prefix(RESULT_PREFIX) {
        return serde_json::from_str::<LinuxSetupRegistration>(result)
            .ok()
            .filter(|result| {
                result
                    .host
                    .as_deref()
                    .is_none_or(|host| host == "fcitx5" || host == "ibus")
            })
            .map_or(ReportLine::Output, ReportLine::Result);
    }
    ReportLine::Output
}

/// `$XDG_CONFIG_HOME`, or `~/.config`. A relative value of either is invalid per the base directory specification and is ignored, as the setup script ignores it.
pub fn config_home(xdg: Option<&OsStr>, home: Option<&OsStr>) -> Option<PathBuf> {
    xdg.map(PathBuf::from)
        .filter(|path| path.is_absolute())
        .or_else(|| {
            home.map(PathBuf::from)
                .filter(|path| path.is_absolute())
                .map(|path| path.join(".config"))
        })
}

/// The fixed locator every Linux frontend reads: `$XDG_CONFIG_HOME/msime-client/runtime-options.json`. 目录名随本安装包所属的版本（full 是 `msime-client`），与同一版本的宿主和脚本读的是同一份。
pub fn user_runtime_options() -> Option<PathBuf> {
    config_home(
        std::env::var_os("XDG_CONFIG_HOME").as_deref(),
        std::env::var_os("HOME").as_deref(),
    )
    .map(|directory| {
        directory
            .join(&Edition::linux_package_identity_or_full().client_directory)
            .join("runtime-options.json")
    })
}

/// 引导脚本放标记的目录，与 `msime-linux-first-run-guide` 的 `guide_dir` 同一条规则：有绝对的 `XDG_RUNTIME_DIR` 时在它下面（随登录会话清空），否则在缓存目录下。两处都查，因为写标记时的环境不一定与设置应用相同。
///
/// 子目录名随本安装包所属的版本：`edition_linux.py` 把各版本引导脚本里的 `msime-client` 改写成该版本的目录（如 `msime-client-wubi`），这里必须读同一个，否则五笔版看不到自己的标记，并排安装时还会删掉 full 的标记。
fn dictionary_outdated_markers(
    client_directory: &str,
    runtime: Option<&OsStr>,
    cache: Option<&OsStr>,
    home: Option<&OsStr>,
) -> Vec<PathBuf> {
    let runtime = runtime.map(PathBuf::from).filter(|path| path.is_absolute());
    let cache = cache
        .map(PathBuf::from)
        .filter(|path| path.is_absolute())
        .or_else(|| {
            home.map(PathBuf::from)
                .filter(|path| path.is_absolute())
                .map(|path| path.join(".cache"))
        });
    runtime
        .into_iter()
        .chain(cache)
        .map(|directory| {
            directory
                .join(client_directory)
                .join(DICTIONARY_OUTDATED_MARKER)
        })
        .collect()
}

/// The markers of this session's environment.
pub fn session_dictionary_outdated_markers() -> Vec<PathBuf> {
    dictionary_outdated_markers(
        &Edition::linux_package_identity_or_full().client_directory,
        std::env::var_os("XDG_RUNTIME_DIR").as_deref(),
        std::env::var_os("XDG_CACHE_HOME").as_deref(),
        std::env::var_os("HOME").as_deref(),
    )
}

#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct SetupLine {
    pub text: String,
    pub error: bool,
}

#[derive(Debug, Clone, Copy, Serialize, PartialEq, Eq)]
pub struct LinuxSetupError {
    pub code: &'static str,
}

impl LinuxSetupError {
    pub const fn new(code: &'static str) -> Self {
        Self { code }
    }
}

/// Check that `path` and all its existing ancestors are real directories, the rule the Tauri shell's `atomic_file::check_directory_ancestors` applies: a symbolic-link ancestor is refused unless it is one of the system aliases `msime-path-trust` trusts.
pub(crate) fn check_directory_ancestors(path: &Path) -> std::io::Result<()> {
    let mut current = PathBuf::new();
    for component in path.components() {
        current.push(component.as_os_str());
        match fs::symlink_metadata(&current) {
            Ok(metadata) if metadata.file_type().is_symlink() => {
                if !msime_path_trust::is_trusted_system_alias(&current) {
                    return Err(std::io::Error::new(
                        ErrorKind::InvalidInput,
                        "directory has a symbolic-link ancestor",
                    ));
                }
            }
            Ok(metadata) if !metadata.is_dir() => {
                return Err(std::io::Error::new(
                    ErrorKind::NotADirectory,
                    "directory parent is not a directory",
                ));
            }
            Ok(_) => {}
            Err(error) if error.kind() == ErrorKind::NotFound => return Ok(()),
            Err(error) => return Err(error),
        }
    }
    Ok(())
}

/// The script beside `executable_dir`, else the first one in an absolute directory of `search_path`.
pub fn find_program(executable_dir: Option<&Path>, search_path: Option<&OsStr>) -> Option<PathBuf> {
    // The installer puts the script beside the desktop binary; prefer that copy so a second installation on PATH cannot prepare against another prefix's lock.
    let name = setup_program_name();
    executable_dir
        .map(|directory| directory.join(&name))
        .into_iter()
        .chain(
            search_path
                .map(|value| std::env::split_paths(value).collect::<Vec<_>>())
                .unwrap_or_default()
                .into_iter()
                .filter(|directory| directory.is_absolute())
                .map(|directory| directory.join(&name)),
        )
        .find(|path| path.is_file())
}

/// The setup script of this process: beside its executable, else on `PATH`.
pub fn setup_program() -> Option<PathBuf> {
    let executable = std::env::current_exe().ok();
    find_program(
        executable.as_deref().and_then(Path::parent),
        std::env::var_os("PATH").as_deref(),
    )
}

/// 与 `msime-linux-prepare` 的 `installer_account_state` 同一判定（它比脚本的 `anonymous_account_state` 多查属主和权限，以更严的为准）：属于当前用户、不对组和其他用户开放的非空目录，不是符号链接，其中每一项都是同样属主和权限的匿名账号普通文件。
fn only_anonymous_account(directory: &Path) -> bool {
    let private = |metadata: &fs::Metadata| {
        metadata.uid() == rustix::process::geteuid().as_raw() && metadata.mode() & 0o077 == 0
    };
    if !fs::symlink_metadata(directory)
        .is_ok_and(|metadata| metadata.is_dir() && private(&metadata))
    {
        return false;
    }
    let Ok(entries) =
        fs::read_dir(directory).and_then(|entries| entries.collect::<Result<Vec<_>, _>>())
    else {
        return false;
    };
    !entries.is_empty()
        && entries.iter().all(|entry| {
            entry
                .file_name()
                .to_str()
                .is_some_and(|name| ANONYMOUS_ACCOUNT_FILES.contains(&name))
                && fs::symlink_metadata(entry.path())
                    .is_ok_and(|metadata| metadata.is_file() && private(&metadata))
        })
}

/// The setup state of the runtime options at `options`, with `program` as the setup script; the dictionary marker is not consulted (see [`with_dictionary_outdated`]).
pub fn status_for(options: Option<&Path>, program: Option<&Path>) -> LinuxSetupStatus {
    let prepared = options.is_some_and(|path| {
        check_directory_ancestors(path.parent().unwrap_or_else(|| Path::new("."))).is_ok()
            && fs::symlink_metadata(path)
                .map(|metadata| metadata.is_file() && !metadata.file_type().is_symlink())
                .unwrap_or(false)
    });
    let directory = options.and_then(Path::parent);
    LinuxSetupStatus {
        prepared,
        state_directory: directory.map(|path| path.to_string_lossy().into_owned()),
        directory_occupied: !prepared
            && directory.is_some_and(|path| path.exists() && !only_anonymous_account(path)),
        setup_available: program.is_some(),
        dictionary_outdated: false,
        registration: None,
        notes: Vec::new(),
    }
}

/// 加上宿主是否报告过词库过期。只对已配置的状态有意义：还没配置时首次配置本来就会备齐当前版本的词库。
pub fn with_dictionary_outdated(
    mut status: LinuxSetupStatus,
    markers: &[PathBuf],
) -> LinuxSetupStatus {
    status.dictionary_outdated = status.prepared
        && markers.iter().any(|marker| {
            fs::symlink_metadata(marker).is_ok_and(|metadata| metadata.file_type().is_file())
        });
    status
}

/// The whole status the settings page opens with: the runtime options at `options`, this process's setup script and this session's dictionary markers.
pub fn setup_status(options: Option<&Path>) -> LinuxSetupStatus {
    with_dictionary_outdated(
        status_for(options, setup_program().as_deref()),
        &session_dictionary_outdated_markers(),
    )
}

/// 首次配置或词库更新要不要先出现：没有准备好的配置（首次配置），或宿主报告了词库过期（更新）。
pub fn setup_window_pending(options: Option<&Path>) -> bool {
    let status = setup_status(options);
    !status.prepared || status.dictionary_outdated
}

fn setup_arguments(
    state_directory: &Path,
    download: bool,
    cloud_candidates: bool,
) -> Vec<OsString> {
    let mut arguments = vec![OsString::from("--state"), state_directory.into()];
    if download {
        arguments.push("--download".into());
    }
    if cloud_candidates {
        arguments.push("--cloud-candidates".into());
    }
    arguments
}

fn update_arguments(state_directory: &Path) -> Vec<OsString> {
    vec![
        OsString::from("--state"),
        state_directory.into(),
        "--update".into(),
        "--download".into(),
    ]
}

/// Split a stream into lossy, bounded lines. An overlong line is cut rather than buffered without limit.
fn read_lines(stream: impl Read, mut emit: impl FnMut(String)) {
    let mut reader = BufReader::new(stream);
    let mut buffer = Vec::with_capacity(MAX_LINE_BYTES);
    loop {
        buffer.clear();
        let mut limited = (&mut reader).take(MAX_LINE_BYTES as u64);
        match limited.read_until(b'\n', &mut buffer) {
            Ok(0) | Err(_) => return,
            Ok(_) => {
                while buffer
                    .last()
                    .is_some_and(|byte| *byte == b'\n' || *byte == b'\r')
                {
                    buffer.pop();
                }
                emit(String::from_utf8_lossy(&buffer).into_owned());
            }
        }
    }
}

/// Run `program` with `arguments`, handing every line of its stdout and stderr to `emit` as it is printed (at most `MAX_LINES` lines), and wait at most `timeout` for it. The readers run on scoped threads and are joined before this returns, so `emit` may borrow.
pub fn run_setup(
    program: &Path,
    arguments: &[OsString],
    timeout: Duration,
    emit: impl Fn(SetupLine) + Sync,
) -> Result<(), LinuxSetupError> {
    let mut child = Command::new(program)
        .args(arguments)
        .env(REPORT_ENV, "1")
        // Keep the setup script and anything it launches in a private process group so a child that inherits stdout/stderr cannot outlive the setup request or hold the reader threads open.
        .process_group(0)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        // A piped Python stdout is block-buffered; without this the page would see nothing until the script ends.
        .env("PYTHONUNBUFFERED", "1")
        .spawn()
        .map_err(|_| LinuxSetupError::new("setup_unavailable"))?;
    let emitted = AtomicUsize::new(0);
    let streams: Vec<(bool, Box<dyn Read + Send>)> = [
        child
            .stdout
            .take()
            .map(|stream| (false, Box::new(stream) as Box<dyn Read + Send>)),
        child
            .stderr
            .take()
            .map(|stream| (true, Box::new(stream) as Box<dyn Read + Send>)),
    ]
    .into_iter()
    .flatten()
    .collect();
    let status = std::thread::scope(|scope| {
        for (error, stream) in streams {
            let emit = &emit;
            let emitted = &emitted;
            scope.spawn(move || {
                read_lines(stream, |text| {
                    if emitted.fetch_add(1, Ordering::Relaxed) < MAX_LINES {
                        emit(SetupLine { text, error });
                    }
                })
            });
        }
        let deadline = Instant::now() + timeout;
        let status = loop {
            match child.try_wait() {
                Ok(Some(status)) => break Some(status),
                Ok(None) if Instant::now() < deadline => {
                    std::thread::sleep(Duration::from_millis(50))
                }
                Ok(None) | Err(_) => {
                    let _ = child.kill();
                    let _ = child.wait();
                    break None;
                }
            }
        };
        // Whatever the script left running in its group still holds the pipes; end it so the scoped readers see EOF.
        kill_process_group(&child);
        status
    });
    match status {
        Some(status) if status.success() => Ok(()),
        Some(_) => Err(LinuxSetupError::new("setup_failed")),
        None => Err(LinuxSetupError::new("setup_timeout")),
    }
}

fn kill_process_group(child: &Child) {
    if let Some(pid) = rustix::process::Pid::from_raw(child.id() as _) {
        let _ = rustix::process::kill_process_group(pid, rustix::process::Signal::KILL);
    }
}

/// The script's stdout as one text, its stderr dropped, for the read-only queries (`--status --json`, `--list-downloads --json`).
fn capture_output(
    program: &Path,
    arguments: &[OsString],
    timeout: Duration,
    separator: &str,
) -> Result<String, LinuxSetupError> {
    let output = Mutex::new(String::new());
    run_setup(program, arguments, timeout, |line| {
        if !line.error {
            if let Ok(mut output) = output.lock() {
                output.push_str(&line.text);
                output.push_str(separator);
            }
        }
    })?;
    output
        .into_inner()
        .map_err(|_| LinuxSetupError::new("setup_failed"))
}

/// 复用安装脚本的只读查询，使用相同版本标识和有界进程执行器；失败保留未知。Returns whether the input method is enabled and whether it is the current one.
pub fn input_method_status() -> (Option<bool>, Option<bool>) {
    match input_method_status_document() {
        Ok(value) => (value["enabled"].as_bool(), value["current"].as_bool()),
        Err(_) => (None, None),
    }
}

fn input_method_status_document() -> Result<serde_json::Value, LinuxSetupError> {
    let program = setup_program().ok_or(LinuxSetupError::new("setup_unavailable"))?;
    let output = capture_output(
        &program,
        &["--status".into(), "--json".into()],
        STATUS_TIMEOUT,
        "",
    )?;
    serde_json::from_str(&output).map_err(|_| LinuxSetupError::new("setup_failed"))
}

/// `gnome-control-center --version` 打印的主版本号（形如 `gnome-control-center 46.0`，3.x 时代是 `3.36.8`）。
fn gnome_settings_major(version: &str) -> Option<u32> {
    version
        .split_whitespace()
        .last()?
        .split('.')
        .next()?
        .parse()
        .ok()
}

/// 能修改 `--status --json` 里 `list` 那份列表的设置界面：Fcitx5 是 `fcitx5-configtool`；IBus 的预载引擎是 `ibus-setup`；GNOME 的输入源只能在 GNOME 设置里改，GNOME 40 起在「键盘」面板，之前在「区域和语言」（`region`）面板，读不出版本时按现行版本打开「键盘」。脚本没报告 `list` 时（旧版脚本）保持原来的 `ibus-setup`。
fn input_method_settings_command(
    status: &serde_json::Value,
    gnome_settings_version: impl FnOnce() -> Option<String>,
) -> Option<(&'static str, &'static [&'static str])> {
    match (status["host"].as_str(), status["list"].as_str()) {
        (Some("fcitx5"), _) => Some(("fcitx5-configtool", &[])),
        (Some("ibus"), Some("gnome")) => {
            let before_keyboard_panel = gnome_settings_version()
                .as_deref()
                .and_then(gnome_settings_major)
                .is_some_and(|major| major < 40);
            Some((
                GNOME_SETTINGS,
                if before_keyboard_panel {
                    &["region"]
                } else {
                    &["keyboard"]
                },
            ))
        }
        (Some("ibus"), _) => Some(("ibus-setup", &[])),
        _ => None,
    }
}

/// 首次配置没能自动加入 Fcitx5 输入法组时，结果卡片上的「打开 Fcitx5 配置」：启动 `fcitx5-configtool`，用户在里面把水杉输入法加入当前输入法组。Blocks for up to 300 ms.
pub fn open_fcitx5_configtool() -> Result<(), LinuxSetupError> {
    launch("fcitx5-configtool", &[], LAUNCH_CHECK)
        .then_some(())
        .ok_or(LinuxSetupError::new("configtool_unavailable"))
}

/// 只打开当前框架自己的设置，不把已配置的用户再次送进首次准备流程。GNOME 上 IBus 的输入法要加进 GNOME 的输入源才算启用（GNOME Shell 不读 IBus 的预载引擎），所以打开 GNOME 设置的键盘面板，而不是改了也不生效的 ibus-setup。Blocks while the script answers `--status`.
pub fn open_input_method_settings() -> Result<(), LinuxSetupError> {
    let status = input_method_status_document()?;
    let (program, arguments) = input_method_settings_command(&status, || {
        read_text(GNOME_SETTINGS, &["--version"], 256, Duration::from_secs(3))
    })
    .ok_or(LinuxSetupError::new("configtool_unavailable"))?;
    launch(program, arguments, LAUNCH_CHECK)
        .then_some(())
        .ok_or(LinuxSetupError::new("configtool_unavailable"))
}

fn load_dictionary_downloads(
    program: &Path,
    arguments: &[OsString],
) -> Result<LinuxDictionaryDownloads, LinuxSetupError> {
    let output = capture_output(program, arguments, DOWNLOADS_TIMEOUT, "\n")?;
    serde_json::from_str(&output).map_err(|_| LinuxSetupError::new("setup_failed"))
}

/// 按需读取手动下载清单（`--list-downloads --json`），不启动实际配置；沿用脚本执行器的超时与有界输出保护。
pub fn dictionary_downloads() -> Result<LinuxDictionaryDownloads, LinuxSetupError> {
    let program = setup_program().ok_or(LinuxSetupError::new("setup_unavailable"))?;
    load_dictionary_downloads(&program, &["--list-downloads".into(), "--json".into()])
}

/// Clears the running flag when a reporting run ends, however it ends.
struct Running<'a>(&'a AtomicBool);

impl Drop for Running<'_> {
    fn drop(&mut self) {
        self.0.store(false, Ordering::Release);
    }
}

/// 跑脚本：给人看的行交给 `on_output`，阶段行交给 `on_stage`，结果行和提示行留下来随返回值交给页面。`running` 是这个进程里同一时刻只许一次配置或更新的标志，已有一次在跑时是 `setup_running`。
fn run_reporting(
    running: &AtomicBool,
    program: &Path,
    arguments: &[OsString],
    on_stage: &(dyn Fn(&'static str) + Sync),
    on_output: &(dyn Fn(SetupLine) + Sync),
) -> Result<SetupReport, LinuxSetupError> {
    if running.swap(true, Ordering::AcqRel) {
        return Err(LinuxSetupError::new("setup_running"));
    }
    let _running = Running(running);
    let report = Mutex::new(SetupReport::default());
    run_setup(
        program,
        arguments,
        SETUP_TIMEOUT,
        |line| match report_line(&line) {
            ReportLine::Stage(stage) => on_stage(stage),
            ReportLine::Result(result) => {
                if let Ok(mut report) = report.lock() {
                    report.registration = Some(result);
                }
            }
            ReportLine::Note(note) => {
                if let Ok(mut report) = report.lock() {
                    if report.notes.len() < MAX_NOTES {
                        report.notes.push(note);
                    }
                }
            }
            ReportLine::Output => on_output(line),
        },
    )?;
    Ok(report.into_inner().unwrap_or_default())
}

/// 首次配置：为 `options`（这个进程读的 runtime-options.json）所在的状态目录运行配置脚本，`download` 允许下载缺的词库，`cloud_candidates` 打开云候选。已经配置好时直接返回状态，不再运行；目录被占用时是 `setup_directory_exists`。Blocks for the whole run.
pub fn run_first_setup(
    running: &AtomicBool,
    options: Option<&Path>,
    download: bool,
    cloud_candidates: bool,
    on_stage: &(dyn Fn(&'static str) + Sync),
    on_output: &(dyn Fn(SetupLine) + Sync),
) -> Result<LinuxSetupStatus, LinuxSetupError> {
    let program = setup_program().ok_or(LinuxSetupError::new("setup_unavailable"))?;
    let options = options.ok_or(LinuxSetupError::new("setup_unavailable"))?;
    let status = status_for(Some(options), Some(&program));
    if status.prepared {
        return Ok(status);
    }
    if status.directory_occupied {
        return Err(LinuxSetupError::new("setup_directory_exists"));
    }
    let state_directory = options
        .parent()
        .ok_or(LinuxSetupError::new("setup_unavailable"))?;
    let arguments = setup_arguments(state_directory, download, cloud_candidates);
    let report = run_reporting(running, &program, &arguments, on_stage, on_output)?;
    Ok(LinuxSetupStatus {
        registration: report.registration,
        notes: report.notes,
        ..status_for(Some(options), setup_program().as_deref())
    })
}

/// 设置应用里的「立即更新」词库：与终端里的 `msime-linux-setup --update --download` 相同，取回当前版本的词库、切换代次并回放用户词库。成功后脚本自己删掉宿主留下的过期标记（终端里运行也一样）；这里再删一次，旧版脚本没有这一步时页面也不会再报过期。
///
/// 脚本以 0 退出不等于配置真的指向了可用的资源（旧版脚本在词库代次没变时就是这样假成功的）。`resources_ready` 用设置页判断「运行资源尚未准备好」的同一条校验（host-api 的 `runtime_resources_ready`）重读配置再查一次，不通过就如实报 `resources_not_ready`，过期标记也留着。Blocks for the whole run.
pub fn run_dictionary_update(
    running: &AtomicBool,
    options: Option<&Path>,
    on_stage: &(dyn Fn(&'static str) + Sync),
    on_output: &(dyn Fn(SetupLine) + Sync),
    resources_ready: impl FnOnce() -> bool,
) -> Result<LinuxSetupStatus, LinuxSetupError> {
    let program = setup_program().ok_or(LinuxSetupError::new("setup_unavailable"))?;
    let options = options.ok_or(LinuxSetupError::new("setup_unavailable"))?;
    if !status_for(Some(options), Some(&program)).prepared {
        return Err(LinuxSetupError::new("setup_unavailable"));
    }
    let state_directory = options
        .parent()
        .ok_or(LinuxSetupError::new("setup_unavailable"))?;
    run_reporting(
        running,
        &program,
        &update_arguments(state_directory),
        on_stage,
        on_output,
    )?;
    if !resources_ready() {
        return Err(LinuxSetupError::new("resources_not_ready"));
    }
    let markers = session_dictionary_outdated_markers();
    for marker in &markers {
        if fs::symlink_metadata(marker).is_ok_and(|metadata| metadata.file_type().is_file()) {
            let _ = fs::remove_file(marker);
        }
    }
    Ok(with_dictionary_outdated(
        status_for(Some(options), setup_program().as_deref()),
        &markers,
    ))
}

/// The command that restarts the input method: with Fcitx5 running, a reload of the MSIME addon through the controller; otherwise `ibus restart`.
fn input_method_restart_command(fcitx5_running: bool, addon: &str) -> (&'static str, Vec<String>) {
    if fcitx5_running {
        // Fcitx5 owns the process that loads the MSIME addon, so restarting it would take every other input method in the user's group down too. The controller's ReloadAddonConfig for the `msime` addon reaches the addon's reloadConfig, which resets MSIME in process: it ends every composition, closes the Engine sessions and re-reads runtime-options.json. `fcitx5-remote -r` sends ReloadConfig instead, which reloads only Fcitx5's global configuration and never reaches an addon. The call goes through `gdbus`, the same client msime-linux-setup uses for this controller; `gdbus call` waits for the reply, so a controller that refused the call fails the action.
        let mut arguments: Vec<String> = [
            "call",
            "--session",
            "--dest",
            "org.fcitx.Fcitx5",
            "--object-path",
            "/controller",
            "--method",
            "org.fcitx.Fcitx.Controller1.ReloadAddonConfig",
        ]
        .map(str::to_owned)
        .to_vec();
        arguments.push(format!("'{addon}'"));
        ("gdbus", arguments)
    } else {
        ("ibus", vec!["restart".to_owned()])
    }
}

/// 「维护与诊断」的「立即重启输入法服务」，与 Tauri 外壳的 `restart_input_method` 相同：`fcitx5-remote --check` 只问正在运行的 Fcitx5 控制器、不经 D-Bus 拉起一个，按实际在运行的框架选命令，装了但没运行的 Fcitx5 不抢 IBus 的操作。Blocks for up to four seconds.
pub fn restart_input_method() -> Result<(), LinuxSetupError> {
    let fcitx5_running = run_status("fcitx5-remote", &["--check"], Duration::from_secs(1));
    let (program, arguments) = input_method_restart_command(
        fcitx5_running,
        &Edition::linux_package_identity_or_full().fcitx5_addon,
    );
    let arguments: Vec<&str> = arguments.iter().map(String::as_str).collect();
    run_status(program, &arguments, Duration::from_secs(3))
        .then_some(())
        .ok_or(LinuxSetupError::new("restart_failed"))
}

/// Run a session command without capturing output, enforcing a hard deadline. The child and its process group are always reaped, so a timed-out helper cannot remain attached to the settings.
fn run_status(program: &str, arguments: &[&str], timeout: Duration) -> bool {
    let Ok(mut child) = Command::new(program)
        .args(arguments)
        .process_group(0)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
    else {
        return false;
    };
    let deadline = Instant::now() + timeout;
    loop {
        match child.try_wait() {
            Ok(Some(status)) => return status.success(),
            Ok(None) if Instant::now() < deadline => std::thread::sleep(Duration::from_millis(10)),
            Ok(None) | Err(_) => {
                kill_process_group(&child);
                let _ = child.kill();
                let _ = child.wait();
                return false;
            }
        }
    }
}

/// Start a settings tool such as fcitx5-configtool. An early failing exit is a failure; a tool still running after `check` has opened, so it is left to run and reaped on its own thread instead of being killed at a deadline.
fn launch(program: &str, arguments: &[&str], check: Duration) -> bool {
    let Ok(mut child) = Command::new(program)
        .args(arguments)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
    else {
        return false;
    };
    let deadline = Instant::now() + check;
    loop {
        match child.try_wait() {
            Ok(Some(status)) => return status.success(),
            Ok(None) if Instant::now() < deadline => std::thread::sleep(Duration::from_millis(10)),
            Ok(None) => {
                let _ = std::thread::Builder::new()
                    .name("msime-launcher-reaper".to_owned())
                    .spawn(move || {
                        let _ = child.wait();
                    });
                return true;
            }
            Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return false;
            }
        }
    }
}

/// The whole stdout of a short command, at most `max_bytes`, or `None` when it fails, exits non-zero, prints more or is not done within `timeout`.
fn read_text(
    program: &str,
    arguments: &[&str],
    max_bytes: usize,
    timeout: Duration,
) -> Option<String> {
    let mut child = Command::new(program)
        .args(arguments)
        .process_group(0)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let result = (|| {
        let mut output = child.stdout.take()?;
        let flags = rustix::fs::fcntl_getfl(&output).ok()?;
        rustix::fs::fcntl_setfl(&output, flags | rustix::fs::OFlags::NONBLOCK).ok()?;
        let deadline = Instant::now() + timeout;
        let mut bytes = Vec::with_capacity(max_bytes + 1);
        let mut buffer = [0; 8192];
        let mut eof = false;
        loop {
            if Instant::now() >= deadline {
                return None;
            }
            if !eof {
                let remaining = (max_bytes + 1 - bytes.len()).min(buffer.len());
                match output.read(&mut buffer[..remaining]) {
                    Ok(0) => eof = true,
                    Ok(count) => {
                        bytes.extend_from_slice(&buffer[..count]);
                        if bytes.len() > max_bytes {
                            return None;
                        }
                        continue;
                    }
                    Err(error) if error.kind() == ErrorKind::WouldBlock => {}
                    Err(error) if error.kind() == ErrorKind::Interrupted => continue,
                    Err(_) => return None,
                }
            }
            if eof {
                if let Some(status) = child.try_wait().ok()? {
                    if !status.success() {
                        return None;
                    }
                    let text = String::from_utf8(bytes).ok()?;
                    return (!text.contains('\0')).then_some(text);
                }
            }
            std::thread::sleep(Duration::from_millis(10));
        }
    })();
    // Reap the process on every path, including a full pipe, failed decoding or timeout. Nonblocking reads also cover descendants holding stdout open.
    if result.is_none() {
        kill_process_group(&child);
        let _ = child.kill();
    }
    let _ = child.wait();
    result
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

    fn scratch(name: &str) -> PathBuf {
        let path = std::env::temp_dir().join(format!(
            "msime-linux-setup-{name}-{}-{}",
            std::process::id(),
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap()
                .as_nanos()
        ));
        std::fs::create_dir_all(&path).unwrap();
        path
    }

    fn script(directory: &Path, body: &str) -> PathBuf {
        let path = directory.join(setup_program_name());
        std::fs::write(&path, format!("#!/bin/sh\n{body}\n")).unwrap();
        std::fs::set_permissions(&path, std::fs::Permissions::from_mode(0o755)).unwrap();
        path
    }

    /// Runs `body` through `/bin/sh -c` with `arguments` as `$1`, `$2`, ... instead of writing it to an executable file first. A test that writes an executable and execs it races every other test in the binary that forks a child at that moment: the child inherits the still-open write descriptor until it execs, and Linux refuses to exec a file open for writing (`ETXTBSY`), which `run_setup` reports as `setup_unavailable`.
    fn shell(body: &str, arguments: &[OsString]) -> (PathBuf, Vec<OsString>) {
        let mut shell_arguments = vec![OsString::from("-c"), body.into(), "sh".into()];
        shell_arguments.extend(arguments.iter().cloned());
        (PathBuf::from("/bin/sh"), shell_arguments)
    }

    fn line(text: &str, error: bool) -> SetupLine {
        SetupLine {
            text: text.to_owned(),
            error,
        }
    }

    #[test]
    fn linux_setup_input_method_settings_open_the_tool_that_edits_the_reported_list() {
        let command = |status: serde_json::Value, version: Option<&str>| {
            input_method_settings_command(&status, || version.map(str::to_owned))
        };
        // GNOME 上 IBus 的输入法只有加进 GNOME 输入源才算启用；ibus-setup 只改预载引擎，改完仍是未启用（2026-10-25 Ubuntu 24.04 验收）。
        assert_eq!(
            command(
                serde_json::json!({"host": "ibus", "list": "gnome", "enabled": false}),
                Some("gnome-control-center 46.0\n"),
            ),
            Some((GNOME_SETTINGS, &["keyboard"][..]))
        );
        // GNOME 40 之前输入源在「区域和语言」面板。
        assert_eq!(
            command(
                serde_json::json!({"host": "ibus", "list": "gnome"}),
                Some("gnome-control-center 3.36.8"),
            ),
            Some((GNOME_SETTINGS, &["region"][..]))
        );
        // 读不出版本时按现行 GNOME 打开「键盘」面板。
        for version in [
            None,
            Some(""),
            Some("gnome-control-center 46.alpha"),
            Some("unexpected"),
        ] {
            assert_eq!(
                command(
                    serde_json::json!({"host": "ibus", "list": "gnome"}),
                    version
                ),
                Some((GNOME_SETTINGS, &["keyboard"][..])),
                "{version:?}"
            );
        }
        // 非 GNOME 桌面和 Fcitx5 不变，也不去问 GNOME 设置的版本。
        let unexpected = || -> Option<String> { panic!("只有 GNOME 输入源才需要版本") };
        assert_eq!(
            input_method_settings_command(
                &serde_json::json!({"host": "ibus", "list": "ibus"}),
                unexpected
            ),
            Some(("ibus-setup", &[][..]))
        );
        assert_eq!(
            input_method_settings_command(&serde_json::json!({"host": "ibus"}), unexpected),
            Some(("ibus-setup", &[][..]))
        );
        assert_eq!(
            input_method_settings_command(
                &serde_json::json!({"host": "fcitx5", "list": "fcitx5"}),
                unexpected
            ),
            Some(("fcitx5-configtool", &[][..]))
        );
        assert_eq!(
            input_method_settings_command(&serde_json::json!({"host": null}), unexpected),
            None
        );
    }

    #[test]
    fn linux_setup_download_links_read_json_without_mixing_diagnostics_into_the_manifest() {
        let (program, arguments) = shell(
            r#"
            [ "$1" = '--list-downloads' ] && [ "$2" = '--json' ] || exit 2
            printf 'synthetic diagnostic\n' >&2
            printf '%s\n' '{"directory":"/synthetic/resources","artifacts":[{"name":"synthetic.db","url":"https://example.invalid/fixed","mirrorUrl":null,"size":12,"sha256":"synthetic-hash"}]}'
            "#,
            &["--list-downloads".into(), "--json".into()],
        );
        let manifest = load_dictionary_downloads(&program, &arguments).unwrap();
        assert_eq!(manifest.directory, "/synthetic/resources");
        assert_eq!(manifest.artifacts.len(), 1);
        assert_eq!(manifest.artifacts[0].size, 12);
        assert_eq!(
            manifest.artifacts[0].url.as_deref(),
            Some("https://example.invalid/fixed")
        );
        assert!(serde_json::to_value(manifest).unwrap()["artifacts"][0]["mirrorUrl"].is_null());
    }

    #[test]
    fn linux_setup_download_links_reject_failed_or_incomplete_script_output() {
        for body in ["printf 'not json'", "printf '{}'", "exit 2"] {
            let (program, arguments) = shell(body, &[]);
            assert_eq!(
                load_dictionary_downloads(&program, &arguments)
                    .unwrap_err()
                    .code,
                "setup_failed"
            );
        }
    }

    #[test]
    fn linux_setup_the_copy_beside_the_binary_wins_over_path() {
        let root = scratch("find");
        let installed = root.join("bin");
        let other = root.join("other");
        std::fs::create_dir_all(&installed).unwrap();
        std::fs::create_dir_all(&other).unwrap();
        let on_path = script(&other, "true");
        let search = std::env::join_paths([PathBuf::from("relative"), other.clone()]).unwrap();
        assert_eq!(find_program(Some(&installed), Some(&search)), Some(on_path));
        let beside = script(&installed, "true");
        assert_eq!(find_program(Some(&installed), Some(&search)), Some(beside));
        assert_eq!(find_program(None, None), None);
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn linux_setup_status_distinguishes_missing_prepared_and_occupied_state() {
        let root = scratch("status");
        let options = root.join("msime-client/runtime-options.json");
        let program = Path::new("/usr/bin/msime-linux-setup");
        let missing = status_for(Some(&options), None);
        assert!(!missing.prepared && !missing.directory_occupied && !missing.setup_available);
        std::fs::create_dir_all(options.parent().unwrap()).unwrap();
        let occupied = status_for(Some(&options), Some(program));
        assert!(!occupied.prepared && occupied.directory_occupied && occupied.setup_available);
        std::fs::write(&options, "{}").unwrap();
        let prepared = status_for(Some(&options), Some(program));
        assert!(prepared.prepared && !prepared.directory_occupied);
        assert_eq!(
            prepared.state_directory.as_deref(),
            Some(root.join("msime-client").to_str().unwrap())
        );
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn linux_setup_status_serializes_with_the_names_the_settings_pages_read() {
        let status = status_for(None, None);
        assert_eq!(
            serde_json::to_value(&status).unwrap(),
            serde_json::json!({
                "prepared": false,
                "stateDirectory": null,
                "directoryOccupied": false,
                "setupAvailable": false,
                "dictionaryOutdated": false,
                "registration": null,
                "notes": [],
            })
        );
    }

    #[test]
    fn linux_setup_status_lets_setup_continue_over_the_installer_anonymous_account() {
        let root = scratch("anonymous");
        let directory = root.join("msime-client");
        let options = directory.join("runtime-options.json");
        let program = Path::new("/usr/bin/msime-linux-setup");
        let mode = |path: &Path, mode| {
            std::fs::set_permissions(path, std::fs::Permissions::from_mode(mode)).unwrap()
        };
        std::fs::create_dir_all(&directory).unwrap();
        mode(&directory, 0o700);
        for name in ANONYMOUS_ACCOUNT_FILES {
            std::fs::write(directory.join(name), "{}").unwrap();
            mode(&directory.join(name), 0o600);
        }
        let status = status_for(Some(&options), Some(program));
        assert!(!status.prepared && !status.directory_occupied);

        // `msime-linux-prepare` 拒绝其他用户可读的状态，页面也不能在这种目录上提供配置。
        mode(&directory.join("anonymous-session.json"), 0o644);
        assert!(status_for(Some(&options), Some(program)).directory_occupied);
        mode(&directory.join("anonymous-session.json"), 0o600);
        mode(&directory, 0o755);
        assert!(status_for(Some(&options), Some(program)).directory_occupied);
        mode(&directory, 0o700);

        std::fs::write(directory.join("preferences.json"), "{}").unwrap();
        assert!(status_for(Some(&options), Some(program)).directory_occupied);
        std::fs::remove_file(directory.join("preferences.json")).unwrap();

        std::fs::create_dir(directory.join("anonymous-session.json.d")).unwrap();
        assert!(status_for(Some(&options), Some(program)).directory_occupied);
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn linux_setup_status_does_not_treat_a_symlinked_locator_as_prepared() {
        use std::os::unix::fs::symlink;

        let root = scratch("symlink-status");
        let options = root.join("msime-client/runtime-options.json");
        std::fs::create_dir_all(options.parent().unwrap()).unwrap();
        let outside = root.join("outside.json");
        std::fs::write(&outside, b"{}").unwrap();
        symlink(&outside, &options).unwrap();

        let status = status_for(Some(&options), None);
        assert!(!status.prepared);
        assert!(status.directory_occupied);
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn linux_setup_config_home_follows_xdg_and_ignores_relative_values() {
        let xdg = OsStr::new("/xdg");
        let home = OsStr::new("/home/user");
        assert_eq!(
            config_home(Some(xdg), Some(home)),
            Some(PathBuf::from("/xdg"))
        );
        assert_eq!(
            config_home(Some(OsStr::new("relative")), Some(home)),
            Some(PathBuf::from("/home/user/.config"))
        );
        assert_eq!(config_home(None, Some(OsStr::new("relative"))), None);
    }

    #[test]
    fn linux_setup_report_lines_are_recognised_only_in_their_exact_shape() {
        assert_eq!(
            report_line(&line("msime-setup-stage: \"prepare\"", false)),
            ReportLine::Stage("prepare")
        );
        assert_eq!(
            report_line(&line(
                "msime-setup-result: {\"host\": \"fcitx5\", \"registered\": true}",
                false
            )),
            ReportLine::Result(LinuxSetupRegistration {
                host: Some("fcitx5".into()),
                registered: true,
            })
        );
        assert_eq!(
            report_line(&line(
                "msime-setup-result: {\"host\": null, \"registered\": false}",
                false
            )),
            ReportLine::Result(LinuxSetupRegistration {
                host: None,
                registered: false,
            })
        );
        assert_eq!(
            report_line(&line(
                "msime-setup-note: \"提示：当前是 GNOME 的 Wayland 会话\"",
                false
            )),
            ReportLine::Note("提示：当前是 GNOME 的 Wayland 会话".into())
        );
        // 未知阶段、未知框架、空提示、不是字符串的提示、stderr 上的同样文字和普通输出都照常显示给用户。
        for (text, error) in [
            ("msime-setup-note: \"  \"", false),
            ("msime-setup-note: [\"提示\"]", false),
            ("msime-setup-note: \"提示\"", true),
            ("msime-setup-stage: \"format-disk\"", false),
            (
                "msime-setup-result: {\"host\": \"kime\", \"registered\": true}",
                false,
            ),
            ("msime-setup-result: not json", false),
            ("msime-setup-stage: \"prepare\"", true),
            ("词库已校验：/usr/share/msime-client/resources", false),
        ] {
            assert_eq!(
                report_line(&line(text, error)),
                ReportLine::Output,
                "{text}"
            );
        }
    }

    #[test]
    fn linux_setup_reports_through_the_environment_and_keeps_report_lines_out_of_the_log() {
        let (program, arguments) = shell(
            "echo \"report=$MSIME_LINUX_SETUP_REPORT\"; echo 'msime-setup-stage: \"verify\"'",
            &[],
        );
        let lines = Mutex::new(Vec::new());
        run_setup(&program, &arguments, Duration::from_secs(10), |line| {
            lines
                .lock()
                .unwrap()
                .push(report_line(&line) == ReportLine::Output);
        })
        .unwrap();
        let mut lines = lines.into_inner().unwrap();
        lines.sort();
        assert_eq!(lines, [false, true]);
    }

    #[test]
    fn linux_setup_reporting_streams_stages_and_output_and_keeps_the_result() {
        let (program, arguments) = shell(
            r#"
            echo 'msime-setup-stage: "verify"'
            echo '词库已校验'
            echo 'msime-setup-note: "提示：托盘"'
            echo 'msime-setup-result: {"host": "ibus", "registered": true}'
            echo 'warning' >&2
            "#,
            &[],
        );
        let running = AtomicBool::new(false);
        let stages = Mutex::new(Vec::new());
        let output = Mutex::new(Vec::new());
        let report = run_reporting(
            &running,
            &program,
            &arguments,
            &|stage| stages.lock().unwrap().push(stage),
            &|line| output.lock().unwrap().push((line.text, line.error)),
        )
        .unwrap();
        assert!(!running.load(Ordering::Acquire));
        assert_eq!(stages.into_inner().unwrap(), ["verify"]);
        let mut output = output.into_inner().unwrap();
        output.sort();
        assert_eq!(
            output,
            [
                ("warning".to_owned(), true),
                ("词库已校验".to_owned(), false)
            ]
        );
        assert_eq!(report.notes, ["提示：托盘"]);
        assert_eq!(
            report.registration,
            Some(LinuxSetupRegistration {
                host: Some("ibus".into()),
                registered: true
            })
        );
    }

    #[test]
    fn linux_setup_only_one_run_at_a_time_and_a_failure_frees_the_flag() {
        let running = AtomicBool::new(true);
        let (program, arguments) = shell("true", &[]);
        let refused = run_reporting(&running, &program, &arguments, &|_| {}, &|_| {});
        assert_eq!(refused.unwrap_err().code, "setup_running");
        assert!(
            running.load(Ordering::Acquire),
            "a refused run leaves the other one's flag"
        );
        let running = AtomicBool::new(false);
        let (failing, failing_arguments) = shell("exit 3", &[]);
        let failed = run_reporting(&running, &failing, &failing_arguments, &|_| {}, &|_| {});
        assert_eq!(failed.unwrap_err().code, "setup_failed");
        assert!(!running.load(Ordering::Acquire));
    }

    #[test]
    fn linux_setup_dictionary_outdated_follows_the_guide_marker_once_prepared() {
        let root = scratch("outdated");
        let markers = dictionary_outdated_markers(
            "msime-client",
            Some(root.join("runtime").as_os_str()),
            None,
            Some(root.join("home").as_os_str()),
        );
        assert_eq!(
            markers,
            [
                root.join("runtime/msime-client/dictionary-outdated"),
                root.join("home/.cache/msime-client/dictionary-outdated"),
            ]
        );
        // 引导脚本按版本改写成写到该版本自己的目录（edition_linux.py 的 CLIENT_DIRECTORY 规则），这里读的是同一个；并排安装的两个版本各看各的标记，更新成功后也只删自己的那个。
        let mut edition_markers: Vec<PathBuf> = Edition::all()
            .iter()
            .filter_map(|edition| edition.linux())
            .flat_map(|linux| {
                dictionary_outdated_markers(
                    &linux.client_directory,
                    Some(root.join("runtime").as_os_str()),
                    None,
                    None,
                )
            })
            .collect();
        let count = edition_markers.len();
        assert!(count > 1);
        assert!(edition_markers
            .iter()
            .all(|marker| marker.ends_with("dictionary-outdated")));
        edition_markers.sort();
        edition_markers.dedup();
        assert_eq!(edition_markers.len(), count);
        // 相对路径不算数，与引导脚本一致。
        assert!(dictionary_outdated_markers(
            "msime-client",
            Some(OsStr::new("relative")),
            Some(OsStr::new("relative")),
            None
        )
        .is_empty());
        let options = root.join("config/msime-client/runtime-options.json");
        std::fs::create_dir_all(options.parent().unwrap()).unwrap();
        std::fs::write(&options, "{}").unwrap();
        let prepared = status_for(Some(&options), None);
        assert!(!with_dictionary_outdated(prepared.clone(), &markers).dictionary_outdated);
        std::fs::create_dir_all(markers[1].parent().unwrap()).unwrap();
        std::fs::write(&markers[1], "").unwrap();
        assert!(with_dictionary_outdated(prepared, &markers).dictionary_outdated);
        // 还没配置时首次配置本来就会备齐当前版本的词库，不提示更新。
        let missing = status_for(Some(&root.join("missing/runtime-options.json")), None);
        assert!(!with_dictionary_outdated(missing, &markers).dictionary_outdated);
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn linux_setup_dictionary_update_runs_the_same_update_as_the_terminal_command() {
        assert_eq!(
            update_arguments(Path::new("/home/user/.config/msime-client")),
            [
                "--state",
                "/home/user/.config/msime-client",
                "--update",
                "--download"
            ]
        );
    }

    #[test]
    fn linux_setup_download_is_only_requested_when_the_user_allowed_it() {
        let state = Path::new("/home/user/.config/msime-client");
        assert_eq!(
            setup_arguments(state, false, false),
            ["--state", "/home/user/.config/msime-client"]
        );
        assert_eq!(
            setup_arguments(state, true, false),
            ["--state", "/home/user/.config/msime-client", "--download"]
        );
    }

    #[test]
    fn linux_setup_cloud_candidates_are_only_requested_when_the_user_allowed_them() {
        let state = Path::new("/home/user/.config/msime-client");
        assert_eq!(
            setup_arguments(state, false, true),
            [
                "--state",
                "/home/user/.config/msime-client",
                "--cloud-candidates"
            ]
        );
    }

    #[test]
    fn linux_setup_long_lines_are_cut_and_line_endings_removed() {
        let long = "x".repeat(MAX_LINE_BYTES + 10);
        let input = format!("first\r\n{long}\nlast");
        let mut lines = Vec::new();
        read_lines(input.as_bytes(), |line| lines.push(line));
        assert_eq!(lines.len(), 4);
        assert_eq!(lines[0], "first");
        assert_eq!(lines[1].len(), MAX_LINE_BYTES);
        assert_eq!(lines[2], "x".repeat(10));
        assert_eq!(lines[3], "last");
    }

    #[test]
    fn linux_setup_output_is_streamed_with_its_channel_and_failure_is_reported() {
        let arguments = setup_arguments(Path::new("/state"), false, true);
        let (program, streaming) = shell("echo \"state $2\"; echo problem >&2", &arguments);
        let lines = Mutex::new(Vec::new());
        run_setup(&program, &streaming, Duration::from_secs(10), |line| {
            lines.lock().unwrap().push((line.text, line.error));
        })
        .unwrap();
        let mut lines = lines.into_inner().unwrap();
        lines.sort();
        assert_eq!(
            lines,
            [
                ("problem".to_string(), true),
                ("state /state".to_string(), false)
            ]
        );
        let (failing, failing_arguments) = shell("exit 1", &arguments);
        assert_eq!(
            run_setup(
                &failing,
                &failing_arguments,
                Duration::from_secs(10),
                |_| {}
            ),
            Err(LinuxSetupError::new("setup_failed"))
        );
        let (hanging, hanging_arguments) = shell("exec sleep 30", &arguments);
        assert_eq!(
            run_setup(
                &hanging,
                &hanging_arguments,
                Duration::from_millis(200),
                |_| {}
            ),
            Err(LinuxSetupError::new("setup_timeout"))
        );
    }

    #[test]
    fn linux_setup_lines_arrive_while_the_script_still_runs() {
        // The second line is printed only after the first one was seen, so a runner that buffered until exit would time out.
        let root = scratch("streaming");
        let seen = root.join("seen");
        let (program, arguments) = shell(
            "echo first; i=0; while [ ! -e \"$1\" ] && [ $i -lt 100 ]; do sleep 0.05; i=$((i+1)); done; [ -e \"$1\" ] && echo second",
            &[seen.clone().into_os_string()],
        );
        let lines = Mutex::new(Vec::new());
        run_setup(&program, &arguments, Duration::from_secs(10), |line| {
            if line.text == "first" {
                std::fs::write(&seen, b"").unwrap();
            }
            lines.lock().unwrap().push(line.text);
        })
        .unwrap();
        assert_eq!(lines.into_inner().unwrap(), ["first", "second"]);
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn linux_setup_a_background_child_cannot_hold_the_setup_output_open() {
        let (program, arguments) = shell("sleep 3 &", &[]);
        let started = Instant::now();

        assert_eq!(
            run_setup(&program, &arguments, Duration::from_secs(1), |_| {}),
            Ok(())
        );
        assert!(started.elapsed() < Duration::from_secs(2));
    }

    #[test]
    fn linux_setup_restart_prefers_the_running_framework() {
        let (program, arguments) = input_method_restart_command(true, "msime");
        assert_eq!(program, "gdbus");
        assert_eq!(arguments.last().map(String::as_str), Some("'msime'"));
        assert!(arguments
            .iter()
            .any(|argument| argument == "org.fcitx.Fcitx.Controller1.ReloadAddonConfig"));
        assert_eq!(
            input_method_restart_command(false, "msime"),
            ("ibus", vec!["restart".to_owned()])
        );
    }

    #[test]
    fn linux_setup_launch_and_read_text_report_how_the_command_ended() {
        assert!(launch(
            "/bin/sh",
            &["-c", "exit 0"],
            Duration::from_millis(300)
        ));
        assert!(!launch(
            "/bin/sh",
            &["-c", "exit 1"],
            Duration::from_millis(300)
        ));
        assert!(launch(
            "/bin/sh",
            &["-c", "sleep 1"],
            Duration::from_millis(100)
        ));
        assert!(!launch(
            "/nonexistent/msime-tool",
            &[],
            Duration::from_millis(100)
        ));
        assert_eq!(
            read_text(
                "/bin/sh",
                &["-c", "echo gnome-control-center 46.0"],
                256,
                Duration::from_secs(3)
            ),
            Some("gnome-control-center 46.0\n".to_owned())
        );
        assert_eq!(
            read_text("/bin/sh", &["-c", "exit 2"], 256, Duration::from_secs(3)),
            None
        );
        assert_eq!(
            read_text(
                "/bin/sh",
                &["-c", "head -c 600 /dev/zero | tr '\\0' x"],
                256,
                Duration::from_secs(3)
            ),
            None
        );
        assert!(run_status(
            "/bin/sh",
            &["-c", "exit 0"],
            Duration::from_secs(3)
        ));
        assert!(!run_status(
            "/bin/sh",
            &["-c", "sleep 5"],
            Duration::from_millis(200)
        ));
    }
}
