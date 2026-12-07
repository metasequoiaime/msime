# Agent Note: 移动个人词库 edit 排队走 Go

Status: implemented

## Problem

移动端个人词库的 `edit` 和 `queue_edit` 在 Rust 中使用相同的队列入列语义，但 Go 只接管了 `queue_edit`。带共享偏好目录的普通编辑因此仍调用完整个人词库 ABI。

## Decision

带绝对 `preferences_directory` 的 `edit` 复用已有 Go `PersonalDictionaryStore.Enqueue` 事务。请求校验、冲突、容量和队列状态沿用 `queue_edit`，其他平台的桌面 Engine 编辑路径保持不变。

## Alternatives considered

继续保留两个入口会让移动端编辑使用两套队列 owner。把移动 `edit` 改成直接 Engine 写入会破坏输入会话占用时的队列语义，因此只合并两个动作的 Go 排队路径。

## Consequences

移动端普通编辑不再调用完整 Rust 个人词库请求 ABI，待处理状态与 `queue_edit` 完全一致。Engine 应用、失败重试和同步流程不变。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `git diff --check`
