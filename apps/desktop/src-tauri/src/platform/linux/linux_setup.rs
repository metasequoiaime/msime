//! First-run preparation from the settings window.
//!
//! The packaged `msime-linux-setup` script owns the whole preparation, and `msime_client_services::linux_setup` owns running it: locating the script, the status of the state directory, streaming its output line by line, the dictionary update and its readiness recheck. The NSGo settings host calls the same functions. This module only turns their callbacks into the window's events, shapes the window around the setup page and hands the settings over to a new process when the setup wrote the runtime options.
use msime_client_services::linux_setup::{
    self as setup, LinuxDictionaryDownloads, LinuxSetupError, LinuxSetupStatus,
};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;
use tauri::{AppHandle, Emitter, State};

use crate::RuntimeOptionsState;

pub const SETUP_OUTPUT_EVENT: &str = "linux-setup-output";
/// 配置进行到哪一步，驱动首次配置页的进度条；载荷是 `msime-linux-setup` 报告的阶段名。
pub const SETUP_STAGE_EVENT: &str = "linux-setup-stage";
/// 首次配置窗口的大小：与 macOS 的安装窗口一样是一个居中的小窗口，比 macOS 高一些，放得下下载和云候选两个选项。
const SETUP_WINDOW_SIZE: (f64, f64) = (500.0, 640.0);
/// 设置窗口的大小和最小尺寸，与 tauri.linux.conf.json 里 `main` 的声明一致。
const SETTINGS_WINDOW_SIZE: (f64, f64) = (1000.0, 780.0);
const SETTINGS_WINDOW_MIN_SIZE: (f64, f64) = (360.0, 540.0);
/// 主窗口是否被 `shape_setup_window` 变成了首次配置窗口；只有这时 `leave_linux_setup_window` 才把它换回设置窗口的大小，用户自己调过大小的设置窗口不受影响。
static SETUP_WINDOW_SHAPED: AtomicBool = AtomicBool::new(false);

/// Whether a setup or dictionary update of this window is running; the shared runner refuses a second one with `setup_running`.
#[derive(Default)]
pub struct LinuxSetupState(Arc<AtomicBool>);

/// The fixed locator every Linux frontend reads: `$XDG_CONFIG_HOME/msime-client/runtime-options.json`. A relative XDG value is ignored, as the specification requires.
///
/// 目录名随本安装包所属的版本（full 是 `msime-client`），与同一版本的宿主和脚本读的是同一份。
pub fn user_runtime_options() -> Option<PathBuf> {
    super::config_home(
        std::env::var_os("XDG_CONFIG_HOME").as_deref(),
        std::env::var_os("HOME").as_deref(),
    )
    .map(|directory| {
        directory
            .join(
                &msime_client_core::edition::Edition::linux_package_identity_or_full()
                    .client_directory,
            )
            .join("runtime-options.json")
    })
}

/// 首次配置或词库更新要不要用小窗口：没有准备好的配置（首次配置页），或宿主报告了词库过期（更新页）。
pub fn setup_window_pending(options: Option<&Path>) -> bool {
    setup::setup_window_pending(options)
}

/// 把主窗口变成居中的首次配置窗口，与 macOS 的 `shape_first_install_window` 相同；离开时由 `leave_linux_setup_window` 换回设置窗口的大小。Wayland 下 `center` 可能不生效，窗口仍可用。
pub fn shape_setup_window(window: &tauri::WebviewWindow) {
    let (width, height) = SETUP_WINDOW_SIZE;
    let _ = window.set_min_size(None::<tauri::LogicalSize<f64>>);
    let _ = window.set_size(tauri::LogicalSize::new(width, height));
    let _ = window.set_resizable(false);
    let _ = window.set_maximizable(false);
    let _ = window.center();
    SETUP_WINDOW_SHAPED.store(true, Ordering::Release);
}

/// 离开首次配置（或词库更新）页时把主窗口换回设置窗口的大小。返回 `true` 表示设置已交给新进程（本进程马上退出），页面不要再进入设置。
///
/// 首次配置刚写出 runtime-options.json 时，本进程的偏好、更新记录、账号会话等仍落在启动时定下的本应用数据目录，不是输入法读写的 `preferences_directory`；这时以本进程自己的参数把设置交给新进程（`hand_over_settings_process`），新进程按准备好的文件定目录、读宿主能力，用户不用自己重开设置。
#[tauri::command]
pub fn leave_linux_setup_window(window: tauri::WebviewWindow) -> Result<bool, LinuxSetupError> {
    use tauri::Manager as _;
    let args: Vec<String> = std::env::args_os()
        .map(|argument| argument.to_string_lossy().into_owned())
        .collect();
    let cwd = std::env::current_dir()
        .map(|directory| directory.to_string_lossy().into_owned())
        .unwrap_or_default();
    if crate::hand_over_settings_process(window.app_handle(), &args, &cwd) {
        return Ok(true);
    }
    if !SETUP_WINDOW_SHAPED.swap(false, Ordering::AcqRel) {
        return Ok(false);
    }
    let (width, height) = SETTINGS_WINDOW_SIZE;
    let (min_width, min_height) = SETTINGS_WINDOW_MIN_SIZE;
    let unavailable = |_| LinuxSetupError::new("setup_unavailable");
    window.set_resizable(true).map_err(unavailable)?;
    window.set_maximizable(true).map_err(unavailable)?;
    window
        .set_min_size(Some(tauri::LogicalSize::new(min_width, min_height)))
        .map_err(unavailable)?;
    window
        .set_size(tauri::LogicalSize::new(width, height))
        .map_err(unavailable)?;
    window.center().map_err(unavailable)?;
    Ok(false)
}

/// 首次配置没能自动加入 Fcitx5 输入法组时，结果卡片上的「打开 Fcitx5 配置」：启动 `fcitx5-configtool`，用户在里面把水杉输入法加入当前输入法组。
#[tauri::command]
pub async fn open_fcitx5_configtool() -> Result<(), LinuxSetupError> {
    tauri::async_runtime::spawn_blocking(setup::open_fcitx5_configtool)
        .await
        .map_err(|_| LinuxSetupError::new("configtool_unavailable"))?
}

#[tauri::command]
pub fn linux_setup_status(options: State<'_, RuntimeOptionsState>) -> LinuxSetupStatus {
    setup::setup_status(options.path.as_deref())
}

/// 复用安装脚本的只读查询，使用相同版本标识和有界进程执行器；失败保留未知。
pub fn input_method_status() -> (Option<bool>, Option<bool>) {
    setup::input_method_status()
}

/// 只打开当前框架自己的设置，不把已配置的用户再次送进首次准备流程（GNOME 上 IBus 打开 GNOME 设置的键盘面板）。
#[tauri::command]
pub async fn open_linux_input_method_settings() -> Result<(), LinuxSetupError> {
    tauri::async_runtime::spawn_blocking(setup::open_input_method_settings)
        .await
        .map_err(|_| LinuxSetupError::new("configtool_unavailable"))?
}

/// 按需读取链接，不启动实际配置；沿用脚本执行器的超时与有界输出保护。
#[tauri::command]
pub async fn linux_dictionary_downloads() -> Result<LinuxDictionaryDownloads, LinuxSetupError> {
    tauri::async_runtime::spawn_blocking(setup::dictionary_downloads)
        .await
        .map_err(|_| LinuxSetupError::new("setup_failed"))?
}

#[tauri::command]
pub async fn run_linux_setup(
    app: AppHandle,
    options: State<'_, RuntimeOptionsState>,
    running: State<'_, LinuxSetupState>,
    download: bool,
    cloud_candidates: bool,
) -> Result<LinuxSetupStatus, LinuxSetupError> {
    let options = options.path.clone();
    let running = Arc::clone(&running.0);
    tauri::async_runtime::spawn_blocking(move || {
        setup::run_first_setup(
            &running,
            options.as_deref(),
            download,
            cloud_candidates,
            &|stage| {
                let _ = app.emit(SETUP_STAGE_EVENT, stage);
            },
            &|line| {
                let _ = app.emit(SETUP_OUTPUT_EVENT, line);
            },
        )
    })
    .await
    .map_err(|_| LinuxSetupError::new("setup_failed"))?
}

/// 设置应用里的「立即更新」词库：与终端里的 `msime-linux-setup --update --download` 相同。脚本成功后用设置页判断「运行资源尚未准备好」的同一条校验（`runtime_resources_ready`）重读配置再查一次，不通过就报 `resources_not_ready`。
#[tauri::command]
pub async fn run_linux_dictionary_update(
    app: AppHandle,
    options: State<'_, RuntimeOptionsState>,
    running: State<'_, LinuxSetupState>,
) -> Result<LinuxSetupStatus, LinuxSetupError> {
    let runtime = options.inner().clone();
    let running = Arc::clone(&running.0);
    tauri::async_runtime::spawn_blocking(move || {
        setup::run_dictionary_update(
            &running,
            runtime.path.as_deref(),
            &|stage| {
                let _ = app.emit(SETUP_STAGE_EVENT, stage);
            },
            &|line| {
                let _ = app.emit(SETUP_OUTPUT_EVENT, line);
            },
            || {
                runtime
                    .snapshot()
                    .is_ok_and(|document| msime_host_api::runtime_resources_ready(&document))
            },
        )
    })
    .await
    .map_err(|_| LinuxSetupError::new("setup_failed"))?
}

#[cfg(test)]
mod tests {
    use std::ffi::OsStr;
    use std::path::PathBuf;

    #[test]
    fn config_home_follows_xdg_and_ignores_relative_values() {
        let xdg = OsStr::new("/xdg");
        let home = OsStr::new("/home/user");
        assert_eq!(
            super::super::config_home(Some(xdg), Some(home)),
            Some(PathBuf::from("/xdg"))
        );
        assert_eq!(
            super::super::config_home(Some(OsStr::new("relative")), Some(home)),
            Some(PathBuf::from("/home/user/.config"))
        );
        assert_eq!(
            super::super::config_home(None, Some(OsStr::new("relative"))),
            None
        );
    }
}
