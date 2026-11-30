//! ABI 1.18：只经 owner 的同步回调发布停用类别，不在引擎内读写诊断文件。

use crate::abi::Failure;
use crate::input::with_input_safe_point;
use crate::*;
use std::ffi::{c_char, c_void};

/// 收到按 (id,hash) 排序的 JSON 数组，每项只有 `id`、`hash`、`disabled`；仅回调期间有效。返回 OK 表示发布成功，其他值保留待发布状态，不记录回调错误文本。
pub type msime_engine_script_health_write =
    Option<unsafe extern "C" fn(context: *mut c_void, records: *const c_char, len: usize) -> i32>;

/// ABI 1.18 起。首次运行时报告旧健康文件是否存在（0 或 1）；存在则下一次显式发布清除上一进程的旧记录。不访问文件，不立即调用写回；未挂 owner 计划、未选择生命周期或脚本开关关闭时不接管。
///
/// # Safety
/// `input` 是当前线程持有的有效输入句柄。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_scripts_health_adopt(
    input: *mut msime_engine_input,
    existing: u32,
) -> i32 {
    with_input_safe_point(input, |state| {
        #[cfg(all(
            feature = "scripts",
            any(
                target_os = "macos",
                target_os = "windows",
                all(target_os = "linux", not(target_env = "ohos"))
            )
        ))]
        {
            if existing > 1 {
                return Err(Failure::invalid("existing must be 0 or 1"));
            }
            if let Some(bindings) = &state.scripts {
                bindings.adopt_health(&state.session, existing != 0);
            }
            Ok(())
        }
        #[cfg(not(all(
            feature = "scripts",
            any(
                target_os = "macos",
                target_os = "windows",
                all(target_os = "linux", not(target_env = "ohos"))
            )
        )))]
        {
            let _ = (state, existing);
            Err(Failure::new(
                MSIME_ENGINE_UNSUPPORTED,
                "script interpreter is unavailable",
            ))
        }
    })
}

/// ABI 1.18 起。在失焦、显式重载或关闭前的安全点发布停用记录；没有变化不回调。只含四类停用，不含失败次数、具体原因或文本。写失败或同域仍在发布时返回 STORAGE，下次重试；回调期间的新变化保留，同一配置域的并发发布不覆盖在途快照。未挂 owner 计划、未选择生命周期或从未启用和接管时不发布；已接管的待发布变化关闭开关后仍写回。此调用不释放句柄，关闭写回失败后也可重试。
///
/// # Safety
/// `input` 有效；非空 `write` 和 `context` 仅在本次同步调用期间有效，回调不得展开，不能重入同一会话。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_scripts_health_flush(
    input: *mut msime_engine_input,
    write: msime_engine_script_health_write,
    context: *mut c_void,
) -> i32 {
    with_input_safe_point(input, |state| {
        #[cfg(all(
            feature = "scripts",
            any(
                target_os = "macos",
                target_os = "windows",
                all(target_os = "linux", not(target_env = "ohos"))
            )
        ))]
        {
            publish_health(state, write, context)
        }
        #[cfg(not(all(
            feature = "scripts",
            any(
                target_os = "macos",
                target_os = "windows",
                all(target_os = "linux", not(target_env = "ohos"))
            )
        )))]
        {
            let _ = (state, write, context);
            Err(Failure::new(
                MSIME_ENGINE_UNSUPPORTED,
                "script interpreter is unavailable",
            ))
        }
    })
}

#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
fn publish_health(
    state: &crate::input::InputState,
    write: msime_engine_script_health_write,
    context: *mut c_void,
) -> crate::abi::Outcome {
    let write = write.ok_or_else(|| Failure::null("write"))?;
    let saved = state.script_callbacks(|| {
        state.scripts.as_ref().is_none_or(|bindings| {
            bindings.flush_health(&state.session, |bytes| {
                // SAFETY: 数组在同步回调期间有效；上下文和禁止展开由调用方保证。
                unsafe { write(context, bytes.as_ptr().cast(), bytes.len()) == MSIME_ENGINE_OK }
            })
        })
    });
    if saved {
        Ok(())
    } else {
        Err(Failure::new(
            MSIME_ENGINE_STORAGE,
            "script health publication failed or still in progress; retry at a safe point",
        ))
    }
}

/// ABI 1.18 起。只执行一次 destroy，写回存储并发布其间产生的停用记录，全部成功后才释放 owner 句柄。任一写回失败返回 STORAGE，保留已关闭的句柄；仅可重试本函数或显式安全点写回，不能重新输入，也不能改用旧 free 丢弃诊断。
///
/// # Safety
/// `input` 为空或属于当前线程；非空 `write` 及上下文仅在本次同步调用期间有效，回调不得展开或重入同一会话。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_free_with_script_health(
    input: *mut msime_engine_input,
    write: msime_engine_script_health_write,
    context: *mut c_void,
) -> i32 {
    #[cfg(all(
        feature = "scripts",
        any(
            target_os = "macos",
            target_os = "windows",
            all(target_os = "linux", not(target_env = "ohos"))
        )
    ))]
    {
        crate::abi::guard(|| {
            if write.is_none() {
                return Err(Failure::null("write"));
            }
            crate::input::release_with(input, |state| publish_health(state, write, context))
        })
    }
    #[cfg(not(all(
        feature = "scripts",
        any(
            target_os = "macos",
            target_os = "windows",
            all(target_os = "linux", not(target_env = "ohos"))
        )
    )))]
    {
        let _ = (write, context);
        with_input_safe_point(input, |_| {
            Err(Failure::new(
                MSIME_ENGINE_UNSUPPORTED,
                "script interpreter is unavailable",
            ))
        })
    }
}
