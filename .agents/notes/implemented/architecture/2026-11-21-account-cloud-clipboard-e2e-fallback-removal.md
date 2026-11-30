# Agent Note: 账号云剪贴板移除桌面 E2E Rust 回退

Status: implemented

## Problem

桌面目录会话的 `account_cloud_clipboard` 已经复用 Go 账号客户端和注入的 `E2ECodec`，但缺少 Engine 时仍会把整个请求转给 Rust。这样账号云剪贴板的 E2E 依赖接线错误会被旧 host-api 路径掩盖。

## Decision

当请求使用桌面目录会话、网络服务已注入且缺少 `E2ECodec` 时，Go 直接返回 `engine_unavailable`，不调用 `Deps.Rust`。`session_store`、`legacy_directory`、网络服务未注入和显式 `MSIME_CORE_ROUTE=account_cloud_clipboard=rust` 仍保留 Rust 路径。账号会话继续把密钥串协议交给 Engine，不在 Go 中解析或持久化端到端状态。

## Alternatives considered

- **继续把缺少 Engine 的目录请求交给 Rust** — 可以兼容旧设置进程，但会让桌面 Go 账号路径依赖隐式 host-api 回退，并掩盖 Engine 注入缺失，因此没有采用。
- **同时迁移 `session_store` 和旧目录来源** — 这些来源依赖移动宿主安全存储或旧目录语义，超出本次桌面 Engine 依赖收窄范围，因此没有采用。

## Consequences

桌面目录会话的端到端依赖缺失会立即暴露为明确的 Engine 错误，正常路径和移动宿主兼容路径不变。旧设置进程若要使用目录会话的云剪贴板，必须注入与 wire E2E 入口相同的 Engine 能力。

## Verification

- `gofmt -w core/svc/account_cloud_clipboard.go core/svc/account_cloud_clipboard_test.go`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go test -count=1 ./core/svc ./core/router/... -run 'AccountCloudClipboard|CloudClipboardE2E'`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go vet ./core/svc ./core/router/...`
- `pnpm run verify-notes`
- `git diff --check`
