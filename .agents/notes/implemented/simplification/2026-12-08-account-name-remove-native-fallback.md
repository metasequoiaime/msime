# Agent Note: 删除昵称计算的 iOS Rust 原生回退

Status: implemented

## Problem

昵称规范化和展示名计算已经由 Go 的 `account.PresentName` 统一实现，iOS 设置应用仍把 `account_name` 注入到 `msime_client_account_name`，导致 NSGo 默认路径继续绕过 Go。

## Decision

`account_name` 默认始终由 Go 处理。移除 `AccountNameEngine` 依赖、iOS cgo 适配和设置 transport 注入字段，保留显式方法级 Rust 回退机制。

## Alternatives considered

继续使用 iOS 原生纯计算可以复用键盘扩展的实现，但会让设置应用的昵称规则继续存在第二个宿主边界。把键盘扩展的独立 ABI 一起迁移会扩大到 Swift 扩展和宿主链接范围，因此不在本切片处理。

## Consequences

iOS、桌面和 Android 设置调用同一份 Go 昵称校验和规范化。键盘扩展直接使用的 Swift/Rust ABI 保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。
