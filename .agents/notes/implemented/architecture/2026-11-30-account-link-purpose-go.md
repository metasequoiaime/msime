# Agent Note: 账号绑定用途接入 Go

Status: implemented

## Problem

Go 账号会话已经实现邮箱、Google ID token 和 Apple 网页的绑定 challenge 与完成操作，但 `account` 服务看到 `purpose:"link"` 就把整个请求交给 Rust。桌面账号页因此在普通登录走 Go 后，添加登录方式仍跨回 Rust。

本篇部分取代[账号平台登录完成迁到 Go](2026-11-20-account-platform-login-go-route.md)、[账号 Apple 网页登录迁到 Go](2026-11-20-account-apple-web-go-route.md)和[账号基础认证操作迁到 Go](2026-11-20-account-auth-go-route.md)中绑定用途继续保留 Rust 的范围。移动 `session_store`、宿主存储和其它未列出的账号动作仍按原笔记保留 Rust。

## Decision

目录会话且网络可用时，Go 处理这些绑定动作。

- `request_code` 的 `purpose:"link"` 只调用邮箱绑定 challenge。
- `login` 的 `purpose:"link"` 调用邮箱验证码绑定并发布服务端签发的新会话。
- `google_challenge`、`google_token_login` 的 `purpose:"link"` 只接受 ID token 流程，回环 target 直接按账号请求非法处理。
- `apple_web_start`、`apple_web_login` 的 `purpose:"link"` 复用 Go 的 PKCE 和绑定会话方法。

显式 `purpose:"login"` 与省略用途使用普通 Go 登录路径。未知用途、Google 授权码绑定、Huawei 绑定和带 `session_store` 的请求继续按 Rust 契约拒绝或回退。绑定完成时复用 `Session` 的账号身份检查、刷新锁、代次和服务端新会话写入。

## Alternatives considered

- **继续把所有 `purpose` 字段交给 Rust。** 可以避免入口分支，但会让已经有 Go 会话绑定原语的桌面账号页保留不必要的 Rust owner，因此没有采用。
- **把绑定请求当成普通登录请求。** 普通登录不携带当前账号令牌，也不会检查新会话是否属于当前用户，会把身份绑定误写成账号切换，因此没有采用。
- **同时支持 Huawei 绑定。** 现有宿主合同只为 Huawei 提供登录 challenge 和 ID token，Rust 也明确不支持 Huawei `purpose:"link"`，本片保持这个边界。

## Consequences

桌面目录账号的邮箱、Google 和 Apple 网页绑定现在使用 Go 网络与会话事务，显式登录用途也不再因为用途字段回退 Rust。移动注入存储、宿主 UI、Huawei 绑定和其它账号动作仍需要 Rust。

## Verification

- `go test ./core/svc -run 'AccountLinkPurpose' -count=1`
- `go test ./core/account ./core/svc ./core/router -count=1`
- `go test -race ./core/account ./core/svc ./core/router -count=1`
- `go vet ./core/account ./core/svc ./core/router`
- `pnpm run verify-notes`
- `git diff --check`

测试使用合成目录会话和本地 HTTPS 服务，确认绑定 challenge 带 `purpose:"link"`、登录令牌沿用当前会话、服务端新会话写回本地且 Rust caller 未被调用。未在真实账号或移动宿主上验收。
