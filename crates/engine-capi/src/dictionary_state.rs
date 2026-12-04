//! ABI 1.4：Go 冷路径使用的本机词库状态修订号。

use std::ffi::{c_char, c_void};
use std::path::Path;

use serde::Deserialize;

use crate::abi::{guard, msime_engine_paths, write_owned};
use crate::library::{runtime_paths, scheme_set};
use crate::{MSIME_ENGINE_BUSY, MSIME_ENGINE_FAILED, MSIME_ENGINE_NULL};

const SNAPSHOT_RECORD_BUFFER: usize = 65_536;

/// ABI 1.5 起。Go 交给 Engine 的快照记录读取回调，返回正的 UTF-8 JSON 字节数，0 表示确认 EOF，负数表示流失败。
pub type msime_engine_snapshot_record_callback =
    Option<unsafe extern "C" fn(user_data: *mut c_void, buffer: *mut u8, capacity: usize) -> isize>;

/// ABI 1.23 起。Engine 向 Go 交付一行输入习惯 JSON，返回 1 继续，0 停止。
pub type msime_engine_learning_habit_callback =
    Option<unsafe extern "C" fn(user_data: *mut c_void, buffer: *const u8, length: usize) -> i32>;

struct MergeRecords {
    callback: unsafe extern "C" fn(*mut c_void, *mut u8, usize) -> isize,
    user_data: *mut c_void,
    buffer: Vec<u8>,
    done: bool,
}

struct HabitMergeRecords {
    callback: unsafe extern "C" fn(*mut c_void, *mut u8, usize) -> isize,
    user_data: *mut c_void,
    buffer: Vec<u8>,
    done: bool,
}

unsafe impl Send for HabitMergeRecords {}

impl Iterator for HabitMergeRecords {
    type Item = msime_engine::Result<msime_engine::LearningHabit>;
    fn next(&mut self) -> Option<Self::Item> {
        if self.done {
            return None;
        }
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
        let value: serde_json::Value = match serde_json::from_slice(&self.buffer[..length as usize])
        {
            Ok(v) => v,
            Err(_) => {
                self.done = true;
                return Some(Err(msime_engine::EngineError::failed(
                    "Invalid habits document",
                )));
            }
        };
        let text = |name: &str| value.get(name).and_then(|v| v.as_str()).map(str::to_owned);
        let number = |name: &str| value.get(name).and_then(|v| v.as_i64());
        let habit = match value.get("type").and_then(|v| v.as_str()) {
            Some("bigram") => Some(msime_engine::LearningHabit::Bigram {
                previous: text("previous")?,
                word: text("word")?,
                count: number("count")?,
            }),
            Some("trigram") => Some(msime_engine::LearningHabit::Trigram {
                earlier: text("earlier")?,
                previous: text("previous")?,
                word: text("word")?,
                count: number("count")?,
            }),
            Some("pick") => Some(msime_engine::LearningHabit::PickTransition {
                previous_key: text("previous_code")?,
                previous_value: text("previous_word")?,
                key: text("code")?,
                value: text("word")?,
                count: number("count")?,
                updated_at: number("updated_at")?,
            }),
            Some("typo") => Some(msime_engine::LearningHabit::TypoCount {
                typed: text("typed")?,
                intended: text("intended")?,
                accepted: number("accepted")?,
                updated_at: number("updated_at")?,
            }),
            Some("suppression") => Some(msime_engine::LearningHabit::AutocorrectSuppression {
                input: text("input")?,
                commits: number("commits")?,
                updated_at: number("updated_at")?,
            }),
            Some("pin") => Some(msime_engine::LearningHabit::PinnedCandidate {
                context: text("context")?,
                value: text("word")?,
                updated_at: number("updated_at")?,
            }),
            _ => None,
        };
        match habit {
            Some(value) => Some(Ok(value)),
            None => {
                self.done = true;
                Some(Err(msime_engine::EngineError::failed(
                    "Invalid habits document",
                )))
            }
        }
    }
}

unsafe impl Send for MergeRecords {}

impl Iterator for MergeRecords {
    type Item = msime_engine::Result<msime_engine::DictionaryStateRecord>;

    fn next(&mut self) -> Option<Self::Item> {
        if self.done {
            return None;
        }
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
        let value: serde_json::Value = match serde_json::from_slice(&self.buffer[..length as usize])
        {
            Ok(value) => value,
            Err(_) => {
                self.done = true;
                return Some(Err(msime_engine::EngineError::failed(
                    "Invalid dictionary state",
                )));
            }
        };
        let kind = value.get("type").and_then(|v| v.as_str()).unwrap_or("");
        let data = value.get("data").unwrap_or(&value);
        let text = |name: &str| data.get(name).and_then(|v| v.as_str()).map(str::to_owned);
        let number = |name: &str| data.get(name).and_then(|v| v.as_i64());
        let record = match kind {
            "overlay" => {
                let dictionary = match data.get("kind").and_then(|v| v.as_str()) {
                    Some("pinyin") => msime_engine::PersonalDictionaryKind::Pinyin,
                    Some("wubi") => msime_engine::PersonalDictionaryKind::Wubi,
                    Some("wubi98") => msime_engine::PersonalDictionaryKind::Wubi98,
                    Some("wubixsj") => msime_engine::PersonalDictionaryKind::WubiXsj,
                    Some("quick") => msime_engine::PersonalDictionaryKind::QuickPhrase,
                    Some("english") => msime_engine::PersonalDictionaryKind::English,
                    Some("cantonese") => msime_engine::PersonalDictionaryKind::Cantonese,
                    _ => {
                        self.done = true;
                        return Some(Err(msime_engine::EngineError::failed(
                            "Invalid dictionary state",
                        )));
                    }
                };
                let (Some(key), Some(word), Some(weight)) =
                    (text("code"), text("word"), number("weight"))
                else {
                    self.done = true;
                    return Some(Err(msime_engine::EngineError::failed(
                        "Invalid dictionary state",
                    )));
                };
                Some(msime_engine::DictionaryStateRecord::Entry {
                    kind: dictionary,
                    key,
                    value: word,
                    weight,
                    display: String::new(),
                    deleted: value
                        .get("deleted")
                        .and_then(|v| v.as_bool())
                        .unwrap_or(false),
                    user_inserted: data
                        .get("user_inserted")
                        .and_then(|v| v.as_bool())
                        .unwrap_or(false),
                })
            }
            "position" => Some(msime_engine::DictionaryStateRecord::Position {
                context: text("context")?,
                key: text("code")?,
                value: text("word")?,
                position: number("position")?,
            }),
            "selection" => Some(msime_engine::DictionaryStateRecord::Selection {
                context: text("context")?,
                key: text("code")?,
                value: text("word")?,
                count: number("count")?,
            }),
            _ => None,
        };
        record.map(Ok).or_else(|| {
            self.done = true;
            Some(Err(msime_engine::EngineError::failed(
                "Invalid dictionary state",
            )))
        })
    }
}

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

/// ABI 1.22 起。读取本机学习记录和输入习惯的条数，不修改任何文件。
/// `habits` 为 `-1` 表示输入习惯日志不可读；学习记录本身不可读时整个调用失败。
///
/// # Safety
/// `paths` 按 `msime_engine_paths` 的 `struct_size` 约定可读，`count` 与 `habits` 可各写一个 `uint64_t`。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_learning_count(
    paths: *const msime_engine_paths,
    count: *mut u64,
    habits: *mut i64,
) -> i32 {
    guard(|| {
        if count.is_null() || habits.is_null() {
            return Err(crate::abi::Failure::new(
                MSIME_ENGINE_NULL,
                "count or habits",
            ));
        }
        let paths = unsafe { runtime_paths(paths) }?;
        let _access = msime_engine::DictionaryAccess::try_session(
            Path::new(&paths.user_data),
            Path::new(&paths.dictionaries),
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access unavailable"))?
        .ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access busy"))?;
        let mut value = 0u64;
        msime_engine::stream_dictionary_state(&paths, &mut |record| {
            if !matches!(
                record,
                msime_engine::DictionaryStateRecord::Entry {
                    user_inserted: true,
                    deleted: false,
                    ..
                }
            ) {
                value = value.saturating_add(1);
            }
            true
        })
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_FAILED, "dictionary read rejected"))?;
        let habit_count = msime_engine::count_learning_habits(&paths).unwrap_or(usize::MAX);
        unsafe {
            *count = value;
            *habits = if habit_count == usize::MAX {
                -1
            } else {
                habit_count as i64
            };
        }
        Ok(())
    })
}

fn learning_habit_json(habit: &msime_engine::LearningHabit) -> serde_json::Value {
    use msime_engine::LearningHabit;
    match habit {
        LearningHabit::Bigram {
            previous,
            word,
            count,
        } => serde_json::json!({"type":"bigram","previous":previous,"word":word,"count":count}),
        LearningHabit::Trigram {
            earlier,
            previous,
            word,
            count,
        } => {
            serde_json::json!({"type":"trigram","earlier":earlier,"previous":previous,"word":word,"count":count})
        }
        LearningHabit::PickTransition {
            previous_key,
            previous_value,
            key,
            value,
            count,
            updated_at,
        } => {
            serde_json::json!({"type":"pick","previous_code":previous_key,"previous_word":previous_value,"code":key,"word":value,"count":count,"updated_at":updated_at})
        }
        LearningHabit::TypoCount {
            typed,
            intended,
            accepted,
            updated_at,
        } => {
            serde_json::json!({"type":"typo","typed":typed,"intended":intended,"accepted":accepted,"updated_at":updated_at})
        }
        LearningHabit::AutocorrectSuppression {
            input,
            commits,
            updated_at,
        } => {
            serde_json::json!({"type":"suppression","input":input,"commits":commits,"updated_at":updated_at})
        }
        LearningHabit::PinnedCandidate {
            context,
            value,
            updated_at,
        } => {
            serde_json::json!({"type":"pin","context":context,"word":value,"updated_at":updated_at})
        }
    }
}

/// ABI 1.23 起。只读扫描 Engine 的输入习惯表，交给 Go 写入本地备份文件。
/// `skipped` 是日志中不适合写入备份格式的行数，学习表读取失败时整个调用失败。
///
/// # Safety
/// `paths` 按 `msime_engine_paths` 的 `struct_size` 约定可读，`callback` 在调用期间有效，`skipped` 可写一个 `uint64_t`。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_learning_habits(
    paths: *const msime_engine_paths,
    callback: msime_engine_learning_habit_callback,
    user_data: *mut c_void,
    skipped: *mut u64,
) -> i32 {
    guard(|| {
        let callback =
            callback.ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_NULL, "callback"))?;
        if skipped.is_null() {
            return Err(crate::abi::Failure::new(MSIME_ENGINE_NULL, "skipped"));
        }
        let paths = unsafe { runtime_paths(paths) }?;
        let _access = msime_engine::DictionaryAccess::try_session(
            Path::new(&paths.user_data),
            Path::new(&paths.dictionaries),
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access unavailable"))?
        .ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access busy"))?;
        let mut skipped_count = 0u64;
        let mut written_count = 0usize;
        msime_engine::stream_learning_habits(&paths, &mut |habit| {
            if !msime_engine::habit_is_storable(habit) {
                skipped_count = skipped_count.saturating_add(1);
                return true;
            }
            if written_count >= 500_000 {
                skipped_count = skipped_count.saturating_add(1);
                return true;
            }
            let Ok(line) = serde_json::to_vec(&learning_habit_json(habit)) else {
                return false;
            };
            written_count += 1;
            unsafe { callback(user_data, line.as_ptr(), line.len()) != 0 }
        })
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_FAILED, "habits read rejected"))?;
        unsafe {
            *skipped = skipped_count;
        }
        Ok(())
    })
}

fn dictionary_state_json(record: &msime_engine::DictionaryStateRecord) -> serde_json::Value {
    use msime_engine::DictionaryStateRecord;
    match record {
        DictionaryStateRecord::Entry {
            kind,
            key,
            value,
            weight,
            deleted,
            user_inserted,
            ..
        } => {
            let kind = match kind {
                msime_engine::PersonalDictionaryKind::Pinyin => "pinyin",
                msime_engine::PersonalDictionaryKind::Wubi => "wubi",
                msime_engine::PersonalDictionaryKind::Wubi98 => "wubi98",
                msime_engine::PersonalDictionaryKind::WubiXsj => "wubixsj",
                msime_engine::PersonalDictionaryKind::QuickPhrase => "quick",
                msime_engine::PersonalDictionaryKind::English => "english",
                msime_engine::PersonalDictionaryKind::Cantonese => "cantonese",
                _ => "unknown",
            };
            serde_json::json!({"type":"entry","kind":kind,"key":key,"value":value,"weight":weight,"deleted":deleted,"user_inserted":user_inserted})
        }
        DictionaryStateRecord::Position {
            context,
            key,
            value,
            position,
        } => {
            serde_json::json!({"type":"position","context":context,"key":key,"value":value,"position":position})
        }
        DictionaryStateRecord::Selection {
            context,
            key,
            value,
            count,
        } => {
            serde_json::json!({"type":"selection","context":context,"key":key,"value":value,"count":count})
        }
    }
}

/// ABI 1.24 起。只读扫描词库学习状态，交给 Go 生成本地快照记录。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_state_stream(
    paths: *const msime_engine_paths,
    callback: msime_engine_learning_habit_callback,
    user_data: *mut c_void,
) -> i32 {
    guard(|| {
        let callback =
            callback.ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_NULL, "callback"))?;
        let paths = unsafe { runtime_paths(paths) }?;
        let _access = msime_engine::DictionaryAccess::try_session(
            Path::new(&paths.user_data),
            Path::new(&paths.dictionaries),
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access unavailable"))?
        .ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access busy"))?;
        msime_engine::stream_dictionary_state(&paths, &mut |record| {
            let Ok(line) = serde_json::to_vec(&dictionary_state_json(record)) else {
                return false;
            };
            unsafe { callback(user_data, line.as_ptr(), line.len()) != 0 }
        })
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_FAILED, "dictionary read rejected"))?;
        Ok(())
    })
}

/// ABI 1.25 起。在独占维护窗口内合并 Go 交付的本地快照学习记录。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_state_merge(
    paths: *const msime_engine_paths,
    main_dictionary: u32,
    maximum_records: u32,
    callback: msime_engine_snapshot_record_callback,
    user_data: *mut c_void,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(crate::abi::Failure::new(MSIME_ENGINE_NULL, "output"));
        }
        if maximum_records == 0 {
            return Err(crate::abi::Failure::invalid("maximum_records"));
        }
        let callback =
            callback.ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_NULL, "callback"))?;
        let paths = unsafe { runtime_paths(paths) }?;
        let _access = msime_engine::DictionaryAccess::try_maintenance(
            Path::new(&paths.user_data),
            Path::new(&paths.dictionaries),
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access unavailable"))?
        .ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access busy"))?;
        let mut records = MergeRecords {
            callback,
            user_data,
            buffer: vec![0; SNAPSHOT_RECORD_BUFFER],
            done: false,
        };
        let merged = msime_engine::merge_dictionary_state_paths(
            &paths,
            main_dictionary != 0,
            &mut records,
            maximum_records as usize,
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_FAILED, "learning merge rejected"))?;
        let value = serde_json::json!({"merged":true,"entries":merged.entries,"positions":merged.positions,"selections":merged.selections,"kept":merged.kept,"skipped":merged.skipped});
        let text = serde_json::to_string(&value).map_err(|_| {
            crate::abi::Failure::new(MSIME_ENGINE_FAILED, "learning merge rejected")
        })?;
        unsafe { write_owned(output, text) };
        Ok(())
    })
}

/// ABI 1.26 起。在独占维护窗口内合并 Go 交付的输入习惯备份记录。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_learning_habits_merge(
    paths: *const msime_engine_paths,
    maximum_records: u32,
    callback: msime_engine_snapshot_record_callback,
    user_data: *mut c_void,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(crate::abi::Failure::new(MSIME_ENGINE_NULL, "output"));
        }
        if maximum_records == 0 {
            return Err(crate::abi::Failure::invalid("maximum_records"));
        }
        let callback =
            callback.ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_NULL, "callback"))?;
        let paths = unsafe { runtime_paths(paths) }?;
        let _access = msime_engine::DictionaryAccess::try_maintenance(
            Path::new(&paths.user_data),
            Path::new(&paths.dictionaries),
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access unavailable"))?
        .ok_or_else(|| crate::abi::Failure::new(MSIME_ENGINE_BUSY, "dictionary access busy"))?;
        let mut records = HabitMergeRecords {
            callback,
            user_data,
            buffer: vec![0; SNAPSHOT_RECORD_BUFFER],
            done: false,
        };
        let merged = msime_engine::merge_learning_habits_paths(
            &paths,
            maximum_records as usize,
            &mut records,
        )
        .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_FAILED, "habits merge rejected"))?;
        let value = serde_json::json!({"merged":true,"written":merged.written,"kept":merged.kept,"trimmed":merged.trimmed});
        let text = serde_json::to_string(&value)
            .map_err(|_| crate::abi::Failure::new(MSIME_ENGINE_FAILED, "habits merge rejected"))?;
        unsafe { write_owned(output, text) };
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
