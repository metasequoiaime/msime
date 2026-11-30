# Agent Note: provider AI 测试入口迁到 Go

Status: implemented

## Problem

`providers.ai_test` 是设置扩展的 AI 润色检查入口。桌面端直接向配置的接口发送请求，Linux 端由 provider socket 持有凭据并发送请求。入口还需要支持可选 Token 和可取消的工作线程。

## Decision

Go 在 macOS 和 Windows 默认接管 `providers.ai_test`，复用 `ai_test` 的端点、Token、请求体、响应限制和错误码。服务商不使用 Token 时丢弃请求中的 Token。Linux 保留 Rust provider socket，Android 和 iOS 保留 Rust。Go handler 标记为可作为 job 运行并响应上下文取消。

## Alternatives considered

让 Go 处理 Linux provider socket 会重复 Rust 的 provider 凭据所有权和 runtime-options 解析。保留 Linux Rust owner 可以继续使用同一套 socket 配置与凭据边界。

## Consequences

桌面扩展和普通 AI 测试入口共享同一请求行为，Linux socket 行为保持不变。`MSIME_CORE_ROUTE=providers.ai_test=rust` 仍可逐方法回退。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/ai ./core/svc ./core/router`
- `go test -race ./core/providers/ai ./core/svc ./core/router`
- `go vet ./core/providers/ai ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
