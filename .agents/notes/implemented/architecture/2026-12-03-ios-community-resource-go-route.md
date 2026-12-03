# Agent Note: iOS 社区资源库入口迁到 Go

Status: implemented

## Problem

Go 已实现 `community_resource_library` 的路径校验和资源库读写，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `community_resource_library` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=community_resource_library=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留社区资源库入口的双重实现。一次性迁移其他社区入口会扩大文件读写验证范围，因此本切片只迁移资源库入口。

## Consequences

iOS 复用 Go 的社区资源库逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSCommunityResourceRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`

## 宿主 ABI 接线

iOS 的社区 Go 路由在遇到仍需原生社区实现的边界时，通过 `CommunityEngine` 调用 `msime_client_community`，不再经过通用 Rust dispatcher。Go 已实现的社区资源、皮肤和审核路径继续由 Go 处理。
