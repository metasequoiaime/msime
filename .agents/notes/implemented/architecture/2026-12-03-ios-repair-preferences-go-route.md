# Agent Note: iOS 偏好修复入口迁到 Go

Status: implemented

## Problem

Go 已实现 `repair_preferences` 的可读偏好修复逻辑，iOS 仍通过 Rust dispatcher 调用。损坏文档恢复已经迁到 Go，保留 Rust 修复入口会让同一维护链路使用两套实现。

## Decision

iOS 将 `repair_preferences` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 和 HarmonyOS 继续使用 Rust。保留 `MSIME_CORE_ROUTE=repair_preferences=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让可读偏好修复与 Go 的读取、恢复实现分裂。一次性迁移保存和导入入口会扩大验证范围，因此本切片只迁移已有 iOS 修复入口。

## Consequences

iOS 的可读偏好修复使用 Go 的 `PreferencesStore.Recover`。Android、HarmonyOS 和其他偏好写入入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSRepairPreferencesRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
