# Agent Note: Engine 英文补全查询接入 Go

Status: implemented

## Problem

`english_completions_request` 仍由 host-api Rust 直接读取英文词库。Go 设置服务已经接管桌面路由，继续保留该入口会让英文补全和纠错成为迁移中的 Rust 宿主冷路径。

## Decision

Engine ABI 增加 1.7 的 `msime_engine_english_completions`。Engine 负责英文词库、补全、纠错和手机候选栏合并展示的规则，Go 负责 wire 参数边界、路由和响应信封。桌面默认走 Go，移动宿主保留原有 Rust 路径。

## Alternatives considered

- **在 Go 中重新打开英文 SQLite 词库** — 会复制 Engine 的词库缓存、纠错规则和资源失效边界，因此没有采用。
- **继续让 host-api Rust 处理全部英文查询** — 无法完成桌面 Go core 的冷路径迁移，因此没有采用。

## Consequences

- 桌面 Go 路由与 Engine 共享同一份英文词库实现，响应字段保持原协议形状。
- ABI 次版本升到 1.7，旧库由 binding 按 group 版本报告不支持并保留 Rust fallback。

桌面旧库的 fallback 现由[桌面 Engine 查询移除 Rust 回退](2026-11-21-engine-query-fallback-removal.md)取代，ABI 和 Engine 所有权决定仍然有效。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 英文补全查询入口迁移](2026-12-03-ios-english-completions-go-route.md)。
