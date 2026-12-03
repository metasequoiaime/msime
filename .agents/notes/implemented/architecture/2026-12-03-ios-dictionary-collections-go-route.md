# Agent Note: iOS 词典集合入口迁到 Go

Status: implemented

## Problem

Go 已实现 `dictionary_collections` 的词典集合操作和请求校验，iOS 仍通过 Rust dispatcher 调用。桌面和 Android 已经使用 Go，iOS 继续使用 Rust 会让词典集合入口分裂。

## Decision

iOS 将 `dictionary_collections` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=dictionary_collections=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留词典集合入口的双重实现。一次性迁移其他词典入口会扩大文件和个人词典验证范围，因此本切片只迁移词典集合入口。

## Consequences

iOS 复用 Go 的词典集合请求校验和操作逻辑，其他词典入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSDictionaryCollectionsRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`

## 宿主 Engine 接线

iOS 的 Go 路由通过 `DictionaryCollectionsEngine` 保留完整请求，直接调用 `msime_client_dictionary_collections`。集合文件、个人词库维护租约、导入和同步状态仍由 Rust Engine 与服务层持有，Go 不复制移动宿主的持久化规则。其他平台保持现有 Go 实现。
