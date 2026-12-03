# Agent Note: iOS MCP 安装入口迁到 Go

Status: implemented

## Problem

Go 已实现 `mcp_install` 的请求校验和客户端配置写入，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用，造成同一入口在移动平台之间实现不一致。

## Decision

iOS 将 `mcp_install` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=mcp_install=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留同一入口的双重实现。一次性迁移其他 MCP 入口会扩大验证范围，因此本切片只迁移安装入口。

## Consequences

iOS 复用 Go 的 MCP 客户端安装逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSMCPInstallRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
