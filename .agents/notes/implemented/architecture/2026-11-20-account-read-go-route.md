# Agent Note: 账号只读页面操作迁到 Go

Status: implemented

## Problem

账号主入口 `account` 同时承载登录、会话、偏好同步、头像和页面读取。Go 账号层已经实现目录会话和页面脱敏模型，但把整个入口一次迁移会同时改变移动安全存储、浏览器登录和偏好同步的边界。

## Decision

`account` 在 macOS、Linux 和 Windows 的目录会话路径默认由 Go 处理 `status`、`providers` 和 `profile` 三个页面只读操作。Go 复用 `core/account.Session`、`StatusForPage`、`ProvidersForPage` 和 `ProfileForPage`，保持 camelCase 页面响应、头像 URL 过滤、首选昵称和 provider 名称规则。

带 `session_store`、`legacy_directory`、不支持的账号操作、缺少网络服务或其他移动路径的请求继续逐请求回 Rust。目录、来源组合、`client_agent` 和外层 JSON 仍先在 Go 做与 Rust 相同的边界校验；支持的只读动作使用严格字段校验，额外字段返回 `account_invalid`。

## Alternatives considered

一次迁移全部登录和偏好操作会把浏览器回调、Google 取消、匿名会话、宿主安全存储及设置同步一起带入共享服务，难以保持当前宿主所有权。只迁移 `status` 的收益不足以覆盖账号页请求，加入 `providers` 和 `profile` 让页面首屏读取共享同一套 Go 脱敏模型。

## Consequences

桌面账号页的三种只读读取现在由 Go 直接完成，移动端和登录写操作保持 Rust。`account` 方法仍是一个统一 wire 入口，未迁移操作可以在不改变路由表的情况下逐请求回退。Go 生产启动需要已有的网络服务，目录状态读取不会访问网络。

## Verification

- `go generate ./core/router`
- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

账号聊天和云剪贴板的目录会话迁移分别见 [聊天流](2026-11-20-account-chat-stream-go-route.md) 和 [云剪贴板](2026-11-20-account-cloud-clipboard-go-route.md)。
