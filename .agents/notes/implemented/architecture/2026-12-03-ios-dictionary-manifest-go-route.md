# Agent Note: iOS 词典清单入口迁到 Go

Status: implemented

## Problem

Go 已实现 `dictionary_manifest` 的资源目录、文件大小和清单内容校验，iOS 仍通过 Rust dispatcher 调用。Android 和桌面已经使用 Go，iOS 继续使用 Rust 会让词典清单入口分裂。

## Decision

iOS 将 `dictionary_manifest` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=dictionary_manifest=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留词典清单入口的双重实现。一次性迁移其他词典入口会扩大文件系统验证范围，因此本切片只迁移词典清单入口。

## Consequences

iOS 复用 Go 的词典清单校验和读取逻辑，其他词典入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSDictionaryManifestRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
