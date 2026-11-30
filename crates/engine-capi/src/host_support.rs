//! ABI 1.2 G8 子集：设置端的双拼方案表与进程级词库访问租约。

use std::ffi::c_char;
use std::path::PathBuf;
use std::time::{Duration, Instant};

use msime_engine::DictionaryAccess;
use msime_engine_runtime::host_support::shuangpin::{
    builtin_shuangpin_custom_profile, custom_shuangpin_profile_problem,
};
use msime_engine_runtime::prefs::types::{ShuangpinCustomProfile, ShuangpinProfile};
use serde::Deserialize;

use crate::abi::{guard, input_str, msime_engine_lease, write_owned, Failure, Outcome};
use crate::{
    MSIME_ENGINE_BUSY, MSIME_ENGINE_FAILED, MSIME_ENGINE_LEASE_MAINTENANCE,
    MSIME_ENGINE_LEASE_SESSION, MSIME_ENGINE_LEASE_SESSION_READ_ONLY, MSIME_ENGINE_STORAGE,
    MSIME_ENGINE_UNSUPPORTED,
};

const MAX_LEASE_REQUEST_BYTES: usize = 1024 * 1024;

#[derive(Deserialize)]
struct Operation {
    op: String,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct BuiltinTableRequest {
    op: String,
    name: ShuangpinProfile,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct CustomCheckRequest {
    op: String,
    profile: ShuangpinCustomProfile,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct LeasePaths {
    user_data: PathBuf,
    dictionaries: PathBuf,
}

/// 不接受 NULL 的 JSON 对象原文；保留重复字段供 typed serde 按原有规则判定。
unsafe fn request<'a>(request: *const c_char, len: usize) -> Outcome<&'a str> {
    if request.is_null() {
        return Err(Failure::null("request"));
    }
    // SAFETY: 调用方保证 request 的可读范围。
    let text = unsafe { input_str(request, len, "request") }?;
    // serde 的结构体也能接收序列；这里只接受契约规定的对象，完整 JSON 仍由 serde 解析。
    if !text.trim_start().starts_with('{') {
        return Err(Failure::invalid("host support request must be an object"));
    }
    Ok(text)
}

/// ABI 1.2 起。`builtin_table {name}` 返回内置双拼表（`custom` 为 null），`custom_check {profile}` 返回第一个结构化问题（可用为 null）。其余 op 返回 UNSUPPORTED。请求顶层拒绝多余字段，结构字段重复按 serde 拒绝，表内单位重复按 BTreeMap 末值语义处理；JSON 值与设置宿主相同，输出用 `msime_engine_string_free` 释放。
///
/// # Safety
/// request 指向 len 个可读字节；json 可写一个指针。失败时不改输出。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_shuangpin_tables(
    request_json: *const c_char,
    len: usize,
    json: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        // SAFETY: 调用方保证请求缓冲区的可读范围。
        let request = unsafe { request(request_json, len) }?;
        let operation: Operation =
            serde_json::from_str(request).map_err(|error| Failure::invalid(error.to_string()))?;
        let value = match operation.op.as_str() {
            "builtin_table" => {
                let request: BuiltinTableRequest = serde_json::from_str(request)
                    .map_err(|error| Failure::invalid(error.to_string()))?;
                debug_assert_eq!(request.op, "builtin_table");
                serde_json::to_value(builtin_shuangpin_custom_profile(request.name))
            }
            "custom_check" => {
                let request: CustomCheckRequest = serde_json::from_str(request)
                    .map_err(|error| Failure::invalid(error.to_string()))?;
                debug_assert_eq!(request.op, "custom_check");
                serde_json::to_value(custom_shuangpin_profile_problem(&request.profile))
            }
            _ => {
                return Err(Failure::new(
                    MSIME_ENGINE_UNSUPPORTED,
                    "unsupported shuangpin operation",
                ))
            }
        }
        .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        // 设置宿主先投影为 Value 再构造信封；相同投影也保留对象键的字节顺序。
        let json_value = serde_json::to_string(&value)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        // SAFETY: 上面核对过输出非空，调用方保证可写。
        unsafe { write_owned(json, json_value) };
        Ok(())
    })
}

fn try_lease(paths: &LeasePaths, mode: u32) -> Outcome<Option<DictionaryAccess>> {
    let result = match mode {
        MSIME_ENGINE_LEASE_SESSION => {
            DictionaryAccess::try_session(&paths.user_data, &paths.dictionaries)
        }
        MSIME_ENGINE_LEASE_SESSION_READ_ONLY => {
            DictionaryAccess::try_session_read_only(&paths.user_data, &paths.dictionaries)
        }
        MSIME_ENGINE_LEASE_MAINTENANCE => {
            DictionaryAccess::try_maintenance(&paths.user_data, &paths.dictionaries)
        }
        _ => return Err(Failure::invalid("unknown dictionary lease mode")),
    };
    result.map_err(|error| Failure::new(MSIME_ENGINE_STORAGE, error.to_string()))
}

/// ABI 1.2 起。按 `{user_data, dictionaries}` 的两个绝对目录取引擎的词库访问租约。SESSION/SESSION_READ_ONLY 为共享，MAINTENANCE 为独占；0 毫秒只试一次，忙时至多等 timeout_ms，之后返回 BUSY。只读模式只打开已存在的锁文件，不创建目录或锁文件。锁文件由引擎维护，释放时不删除。
///
/// 租约不绑定创建线程，任意线程均可释放。路径非绝对、模式/JSON 不合法为 INVALID_ARGUMENT，引擎返回的文件系统失败为 STORAGE，NULL 输入/输出为 NULL，panic 为 PANIC；失败时不改输出。
///
/// # Safety
/// paths_json 指向 len 个可读字节；lease 可写一个指针。成功交回的句柄只释放一次，不得在释放后继续使用。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_lease_acquire(
    paths_json: *const c_char,
    len: usize,
    mode: u32,
    timeout_ms: u32,
    lease: *mut *mut msime_engine_lease,
) -> i32 {
    guard(|| {
        if lease.is_null() {
            return Err(Failure::null("lease"));
        }
        if paths_json.is_null() {
            return Err(Failure::null("request"));
        }
        if len > MAX_LEASE_REQUEST_BYTES {
            return Err(Failure::invalid("host support request is too large"));
        }
        // SAFETY: 调用方保证请求缓冲区可读。
        let paths: LeasePaths = serde_json::from_str(unsafe { request(paths_json, len) }?)
            .map_err(|error| Failure::invalid(error.to_string()))?;
        if !paths.user_data.is_absolute() || !paths.dictionaries.is_absolute() {
            return Err(Failure::invalid("absolute dictionary paths required"));
        }
        let start = Instant::now();
        let budget = Duration::from_millis(u64::from(timeout_ms));
        let mut access = try_lease(&paths, mode)?;
        while access.is_none() {
            let remaining = budget.saturating_sub(start.elapsed());
            if remaining.is_zero() {
                return Err(Failure::new(MSIME_ENGINE_BUSY, "dictionary lease is busy"));
            }
            std::thread::sleep(remaining.min(Duration::from_millis(10)));
            if start.elapsed() >= budget {
                return Err(Failure::new(MSIME_ENGINE_BUSY, "dictionary lease is busy"));
            }
            access = try_lease(&paths, mode)?;
        }
        let owned = Box::new(access.expect("已经取得词库访问租约"));
        // SAFETY: 上面核对过非空，调用方保证输出可写；不透明句柄独占持有守卫。
        unsafe { lease.write(Box::into_raw(owned).cast()) };
        Ok(())
    })
}

/// 释放进程级词库访问租约，任意线程可调用；NULL 返回 NULL。释放后句柄失效，锁文件仍保留。
///
/// # Safety
/// lease 是本库 acquire 成功交回且尚未释放的句柄，调用期间没有别的线程释放同一份句柄。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_lease_release(lease: *mut msime_engine_lease) -> i32 {
    guard(|| {
        if lease.is_null() {
            return Err(Failure::null("lease"));
        }
        // SAFETY: 调用方交回 Box::into_raw 产生的唯一句柄，DictionaryAccess 没有线程绑定状态。
        drop(unsafe { Box::from_raw(lease.cast::<DictionaryAccess>()) });
        Ok(())
    })
}
