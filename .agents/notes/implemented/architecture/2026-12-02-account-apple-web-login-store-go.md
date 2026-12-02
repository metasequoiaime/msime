# Agent Note: 宿主会话存储的 Apple Web 登录完成迁到 Go

Status: implemented

## Problem

账号 `apple_web_login` 的 `session_store` 请求仍由 Rust 处理。Go 已有 Apple 网页登录和账号绑定完成流程，移动宿主无法复用同一套会话写入和绑定账号检查。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，按 `purpose` 选择 `Session.SignInAppleWeb` 或 `Session.LinkAppleWeb`，校验授权码和 PKCE verifier，成功后返回账号状态页。其他认证操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动 Apple Web 完成请求走 Rust 会保留重复的会话写入 owner。直接调用账号客户端登录会绕过会话代次、刷新锁和绑定账号检查，因此复用已有 Session 方法。

## Consequences

宿主会话存储的 Apple Web 登录完成阶段共享 Go 的授权码校验、登录会话保存和账号绑定语义。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 交换 Apple Web grant 并写入宿主会话，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
