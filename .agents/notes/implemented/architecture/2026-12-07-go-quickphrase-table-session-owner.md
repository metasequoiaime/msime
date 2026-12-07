# Agent Note: 接入快捷短语表 Go 会话 owner

Status: implemented

## Problem

快捷短语表的 Go 校验、排序和限制规则已经独立实现，但输入会话的 `SetTables` 仍把未经 Go 处理的原始表交给 Rust。共享会话因此没有统一使用这条已迁移边界。

## Decision

新增 `quickPhraseSession`，在两个输入注册表工厂接入。创建带表快照的会话前，以及会话后续更新表时，Go 先对 `quick_phrase_table` 做同一份有效性过滤和排序，再把结果交给底层引擎。表文档形状无法安全识别时保留原文，让底层继续执行正式校验。内置 SQLite 短语查询、K 模式状态机、候选代次、选择和提交仍由底层维护。

## Alternatives considered

把 SQLite 内置短语查询和宿主表合并整体复制到 Go 会引入词库路径、维护租约和调频状态，因此不采用。

只在 wire 查询入口调用 Go 表规则而不接入会话表更新，真实输入会话仍会收到另一份原始规则，不能保证共享边界一致，因此不采用。

## Consequences

共享输入会话现在在表快照进入 Engine 前使用 Go 的快捷短语表规则，更新表和初始表保持一致。未知表结构仍交给底层拒绝，K 模式数据库和状态机继续保留 Rust。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
