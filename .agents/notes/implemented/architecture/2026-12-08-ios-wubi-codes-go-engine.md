# Agent Note: iOS 五笔查码复用 Go Engine

Status: implemented

## Problem

iOS 的 `dictionary` 五笔查码已经有 Go 的请求校验和 `WubiCodesEngine` 窄边界，但 transport 没有注入该 Engine，完整请求因此仍回到 Rust dispatcher。

## Decision

iOS `cgoTransport` 通过已有 `msime_client_dictionary` 构造 `wubi_codes` 只读请求并注入 `WubiCodesEngine`。Go 负责动作校验和 envelope，Rust Engine 继续提供码表结果，不新增 C 导出。

## Alternatives considered

继续让完整 `dictionary` 请求处理查码会保留移动端专用路由。复制五笔码表和编码规则到 Go 会产生第二份数据 owner，因此复用现有只读词库 ABI。

## Consequences

iOS 的 `dictionary` 查码请求经过 Go 路由，结果和码表仍由 Rust Engine 维护。个人词库入口的移动队列语义不受影响。

## Verification

- `go test ./core/svc ./apps/settings-nsgo/internal/rust -count=1`
- `go vet ./core/svc ./apps/settings-nsgo/internal/rust`
- `python3 scripts/test-go-no-sqlite.py`
- `pnpm run verify-notes`
- `git diff --check`
