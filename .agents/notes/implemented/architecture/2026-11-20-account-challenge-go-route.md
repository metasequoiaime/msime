# Agent Note: 账号平台登录挑战入口迁到 Go

Status: implemented

华为 challenge 的 Rust 保留范围已由[鸿蒙华为账号登录接入 Go](2026-11-30-account-huawei-login-go.md)取代，本文其余桌面 challenge 决定仍有效。

## Problem

桌面账号主入口的会话读取、验证码登录和头像操作已经迁到 Go，但 Apple challenge、Google challenge 和 Google 登录取消仍由 Rust 处理。Go 账号层已经实现相同的 nonce、回环地址校验和取消状态。

## Decision

桌面目录会话的 `apple_challenge`、`google_challenge` 和 `google_cancel` 默认由 Go 处理。Apple 和 Google ID-token challenge 返回 `challengeId`、`expiresIn`、`nonce`，Google 回环 challenge 返回校验过的 `authorizationUrl`，取消只取消 Go 会话中的进行中 Google 登录。Huawei challenge 和其他平台专属登录继续回 Rust，因为 Go 账号层没有对应的宿主实现。

## Alternatives considered

把浏览器监听、打开系统浏览器和平台 Account Kit 一起迁移会让共享服务接管宿主 UI 回调。只迁移取消而保留 challenge 会使 Go 取消无法覆盖 Go 发起的 challenge，当前采用三项中 Go 已具备完整协议边界的部分。

## Consequences

桌面 Apple/Google challenge 的请求校验和账号网络访问复用 Go 会话，Google 浏览器回调和平台专属登录仍由宿主/Rust 所有。移动 `session_store` 仍不会进入 Go 目录服务。

## Verification

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

基础账号认证迁移见 [账号基础认证操作](2026-11-20-account-auth-go-route.md)。
