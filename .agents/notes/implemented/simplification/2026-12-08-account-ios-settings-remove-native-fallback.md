# Agent Note: 删除 iOS 设置同步的 Rust 原生回退

Status: implemented

## Problem

iOS 设置同步的字段映射、计划计算和偏好提交已经由 Go 的 `account_ios_settings` 实现，设置应用仍通过 `msime_client_account_ios_settings_*` cgo 适配绕过 Go。此前接通原生边界的决定见[ iOS 设置同步经 Go 接通原生边界](../architecture/2026-12-04-ios-account-settings-native-boundary-go.md)。

## Decision

`account_ios_settings_export` 和 `account_ios_settings_apply` 默认始终由 Go 处理。移除 `AccountIOSSettingsEngine` 依赖、iOS cgo 适配和设置 transport 注入字段，保留显式方法级 Rust 回退机制。

## Alternatives considered

继续使用原生适配可以让设置应用复用 Rust 的字段映射，但会让 Go 已覆盖的共享偏好计划存在第二套默认实现。把键盘扩展或 Swift 设置界面一起迁移会扩大到平台 UI 和宿主链接边界，因此不在本切片处理。

## Consequences

iOS 设置应用与其他平台共用 Go 的导出筛选、合并、计划、提交冲突和错误码逻辑。键盘扩展和显式 Rust 回退入口保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。
