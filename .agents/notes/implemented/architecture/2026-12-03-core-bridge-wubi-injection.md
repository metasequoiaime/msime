# Agent Note: 桥接进程注入五笔查码 Engine owner

Status: implemented

## Problem

`cmd/msime-core-bridge` 已注入同一 Engine 的 E2E 与脚本校验能力，但没有注入 `WubiCodesEngine`。桥接进程的设置词库五笔查码因此仍会因为适配器缺失回退 Rust。

## Decision

Engine 打开成功时，将同一个 `engine.Engine` 注入 `svc.WubiCodesEngine`，桥接路由通过 `Deps.WubiCodesEngine` 直接处理五笔查码。未配置 Engine 时保持原有 fallback 行为。

## Alternatives considered

继续依赖 Rust 会保留已经具备 Go 参数边界和 Engine 调用的重复 owner。复制五笔查码逻辑会绕过 Engine 当前资源代次，因此直接复用 Engine 实现。

## Consequences

桥接进程加载 Engine 后，设置词库五笔查码走 Go 适配器并复用当前 Engine 资源。没有 Engine 的桥接启动路径不变。

## Verification

运行 `go test ./cmd/msime-core-bridge -count=1`、`go vet ./cmd/msime-core-bridge`、笔记门禁和差异检查。未启动完整 Rust/native 构建。
