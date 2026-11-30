# Agent Note: provider AI 模型列表入口迁到 Go

Status: implemented

## Problem

`providers.ai_models` 是设置扩展入口，桌面宿主直接访问 AI 服务的模型列表，Linux 则交给 provider socket 读取凭据并发起请求。两条路径不能混用 Token 归属和网络策略。

## Decision

Go 在 macOS 和 Windows 默认接管 `providers.ai_models`，复用 `ai_models` 的模型列表地址、端点、Token、响应大小和模型 ID 规则。服务商不使用 Token 时丢弃请求中的 Token。Linux 保留 Rust provider socket 路由，Android 和 iOS 也保留 Rust。

## Alternatives considered

把 Linux socket 逻辑搬进设置服务会让 Go 重新维护 provider 文件和 runtime-options 所有权。保留 Linux Rust owner 可以继续使用 provider 服务持有的凭据边界。

## Consequences

桌面扩展入口和普通 AI 设置入口共享同一套直接 HTTP 行为，Linux 的 socket 行为不变。`MSIME_CORE_ROUTE=providers.ai_models=rust` 仍可逐方法回退。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/ai ./core/svc ./core/router`
- `go test -race ./core/providers/ai ./core/svc ./core/router`
- `go vet ./core/providers/ai ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
