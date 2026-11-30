//! Relocation of the Linux user-data root.
//!
//! The move itself (which entries move, how the locators are rewritten, the rollback and cleanup) lives in `msime_client_services::linux_data_directory`, which the NSGo settings host calls too. This module keeps what belongs to the Tauri window: the directory picker, the selection between the pick and the move, holding the IBus and Fcitx5 hosts off the user directory through this shell's `linux_dictionary_quiesce`, restarting the input method, and closing the window that still holds the old paths.

use super::linux_dictionary_quiesce::{self, HoldError};
use crate::linux_process;
use crate::{HostActionError, RuntimeOptionsState};
use msime_client_services::linux_data_directory::{
    self as data_directory, DataDirectoryMoveResult, DataDirectoryStatus, MoveError,
};
use std::path::{Path, PathBuf};
use std::sync::Mutex;
use std::time::Duration;

/// The picker is interactive, so this only bounds a dialog that was abandoned on another workspace.
const PICKER_TIMEOUT: Duration = Duration::from_secs(600);

/// `$XDG_CONFIG_HOME/msime-client`, or `~/.config/msime-client`. A relative `XDG_CONFIG_HOME` is invalid per the base directory specification and is ignored the same way the setup script ignores it.
pub(crate) fn default_root() -> Option<PathBuf> {
    let base = super::config_home(
        std::env::var_os("XDG_CONFIG_HOME").as_deref(),
        std::env::var_os("HOME").as_deref(),
    )?;
    // 目录名随本安装包所属的版本（full 是 msime-client）。
    Some(base.join(
        &msime_client_core::edition::Edition::linux_package_identity_or_full().client_directory,
    ))
}

/// Hold both hosts off `user_data` for a move, in the terms the settings page reports: a session that would not let go is `Busy`, a user directory that cannot be leased or locked is `InvalidSource`.
fn hold_hosts_for_move(
    user_data: &Path,
    dictionaries: &Path,
) -> Result<Option<linux_dictionary_quiesce::HostsHeldOff>, MoveError> {
    linux_dictionary_quiesce::hold_hosts_off(user_data, dictionaries).map_err(|error| match error {
        HoldError::Busy => MoveError::Busy,
        HoldError::Unavailable => MoveError::InvalidSource,
    })
}

/// Ask the desktop's own dialog tool for a directory: KDE ships `kdialog`, GNOME and most others ship `zenity`. Returns `Ok(None)` when the user cancels.
fn pick_directory() -> Result<Option<PathBuf>, &'static str> {
    let kde = std::env::var("XDG_CURRENT_DESKTOP")
        .is_ok_and(|desktop| desktop.split(':').any(|name| name == "KDE"));
    let mut tools: Vec<(&str, &[&str])> = vec![
        (
            "zenity",
            &["--file-selection", "--directory", "--title=选择数据目录"],
        ),
        (
            "kdialog",
            &["--getexistingdirectory", "--title", "选择数据目录"],
        ),
    ];
    if kde {
        tools.reverse();
    }
    let (program, arguments) = tools
        .into_iter()
        .find(|(program, _)| linux_process::program_available(program))
        .ok_or("data_directory_picker_unavailable")?;
    // Both tools exit non-zero on cancel, which the bounded reader reports as no output.
    let Some(output) = linux_process::read_text(program, arguments, 4096, PICKER_TIMEOUT) else {
        return Ok(None);
    };
    let chosen = PathBuf::from(output.trim_end_matches('\n'));
    Ok(chosen.is_absolute().then_some(chosen))
}

#[derive(Default)]
pub(crate) struct DataDirectorySelectionState(Mutex<Option<PathBuf>>);

#[tauri::command]
pub(crate) fn data_directory_status(
    runtime: tauri::State<'_, RuntimeOptionsState>,
) -> Result<DataDirectoryStatus, HostActionError> {
    let unavailable = || HostActionError {
        code: "data_directory_unavailable",
    };
    let document = runtime.snapshot().map_err(|_| unavailable())?;
    let default = default_root().ok_or_else(unavailable)?;
    data_directory::data_directory_status(&document, &default)
        .map_err(|code| HostActionError { code })
}

#[tauri::command]
pub(crate) async fn pick_data_directory(
    selection: tauri::State<'_, DataDirectorySelectionState>,
) -> Result<Option<String>, HostActionError> {
    let chosen = tauri::async_runtime::spawn_blocking(pick_directory)
        .await
        .map_err(|_| HostActionError {
            code: "data_directory_unavailable",
        })?
        .map_err(|code| HostActionError { code })?;
    *selection.0.lock().map_err(|_| HostActionError {
        code: "data_directory_unavailable",
    })? = chosen.clone();
    Ok(chosen.map(|path| path.to_string_lossy().into_owned()))
}

#[tauri::command]
pub(crate) async fn move_data_directory(
    app: tauri::AppHandle,
    runtime: tauri::State<'_, RuntimeOptionsState>,
    selection: tauri::State<'_, DataDirectorySelectionState>,
) -> Result<DataDirectoryMoveResult, HostActionError> {
    let document = runtime.snapshot().map_err(|_| HostActionError {
        code: "data_directory_unavailable",
    })?;
    let target = selection
        .0
        .lock()
        .map_err(|_| HostActionError {
            code: "data_directory_unavailable",
        })?
        .take()
        .ok_or(HostActionError {
            code: "data_directory_invalid",
        })?;
    let default = default_root().ok_or(HostActionError {
        code: "data_directory_unavailable",
    })?;
    // The file this window reads; the shared move adds the fixed per-user locator every input method reads, normally the same file.
    let options = runtime.path.clone();
    let result = tauri::async_runtime::spawn_blocking(move || {
        data_directory::move_data_directory(
            &document,
            options.as_deref(),
            &target,
            &default,
            hold_hosts_for_move,
            || match crate::restart_input_method_blocking() {
                Ok(()) => true,
                Err(error) => {
                    eprintln!(
                        "msime-linux-settings: data directory moved, but restarting the input method failed ({})",
                        error.code
                    );
                    false
                }
            },
        )
    })
    .await
    .map_err(|_| HostActionError {
        code: "data_directory_move_failed",
    })?
    .map_err(|code| HostActionError { code })?;

    // The window still holds the old paths, so it closes; a failed restart leaves it up long enough to read what to do.
    let exit_delay = if result.input_method_restarted() {
        Duration::from_millis(500)
    } else {
        Duration::from_secs(5)
    };
    let exit_app = app.clone();
    std::thread::spawn(move || {
        std::thread::sleep(exit_delay);
        exit_app.exit(0);
    });
    Ok(result)
}
