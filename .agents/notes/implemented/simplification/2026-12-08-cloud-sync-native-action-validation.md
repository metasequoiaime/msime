# Agent Note: 云同步原生动作字段由 Go 先校验

Status: implemented

## Problem

`cloud_sync` 的 `run` 和 `commit` 仍由宿主 Engine 执行，但 Go 路由只校验操作名。未知字段或缺少 Rust 动作必需字段的请求会直接进入原生边界，已迁移的 Go 入口因此无法稳定拒绝无效请求。

## Decision

Go 在调用 `CloudSyncEngine` 前校验 `run` 和 `commit` 的顶层动作字段。`run` 必须带合法的 `trigger` 和 `capabilities`，`choice` 只能是 `merge`、`use_cloud` 或 `disable`，其中 `disable` 只接受 `trigger:"choice"`；`commit` 必须带非空 `run_id`，两者都拒绝未声明的顶层字段。嵌套宿主数据和实际同步编排继续由原生 Engine 持有。

## Alternatives considered

- 把完整云同步状态机复制到 Go。这样会重复 Rust 的网络编排、宿主写回、快照队列和提交租约，超出本切片边界。
- 继续把所有动作交给原生 Engine 校验。这样保留了无效请求进入旧 owner 的路径，Go 无法稳定维护已经声明的入口边界。

## Consequences

无效的 `run` 和 `commit` 请求在 Go 层返回 `cloud_sync_invalid`，不会调用宿主 Engine。合法请求的原始 JSON 和返回 envelope 保持不变。嵌套字段的领域校验仍由原生 Engine 完成，后续迁移需要单独接管这些结构。

## Verification

- `go test ./core/svc -run 'TestCloudSyncNativeAction' -count=1`
- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `git diff --check`
