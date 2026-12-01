# Agent Note: 词库同步状态记录解析迁到 Go

Status: implemented

## Problem

同步状态路由仍自行解析 outbox、applied 和词条三元组，并在路由层重复执行 HLC 与词条身份校验。后续 Go 同步主流程若复制这些解析，会形成第二套状态文件记录契约。

## Decision

`core/dictionary/sync` 提供词条元组、outbox 待发送对和 applied 集合的解析函数，统一复用 `ValidWordKey` 与 `ValidHLC`，并拒绝未知的待发送字段。路由保留状态文件外层反序列化和状态投影，内部记录解析改为调用共享包。

## Alternatives considered

- **继续让路由保留记录解析。** 代码看似局部，但同步主流程迁移时会再次复制同一元组和 HLC 边界，因此没有采用。
- **本片直接迁移 ledger 设备和事件记录。** 那还需要设备确认、序号和日志压缩语义，无法与 outbox/applied 解析独立验证，因此没有采用。

## Consequences

状态文件的个人记录解析在 Go 包内有单一实现，路由的投影结果保持不变。ledger 设备表、共享记录和日志事件仍保留在路由/Rust 边界，下一片单独处理。
