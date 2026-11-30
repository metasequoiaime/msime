//! ABI 1.2 的线程绑定输入句柄。会话逻辑由 `StandaloneSession` 完成，这里只校验 C 参数、转换结果和管理借用生命周期。

mod handles;
mod operations;
mod output;

#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub(crate) use handles::release_with;
#[cfg(test)]
pub(crate) use handles::test_support;
pub(crate) use handles::with_input_safe_point;
pub(crate) use handles::{with_input, InputState};
pub use operations::*;
pub(crate) use output::{finish, plain, Stamp};

use crate::abi::{guard, input_str, msime_engine_input, Failure};
use msime_engine_runtime::session::standalone::{SessionUse, StandaloneSession, HOST_JSON_LIMIT};
use std::ffi::c_char;

/// 从版本化宿主文档创建绑定当前线程的输入句柄。
///
/// # Safety
/// `host_json` 指向 `len` 个可读字节，`input` 非空时可写一个句柄指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_new(
    host_json: *const c_char,
    len: usize,
    input: *mut *mut msime_engine_input,
) -> i32 {
    guard(|| {
        if input.is_null() {
            return Err(Failure::null("input"));
        }
        // SAFETY: 已检查非空，调用方保证可写。
        unsafe { input.write(std::ptr::null_mut()) };
        if host_json.is_null() {
            return Err(Failure::null("host_json"));
        }
        if len > HOST_JSON_LIMIT {
            return Err(Failure::invalid("host_json exceeds its byte limit"));
        }
        // SAFETY: 调用方保证缓冲区长度。
        let json = unsafe { input_str(host_json, len, "host_json") }?;
        let (session, _) = StandaloneSession::open(json.as_bytes(), SessionUse::Input)
            .map_err(handles::standalone_failure)?;
        let handle = handles::register(session);
        // SAFETY: 同上。
        unsafe { input.write(handle) };
        Ok(())
    })
}

/// 从独立的宿主文档与已解析 G5 表构造 owner 句柄。初始表在 Runtime 创建前安装，首帧 generation 为 0；之后的 tables_set 仍刷新并递增代次。两个 UTF-8 缓冲独立校验：host_json 保留原字节上限，tables_json 与 live 表解码相同，不套用偏好文档总上限，必须是对象。初始表里的 typing_effect 覆盖宿主文档同名设置。
///
/// # Safety
/// 两个非空输入指针各有对应长度的可读字节；input 非空时可写一个句柄指针。失败时先清空输出，成功句柄属于调用线程。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_new_with_tables(
    host_json: *const c_char,
    len: usize,
    tables_json: *const c_char,
    tables_len: usize,
    input: *mut *mut msime_engine_input,
) -> i32 {
    guard(|| {
        if input.is_null() {
            return Err(Failure::null("input"));
        }
        // SAFETY: 输出非空，调用方保证可写。
        unsafe { input.write(std::ptr::null_mut()) };
        if host_json.is_null() {
            return Err(Failure::null("host_json"));
        }
        if len > HOST_JSON_LIMIT {
            return Err(Failure::invalid("host_json exceeds its byte limit"));
        }
        // SAFETY: 调用方保证两个缓冲各自的可读范围；tables 的空指针与空串沿用 live 解码结果。
        let (host, tables) = unsafe {
            (
                input_str(host_json, len, "host_json")?,
                input_str(tables_json, tables_len, "tables JSON")?,
            )
        };
        let tables = crate::tables::decode_tables(tables)?;
        let (session, _) =
            StandaloneSession::open_with_tables(host.as_bytes(), SessionUse::Input, tables)
                .map_err(handles::standalone_failure)?;
        let handle = handles::register(session);
        // SAFETY: 两个文档均已验证且会话已成功构造，最后才发布句柄。
        unsafe { input.write(handle) };
        Ok(())
    })
}

/// 只在创建线程释放句柄；NULL 是空操作，忙的句柄保持有效，panic 过的句柄仍可释放。首次释放先撤销落定任务并一次性发送 destroy 生命周期；脚本写回失败返回 `STORAGE`，句柄进入 closing，只允许显式 owner flush 和重试 free，普通入口返回 `STORAGE`。失败后旧存储上下文及 owner worker 必须保留，成功返回 `OK` 后才能销毁；重试不重复 destroy 或统计结算。
///
/// # Safety
/// `input` 是 NULL 或尚未释放的输入句柄。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_free(input: *mut msime_engine_input) -> i32 {
    guard(|| handles::release(input))
}

/// 当前线程立即刷新空闲句柄及 owner 脚本存储；其余线程和忙句柄只登记统计刷新，在自己的下一次调用入口处理统计，不在按键入口调用 C 存储。closing 句柄可显式重试存储写回，存储回调内重入返回 `BUSY`；最后刷新 spool 和调用线程的个人学习。
#[no_mangle]
pub extern "C" fn msime_engine_flush_all() -> i32 {
    guard(handles::flush_all)
}
