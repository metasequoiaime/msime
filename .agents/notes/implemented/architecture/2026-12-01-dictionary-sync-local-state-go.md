# Agent Note: 词库同步未加入状态读取迁到 Go

Status: implemented

## Problem

词库同步已有 Go 的无状态和缺少身份短路，但状态文件已经存在时，纯本地 `status` 查询仍回 Rust。这个阶段不需要 WebDAV、密钥串或 Engine。

## Decision

Go 接管配置匹配、状态文件安全读取以及完整本地状态的只读投影。它按 Rust 的 `serde` 落盘契约解析 `ledger.replica.entries`、`outbox` 和 `applied`，以相同的 HLC、设备编号和 `live` 规则计算 `words` 与 `pending_apply`，读取删除保护、时钟偏移和调度字段，并按相同的总额度、自动额度和退避规则计算 `budget_wait_until`。Go 解析同一 WebDAV 空间的本地密钥串，生成 `device_id`、核对码，并依据 WebDAV 日志缓存判断 `approved`。状态文件损坏、空间归属不匹配、未知词条结构或 `unappliable` 非空时继续回 Rust。

## Alternatives considered

- **把密钥串和状态一起交给 Go。** 密钥串包含端到端加密身份，迁移会把密钥串解析和设备登记边界带进本片，因此没有采用。
- **状态解析失败时尽力返回部分字段。** 部分投影可能把损坏的词条当成有效状态，因此没有采用，解析失败保持 Rust fallback。

## Consequences

完整的本地状态查询和 `create_identity:false` 的无身份后台短路不再启动 Rust，仍不触碰网络、密钥串或 Engine。缺失、归属不匹配或格式无效的密钥串下，后台运行与设备管理动作都直接返回 `clipboard_identity_missing`，合法密钥串仍回 Rust。状态文件无法证明与 Rust 契约一致时继续由 Rust 读取，后续可继续迁移同步主流程及密钥串 owner。
