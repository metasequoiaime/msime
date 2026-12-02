# Agent Note: 宿主会话存储的设置上传迁到 Go

Status: implemented

## Problem

账号 `preferences_upload` 的 `session_store` 请求仍由 Rust 处理。Go 已有按宿主版本过滤本地设置、读取服务端 schema、合并云端偏好和按会话代次写回的流程，移动宿主无法复用同一套设置同步语义。

## Decision

Go 通过 `HostSessionStorage` 创建实名会话，调用 `Session.UploadDesktopSettings` 读取和过滤本地设置、合并服务端偏好并上传，复用现有偏好错误映射。偏好目录仍由宿主提供并要求绝对路径。

## Alternatives considered

继续让移动设置上传走 Rust 会保留重复的偏好 schema、过滤和账号刷新 owner。直接调用账号客户端上传未经宿主版本过滤的本地文档会改变设置同步契约，因此复用已有 Session 方法。

## Consequences

宿主会话存储的设置上传共享 Go 的偏好 schema、版本过滤、账号代次和错误映射语义。移动宿主不再因存储来源切换 Rust。

## Verification

新增合成 HTTPS 和宿主会话存储测试，确认 Go 上传过滤后的偏好并返回新修订号，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
