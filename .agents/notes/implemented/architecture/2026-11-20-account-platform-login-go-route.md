# Agent Note: 账号平台登录完成操作迁到 Go

Status: implemented

鸿蒙华为登录的范围已由[鸿蒙华为账号登录接入 Go](2026-11-30-account-huawei-login-go.md)取代，本文其余平台登录决定仍有效。

绑定用途的范围已由[账号绑定用途接入 Go](2026-11-30-account-link-purpose-go.md)取代。

## Problem

Apple challenge、Google challenge 和 Google 取消已经迁到 Go，但 challenge 完成仍由 Rust 处理。桌面目录会话的 Apple identity token、Google 授权码和 Google ID token 已有 Go 校验与会话保存实现。

## Decision

桌面目录会话的 `apple_login`、`google_code_login` 和 `google_token_login` 默认由 Go 处理，成功结果复用页面状态响应。带 `purpose:link` 的账号绑定请求不在本片处理，服务层把它们逐请求回 Rust，避免把新的绑定流程误当成普通登录。

Huawei 登录、Apple/Google 浏览器回调、移动 `session_store` 和其他平台专属流程继续保留 Rust。

## Alternatives considered

把登录用途和绑定用途共用 Go action 结构会允许字段校验遗漏，导致绑定请求写入普通登录路径。一次迁移 Huawei 与浏览器回调会引入平台宿主 UI 和 Account Kit 边界，本片只接入 Go 已有的无宿主回调方法。

## Consequences

桌面账号登录完成步骤与 Go challenge 共用会话代次、令牌校验和存储锁，绑定登录方式仍由 Rust 负责。后续迁移绑定用途时需要单独复用 account_ops 的身份约束。

## Verification

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

登录挑战迁移见 [账号登录挑战](2026-11-20-account-challenge-go-route.md)。
