# Agent Note: 账号匿名会话准备迁到 Go

Status: implemented

## Problem

账号主入口的目录会话操作已经大部分迁到 Go，但 `ensure_anonymous` 仍由 Rust 处理。Go 账号层已有匿名身份、匿名会话文件和刷新锁实现，独立的 `ensure_anonymous_account` 入口也已经使用它们。

## Decision

目录模式的 `ensure_anonymous` 默认由 Go 处理，复用 `EnsureAnonymousAccountWith` 和目录匿名会话布局。移动 `session_store`、旧会话目录、平台客户端和其他账号专属操作继续回 Rust。成功返回 `true`，与 Rust account action 保持一致。无网络目录请求在已有有效匿名会话时直接返回 `true`，没有会话时返回 `account_unavailable`，边界见[账号匿名会话无网络边界迁到 Go](./2026-12-01-account-ensure-anonymous-no-network.md)。

## Alternatives considered

在服务层复制匿名身份或匿名会话文件逻辑会让账号主入口和独立匿名入口产生两套刷新与身份锁。把目录匿名准备继续留在 Rust 会让桌面账号主入口无法共用 Go 的匿名会话实现。

## Consequences

桌面目录账号入口和独立匿名入口共用 Go 匿名账号准备，移动安全存储仍由 Rust 持有。匿名身份文件和会话文件的现有边界保持不变。

## Verification

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

账号其他目录会话迁移见 [账号平台登录完成](2026-11-20-account-platform-login-go-route.md)。
