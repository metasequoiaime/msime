# Agent Note: 宿主会话存储的 Apple 登录挑战迁到 Go

Status: implemented

## Problem

账号 `apple_challenge` 的 `session_store` 请求仍由 Rust 处理。Go 已有 Apple 登录挑战和宿主会话访问能力，移动宿主无法复用同一套挑战校验和会话生命周期。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，调用 `Session.AppleChallenge` 获取带 nonce 的 Apple 登录挑战，返回挑战 ID、过期时间和 nonce。其他认证操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动 Apple 挑战走 Rust 会保留重复的会话入口。直接调用账号客户端会绕过宿主会话存储的读取、刷新和锁语义，因此复用已有 Session 方法。

## Consequences

宿主会话存储的 Apple 登录挑战共享 Go 的挑战响应校验和会话读取语义。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 返回 Apple 挑战和 nonce，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
