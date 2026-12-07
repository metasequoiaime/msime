# Agent Note: Go 接管快捷短语模板展开

Status: implemented

## Problem

快捷短语文本中的 `${cursor}` 展开规则仍由 Rust `crates/engine/src/local/quick_phrase/expansion.rs` 执行。该规则不读 SQLite，也不依赖候选排序和输入方案，可以独立迁移到 Go。

## Decision

新增 `core/input/quickphrase`，迁移首个未转义 `${cursor}` 的移除、`$${cursor}` 的字面还原、后续标记保留和 UTF-8 字节光标位置。`msime-core` 增加 `input_quickphrase_expand` wire 方法。

本切片只迁移模板展开函数。快捷短语数据库查询、宿主表合并、输入会话的 `K` 模式状态机和候选代次仍由底层引擎维护。

## Alternatives considered

直接迁移 SQLite 查询和宿主短语表合并会扩大到文件格式、诊断和候选来源边界，因此不采用。

继续由 Rust 展开模板会让 Go 已接管的快捷短语入口仍依赖 Rust 字符串规则，因此不采用。

## Consequences

Go core 可以独立展开快捷短语模板并返回字节光标位置，规则覆盖转义、重复标记和 Unicode 文本。数据库查询、表合并和真实 `K` 会话仍需后续接线，未运行 Rust/native 构建、真实动态库或设备验收。
