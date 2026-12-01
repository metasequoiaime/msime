//! 构建补充表与个人新词学习共用的五笔词组取码规则。

use rusqlite::Connection;

/// 为两个及以上汉字取词组码；回调必须返回该字所有最长全码一致的前缀。
/// 无法取码时返回对应字，空串或单字返回 `None`。
pub fn phrase_code(
    word: &str,
    mut prefix: impl FnMut(char, usize) -> Option<String>,
) -> Option<std::result::Result<String, char>> {
    let chars: Vec<char> = word.chars().collect();
    let parts = match chars.len() {
        0 | 1 => return None,
        2 => vec![(chars[0], 2), (chars[1], 2)],
        3 => vec![(chars[0], 1), (chars[1], 1), (chars[2], 2)],
        n => vec![
            (chars[0], 1),
            (chars[1], 1),
            (chars[2], 1),
            (chars[n - 1], 1),
        ],
    };
    let mut result = String::with_capacity(4);
    for (character, length) in parts {
        let Some(code) = prefix(character, length) else {
            return Some(Err(character));
        };
        if code.len() != length || !code.bytes().all(|byte| byte.is_ascii_lowercase()) {
            return Some(Err(character));
        }
        result.push_str(&code);
    }
    Some(Ok(result))
}

/// `table` 里 `character` 的单字全码前 `length` 码：只在这个字所有最长全码的前缀一致时给出，最长码超过四码或不是小写字母时为 `None`。新词学习与选中文字造词共用这一条。
pub(crate) fn character_prefix(
    connection: &Connection,
    table: &str,
    character: char,
    length: usize,
) -> Option<String> {
    let mut statement = connection
        .prepare_cached(&format!(
            "SELECT key FROM {table} WHERE value=?1 ORDER BY length(key) DESC"
        ))
        .ok()?;
    let mut rows = statement.query([character.to_string()]).ok()?;
    let first: String = rows.next().ok()??.get(0).ok()?;
    let result = first.get(..length)?;
    if first.len() > 4 || !first.bytes().all(|byte| byte.is_ascii_lowercase()) {
        return None;
    }
    while let Some(row) = rows.next().ok()? {
        let code: String = row.get(0).ok()?;
        if code.len() < first.len() {
            break;
        }
        if code.get(..length) != Some(result) {
            return None;
        }
    }
    Some(result.to_owned())
}

/// 选中文字加成五笔个人词时建议的编码（#11949）：单字取它在 `table` 里的单字全码，两字及以上按词组取码规则（[`phrase_code`]）。码表里缺字、某字的全码有歧义或表不存在时为 `None`，由用户自己填。
pub(crate) fn suggested_code(connection: &Connection, table: &str, word: &str) -> Option<String> {
    let mut characters = word.chars();
    match (characters.next(), characters.next()) {
        (None, _) => None,
        (Some(character), None) => {
            let length = connection
                .query_row(
                    &format!("SELECT max(length(key)) FROM {table} WHERE value=?1"),
                    [character.to_string()],
                    |row| row.get::<_, Option<i64>>(0),
                )
                .ok()??;
            character_prefix(connection, table, character, usize::try_from(length).ok()?)
        }
        _ => phrase_code(word, |character, length| {
            character_prefix(connection, table, character, length)
        })?
        .ok(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn connection() -> Connection {
        let connection = Connection::open_in_memory().unwrap();
        connection
            .execute_batch(
                "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
                 INSERT INTO wubi86 VALUES('wq','你',200),('wqiy','你',100),('vb','好',300),('vbg','好',100),('ip','字',10),('pbf','字',100),('pbfa','歧',1),('pbfb','歧',1);",
            )
            .unwrap();
        connection
    }

    #[test]
    fn suggested_code_uses_the_full_code_for_a_character_and_phrase_rules_for_words() {
        let connection = connection();
        assert_eq!(
            suggested_code(&connection, "wubi86", "你").as_deref(),
            Some("wqiy")
        );
        assert_eq!(
            suggested_code(&connection, "wubi86", "你好").as_deref(),
            Some("wqvb")
        );
        assert_eq!(
            suggested_code(&connection, "wubi86", "你好字").as_deref(),
            Some("wvpb")
        );
        assert_eq!(
            suggested_code(&connection, "wubi86", "你好字你").as_deref(),
            Some("wvpw")
        );
    }

    #[test]
    fn suggested_code_leaves_missing_ambiguous_and_absent_tables_to_the_user() {
        let connection = connection();
        assert_eq!(suggested_code(&connection, "wubi86", ""), None);
        assert_eq!(suggested_code(&connection, "wubi86", "龘"), None);
        assert_eq!(suggested_code(&connection, "wubi86", "你龘"), None);
        // 「歧」两条全码在第四码分叉：单字的全码说不准，词组只取它的首码仍然可以。
        assert_eq!(suggested_code(&connection, "wubi86", "歧"), None);
        assert_eq!(
            suggested_code(&connection, "wubi86", "你好歧").as_deref(),
            Some("wvpb")
        );
        assert_eq!(suggested_code(&connection, "wubi98", "你好"), None);
    }
}
