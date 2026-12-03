# Agent Note: iOS WebDAV 探测入口迁到 Go

Status: implemented

## Problem

Go 已实现 `cloud_clipboard_webdav_probe` 的请求校验和 WebDAV 探测，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `cloud_clipboard_webdav_probe` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=cloud_clipboard_webdav_probe=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留 WebDAV 探测入口的双重实现。一次性迁移云剪贴板其他入口会扩大网络和凭据验证范围，因此本切片只迁移探测入口。

## Consequences

iOS 复用 Go 的 WebDAV 请求校验逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSWebDAVProbeRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
