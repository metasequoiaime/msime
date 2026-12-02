# Agent Note: Windows 纯逻辑入口切到 Go

Status: implemented

## Problem

`host_capabilities`、`parse_surface_route`、`read_aloud_text`、翻译端点和语音参数校验都已有无文件、无网络的 Go handler，但 Windows 仍通过 Rust dispatcher 处理这组纯逻辑入口。

## Decision

这 8 个方法的 Windows 默认路由切到现有 Go handler，显式 `MSIME_CORE_ROUTE=<method>=rust` 继续可用。新增 Windows 目标路由回归覆盖合成请求、默认 Go owner 和单方法 Rust 回退。实现不触碰 Windows 系统 API 或用户数据。

## Alternatives considered

- **继续让 Windows 走 Rust。** 会让同一组纯参数校验在 Windows 保留第二个 owner，因此没有采用。
- **只切换 `parse_surface_route`。** 可以缩小验证面，但同一 `pure` area 的其他 7 个方法没有平台依赖，保留不一致边界没有收益，因此没有采用。
- **引入 Windows 专用 Go 实现。** 这些方法已经由共享 `core/svc/pure.go` 和 provider 包实现，无需复制平台逻辑，因此没有采用。

## Consequences

Windows 的纯逻辑入口默认由 Go 回答，显式 Rust 回退和既有 macOS/Linux/Android 路由保持可用。Windows 目标编译与路由测试覆盖本次切换，未启动真实 Windows 桌面宿主验收。
