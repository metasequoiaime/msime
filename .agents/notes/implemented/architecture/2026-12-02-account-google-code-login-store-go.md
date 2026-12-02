# Agent Note: 宿主会话存储的 Google 验证码登录迁到 Go

Status: implemented

## Problem

账号 `google_code_login` 的 `session_store` 请求仍由 Rust 处理。Go 已有 Google 验证码校验、登录接口和宿主会话写入能力，移动宿主仍无法复用这条登录生命周期。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，复用 `Session.SignInGoogle` 校验 challenge 和验证码、交换令牌并保存登录会话。其他 Google 登录形式、未迁移认证操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动 Google 验证码登录走 Rust 会保留重复的令牌写入路径。直接调用客户端登录会绕过 Go 的会话代次和刷新锁，因此复用会话方法。

## Consequences

目录和宿主会话存储的 Google 验证码登录共享 Go 的账号状态投影、会话保存和错误映射。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 交换 Google 登录令牌并写入宿主会话，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
