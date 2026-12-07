# Agent Note: 删除常用语的 iOS Rust 原生回退

Status: implemented

## Problem

Go 已经实现 `common_phrases` 的本地文件存储、锁、动作形状和错误码，iOS 设置应用仍注入 `msime_client_common_phrases`，使 NSGo 默认路径继续依赖 Rust。此前保留该适配的决定见[ iOS 常用语经 Go 接通原生边界](../architecture/2026-12-04-ios-common-phrases-native-boundary-go.md)。

## Decision

`common_phrases` 默认始终由 Go 处理。移除 `CommonPhrasesEngine` 依赖、iOS cgo 适配和设置 transport 注入字段。显式路由仍可按方法回退 Rust，键盘扩展直接使用的独立 Swift ABI不在本切片范围内。

## Alternatives considered

继续注入原生存储适配可以让 iOS 设置应用和键盘扩展共用 Rust 文件边界，但会让 Go 已覆盖的本地能力继续绕过 NSGo。把键盘扩展的 Swift 入口一起迁到 Go 会跨越扩展进程和原生 App Group 存储边界，超出本切片范围。

## Consequences

iOS、Android、macOS、Linux 和 Windows 设置调用同一份 Go 常用语存储实现，文件格式、锁和错误码保持不变。键盘扩展的 Swift 入口继续按原有宿主协议工作。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。
