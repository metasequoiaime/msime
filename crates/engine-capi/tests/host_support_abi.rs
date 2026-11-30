//! 通过真实 C 入口验证 G8 的 JSON 投影、参数边界及与引擎共用的词库租约。
#![allow(unsafe_code)]

use std::ffi::{c_char, CStr};
use std::path::Path;
use std::time::{Duration, Instant};

use msime_engine::DictionaryAccess;
use msime_engine_capi::*;
use msime_engine_runtime::host_support::shuangpin::{
    builtin_shuangpin_custom_profile, custom_shuangpin_profile_problem,
};
use msime_engine_runtime::prefs::types::{ShuangpinCustomProfile, ShuangpinProfile};
use serde_json::{json, Value};

fn tables(request: &str) -> Result<String, i32> {
    let mut out = std::ptr::null_mut();
    // SAFETY: 请求缓冲区与输出指针在调用期间有效。
    let status =
        unsafe { msime_engine_shuangpin_tables(request.as_ptr().cast(), request.len(), &mut out) };
    if status != MSIME_ENGINE_OK {
        assert!(out.is_null());
        return Err(status);
    }
    assert!(!out.is_null());
    // SAFETY: 库交回的字符串只读取一次并在复制后释放。
    let value = unsafe { CStr::from_ptr(out) }.to_str().unwrap().to_owned();
    unsafe { msime_engine_string_free(out) };
    Ok(value)
}

fn canonical(value: impl serde::Serialize) -> String {
    serde_json::to_value(value).unwrap().to_string()
}

#[test]
fn builtin_tables_equal_the_settings_values_byte_for_byte() {
    for profile in [
        ShuangpinProfile::Xiaohe,
        ShuangpinProfile::Ziranma,
        ShuangpinProfile::Shoudao,
        ShuangpinProfile::Microsoft,
        ShuangpinProfile::SmartAbc,
        ShuangpinProfile::Custom,
    ] {
        let request = json!({"op":"builtin_table","name":profile}).to_string();
        assert_eq!(
            tables(&request).unwrap(),
            canonical(builtin_shuangpin_custom_profile(profile)),
            "{profile:?}"
        );
    }
}

#[test]
fn custom_checks_equal_the_settings_values_for_every_reachable_problem() {
    let base = builtin_shuangpin_custom_profile(ShuangpinProfile::Xiaohe).unwrap();
    let mut cases = vec![(base.clone(), Value::Null)];
    let mut table = base.clone();
    table.initials.insert("b".into(), "b".into());
    cases.push((
        table,
        json!({"kind":"unknown_unit","part":"initials","unit":"b"}),
    ));
    let mut table = base.clone();
    assert!(table.finals.remove("iong").is_some());
    cases.push((
        table,
        json!({"kind":"missing_unit","part":"finals","unit":"iong"}),
    ));
    let mut table = base.clone();
    table.zero_initials.insert("a".into(), ";A".into());
    cases.push((
        table,
        json!({"kind":"invalid_key","part":"zero_initials","unit":"a","key":";a"}),
    ));
    let mut table = base.clone();
    table.initials.insert("sh".into(), "s".into());
    cases.push((
        table,
        json!({"kind":"initial_key_taken","part":"initials","unit":"sh","key":"s"}),
    ));
    let mut table = base;
    table.zero_initials.insert("a".into(), "ua".into());
    cases.push((
        table,
        json!({"kind":"ambiguous_code","code":"ua","first":"sha","second":"a"}),
    ));
    for (table, expected) in cases {
        let request = json!({"op":"custom_check","profile":table}).to_string();
        let projected = custom_shuangpin_profile_problem(&table);
        assert_eq!(serde_json::to_value(&projected).unwrap(), expected);
        assert_eq!(tables(&request).unwrap(), canonical(projected));
    }
    // JSON 重复键沿用 serde 的末值语义，不能伪造 BTreeMap 无法表达的 duplicate_unit。
    let request = r#"{"op":"custom_check","profile":{"initials":{"zh":"v","zh":"v"}}}"#;
    let profile: ShuangpinCustomProfile =
        serde_json::from_value(serde_json::from_str::<Value>(request).unwrap()["profile"].clone())
            .unwrap();
    assert_eq!(
        tables(request).unwrap(),
        canonical(custom_shuangpin_profile_problem(&profile))
    );
    // 内层 profile 沿用原类型的 serde 属性：未知键忽略，缺表用空 BTreeMap。
    assert_eq!(
        tables(r#"{"op":"custom_check","profile":{"future":true}}"#).unwrap(),
        canonical(custom_shuangpin_profile_problem(
            &ShuangpinCustomProfile::default()
        ))
    );
}

#[test]
fn large_custom_profiles_keep_the_settings_validation_result() {
    for (key, escaped) in [
        ("a".repeat(1024 * 1024 + 1), false),
        ("<".repeat(192 * 1024), true),
    ] {
        let mut profile = builtin_shuangpin_custom_profile(ShuangpinProfile::Xiaohe).unwrap();
        profile.initials.insert("zh".into(), key);
        let expected = canonical(custom_shuangpin_profile_problem(&profile));
        let request = json!({"op":"custom_check","profile":profile}).to_string();
        // Go 的 encoding/json 会将 HTML 字符转义；等价 JSON 的展开长度不能改变校验结果。
        let request = if escaped {
            request.replace('<', r"\u003c")
        } else {
            request
        };
        assert!(request.len() > 1024 * 1024);
        let actual = tables(&request).expect("大配置应返回原校验器的问题，而非传输错误");
        assert!(
            actual == expected,
            "校验结果不同：请求 {} 字节，实际 {} 字节，预期 {} 字节",
            request.len(),
            actual.len(),
            expected.len()
        );
    }
}

#[test]
fn shuangpin_request_boundary_keeps_outputs_unchanged_on_error() {
    for request in [
        "{}",
        "null",
        r#"["future"]"#,
        r#"{"op":1}"#,
        r#"{"op":"builtin_table","name":"unknown"}"#,
        r#"{"op":"builtin_table","name":"xiaohe","extra":0}"#,
        r#"{"op":"custom_check","profile":{},"extra":0}"#,
        r#"{"op":"custom_check","profile":{"initials":null}}"#,
    ] {
        assert_eq!(
            tables(request),
            Err(MSIME_ENGINE_INVALID_ARGUMENT),
            "{request}"
        );
    }
    for op in [
        "key_hints",
        "zero_initials",
        "nine_key_layout",
        "helpcode_schemas",
        "future",
    ] {
        assert_eq!(
            tables(&json!({"op":op}).to_string()),
            Err(MSIME_ENGINE_UNSUPPORTED)
        );
    }
    let sentinel = std::ptr::dangling_mut::<c_char>();
    let mut out = sentinel;
    let invalid_large_json = vec![b'x'; 1024 * 1024 + 1];
    // SAFETY: NULL 在解引用前被拒绝，非空缓冲区均覆盖所声明的长度。
    unsafe {
        assert_eq!(
            msime_engine_shuangpin_tables(std::ptr::null(), 0, &mut out),
            MSIME_ENGINE_NULL
        );
        assert_eq!(out, sentinel);
        assert_eq!(
            msime_engine_shuangpin_tables(b"{}".as_ptr().cast(), 2, std::ptr::null_mut()),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_shuangpin_tables([0xff].as_ptr().cast(), 1, &mut out),
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(
            msime_engine_shuangpin_tables(
                invalid_large_json.as_ptr().cast(),
                invalid_large_json.len(),
                &mut out
            ),
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(out, sentinel);
    }
}

#[test]
fn shuangpin_duplicate_struct_fields_are_invalid() {
    let cases = [
        (
            "builtin op",
            r#"{"op":"builtin_table","op":"builtin_table","name":"xiaohe"}"#,
        ),
        (
            "builtin name",
            r#"{"op":"builtin_table","name":"xiaohe","name":"ziranma"}"#,
        ),
        (
            "custom op",
            r#"{"op":"custom_check","op":"custom_check","profile":{}}"#,
        ),
        (
            "custom profile",
            r#"{"op":"custom_check","profile":{},"profile":{}}"#,
        ),
        (
            "profile initials",
            r#"{"op":"custom_check","profile":{"initials":{},"initials":{}}}"#,
        ),
        (
            "profile finals",
            r#"{"op":"custom_check","profile":{"finals":{},"finals":{}}}"#,
        ),
        (
            "profile zero_initials",
            r#"{"op":"custom_check","profile":{"zero_initials":{},"zero_initials":{}}}"#,
        ),
    ];
    let actual: Vec<_> = cases
        .iter()
        .map(|(name, request)| {
            (
                *name,
                tables(request)
                    .map(|_| MSIME_ENGINE_OK)
                    .unwrap_or_else(|status| status),
            )
        })
        .collect();
    let expected: Vec<_> = cases
        .iter()
        .map(|(name, _)| (*name, MSIME_ENGINE_INVALID_ARGUMENT))
        .collect();
    assert_eq!(actual, expected);
}

#[test]
fn custom_profile_unit_duplicates_keep_the_last_value() {
    let profile = builtin_shuangpin_custom_profile(ShuangpinProfile::Xiaohe).unwrap();
    let request = json!({"op":"custom_check","profile":profile}).to_string();
    assert!(request.contains(r#""zh":"v""#));
    // 结构字段重复必须拒绝，表内 BTreeMap 单位重复则沿用 serde 的末值语义。
    let last_valid = request.replacen(r#""zh":"v""#, r#""zh":"INVALID","zh":"v""#, 1);
    assert_eq!(tables(&last_valid).unwrap(), "null");
    let last_invalid = request.replacen(r#""zh":"v""#, r#""zh":"v","zh":"INVALID""#, 1);
    assert_eq!(
        tables(&last_invalid).unwrap(),
        json!({"kind":"invalid_key","part":"initials","unit":"zh","key":"invalid"}).to_string()
    );
}

fn paths(user: &Path, dictionaries: &Path) -> String {
    json!({"user_data":user,"dictionaries":dictionaries}).to_string()
}

fn acquire(request: &str, mode: u32, timeout: u32) -> Result<*mut msime_engine_lease, i32> {
    let mut out = std::ptr::null_mut();
    // SAFETY: 有效的请求缓冲区及可写指针。
    let status = unsafe {
        msime_engine_lease_acquire(
            request.as_ptr().cast(),
            request.len(),
            mode,
            timeout,
            &mut out,
        )
    };
    if status == MSIME_ENGINE_OK {
        assert!(!out.is_null());
        Ok(out)
    } else {
        assert!(out.is_null());
        Err(status)
    }
}

fn release(lease: *mut msime_engine_lease) {
    // SAFETY: 每个成功取得的句柄只释放一次。
    assert_eq!(
        unsafe { msime_engine_lease_release(lease) },
        MSIME_ENGINE_OK
    );
}

#[test]
fn lease_duplicate_struct_fields_and_arrays_are_invalid() {
    let directory = tempfile::tempdir().unwrap();
    let path = serde_json::to_string(directory.path()).unwrap();
    let cases = [
        (
            "user_data",
            format!(r#"{{"user_data":{path},"user_data":{path},"dictionaries":{path}}}"#),
        ),
        (
            "dictionaries",
            format!(r#"{{"user_data":{path},"dictionaries":{path},"dictionaries":{path}}}"#),
        ),
        ("array", format!("[{path},{path}]")),
    ];
    let actual: Vec<_> = cases
        .iter()
        .map(|(name, request)| {
            let status = match acquire(request, MSIME_ENGINE_LEASE_SESSION, 0) {
                Ok(lease) => {
                    release(lease);
                    MSIME_ENGINE_OK
                }
                Err(status) => status,
            };
            (*name, status)
        })
        .collect();
    let expected: Vec<_> = cases
        .iter()
        .map(|(name, _)| (*name, MSIME_ENGINE_INVALID_ARGUMENT))
        .collect();
    assert_eq!(actual, expected);
}

#[test]
fn leases_exclude_the_engine_in_both_directions_and_allow_shared_sessions() {
    let user = tempfile::tempdir().unwrap();
    let dictionaries = tempfile::tempdir().unwrap();
    let request = paths(user.path(), dictionaries.path());
    let maintenance = acquire(&request, MSIME_ENGINE_LEASE_MAINTENANCE, 0).unwrap();
    assert!(
        DictionaryAccess::try_session(user.path(), dictionaries.path())
            .unwrap()
            .is_none()
    );
    assert!(
        DictionaryAccess::try_maintenance(user.path(), dictionaries.path())
            .unwrap()
            .is_none()
    );
    release(maintenance);
    let session = acquire(&request, MSIME_ENGINE_LEASE_SESSION, 0).unwrap();
    let direct = DictionaryAccess::try_session(user.path(), dictionaries.path())
        .unwrap()
        .unwrap();
    assert!(
        DictionaryAccess::try_maintenance(user.path(), dictionaries.path())
            .unwrap()
            .is_none()
    );
    assert_eq!(
        acquire(&request, MSIME_ENGINE_LEASE_MAINTENANCE, 0),
        Err(MSIME_ENGINE_BUSY)
    );
    release(session);
    drop(direct);
    let direct = DictionaryAccess::try_maintenance(user.path(), dictionaries.path())
        .unwrap()
        .unwrap();
    assert_eq!(
        acquire(&request, MSIME_ENGINE_LEASE_SESSION, 0),
        Err(MSIME_ENGINE_BUSY)
    );
    assert_eq!(
        acquire(&request, MSIME_ENGINE_LEASE_SESSION_READ_ONLY, 0),
        Err(MSIME_ENGINE_BUSY)
    );
    drop(direct);
    release(acquire(&request, MSIME_ENGINE_LEASE_MAINTENANCE, 0).unwrap());
    for directory in [user.path(), dictionaries.path()] {
        assert!(directory.join(".msime-dictionary-access.lock").is_file());
    }
}

#[test]
fn busy_timeout_waits_and_release_from_another_thread_unblocks_it() {
    let user = tempfile::tempdir().unwrap();
    let dictionaries = tempfile::tempdir().unwrap();
    let request = paths(user.path(), dictionaries.path());
    let held = acquire(&request, MSIME_ENGINE_LEASE_MAINTENANCE, 0).unwrap();
    let started = Instant::now();
    assert_eq!(
        acquire(&request, MSIME_ENGINE_LEASE_SESSION, 25),
        Err(MSIME_ENGINE_BUSY)
    );
    assert!(started.elapsed() >= Duration::from_millis(25));
    // 句柄没有线程亲和性；整数仅用于把独占所有权移到释放线程。
    let held = held as usize;
    let releaser = std::thread::spawn(move || {
        std::thread::sleep(Duration::from_millis(30));
        release(held as *mut msime_engine_lease);
    });
    let session = acquire(&request, MSIME_ENGINE_LEASE_SESSION, 2000);
    releaser.join().unwrap();
    release(session.unwrap());
}

#[test]
fn read_only_mode_uses_existing_locks_without_creating_them() {
    let user = tempfile::tempdir().unwrap();
    let dictionaries = tempfile::tempdir().unwrap();
    let request = paths(user.path(), dictionaries.path());
    assert_eq!(
        acquire(&request, MSIME_ENGINE_LEASE_SESSION_READ_ONLY, 0),
        Err(MSIME_ENGINE_STORAGE)
    );
    assert_eq!(std::fs::read_dir(user.path()).unwrap().count(), 0);
    assert_eq!(std::fs::read_dir(dictionaries.path()).unwrap().count(), 0);
    release(acquire(&request, MSIME_ENGINE_LEASE_SESSION, 0).unwrap());
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        for directory in [user.path(), dictionaries.path()] {
            std::fs::set_permissions(
                directory.join(".msime-dictionary-access.lock"),
                std::fs::Permissions::from_mode(0o400),
            )
            .unwrap();
            std::fs::set_permissions(directory, std::fs::Permissions::from_mode(0o500)).unwrap();
        }
    }
    let lease = acquire(&request, MSIME_ENGINE_LEASE_SESSION_READ_ONLY, 0);
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        for directory in [user.path(), dictionaries.path()] {
            std::fs::set_permissions(directory, std::fs::Permissions::from_mode(0o700)).unwrap();
        }
    }
    release(lease.unwrap());
}

#[test]
fn lease_oversize_keeps_the_existing_null_priority_and_error_text() {
    let sentinel = std::ptr::dangling_mut::<msime_engine_lease>();
    let mut out = sentinel;
    // SAFETY: NULL 在读取前拒绝；输出指针可写，非空输入提供完整的缓冲区。
    unsafe {
        assert_eq!(
            msime_engine_lease_acquire(std::ptr::null(), 1024 * 1024 + 1, 0, 0, &mut out),
            MSIME_ENGINE_NULL
        );
        assert_eq!(out, sentinel);
        let large = vec![b' '; 1024 * 1024 + 1];
        assert_eq!(
            msime_engine_lease_acquire(large.as_ptr().cast(), large.len(), 0, 0, &mut out),
            MSIME_ENGINE_INVALID_ARGUMENT
        );
        assert_eq!(out, sentinel);
        assert_eq!(
            CStr::from_ptr(msime_engine_last_error()).to_str().unwrap(),
            "host support request is too large"
        );
    }
}

#[test]
fn lease_boundary_rejects_invalid_paths_modes_and_nulls() {
    let directory = tempfile::tempdir().unwrap();
    let request = paths(directory.path(), directory.path());
    for invalid in [
        "{}".to_owned(),
        "null".to_owned(),
        json!({"user_data":"relative","dictionaries":directory.path()}).to_string(),
        json!({"user_data":directory.path(),"dictionaries":directory.path(),"extra":0}).to_string(),
    ] {
        assert_eq!(
            acquire(&invalid, MSIME_ENGINE_LEASE_SESSION, 0),
            Err(MSIME_ENGINE_INVALID_ARGUMENT)
        );
    }
    assert_eq!(acquire(&request, 99, 0), Err(MSIME_ENGINE_INVALID_ARGUMENT));
    let oversized_request = format!("{request}{}", " ".repeat(1024 * 1024));
    assert_eq!(
        acquire(&oversized_request, MSIME_ENGINE_LEASE_SESSION, 0),
        Err(MSIME_ENGINE_INVALID_ARGUMENT)
    );
    let missing = directory.path().join("missing");
    assert_eq!(
        acquire(&paths(&missing, &missing), MSIME_ENGINE_LEASE_SESSION, 0),
        Err(MSIME_ENGINE_STORAGE)
    );
    assert!(!missing.exists());
    let sentinel = std::ptr::dangling_mut::<msime_engine_lease>();
    let mut out = sentinel;
    // SAFETY: 这些边界输入在解引用前被拒绝，输出在失败时保持原值。
    unsafe {
        assert_eq!(
            msime_engine_lease_acquire(std::ptr::null(), 0, 0, 0, &mut out),
            MSIME_ENGINE_NULL
        );
        assert_eq!(out, sentinel);
        assert_eq!(
            msime_engine_lease_acquire(
                request.as_ptr().cast(),
                request.len(),
                0,
                0,
                std::ptr::null_mut()
            ),
            MSIME_ENGINE_NULL
        );
        assert_eq!(
            msime_engine_lease_release(std::ptr::null_mut()),
            MSIME_ENGINE_NULL
        );
    }
}
