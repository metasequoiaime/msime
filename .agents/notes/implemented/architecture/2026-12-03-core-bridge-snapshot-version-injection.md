# Agent Note: 桥接进程注入快照版本 Engine owner

Status: implemented

## Problem

桥接进程已经注入 Engine 的查询和手写能力，但快照版本请求没有单独的版本读取适配器。完整 `SnapshotProcessor` 尚未接入时，桥接进程的 `snapshot_version` 和活动队列 `state` 仍会回退 Rust。

## Decision

新增只读的 `SnapshotVersionReader` 边界。`snapshot_version` 和快照队列活动 `state` 优先使用完整 `SnapshotProcessor`，其次使用该只读边界。桥接进程从 Engine 解析快照路径并调用已有的 `ReadSnapshotLocalVersion`，不接管 `process` 的暂存、激活或学习合并。

## Alternatives considered

让只读版本请求继续依赖完整 `SnapshotProcessor` 会把已有的 Engine 版本能力和未完成的激活能力绑定在一起，因此没有采用。让桥接进程自行扫描词库修订会复制 Engine 的租约和日志边界，因此只复用 Engine API。

## Consequences

桥接进程加载 Engine 后，快照版本与活动状态的本机版本计算可走 Go Engine。完整快照处理仍按现有适配器或 Rust 路径执行，未配置 Engine 时原有 fallback 保持不变。

## Verification

运行 `go test ./core/svc ./cmd/msime-core-bridge -count=1`、`go vet ./core/svc ./cmd/msime-core-bridge`、笔记门禁和差异检查。未启动完整 Rust/native 构建。
