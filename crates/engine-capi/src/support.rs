//! ABI 1.2 G7：没有 Go 的进程用的偏好读写、静默状态与打字字段表（`msime_engine_preferences_read`、`_preferences_patch`、`msime_engine_quiesce_state`、`msime_engine_typing_fields`），由工作包 P1C-22 实现。
//!
//! 四个都是进程级函数：没有句柄，可以在任何线程上调用。读、锁和写的规则全在 msime-engine-runtime 里（`prefs::reader`、`prefs::patch`、`quiesce`），这里只做 C 边界：指针与长度、绝对路径、状态码和交回的 JSON。偏好锁是 `<dir>/preferences.lock`，与 client-core 的 `PreferencesStore` 锁的是同一个文件、同一种锁，所以与 Rust 和 Go 的写入方交替写也不丢更新。

use std::ffi::c_char;
use std::path::PathBuf;

use msime_engine_runtime::prefs::patch::{apply_patch, PatchError};
use msime_engine_runtime::prefs::reader::{self, ReadError, MAX_DOCUMENT_BYTES};
use msime_engine_runtime::prefs::typing::{TypingPreferences, TYPING_FIELDS_JSON};
use msime_engine_runtime::quiesce;
use serde::Serialize;
use serde_json::{Map, Value};

use crate::abi::{guard, input_str, write_owned, Failure, Outcome};
use crate::{MSIME_ENGINE_FAILED, MSIME_ENGINE_STALE, MSIME_ENGINE_STORAGE};

/// `msime_engine_preferences_read` 交回的文档。
#[derive(Serialize)]
struct PreferencesReadJson<'a> {
    format_version: u32,
    revision: u64,
    /// 盘上原样的偏好对象。
    preferences: &'a Map<String, Value>,
    /// 读时迁移之后的打字子集。
    typing: &'a TypingPreferences,
}

/// 借用的目录参数：NULL 是 `MSIME_ENGINE_NULL`，不是 UTF-8 或不是绝对路径是 `MSIME_ENGINE_INVALID_ARGUMENT`。
///
/// # Safety
/// `dir` 非空时指向至少 `len` 个可读字节。
unsafe fn directory(dir: *const c_char, len: usize) -> Outcome<PathBuf> {
    if dir.is_null() {
        return Err(Failure::null("dir"));
    }
    // SAFETY: 调用方的前提。
    let path = PathBuf::from(unsafe { input_str(dir, len, "dir") }?);
    if !path.is_absolute() {
        return Err(Failure::invalid("dir must be an absolute path"));
    }
    Ok(path)
}

/// 读偏好失败时的状态码：文件系统出错是 `STORAGE`，盘上的文档读不了（大小、JSON、信封、打字字段）是 `FAILED`。
fn read_failure(error: ReadError) -> Failure {
    let code = match error {
        ReadError::Io(_) => MSIME_ENGINE_STORAGE,
        ReadError::UnknownEdition(_) => crate::MSIME_ENGINE_INVALID_ARGUMENT,
        ReadError::DocumentTooLarge
        | ReadError::Json(_)
        | ReadError::UnsupportedFormat
        | ReadError::NotAnObject
        | ReadError::InvalidField(_) => MSIME_ENGINE_FAILED,
    };
    Failure::new(code, error.to_string())
}

/// 补丁没有生效时的状态码，见 `msime_engine_preferences_patch`。
fn patch_failure(error: PatchError) -> Failure {
    match error {
        PatchError::Stale => Failure::new(MSIME_ENGINE_STALE, error.to_string()),
        PatchError::Io(_) => Failure::new(MSIME_ENGINE_STORAGE, error.to_string()),
        PatchError::InvalidPatch(_) | PatchError::Invalid(_) => Failure::invalid(error.to_string()),
        PatchError::Unreadable(read) => {
            let failure = read_failure(read);
            Failure::new(
                failure.code,
                format!(
                    "the stored preferences document cannot be read: {}",
                    failure.message
                ),
            )
        }
        PatchError::Missing | PatchError::RevisionExhausted => {
            Failure::new(MSIME_ENGINE_FAILED, error.to_string())
        }
    }
}

/// ABI 1.2 起。读状态目录 `dir`（绝对路径）里的 `preferences.json`，把 `{format_version, revision, preferences, typing}` 写进 `*doc_json`，用 `msime_engine_string_free` 释放：`preferences` 是盘上原样的偏好对象（读时迁移不改它），`typing` 是读时迁移之后的打字子集（缺的键取 serde 缺省值，版本取 `<dir>/edition` 的记录，没有时是 full）。文件不在时是 `{format_version: 1, revision: 0, preferences: {}}` 与本版本在本平台上的出厂打字子集。目录可写时在 `<dir>/preferences.lock` 上取共享锁；目录只读（锁文件建不了、打不开）时不取锁照读。
///
/// 与 `msime_client_load_preferences`、`msime_client_try_load_preferences` 不同，这里不交回规范化之后的完整偏好快照：调用方把整份文档交给 `msime_engine_input_reload`，由打字子集的读法补缺省值和迁移；完整 schema 只在 Go 里。
///
/// 状态码：`dir` 或 `doc_json` 是 NULL 为 `MSIME_ENGINE_NULL`；`dir` 不是 UTF-8 或不是绝对路径为 `MSIME_ENGINE_INVALID_ARGUMENT`；文件系统出错为 `MSIME_ENGINE_STORAGE`；盘上的文档读不了为 `MSIME_ENGINE_FAILED`。
///
/// # Safety
/// `dir` 指向 `dir_len` 个可读字节；`doc_json` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_preferences_read(
    dir: *const c_char,
    dir_len: usize,
    doc_json: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if doc_json.is_null() {
            return Err(Failure::null("doc_json"));
        }
        // SAFETY: 调用方的前提。
        let directory = unsafe { directory(dir, dir_len) }?;
        let read = reader::read(&directory, None).map_err(read_failure)?;
        let document = PreferencesReadJson {
            format_version: read.document.format_version,
            revision: read.document.revision,
            preferences: &read.document.preferences,
            typing: &read.typing,
        };
        let json = serde_json::to_string(&document)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        // SAFETY: 上面核对过非空，调用方保证可写。
        unsafe { write_owned(doc_json, json) };
        Ok(())
    })
}

/// ABI 1.2 起。在状态目录 `dir`（绝对路径）的偏好文档上应用 `patch`（UTF-8 的 JSON 对象，不超过 1 MiB），盘上的修订号必须是 `expected_revision`。补丁作用于信封里的 `preferences`：`null` 删除成员，对象递归合并，其他值（包括数组）整体替换；顶层不能有 `format_version`、`revision`、`usage_reporting_consent`。打字字段随意改，合并结果的打字字段要读得通；其余的键只能改成与盘上同形的值。整个过程在 `<dir>/preferences.lock` 的独占锁里做比较并交换，写法是暂存文件 fsync 后改名，与 client-core 的 `PreferencesStore` 互斥。成功时把补丁之后的修订号写进 `*new_revision`：合并结果与盘上相同时什么也不写，交回原来的修订号，否则是原来的加一。不补缺省值，不迁移，不规范化。
///
/// 状态码：修订号不是 `expected_revision` 为 `MSIME_ENGINE_STALE`，调用方重读之后再试；`dir`、`patch` 或 `new_revision` 是 NULL 为 `MSIME_ENGINE_NULL`；`dir` 不是绝对路径、补丁不是 UTF-8 的 JSON 对象、违反上面的规则或合并结果读不通为 `MSIME_ENGINE_INVALID_ARGUMENT`；还没有偏好文档、盘上的文档读不了或修订号用尽为 `MSIME_ENGINE_FAILED`；文件系统出错（包括目录只读）为 `MSIME_ENGINE_STORAGE`。任何失败都什么也不写，`*new_revision` 不动。
///
/// # Safety
/// `dir` 指向 `dir_len` 个可读字节，`patch` 指向 `patch_len` 个可读字节；`new_revision` 可写一个 `uint64_t`。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_preferences_patch(
    dir: *const c_char,
    dir_len: usize,
    patch: *const c_char,
    patch_len: usize,
    expected_revision: u64,
    new_revision: *mut u64,
) -> i32 {
    guard(|| {
        if new_revision.is_null() {
            return Err(Failure::null("new_revision"));
        }
        if patch.is_null() {
            return Err(Failure::null("patch"));
        }
        // SAFETY: 调用方的前提。
        let directory = unsafe { directory(dir, dir_len) }?;
        if patch_len as u64 > MAX_DOCUMENT_BYTES {
            return Err(Failure::invalid(format!(
                "patch exceeds {MAX_DOCUMENT_BYTES} bytes"
            )));
        }
        // SAFETY: 调用方的前提。
        let text = unsafe { input_str(patch, patch_len, "patch") }?;
        let patch: Value = serde_json::from_str(text)
            .map_err(|error| Failure::invalid(format!("patch is not JSON: {error}")))?;
        let patched = apply_patch(&directory, expected_revision, &patch).map_err(patch_failure)?;
        // SAFETY: 上面核对过非空，调用方保证可写。
        unsafe { new_revision.write(patched.revision) };
        Ok(())
    })
}

/// ABI 1.2 起。用户数据目录 `dir`（绝对路径）现在是否有有效的词库静默租约（`<dir>/.msime-dictionary-quiesce`，两行协议，第一行是 Unix 毫秒的过期时间，最多 30 秒以后）：有时 `*quiesced` 写 1，否则写 0。租约读不了、格式不对、过期或远得不像真实租约都当作没有，写 0，不是错误；读法与 C++ 宿主的 `dictionary_quiesced` 相同。
///
/// 状态码：`dir` 或 `quiesced` 是 NULL 为 `MSIME_ENGINE_NULL`；`dir` 不是 UTF-8 或不是绝对路径为 `MSIME_ENGINE_INVALID_ARGUMENT`。
///
/// # Safety
/// `dir` 指向 `dir_len` 个可读字节；`quiesced` 可写一个 `int32_t`。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_quiesce_state(
    dir: *const c_char,
    dir_len: usize,
    quiesced: *mut i32,
) -> i32 {
    guard(|| {
        if quiesced.is_null() {
            return Err(Failure::null("quiesced"));
        }
        // SAFETY: 调用方的前提。
        let directory = unsafe { directory(dir, dir_len) }?;
        let live = quiesce::quiesce_state(&directory);
        // SAFETY: 上面核对过非空，调用方保证可写。
        unsafe { quiesced.write(i32::from(live)) };
        Ok(())
    })
}

/// ABI 1.2 起。把编进库里的打字字段表（`shared/contracts/preferences/typing-fields.json`，`{version, fields}`）原样写进 `*fields_json`，用 `msime_engine_string_free` 释放。Go 的 parity 测试用它核对自己的打字子集与库的一致。
///
/// 状态码：`fields_json` 是 NULL 为 `MSIME_ENGINE_NULL`。
///
/// # Safety
/// `fields_json` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_typing_fields(fields_json: *mut *mut c_char) -> i32 {
    guard(|| {
        if fields_json.is_null() {
            return Err(Failure::null("fields_json"));
        }
        // SAFETY: 上面核对过非空，调用方保证可写。
        unsafe { write_owned(fields_json, TYPING_FIELDS_JSON.to_owned()) };
        Ok(())
    })
}
