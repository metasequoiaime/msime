# Agent Note: 删除无生产接线的原生快照与云词库 ABI

Status: implemented

## Problem

iOS 快照处理器迁到 Go 后，`SnapshotQueueEngine` 和 `CloudDictionaryEngine` 在仓库内已经没有生产 transport 实现，只剩服务依赖字段、完整 Rust fallback 和测试替身。继续保留这些入口会让完整 Rust 请求可以被重新接回，并使迁移边界看起来仍由原生 owner 持有。

## Decision

删除 `SnapshotQueueEngine` 和 `CloudDictionaryEngine` 服务接口、Go transport setup 字段、路由 fallback 以及对应测试替身。快照队列在没有 `SnapshotProcessor` 时返回 `snapshot_unavailable`，云词库已知快照动作在没有 Go owner 时返回 `snapshot_unavailable`。账号云词库网络请求继续走 Go 会话。

## Alternatives considered

- 保留完整 ABI 作为未来备用。这样会保留可重新进入 Rust 的完整请求路径，和当前已落地的 Go owner 冲突。
- 继续复制移动宿主的完整请求协议。这样会恢复已删除的跨进程 owner，无法证明 Go 队列和 Rust 队列状态一致。

## Consequences

服务拓扑不再暴露两个无实现者的完整 Rust 入口。缺少 Go 快照处理器时错误明确返回 `snapshot_unavailable`，生产 iOS transport 不再提供完整快照或云词库 Rust 回退。其他原生 App 自己的 Swift/C ABI 调用不受影响。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
