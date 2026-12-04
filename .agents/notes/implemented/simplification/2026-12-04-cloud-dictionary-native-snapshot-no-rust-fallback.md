# Agent Note: 云词库原生快照移除 Rust 回退

Status: implemented

## Problem

云词库入口已经把原生快照动作识别为 `CloudDictionaryEngine` 能力，但缺少该 Engine 时 `cloudDictionaryNative` 仍把请求交给 Rust。这样目录模式的快照导出和其它原生动作绕过 Go 的依赖边界。

## Decision

缺少 `CloudDictionaryEngine` 的原生快照请求直接返回 `snapshot_unavailable`。Engine 可用时继续返回其结果，已迁移的文件快照和队列路径保持不变。

## Alternatives considered

- **继续回退 Rust。** 会让同一快照动作在 Go、Rust 和 Engine 三个 owner 间切换，因此没有采用。
- **伪造空快照结果。** 会把 Engine 缺失误报成远端或本地空数据，破坏快照契约，因此没有采用。

## Consequences

没有 `CloudDictionaryEngine` 时，原生快照动作稳定返回 `snapshot_unavailable`，不会调用 Rust。接入 Engine 后沿用现有移动原生边界。

## Verification

新增测试覆盖缺少 Engine 的原生快照导出，断言返回 `snapshot_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
