# Agent Note: WebDAV 剪贴板交换网络依赖错误收敛到 Go

Status: implemented

## Problem

`relay_cloud_clipboard_exchange` 的 WebDAV 协议仍由 Rust 负责，但在 Network 未注入时会直接调用 Rust。这个依赖缺失错误不需要协议实现，却绕过了 Go 的输入和依赖边界。

## Decision

WebDAV 参数有效但 Network 缺失时由 Go 返回 `relay_unavailable`。低层 exchange 后来由[云剪贴板 WebDAV exchange 迁到 Go](2026-12-03-relay-cloud-clipboard-webdav-exchange-go.md)接管，完整 WebDAV 云剪贴板驱动仍由 Rust 负责，relay HTTP backend 继续由 Go 发起请求。

## Alternatives considered

- **无 Network 时继续调用 Rust。** 这会让 Rust 重新承担隐藏的网络服务依赖，Go 和 Rust 的错误码不一致，因此没有采用。
- **把 WebDAV 协议整体迁到本片。** WebDAV 本地缓存、锁和端到端协议尚未具备完整 Go owner，超出本片的依赖边界，因此保留协议 fallback。

## Consequences

WebDAV 完整驱动的依赖错误在 Go 中稳定返回，低层 exchange 与 relay backend 的 HTTP 行为由 Go 负责。
