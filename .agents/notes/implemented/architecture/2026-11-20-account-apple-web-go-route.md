# Agent Note: Apple 网页登录入口迁到 Go

Status: implemented

绑定用途的范围已由[账号绑定用途接入 Go](2026-11-30-account-link-purpose-go.md)取代，本文普通登录和宿主浏览器边界仍有效。

## Problem

Apple 网页登录的授权链接和回传 grant 仍由 Rust 账号入口处理，Go 账号客户端已经具备 verifier、挑战校验和会话保存。

## Decision

桌面目录会话的 `apple_web_start` 和 `apple_web_login` 默认由 Go 处理。授权开始返回 `authorizationUrl`、`expiresIn`、`codeVerifier`，完成后复用页面状态响应。带 `purpose:link` 的绑定流程、移动 `session_store` 和宿主浏览器集成边界继续回 Rust。

## Alternatives considered

在服务层自行生成 verifier 或拼接授权 URL 会绕过 Go 账号客户端的挑战校验和服务端来源约束。保留整个 Apple 网页路径在 Rust 会让桌面目录登录完成步骤无法共用 Go 会话代次，本片迁移已有无宿主回调的两步。

## Consequences

桌面 Apple 网页登录的网络和会话保存进入 Go，真正打开浏览器的设置页仍消费返回的授权链接。绑定和移动流程保持 Rust。

## Verification

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

其他平台登录迁移见 [账号平台登录完成](2026-11-20-account-platform-login-go-route.md)。
