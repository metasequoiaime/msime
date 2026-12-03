# Agent Note: iOS 语音热词入口迁到 Go

Status: implemented

## Problem

Go 已实现 `voice_hotwords` 的词典读取和热词转换，iOS 仍通过 Rust dispatcher 调用。桌面和 Android 已经使用 Go，iOS 继续使用 Rust 会让语音热词入口分裂。

## Decision

iOS 将 `voice_hotwords` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=voice_hotwords=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留语音热词入口的双重实现。一次性迁移其他语音入口会扩大移动端宿主依赖验证范围，因此本切片只迁移语音热词入口。

## Consequences

iOS 复用 Go 的语音热词读取逻辑，其他语音入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSVoiceHotwordsRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
