# Agent Note: 词库同步 LWW 比较规则迁到 Go

Status: implemented

## Problem

词库同步状态投影已经在 Go 中计算 `pending_apply`，但 HLC 合法范围和待发送操作覆盖顺序仍散落在路由实现里。后续迁移同步主流程时如果再次实现比较逻辑，可能与 Rust 的设备编号和删除并列规则产生分歧。

## Decision

共享 Go 包 `core/dictionary/sync` 持有 HLC 范围和 `(hlc, device, live)` 全序。状态投影通过这个包判断 HLC 合法性和待发送操作是否覆盖日志记录。设备编号按字节序比较，时间戳相同且设备相同时，`live=true` 胜过删除。

## Alternatives considered

- **继续把规则留在 `core/svc`。** 只能覆盖当前状态查询，后续同步主流程会再次复制规则，因此没有采用。
- **在 Go 中只比较 HLC。** 会丢失设备编号和删除并列时的确定性，无法与 Rust 的 LWW 结果一致，因此没有采用。

## Consequences

状态投影和后续同步实现可以复用同一比较包，并有独立边界测试锁定 Rust 的数值范围和全序。网络、密钥串、Engine 和事件日志仍未迁移。
