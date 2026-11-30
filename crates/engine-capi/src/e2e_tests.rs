use super::*;
use crate::{
    msime_engine_string_free, MSIME_ENGINE_INVALID_ARGUMENT, MSIME_ENGINE_NULL, MSIME_ENGINE_OK,
};
use std::ffi::CStr;
use std::ptr;

type Entry = unsafe extern "C" fn(*const c_char, usize, *mut *mut c_char) -> i32;

fn call(entry: Entry, request: &[u8]) -> (i32, Option<serde_json::Value>) {
    let mut output = ptr::null_mut();
    // SAFETY: 输入切片与输出指针在调用期间有效；只有成功才读取库分配的字符串。
    unsafe {
        let status = entry(request.as_ptr().cast(), request.len(), &mut output);
        if status != MSIME_ENGINE_OK {
            assert!(output.is_null());
            return (status, None);
        }
        assert!(!output.is_null());
        let result = serde_json::from_slice(CStr::from_ptr(output).to_bytes()).unwrap();
        msime_engine_string_free(output);
        (status, Some(result))
    }
}

#[test]
fn e2e_boundary_rejects_null_oversized_and_non_utf8_without_changing_output() {
    for (entry, limit) in [
        (msime_engine_e2e_drive as Entry, 16 * 1024 * 1024),
        (msime_engine_e2e_keystore as Entry, 64 * 1024),
    ] {
        let mut sentinel = b"unchanged\0".to_vec();
        let pointer = sentinel.as_mut_ptr().cast();
        let mut output = pointer;
        // SAFETY: 非空参数均指向有效缓冲区，失败时不得替换或释放 sentinel。
        unsafe {
            assert_eq!(entry(ptr::null(), 0, &mut output), MSIME_ENGINE_NULL);
            assert_eq!(output, pointer);
            assert_eq!(entry(c"{}".as_ptr(), 2, ptr::null_mut()), MSIME_ENGINE_NULL);
            let bytes = vec![b' '; limit + 1];
            assert_eq!(
                entry(bytes.as_ptr().cast(), bytes.len(), &mut output),
                MSIME_ENGINE_INVALID_ARGUMENT
            );
            assert_eq!(output, pointer);
            assert_eq!(
                entry([0xffu8].as_ptr().cast(), 1, &mut output),
                MSIME_ENGINE_INVALID_ARGUMENT
            );
            assert_eq!(output, pointer);
        }
    }
}

#[cfg(not(feature = "clipboard-codec"))]
#[test]
fn e2e_without_feature_has_symbols_and_reports_unsupported() {
    for entry in [
        msime_engine_e2e_drive as Entry,
        msime_engine_e2e_keystore as Entry,
    ] {
        assert_eq!(call(entry, b"{}").0, crate::MSIME_ENGINE_UNSUPPORTED);
    }
}

#[cfg(feature = "clipboard-codec")]
#[test]
fn e2e_boundary_preserves_driver_steps_and_identity_conflicts() {
    use msime_engine_runtime::codec::{clipboard_e2e, learning_e2e};
    for (domain, first, second) in [
        (
            "clipboard",
            clipboard_e2e::Keystore::generate().unwrap().encode(),
            clipboard_e2e::Keystore::generate().unwrap().encode(),
        ),
        (
            "learning",
            learning_e2e::Keystore::generate().unwrap().encode(),
            learning_e2e::Keystore::generate().unwrap().encode(),
        ),
    ] {
        let check = |op: &str, value: &str, stored: Option<&str>| {
            call(
                msime_engine_e2e_keystore,
                &serde_json::to_vec(
                    &serde_json::json!({"op":op,"domain":domain,"value":value,"stored":stored}),
                )
                .unwrap(),
            )
        };
        let valid =
            serde_json::to_vec(&serde_json::json!({"op":"valid","domain":domain,"value":first}))
                .unwrap();
        assert_eq!(
            call(msime_engine_e2e_keystore, &valid),
            (MSIME_ENGINE_OK, Some(serde_json::json!(true)))
        );
        assert_eq!(
            check("other_identity", &first, Some(&first)),
            (MSIME_ENGINE_OK, Some(serde_json::Value::Null))
        );
        assert_eq!(
            check("other_identity", &first, Some(&second)),
            (MSIME_ENGINE_OK, Some(serde_json::json!(second)))
        );
        assert_eq!(
            check("other_identity", &first, Some("invalid")),
            (MSIME_ENGINE_OK, Some(serde_json::Value::Null))
        );
        let request = serde_json::to_vec(&serde_json::json!({"domain":domain,"start":{"op":"status"},"keystore":first,"device_name":"合成设备"})).unwrap();
        let (status, step) = call(msime_engine_e2e_drive, &request);
        assert_eq!(status, MSIME_ENGINE_OK);
        let step = step.unwrap();
        assert_eq!(step["request"]["method"], "GET");
        assert_eq!(step["keystore"], first);
        assert!(step["state"].is_object());
        let resumed = serde_json::to_vec(&serde_json::json!({"domain":domain,"resume":step["state"],"response":{"status":403,"body":"{\"error\":{\"code\":\"synthetic_denied\"}}"}})).unwrap();
        let (status, result) = call(msime_engine_e2e_drive, &resumed);
        assert_eq!(status, MSIME_ENGINE_OK);
        let result = result.unwrap();
        assert_eq!(result["error"]["status"], 403);
        assert_eq!(result["error"]["code"], "synthetic_denied");
        assert_eq!(result["keystore"], first);
    }
}

#[cfg(feature = "clipboard-codec")]
#[test]
fn e2e_boundary_rejects_unknown_fields_and_domains() {
    for request in [
        r#"{"domain":"unknown","start":{"op":"status"}}"#,
        r#"{"start":{"op":"status"},"unknown":true}"#,
        "[]",
        "not json",
    ] {
        assert_eq!(
            call(msime_engine_e2e_drive, request.as_bytes()).0,
            MSIME_ENGINE_INVALID_ARGUMENT
        );
    }
    for request in [
        r#"{"op":"valid","value":"invalid","unknown":true}"#,
        r#"{"op":"valid","value":"invalid","domain":"unknown"}"#,
        r#"{"op":"valid","value":"invalid","value":"invalid"}"#,
    ] {
        assert_eq!(
            call(msime_engine_e2e_keystore, request.as_bytes()).0,
            MSIME_ENGINE_INVALID_ARGUMENT
        );
    }
}
