# Agent Note: 云剪贴板 Provider socket 请求迁到 Go

Status: implemented

## Problem

`cloud_clipboard_provider_request` 是 Linux 宿主向用户自有 Provider 转发云剪贴板动作的无状态入口。Rust 入口在进入 socket 前校验操作和设备编号、限制请求大小，并对 Provider 回包执行有界 JSON 对象检查。`cloud_clipboard_source` 读取本机偏好，决定后续使用账号还是自建中继，并返回中继后端和偏好修订号。

## Decision

Go 在 Linux 默认接管 `cloud_clipboard_provider_request`，并保留 `MSIME_CORE_ROUTE=cloud_clipboard_provider_request=rust` 回退。Go 只校验 Provider 入口协议允许的九种动作、文本和设备编号边界，复用 Unix socket 所有者检查、换行帧和 30 秒有界读取。`cloud_clipboard_source` 在 macOS、Linux、Windows 默认由 Go 读取共享偏好，Android 和 iOS 保留 Rust，桌面仍保留 `MSIME_CORE_ROUTE=cloud_clipboard_source=rust` 回退。账号凭据、端到端密钥、中继状态和剪贴板存储继续留在 Provider 或账号组件中。

## Alternatives considered

继续让 Rust 处理该 socket 可以避免复制动作校验，但会使 Linux Provider IPC 迁移停留在 Rust。把全部云剪贴板业务搬进 Go 会越过无状态 host-api 边界并重复账号、中继和密钥实现，因此没有采用。

## Consequences

Linux 云剪贴板 Provider 的传输边界进入 Go，业务响应仍按 JSON 对象原样交给宿主。来源查询只暴露 `source`、`backend` 和 `revision`，不暴露令牌或账号密码。新增动作时必须先同步 Rust `validate_request` 和 Go 的入口校验，避免某个平台把未授权动作送入 Provider。

## Verification

- `go generate ./core/router`
- `go test ./core/online ./core/svc ./core/router`
- `go test -race ./core/online ./core/svc ./core/router`
- `go vet ./core/online ./core/svc ./core/router`
- `GOOS=linux GOARCH=amd64 go test -c ./core/router`
- `GOOS=windows GOARCH=amd64 go test -c ./core/router`
- `git diff --check`
