# Agent Note: iOS 云剪贴板来源入口迁到 Go

Status: implemented

## Problem

`cloud_clipboard_source` 已经由 Go 读取共享偏好并决定账号、中继或 WebDAV 后端，桌面路由也已默认切换到 Go。iOS 仍保留 Rust 路由，使同一个无状态偏好读取入口在 iOS 继续绕过 Go 的校验和版本快照。

## Decision

iOS 将 `cloud_clipboard_source` 默认切换到 Go，复用已有的绝对路径校验、偏好读取、互斥配置检查和修订号返回。Go 不保存账号凭据、端到端密钥或中继状态，iOS 继续使用现有宿主传入的共享偏好目录。保留 `MSIME_CORE_ROUTE=cloud_clipboard_source=rust` 逐方法回退，Android 继续使用 Rust 路由。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免路由表改动，但会保留同一偏好选择入口的两套执行边界。为 iOS 新增 Swift 专用读取逻辑会复制偏好校验并产生持久化语义漂移。新增 iOS ABI 也没有必要，因为该方法只接收偏好目录并可由现有 Go 偏好存储直接完成。

## Consequences

iOS 与桌面共用 Go 的来源选择、错误码和修订号语义，配置 WebDAV 时仍返回 `source: relay` 及后端标识。发生回归时可按方法回退 Rust。本切片没有改变偏好文件格式、账号会话或密钥存储。本机未运行 iOS 真机或模拟器 UI 验收。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go test -c -o /dev/null ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
