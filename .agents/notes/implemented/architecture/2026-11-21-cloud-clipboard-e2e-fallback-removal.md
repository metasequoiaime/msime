# Agent Note: 云剪贴板 E2E 驱动移除桌面 Rust 回退

Status: implemented

## Problem

桌面 `cloud_clipboard_e2e` 已经通过[云剪贴板 E2E 驱动入口迁到 Go](2026-11-20-cloud-clipboard-e2e-go-route.md)接收进程唯一的 `E2ECodec`，但 Engine 未注入时仍会把请求隐式转给 Rust host-api。这样旧 settings-host 的业务路径会掩盖桌面启动接线缺失，也让同一个 Engine 能力同时存在两条所有者路径。

## Decision

桌面 Go 路由只使用 `Deps.E2ECodec.E2EDrive`。缺少 Engine 时返回 `engine_unavailable`，不再读取或调用 `Deps.Rust`。请求大小、原始 JSON value 封装和 Engine 返回的错误文本保持现有行为。`MSIME_CORE_ROUTE=cloud_clipboard_e2e=rust` 仍可显式回退，移动平台继续使用 Rust 路由。

## Alternatives considered

- **继续保留未注入时的 Rust 回退** — 可以兼容旧 settings-host，但会掩盖桌面 Engine 接线错误，并使已迁移的 sans-IO 驱动继续依赖 Rust dispatcher，因此没有采用。
- **在 Go 中复制端到端协议** — 会产生第二份密钥串和设备批准实现，破坏 `E2ECodec` 与 Engine runtime 的单一所有者边界，因此没有采用。

## Consequences

桌面 E2E wire 入口在 Engine 未接线时会立即暴露配置错误，正常生产路径继续使用与账号云剪贴板相同的 Engine 驱动。移动宿主和显式 Rust 回退不受影响。旧 settings-host 若未提供 Engine，调用方需要补齐注入后才能使用该入口。

## Verification

- `gofmt -w core/svc/cloud_clipboard_e2e.go core/svc/cloud_clipboard_e2e_test.go`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go test -count=1 ./core/svc ./core/router/... -run 'CloudClipboardE2E'`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go vet ./core/svc ./core/router/...`
- `pnpm run verify-notes`
- `git diff --check`
