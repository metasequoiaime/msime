# Agent Note: iOS 偏好恢复入口迁到 Go

Status: implemented

## Problem

Go 已实现 `restore_default_preferences` 的版本比较、默认文档替换和剪贴板历史清理，iOS 设置页仍通过 Rust dispatcher 恢复偏好。只迁移读取入口后，iOS 的恢复操作仍跨越两个实现。

## Decision

iOS 将 `restore_default_preferences` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 和 HarmonyOS 继续使用 Rust。Go 复用 `core/prefs.PreferencesStore.RestoreDefaults` 和禁用剪贴板历史清理逻辑，保留 `MSIME_CORE_ROUTE=restore_default_preferences=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免修改写入路由，但会使读取已迁到 Go、恢复仍留在 Rust，偏好版本比较和写入边界继续分裂。一次性迁移保存、导入和恢复所有偏好入口会扩大并发验证范围，因此本切片只迁移已有 iOS 恢复入口。

## Consequences

iOS 与桌面共用 Go 的偏好恢复和剪贴板历史清理逻辑。Android、HarmonyOS 和其他偏好写入入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSRestoreDefaultPreferencesRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
