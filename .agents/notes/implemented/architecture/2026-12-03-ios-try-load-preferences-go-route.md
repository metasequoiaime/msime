# Agent Note: iOS 偏好非阻塞读取入口迁到 Go

Status: implemented

## Problem

Go 已实现 `try_load_preferences` 的非阻塞锁读取，iOS 仍通过 Rust dispatcher 调用。普通偏好读取已迁到 Go，保留 Rust 入口会让同一组偏好读取路径使用两套实现。

## Decision

iOS 将 `try_load_preferences` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 和 HarmonyOS 继续使用 Rust。保留 `MSIME_CORE_ROUTE=try_load_preferences=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会使普通读取与非阻塞读取分属两个实现。一次性迁移其他偏好维护入口会扩大验证范围，因此本切片只迁移已有 iOS 偏好读取入口。

## Consequences

iOS 的两种偏好读取都使用 Go 的 `PreferencesStore`。Android、HarmonyOS 和其他偏好写入入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSTryLoadPreferencesRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
