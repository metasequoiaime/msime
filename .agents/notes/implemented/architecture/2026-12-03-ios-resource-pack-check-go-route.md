# Agent Note: iOS 资源包更新检查入口迁到 Go

Status: implemented

## Problem

Go 已实现 `resource_pack_check_grammar_updates` 的资源包路径校验和更新检查，iOS 仍通过 Rust dispatcher 调用。iOS 的资源包查询、安装、取消、移除和校验入口已经使用 Go，更新检查入口继续使用 Rust 会让同一资源包流程分裂。

## Decision

iOS 将 `resource_pack_check_grammar_updates` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=resource_pack_check_grammar_updates=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留资源包流程的双重实现。一次性迁移其余资源包操作会扩大文件系统验证范围，因此本切片只迁移资源包更新检查入口。

## Consequences

iOS 复用 Go 的资源包更新检查逻辑，其他资源包入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSResourcePackCheckGrammarUpdatesRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
