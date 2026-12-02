# Agent Note: 宿主会话存储的设置应用迁到 Go

Status: implemented

## Problem

账号 `preferences_apply` 的 `session_store` 请求仍由 Rust 处理。Go 已有设置应用、偏好修订号和会话代次检查，移动宿主无法复用同一套设置同步语义。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，调用 `Session.PrepareDesktopSettingsApply` 计算带账号代次检查的本地偏好结果，再按返回修订号写入偏好存储，并在关闭剪贴板历史时清理历史数据。错误映射与目录模式保持一致。

## Alternatives considered

继续让移动设置应用请求走 Rust 会保留重复的账号代次检查和偏好应用逻辑。直接写入偏好文件会绕过服务端 schema 和当前账号检查，因此复用已有 Session 方法。

## Consequences

宿主会话存储的设置应用共享 Go 的 schema 校验、账号代次检查、CAS 修订号和剪贴板历史清理语义。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 应用设置并写入本地偏好，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
