# Agent Note: 云同步原生信封保留宿主字段

Status: implemented

## Problem

iOS 和 Android 的 `cloud_sync` `run` 请求会携带 `preferences_directory`，Android 词库同步还会携带 `options` 和 `snapshot_queue_directory`。Go 路由的请求结构只声明了状态目录和动作，反序列化启用未知字段拒绝后，这些正常请求在进入原生编排前就返回 `cloud_sync_invalid`。

## Decision

Go `cloud_sync` 请求信封声明并保留 `preferences_directory` 和 `options`，继续把完整原始请求交给当前原生云同步边界。动作字段的严格校验保持不变，Go 不复制网络编排或宿主写回规则。

## Alternatives considered

- **放宽未知字段并忽略它们。** 会让请求虽然通过，但原生同步拿不到目录和词库选项，因此没有采用。
- **在 Go 中复制原生云同步编排。** 这是后续独立迁移切片的工作，不能作为修复请求信封的隐式范围。

## Consequences

移动端的现有 `run` 和 `commit` 请求可以通过 Go 路由到原生边界，Android 词库同步所需的选项也不会被 Go 解码阶段丢弃。新增回归测试只验证信封可通过并到达边界。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `git diff --check`
