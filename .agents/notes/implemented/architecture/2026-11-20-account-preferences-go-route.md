# Agent Note: 账号偏好读取与资料操作迁到 Go

Status: implemented

## Problem

账号主入口的页面读取和基础认证已经迁到 Go，但账号偏好读取、昵称修改和移除头像仍由 Rust 处理。Go 会话层已经实现这些 API 和页面模型，继续保留整段 Rust 路径会让桌面账号页跨越两套协议投影。

## Decision

桌面目录会话的 `preferences_schema`、`preferences_load`、`rename` 和 `remove_avatar` 默认由 Go 处理。偏好 schema 使用页面的 camelCase 投影，偏好文档沿用账号服务的 snake_case 模型，资料操作复用 `ProfileForPage` 的脱敏和头像规则。所有支持的动作继续采用严格字段校验。

偏好上传、应用、账号删除、头像读取与上传、平台登录和移动宿主存储继续逐请求回 Rust。Go 不接管宿主偏好目录写入或平台文件选择器。

## Alternatives considered

把所有偏好同步操作一起迁移会把本机偏好 CAS、设置 edition 和宿主锁引入账号服务，超出账号会话切片。只迁移 `preferences_load` 而保留 schema 和资料操作会让页面字段协议仍由 Rust 独占，未采用。

## Consequences

桌面账号页的读取、昵称修改和移除头像共用 Go 会话与页面投影，复杂同步和平台集成继续有 Rust 回退。后续迁移偏好上传或应用时必须保持宿主偏好 CAS 和 edition 归属不变。

## Verification

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

账号页面和认证前置迁移见 [账号只读操作](2026-11-20-account-read-go-route.md) 与 [账号基础认证](2026-11-20-account-auth-go-route.md)。
