# Agent Note: 云剪贴板 WebDAV 探测实现迁到 Go

Status: implemented

## Problem

上一切片只把 `cloud_clipboard_webdav_probe` 的请求边界放进 Go，真实探测仍经 Rust。这样 Go core 的网络边界没有减少，WebDAV 网盘能力仍无法由 Go core 独立验证。

## Decision

Go 在注入 `netx.Service` 时直接执行 WebDAV 探测。`core/clipboard/webdav` 复用共享网络策略，固定 30 秒请求超时且不跟随重定向，使用 HTTP Basic 鉴权，执行 `MKCOL`、`PUT`、`MOVE`、`GET`、`PROPFIND` 和 `DELETE`，按 `Retry-After` 对 429/503 退避，验证重复创建和四路并发独占创建，并在成功后用 `cloud-clipboard-relay.lock` 清理旧状态文件。配置、网络不可达、凭据错误、网盘能力不完整和限流分别映射为既有稳定错误码。

没有注入网络服务时返回 `relay_unavailable`，`MSIME_CORE_ROUTE=cloud_clipboard_webdav_probe=rust` 仍可强制回退。Go 和 Rust 共享网盘路径、错误码、锁文件和状态文件名，避免过渡期出现两个协议。旧的未注入网络 Rust 过渡由[云剪贴板 WebDAV 探测移除 Rust 回退](2026-11-21-cloud-clipboard-webdav-probe-fallback-removal.md)取代。

## Alternatives considered

- 继续所有请求交给 Rust。可以避免新网络代码，但 Go core 仍依赖 Rust host-api，无法完成这个入口的迁移。
- 在服务层直接使用标准 `http.Client`。这样会绕过现有 `netx.Service` 的代理、证书、超时和连接池策略，导致同一进程的网络行为不一致。
- 复制完整云剪贴板事件日志和端到端驱动。探测只需要证明 WebDAV 存储语义，复制日志状态机和加密驱动会扩大范围并造成第二份协议实现。

## Consequences

桌面和 Android Go core 现在可以独立完成 WebDAV 探测，Rust 只保留显式路由回退。探测的并发竞争、XML 列举、限流退避和本机状态清理由 Go 维护，后续修改必须同时对照现有 WebDAV 文档和 Rust 测试语义。真实网盘验收仍需要联网测试环境，本切片的合成 WebDAV 服务只证明请求和错误分类。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/clipboard/webdav ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/clipboard/webdav ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/clipboard/webdav ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `GOTOOLCHAIN=go1.27.4 go test ./core/...`
- `pnpm run verify-notes`
- `git diff --check`

前一切片记录见 [WebDAV 探测入口迁到 Go](./2026-11-20-cloud-clipboard-webdav-probe-go-route.md)。完整存储协议见 [云剪贴板 WebDAV](../feature/2026-10-26-cloud-clipboard-webdav.md)。
