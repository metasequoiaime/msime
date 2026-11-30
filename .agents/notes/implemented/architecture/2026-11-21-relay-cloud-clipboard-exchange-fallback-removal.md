# Agent Note: 中继 exchange 移除 HTTP Rust 回退

Status: implemented

## Problem

`relay_cloud_clipboard_exchange` 的 HTTP relay 分支已经由 Go 负责请求构造、响应限制和错误映射，但缺少 `Network` 时仍会把请求隐式交给 Rust。WebDAV 分支仍然需要 Rust 的虚拟中继状态，因此两个后端的回退边界不应混在一起。

## Decision

缺省或 `backend: relay` 的请求在 `Network` 未注入时直接返回 `relay_unavailable`，不调用 `Deps.Rust`。`backend: webdav` 继续使用 Rust 的日志缓存、独占锁、重试和回滚检测，显式 `MSIME_CORE_ROUTE=relay_cloud_clipboard_exchange=rust` 仍可回退整方法。

## Alternatives considered

- **HTTP relay 和 WebDAV 一起继续回 Rust** — 会让已经迁移的无状态 HTTP 传输依赖旧 host-api，且无法暴露 Go 网络服务接线问题，因此没有采用。
- **在 Go 中为 WebDAV 补一个无状态 HTTP 分支** — 会绕过现有虚拟中继的日志和锁协议，不能用来替代 Rust，因此没有采用。

## Consequences

HTTP relay 的 Go 网络边界现在是完整默认路径，WebDAV 的 Rust 所有权和显式回退保持不变。缺少 Go 网络服务会返回可重试的 `relay_unavailable`，不再产生隐式跨语言调用。

## Verification

- `gofmt -w core/svc/relay_cloud_clipboard_exchange.go core/svc/relay_cloud_clipboard_exchange_test.go`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go test -count=1 ./core/svc ./core/router/... -run 'RelayCloudClipboardExchange|CloudDictionary|CloudClipboardWebDAVProbe|CloudClipboardE2E|AccountCloudClipboard'`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go vet ./core/svc ./core/router/...`
- `pnpm run verify-notes`
- `git diff --check`
