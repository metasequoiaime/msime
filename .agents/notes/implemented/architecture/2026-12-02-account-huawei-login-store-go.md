# Agent Note: 宿主会话存储的华为令牌登录迁到 Go

Status: implemented

## Problem

账号 `huawei_login` 的 `session_store` 请求仍由 Rust 处理。Go 已有华为 ID token 校验、登录接口和宿主会话持久化能力，移动宿主仍无法复用同一套会话生命周期。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，复用 `Session.SignInHuaweiIDToken` 校验 challenge 和 ID token、交换令牌并保存登录会话。其他认证方式和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动华为登录走 Rust 会保留重复的会话写入 owner。直接调用账号客户端登录会绕过会话代次和刷新锁，因此复用会话方法。

## Consequences

目录和宿主会话存储的华为 ID token 登录共享 Go 的请求校验、账号状态投影和会话保存语义。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 交换华为 ID token 并写入宿主会话，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
