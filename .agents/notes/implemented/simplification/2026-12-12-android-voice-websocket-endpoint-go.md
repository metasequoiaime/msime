# Agent Note: Android 豆包 WebSocket 地址移除 JNI Rust 回退

Status: implemented

## Problem

Android 豆包流式识别已经通过 `voice_websocket_endpoint` 调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.voiceWebSocketEndpoint`。同一个 endpoint 因此可能在 Go 与 Rust 两个业务 owner 间切换，旧解析器也会掩盖 Core 路由问题。

## Decision

带 `Context` 的 Android 豆包路径只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都按无效 endpoint 处理，禁止建立 WebSocket。无 `Context` 的纯兼容解析入口继续使用 JNI，连接生命周期和 socket 握手仍由 Android 宿主负责。地址规则沿用[WebSocket 地址 Go 路由笔记](../feature/2026-11-18-voice-websocket-endpoint-go-route.md)。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续识别，但会让地址规范化在两个 owner 间切换，并可能绕过 Go 的校验契约。把 WebSocket 连接生命周期迁入 Go 会跨越 Android 线程、取消和音频会话边界，超出本切片范围。

## Consequences

真实 Android 豆包识别的 endpoint 描述固定由 Go Core 提供。Core 不可用时识别流程按现有无效地址路径失败，避免使用旧 Rust 结果。无上下文测试和兼容入口保持不变。设备验收仍受主线既有 Android Java 编译错误影响。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
