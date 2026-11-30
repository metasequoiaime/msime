//! 构建特征不受输入会话或运行时开关影响，不猜测另一份库的构建条件。
#![allow(unsafe_code)]

use msime_engine_capi::*;
use std::ffi::CStr;

#[test]
fn build_info_matches_this_library_and_rejects_null_output() {
    let mut output = std::ptr::null_mut();
    assert_eq!(
        unsafe { msime_engine_build_info(&mut output) },
        MSIME_ENGINE_OK
    );
    assert!(!output.is_null());
    let value: serde_json::Value =
        serde_json::from_slice(unsafe { CStr::from_ptr(output) }.to_bytes()).unwrap();
    unsafe { msime_engine_string_free(output) };
    assert_eq!(value["debug_assertions"], cfg!(debug_assertions));
    assert_eq!(
        value["scripts"],
        cfg!(all(
            feature = "scripts",
            any(
                target_os = "macos",
                target_os = "windows",
                all(target_os = "linux", not(target_env = "ohos"))
            )
        ))
    );
    assert_eq!(
        unsafe { msime_engine_build_info(std::ptr::null_mut()) },
        MSIME_ENGINE_NULL
    );
}
