# Agent Note: 云剪贴板 WebDAV 探测入口迁到 Go

Status: implemented

## Problem

`cloud_clipboard_webdav_probe` 的请求从 Go 路由进入后仍直接交给 Rust host-api。这个入口需要保留 WebDAV 探测的并发独占创建、限流退避和网盘回退检测，不能在 Go 服务里复制一份协议实现，但请求边界可以先在 Go wire 层统一。

## Decision

`cloud_clipboard_webdav_probe` 在 Go router 中默认处理请求形状。Go 检查 131072 字节上限、未知字段和可选 `directory` 的绝对路径及 16 KiB 上限，然后把原始 JSON 字节交给已有 Rust 探测实现。Rust 继续拥有 WebDAV 网络协议、凭据校验、探测目录生命周期、并发独占创建和错误码语义。没有 Rust fallback 时 Go 返回 `host_unavailable`，`MSIME_CORE_ROUTE=cloud_clipboard_webdav_probe=rust` 可立即回退。

移动端原生直接调用 host-api 的入口不改，Go wire 路由只影响实际启用 Go core 的宿主。

## Alternatives considered

- 在 Go 中重写整个 WebDAV 探测。它需要复制约二十个 HTTP 请求、PROPFIND XML 解析、Retry-After 退避和四路竞争，容易让网盘能力和 Rust 协议分叉。
- 继续把整个请求交给 Rust。行为风险最低，但 Go core 仍无法统一入口边界，错误请求会跨过 Go 层。
- 只在 Go 中校验 URL 和凭据后再联网。这样会复制 `RelayConfig::webdav` 的校验规则，且不能替代 Rust 对真实网盘语义的验证。

## Consequences

Go 路由可以在网络调用前拒绝空请求、超大请求、未知字段和相对目录，Rust 仍是唯一的 WebDAV 行为实现。服务层不记录或重组凭据，回退时原始 JSON 保持不变。后续若迁移 WebDAV 传输，需要单独建立 Go 的协议实现和真实网盘验收，不能把本切片的 wire 校验当成网络迁移完成。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `GOTOOLCHAIN=go1.27.4 go test ./core/...`
- `pnpm run verify-notes`
- `git diff --check`

完整 WebDAV 设计与网络协议边界见 [云剪贴板 WebDAV](../feature/2026-10-26-cloud-clipboard-webdav.md)。

后续网络实现见 [WebDAV 探测实现迁到 Go](./2026-11-20-cloud-clipboard-webdav-probe-go-implementation.md)。
