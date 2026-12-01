# Agent Note: 词库同步事件 payload 解析迁到 Go

Status: implemented

## Problem

事件 payload 容器的设备编号、ack、操作数量和 retire 数量限制仍只有 Rust 实现。单条操作解析迁到 Go 后，容器边界仍可能在后续重放中重复实现。

## Decision

`core/dictionary/sync.ParsePayload` 校验 32 位设备编号、每事件最多 1000 条操作和 64 条 retire，并对每条操作调用 `ParseOperation`，保留合规项、跳过不合规项。未知 JSON 字段继续按 Rust serde 默认行为忽略。

## Alternatives considered

- **让调用方直接遍历 ops。** 会把容器上限和坏操作处理分散到日志重放、测试和状态导入路径，因此没有采用。
- **遇到单条坏操作就拒绝整个 payload。** 与 Rust 当前逐条跳过语义不一致，因此没有采用。

## Consequences

Go 事件重放具备稳定的 payload 容器契约，坏操作不会污染共享 Replica。事件密文解开、明文总字节上限和事件链仍由后续切片负责。
