# Agent Note: 基础 API 凭据测试入口迁到 Go

Status: implemented

## Problem

原生桌面宿主使用 `test_api_credential` 的基础 JSON 入口执行服务商凭据测试，而设置页使用带 `options` 的 `providers.test_api_credential`。两条入口需要保持相同的探测结果，基础入口还允许未知服务返回“尚未接入”结果并接受额外 JSON 成员。

## Decision

Go 在 macOS 和 Windows 默认接管 `test_api_credential`，复用 provider 凭据探测和 `core/netx` 网络边界。基础入口只校验 `service` 与对象形式的 `config`，保留 Rust C ABI 的未知服务和错误请求语义。豆包 WebSocket、Linux provider socket、Android 直连继续由 Rust 负责。

## Alternatives considered

让基础入口继续调用 Rust 会使原生桌面宿主和 NSGo 设置页使用两套探测实现，错误文案和服务商请求可能漂移。复用带 `options` 的 wire 解析也会错误拒绝基础 C ABI 允许的额外成员，因此基础入口保留独立的宽松 JSON 解码。

## Consequences

原生桌面和 NSGo 的凭据测试共享同一套 Go 请求和响应处理，未知服务仍能在不联网时给出固定提示。Linux 和移动端的凭据 owner 不变，逐方法 Rust 回退仍可用。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- `go test -race ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- `go vet ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
