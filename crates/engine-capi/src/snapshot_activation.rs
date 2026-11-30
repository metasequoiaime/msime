//! Engine 快照激活的同步发布边界。

use std::ffi::{c_char, c_void};

use crate::abi::{guard, input_str, msime_engine_paths, Failure};
use crate::library::{runtime_paths, scheme_set};

/// 借用 UTF-8 JSON 数组，顺序为活动代次和暂存代次；每组有 resources 和顺序为 user、cache、dictionaries 的 roots。
/// 每个 root 含 path、Unix 下还含 fd。返回 1 表示完成发布。
pub type msime_engine_snapshot_publish_callback =
    Option<unsafe extern "C" fn(user_data: *mut c_void, json: *const u8, length: usize) -> i32>;

/// ABI 1.22 起。在同一独占维护租约内复核源修订号、合并应保留的本机学习并发布暂存代次。
/// 租约忙返回 BUSY，失败时暂存代次归调用方清理。
///
/// # Safety
/// 路径结构按 struct_size 可读，expected 指向 expected_len 字节。
/// 回调只在此调用期间借用 JSON 与目录描述符，不得重入 Engine、关闭描述符或跨边界展开栈。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_snapshot_activate(
    active: *const msime_engine_paths,
    staged: *const msime_engine_paths,
    expected: *const c_char,
    expected_len: usize,
    schemes: u32,
    keep_local_learning: u8,
    publish: msime_engine_snapshot_publish_callback,
    user_data: *mut c_void,
) -> i32 {
    guard(|| {
        let publish = publish.ok_or_else(|| Failure::null("publish"))?;
        if expected_len != 64 || keep_local_learning > 1 {
            return Err(Failure::invalid("invalid snapshot activation request"));
        }
        // SAFETY: 调用方保证路径及摘要按 ABI 可读。
        let active = unsafe { runtime_paths(active) }?;
        let staged = unsafe { runtime_paths(staged) }?;
        let expected = unsafe { input_str(expected, expected_len, "expected") }?;
        if !expected
            .bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
        {
            return Err(Failure::invalid("invalid snapshot version"));
        }
        msime_engine::activate_staged_snapshot(
            &active,
            &staged,
            expected,
            scheme_set(schemes)?,
            keep_local_learning != 0,
            |roots| {
                let json = serde_json::to_vec(roots).map_err(|_| {
                    msime_engine::EngineError::failed("invalid snapshot publication directories")
                })?;
                // SAFETY: 发布回调借用 JSON，且 Engine 保有目录句柄和租约。
                if unsafe { publish(user_data, json.as_ptr(), json.len()) } == 1 {
                    Ok(())
                } else {
                    Err(msime_engine::EngineError::failed(
                        "snapshot activation failed",
                    ))
                }
            },
        )?;
        Ok(())
    })
}
