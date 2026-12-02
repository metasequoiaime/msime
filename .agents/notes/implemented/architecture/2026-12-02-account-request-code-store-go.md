# Agent Note: 宿主会话存储的验证码请求迁到 Go

Status: implemented

## Problem

账号 `request_code` 的 `session_store` 请求仍由 Rust 处理。Go 已有登录验证码和已登录账号绑定验证码的客户端与会话方法，移动宿主仍无法复用请求校验和错误映射。

## Decision

Go 通过 `HostSessionStorage` 创建登录会话，严格校验 `provider`、`target` 和 `purpose`。普通登录用途调用 `RequestCodeDetailed`，绑定用途调用需要实名会话的 `LinkRequestCode`，返回现有页面挑战投影。网络、宿主会话原语和未迁移认证操作继续保留原有边界。

## Alternatives considered

继续让 `session_store` 请求走 Rust 会保留重复的验证码请求 owner。直接调用客户端 challenge 会绕过绑定用途需要登录会话的检查，因此复用 `Session` 方法。

## Consequences

目录和宿主会话存储的验证码请求共享 Go 的请求验证、账号错误映射和绑定语义。移动宿主的 `request_code` 不再因为会话来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 请求验证码并只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
