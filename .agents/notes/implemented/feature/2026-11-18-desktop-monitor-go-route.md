# Agent Note: 桌面服务方法在桌面设置进程切到 Go 路由

Status: implemented

## Problem

`core/svc` 已经实现 `desktop.monitor_start`、`desktop.monitor_stop`、`desktop.voice_model_root` 和 `settings.host_paths`，并覆盖了监控生命周期、剪贴板历史边界、事件发布、全局语音配置、本地语音模型根目录以及设置共享目录解析的 Go 行为。`core/router/routes.json` 仍把这些方法交给 Rust，桌面设置进程实际没有使用这段 Go 实现，继续扩大了 Rust 服务面的范围。

## Decision

在 macOS 和 Linux 上把 `desktop.monitor_start`、`desktop.monitor_stop`、`desktop.voice_model_root` 与 `settings.host_paths` 路由到 Go。Windows 保留 Rust 路由，直到真实 Windows 环境完成验证。Go 路由继续使用既有 `MSIME_CORE_ROUTE=<method>=rust` 回滚开关，Rust fallback 仍可逐方法接管。

路由切换只改 `core/router/routes.json` 并重新生成 `routes_gen.go`。监控实现、宿主路径解析和平台采集器沿用已有代码，不在本切片复制或改写输入宿主的剪贴板读取。

## Alternatives considered

保留 Rust 路由会让已完成的 Go 监控实现继续处于未使用状态，不能推进设置服务的 Go 化。直接把 Windows 也加入 Go 路由会缺少真实 Windows 验证，因此本切片保留 Windows 的 Rust fallback。

## Consequences

macOS 和 Linux 设置进程的监控启动、停止、事件轮询、本地语音模型根目录查询和共享目录解析由 Go core 处理。出现回归时可以通过单方法环境变量退回 Rust。Windows 的迁移范围保持未完成，后续需要真实 Windows 验收后再扩大 GOOS 列表。

## Verification

远端 Go 门禁覆盖 `core/desktopmonitor`、`core/svc` 和 `core/router` 的 vet、gofmt、race 测试，以及 Windows/Linux 交叉编译检查。路由生成测试确认 `routes_gen.go` 与配置一致，路由集成测试确认 macOS/Linux 的四个方法使用 Go、Windows 仍使用 Rust。
