# Agent Note: 账号未知操作在 Go 入口结束

Status: implemented

## Problem

账号复合入口已经在 Go 中处理绝大多数 `AccountAction` 和 `account_ops::Operation`，但操作探测和末尾白名单之外仍会把请求交给 Rust。未知操作因此可以越过 Go 的边界，且网络缺失、注入会话和目录会话的错误路径不一致。

## Decision

账号入口维护当前公开契约中的操作名集合。探测到集合外的操作立即返回 `account_invalid`，不调用 Rust。目录模式的 `session_adopt` 在后续迁移中已改由 Go 处理，其他已知操作沿用原有 Go 分流和错误校验。迁移细节见 [账号会话采用迁到 Go](../architecture/2026-12-04-account-session-adopt-go.md)。

## Alternatives considered

- **继续让末尾默认分支回退 Rust。** 这样能容纳未来新增操作，但会让拼写错误或未实现操作进入另一套实现，隐藏迁移遗漏，因此没有采用。
- **只在网络可用时拒绝未知操作。** 能减少改动，但网络缺失和注入会话仍会把未知请求交给 Rust，无法形成一致的入口边界，因此没有采用。

## Consequences

未知账号操作在所有会话形态下都返回一致的 `account_invalid`，Rust 不再承担未知请求。目录模式的 `session_adopt` 已由 Go 接管，新增账号操作时必须同步更新 Go 的已知操作集合和对应分流。
