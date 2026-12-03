# Agent Note: iOS 音乐包入口迁到 Go

Status: implemented

## Problem

Go 已实现 `music_pack` 的路径、包名和清单校验，iOS 仍通过 Rust dispatcher 调用。桌面和 Android 已经使用 Go，iOS 继续使用 Rust 会让音乐包入口分裂。

## Decision

iOS 将 `music_pack` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=music_pack=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留音乐包入口的双重实现。一次性迁移其他资源包和声音包入口会扩大文件系统验证范围，因此本切片只迁移音乐包入口。

## Consequences

iOS 复用 Go 的音乐包校验和读取逻辑，其他资源包入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSMusicPackRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
