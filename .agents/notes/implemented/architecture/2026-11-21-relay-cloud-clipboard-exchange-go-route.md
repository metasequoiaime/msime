# Agent Note: 云剪贴板中继 exchange 的 Go HTTP 路由

Status: implemented

## Problem

`relay_cloud_clipboard_exchange` 是 Android、iOS 和鸿蒙宿主保存密钥串后借用的无状态传输入口。此前 Go 只做参数边界，所有请求都交给 Rust。HTTP 中继这条路径只需要固定地址、令牌、路径和响应上限，继续把它留在 Rust 会让移动宿主不能完整使用 Go 网络出口。

## Decision

Go 处理 `backend` 缺省或为 `relay` 的请求。它复用偏好层的中继地址和令牌校验，限制方法为 `GET`、`PUT`、`POST`、`DELETE`，限制路径在 `/v1/users/me/clipboard` 下且只含 Rust 契约允许的 ASCII 字符，正文上限为 64 KiB。请求使用共享 `netx` 服务，固定 `Accept: application/json`、Bearer 令牌、30 秒总超时和不跟随重定向。非 401 的非 2xx 响应保留状态和最多 4096 字节的 UTF-8 正文，成功响应保留最多 2 MiB 的 UTF-8 正文。

`backend: webdav` 的低层 exchange 后来由[云剪贴板 WebDAV exchange 迁到 Go](2026-12-03-relay-cloud-clipboard-webdav-exchange-go.md)接管。完整 WebDAV 云剪贴板驱动仍交给 Rust，因为它还需要日志缓存、独占锁和回滚检测。HTTP relay 未注入网络服务时返回 `relay_unavailable`，不再隐式调用 Rust。配置格式错误映射为 `relay_not_configured`，请求格式或路径错误映射为 `invalid_cloud_clipboard`，网络、正文过大或非 UTF-8 成功正文映射为 `relay_unavailable`，401 映射为 `relay_unauthorized`。旧的 HTTP relay Rust 过渡由[中继 exchange 移除 HTTP Rust 回退](2026-11-21-relay-cloud-clipboard-exchange-fallback-removal.md)取代。

## Alternatives considered

- 把 WebDAV 一并迁移到 Go。它可以减少 Rust 路由数量，但需要在本片复制虚拟中继的日志格式、锁和回滚协议，范围远超无状态 HTTP exchange，因此保留 Rust。
- 复用账号客户端的 `ClipboardE2E`。它的源站和认证模型固定为水杉账号，不能保留中继地址的路径前缀，也不能表达中继令牌的 401 语义，因此单独使用 `netx` 构造请求。

## Consequences

HTTP relay 的请求和响应边界由 Go 测试覆盖，Rust 仍承担 WebDAV 和显式路由回退。两个实现继续共享同一请求 JSON 契约，后续若迁移 WebDAV 需要另立决定并覆盖本地状态一致性。
