# Agent Note: 词库同步本地核对与 outbox capture 迁到 Go

Status: implemented

## Problem

Engine 本地适配已经能读写词条，但本机词库相对 applied 的差异、HLC outbox 记录、容量上限和大批删除保护仍只有 Rust。

## Decision

`core/dictionary/sync.CaptureLocal` 复现 Rust capture 规则：共享有效值一致时修正 applied，不一致时按加入/删除记录 outbox，使用 HLC 递增时间戳，限制 100000 live 词和 20000 outbox，并在未确认的大批删除时设置 `DeletionGuard`。

## Alternatives considered

- **让 Engine 适配器直接写 outbox。** 会把共享 LWW、容量和删除保护耦合到平台 Engine 层，因此没有采用。
- **只记录所有本地差异，不做大批删除保护。** 可能把本机日志损坏或重置传播到所有设备，偏离 Rust 语义，因此没有采用。

## Consequences

Go 同步核心具备本地 capture 状态转移，后续可接 StateSink 和 WebDAV run。持久化状态格式、远端拉取和本地 apply 编排仍需接线。
