# Agent Note: 宿主会话存储的 Google 令牌登录迁到 Go

Status: implemented

## Problem

账号 `google_token_login` 的 `session_store` 请求仍由 Rust 处理。Go 已有 Google ID token 校验、登录接口和宿主会话持久化能力，移动宿主无法复用同一套会话生命周期。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，严格校验登录用途，普通请求复用 `Session.SignInGoogleIDToken`，绑定用途复用 `Session.LinkGoogleIDToken`。成功后返回账号状态页并写入宿主会话。其他认证方式和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动 Google 令牌登录走 Rust 会保留重复的会话写入 owner。直接调用账号客户端登录会绕过会话代次、刷新锁和绑定账号检查，因此复用已有 Session 方法。

## Consequences

目录和宿主会话存储的 Google ID token 登录共享 Go 的请求校验、账号绑定和会话保存语义。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 交换 Google ID token 并写入宿主会话，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
