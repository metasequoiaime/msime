# Agent Note: 账号云剪贴板桌面路径迁到 Go

Status: implemented

## Problem

桌面设置页的 `account_cloud_clipboard` 仍通过 Rust host-api 处理。Go 账号层已经有云剪贴板会话、端到端驱动、身份冲突处理和剪贴板 HTTP 客户端，但服务入口没有复用这些边界。移动端的 `session_store` 依赖宿主安全存储，不能在桌面目录服务里代答。

## Decision

`account_cloud_clipboard` 在 macOS、Linux 和 Windows 的目录会话路径默认由 Go 处理。服务层复用 `core/account.Session` 的账号令牌刷新、登录代次和剪贴板动作校验，覆盖列表、添加、删除、开关、设备管理、置顶、保留期和清空。端到端驱动通过 `Deps.E2ECodec` 注入同一份 `host-api` 引擎，Go 不解析或加载原生密钥协议。

请求带 `session_store`、没有目录、没有网络服务或没有注入 E2E 驱动时直接回 Rust。`preferences_directory` 会在 Go 发起账号请求前检查云剪贴板是否仍选择账号来源，发现中继或 WebDAV 配置时返回 `clipboard_source_changed`，避免旧窗口把请求发到错误来源。`create_identity:false` 对需要驱动的动作只允许使用本机已有身份。

## Alternatives considered

让 Go 读取移动端 `session_store` 的回调会把平台钥匙串、App Group 和 AndroidKeyStore 的所有权带进共享账号服务，破坏宿主注入存储的边界，因此保留移动请求的 Rust 路径。继续在 Rust 里包一层 Go 入口不能复用已经完成的 Go 会话和驱动校验，也无法减少桌面路径的 Rust 依赖。

## Consequences

桌面账号云剪贴板请求可以复用 Go 的认证和 E2E 实现，旧 Rust 路径仍覆盖移动安全存储和桌面旧宿主。Go 服务启动需要从 host-api transport 传入进程唯一的 E2E 引擎，旧 settings-host transport 未提供该能力时自动回退。账号来源检查增加一次本地偏好读取，偏好不可读时请求返回 `storage`。

## Verification

- `go generate ./core/router`
- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

关联的迁移总方案见 [NSGo Go core](../../proposed/architecture/2026-11-15-nsgo-go-core.md)。
