//! `K` mode (quick_phrase_query.cpp:46-98). The table is really named `quick_parases`.

use std::path::Path;

use rusqlite::Connection;

use super::database::{lock, open_local_database};
use super::LocalQueryResult;
use crate::diagnostics;
use crate::types::{CandidateSource, QuickPhraseEntry, WordItem};

mod expansion;
pub use expansion::{expand_quick_phrase, QuickPhraseExpansion};

pub const RESULT_LIMIT: usize = 100;
/// 宿主短语表最多保留的行数，多出的按启用顺序丢弃。
// 覆盖宿主允许同时启用的 16 个包，每包至多 2,000 行。
pub const TABLE_LIMIT: usize = 32_000;
/// 宿主短语的编码长度上限。
pub const KEY_LIMIT: usize = 32;
/// 宿主短语文本的 UTF-16 长度上限，与 Windows 候选管道的文本字段一致（`CandidateTextMaxLength`）。
pub const TEXT_UTF16_LIMIT: usize = 199;

const SQL: &str = "SELECT key,value,weight FROM quick_parases WHERE key>=?1 AND key<?2 ORDER BY weight DESC,key,value LIMIT ?3";
const EXACT_SQL: &str =
    "SELECT key,value,weight FROM quick_parases WHERE key=?1 ORDER BY weight DESC,value LIMIT ?2";

/// `SELECT key,value,weight FROM quick_parases WHERE key>=?1 AND key<?2 ORDER BY weight DESC,key,value LIMIT ?3`, upper bound `prefix + "\x7f"`; QuickPhrase rows.
pub fn query_quick_phrases(prefix: &str, main_db: &Path) -> LocalQueryResult {
    query_quick_phrases_with_limit(prefix, main_db, RESULT_LIMIT)
}

/// `query_quick_phrases` with the reference's explicit limit; zero answers nothing.
pub fn query_quick_phrases_with_limit(
    prefix: &str,
    main_db: &Path,
    limit: usize,
) -> LocalQueryResult {
    if prefix.is_empty() || !prefix.bytes().all(|byte| byte.is_ascii_lowercase()) || limit == 0 {
        return LocalQueryResult::default();
    }
    let Some(database) = open_local_database(main_db) else {
        return LocalQueryResult::failure(diagnostics::QUICK_PHRASE_UNAVAILABLE);
    };
    let upper_bound = prefix_upper_bound(prefix);
    let rows = read(
        &lock(&database),
        SQL,
        rusqlite::params![prefix, upper_bound, super::sql_limit(limit)],
        limit,
    );
    match rows {
        Ok(candidates) => LocalQueryResult {
            candidates,
            diagnostic: None,
        },
        // A corrupt or schema-less file is reported without SQLite's text, which could name the path or the typed code (quick_phrase_query.cpp:78-96).
        Err(_) => LocalQueryResult::failure(diagnostics::QUICK_PHRASE_QUERY_FAILED),
    }
}

/// 普通组字追加的快捷短语：只取编码恰好是 `code` 的行，先是数据库行（按权重），再接上编码相同的宿主短语行，文本重复的跳过，总数不超过 `RESULT_LIMIT`。K 模式按前缀列出整张表，普通组字若也按前缀匹配，`x`、`p` 这类单个字母就会把以它开头的短语全部带进普通候选。`table` 必须先经过 [`usable_quick_phrase_table`]。
pub fn query_exact_quick_phrases(
    code: &str,
    main_db: &Path,
    table: &[QuickPhraseEntry],
) -> LocalQueryResult {
    if code.is_empty() || !code.bytes().all(|byte| byte.is_ascii_lowercase()) {
        return LocalQueryResult::default();
    }
    let database = match open_local_database(main_db) {
        None => LocalQueryResult::failure(diagnostics::QUICK_PHRASE_UNAVAILABLE),
        Some(database) => match read(
            &lock(&database),
            EXACT_SQL,
            rusqlite::params![code, super::sql_limit(RESULT_LIMIT)],
            RESULT_LIMIT,
        ) {
            Ok(candidates) => LocalQueryResult {
                candidates,
                diagnostic: None,
            },
            Err(_) => LocalQueryResult::failure(diagnostics::QUICK_PHRASE_QUERY_FAILED),
        },
    };
    // 宿主短语表按编码排好序，编码相同的行连在一起；只把这一段交给前缀合并，结果就是精确匹配。
    let start = table.partition_point(|entry| entry.key.as_str() < code);
    let end = start + table[start..].partition_point(|entry| entry.key == code);
    merge_quick_phrases(code, database, &table[start..end])
}

fn read<P: rusqlite::Params>(
    connection: &Connection,
    sql: &str,
    params: P,
    limit: usize,
) -> rusqlite::Result<Vec<WordItem>> {
    let mut statement = connection.prepare_cached(sql)?;
    let rows = statement.query_map(params, |row| {
        Ok((
            row.get::<_, Option<String>>(0)?,
            row.get::<_, Option<String>>(1)?,
            row.get::<_, Option<i64>>(2)?,
        ))
    })?;
    let mut candidates = Vec::new();
    for row in rows {
        // A NULL key or value is skipped and a NULL weight reads as 0, as `sqlite3_column_*` did.
        if let (Some(key), Some(value), weight) = row? {
            if candidates.capacity() == 0 {
                candidates.reserve_exact(limit);
            }
            candidates.push(WordItem::new(
                key,
                value,
                weight.unwrap_or(0),
                CandidateSource::QuickPhrase,
                "",
            ));
        }
    }
    Ok(candidates)
}

/// 宿主短语表里 Engine 能用的行：编码是 1..=`KEY_LIMIT` 个小写字母，文本非空白、不超过 `TEXT_UTF16_LIMIT` 个 UTF-16 单元、不含控制字符；按启用顺序最多保留 `TABLE_LIMIT` 行，再按编码稳定排序，同一编码内保持启用顺序。
pub fn usable_quick_phrase_table(table: &[QuickPhraseEntry]) -> Vec<QuickPhraseEntry> {
    let mut usable = Vec::new();
    for entry in table
        .iter()
        .filter(|entry| usable_entry(entry))
        .take(TABLE_LIMIT)
    {
        if usable.capacity() == 0 {
            usable.reserve_exact(table.len().min(TABLE_LIMIT));
        }
        usable.push(entry.clone());
    }
    usable.sort_by(|a, b| a.key.cmp(&b.key));
    usable
}

fn usable_entry(entry: &QuickPhraseEntry) -> bool {
    (1..=KEY_LIMIT).contains(&entry.key.len())
        && entry.key.bytes().all(|byte| byte.is_ascii_lowercase())
        && !entry.text.trim().is_empty()
        && entry.text.encode_utf16().count() <= TEXT_UTF16_LIMIT
        && !entry.text.chars().any(char::is_control)
        && entry
            .position
            .is_none_or(|position| (1..=RESULT_LIMIT).contains(&usize::from(position)))
}

/// K 模式的结果：先是数据库行（内置与用户自己的，顺序不变），再接上编码以 `prefix` 开头的宿主短语行；文本已经出现过的跳过，总数不超过 `RESULT_LIMIT`。数据库不可用时照样给出宿主短语行，并保留原来的诊断。`table` 必须先经过 [`usable_quick_phrase_table`]。
pub fn merge_quick_phrases(
    prefix: &str,
    database: LocalQueryResult,
    table: &[QuickPhraseEntry],
) -> LocalQueryResult {
    if table.is_empty() || prefix.is_empty() || !prefix.bytes().all(|b| b.is_ascii_lowercase()) {
        return database;
    }
    let mut result = database;
    if result.candidates.len() >= RESULT_LIMIT {
        return result;
    }
    let start = table.partition_point(|entry| entry.key.as_str() < prefix);
    let (additions, additions_len) =
        unique_quick_phrase_indices(&result.candidates, table, start, prefix);
    for &index in &additions[..additions_len] {
        let entry = &table[index];
        result.candidates.push(WordItem::new(
            entry.key.clone(),
            entry.text.clone(),
            0,
            CandidateSource::QuickPhrase,
            "",
        ));
    }
    result
}

fn unique_quick_phrase_indices(
    existing: &[WordItem],
    table: &[QuickPhraseEntry],
    start: usize,
    prefix: &str,
) -> ([usize; RESULT_LIMIT], usize) {
    assert!(existing.len() < RESULT_LIMIT);
    let mut indices = [0usize; RESULT_LIMIT];
    let mut index_len = 0;
    let mut seen: [Option<&str>; RESULT_LIMIT] = [None; RESULT_LIMIT];
    let mut seen_len = 0;
    for candidate in existing {
        seen[seen_len] = Some(candidate.word.as_str());
        seen_len += 1;
    }
    for (offset, entry) in table[start..]
        .iter()
        .take_while(|entry| entry.key.starts_with(prefix))
        .enumerate()
    {
        if seen[..seen_len]
            .iter()
            .flatten()
            .any(|existing| *existing == entry.text)
        {
            continue;
        }
        seen[seen_len] = Some(entry.text.as_str());
        seen_len += 1;
        indices[index_len] = start + offset;
        index_len += 1;
        if existing.len() + index_len == RESULT_LIMIT {
            break;
        }
    }
    (indices, index_len)
}

fn prefix_upper_bound(prefix: &str) -> String {
    let mut result = String::with_capacity(prefix.len() + 1);
    result.push_str(prefix);
    result.push('\x7f');
    result
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn prefix_upper_bound_allocates_only_result_bytes() {
        let prefix = "secret";
        let result = prefix_upper_bound(prefix);
        assert_eq!(result, "secret\x7f");
        assert_eq!(result.capacity(), result.len());
    }

    fn fixture(dir: &Path) -> std::path::PathBuf {
        let path = dir.join("msime-pinyin.db");
        Connection::open(&path)
            .unwrap()
            .execute_batch(
                "CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);
                 INSERT INTO quick_parases VALUES('ab','highest weight',20);
                 INSERT INTO quick_parases VALUES('aa','tie b',10);
                 INSERT INTO quick_parases VALUES('aa','tie a',10);
                 INSERT INTO quick_parases VALUES('b','outside prefix',100);",
            )
            .unwrap();
        path
    }

    /// test_local_modes.cpp:190-243.
    #[test]
    fn prefix_order_limit_and_validation() {
        let dir = tempfile::tempdir().unwrap();
        let path = fixture(dir.path());

        let rows = query_quick_phrases_with_limit("a", &path, 10);
        assert_eq!(rows.diagnostic, None);
        let words: Vec<_> = rows
            .candidates
            .iter()
            .map(|row| (row.pinyin.as_str(), row.word.as_str()))
            .collect();
        assert_eq!(
            words,
            [("ab", "highest weight"), ("aa", "tie a"), ("aa", "tie b")]
        );
        assert_eq!(rows.candidates[0].source, CandidateSource::QuickPhrase);
        assert_eq!(rows.candidates[0].weight, 20);
        assert_eq!(rows.candidates.capacity(), 10);

        let empty = query_quick_phrases_with_limit("z", &path, 10);
        assert!(empty.diagnostic.is_none());
        assert!(empty.candidates.is_empty());
        assert_eq!(empty.candidates.capacity(), 0);

        let limited = query_quick_phrases_with_limit("a", &path, 2);
        assert_eq!(limited.diagnostic, None);
        assert_eq!(limited.candidates.len(), 2);

        assert_eq!(query_quick_phrases("a", &path).candidates.len(), 3);
        for prefix in ["", "A", "a1", "a'"] {
            assert_eq!(
                query_quick_phrases(prefix, &path),
                LocalQueryResult::default(),
                "{prefix:?}"
            );
        }
        assert_eq!(
            query_quick_phrases_with_limit("a", &path, 0),
            LocalQueryResult::default()
        );
    }

    fn phrase(key: &str, text: &str) -> QuickPhraseEntry {
        QuickPhraseEntry {
            key: key.into(),
            text: text.into(),
            position: None,
        }
    }

    #[test]
    fn usable_tables_drop_bad_rows_and_sort_by_key_keeping_the_enabled_order() {
        let long = "字".repeat(TEXT_UTF16_LIMIT + 1);
        let table = usable_quick_phrase_table(&[
            phrase("dh", "电话"),
            phrase("", "空编码"),
            phrase("Dh", "大写"),
            phrase("d1", "数字"),
            phrase(&"a".repeat(KEY_LIMIT + 1), "太长的编码"),
            phrase("ab", "  "),
            phrase("ab", "换\n行"),
            phrase("ab", &long),
            phrase("ab", "地址"),
            phrase("dh", "电话号码"),
        ]);
        let rows: Vec<_> = table
            .iter()
            .map(|entry| (entry.key.as_str(), entry.text.as_str()))
            .collect();
        assert_eq!(rows, [("ab", "地址"), ("dh", "电话"), ("dh", "电话号码")]);

        // 多出的行按启用顺序丢弃：留下的是前 TABLE_LIMIT 行。
        let many: Vec<_> = (0..TABLE_LIMIT + 5)
            .map(|index| phrase("zz", &index.to_string()))
            .collect();
        let kept = usable_quick_phrase_table(&many);
        assert_eq!(kept.len(), TABLE_LIMIT);
        assert_eq!(kept.last().unwrap().text, (TABLE_LIMIT - 1).to_string());
    }

    #[test]
    fn usable_table_reserves_the_capped_input_capacity() {
        let table = ["aa", "ab", "ac"]
            .into_iter()
            .map(|key| phrase(key, "短语"))
            .collect::<Vec<_>>();
        let usable = usable_quick_phrase_table(&table);
        assert_eq!(usable.capacity(), table.len().min(TABLE_LIMIT));
    }

    #[test]
    fn all_invalid_rows_do_not_reserve_input_capacity() {
        let table = [
            phrase("A", "大写编码"),
            phrase("a1", "数字编码"),
            phrase("", "空编码"),
        ];
        let usable = usable_quick_phrase_table(&table);
        assert!(usable.is_empty());
        assert_eq!(usable.capacity(), 0);
    }

    #[test]
    fn plugin_rows_follow_the_database_rows_without_repeating_a_text() {
        let dir = tempfile::tempdir().unwrap();
        let path = fixture(dir.path());
        let table = usable_quick_phrase_table(&[
            phrase("ac", "插件甲"),
            phrase("aa", "tie a"),
            phrase("b", "不匹配"),
            phrase("aa", "插件乙"),
        ]);
        let merged = merge_quick_phrases("a", query_quick_phrases("a", &path), &table);
        assert_eq!(merged.diagnostic, None);
        let words: Vec<_> = merged
            .candidates
            .iter()
            .map(|row| (row.pinyin.as_str(), row.word.as_str()))
            .collect();
        assert_eq!(
            words,
            [
                ("ab", "highest weight"),
                ("aa", "tie a"),
                ("aa", "tie b"),
                ("aa", "插件乙"),
                ("ac", "插件甲"),
            ]
        );
        assert!(merged
            .candidates
            .iter()
            .all(|row| row.source == CandidateSource::QuickPhrase));

        // 数据库不可用：插件行照样给出，诊断保留。
        let missing = dir.path().join("missing.db");
        let merged = merge_quick_phrases("a", query_quick_phrases("a", &missing), &table);
        assert_eq!(
            merged.diagnostic.as_deref(),
            Some(diagnostics::QUICK_PHRASE_UNAVAILABLE)
        );
        assert_eq!(merged.candidates.len(), 3);

        // 无效的前缀不给插件行。
        for prefix in ["", "A", "a1"] {
            assert!(
                merge_quick_phrases(prefix, LocalQueryResult::default(), &table)
                    .candidates
                    .is_empty()
            );
        }

        // 总数不超过 RESULT_LIMIT。
        let many: Vec<_> = (0..RESULT_LIMIT + 10)
            .map(|index| phrase("ad", &format!("行{index}")))
            .collect();
        let many = usable_quick_phrase_table(&many);
        let merged = merge_quick_phrases("a", query_quick_phrases("a", &path), &many);
        assert_eq!(merged.candidates.len(), RESULT_LIMIT);
    }

    #[test]
    fn quick_phrase_indices_keep_first_texts_and_the_result_limit() {
        let existing = vec![WordItem::new(
            "a",
            "已有",
            0,
            CandidateSource::QuickPhrase,
            "",
        )];
        let table = [
            phrase("aa", "已有"),
            phrase("ab", "新增一"),
            phrase("ac", "新增一"),
            phrase("ad", "新增二"),
        ];

        let (indices, length) = unique_quick_phrase_indices(&existing, &table, 0, "a");

        assert_eq!(&indices[..length], &[1, 3]);
    }

    #[test]
    fn missing_and_corrupt_databases_have_private_diagnostics() {
        let dir = tempfile::tempdir().unwrap();
        let missing = query_quick_phrases("secret", &dir.path().join("private-missing.db"));
        assert!(missing.candidates.is_empty());
        assert_eq!(
            missing.diagnostic.as_deref(),
            Some(diagnostics::QUICK_PHRASE_UNAVAILABLE)
        );
        assert!(!dir.path().join("private-missing.db").exists());

        let corrupt_path = dir.path().join("private-corrupt.db");
        std::fs::write(&corrupt_path, "not a sqlite database").unwrap();
        let corrupt = query_quick_phrases("secret", &corrupt_path);
        assert!(corrupt.candidates.is_empty());
        assert_eq!(
            corrupt.diagnostic.as_deref(),
            Some(diagnostics::QUICK_PHRASE_QUERY_FAILED)
        );

        assert_eq!(
            query_quick_phrases("a", Path::new(""))
                .diagnostic
                .as_deref(),
            Some(diagnostics::QUICK_PHRASE_UNAVAILABLE)
        );
    }
}
