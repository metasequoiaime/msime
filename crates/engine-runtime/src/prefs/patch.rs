//! 偏好补丁：没有 Go 也没有 client-core 的进程（iOS 键盘扩展、HarmonyOS、Windows TIP）改偏好时用它，与 client-core 的 `PreferencesStore::apply_patch` 和 `save` 在同一把锁下按修订号做比较并交换，三方交替写也不丢更新。
//!
//! [`apply_patch`] 的步骤：
//!
//! - 补丁是偏好对象（信封里的 `preferences`）上的 JSON 对象，规则与 client-core 的 `merge_preferences_patch` 相同：`null` 删除成员，对象递归合并，其他值（包括数组）整体替换。补丁的顶层出现 `format_version` 或 `revision` 时拒绝：信封只由存储维护，调用方误把整份信封当补丁传进来时不会把它们写进偏好对象。
//! - 在 `<dir>/preferences.lock` 上取独占锁（[`crate::support::lock`]，与 client-base `file_lock` 锁的是同一个文件、同一种锁），在锁里有上限地读出 `<dir>/preferences.json`，信封与 [`crate::prefs::reader`] 一样严格；修订号不等于 `expected_revision` 是 [`PatchError::Stale`]，什么也不写。
//! - 文件不在时是 [`PatchError::Missing`]：没有文件时读到的是本版本的出厂值，而一份只含补丁里几个键的文档读回来时缺的键取的是 serde 缺省值，不是版本的出厂值（例如五笔版的方案），所以不在这里建第一份文档；第一份文档由准备宿主时 client-core 的 `write_first_document` 或 Go 写下。
//! - 合并后的检查（任何一条不过是 [`PatchError::InvalidPatch`]，什么也不写）：
//!   - 类型化的打字字段（`TYPING_FIELD_KEYS` 里不是不透明的那些）随意改，合并结果最后整份交给 [`crate::prefs::reader`] 读一遍，打字字段的类型和取值范围与 reader 的校验相同，读不了是 [`PatchError::Invalid`]。
//!   - 其余的键（非打字字段、不透明的打字字段、本版本不认识的键）只能改成与盘上同形的值：键必须已经在盘上，标量的 JSON 类型不变（整数仍是整数，非负整数仍非负），对象不增不减成员，数组的每个元素与盘上数组的某个元素同形（盘上是空数组时只能仍是空数组）。删除这样的键也拒绝。理由见 10.3 节 G7：一份语法完好、schema 却不接受的文档不会被 client-core 的 `recover_malformed` 修复，每个宿主都读不到偏好；engine-runtime 没有完整的 schema，同形是它能核对的上限。
//!   - `usage_reporting_consent` 不能经补丁改：持续同意的元数据只由存储产生（client-core `save_locked`）。补丁改变了 `usage_reporting` 的取值时，合并结果里去掉 `usage_reporting_consent`：关掉时与 client-core 保存时清掉同意相同；打开时以前的同意不能被追认，client-core 下一次读同意（`usage_reporting_consent`）时从当时起建新的。
//!   - 读时迁移的三个标记 `smart_punctuation_migrated`、`translation_ai_migrated`、`keyboard_reranker_migrated` 不能经补丁改。盘上的标记还不为真时，那条迁移每次读都会重新执行，所以补丁也不能写它读写的键，写回盘上原值也不行（智能标点的四个开关；`translation_ai`、`translation_account`、`ai_assistant`、`tencent_tmt`、`niutrans`、`custom_translation`；`sentence_association`）：client-core 的 `apply_patch` 先迁移、再合并、再把标记写成真，这里不迁移，同样的补丁读回来的值会被迁移盖掉或者与 client-core 不同。改别的键时迁移的输入不变，两边读出的值相同。
//!   - 只增不减的 `fuzzy_pinyin.seeded`：盘上为真时合并后必须仍为真（client-core 保存时把它强制留为真，这里不改写，拒绝）。第一次打开模糊音（盘上没开过也没种过规则）的补丁必须同时把 `fuzzy_pinyin.seeded` 置为真：client-core 保存时会在这个转换上种下全部规则，这里不替调用方种。
//!   - 不能把更新的版本才认识的取值写进列表，与 client-core `apply_patch` 的 `newer_list_values` 检查相同（`preferences/patch.rs:28-41`）：补丁替换的 `touch_keyboard_schemes.enabled`、`fuzzy_pinyin.rules` 里有本版本不认识的元素，或者补丁替换的 `touch_keyboard_schemes.selected` 是本版本不认识的方案。client-core 只为这两个列表记更新版本的元素，两个都是打字字段，所以这一条与 client-core 完全相同；补丁整体替换列表时盘上那些更新版本的元素随之去掉，与 client-core 相同。
//! - 合并结果与盘上的偏好对象相同时保留修订号、什么也不写（与 client-core `save_locked` 内容相同时不落盘相同）。否则修订号加一，整份信封格式化输出（`to_vec_pretty`），写进 `<dir>` 里一个只有属主能进的暂存目录（0700）里的 0600 文件并 fsync，在那里经 [`crate::prefs::reader`] 读通后改名盖到 `<dir>/preferences.json`。暂存目录随后删掉；进程在中途被杀留下的暂存目录在一天后的下一次补丁时清掉。
//!
//! 与 client-core 保存有意不同的地方：
//!
//! - **不规范化。** client-core 保存时省略取出厂值的字段（各字段的 `skip_serializing_if`，以及 `document_for_disk` 省略默认的文本编辑面板排列）、把切换热键的别名归一、把双拼辅助码的触发方式归一、种模糊音规则；这里一律不做，文档里的值原样留着，补丁写的值原样写下。Go 或 Rust 下一次保存时会规范地重写整份文档。
//! - **不认识非打字字段。** 非打字字段只核对同形，不核对取值：同形而超出 client-core 取值范围的值（例如 `candidate_font_size` 为 999）照样写下，之后 client-core 读不了这份文档。client-core 的 `apply_patch` 还拒绝改本版本不认识的键，这里分不出未知键与非打字字段，未知键同形的改动照样接受。打字字段里 `wubi_candidate_selection` 与非打字字段 `word_character` 冲突的那一半检查与 reader 一样不做。
//! - **不做 Android 键位迁移。** client-core 的 `migrate_android_key_layout` 是另一次加锁、带期望修订号的显式写，不属于补丁。

use crate::prefs::edition::EditionTyping;
use crate::prefs::reader::{
    self, PreferencesDocument, ReadError, DOCUMENT_FILE, FORMAT_VERSION, LOCK_FILE,
    MAX_DOCUMENT_BYTES,
};
use crate::prefs::types::{FuzzyPinyinRule, StoredTouchKeyboardScheme};
use crate::prefs::typing::{TYPING_FIELDS_JSON, TYPING_FIELD_KEYS};
use crate::support::lock::{self, FileLock};
use serde::Deserialize;
use serde_json::{Map, Value};
use std::io;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::OnceLock;
use std::time::{Duration, SystemTime};

/// 暂存目录名的前缀；后面是进程号和进程内的序号。
const STAGING_PREFIX: &str = ".tmp-msime-preferences-patch-";
/// 暂存目录放了这么久还在，就是被中途杀掉的补丁留下的，与 client-core 清理暂存文件的时限相同。
const STALE_STAGING_AGE: Duration = Duration::from_secs(24 * 60 * 60);
/// 读时迁移的标记，和标记还不为真时那条迁移读写的键（与 [`crate::prefs::migrations`] 里对应的规则相同）。
const MIGRATION_MARKERS: [(&str, &[&str]); 3] = [
    (
        "smart_punctuation_migrated",
        &[
            "smart_punctuation",
            "smart_punctuation_repeat",
            "smart_punctuation_direct_digit",
            "smart_punctuation_direct_letter",
        ],
    ),
    (
        "translation_ai_migrated",
        &[
            "translation_ai",
            "translation_account",
            "ai_assistant",
            "tencent_tmt",
            "niutrans",
            "custom_translation",
        ],
    ),
    ("keyboard_reranker_migrated", &["sentence_association"]),
];

/// 一次补丁的结果。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Patched {
    /// 补丁之后文档的修订号；什么也没写时是原来的修订号。
    pub revision: u64,
    /// 是否写了文件。
    pub written: bool,
}

/// 补丁没有生效的原因；任何一种都什么也没写。
#[derive(Debug, thiserror::Error)]
pub enum PatchError {
    #[error(transparent)]
    Io(#[from] io::Error),
    /// 还没有偏好文档（见模块说明）。
    #[error("there is no preferences document to patch")]
    Missing,
    /// 盘上文档的修订号不是调用方期望的。
    #[error("the preferences revision has changed")]
    Stale,
    /// 补丁违反了模块说明里的一条规则。
    #[error("invalid preferences patch: {0}")]
    InvalidPatch(String),
    /// 盘上的文档读不了（大小、JSON、信封）。
    #[error("the stored preferences document cannot be read: {0}")]
    Unreadable(ReadError),
    /// 合并结果的打字字段 reader 读不了。
    #[error("the patched preferences are invalid: {0}")]
    Invalid(ReadError),
    #[error("preferences revision exhausted")]
    RevisionExhausted,
}

fn invalid(reason: impl Into<String>) -> PatchError {
    PatchError::InvalidPatch(reason.into())
}

/// 在 `directory` 的偏好文档上应用 `patch`，盘上的修订号必须是 `expected_revision`。见模块说明。
pub fn apply_patch(
    directory: &Path,
    expected_revision: u64,
    patch: &Value,
) -> Result<Patched, PatchError> {
    let Value::Object(changes) = patch else {
        return Err(invalid("the patch is not a JSON object"));
    };
    for key in ["format_version", "revision"] {
        if changes.contains_key(key) {
            return Err(invalid(format!("`{key}` belongs to the envelope")));
        }
    }
    if changes.contains_key("usage_reporting_consent") {
        return Err(invalid(
            "`usage_reporting_consent` is written by the store only",
        ));
    }
    msime_path_trust::reject_symlinked_components(directory)?;
    match std::fs::symlink_metadata(directory) {
        Ok(metadata) if metadata.is_dir() => {}
        Ok(_) => {
            return Err(io::Error::new(
                io::ErrorKind::InvalidInput,
                "preferences directory is not a real directory",
            )
            .into())
        }
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Err(PatchError::Missing),
        Err(error) => return Err(error.into()),
    }
    let _lock = FileLock::exclusive(lock::open_lock_file(&directory.join(LOCK_FILE))?)?;
    let bytes = read_document_bytes(directory)?.ok_or(PatchError::Missing)?;
    let current = decode_envelope(&bytes).map_err(PatchError::Unreadable)?;
    if current.revision != expected_revision {
        return Err(PatchError::Stale);
    }
    let disk = current.preferences;
    let mut merged = Value::Object(disk.clone());
    merge_preferences_patch(&mut merged, patch);
    let Value::Object(mut merged) = merged else {
        unreachable!("merging an object patch keeps an object");
    };
    check_changes(&disk, &merged, changes)?;
    if usage_reporting(&disk) != usage_reporting(&merged) {
        merged.remove("usage_reporting_consent");
    }
    if merged == disk {
        return Ok(Patched {
            revision: current.revision,
            written: false,
        });
    }
    let revision = current
        .revision
        .checked_add(1)
        .ok_or(PatchError::RevisionExhausted)?;
    let document = PreferencesDocument {
        format_version: FORMAT_VERSION,
        revision,
        preferences: merged,
    };
    let bytes = serde_json::to_vec_pretty(&document)
        .map_err(|error| PatchError::Invalid(ReadError::Json(error)))?;
    sweep_stale_staging(directory);
    publish(directory, &bytes)?;
    Ok(Patched {
        revision,
        written: true,
    })
}

/// JSON Merge Patch 的对象递归合并规则，与 client-core 的 `merge_preferences_patch` 相同：`null` 删除成员，其他值替换成员。
fn merge_preferences_patch(target: &mut Value, patch: &Value) {
    let Value::Object(changes) = patch else {
        *target = patch.clone();
        return;
    };
    if !target.is_object() {
        *target = Value::Object(Map::new());
    }
    let Value::Object(fields) = target else {
        unreachable!("target was just made an object");
    };
    for (key, value) in changes {
        if value.is_null() {
            fields.remove(key);
        } else {
            merge_preferences_patch(fields.entry(key.clone()).or_insert(Value::Null), value);
        }
    }
}

/// 补丁是否替换了 `path` 处的值（而不是在它下面合并），与 client-core 的 `patch_replaces_path` 相同。
fn patch_replaces_path(patch: &Value, path: &[&str]) -> bool {
    let mut node = patch;
    for segment in path {
        let Value::Object(fields) = node else {
            return true;
        };
        let Some(next) = fields.get(*segment) else {
            return false;
        };
        node = next;
    }
    !node.is_object()
}

/// 类型化的打字字段：`TYPING_FIELD_KEYS` 里不是不透明的那些。
fn is_typed_typing_key(key: &str) -> bool {
    static OPAQUE: OnceLock<Vec<String>> = OnceLock::new();
    let opaque = OPAQUE.get_or_init(|| {
        #[derive(Deserialize)]
        struct Field {
            key: String,
            #[serde(default)]
            opaque: bool,
        }
        #[derive(Deserialize)]
        struct Document {
            fields: Vec<Field>,
        }
        serde_json::from_str::<Document>(TYPING_FIELDS_JSON)
            .expect("shared/contracts/preferences/typing-fields.json is valid")
            .fields
            .into_iter()
            .filter(|field| field.opaque)
            .map(|field| field.key)
            .collect()
    });
    TYPING_FIELD_KEYS.contains(&key) && !opaque.iter().any(|opaque| opaque == key)
}

/// 合并结果相对盘上文档的检查（见模块说明）。
fn check_changes(
    disk: &Map<String, Value>,
    merged: &Map<String, Value>,
    changes: &Map<String, Value>,
) -> Result<(), PatchError> {
    for key in changes.keys() {
        let (old, new) = (disk.get(key), merged.get(key));
        if old == new || is_typed_typing_key(key) {
            continue;
        }
        match (old, new) {
            (Some(old), Some(new)) if conforms(new, old) => {}
            (None, _) => {
                return Err(invalid(format!(
                    "`{key}` is not a typing preference and is not in the stored document"
                )))
            }
            _ => {
                return Err(invalid(format!(
                    "`{key}` is not a typing preference and the patch changes its shape"
                )))
            }
        }
    }
    for (marker, keys) in MIGRATION_MARKERS {
        if disk.get(marker) != merged.get(marker) {
            return Err(invalid(format!("`{marker}` is written by the store only")));
        }
        if disk.get(marker) == Some(&Value::Bool(true)) {
            continue;
        }
        // Even a patch that writes the stored value back differs from client-core here: client-core merges it onto the migrated value and marks the migration done.
        if let Some(key) = keys.iter().find(|key| changes.contains_key(**key)) {
            return Err(invalid(format!(
                "`{key}` waits for the `{marker}` read migration; Go or Rust must save the document first"
            )));
        }
    }
    let fuzzy = |document: &Map<String, Value>, member: &str| {
        document
            .get("fuzzy_pinyin")
            .and_then(|fuzzy| fuzzy.get(member))
            == Some(&Value::Bool(true))
    };
    if fuzzy(disk, "seeded") && !fuzzy(merged, "seeded") {
        return Err(invalid("`fuzzy_pinyin.seeded` cannot be cleared"));
    }
    if fuzzy(merged, "enabled")
        && !fuzzy(disk, "enabled")
        && !fuzzy(disk, "seeded")
        && !fuzzy(merged, "seeded")
    {
        return Err(invalid(
            "turning fuzzy pinyin on for the first time must mark `fuzzy_pinyin.seeded`",
        ));
    }
    let merged = Value::Object(merged.clone());
    let patch = Value::Object(changes.clone());
    let newer_lists: [(&[&str], IsNewerValue); 2] = [
        (
            &["touch_keyboard_schemes", "enabled"],
            StoredTouchKeyboardScheme::is_newer,
        ),
        (&["fuzzy_pinyin", "rules"], is_newer_fuzzy_pinyin_rule),
    ];
    for (path, is_newer) in newer_lists {
        let list = path.iter().try_fold(&merged, |node, key| node.get(*key));
        if let Some(Value::Array(elements)) = list {
            if elements.iter().any(is_newer) && patch_replaces_path(&patch, path) {
                return Err(invalid(format!(
                    "`{}` holds a value this version does not know",
                    path.join(".")
                )));
            }
        }
    }
    if let Some(selected) = merged.pointer("/touch_keyboard_schemes/selected") {
        if StoredTouchKeyboardScheme::is_newer(selected)
            && patch_replaces_path(&patch, &["touch_keyboard_schemes", "selected"])
        {
            return Err(invalid(
                "`touch_keyboard_schemes.selected` is a scheme this version does not know",
            ));
        }
    }
    Ok(())
}

/// 判断列表里的一个元素是不是更新的版本写下的取值，与 client-core 的 `IsNewerValue` 相同。
type IsNewerValue = fn(&Value) -> bool;

/// 与 client-core 的 `is_newer_fuzzy_pinyin_rule` 相同。
fn is_newer_fuzzy_pinyin_rule(value: &Value) -> bool {
    value.is_string() && FuzzyPinyinRule::deserialize(value).is_err()
}

/// `usage_reporting` 的取值；缺键时是它的 serde 缺省值（开）。
fn usage_reporting(preferences: &Map<String, Value>) -> Option<bool> {
    match preferences.get("usage_reporting") {
        None => Some(true),
        Some(value) => value.as_bool(),
    }
}

/// `new` 与盘上的 `old` 同形（见模块说明）。
fn conforms(new: &Value, old: &Value) -> bool {
    match (new, old) {
        (Value::Null, Value::Null) | (Value::Bool(_), Value::Bool(_)) => true,
        (Value::String(_), Value::String(_)) => true,
        (Value::Number(new), Value::Number(old)) => {
            if old.is_u64() {
                new.is_u64()
            } else if old.is_i64() {
                new.is_i64()
            } else {
                true
            }
        }
        (Value::Array(new), Value::Array(old)) => new
            .iter()
            .all(|element| old.iter().any(|stored| conforms(element, stored))),
        (Value::Object(new), Value::Object(old)) => {
            new.len() == old.len()
                && new
                    .iter()
                    .all(|(key, value)| old.get(key).is_some_and(|stored| conforms(value, stored)))
        }
        _ => false,
    }
}

/// 偏好文件的原始字节，文件不在时为 `None`；与 reader 的读法相同。
fn read_document_bytes(directory: &Path) -> Result<Option<Vec<u8>>, PatchError> {
    let path = directory.join(DOCUMENT_FILE);
    let metadata = match std::fs::symlink_metadata(&path) {
        Ok(metadata) => metadata,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error.into()),
    };
    if !metadata.file_type().is_file() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "preferences document is not a regular file",
        )
        .into());
    }
    let file = crate::support::bounded_file::open_private(&path)?;
    // `bounded_file::read` reports only the byte limit as InvalidData.
    match crate::support::bounded_file::read(file, MAX_DOCUMENT_BYTES) {
        Ok(bytes) => Ok(Some(bytes)),
        Err(error) if error.kind() == io::ErrorKind::InvalidData => {
            Err(PatchError::Unreadable(ReadError::DocumentTooLarge))
        }
        Err(error) => Err(error.into()),
    }
}

/// 盘上的信封，与 reader 一样严格：不认识的信封键拒绝，`format_version` 必须是 1，`preferences` 必须是对象。
fn decode_envelope(bytes: &[u8]) -> Result<PreferencesDocument, ReadError> {
    #[derive(Deserialize)]
    #[serde(deny_unknown_fields)]
    struct Envelope {
        format_version: u32,
        revision: u64,
        preferences: Value,
    }
    let envelope: Envelope = serde_json::from_slice(bytes)?;
    if envelope.format_version != FORMAT_VERSION {
        return Err(ReadError::UnsupportedFormat);
    }
    let Value::Object(preferences) = envelope.preferences else {
        return Err(ReadError::NotAnObject);
    };
    Ok(PreferencesDocument {
        format_version: envelope.format_version,
        revision: envelope.revision,
        preferences,
    })
}

/// 把 `bytes` 写进暂存目录、经 reader 读通后改名盖到 `<directory>/preferences.json`。调用方持有偏好锁。
fn publish(directory: &Path, bytes: &[u8]) -> Result<(), PatchError> {
    let staging = create_staging_directory(directory)?;
    let staged = staging.join(DOCUMENT_FILE);
    let result = write_staged(&staged, bytes)
        .map_err(PatchError::from)
        .and_then(|()| {
            reader::read(&staging, Some(EditionTyping::FULL_ID)).map_err(PatchError::Invalid)
        })
        .and_then(|_| std::fs::rename(&staged, directory.join(DOCUMENT_FILE)).map_err(Into::into));
    remove_staging(&staging);
    result
}

fn create_staging_directory(directory: &Path) -> io::Result<PathBuf> {
    static COUNTER: AtomicU64 = AtomicU64::new(0);
    loop {
        let staging = directory.join(format!(
            "{STAGING_PREFIX}{}-{}",
            std::process::id(),
            COUNTER.fetch_add(1, Ordering::Relaxed)
        ));
        let builder = std::fs::DirBuilder::new();
        #[cfg(unix)]
        let builder = {
            use std::os::unix::fs::DirBuilderExt;
            let mut builder = builder;
            builder.mode(0o700);
            builder
        };
        match builder.create(&staging) {
            Ok(()) => return Ok(staging),
            Err(error) if error.kind() == io::ErrorKind::AlreadyExists => continue,
            Err(error) => return Err(error),
        }
    }
}

fn write_staged(path: &Path, bytes: &[u8]) -> io::Result<()> {
    use std::io::Write;

    let mut options = std::fs::OpenOptions::new();
    options.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options
            .mode(0o600)
            .custom_flags(libc::O_NOFOLLOW | libc::O_CLOEXEC);
    }
    let mut file = options.open(path)?;
    file.write_all(bytes)?;
    file.sync_all()
}

/// 删掉暂存目录和 reader 在里面建的锁文件；删不掉就留着，等一天后的清理。
fn remove_staging(staging: &Path) {
    for name in [DOCUMENT_FILE, LOCK_FILE] {
        let _ = std::fs::remove_file(staging.join(name));
    }
    let _ = std::fs::remove_dir(staging);
}

/// 清掉中途被杀的补丁留下、放了一天以上的暂存目录。
fn sweep_stale_staging(directory: &Path) {
    let Ok(entries) = std::fs::read_dir(directory) else {
        return;
    };
    let now = SystemTime::now();
    for entry in entries.flatten() {
        if !entry
            .file_name()
            .to_str()
            .is_some_and(|name| name.starts_with(STAGING_PREFIX))
        {
            continue;
        }
        let path = entry.path();
        let Ok(metadata) = std::fs::symlink_metadata(&path) else {
            continue;
        };
        let abandoned = metadata
            .modified()
            .ok()
            .and_then(|modified| now.duration_since(modified).ok())
            .is_some_and(|age| age >= STALE_STAGING_AGE);
        if metadata.is_dir() && abandoned {
            remove_staging(&path);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn merge_follows_client_cores_rule() {
        let mut target = json!({"a": {"b": 1, "c": [1, 2]}, "d": true, "e": 5});
        merge_preferences_patch(
            &mut target,
            &json!({"a": {"b": null, "c": [3], "n": {"x": 1}}, "d": null, "e": {"y": 2}}),
        );
        assert_eq!(
            target,
            json!({"a": {"c": [3], "n": {"x": 1}}, "e": {"y": 2}})
        );
    }

    #[test]
    fn replaced_paths_match_client_core() {
        let patch = json!({"touch_keyboard_schemes": {"enabled": ["a"]}, "fuzzy_pinyin": 1});
        assert!(patch_replaces_path(
            &patch,
            &["touch_keyboard_schemes", "enabled"]
        ));
        assert!(!patch_replaces_path(
            &patch,
            &["touch_keyboard_schemes", "selected"]
        ));
        assert!(patch_replaces_path(&patch, &["fuzzy_pinyin", "rules"]));
        assert!(!patch_replaces_path(&json!({}), &["fuzzy_pinyin", "rules"]));
    }

    #[test]
    fn conforming_values_keep_their_shape() {
        assert!(conforms(&json!(3), &json!(1)));
        assert!(!conforms(&json!(-3), &json!(1)));
        assert!(!conforms(&json!(1.5), &json!(1)));
        assert!(conforms(&json!(1), &json!(1.5)));
        assert!(!conforms(&json!("1"), &json!(1)));
        assert!(conforms(&json!([]), &json!([])));
        assert!(!conforms(&json!(["a"]), &json!([])));
        assert!(conforms(&json!(["b", "c"]), &json!(["a"])));
        assert!(!conforms(&json!([1]), &json!(["a"])));
        assert!(conforms(&json!({"a": "y"}), &json!({"a": "x"})));
        assert!(!conforms(&json!({"a": "y", "b": 1}), &json!({"a": "x"})));
        assert!(!conforms(&json!({}), &json!({"a": "x"})));
        assert!(conforms(
            &json!([{"k": "y"}, {"k": "z"}]),
            &json!([{"k": "x"}])
        ));
    }

    #[test]
    fn opaque_keys_are_not_typed() {
        assert!(is_typed_typing_key("scheme"));
        assert!(is_typed_typing_key("fuzzy_pinyin"));
        assert!(!is_typed_typing_key("plugins"));
        assert!(!is_typed_typing_key("usage_reporting_consent"));
        assert!(!is_typed_typing_key("candidate_font_size"));
    }
}
