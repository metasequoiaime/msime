# Agent Note: 云词库目录文本快照迁到 Go

Status: implemented

## Problem

`cloud_dictionary` 的目录模式中，文本版 `snapshot_export`、`snapshot_restore_preview` 和 `snapshot_restore` 已有 Go 的会话、快照校验和暂存文件实现，但只要 iOS 注入 `CloudDictionaryEngine`，入口就提前把这些动作交给 Rust。目录模式因此仍保留重复的快照 owner。

## Decision

在目录模式且请求带 `snapshot_directory` 时，三个文本快照动作优先调用 Go 实现。文件导出、文件恢复和需要宿主 Engine 回调的快照队列动作保持现有路径。缺少快照目录时继续走原有边界错误和回退逻辑。

## Alternatives considered

删除所有 `CloudDictionaryEngine` 快照回退会影响 `snapshot_preview`、`snapshot_enqueue` 等需要输入会话和 Engine 激活回调的动作。继续所有目录快照走 Rust 会让已经完成的文本快照 Go 实现无法覆盖 iOS，因此只收窄三个文本动作。

## Consequences

iOS 目录模式的文本快照导出和恢复复用 Go 的网络会话、校验和临时文件清理，完整宿主 ABI 仍负责快照队列和其他未迁移动作。新增回归测试确认存在 `CloudDictionaryEngine` 时文本导出不调用它。

## Verification

- `go test ./core/svc -run 'CloudDictionary(DirectoryTextSnapshot|NativeSnapshot|SessionStoreSnapshot)' -count=1`
- `go vet ./core/svc`
- `git diff --check`
