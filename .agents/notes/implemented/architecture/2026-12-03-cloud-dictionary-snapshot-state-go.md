# Agent Note: 云词库快照状态操作迁到 Go

Status: implemented

## Problem

云词库快照的 `snapshot_status` 和 `snapshot_cancel` 只需要读取或取消 Go 已有的持久队列，但没有本地 `SnapshotProcessor` 时入口仍整体回退 Rust。这样状态查询也依赖 Engine owner。

## Decision

当本地快照处理器缺失时，Go 直接读取队列状态并处理取消事务。取消仍通过 Go 账号会话确认当前用户，预览、入列和队列处理继续要求本地 Engine 与维护租约。

## Alternatives considered

继续把状态和取消交给 Rust 会让无需 Engine 的文件事务跨两个 owner。无处理器时强行执行预览或入列会缺少本地版本和激活能力，因此只接管状态边界。

## Consequences

没有本地 Engine 的设置进程也能由 Go 查询和取消快照队列，真正的快照准备与激活仍保留原有 Rust/Engine 边界。

## Verification

- `go test ./core/svc -run 'CloudSnapshot|cloudSnapshot' -count=1`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
