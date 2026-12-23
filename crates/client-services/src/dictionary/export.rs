//! 个人词条导出成标准或 Windows TSV 的一行，以及导入时对转义行的还原。
//!
//! 快捷短语可以含换行和制表符，直接写进 TSV 会断成几行。这样的词条把特殊字符写成 `\n`、`\t`、`\\`，并在权重后多写一列 [`ESCAPED`]。标记跟着行走，所以大文件拆批导入、按列序重读都不影响还原；没有标记的行一律按原文读，`C:\new` 不会被误当成换行。

use std::borrow::Cow;

/// 第四列的标记：这一行的词是转义过的。
pub(super) const ESCAPED: &str = "escaped";

/// 一条个人词条的导出行，不带行尾换行。`key_first` 是 Windows TSV 的列序。
pub fn export_row(key: &str, value: &str, weight: i64, key_first: bool) -> String {
    // 词在行首时，`#` 开头的行会被导入当成注释跳过。
    let reads_as_comment = !key_first && value.starts_with('#');
    let escaped =
        reads_as_comment || value.contains(['\n', '\t']) || value.trim().len() != value.len();
    let word = if escaped {
        Cow::Owned(escape(value))
    } else {
        Cow::Borrowed(value)
    };
    let (first, second) = if key_first {
        (key, word.as_ref())
    } else {
        (word.as_ref(), key)
    };
    if escaped {
        format!("{first}\t{second}\t{weight}\t{ESCAPED}")
    } else {
        format!("{first}\t{second}\t{weight}")
    }
}

fn escape(value: &str) -> String {
    let mut escaped = String::with_capacity(value.len() + 8);
    if value.starts_with('#') {
        escaped.push('\\');
    }
    for character in value.chars() {
        match character {
            '\n' => escaped.push_str("\\n"),
            '\t' => escaped.push_str("\\t"),
            '\\' => escaped.push_str("\\\\"),
            _ => escaped.push(character),
        }
    }
    escaped
}

/// 还原 [`export_row`] 转义过的词。不认识的转义只去掉反斜杠。
pub(super) fn unescape(value: &str) -> String {
    let mut plain = String::with_capacity(value.len());
    let mut characters = value.chars();
    while let Some(character) = characters.next() {
        if character != '\\' {
            plain.push(character);
            continue;
        }
        match characters.next() {
            Some('n') => plain.push('\n'),
            Some('t') => plain.push('\t'),
            Some(other) => plain.push(other),
            None => plain.push('\\'),
        }
    }
    plain
}

#[cfg(test)]
mod tests {
    use super::super::import::{parse, parse_rows, ImportFormat, ImportIssue, ImportKind};
    use super::*;

    const LIMIT: usize = 1 << 20;

    #[test]
    fn quick_phrases_survive_an_export_and_import() {
        for value in [
            "第一行\n第二行",
            "甲\t乙",
            "\n开头和结尾都是换行\n",
            "# 标题\n正文",
            "#标签",
            r"C:\new\table",
            "路径 C:\\new\n第二行",
            "  前后有空格 ",
        ] {
            for (format, key_first) in [("standard", false), ("windows", true)] {
                let row = export_row("qm", value, 7, key_first);
                assert_eq!(row.lines().count(), 1, "{value:?}");
                let report = parse(ImportKind::QuickPhrase, format, &row, LIMIT).unwrap();
                assert!(!report.swapped, "{value:?}");
                let entry = &report.entries[0];
                assert_eq!(
                    (entry.key.as_str(), entry.value.as_str(), entry.weight),
                    ("qm", value, 7),
                    "{format}"
                );
            }
        }
    }

    /// 普通词条的行与以前逐字节相同，反斜杠也不动。
    #[test]
    fn ordinary_rows_are_written_as_before() {
        assert_eq!(export_row("ni'hao", "你好", 3, false), "你好\tni'hao\t3");
        assert_eq!(
            export_row("lj", r"C:\new", 1, true),
            "lj\tC:\\new\t1".to_owned()
        );
    }

    /// 手写或旧版导出的文件没有标记，里面的 `\n` 是两个普通字符。
    #[test]
    fn rows_without_the_marker_are_read_literally() {
        let report = parse(
            ImportKind::QuickPhrase,
            "standard",
            "C:\\new\tlj\t1\n",
            LIMIT,
        )
        .unwrap();
        assert_eq!(report.entries[0].value, r"C:\new");
    }

    /// 标记只对第四列恰好是它的 TSV 行有效；还原后的换行只有快捷短语能收。
    #[test]
    fn the_marker_does_not_loosen_other_rows() {
        let issues = |kind, format, text| {
            let report = parse_rows(kind, format, text);
            assert!(report.entries.is_empty(), "{text:?}");
            report.first_failures[0].issue
        };
        for text in ["短语\tdy\t1\t备注", "短语\tdy\t1\tescaped\t多余"] {
            assert_eq!(
                issues(ImportKind::QuickPhrase, ImportFormat::Standard, text),
                ImportIssue::ColumnCount
            );
        }
        assert_eq!(
            issues(
                ImportKind::QuickPhrase,
                ImportFormat::Rime,
                "短语\tdy\t1\tescaped"
            ),
            ImportIssue::ColumnCount
        );
        assert_eq!(
            issues(
                ImportKind::English,
                ImportFormat::Standard,
                "two\\nlines\ttwo\t1\tescaped"
            ),
            ImportIssue::ValueTooLong
        );
    }
}
