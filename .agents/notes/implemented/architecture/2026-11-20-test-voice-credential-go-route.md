# Agent Note: 语音凭据测试入口迁到 Go

Status: implemented

## Problem

桌面语音设置页通过 `test_voice_credential` 从已保存的偏好解析识别或润色服务，再执行凭据探测。原入口同时承担偏好读取、服务商默认值补全和网络调用，Go provider 探测完成后仍有一条桌面 Rust 路由。

## Decision

Go 在 macOS 和 Windows 接管 `test_voice_credential`。`core/providers/voice` 提供不访问网络的 `CredentialTestConfig`，按键盘实际使用的服务商默认地址、模型和分槽 Token 组装测试配置，随后复用 `providers.test_api_credential` 的 Go 探测。系统识别、本地识别和未知服务返回“当前服务不需要测试”。豆包 WebSocket、Linux provider socket 和 Android 直连入口继续由 Rust 负责。

## Alternatives considered

让语音页面继续调用 Rust 的偏好解析，再只把网络请求交给 Go 会产生两套默认值解析路径，服务商切换后容易测试到与键盘不同的地址或 Token，因此把解析规则放进共享 Go provider 包并由两个入口复用。

## Consequences

桌面语音测试与 Go 语音配置解析共用服务商槽位和默认值，凭据读取仍受偏好存储边界保护。Linux 和移动端的现有 owner 不变，豆包流式协议仍只有 Rust 实现。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- `go test -race ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- `go vet ./core/providers/ai ./core/providers/credentials ./core/providers/translation ./core/providers/voice ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
