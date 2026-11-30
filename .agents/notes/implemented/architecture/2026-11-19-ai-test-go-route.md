# Agent Note: AI 测试入口迁到 Go

Status: implemented

## Problem

`ai_test` 向用户配置的兼容聊天接口发送一次非流式润色请求，返回第一条回复文字。请求包含 Token 和用户文本，必须复用 AI 端点与 Token 校验，限制请求和响应大小，不跟随重定向，并只返回稳定错误码。

## Decision

Go 在 macOS 和 Windows 默认接管 `ai_test`，复用 `core/providers/ai` 的字段校验和请求体构造，以及 `core/netx` 的 TLS、代理、5 秒建连、15 秒总时限和无重定向策略。响应限制为 1 MiB，解析 `choices[0].message.content`，去掉首尾空白后限制在 16 KiB。Linux、Android 和 iOS 保留 Rust 路由，Rust 回退仍可用。

## Alternatives considered

把 AI 测试请求拼装留在 `core/svc` 会让模型列表和润色测试分别维护端点、Token 和网络策略。共享 provider 逻辑能让两条入口对同一服务配置使用同一套边界。

## Consequences

桌面设置页的 AI 测试请求进入 Go，服务端错误、过大响应和缺少回复文字分别映射到稳定的 `ai_test_unavailable` 或 `ai_test_invalid`。测试使用本地合成 HTTP 服务，不连接真实 AI 服务。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/ai ./core/svc ./core/router`
- `go test -race ./core/providers/ai ./core/svc ./core/router`
- `go vet ./core/providers/ai ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
