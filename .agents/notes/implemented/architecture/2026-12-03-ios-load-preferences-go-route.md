# Agent Note: iOS 偏好读取入口迁到 Go

Status: implemented

## Problem

Go 已实现 `load_preferences` 的路径校验、文档读取、缓存和偏好快照转换，iOS 设置页仍通过 Rust dispatcher 读取共享偏好。iOS 与桌面因此没有共用同一条偏好读取路由。

## Decision

iOS 将 `load_preferences` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 和 HarmonyOS 继续使用 Rust。Go 复用 `core/prefs.PreferencesStore`，保留绝对路径、文档锁、未知键消费和快照 envelope 行为，并保留 `MSIME_CORE_ROUTE=load_preferences=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免路由表改动，但会保留偏好文档读取的双实现入口。一次性迁移 iOS 的保存和恢复入口会同时扩大写入边界与并发验证范围，本切片先迁移只读入口。

## Consequences

iOS 与桌面共用 Go 的偏好读取和快照转换逻辑，路由入口不访问网络或账号。Android、HarmonyOS 及偏好写入方法的现有路由不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSLoadPreferencesRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
