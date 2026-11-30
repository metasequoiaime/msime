# Agent Note: 账号桌面设置同步操作迁到 Go

Status: implemented

## Problem

账号主入口的偏好 schema 和读取已经迁到 Go，但桌面设置同步的 `preferences_upload` 与 `preferences_apply` 仍通过 Rust。Go 账号层已经实现按 edition、宿主字段表和 CAS 修订号过滤设置的逻辑。

## Decision

桌面目录会话的 `preferences_upload` 和 `preferences_apply` 默认由 Go 处理。上传复用 `UploadDesktopSettings`，应用复用 `PrepareDesktopSettingsApply`、偏好 CAS 保存和关闭剪贴板历史后的安全清理。目录由 Go 入口校验为绝对路径，edition 从同一偏好 store 解析。请求带 `legacy_directory` 时，Go 先校验应用请求的完整结构，再接管旧登录会话，并用该会话核对云端设置所属的账号。

移动 `session_store`、偏好发布失败回退和平台宿主仍逐请求回 Rust。Go 把偏好 CAS 冲突映射为 `conflict`，其他本地偏好存储失败映射为 `storage`，账号错误继续使用账号错误码。

## Alternatives considered

在服务层手工拼装上传字段或绕过 `PreferencesStore.Save` 会丢失 edition 过滤、未知字段保留、遥测授权保留和修订冲突保护。只迁移上传而保留应用会让同步仍无法完成，本片同时迁移两条桌面目录路径。

## Consequences

桌面账号设置同步的过滤、CAS 和剪贴板历史清理共用 Go 实现，移动安全存储和平台宿主仍由 Rust 负责。后续迁移宿主偏好写入时必须继续使用同一 revision 与锁顺序。

## Verification

Go 服务入口的测试覆盖旧目录会话接管、无效请求不移动会话，以及设置应用后的修订号递增。

- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

前置偏好读取迁移见 [账号偏好读取与资料操作](2026-11-20-account-preferences-go-route.md)。
