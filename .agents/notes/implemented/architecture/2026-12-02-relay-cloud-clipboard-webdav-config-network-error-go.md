# Agent Note: 剪贴板 WebDAV 配置网络依赖错误收敛到 Go

Status: implemented

## Problem

偏好配置为 WebDAV 时，`relay_cloud_clipboard` 会把请求直接交给 Rust，即使 Go 宿主没有注入 Network。该路径的协议 owner 仍是 Rust，但依赖缺失错误不应绕过 Go。

## Decision

WebDAV 配置有效但 Network 缺失时由 Go 返回 `relay_unavailable`。Network 可用时继续把完整 WebDAV 云剪贴板协议交给 Rust。relay HTTP backend 的 Go 直连路径保持不变。

## Alternatives considered

- **继续在无 Network 时调用 Rust。** 这会隐藏 Go 宿主的依赖缺失，并让相同配置在不同宿主得到不同错误，因此没有采用。
- **在本片迁移 WebDAV 云剪贴板协议。** WebDAV 密文日志、锁和会话状态仍由 Rust 持有，整体迁移不适合拆成依赖错误切片，因此保留协议 owner。

## Consequences

WebDAV 配置的 Network 缺失边界由 Go 统一处理，协议执行仍由 Rust 负责。已有 HTTP relay 行为和 Network 可用的 WebDAV 回退不变。
