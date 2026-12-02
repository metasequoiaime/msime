# Agent Note: 宿主会话存储的登录迁到 Go

Status: implemented

## Problem

账号 `login` 的 `session_store` 请求仍由 Rust 处理。Go 已有验证码登录、账号绑定和宿主会话持久化能力，移动宿主无法复用同一套登录代次和错误映射。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，严格校验登录 action 的 `purpose`。普通登录调用 `Session.SignIn`，绑定用途调用 `Session.LinkEmail`，成功后返回账号状态页并由会话存储保存新令牌。其他平台登录方式、未迁移认证操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动登录走 Rust 会保留重复的令牌保存和刷新锁 owner。直接调用账号客户端登录会绕过 `Session` 的代次与存储写入，因此复用会话方法。

## Consequences

目录和宿主会话存储的邮箱验证码登录共享 Go 的会话生命周期、存储锁和状态投影。移动宿主的 `login` 不再因为会话来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 登录并写入宿主会话，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
