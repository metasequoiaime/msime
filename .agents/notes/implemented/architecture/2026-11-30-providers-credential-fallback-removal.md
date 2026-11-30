# Agent Note: 移除桌面凭据测试的网络 Rust 回退

Status: implemented

## Problem

桌面 Go 已经实现 AI、翻译和 HTTP 语音凭据测试，但三个凭据测试入口在 `Network` 未注入时仍把已支持的服务转给 Rust。这样会隐藏 Go 网络接线缺失，并让同一测试请求在两个实现之间静默切换。

## Decision

对 Go 已支持的 HTTP 服务，凭据测试在请求和服务校验通过后，缺少 `Network` 时直接返回 `credential_test_unavailable`，不调用 Rust。豆包 ASR 的 WebSocket 探测仍保留 Rust，因为 Go 尚未实现其帧协议。Linux provider socket 和显式路由回退不受影响。

## Alternatives considered

- 继续让所有网络缺失请求回 Rust。可以兼容旧设置宿主，但会掩盖桌面 Go 网络服务接线问题。
- 在 Go 中重写豆包 WebSocket 探测。会引入独立帧协议和连接生命周期，超出本次 HTTP 凭据测试边界，因此继续由 Rust 负责。

## Consequences

桌面 HTTP 凭据测试的网络依赖会明确显示为 `credential_test_unavailable`，Rust 不再作为第二实现。豆包 ASR、Linux provider socket 和显式 Rust 路由保持原行为。

## Verification

- `go test ./core/svc -run '^TestProvidersTestAPICredentialMissingNetworkDoesNotCallRust$'`
- `go test -race ./core/svc -run '^TestProvidersTestAPICredentialMissingNetworkDoesNotCallRust$'`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
