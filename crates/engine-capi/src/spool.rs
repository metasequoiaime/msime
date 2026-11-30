//! ABI 1.2 G6：事件 spool `msime_engine_spool_open`、`_record`、`_flush`，由工作包 P1C-30 实现。
//!
//! 三个都是进程级函数：没有句柄，可以在任何线程上调用。段文件、总量上限、写线程和遥测同意的规则全在 msime-engine-runtime 的 `spool` 里（格式见 `shared/contracts/event-spool/v1/README.md`），这里只做 C 边界：指针与长度、配置 JSON、种类号、状态码，以及配置里的 `statistics` 开关。

use std::ffi::c_char;
use std::io;
use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Mutex;

use msime_engine_runtime::spool::{self, Kind, RecordError, SpoolConfig, MAX_LINE_BYTES};
use serde::Deserialize;
use serde_json::Value;

use crate::abi::{guard, input_str, Failure, Outcome};
use crate::{
    MSIME_ENGINE_FAILED, MSIME_ENGINE_INVALID_ARGUMENT, MSIME_ENGINE_STORAGE,
    MSIME_ENGINE_UNSUPPORTED,
};

/// `msime_engine_spool_open` 的配置 JSON。
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct OpenConfig {
    /// spool 目录（绝对路径），段在它下面的 `v1/` 里。
    dir: String,
    /// 读遥测同意的偏好目录（绝对路径）；没有时一行遥测都不写。
    #[serde(default)]
    preferences_dir: Option<String>,
    /// 打字统计的两种记录写不写；缺省写。
    #[serde(default)]
    statistics: Option<bool>,
}

/// 进程的 spool 写不写打字统计（配置的 `statistics`），随每次成功的 `msime_engine_spool_open` 更新。
static STATISTICS: AtomicBool = AtomicBool::new(true);

/// 让打开和更新 [`STATISTICS`] 成为一步：两个线程同时打开时，开关跟最后换上的那份配置一致。
static OPENING: Mutex<()> = Mutex::new(());

/// 统计类的种类：跟着配置的 `statistics` 走，与遥测同意无关。
fn is_statistics(kind: Kind) -> bool {
    matches!(kind, Kind::TypingSelections | Kind::TypingEfficiency)
}

/// 绝对路径参数；不是绝对路径是 `MSIME_ENGINE_INVALID_ARGUMENT`。
fn absolute(path: String, what: &str) -> Outcome<PathBuf> {
    let path = PathBuf::from(path);
    if !path.is_absolute() {
        return Err(Failure::invalid(format!("{what} must be an absolute path")));
    }
    Ok(path)
}

/// 打开 spool 失败时的状态码：路径不合法（相对路径、某一级是符号链接）是 `INVALID_ARGUMENT`，其余文件系统错误（包括开不了写线程）是 `STORAGE`。
fn open_failure(error: io::Error) -> Failure {
    let code = match error.kind() {
        io::ErrorKind::InvalidInput => MSIME_ENGINE_INVALID_ARGUMENT,
        _ => MSIME_ENGINE_STORAGE,
    };
    Failure::new(code, format!("cannot open the spool: {error}"))
}

/// 记录没有收下时的状态码，见 `msime_engine_spool_record`。
fn record_failure(error: RecordError) -> Failure {
    let code = match error {
        RecordError::Kind => MSIME_ENGINE_UNSUPPORTED,
        RecordError::Payload(_) => MSIME_ENGINE_INVALID_ARGUMENT,
        RecordError::QueueFull | RecordError::Closed | RecordError::NotOpen => MSIME_ENGINE_FAILED,
    };
    Failure::new(code, error.to_string())
}

/// 写线程没写完时的状态码：写线程不在或超时是 `FAILED`，文件系统出错是 `STORAGE`。
fn flush_failure(error: io::Error) -> Failure {
    let code = match error.kind() {
        io::ErrorKind::BrokenPipe | io::ErrorKind::TimedOut => MSIME_ENGINE_FAILED,
        _ => MSIME_ENGINE_STORAGE,
    };
    Failure::new(code, format!("cannot flush the spool: {error}"))
}

/// ABI 1.2 起。打开进程唯一的事件 spool。`config_json` 是 UTF-8 的 JSON 对象 `{dir, preferences_dir?, statistics?}`：`dir` 是 spool 目录（绝对路径），段写在 `<dir>/v1/tmp` 再改名进 `<dir>/v1/ready`，两级目录不在时建出来（Unix 上只给本用户），路径上任何一级是符号链接（受信任的系统别名除外）都拒绝；`preferences_dir` 是读遥测同意的偏好目录（绝对路径，里面的 `preferences.json`），省略或为 `null` 时一行遥测都不写；`statistics` 是打字统计的两种记录写不写，省略或为 `null` 时写。没有别的键。`ready/` 里的段合计不超过 1 MiB，写新段之前从最旧的删起，丢掉的记在下一段的第一行 `spool_dropped`。
///
/// 已经按同一份 `dir` 与 `preferences_dir` 打开时不换写线程，只更新 `statistics`；目录不同时先把旧的写完（尽力而为），再换成新的。多个进程（每个 TIP 实例）可以共用一个目录，各自的段互不混写。
///
/// 状态码：`config_json` 是 NULL 为 `MSIME_ENGINE_NULL`；不是 UTF-8 的 JSON 对象、有未知的键、取值类型不对、路径不是绝对路径或是符号链接为 `MSIME_ENGINE_INVALID_ARGUMENT`；目录建不了、开不了写线程为 `MSIME_ENGINE_STORAGE`。失败时进程原来打开的 spool 不变。
///
/// # Safety
/// `config_json` 指向 `len` 个可读字节。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_spool_open(config_json: *const c_char, len: usize) -> i32 {
    guard(|| {
        if config_json.is_null() {
            return Err(Failure::null("config_json"));
        }
        // SAFETY: 调用方的前提。
        let text = unsafe { input_str(config_json, len, "config_json") }?;
        let config: OpenConfig = serde_json::from_str(text)
            .map_err(|error| Failure::invalid(format!("config_json: {error}")))?;
        let directory = absolute(config.dir, "dir")?;
        let preferences_directory = config
            .preferences_dir
            .map(|path| absolute(path, "preferences_dir"))
            .transpose()?;
        let _opening = OPENING
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner);
        spool::open(SpoolConfig::new(directory, preferences_directory)).map_err(open_failure)?;
        STATISTICS.store(config.statistics.unwrap_or(true), Ordering::Relaxed);
        Ok(())
    })
}

/// ABI 1.2 起。经进程的 spool 记下一条：`kind` 是 `shared/contracts/event-spool/v1` 的种类号（1 `typing_selections` `{ranks}`、2 `typing_efficiency` `{commits}`、3 `telemetry_active` `{platform, version}`、4 `telemetry_crash` `{platform, version, component, message, stack}`），`json` 是它的 payload（UTF-8 的 JSON，照 `schema.json` 校验）。不碰磁盘、不等写线程：记录排进有界队列，写线程攒满一段或过两秒写出，`msime_engine_spool_flush` 立即写出。
///
/// 统计类（1、2）在配置的 `statistics` 关着时不记，照样返回 `MSIME_ENGINE_OK`。遥测类（3、4）只在写出那一段时偏好目录里 `usage_reporting` 开着并且有合法的 `usage_reporting_consent` 时写，每行带同意的代次，早于同意开始时刻的不写；没有同意时同样返回 `MSIME_ENGINE_OK`，记录在写线程上丢掉（设计 10.1 节问题 12）。
///
/// 状态码：`json` 是 NULL 为 `MSIME_ENGINE_NULL`；`kind` 不是上面四个为 `MSIME_ENGINE_UNSUPPORTED`；`json` 不是 UTF-8 的 JSON、不符合这个种类的格式或一行超过 32 KiB 为 `MSIME_ENGINE_INVALID_ARGUMENT`；进程还没有打开 spool、写线程不在，或队列满了（这条丢掉，计进下一段的 `spool_dropped`，不要重试）为 `MSIME_ENGINE_FAILED`。
///
/// # Safety
/// `json` 指向 `len` 个可读字节。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_spool_record(
    kind: u32,
    json: *const c_char,
    len: usize,
) -> i32 {
    guard(|| {
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        let known = Kind::from_code(kind).ok_or_else(|| {
            Failure::new(
                MSIME_ENGINE_UNSUPPORTED,
                format!("unknown spool kind {kind}"),
            )
        })?;
        if len > MAX_LINE_BYTES {
            return Err(Failure::invalid(format!(
                "json exceeds {MAX_LINE_BYTES} bytes"
            )));
        }
        // SAFETY: 调用方的前提。
        let text = unsafe { input_str(json, len, "json") }?;
        let payload: Value = serde_json::from_str(text)
            .map_err(|error| Failure::invalid(format!("json is not JSON: {error}")))?;
        if is_statistics(known) && !STATISTICS.load(Ordering::Relaxed) {
            return Ok(());
        }
        spool::record(kind, payload).map_err(record_failure)
    })
}

/// ABI 1.2 起。等进程的 spool 把此刻之前收下的记录都写成段（fsync 之后改名进 `<dir>/v1/ready`）再返回，最多等 5 秒；失焦、销毁会话和退出前调用。还没打开 spool 时什么都不做。
///
/// 状态码：写线程不在或 5 秒内没写完为 `MSIME_ENGINE_FAILED`；文件系统出错为 `MSIME_ENGINE_STORAGE`。
#[no_mangle]
pub extern "C" fn msime_engine_spool_flush() -> i32 {
    guard(|| spool::flush().map_err(flush_failure))
}
