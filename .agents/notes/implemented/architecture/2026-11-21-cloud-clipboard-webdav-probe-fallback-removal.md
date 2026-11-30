# Agent Note: 云剪贴板 WebDAV 探测移除 Rust 回退

Status: implemented

## Problem

Go 已经完整实现 `cloud_clipboard_webdav_probe` 的 WebDAV 请求、并发探测、限流和本地状态清理，但 `Network` 未注入时仍会把有效请求转给 Rust。这个隐式路径让 Go core 的网络接线错误被旧 host-api 掩盖。

## Decision

`cloud_clipboard_webdav_probe` 始终调用 Go 的 `webdav.Probe`。没有 `netx.Service` 时由该实现返回 `relay_unavailable`，不读取 `Deps.Rust`。请求校验、网络错误映射和本地目录边界保持不变，`MSIME_CORE_ROUTE=cloud_clipboard_webdav_probe=rust` 仍是显式回退，移动端原生 host-api 路径不受影响。

## Alternatives considered

- **继续在网络依赖缺失时回 Rust** — 能兼容旧设置进程，但会让已经迁移的 WebDAV 协议继续依赖 Rust，并隐藏 Go 网络服务的接线问题，因此没有采用。
- **在服务层复制一套网络缺失判断** — `webdav.Probe` 已经定义稳定的 `relay_unavailable` 错误码，重复判断会让配置和网络错误映射分叉，因此没有采用。

## Consequences

Go core 对 WebDAV 探测拥有完整的默认行为，缺失网络服务会明确返回可重试错误。旧 host-api 只有在显式路由回退时才承接请求，真实网盘验收要求仍与此前相同。

## Verification

- `gofmt -w core/svc/cloud_clipboard_webdav_probe.go core/svc/cloud_clipboard_webdav_probe_test.go`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go test -count=1 ./core/clipboard/webdav ./core/svc ./core/router/... -run 'CloudClipboardWebDAVProbe|CloudClipboardE2E|AccountCloudClipboard'`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go vet ./core/clipboard/webdav ./core/svc ./core/router/...`
- `pnpm run verify-notes`
- `git diff --check`
