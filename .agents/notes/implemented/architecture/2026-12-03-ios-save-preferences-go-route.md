# Agent Note: iOS 偏好保存入口迁到 Go

Status: implemented

## Problem

Go 已实现 `save_preferences` 的快照校验、版本比较、偏好写入和禁用剪贴板历史清理，iOS 仍通过 Rust dispatcher 保存偏好。读取和恢复链路已经迁到 Go，保存入口继续留在 Rust 会让 iOS 的偏好维护路径分裂。

## Decision

iOS 将 `save_preferences` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 和 HarmonyOS 继续使用 Rust。保留 `MSIME_CORE_ROUTE=save_preferences=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让保存和读取、恢复使用两套偏好存储实现。一次性迁移设置宿主专用的 `settings.save_preferences` 会扩大平台边界和验证范围，因此本切片只迁移通用保存入口。

## Consequences

iOS 的通用偏好保存使用 Go 的 compare-and-swap 存储和剪贴板历史清理逻辑。Android、HarmonyOS、设置宿主专用保存入口和其他平台行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSSavePreferencesRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
