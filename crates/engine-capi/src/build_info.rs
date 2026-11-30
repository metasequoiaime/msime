//! ABI 1.16：只读的编译期特征，供迁移中的 Go 宿主保留原构建条件。

use std::ffi::c_char;

use crate::abi::{guard, write_owned, Failure};

/// ABI 1.16 起。返回 `{debug_assertions:bool,scripts:bool}`；`scripts` 表示此目标编入了桌面解释器，不表示运行时开关已开启。查询不执行脚本或访问文件，任何线程均可调用；成功的 JSON 用 `msime_engine_string_free` 释放，失败保持输出指针原值。
///
/// # Safety
/// 非空 `output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_build_info(output: *mut *mut c_char) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        let scripts = cfg!(all(
            feature = "scripts",
            any(
                target_os = "macos",
                target_os = "windows",
                all(target_os = "linux", not(target_env = "ohos"))
            )
        ));
        let value =
            serde_json::json!({"debug_assertions":cfg!(debug_assertions),"scripts":scripts});
        // SAFETY: 已检查非空，调用方保证输出指针可写；只在结果完整后发布。
        unsafe { write_owned(output, value.to_string()) };
        Ok(())
    })
}
