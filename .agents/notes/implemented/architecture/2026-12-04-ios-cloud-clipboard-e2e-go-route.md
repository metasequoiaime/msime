# Agent Note: iOS 云剪贴板 E2E 入口迁到 Go

Status: implemented

## Problem

桌面 `cloud_clipboard_e2e` 已经由 Go 复用 `E2ECodec`，iOS 的同一 wire 方法仍绕过 Go 路由，直接由 Rust dispatcher 处理。iOS 设置进程已经通过静态 `libmsime_host_api.a` 提供 `msime_client_call`，还需要让 Go 入口使用同一份 Rust 无状态驱动。

## Decision

iOS 将 `cloud_clipboard_e2e` 默认切换到 Go。iOS transport 的 `E2ECodec.E2EDrive` 直接调用既有 `msime_client_cloud_clipboard_e2e` ABI，只解析标准 envelope 并把 value 交给 `core/svc`。Go 不复制端到端协议，也不保存密钥串或网络状态。`E2EHasIdentity` 与 `E2EOtherIdentity` 在这一切片中保持不可用，因为 iOS 账号云剪贴板仍由 Rust 路由处理，Go 入口只需要 `E2EDrive`。

保留 `MSIME_CORE_ROUTE=cloud_clipboard_e2e=rust` 逐方法回退。Android、HarmonyOS 和其他未列出的平台继续使用原有路由。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免 transport 增加 ABI 适配，但会让同一个 sans-IO wire 入口在桌面和 iOS 分裂。为 iOS 新增独立的密钥串检查 ABI 会扩大 host-api 公共契约，而本切片的 Go 路由不调用这两个检查方法，因此延后。复制 Rust E2E 协议会产生第二份加密实现，破坏已有 Engine runtime 的单一所有者边界，因此没有采用。

## Consequences

iOS 的 Go 路由与桌面共用 `cloud_clipboard_e2e` 请求校验、envelope 处理和错误边界，同时继续由 Rust Engine runtime 负责协议实现。账号云剪贴板仍走原有 Rust 路径，直到 iOS 获得支持身份检查的原生边界。出现回归时可以按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go test -c ./core/router`
- `pnpm run verify-notes`
- `git diff --check`

本机未链接 iOS 静态库，也未做 iOS 真机验收。
