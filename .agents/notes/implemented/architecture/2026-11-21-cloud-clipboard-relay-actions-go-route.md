# Agent Note: 云剪贴板中继直接动作的 Go 路由

Status: implemented

## Problem

`relay_cloud_clipboard` 同时承载端到端驱动动作和不需要本机密钥串的直接动作。此前整个入口都在 Rust，Go 已经具备中继 HTTP 传输后仍无法接管开关、删除、置顶、保留期和清空。

## Decision

Go 读取偏好快照并核对 `expected_revision`，复用偏好层的中继校验，然后处理 `set_enabled`、`delete`、`pin`、`set_retention` 和 `clear`。这些动作通过 `relay_cloud_clipboard_exchange` 使用同一 HTTP、认证、超时和响应边界。列表、添加和设备管理继续回退 Rust，因为它们需要端到端驱动和本机密钥串。有效的 WebDAV 配置也继续回退 Rust，因为它需要虚拟中继的日志、锁、重试和回滚状态。

动作校验沿用 Rust 的请求规则。配置读取失败返回 `storage`，修订号不一致返回 `clipboard_source_changed`，无效配置返回 `relay_not_configured`。直接动作缺少 Go 网络服务时返回 `relay_unavailable`，不调用 Rust。直接动作的非成功响应按驱动错误码解析，未知的 400、404 和其他状态分别归为 `invalid_cloud_clipboard`、`not_found` 和 `relay_unavailable`。

## Alternatives considered

- 把整个入口继续留在 Rust，等端到端驱动一并迁移。这样实现更少，但会让已经可迁移的直接动作继续依赖 Rust，无法逐步切换网络出口。
- 先在 Go 重写端到端驱动。它需要复刻密钥串格式、锁、设备批准和每次请求后的持久化，范围与本片的无状态动作不同，因此保留 Rust 回退。

## Consequences

HTTP relay 的直接动作由 Go 网络出口执行。WebDAV 的直接动作后来由[云剪贴板 WebDAV 直连动作迁到 Go](2026-12-03-relay-cloud-clipboard-webdav-direct-go.md)接管，并复用本机 relay 锁。网络服务缺失不会把直接动作隐式交给 Rust，避免同一动作在不同宿主依赖两套网络实现。端到端动作和 WebDAV 的密钥串驱动仍是 Rust 边界，后续迁移它们需要单独覆盖密钥串和本地状态一致性。
