# Agent Note: 账号基础认证操作迁到 Go

Status: implemented

绑定用途的范围已由[账号绑定用途接入 Go](2026-11-30-account-link-purpose-go.md)取代，本文普通账号认证和移动存储边界仍有效。

## Problem

账号主入口的页面读取已经迁到 Go，但桌面目录会话仍把验证码请求、短信登录和退出会话交给 Rust。Go 账号会话已经具备这些操作的刷新锁、登录代次和会话清理语义。

## Decision

在同一个桌面目录会话 Go 路径中加入 `request_code`、`login`、`logout` 和 `forget`。请求验证码和登录只接受 Rust 旧入口的登录用途字段，登录结果复用页面状态响应；退出返回 `null`，忘记会话也返回 `null`。Go 继续让 `session_store`、旧会话目录、绑定登录方式和其他未迁移操作回 Rust。

每个支持的操作在服务层使用严格字段结构校验，账号会话负责 provider、验证码、令牌、刷新和本地文件锁校验。外层目录、来源组合和 `client_agent` 校验与账号页面只读路径共用。

## Alternatives considered

只迁移验证码请求会让登录仍跨越两套会话实现，无法验证 Go 登录保存和代次失效。一次迁移所有浏览器、Apple、Huawei 和偏好同步操作会把宿主回调与平台存储边界一起带入，本片保留这些操作的 Rust 所有权。

## Consequences

桌面目录账号会话的基础登录生命周期逐步进入 Go，移动和复杂宿主路径继续安全回退。登录流程仍通过 Go `BackendClient`，没有复制账号令牌或刷新协议。

## Verification

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

页面读取的前置迁移见 [账号只读操作](2026-11-20-account-read-go-route.md)。
