# Agent Note: provider 凭据测试入口迁到 Go

Status: implemented

## Problem

`providers.test_api_credential` 是设置页测试 AI、翻译和语音服务配置的网络入口。桌面端需要复用 Go 的网络策略和已有请求描述器，Linux 端仍由 provider socket 持有凭据并发送请求。

## Decision

Go 在 macOS 和 Windows 默认接管 `providers.test_api_credential`。AI 对话、AI 辅助翻译、语音 HTTP 转写和三种云翻译探测使用同一套 Go 请求边界，响应只转换成固定的成功或错误文案，不回传服务端正文或凭据。Linux 的 provider socket 保留 Rust，豆包 WebSocket 流式识别暂时通过 Rust fallback，避免在这一切片引入第二套 WebSocket 帧协议实现。`MSIME_CORE_ROUTE=providers.test_api_credential=rust` 仍可逐方法回退。

## Alternatives considered

把豆包 WebSocket 帧协议一并重写到 Go 可以扩大迁移范围，但会在 HTTP 凭据探测之外引入新的二进制帧解析和 TLS 连接边界，增加这次切片的回归面，因此保留 Rust owner，等共享帧协议有独立切片时再迁移。

## Consequences

桌面端常用的 AI、翻译和 HTTP 语音凭据探测现在经过 `core/netx` 的 HTTPS、代理、超时和无重定向策略。Linux 的凭据所有权、provider socket 配置和豆包流式探测行为保持原路径。Go handler 对未知服务、坏配置和相对 `options` 路径继续返回 `dispatch_invalid_params`。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- `go test -race ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- `go vet ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
