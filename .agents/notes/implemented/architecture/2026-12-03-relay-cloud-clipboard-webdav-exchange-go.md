# Agent Note: 云剪贴板 WebDAV exchange 迁到 Go

Status: implemented

## Problem

`relay_cloud_clipboard_exchange` 的 HTTP relay 已由 Go 处理，但 `backend: "webdav"` 仍在 Network 可用时整条回退 Rust。这个 exchange 只需要 WebDAV 的 URL、Basic 鉴权、请求重试和响应边界，继续留在 Rust 会让无状态传输入口保留不必要的双 owner。

## Decision

Go 复用 `core/clipboard/webdav.DictionaryStore` 的客户端，新增低层 `Exchange` 方法。它保留 WebDAV URL 前缀、Basic 鉴权、30 秒请求超时、429/503 重试和响应大小限制。请求路径仍限定在 `/v1/users/me/clipboard` 下，方法只接受 `GET`、`PUT`、`POST`、`DELETE`，请求正文由已有 exchange 层限制在 64 KiB。成功正文最多 2 MiB，错误正文最多 4 KiB，均要求 UTF-8。

非 2xx 状态作为 `{status, body}` 返回，401 映射为 `relay_unauthorized`，传输失败映射为 `relay_unavailable`。Go 只接管这个无状态 HTTP exchange，云剪贴板 WebDAV 的密文日志、设备身份、锁和回滚协议仍由 `relay_cloud_clipboard` 的 Rust owner 负责。

## Alternatives considered

- **继续让 WebDAV exchange 在 Network 可用时回退 Rust**：可以避免新增客户端入口，但会让已经存在的 Go WebDAV 请求层无法覆盖低层传输，移动宿主的网络边界继续依赖 Rust，因此没有采用。
- **在 exchange 中复制完整 WebDAV 云剪贴板驱动**：会把密钥串、日志缓存、独占锁和回滚状态带入无状态入口，破坏现有职责边界，因此只迁移低层 exchange。
- **直接复用 `relay_cloud_clipboard_exchange` 的 HTTP relay 客户端**：HTTP relay 使用 Bearer 令牌，WebDAV 使用 Basic 鉴权和 URL 前缀，认证与重试协议不同，因此复用 WebDAV 客户端。

## Consequences

`relay_cloud_clipboard_exchange` 的 relay 与 WebDAV 两种低层传输都由 Go 网络出口处理，Rust 保留端到端驱动和完整 WebDAV 云剪贴板业务。WebDAV 客户端新增一个无状态交换入口，后续修改其响应上限或错误映射时必须同时检查词库 WebDAV 存储和云剪贴板 exchange 的契约。

验证覆盖 Go WebDAV exchange 的 Basic 鉴权、路径前缀、非 2xx 状态和缺少 Network 边界，以及既有 relay exchange 测试。未运行完整 Rust/原生构建，未进行设备验收。

