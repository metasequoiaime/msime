# Agent Note: iOS 偏好修复入口迁到 Go

Status: implemented

## Problem

Go 已实现 `recover_preferences` 的损坏偏好恢复和备份逻辑，iOS 仍通过 Rust dispatcher 调用。其他偏好读取入口已经迁到 Go，恢复入口继续留在 Rust 会让 iOS 的维护路径分裂。

## Decision

iOS 将 `recover_preferences` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 和 HarmonyOS 继续使用 Rust。保留 `MSIME_CORE_ROUTE=recover_preferences=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让偏好损坏恢复与 Go 的读取、默认恢复使用两套实现。一次性迁移其他偏好维护入口会扩大验证范围，因此本切片只迁移已有 iOS 恢复入口。

## Consequences

iOS 的偏好损坏恢复使用 Go 的 `PreferencesStore.RecoverMalformed`。Android、HarmonyOS 和其他偏好写入入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSRecoverPreferencesRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
