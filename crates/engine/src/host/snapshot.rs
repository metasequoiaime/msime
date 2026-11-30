//! 产品词库快照的学习数据投影和代次合并。

use std::collections::HashSet;

use serde_json::{json, Value};
use sha2::{Digest, Sha256};

use crate::user_dictionary::{habits, state};
use crate::{DictionaryStateRecord as Record, PersonalDictionaryKind as Kind, RuntimePaths};

use super::options::runtime_paths;
use super::EngineOptions;
use habits::LearningHabit;

const MAX_SNAPSHOT_BYTES: usize = 512 * 1024 * 1024;
const MAX_HABITS_BYTES: usize = 256 * 1024 * 1024;
const MERGE_FAILED: &str = "snapshot learning merge failed";

/// 云端快照暂不包含的新世纪五笔。云端导出跳过，下载时原样携带。
pub const LOCAL_ONLY_KINDS: [Kind; 1] = [Kind::WubiXsj];

/// 快照词条的标识由三个字段经制表符连接后的 SHA-256 前 16 字节组成。
pub fn record_id(kind: &str, code: &str, word: &str) -> String {
    let mut digest = Sha256::new();
    digest.update(kind.as_bytes());
    digest.update(b"\t");
    digest.update(code.as_bytes());
    digest.update(b"\t");
    digest.update(word.as_bytes());
    hex::encode(&digest.finalize()[..16])
}

/// 词库快照支持的单个文本字段不能含换行、制表符或 NUL。
pub fn snapshot_safe(text: &str) -> bool {
    !text
        .bytes()
        .any(|byte| matches!(byte, 0 | b'\t' | b'\n' | b'\r'))
}

fn kind_name(kind: Kind) -> Option<&'static str> {
    Some(match kind {
        Kind::Pinyin => "pinyin",
        Kind::Wubi => "wubi",
        Kind::Wubi98 => "wubi98",
        Kind::WubiXsj => "wubixsj",
        Kind::QuickPhrase => "quick",
        Kind::English => "english",
        _ => return None,
    })
}

fn project(record: &Record) -> Option<Record> {
    let fits = |text: &str, maximum: usize| {
        !text.is_empty() && text.len() <= maximum && snapshot_safe(text)
    };
    let fits_context = |context: &str, key: &str, value: &str| {
        fits(context, 512)
            && fits(key, 512)
            && fits(value, 2048)
            && context.len() + key.len() + value.len() <= 2048
    };
    match record {
        Record::Entry {
            kind,
            key,
            value,
            weight,
            deleted,
            user_inserted,
            ..
        } if kind_name(*kind).is_some() && fits(key, 512) && fits(value, 2048) => {
            Some(Record::Entry {
                kind: *kind,
                key: key.clone(),
                value: value.clone(),
                display: if *kind == Kind::English && !deleted {
                    value.clone()
                } else {
                    String::new()
                },
                weight: (*weight).clamp(i64::from(!deleted), 100_000_000),
                deleted: *deleted,
                user_inserted: *user_inserted,
            })
        }
        Record::Position {
            context,
            key,
            value,
            position,
        } if fits_context(context, key, value) && (1..=5).contains(position) => {
            Some(record.clone())
        }
        Record::Selection {
            context,
            key,
            value,
            count,
        } if !context.starts_with(crate::cantonese::learning::SELECTION_CONTEXT_PREFIX)
            && fits_context(context, key, value) =>
        {
            Some(Record::Selection {
                context: context.clone(),
                key: key.clone(),
                value: value.clone(),
                count: (*count).clamp(0, 10),
            })
        }
        _ => None,
    }
}

/// 一次日志读取投影出的快照记录和被格式限制跳过的行数。
#[derive(Default)]
pub struct SnapshotLearning {
    pub rows: Vec<Record>,
    pub skipped: usize,
}

fn collect_learning(paths: &RuntimePaths, budget: usize) -> crate::Result<SnapshotLearning> {
    let mut result = SnapshotLearning::default();
    state::stream_dictionary_state(paths, &mut |record| {
        if matches!(
            record,
            Record::Entry {
                user_inserted: true,
                deleted: false,
                ..
            }
        ) {
            return true;
        }
        if result.rows.len() < budget {
            if let Some(record) = project(record) {
                result.rows.push(record);
                return true;
            }
        }
        result.skipped += 1;
        true
    })?;
    Ok(result)
}

/// 读取供快照导出的全部学习记录，保持日志的类别顺序。
pub fn learning_records(options: &EngineOptions, budget: usize) -> crate::Result<SnapshotLearning> {
    let result = collect_learning(&runtime_paths(options), budget);
    crate::user_dictionary::journal::release_thread_journal();
    result
}

/// 把已投影的单条学习记录编码为词库快照行。
pub fn learning_json(record: &Record, revision: i64, updated_at: &str) -> Value {
    match record {
        Record::Entry {
            kind,
            key,
            value,
            weight,
            deleted,
            user_inserted,
            ..
        } => {
            let kind = kind_name(*kind).expect("已投影的词库种类");
            json!({"type": "overlay", "deleted": deleted, "data": {
                "id": record_id(kind, key, value), "kind": kind, "code": key, "word": value,
                "weight": weight, "revision": revision, "updated_at": updated_at,
                "user_inserted": user_inserted,
            }})
        }
        Record::Position {
            context,
            key,
            value,
            position,
        } => json!({"type": "position", "data": {
            "context": context, "code": key, "word": value, "position": position,
        }}),
        Record::Selection {
            context,
            key,
            value,
            count,
        } => json!({"type": "selection", "data": {
            "context": context, "code": key, "word": value, "count": count,
        }}),
    }
}
/// 一条输入习惯写成的那一行（不含 `\n`）。
pub fn habit_json(habit: &LearningHabit) -> Value {
    match habit {
        LearningHabit::Bigram {
            previous,
            word,
            count,
        } => json!({"type": "bigram", "previous": previous, "word": word, "count": count}),
        LearningHabit::Trigram {
            earlier,
            previous,
            word,
            count,
        } => json!({
            "type": "trigram", "earlier": earlier, "previous": previous, "word": word, "count": count,
        }),
        LearningHabit::PickTransition {
            previous_key,
            previous_value,
            key,
            value,
            count,
            updated_at,
        } => json!({
            "type": "pick",
            "previous_code": previous_key,
            "previous_word": previous_value,
            "code": key,
            "word": value,
            "count": count,
            "updated_at": updated_at,
        }),
        LearningHabit::TypoCount {
            typed,
            intended,
            accepted,
            updated_at,
        } => json!({
            "type": "typo", "typed": typed, "intended": intended, "accepted": accepted, "updated_at": updated_at,
        }),
        LearningHabit::AutocorrectSuppression {
            input,
            commits,
            updated_at,
        } => {
            json!({"type": "suppression", "input": input, "commits": commits, "updated_at": updated_at})
        }
        LearningHabit::PinnedCandidate {
            context,
            value,
            updated_at,
        } => json!({"type": "pin", "context": context, "word": value, "updated_at": updated_at}),
    }
}

fn check_encoded_size(
    header: Value,
    lines: impl Iterator<Item = Value>,
    records: usize,
    bound: usize,
    error: &'static str,
) -> Result<(), &'static str> {
    let footer = json!({"type": "footer", "records": records, "sha256": "0".repeat(64)});
    let mut bytes = header.to_string().len() + footer.to_string().len() + 2;
    for line in lines {
        bytes += line.to_string().len() + 1;
        if bytes > bound {
            return Err(error);
        }
    }
    Ok(())
}

/// 把应保留的状态写入尚未发布的代次。调用方持有活动代次的独占维护租约，并已关闭缓存连接。
/// 粤语词始终保留，云端换入还保留新世纪五笔、其余学习调权、删除、选词计数和输入习惯。
pub fn carry_learning(
    active: &RuntimePaths,
    staged: &RuntimePaths,
    schemes: crate::SchemeSet,
    keep_local_learning: bool,
) -> Result<(), &'static str> {
    let mut cantonese = Vec::new();
    let read = state::stream_dictionary_state(active, &mut |record| {
        if matches!(
            record,
            Record::Entry {
                kind: Kind::Cantonese,
                deleted: false,
                ..
            }
        ) {
            cantonese.push(record.clone());
        }
        true
    });
    if read.is_ok() && !cantonese.is_empty() {
        state::add_cantonese_words(staged, &cantonese)
            .map_err(|_| "snapshot cantonese carry failed")?;
    }
    if !keep_local_learning {
        return Ok(());
    }

    let main_dictionary = schemes.reads_main_dictionary();
    state::carry_dictionary_rows(active, staged, main_dictionary, &LOCAL_ONLY_KINDS)
        .map_err(|_| MERGE_FAILED)?;
    // 与旧快照文件相同，读取失败跳过整个类别，输出超出格式容量时拒绝换入。
    if let Ok(learning) = collect_learning(active, state::DEFAULT_MAXIMUM_RECORDS - 1) {
        if !learning.rows.is_empty() {
            let mut slots = HashSet::new();
            for row in &learning.rows {
                if let Record::Position {
                    context, position, ..
                } = row
                {
                    if !slots.insert((context, position)) {
                        return Err("invalid snapshot document");
                    }
                }
            }
            let records = learning.rows.len();
            check_encoded_size(
                json!({"type": "header", "format": "msime-dictionary-snapshot", "version": 1, "revision": 1}),
                learning
                    .rows
                    .iter()
                    .map(|row| learning_json(row, 1, "2000-01-01T00:00:00Z")),
                records + 1,
                MAX_SNAPSHOT_BYTES,
                "invalid snapshot document",
            )?;
            state::merge_dictionary_state(
                staged,
                main_dictionary,
                &mut learning.rows.into_iter().map(Ok),
                records,
            )
            .map_err(|_| MERGE_FAILED)?;
        }
    }
    let mut rows = Vec::new();
    let read = habits::stream_learning_habits(active, &mut |habit| {
        if habits::habit_is_storable(habit) {
            rows.push(habit.clone());
        }
        true
    });
    if read.is_ok() && !rows.is_empty() {
        let records = rows.len();
        check_encoded_size(
            json!({"type": "header", "format": "msime-learning-habits", "version": 1}),
            rows.iter().map(habit_json),
            records,
            MAX_HABITS_BYTES,
            MERGE_FAILED,
        )?;
        habits::merge_learning_habits(staged, &mut rows.into_iter().map(Ok), records)
            .map_err(|_| MERGE_FAILED)?;
    }
    // 两份各自合法的状态合并后仍可能超过总量上限。
    state::dictionary_state_revision(staged).map_err(|_| MERGE_FAILED)?;
    Ok(())
}

/// 旧宿主用原有会话选项调用同一份学习合并。
pub fn carry_learning_for_host(
    active: &EngineOptions,
    staged: &EngineOptions,
    keep_local_learning: bool,
) -> Result<(), &'static str> {
    carry_learning(
        &runtime_paths(active),
        &runtime_paths(staged),
        staged.enabled_schemes,
        keep_local_learning,
    )
}
