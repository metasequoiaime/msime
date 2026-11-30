//! G5 脚本开关与 owner 线程的已解析插件绑定。

use crate::abi::{guard, Failure};
use crate::{msime_engine_input, msime_engine_script_storage};
use std::ffi::c_char;

#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
mod owner;
#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub(crate) use owner::Bindings;

#[cfg(not(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
)))]
mod unavailable {
    pub(crate) struct Bindings;
    impl Bindings {
        pub(crate) fn attach(
            &self,
            _: &mut msime_engine_runtime::session::standalone::StandaloneSession,
        ) {
        }
        pub(crate) fn flush(&self) -> crate::abi::Outcome {
            Ok(())
        }
    }
}
#[cfg(not(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
)))]
pub(crate) use unavailable::Bindings;

/// 原子替换 owner 的已解析脚本绑定。ABI 1.17 起每个包可带 `pending:true`，保留等待项的授权位置、声明与同哈希缓存，不把空模块提交编译；此时 module/data 必须为空。顶层可带 `grants_revision:{epoch,value}`，两字段小于 2^53；整份计划成功后才观察代次，仅更大代次恢复该配置域的熔断。输入是 `{packs:[{id,hash,module,declaration:{permissions,hooks,memory_pages?},granted,commands?,settings?,data?}]}`，`module` 和 `data` 仅接受二进制字节数组，不接受 WAT。先解析整份输入，再释放旧实例并写回旧缓冲；旧写回失败返回 STORAGE，旧句柄和旧回调上下文仍唯一有效，宿主须保留它们以显式重试。只有返回 OK 后才能销毁旧上下文。绑定不会隐式选择加入生命周期，没有桌面解释器时返回 UNSUPPORTED。
///
/// # Safety
/// 句柄有效；`packs_json` 指向 `len` 个可读字节；非空 `storage` 指向有效布局，回调和上下文持续有效直到成功替换或成功释放。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_scripts_set(
    input: *mut msime_engine_input,
    packs_json: *const c_char,
    len: usize,
    storage: *const msime_engine_script_storage,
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
        // SAFETY: 原样转交调用方保证的输入指针，owner 实现统一核对句柄和布局。
        unsafe { owner::set(input, packs_json, len, storage) }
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
        let _ = (packs_json, len, storage);
        crate::input::with_input(input, |_| {
            Err(Failure::new(
                crate::MSIME_ENGINE_UNSUPPORTED,
                "script interpreter is unavailable",
            ))
        })
    }
}

/// 原子切换进程内唯一的脚本开关，并写出切换前的值；没有桌面脚本解释器时返回 `UNSUPPORTED`。
///
/// # Safety
/// `previous` 指向一个可写的 `u32`。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_scripts_enable(enabled: u32, previous: *mut u32) -> i32 {
    guard(|| {
        if !cfg!(feature = "scripts") {
            return Err(Failure::new(
                crate::MSIME_ENGINE_UNSUPPORTED,
                "script interpreter is unavailable",
            ));
        }
        if previous.is_null() {
            return Err(Failure::null("previous"));
        }
        let old =
            msime_engine_runtime::scripts::host::swap_enabled(enabled != 0).ok_or_else(|| {
                Failure::new(
                    crate::MSIME_ENGINE_UNSUPPORTED,
                    "script interpreter is unavailable",
                )
            })?;
        // SAFETY: 已检查非空，调用方保证可写。
        unsafe { previous.write(u32::from(old)) };
        Ok(())
    })
}
