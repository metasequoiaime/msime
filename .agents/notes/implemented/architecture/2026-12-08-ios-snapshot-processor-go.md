# Agent Note: iOS 快照队列准备与激活接入 Go

Status: implemented

## Problem

iOS 的 Go 云词库路由已经负责快照预览、队列状态和事务，但 `process` 仍通过 `SnapshotQueueEngine` 把整个请求交给 Rust。宿主库同时提供了 `snapshot_prepare`、`snapshot_discard` 和 `snapshot_activate` 窄 ABI，继续把队列状态和事务交给 Rust 会保留重复的队列 owner。

## Decision

iOS Go transport 实现 `SnapshotProcessor`。Go 负责读取快照文件、逐行回调、队列状态事务、预览和排队，Engine 只通过三个窄 C ABI 完成准备、丢弃和激活。准备回调使用 `runtime/cgo.Handle` 保存 Go reader，激活后重新读取本机版本。iOS transport 不再提供 `SnapshotQueueEngine`，因此 `snapshot_queue process` 和云词库快照队列统一走 Go。

## Alternatives considered

- 继续把完整 `snapshot_queue` 请求交给 Rust。实现最小，但会让移动宿主保留完整队列 owner，Go 已有的队列状态与事务无法覆盖。
- 在 Go 中复制 Engine 词库准备和激活算法。这样会复制 Rust 的词库维护协议和跨进程状态，违反窄 Engine 边界。

## Consequences

iOS 的快照队列状态、预览、排队、重试和事务结果由 Go 统一编排。Rust 只收到准备、激活和丢弃调用，文件流仍由 Go 受控回调提供。iOS 静态链接测试需要带上 `libmsime_engine`，本机未配置该库时只能完成 Go 编译阶段，不能完成链接运行验收。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `go test ./apps/settings-nsgo/internal/rust -tags ios -run '^$'`：源码编译通过，最终链接因本机未配置 `libmsime_engine` 失败。
- `git diff --check`
