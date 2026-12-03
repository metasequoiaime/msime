# Agent Note: iOS SCEL 词典文本入口迁到 Go

Status: implemented

## Problem

Go 已实现 `dictionary_scel_text` 的 SCEL 数据解析入口，iOS 仍通过 Rust dispatcher 调用。桌面和 Android 已经使用 Go，iOS 继续使用 Rust 会让 SCEL 词典入口分裂。

## Decision

iOS 将 `dictionary_scel_text` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=dictionary_scel_text=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留 SCEL 词典入口的双重实现。一次性迁移其他词典入口会扩大二进制解析验证范围，因此本切片只迁移 SCEL 文本入口。

## Consequences

iOS 复用 Go 的 SCEL 数据解析逻辑，其他词典入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSDictionaryScelTextRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
