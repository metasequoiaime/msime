# Agent Note: 词库同步 ledger 记录解析迁到 Go

Status: implemented

## Problem

同步状态路由仍自行解析 ledger 的设备表和共享词条记录，包含设备编号、确认序号、写入者索引、HLC、重复记录和暂不支持类别的边界。后续 Go 日志重放若另写一套会产生状态分歧。

## Decision

`core/dictionary/sync.ParseLedgerRecords` 负责 ledger 设备表和共享词条记录的结构、范围、重复项和类别规则。未知类别在结构字段通过后跳过，与 Rust 当前行为一致。路由只传递已解析的 ledger 字段并保留外层文件读取。

## Alternatives considered

- **继续把 ledger 解析留在路由层。** 可避免 API 设计，但 Go 日志重放仍会复制关键状态契约，因此没有采用。
- **本片迁移完整日志重放和设备确认。** 需要密钥、事件链和持久化状态，超出记录解析的独立验证范围，因此没有采用。

## Consequences

ledger 记录的 Go 实现已可由状态投影和未来日志重放复用，并有设备、重复项和未知类别测试。事件解密、链头推进、设备确认更新和墓碑回收仍未迁移。
