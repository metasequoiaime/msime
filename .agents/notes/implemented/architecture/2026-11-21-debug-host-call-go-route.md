# Agent Note: 调试 Host RPC 迁到 Go 路由

Status: implemented

## Problem

`debug.host_call` 是 dispatcher 的 Host RPC 测试入口，原先由 Rust 发出 `host.call` 事件并等待 `host.reply`。Go 已有同一份 `wire.Core.HostCall` 实现，但该方法仍保留 Rust 路由，导致 Go 调试核心不能覆盖已存在的 host 事件和错误映射。

## Decision

Go 按 Rust 的 `HostCallParams` 解码 `op`、可选 `data` 和 `timeout_ms`，调用注册 Core 的 `HostCall`，成功结果和 `host_unavailable`、`host_timeout` 及宿主错误沿用 wire 错误 envelope。显式 `timeout_ms: 0` 映射为立即超时，避免与 Go API 中零时长代表默认值的约定混淆。六个平台默认路由到 Go，`MSIME_CORE_ROUTE=debug.host_call=rust` 保留回退。

## Alternatives considered

- **在 svc 层直接操作事件环。** 这会绕过 `wire.Core.HostCall` 已有的宿主声明、超时、撤销和关闭语义，容易与普通 Go 服务不一致，因此没有采用。
- **只迁移未声明宿主操作的错误分支。** 这样不能验证 Go 的 `host.call` 事件链路，且同一方法在不同请求上由两个核心处理，边界更难维护，因此迁移完整入口。

## Consequences

- Go 现在可以通过统一 wire Host RPC 处理 `debug.host_call`，保留显式 Rust 回退。
- `debug.cancel_probe` 的自定义取消确认在后续切片中单独迁移，本切片不覆盖它。
- 新增合成未声明操作的错误映射测试，没有触及界面、文件或真实网络。
