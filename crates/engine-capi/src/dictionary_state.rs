//! ABI 1.4：Go 冷路径使用的本机词库状态修订号。

use std::ffi::{c_char, c_void};
use std::path::Path;

use serde::Deserialize;

use crate::abi::{guard, msime_engine_paths, write_owned};
use crate::library::{runtime_paths, scheme_set};
use crate::{MSIME_ENGINE_BUSY, MSIME_ENGINE_NULL};

const SNAPSHOT_RECORD_BUFFER: usize = 65_536;

/// ABI 1.5 起。Go 交给 Engine 的快照记录读取回调，返回正的 UTF-8 JSON 字节数，0 表示确认 EOF，负数表示流失败。
pub type msime_engine_snapshot_record_callback =
    Option<unsafe extern "C" fn(user_data: *mut c_void, buffer: *mut u8, capacity: usize) -> isize>;

#[derive(Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
enum SnapshotRecord {
    Entry {
        kind: String,
        key: String,
        value: String,
        weight: i64,
        display: String,
        deleted: bool,
        user_inserted: bool,
    },
    Position {
        context: String,
        key: String,
        value: String,
        position: i64,
    },
    Selection {
        context: String,
        key: String,
        value: String,
        count: i64,
    },
}

struct SnapshotRecords {
    callback: unsafe extern "C" fn(*mut c_void, *mut u8, usize) -> isize,
    user_data: *mut c_void,
    buffer: Vec<u8>,
    done: bool,
}

unsafe impl Send for SnapshotRecords {}

impl Iterator for SnapshotRecords {
    type Item = msime_engine::Result<msime_engine::DictionaryStateRecord>;

    fn next(&mut self) -> Option<Self::Item> {
        if self.done {
            return None;
        }
        // SAFETY: the callback contract permits writing at most capacity bytes during this call.
        let length =
            unsafe { (self.callback)(self.user_data, self.buffer.as_mut_ptr(), self.buffer.len()) };
        if length == 0 {
            self.done = true;
            return None;
        }
        if length < 0 || length as usize > self.buffer.len() {
            self.done = true;
            return Some(Err(msime_engine::EngineError::failed(
                "Snapshot record stream failed",
            )));
        }
        let record: SnapshotRecord = match serde_json::from_slice(&self.buffer[..length as usize]) {
            Ok(record) => record,
            Err(_) => {
                self.done = true;
                return Some(Err(msime_engine::EngineError::failed(
                    "Invalid dictionary state",
                )));
            }
        };
        let record = match record {
            SnapshotRecord::Entry {
                kind,
                key,
                value,
                weight,
                display,
                deleted,
                user_inserted,
            } => {
                let kind = match kind.as_str() {
                    "pinyin" => msime_engine::PersonalDictionaryKind::Pinyin,
                    "wubi" => msime_engine::PersonalDictionaryKind::Wubi,
                    "wubi98" => msime_engine::PersonalDictionaryKind::Wubi98,
                    "wubixsj" => msime_engine::PersonalDictionaryKind::WubiXsj,
                    "quick" => msime_engine::PersonalDictionaryKind::QuickPhrase,
                    "english" => msime_engine::PersonalDictionaryKind::English,
                    _ => {
                        self.done = true;
                        return Some(Err(msime_engine::EngineError::failed(
                            "Invalid dictionary state",
                        )));
                    }
                };
                msime_engine::DictionaryStateRecord::Entry {
                    kind,
                    key,
                    value,
                    weight,
                    display,
                    deleted,
                    user_inserted,
                }
            }
            SnapshotRecord::Position {
                context,
                key,
                value,
                position,
            } => msime_engine::DictionaryStateRecord::Position {
                context,
                key,
                value,
                position,
            },
            SnapshotRecord::Selection {
                context,
                key,
                value,
                count,
            } => msime_engine::DictionaryStateRecord::Selection {
                context,
                key,
                value,
                count,
            },
        };
        Some(Ok(record))
    }
}

/// 计算用户词库日志的精确 SHA-256 修订号并交回 UTF-8 十六进制字符串。
///
/// 这是只读调用，不创建或替换词库文件。返回的字符串由
/// `msime_engine_string_free` 释放，失败时不改输出。
///
/// # Safety
/// `paths` 按 `msime_engine_paths` 的 `struct_size` 约定可读，`revision` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_state_revision(
    paths: *const msime_engine_paths,
    revision: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if revision.is_null() {
            return Err(crate::abi::Failure::new(MSIME_ENGINE_NULL, "revision"));
        }
        // SAFETY: 调用方保证 paths 按 ABI 结构可读。
        let paths = unsafe { runtime_paths(paths) }?;
        let _access = msime_engine::DictionaryAccess::try_session(
            Path::new(&paths.user_data),
            Path::new(&paths.dictionaries),
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access unavailable"))?
        .ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access busy"))?;
        let value = msime_engine::dictionary_state_revision(&paths)?;
        // SAFETY: 上面检查过输出指针，write_owned 接管一份新的 CString。
        unsafe { write_owned(revision, value) };
        Ok(())
    })
}

/// ABI 1.5 起。在新建的 `generation` 目录中从 Go 回调流暂存一整代词库状态。
/// 成功时交回 `{resources,user_data,cache,dictionaries}` JSON，使用 `msime_engine_string_free` 释放。
///
/// # Safety
/// 所有字符串按对应长度可读，`callback` 在调用期间可安全执行，`output` 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_snapshot_stage(
    paths: *const msime_engine_paths,
    generation: *const c_char,
    generation_len: usize,
    content_id: *const c_char,
    content_id_len: usize,
    maximum_records: u32,
    schemes: u32,
    callback: msime_engine_snapshot_record_callback,
    user_data: *mut c_void,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(crate::abi::Failure::new(MSIME_ENGINE_NULL, "output"));
        }
        if maximum_records == 0 {
            return Err(crate::abi::Failure::invalid(
                "snapshot record limit is zero",
            ));
        }
        let callback =
            callback.ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_NULL, "callback"))?;
        // SAFETY: pointers are checked by the shared ABI readers and the caller contract.
        let paths = unsafe { runtime_paths(paths) }?;
        let generation =
            unsafe { crate::abi::input_str(generation, generation_len, "generation")? };
        let content_id =
            unsafe { crate::abi::input_str(content_id, content_id_len, "content_id")? };
        let schemes = scheme_set(schemes)?;
        let mut records = SnapshotRecords {
            callback,
            user_data,
            buffer: vec![0; SNAPSHOT_RECORD_BUFFER],
            done: false,
        };
        let staged = msime_engine::stage_dictionary_state_for(
            &paths.resources,
            Path::new(generation),
            content_id,
            &mut records,
            maximum_records as usize,
            schemes,
        )?;
        let json = serde_json::json!({
            "resources": staged.resources,
            "user_data": staged.user_data,
            "cache": staged.cache,
            "dictionaries": staged.dictionaries,
        })
        .to_string();
        unsafe { write_owned(output, json) };
        Ok(())
    })
}
