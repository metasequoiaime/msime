# Agent Note: iOS 生词本添加入口迁到 Go

Status: implemented

## Problem

Go 已实现 `personal_wordbook_add` 的目录、候选词和释义校验及写入逻辑，iOS 仍通过 Rust dispatcher 调用。桌面和 Android 已经使用 Go，iOS 继续使用 Rust 会让生词本入口分裂。

## Decision

iOS 将 `personal_wordbook_add` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=personal_wordbook_add=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留生词本入口的双重实现。一次性迁移其他生词本入口会扩大词库写入验证范围，因此本切片只迁移添加入口。

## Consequences

iOS 复用 Go 的生词本校验和写入逻辑，其他生词本入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSPersonalWordbookAddRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
