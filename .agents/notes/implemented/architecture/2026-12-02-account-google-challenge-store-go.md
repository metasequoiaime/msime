# Agent Note: 宿主会话存储的 Google 登录挑战迁到 Go

Status: implemented

## Problem

账号 `google_challenge` 的 `session_store` 请求仍由 Rust 处理。Go 已有 Google ID token、账号绑定和回环登录挑战流程，移动宿主无法复用同一套挑战校验和会话生命周期。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，按 `purpose` 和 `target` 选择 `Session.GoogleIDTokenChallenge`、`Session.LinkGoogleIDTokenChallenge` 或 `Session.GoogleLoopbackChallenge`，返回挑战字段和回环授权地址。其他认证操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动 Google 挑战走 Rust 会保留重复的会话入口。直接调用账号客户端会绕过绑定用途、回环授权地址校验和宿主会话存储语义，因此复用已有 Session 方法。

## Consequences

宿主会话存储的 Google 登录挑战共享 Go 的挑战响应、回环地址和绑定账号校验。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 返回 Google challenge 和 nonce，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
