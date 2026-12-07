# Agent Note: 候选拆词算法迁到 Go

Status: implemented

## Problem

ABI 1.10 的 `msime_engine_gloss_breakdown` 同时负责读取资源旁的释义 SQLite、学习者短语替换、最长匹配和结果 JSON。桌面 Go 路由已经拥有查询入口，但 Rust 仍承担全部业务编排，后续 native engine 迁移无法按所有权拆开验证。

## Decision

ABI 1.27 增加 `msime_engine_gloss_lookup`。Engine 只读取它拥有的 `character-glosses/zh-en.db` 和 `word-glosses/zh-en.db`，按 Go 交付的去重片段返回释义映射。Go `engine-go` 在 `GlossBreakdown` 中完成请求校验、学习者短语表、汉字资格判断、最长匹配、首项释义清洗、结果限制和响应编码。ABI 1.26 及更早的库继续走完整 `msime_engine_gloss_breakdown` 兼容入口。

旧的资源路径、SQLite 格式、错误边界和结果 JSON 保持不变。Go 不直接打开 Engine 资源数据库，也不复制数据库版本检查和读取锁。

本决定承接[中文候选拆词释义迁到 Go Engine 路由](2026-11-20-engine-gloss-breakdown-go-route.md)，把其中“Engine 统一执行最长匹配”的边界收窄为“Engine 统一拥有资源读取”。旧笔记中关于 ABI 1.10 完整算法仍适用于旧库回退。

## Alternatives considered

- **让 Go 直接打开两张 SQLite 表。** 这样可以不增加 ABI 函数，但会把资源数据库的格式、版本检查和读取边界复制到 Go，破坏 Engine 的唯一数据所有者约束，因此没有采用。
- **继续让 Rust 返回完整拆词结果。** 这样无需改 ABI，却无法迁移算法编排，Go 仍只能做薄包装，因此没有采用。
- **把释义片段查询和拆词算法一起迁到 Go。** 这会要求 Go 接管资源 SQLite 所有权和文件安全规则，不能证明与 Engine 代次读取一致，因此没有采用。

## Consequences

Go 拥有拆词业务规则，后续规则变更可在 Go 单测中独立验证，Engine 保留唯一资源数据库 owner。ABI 增加一个只读冷路径函数，旧库仍可由绑定回退。新库需要同步更新 C 头文件、版本号和静态链接符号表，拆词行为回归需要同时覆盖 Go 算法测试和 Engine 片段查询测试。

验证覆盖 Go 全量测试、Go 拆词规则测试、Rust `cargo check -p msime-engine-capi --lib`、Rustfmt 和差异检查。完整真实资源 golden 和设备宿主验收仍由对应平台 CI 与后续 native engine 迁移负责。
