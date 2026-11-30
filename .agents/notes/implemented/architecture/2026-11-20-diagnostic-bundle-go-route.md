# Agent Note: 诊断包入口迁到 Go

Status: implemented

## Problem

`diagnostic_bundle` 只做本机日志白名单、崩溃信息清洗、偏好脱敏和 zip 组装，却仍通过 Rust host-api 处理。它不需要 Engine 或网络。

## Decision

Go core 完整接管诊断包请求。日志读取限制在来源文件末尾 8 MiB，输入事件和性能记录严格按字段与事件白名单过滤，崩溃记录去除异常说明中的具体文本并保留受限堆栈，配置快照复用 `Preferences.RedactedForDiagnostics`。没有目标路径时返回 MCP 所需 sections，有目标路径时通过私有存储原子写 zip。

macOS、Linux、Windows 和 Android 默认使用 Go，iOS、HarmonyOS 与 `MSIME_CORE_ROUTE` 回退保留 Rust。

## Alternatives considered

- 继续让 Rust 处理。会把无 Engine 的本机诊断组装留在跨核心边界之后。
- 只在 Go 做请求校验再转发。这样仍无法统一日志过滤、脱敏和 zip 产物的拥有者。
- 把诊断日志收集放进 Go 守护进程。输入法宿主已有日志文件和平台来源，入口只负责受限读取，不改变日志生产者。

## Consequences

Go 与 Rust 共用同一份偏好脱敏规则和私有文件存储约束。诊断包不携带输入文本或凭据，路径与计数响应保持原协议形状。

## Verification

- `gofmt -w` 处理新增 Go 文件
- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/diagnostics ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/diagnostics ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/diagnostics ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
