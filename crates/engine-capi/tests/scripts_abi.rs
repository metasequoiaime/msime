//! G5 真实脚本及 owner 存储行为。WAT 用已有测试特性直接编译进缓存；后台路径另用真正的 wasm 二进制验证。
#![allow(unsafe_code)]

use msime_engine_capi::*;

#[cfg(not(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
)))]
#[path = "../src/input/test_support.rs"]
mod unavailable_support;

#[cfg(not(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
)))]
#[test]
fn unavailable_script_binding_keeps_a_valid_input_usable() {
    let fixture = unavailable_support::Fixture::new();
    let text = fixture.document.to_string();
    let mut input = std::ptr::null_mut();
    assert_eq!(
        unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut input) },
        MSIME_ENGINE_OK
    );
    let packs = br#"{"packs":[]}"#;
    assert_eq!(
        unsafe {
            msime_engine_input_scripts_set(
                input,
                packs.as_ptr().cast(),
                packs.len(),
                std::ptr::null(),
            )
        },
        MSIME_ENGINE_UNSUPPORTED
    );
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_adopt(input, 1) },
        MSIME_ENGINE_UNSUPPORTED
    );
    assert_eq!(
        unsafe { msime_engine_input_scripts_health_flush(input, None, std::ptr::null_mut()) },
        MSIME_ENGINE_UNSUPPORTED
    );
    assert_eq!(
        unsafe { msime_engine_input_free_with_script_health(input, None, std::ptr::null_mut()) },
        MSIME_ENGINE_UNSUPPORTED
    );
    assert_eq!(unsafe { msime_engine_input_free(input) }, MSIME_ENGINE_OK);
}

#[test]
fn script_switch_reports_previous_value_or_explicitly_unsupported() {
    let mut previous = 99;
    #[cfg(all(
        feature = "scripts",
        any(
            target_os = "macos",
            target_os = "windows",
            all(target_os = "linux", not(target_env = "ohos"))
        )
    ))]
    {
        msime_engine_runtime::scripts::host::enable(false);
        assert_eq!(
            unsafe { msime_engine_scripts_enable(1, &mut previous) },
            MSIME_ENGINE_OK
        );
        assert_eq!(previous, 0);
        assert_eq!(
            unsafe { msime_engine_scripts_enable(0, &mut previous) },
            MSIME_ENGINE_OK
        );
        assert_eq!(previous, 1);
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
        assert_eq!(
            unsafe { msime_engine_scripts_enable(1, &mut previous) },
            MSIME_ENGINE_UNSUPPORTED
        );
        assert_eq!(previous, 99);
    }
}

#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
#[path = "scripts_abi/owner.rs"]
mod owner;
