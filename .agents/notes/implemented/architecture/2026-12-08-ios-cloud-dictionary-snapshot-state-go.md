# Agent Note: 云词库快照状态查询迁到 Go

Status: implemented

## Problem

目录模式的 `cloud_dictionary` 在 iOS 注入 `CloudDictionaryEngine` 后，会在入口把所有快照动作交给 Rust。`snapshot_status` 和 `snapshot_cancel` 只访问本地快照队列状态，不需要网络、词库 Engine 或快照激活回调，仍保留原生边界没有必要。

## Decision

`cloud_dictionary` 在目录和会话存储模式都先把 `snapshot_status`、`snapshot_cancel` 交给 Go 快照状态处理器。需要账号校验的取消仍由 Go 会话逻辑完成，完整快照预览、入列和激活动作继续保留原生或带 Engine 的 Go 路径。

## Alternatives considered

删除所有快照原生回退会把预览、入列和激活所需的 Engine 回调复制到 Go。继续让状态查询经过 Rust 会保留重复的本地状态 owner，因此只迁移不依赖 Engine 的状态动作。

## Consequences

iOS 即使提供 `CloudDictionaryEngine`，快照状态查询也复用 Go 的队列文件和稳定错误边界。快照下载、Engine 准备和激活语义没有改变。

## Verification

- `go test ./core/svc -run 'CloudDictionary(DirectorySnapshotState|NativeSnapshot|DirectoryTextSnapshot|SessionStoreSnapshot)' -count=1`
- `go vet ./core/svc`
- `git diff --check`
