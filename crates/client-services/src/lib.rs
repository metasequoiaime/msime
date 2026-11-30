//! 客户端里对接后端服务和管理用户内容的部分：账号、社区、遥测、公告、检查更新、诊断包、自建云剪贴板中继，以及皮肤、插件、词库、生词本、常用语和打字统计。
//!
//! 这些模块要联网、要解 zip 和图片、要跑脚本插件的校验，单独成一个 crate，`msime-client-core` 就不必带上 reqwest、image、zip、wasmi 这些依赖，只要偏好和协议的宿主（输入运行时、后端引擎）编译图更小。下面用私有 `use` 把 `msime-client-base` 和 `msime-client-core` 里用到的模块和文本谓词接到本 crate 的根上，模块内部照旧写 `crate::storage::...`、`crate::preferences::...`、`crate::is_bounded_utf16`。

/// 本 crate 公开接口里出现的 `Uuid`（`SavedTouchKeyboardSkin::id`、`CustomSkinLibraryStore::import_download`、`KeyboardSkinTrialStore::finish` 等）。和 `msime_client_core::uuid` 是同一个 crate，宿主用哪一个都行，不会出现两个名义上不同的 `Uuid`。
pub use uuid;

use msime_client_base::text::{
    has_disallowed_control_with_allowed, has_disallowed_control_with_line_breaks,
    has_disallowed_control_with_options, is_ascii_digits, is_ascii_identifier_with_dots,
    is_ascii_lowercase, is_bounded_ascii_identifier, is_bounded_utf16,
};
use msime_client_base::{bounded_io, calendar, file_lock, storage, text};
use msime_client_core::{cloud, edition, endpoint, helpcode, host_surface, preferences, theme};

pub mod account;
/// 自建云剪贴板中继的客户端：自己联网，所以不在只做 sans-IO 的 `cloud` 下面。
pub mod clipboard_relay;
/// 云剪贴板的 WebDAV 后端：在本机扮演中继，读写用户网盘上的事件日志。
pub mod clipboard_webdav;
pub mod common_phrases;
pub mod community;
/// 桌面偏好监视里与 Tauri 无关的部分（剪贴板捕获、`clipboard_history_limit` 的执行），从 Tauri 的 `desktop_preferences_monitor` 下沉，Tauri 和设置宿主共用。
#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
pub mod desktop_monitor;
pub mod diagnostics;
pub mod dictionary;
/// 「我的词条」经用户的 WebDAV 网盘同步：把 `cloud::dictionary_sync` 的协议核心接到网盘上，密钥串是云剪贴板端到端加密的另一个实例。
pub mod dictionary_webdav;
/// 输入法进程里的「我的词条」网盘自动同步：个人词库文件变了、或者到了下一次该同步的时间，就在后台线程上调 `dictionary_webdav`。
pub mod dictionary_webdav_scheduler;
/// 先于登记到达的取消，流式对话和 AI 皮肤的请求登记表共用。
mod early_cancels;
/// Linux 数据目录的搬迁，从 Tauri 的 `linux_data_directory` 下沉，Tauri 和设置宿主共用。它只用 POSIX 文件接口，测试构建在 macOS 上也编译它，CI 和本机的 macOS 测试由此覆盖这份逻辑。
#[cfg(any(
    all(target_os = "linux", not(target_env = "ohos")),
    all(test, target_os = "macos")
))]
pub mod linux_data_directory;
/// Linux 的 `runtime-options.json` 与已保存偏好的同步（`sync_runtime_options`），从 Tauri 下沉，Tauri 和设置宿主共用。与 `linux_data_directory` 一样只用 POSIX 文件接口，测试构建在 macOS 上也编译它。
#[cfg(any(
    all(target_os = "linux", not(target_env = "ohos")),
    all(test, target_os = "macos")
))]
pub mod linux_runtime_options;
/// Linux 输入法框架的安装与状态，从 Tauri 的 `linux_setup` 下沉，Tauri 和设置宿主共用。与 `linux_data_directory` 一样，测试构建在 macOS 上也编译它。
#[cfg(any(
    all(target_os = "linux", not(target_env = "ohos")),
    all(test, target_os = "macos")
))]
pub mod linux_setup;
pub mod notices;
pub mod plugins;
pub mod proxy;
pub mod skin;
pub mod telemetry;
pub mod typing_statistics;
pub mod update_check;
pub mod vocabulary;
