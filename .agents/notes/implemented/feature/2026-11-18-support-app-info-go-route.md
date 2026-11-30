# Agent Note: 支持信息方法切到 Go 路由

Status: implemented

## Problem

`core/svc` 已经实现了 `support.app_info`，包括版本、发布日期优先级、VCS 日期回退和参数校验，但 `core/router/routes.json` 仍把该方法交给 Rust。桌面设置进程因此继续经过 Rust 的支持信息处理，Go 实现没有进入生产调用路径。

## Decision

在 macOS 和 Linux 上把 `support.app_info` 路由到 Go。Go 复用现有 `core/svc/support.go` 实现，Windows 保留 Rust 路由，直到真实 Windows 环境完成对应验证。保留 `MSIME_CORE_ROUTE=support.app_info=rust` 作为逐方法回滚开关。

路由切换同步生成 `core/router/routes_gen.go`，并新增真实 `router.New` 入口测试。测试覆盖默认 Go 路由、真实 Go 响应、Rust fallback 未被调用，以及显式回滚后由 fallback 响应。

## Alternatives considered

继续保留 Rust 路由可以避免变更路由表，但会让已经完成并通过单元测试的 Go 支持信息实现继续闲置，无法推进业务逻辑迁移。把 Windows 同时切到 Go 会缺少真实 Windows 验证，因此本切片只覆盖 macOS 和 Linux。

## Consequences

桌面设置进程在 macOS 和 Linux 上直接从 Go 获取应用版本和发布日期，Rust fallback 仍可逐方法启用。后续需要补齐或确认 Windows 验证后，才能扩大该方法的 GOOS 路由范围。

## Verification

运行路由生成测试、`core/svc` 的支持信息测试、`core/router` 的真实入口测试，以及 Go vet、race 和 Windows/Linux 交叉检查。差分回放继续把 `support.app_info` 纳入 settings 区域的 Rust/Go 对照。
