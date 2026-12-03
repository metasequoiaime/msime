# Agent Note: iOS 语音 WebSocket 地址入口迁到 Go

Status: implemented

## Problem

Go 已实现 `voice_websocket_endpoint` 的 WebSocket 地址规范化，桌面和 Android 已使用 Go，但 iOS 仍经 Rust dispatcher。相同的地址校验因此在 iOS 与其他移动宿主之间分裂。

## Decision

iOS 将 `voice_websocket_endpoint` 默认切换到 Go，路由列表扩展到 `darwin`、`linux`、`windows`、`android`、`ios`，并保留 `MSIME_CORE_ROUTE=voice_websocket_endpoint=rust` 的逐方法回退。Go 继续负责 `wss` 地址、端口、IPv6、IDN、查询和 request target 的规范化，连接生命周期仍由宿主处理。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免改动路由表，但会保留同一地址规范化规则的双 dispatcher 入口。把实际 WebSocket 连接也迁进 Go 会扩大到凭据和设备生命周期，本切片只处理现有纯函数入口。

## Consequences

iOS 与桌面、Android 共用 Go 的地址描述结果和单方法 Rust 回退。入口不访问网络或设备，HarmonyOS 路由不变。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSVoiceWebSocketEndpointRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
