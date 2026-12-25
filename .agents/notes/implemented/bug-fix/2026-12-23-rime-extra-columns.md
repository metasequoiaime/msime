# Agent Note: 导入 Rime 词典时忽略词频后面的附加列

Status: implemented

## Problem

导入器只收两列或三列的行。Rime 词典可以在文件头的 `columns:` 里声明第四列 `stem`（造词码），[官方五笔 86 词典](https://github.com/rime/rime-wubi/blob/master/wubi86.dict.yaml)就是这样：136916 行里有 25 行带 `stem`，正是 `工 a`、`一 g`、`的 r` 这 25 个一级简码。这些行全部按「列数不对」丢掉，用户导入后常用字反而缺了一级简码。极点五笔的 Rime 词典也有带第四列的行。

## Decision

Rime 格式只要求至少两列（词、编码），第三列照旧是词频，第四列及以后忽略。改在 `import.rs` 的 `parse_row`，单词库导入、词库集合和桌面分批导入都经过它。标准 TSV、Windows TSV 和 Gboard 的列数规则不变：它们没有附加列，多一列说明文件不是这种格式。

## Alternatives considered

- **解析文件头的 `columns:`，按声明的列序取值。** 最强的理由是能认 `text、code、stem` 这种没有词频的声明，也能认别的列序。不采用：桌面分批导入把文件头换成空行，后续批次看不到它，要另传一份列序；而水杉能导入的几类词库（拼音、五笔、粤拼、英文）里，核对过的五笔 86、极点五笔、袖珍简化字拼音、朙月拼音和雾凇拼音都是词、编码、词频的顺序，`text、code、stem` 只见于水杉不支持导入的仓颉。
- **只放宽到四列。** 不采用：第五列以后同样只可能是附加列，限在四列没有好处。

## Consequences

`stem` 不保存：水杉的造词规则在引擎里，不读词库给的造词码。第四列写着备注的行也能导入，备注丢弃。

## Testing

`rime_rows_keep_their_word_when_extra_columns_follow_the_weight` 用官方词典的列形状核对词、编码、词频，并确认其他格式仍拒绝四列。[百分比词频](2026-10-18-rime-percentage-weight.md)和[已检查行数上限](2026-10-09-import-examined-row-limit.md)的规则不变。
