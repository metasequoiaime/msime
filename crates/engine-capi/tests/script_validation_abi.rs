//! 独立校验只复用运行时判定，不执行初始化或改变进程脚本开关。
#![allow(unsafe_code)]

use msime_engine_capi::*;
use std::ffi::c_char;

const MODULE: &[u8] = include_bytes!("fixtures/script-validation-trap-init.wasm");
const DECLARATION: &[u8] = br#"{"permissions":[],"hooks":["commit"],"memory_pages":1}"#;

fn call(module: &[u8], declaration: &[u8], output: &mut *mut c_char) -> i32 {
    unsafe {
        msime_engine_script_validate(
            module.as_ptr(),
            module.len(),
            declaration.as_ptr().cast(),
            declaration.len(),
            output,
        )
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
#[test]
fn unavailable_validation_preserves_output() {
    let mut byte = 0;
    let mut output = &raw mut byte;
    let before = output;
    assert_eq!(
        call(MODULE, DECLARATION, &mut output),
        MSIME_ENGINE_UNSUPPORTED
    );
    assert_eq!(output, before);
}

#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
mod available {
    use super::*;
    use msime_engine_runtime::scripts::{
        limits, validate, Capability, CapabilitySet, Declaration, Hook, HookSet,
    };
    use serde_json::{json, Value};
    use std::ffi::CStr;

    type ValidationCase<'a> = (&'a [u8], &'a [&'a str], &'a [&'a str], u32);

    fn response(module: &[u8], declaration: &[u8]) -> Value {
        let mut output = std::ptr::null_mut();
        assert_eq!(call(module, declaration, &mut output), MSIME_ENGINE_OK);
        assert!(!output.is_null());
        let value = serde_json::from_slice(unsafe { CStr::from_ptr(output) }.to_bytes()).unwrap();
        unsafe { msime_engine_string_free(output) };
        value
    }

    #[test]
    fn runtime_results_match_without_executing_initialization() {
        let oversized = vec![0; limits::MAX_MODULE_BYTES + 1];
        let mut disabled_proposal = MODULE.to_vec();
        // start 段在内存段与导出段之后、代码段之前；它引用 msime_init，运行时必须拒绝。
        let code = disabled_proposal.len() - 17;
        disabled_proposal.splice(code..code, [8, 1, 2]);
        let cases: &[ValidationCase<'_>] = &[
            (MODULE, &[], &["commit"], 1),
            (MODULE, &[], &["commit"], 16),
            (MODULE, &[], &["commit"], 0),
            (MODULE, &[], &["commit"], 65),
            (MODULE, &[], &[], 1),
            (MODULE, &["read_commit"], &["commit"], 1),
            (MODULE, &["rewrite_commit"], &["before_commit"], 1),
            (b"not wasm", &[], &["commit"], 1),
            (b"(module)", &[], &["commit"], 1),
            (b"\0asm\x01\0\0\0", &[], &["commit"], 1),
            (b"\0asm\x01", &[], &["commit"], 1),
            (&[], &[], &["commit"], 1),
            (&oversized, &[], &["commit"], 1),
            (&disabled_proposal, &[], &["commit"], 1),
        ];
        for (module, permissions, hooks, pages) in cases {
            let declared = Declaration {
                capabilities: permissions
                    .iter()
                    .map(|name| Capability::parse(name).unwrap())
                    .collect::<CapabilitySet>(),
                hooks: hooks
                    .iter()
                    .map(|name| Hook::parse(name).unwrap())
                    .collect::<HookSet>(),
                memory_pages: *pages,
            };
            let expected = match validate(module, declared) {
                Ok(()) => Value::Null,
                Err(error) => json!({"reason": error.reason(), "detail": error.to_string()}),
            };
            let raw =
                json!({"permissions":permissions,"hooks":hooks,"memory_pages":pages}).to_string();
            assert_eq!(response(module, raw.as_bytes()), expected);
        }
        assert_eq!(response(MODULE, DECLARATION), Value::Null);
        assert_eq!(
            response(MODULE, br#"{"permissions":[],"hooks":["commit"]}"#),
            Value::Null
        );
        assert_eq!(
            response(&disabled_proposal, DECLARATION)["reason"],
            "invalid"
        );
    }

    #[test]
    fn invalid_declarations_and_null_arguments_do_not_touch_output() {
        let mut byte = 0;
        for raw in [
            "",
            "broken",
            "null",
            "[[],[\"commit\"],1]",
            "{}",
            r#"{"permissions":null,"hooks":["commit"]}"#,
            r#"{"permissions":[],"hooks":null}"#,
            r#"{"permissions":[],"hooks":["commit"],"extra":true}"#,
            r#"{"permissions":[],"hooks":["commit"],"hooks":["commit"]}"#,
            r#"{"permissions":[],"permissions":[],"hooks":["commit"]}"#,
            r#"{"permissions":["future"],"hooks":["commit"]}"#,
            r#"{"permissions":["read_commit","read_commit"],"hooks":["commit"]}"#,
            r#"{"permissions":[],"hooks":["future"]}"#,
            r#"{"permissions":[],"hooks":["commit","commit"]}"#,
            r#"{"permissions":[],"hooks":["commit"],"memory_pages":1.0}"#,
        ] {
            let mut output = &raw mut byte;
            let before = output;
            assert_eq!(
                call(MODULE, raw.as_bytes(), &mut output),
                MSIME_ENGINE_INVALID_ARGUMENT,
                "{raw}"
            );
            assert_eq!(output, before);
        }
        let mut output = &raw mut byte;
        let before = output;
        assert_eq!(
            call(MODULE, &vec![b' '; 16 * 1024 + 1], &mut output),
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(output, before);
        assert_eq!(
            unsafe {
                msime_engine_script_validate(
                    std::ptr::null(),
                    1,
                    DECLARATION.as_ptr().cast(),
                    DECLARATION.len(),
                    &mut output,
                )
            },
            MSIME_ENGINE_NULL
        );
        assert_eq!(output, before);
        assert_eq!(
            unsafe {
                msime_engine_script_validate(
                    MODULE.as_ptr(),
                    MODULE.len(),
                    std::ptr::null(),
                    0,
                    &mut output,
                )
            },
            MSIME_ENGINE_NULL
        );
        assert_eq!(output, before);
        assert_eq!(
            unsafe {
                msime_engine_script_validate(
                    MODULE.as_ptr(),
                    MODULE.len(),
                    DECLARATION.as_ptr().cast(),
                    DECLARATION.len(),
                    std::ptr::null_mut(),
                )
            },
            MSIME_ENGINE_NULL
        );
        output = std::ptr::null_mut();
        assert_eq!(
            unsafe {
                msime_engine_script_validate(
                    std::ptr::null(),
                    0,
                    DECLARATION.as_ptr().cast(),
                    DECLARATION.len(),
                    &mut output,
                )
            },
            MSIME_ENGINE_OK
        );
        let result: Value =
            serde_json::from_slice(unsafe { CStr::from_ptr(output) }.to_bytes()).unwrap();
        unsafe { msime_engine_string_free(output) };
        assert_eq!(result["reason"], "not_binary");
    }
}
