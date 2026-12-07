# Agent Note: Go 接管快捷短语表校验与合并

Status: implemented

## Problem

快捷短语模板展开已经进入 Go，但宿主短语表的有效性校验、编码排序和与已有候选的去重合并仍由 Rust `crates/engine/src/local/quick_phrase.rs` 维护。

## Decision

新增 `core/input/quickphrase` 的宿主表规则，迁移编码长度和小写校验、文本空白/控制字符和 UTF-16 长度校验、8192 行上限、按编码稳定排序、前缀合并、重复文本过滤和 100 行结果上限。`msime-core` 增加 `input_quickphrase_table_merge` wire 方法。

本切片不迁移 SQLite 内置短语查询和输入会话的 `K` 模式状态机，已有候选作为纯数据传入 Go 合并函数。

## Alternatives considered

把 SQLite 查询一起搬到 Go 会引入词库路径、维护锁和诊断语义，超出宿主表边界，因此不采用。

继续让 Rust 负责宿主表合并会让已迁移的短语模板和表校验跨越两套规则，因此不采用。

## Consequences

Go core 可以独立校验和合并宿主快捷短语表，保持候选来源和重复过滤规则。内置数据库查询与真实 `K` 会话仍需后续迁移，未运行 Rust/native 构建、真实动态库或设备验收。
