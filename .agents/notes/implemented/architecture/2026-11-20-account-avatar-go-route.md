# Agent Note: 账号头像操作迁到 Go

Status: implemented

## Problem

账号主入口的 Go 路径已经覆盖页面读取、认证生命周期、偏好读取和资料修改，但头像读取与上传仍在 Rust。Go 账号层已经有 URL 白名单、图片格式与大小边界、网络读取和页面资料投影。

## Decision

桌面目录会话的 `avatar` 和 `upload_avatar` 默认由 Go 处理。头像读取复用 `Session.Avatar` 的安全 URL、响应大小和图片格式校验，返回与 Rust 相同的 data URL 或 `null`。上传复用本地普通文件、PNG/JPEG、1 MiB 和会话认证校验，再通过 `ProfileForPage` 返回脱敏资料。

相对路径、非图片、超限文件和移动 `session_store` 继续走已有 Go 边界或 Rust 回退，设置窗口的文件选择器仍由宿主负责传入路径。

## Alternatives considered

在服务层直接读取头像文件或自行拼接远程 URL 会绕过 `core/account` 的路径、URL 和响应校验。一次迁移头像与账号删除、偏好同步应用会把破坏性操作和宿主 CAS 混在同一片，本片只接入头像动作。

## Consequences

桌面账号页的头像读取和上传复用 Go 账号客户端与页面模型，Rust 仍保留移动安全存储和复杂账号操作。真实头像网络响应仍受 Go 网络策略和账号会话代次约束。

## Verification

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

前置账号资料迁移见 [账号偏好读取与资料操作](2026-11-20-account-preferences-go-route.md)。
