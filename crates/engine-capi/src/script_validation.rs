//! ABI 1.15：管理端复用运行时的模块校验，不建立输入会话或执行脚本。

use std::ffi::c_char;

use crate::abi::{guard, Failure};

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
    use crate::abi::{input_str, write_owned, Outcome};
    use crate::tables::Object;
    use msime_engine_runtime::scripts::{
        limits, validate, Capability, CapabilitySet, Declaration, Hook, HookSet, ModuleError,
    };
    use serde::Deserialize;

    const DECLARATION_LIMIT: usize = 16 * 1024;

    #[derive(Deserialize)]
    #[serde(deny_unknown_fields)]
    struct Declared {
        permissions: Vec<String>,
        hooks: Vec<String>,
        #[serde(default = "default_memory_pages")]
        memory_pages: u32,
    }

    fn default_memory_pages() -> u32 {
        limits::DEFAULT_MEMORY_PAGES
    }

    fn declaration(text: &str) -> Outcome<Declaration> {
        let Object(raw): Object<Declared> = serde_json::from_str(text)
            .map_err(|_| Failure::invalid("invalid script declaration"))?;
        let mut capabilities = CapabilitySet::EMPTY;
        for name in raw.permissions {
            let capability = Capability::parse(&name)
                .ok_or_else(|| Failure::invalid("unknown script capability"))?;
            if capabilities.contains(capability) {
                return Err(Failure::invalid("duplicate script capability"));
            }
            capabilities.insert(capability);
        }
        let mut hooks = HookSet::EMPTY;
        for name in raw.hooks {
            let hook = Hook::parse(&name).ok_or_else(|| Failure::invalid("unknown script hook"))?;
            if hooks.contains(hook) {
                return Err(Failure::invalid("duplicate script hook"));
            }
            hooks.insert(hook);
        }
        Ok(Declaration {
            capabilities,
            hooks,
            memory_pages: raw.memory_pages,
        })
    }

    pub(super) unsafe fn check(
        module: *const u8,
        module_length: usize,
        declaration_json: *const c_char,
        declaration_length: usize,
        output: *mut *mut c_char,
    ) -> Outcome {
        if output.is_null()
            || (module.is_null() && module_length != 0)
            || declaration_json.is_null()
        {
            return Err(Failure::null("script validation argument"));
        }
        if declaration_length > DECLARATION_LIMIT {
            return Err(Failure::invalid("script declaration is too large"));
        }
        // SAFETY: 非空且长度有界，调用方保证指定字节可读。
        let text = unsafe { input_str(declaration_json, declaration_length, "declaration") }?;
        let declaration = declaration(text)?;
        let result = if module_length > limits::MAX_MODULE_BYTES {
            Err(ModuleError::TooLarge)
        } else {
            let bytes = if module_length == 0 {
                &[]
            } else {
                // SAFETY: 非空且长度有界，调用方保证指定字节可读；不保留借用。
                unsafe { std::slice::from_raw_parts(module, module_length) }
            };
            validate(bytes, declaration)
        };
        let value = match result {
            Ok(()) => serde_json::Value::Null,
            Err(error) => {
                serde_json::json!({"reason": error.reason(), "detail": error.to_string()})
            }
        };
        let encoded = serde_json::to_string(&value).map_err(|_| {
            Failure::new(crate::MSIME_ENGINE_FAILED, "script result encoding failed")
        })?;
        // SAFETY: 调用方保证 output 可写，失败之前未修改它。
        unsafe { write_owned(output, encoded) };
        Ok(())
    }
}

/// ABI 1.15 起。按运行时相同的 ABI、提案和资源规则只校验 Wasm，不实例化、不执行、不读写文件。声明是 `{permissions:[...],hooks:[...],memory_pages?:16}` 对象，限 16 KiB，拒绝未知或重复字段、未知或重复枚举项；模块限 256 KiB。成功校验写出 JSON `null`，模块不合规写出 `{reason,detail}`；两者状态码均为 OK，`reason` 为封闭诊断码，`detail` 仅供作者展示、可能包含模块名称，不应记录日志。参数错误、panic 或不支持脚本时返回非零状态且保持输出指针不变。结果用 `msime_engine_string_free` 释放。可在任意线程调用，不受进程脚本启停开关影响。
///
/// # Safety
/// 非空输入指向指定长度的可读字节，非空 `output` 可写一个指针；函数不保留输入借用。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_script_validate(
    module: *const u8,
    module_length: usize,
    declaration_json: *const c_char,
    declaration_length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        #[cfg(all(
            feature = "scripts",
            any(
                target_os = "macos",
                target_os = "windows",
                all(target_os = "linux", not(target_env = "ohos"))
            )
        ))]
        {
            // SAFETY: 原样转交调用方保证的输入，check 统一检查空指针和长度。
            unsafe {
                available::check(
                    module,
                    module_length,
                    declaration_json,
                    declaration_length,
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
        {
            let _ = (
                module,
                module_length,
                declaration_json,
                declaration_length,
                output,
            );
            Err(Failure::new(
                crate::MSIME_ENGINE_UNSUPPORTED,
                "script interpreter is unavailable",
            ))
        }
    })
}
