//! ABI 1.21：词库维护原语，业务编排由 Go 持有。

use std::ffi::c_char;
use std::path::Path;

use msime_engine::host::EngineOptions;
use msime_engine::{DictionaryAccess, PersonalDictionaryEntry};
use serde::{Deserialize, Serialize};

use crate::abi::{guard, input_str, msime_engine_dictionary_writer, write_owned, Failure, Outcome};
use crate::dictionary_read::{options, Paths};
use crate::dictionary_request::{kind, kind_name};
use crate::{MSIME_ENGINE_BUSY, MSIME_ENGINE_FAILED, MSIME_ENGINE_STORAGE};

const PATH_LIMIT: usize = 64 * 1024;
const WRITE_LIMIT: usize = (1 << 20) + 1_200_000;

#[derive(Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct Entry {
    kind: String,
    key: String,
    value: String,
    weight: i64,
}

impl Entry {
    fn into_engine(self) -> Outcome<PersonalDictionaryEntry> {
        Ok(PersonalDictionaryEntry {
            kind: kind(&self.kind).ok_or_else(|| Failure::invalid("unknown dictionary kind"))?,
            key: self.key,
            value: self.value,
            weight: self.weight,
        })
    }
    fn from_engine(entry: PersonalDictionaryEntry) -> Self {
        Self {
            kind: kind_name(entry.kind).into(),
            key: entry.key,
            value: entry.value,
            weight: entry.weight,
        }
    }
}

#[derive(Deserialize)]
#[serde(tag = "operation", rename_all = "snake_case", deny_unknown_fields)]
enum EntryRequest {
    Validate { entry: Entry, previous: bool },
    Normalize { key: String, syllables: usize },
    Pronunciation { paths: Paths, word: String },
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Edit {
    previous: Option<Entry>,
    replacement: Option<Entry>,
    request_id: String,
}

#[derive(Deserialize)]
#[serde(tag = "operation", rename_all = "snake_case", deny_unknown_fields)]
enum WriteRequest {
    Edit {
        edit: Edit,
    },
    Bundled {
        previous: Entry,
        weight: Option<i64>,
        request_id: String,
    },
    Batch {
        edits: Vec<Edit>,
    },
    Reset,
}

struct Writer {
    options: EngineOptions,
    _access: DictionaryAccess,
}

unsafe fn document<'a>(data: *const c_char, length: usize, limit: usize) -> Outcome<&'a str> {
    if data.is_null() {
        return Err(Failure::null("dictionary document"));
    }
    if length > limit {
        return Err(Failure::invalid("dictionary document too large"));
    }
    unsafe { input_str(data, length, "dictionary document") }
}

fn encode(output: *mut *mut c_char, value: impl Serialize) -> Outcome<()> {
    let encoded = serde_json::to_string(&value)
        .map_err(|_| Failure::new(MSIME_ENGINE_FAILED, "dictionary response unavailable"))?;
    // 输出的可写范围由各导出函数的调用方保证。
    unsafe { write_owned(output, encoded) };
    Ok(())
}

/// ABI 1.21 起。调用既有 Engine 校验、拼音切分或工作代次读音，不编排业务、不修改词库。
/// validate 返回 `{entry,problem}`，problem 仅为 Engine 固定校验原因；其他操作返回字符串。
/// 输出用 `msime_engine_string_free` 释放。
/// # Safety
/// request 指向 length 个可读 UTF-8 字节，output 可写一个指针；失败不修改输出。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_entry(
    request: *const c_char,
    length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if output.is_null() {
            return Err(Failure::null("output"));
        }
        let request: EntryRequest =
            serde_json::from_str(unsafe { document(request, length, WRITE_LIMIT) }?)
                .map_err(|_| Failure::invalid("invalid dictionary entry request"))?;
        match request {
            EntryRequest::Validate { entry, previous } => {
                let entry = entry.into_engine()?;
                let result = if previous {
                    msime_engine::host::dictionary_validate_previous(&entry)
                } else {
                    msime_engine::host::dictionary_validate(&entry)
                };
                #[derive(Serialize)]
                struct Validated {
                    entry: Option<Entry>,
                    problem: Option<String>,
                }
                let result = match result {
                    Ok(entry) => Validated {
                        entry: Some(Entry::from_engine(entry)),
                        problem: None,
                    },
                    Err(error) => Validated {
                        entry: None,
                        problem: Some(error.to_string()),
                    },
                };
                encode(output, result)
            }
            EntryRequest::Normalize { key, syllables } => {
                if key.len() > 512 || syllables > 128 {
                    return Err(Failure::invalid("dictionary pinyin request too large"));
                }
                encode(
                    output,
                    msime_engine::host::normalize_full_pinyin(&key, syllables),
                )
            }
            EntryRequest::Pronunciation { paths, word } => {
                if word.len() > 1024 {
                    return Err(Failure::invalid("dictionary word too large"));
                }
                encode(
                    output,
                    msime_engine::host::hanzi_to_pinyin(&options(paths)?, &word),
                )
            }
        }
    })
}

/// ABI 1.21 起。由路径和方案集合创建独占维护窗口，Go 完成前置校验后再打开。
/// 窗口存活期间共享会话及另一维护请求均被拒绝。
/// # Safety
/// paths 指向 length 个可读 UTF-8 字节，writer 可写一个指针；失败不修改输出。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_writer_open(
    paths: *const c_char,
    length: usize,
    writer: *mut *mut msime_engine_dictionary_writer,
) -> i32 {
    guard(|| {
        if writer.is_null() {
            return Err(Failure::null("writer"));
        }
        let paths: Paths = serde_json::from_str(unsafe { document(paths, length, PATH_LIMIT) }?)
            .map_err(|_| Failure::invalid("invalid dictionary paths"))?;
        let options = options(paths)?;
        let access = DictionaryAccess::try_maintenance(
            Path::new(&options.user_data),
            Path::new(&options.dictionaries),
        )
        .map_err(|_| Failure::new(MSIME_ENGINE_STORAGE, "dictionary access unavailable"))?
        .ok_or_else(|| Failure::new(MSIME_ENGINE_BUSY, "dictionary maintenance busy"))?;
        let owned = Box::new(Writer {
            options,
            _access: access,
        });
        unsafe { writer.write(Box::into_raw(owned).cast()) };
        Ok(())
    })
}

/// ABI 1.21 起。在维护窗口内调用个人编辑、内置权重、最多 128 项批量事务或 Engine 重置。
/// 单项成功返回 true；批量外层提交后返回逐项布尔值，整块失败返回 STORAGE，交 Go 决定重试。
/// # Safety
/// writer 是存活句柄，调用不得并发或与 close 重叠；request 可读 length 字节，output 可写一个指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_writer_apply(
    writer: *mut msime_engine_dictionary_writer,
    request: *const c_char,
    length: usize,
    output: *mut *mut c_char,
) -> i32 {
    guard(|| {
        if writer.is_null() || output.is_null() {
            return Err(Failure::null("dictionary writer"));
        }
        let request: WriteRequest =
            serde_json::from_str(unsafe { document(request, length, WRITE_LIMIT) }?)
                .map_err(|_| Failure::invalid("invalid dictionary write request"))?;
        let writer = unsafe { &*writer.cast::<Writer>() };
        let failed = |_| Failure::new(MSIME_ENGINE_STORAGE, "dictionary write rejected");
        match request {
            WriteRequest::Edit { edit } => {
                let previous = edit.previous.map(Entry::into_engine).transpose()?;
                let replacement = edit.replacement.map(Entry::into_engine).transpose()?;
                msime_engine::host::dictionary_edit(
                    &writer.options,
                    previous.as_ref(),
                    replacement.as_ref(),
                    &edit.request_id,
                )
                .map_err(failed)?;
                encode(output, true)
            }
            WriteRequest::Bundled {
                previous,
                weight,
                request_id,
            } => {
                msime_engine::host::dictionary_edit_bundled(
                    &writer.options,
                    &previous.into_engine()?,
                    weight,
                    &request_id,
                )
                .map_err(failed)?;
                encode(output, true)
            }
            WriteRequest::Batch { edits } => {
                if edits.len() > 128 {
                    return Err(Failure::invalid("dictionary batch too large"));
                }
                let edits = edits
                    .into_iter()
                    .map(|edit| {
                        Ok((
                            edit.previous.map(Entry::into_engine).transpose()?,
                            edit.replacement.map(Entry::into_engine).transpose()?,
                            edit.request_id,
                        ))
                    })
                    .collect::<Outcome<Vec<_>>>()?;
                let borrowed = edits
                    .iter()
                    .map(
                        |(previous, replacement, request_id)| msime_engine::host::DictionaryEdit {
                            previous: previous.as_ref(),
                            replacement: replacement.as_ref(),
                            request_id,
                            preserve_existing: false,
                        },
                    )
                    .collect::<Vec<_>>();
                let outcomes =
                    msime_engine::host::dictionary_edit_batch(&writer.options, &borrowed)
                        .map_err(failed)?;
                encode(
                    output,
                    outcomes
                        .into_iter()
                        .map(|result| result.is_ok())
                        .collect::<Vec<_>>(),
                )
            }
            WriteRequest::Reset => {
                msime_engine::host::reset_learned_data(&writer.options).map_err(failed)?;
                encode(output, true)
            }
        }
    })
}

/// ABI 1.21 起。释放维护窗口，不删除稳定锁文件。
/// # Safety
/// writer 是本库 open 返回且尚未 close 的句柄，调用期间无其他操作。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_dictionary_writer_close(
    writer: *mut msime_engine_dictionary_writer,
) -> i32 {
    guard(|| {
        if writer.is_null() {
            return Err(Failure::null("writer"));
        }
        drop(unsafe { Box::from_raw(writer.cast::<Writer>()) });
        Ok(())
    })
}
