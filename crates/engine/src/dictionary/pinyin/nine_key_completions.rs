//! 九键的尾段补全和完整长词补查。

use super::*;

const GRID_TAIL_COMPLETION_LIMIT: usize = 12;
/// 限制新数字词头第一次触发补查时的 SQL 次数和缓存容量。
const LONG_READING_PREFIX_LIMIT: usize = 128;
const LONG_READING_KEY_LIMIT: usize = 2048;
const LONG_READING_MIN_SYLLABLES: usize = 5;

impl PinyinDatabase {
    /// 从拼音键索引读两音节前缀下的长读法，只缓存键。汉字和权重在整串数字匹配后再取。
    pub(crate) fn long_readings_for_prefixes<'a>(
        &self,
        prefixes: impl Iterator<Item = (&'a str, &'a str)>,
    ) -> Vec<String> {
        let Some(connection) = &self.connection else {
            return Vec::new();
        };
        let mut readings = Vec::new();
        for (first, second) in prefixes.take(LONG_READING_PREFIX_LIMIT) {
            let prefix = format!("{first}'{second}'");
            let upper = key_prefix_upper_bound(&prefix);
            let initial = first.as_bytes()[0];
            for count in LONG_READING_MIN_SYLLABLES..=MAXIMUM_NUMBERED_SYLLABLES + 1 {
                let Some(table) = quanpin_table(count, initial) else {
                    continue;
                };
                let sql = format!(
                    "SELECT DISTINCT \"key\" FROM \"{table}\" WHERE \"key\" >= ?1 AND \"key\" < ?2 ORDER BY \"key\""
                );
                let Ok(mut statement) = connection.prepare_cached(&sql) else {
                    continue;
                };
                let Ok(rows) = statement.query_map([prefix.as_str(), upper.as_str()], |row| {
                    row.get::<_, String>(0)
                }) else {
                    continue;
                };
                readings.extend(
                    rows.map_while(std::result::Result::ok)
                        .take(LONG_READING_KEY_LIMIT - readings.len()),
                );
                if readings.len() == LONG_READING_KEY_LIMIT {
                    return readings;
                }
            }
        }
        readings
    }

    pub(crate) fn query_grid_tail_completions(
        &self,
        segments: &[String],
        key: &str,
    ) -> Vec<DictRow> {
        if segments.len() < 4 || !has_only_complete_pinyin_segments(segments) {
            return Vec::new();
        }
        let Some(table) = build_table_name(segments) else {
            return Vec::new();
        };
        let bound = sql_limit(GRID_TAIL_COMPLETION_LIMIT);
        let sql = format!(
            "SELECT \"key\", \"value\", \"weight\" FROM \"{table}\" WHERE \"key\" > ?1 AND \"key\" < ?2 ORDER BY \"weight\" DESC LIMIT {bound}"
        );
        let upper = key_prefix_upper_bound(key);
        self.rows(
            &sql,
            [key, upper.as_str()],
            query_capacity(GRID_TAIL_COMPLETION_LIMIT),
        )
    }
}
