# Agent Note: 账号设备列表与撤销迁到 Go

Status: implemented

## Problem

目录账号的 `sessions_list` 和 `session_revoke` 仍由 Rust 账号编排处理，Go 账号客户端虽然已有设备列表和撤销 HTTP 原语，却没有会话包装或路由接入。

## Decision

Go 接管网络可用的目录会话设备操作。`sessions_list` 复用 `Session.Devices`，`session_revoke` 复用新的 `Session.RevokeDevice`。撤销时先读取设备列表，若目标是当前会话则调用本地退出并返回 `signed_out:true`，否则发服务端撤销请求并返回 `signed_out:false`，保持 Rust 的当前设备语义。带 `legacy_directory` 的目录请求先通过 `AdoptLegacyAccountSession` 安全接管旧会话，再复用同一 Go 路径。注入会话和无网络请求继续走 Rust。

## Alternatives considered

只把设备列表迁到 Go、把撤销留在 Rust会让当前设备撤销的本地清理边界继续分裂。直接在服务层调用底层 HTTP 撤销会丢失当前会话判断和本地退出。把当前判断放入 Go `Session` 并复用已有设备解析逻辑，因此采用这一方案。

## Consequences

目录账号设备页和撤销操作由 Go 处理，当前设备撤销会同时清理本地登录会话，旧目录设备操作也不再因为会话接管而回退 Rust。移动注入存储和无网络路径仍由 Rust 所有。

## Verification

svc 测试覆盖目录会话的列表与撤销、未登录错误、无网络回退和旧目录接管后的 Go 路径。旧目录测试使用合成账号会话和本地 HTTPS 服务，确认设备列表、远端撤销、目标文件迁移和 Rust 未被调用。
