//! 下载更新检查选出的安装包：`msime_client_providers::update_download`。
//!
//! Part of the C ABI; see the parent module for what these shims guarantee. 下载是阻塞调用，只能放在工作线程上；校验签名、请求提权和启动安装程序由宿主做。

use super::with_bounded_bytes;
use crate::*;
use msime_client_providers::update_download::{download, Installer, UpdateDownloadError};
use msime_client_services::update_check::ReleaseUpdate;
use std::sync::atomic::{AtomicBool, Ordering};

const MAX_REQUEST_BYTES: usize = 16 * 1024;
/// 一次下载最多接受的镜像前缀个数，与资源包相同。
const MAX_SOURCES: usize = 8;

/// 本进程里正在进行的下载的取消标记。同时只允许一个：设置窗口只有一个「下载并安装」，跨进程由更新目录里的锁文件挡住。
static RUNNING: Mutex<Option<Arc<AtomicBool>>> = Mutex::new(None);

struct Running(Arc<AtomicBool>);

impl Running {
    fn register() -> Result<Self, String> {
        let mut running = RUNNING.lock().map_err(|_| "internal runtime failure")?;
        if running.is_some() {
            return Err(UpdateDownloadError::Busy.to_string());
        }
        let cancel = Arc::new(AtomicBool::new(false));
        *running = Some(cancel.clone());
        Ok(Self(cancel))
    }
}

impl Drop for Running {
    fn drop(&mut self) {
        if let Ok(mut running) = RUNNING.lock() {
            *running = None;
        }
    }
}

/// C 回调：`(context, done, total)`，字节数。
pub type UpdateDownloadProgress = unsafe extern "C" fn(*mut std::ffi::c_void, u64, u64);

/// 下载并校验一个更新安装包，返回 `{path}`（绝对路径，`<directory>/installers/<installer_name>`）。阻塞到结束：只能在工作线程上调用。
///
/// 请求为 `{directory, update, sources?}`：`directory` 是宿主更新目录的绝对路径；`update` 原样取自 `msime_client_update_check`、`msime_client_update_pending` 或后台检查的结果；`sources` 是用户填的镜像前缀，最多 8 个，排在项目镜像之前。`update` 里缺安装包名、字节数或 SHA-256 时返回 "update_download_invalid"，不做没有摘要可核对的下载。
///
/// `progress` 可为 null，在调用线程上收到 `(context, done, total)`；登记之后、联网之前先报一次 0，回调可以重入 `msime_client_update_download_cancel`。中断或取消后没下完的部分留在更新目录里，下次续传；已经下好同一个文件时只核对摘要，不联网。
///
/// 错误为 "update_download_busy"、"update_download_cancelled"、"update_download_network"、"update_download_integrity"、"update_download_storage"、"update_download_invalid"，或请求本身不合法时的 "invalid request …"。
///
/// # Safety
/// `request` 指向 `length` 个可读的 UTF-8 JSON 字节，传入空指针会被拒绝。`progress` 在调用期间保持有效，不得展开栈。
#[no_mangle]
pub unsafe extern "C" fn msime_client_update_download(
    request: *const u8,
    length: usize,
    progress: Option<UpdateDownloadProgress>,
    context: *mut std::ffi::c_void,
) -> *mut c_char {
    response(|| {
        #[derive(Deserialize)]
        #[serde(deny_unknown_fields)]
        struct DownloadRequest {
            directory: String,
            update: ReleaseUpdate,
            #[serde(default)]
            sources: Vec<String>,
        }
        // SAFETY: 由文档写明的调用方契约保证。
        let request: DownloadRequest = unsafe {
            with_bounded_bytes(
                request,
                length,
                MAX_REQUEST_BYTES,
                "invalid request buffer",
                |bytes| {
                    serde_json::from_slice(bytes).map_err(|_| "invalid request document".to_owned())
                },
            )?
        };
        let directory = Path::new(&request.directory);
        if !msime_client_core::is_bounded_text(&request.directory, 4096)
            || !directory.is_absolute()
            || request.sources.len() > MAX_SOURCES
        {
            return Err("invalid request document".into());
        }
        let update = request.update;
        let (Some(name), Some(size), Some(sha256)) = (
            update.installer_name,
            update.installer_size,
            update.installer_sha256,
        ) else {
            return Err(UpdateDownloadError::Invalid.to_string());
        };
        let installer = Installer {
            release_url: update.release_url,
            name,
            size,
            sha256,
        };
        let sources: Vec<&str> = request.sources.iter().map(String::as_str).collect();
        let running = Running::register()?;
        let mut report = |done: u64| {
            if let Some(callback) = progress {
                // SAFETY: 调用方保证回调在本次调用期间有效且不展开栈。
                unsafe { callback(context, done, size) };
            }
        };
        report(0);
        if running.0.load(Ordering::Relaxed) {
            return Err(UpdateDownloadError::Cancelled.to_string());
        }
        let path = download(directory, &installer, &sources, &mut report, &running.0)
            .map_err(|error| error.to_string())?;
        Ok(json!({ "path": path.to_string_lossy() }))
    })
}

/// 让本进程里正在进行的更新下载尽快停下，下载调用随后返回 "update_download_cancelled"。可以在任何线程调用，立即返回；没有在下载时什么也不发生。
#[no_mangle]
pub extern "C" fn msime_client_update_download_cancel() {
    if let Ok(running) = RUNNING.lock() {
        if let Some(cancel) = running.as_ref() {
            cancel.store(true, Ordering::Relaxed);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::tests::read;

    fn request(directory: &Path, change: impl Fn(&mut Value)) -> Vec<u8> {
        let mut request = json!({
            "directory": directory,
            "update": {
                "version": {"display": "9.9.9", "parts": [9, 9, 9]},
                "release_url": "https://github.com/metasequoiaime/msime/releases/tag/windows-v9.9.9",
                "installer_name": "MetasequoiaIME-Full_Setup_v9.9.9.exe",
                "installer_sha256": "a".repeat(64),
                "installer_size": 1024,
                "signed": null,
                "channel": "stable",
                "build_run": 42,
            },
        });
        change(&mut request);
        request.to_string().into_bytes()
    }

    fn call(bytes: &[u8], progress: Option<UpdateDownloadProgress>) -> Value {
        read(unsafe {
            msime_client_update_download(
                bytes.as_ptr(),
                bytes.len(),
                progress,
                std::ptr::null_mut(),
            )
        })
    }

    /// 登记之后、联网之前的第一次进度回调里取消，整次调用不碰网络也不留文件。
    unsafe extern "C" fn cancel_at_once(_: *mut std::ffi::c_void, done: u64, total: u64) {
        assert_eq!((done, total), (0, 1024));
        msime_client_update_download_cancel();
    }

    #[test]
    fn requests_are_checked_before_any_download_and_can_be_cancelled_first() {
        let temporary = tempfile::tempdir().unwrap();
        let directory = temporary.path().join("update");
        for (change, error) in [
            (
                Box::new(|it: &mut Value| it["update"]["installer_sha256"] = Value::Null)
                    as Box<dyn Fn(&mut Value)>,
                "update_download_invalid",
            ),
            (
                Box::new(|it| it["update"]["installer_size"] = Value::Null),
                "update_download_invalid",
            ),
            (
                Box::new(|it| {
                    it["update"]["release_url"] =
                        json!("https://example.test/releases/tag/windows-v9.9.9")
                }),
                "update_download_invalid",
            ),
            (
                Box::new(|it| it["directory"] = json!("relative")),
                "invalid request document",
            ),
            (
                Box::new(|it| it["sources"] = json!(vec!["https://m.test/"; 9])),
                "invalid request document",
            ),
            (
                Box::new(|it| it["url"] = json!("https://example.test/")),
                "invalid request document",
            ),
        ] {
            let answer = call(&request(&directory, change), None);
            assert_eq!(answer["ok"], false);
            assert_eq!(answer["error"], error);
        }
        let answer = call(&request(&directory, |_| {}), Some(cancel_at_once));
        assert_eq!(answer["error"], "update_download_cancelled");
        assert!(!directory.exists());
    }
}
