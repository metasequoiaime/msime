# Agent Note: 宿主会话存储的 Apple Web 登录开始迁到 Go

Status: implemented

## Problem

账号 `apple_web_start` 的 `session_store` 请求仍由 Rust 处理。Go 已有 PKCE verifier、Apple 授权挑战和账号绑定流程，移动宿主无法复用同一套会话检查。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，按 `purpose` 选择 `Session.AppleWebStart` 或 `Session.LinkAppleWebStart`，生成 PKCE verifier 并请求 Apple 授权 URL。返回授权地址、过期时间和 verifier，供后续回传登录使用。其他认证操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动 Apple Web 开始请求走 Rust 会保留重复的 PKCE 和账号绑定 owner。直接调用客户端挑战会绕过绑定用途需要实名会话的检查，因此复用 Session 方法。

## Consequences

目录和宿主会话存储的 Apple Web 登录开始阶段共享 Go 的授权 URL 校验、PKCE 和账号绑定语义。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 返回 Apple 授权 URL 和 PKCE verifier，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
