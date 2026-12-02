# Agent Note: 桥接进程注入已学习释义 Engine owner

Status: implemented

## Problem

桥接进程已经把多个 Engine 查询能力注入 Go 路由，但没有接入 `LearnedTranslationEngine`。已学习释义请求因此仍会因适配器缺失回退 Rust。

## Decision

桥接进程复用同一个 `engine.Engine`，通过窄适配器把 `[]byte` 请求转换为 Engine 使用的 `json.RawMessage`，注入 `svc.LearnedTranslationEngine`。未配置 Engine 时保持原有 fallback。

## Alternatives considered

继续调用 Rust 会保留桥接进程的 Engine 接线缺口。复制已学习释义查询会绕过 Engine 的私有数据和版本边界，因此只做类型适配。

## Consequences

桥接进程加载 Engine 后，已学习释义请求走 Go Engine 适配器并复用当前 Engine 资源。没有 Engine 的桥接启动路径不变。

## Verification

运行 `go test ./cmd/msime-core-bridge -count=1`、`go vet ./cmd/msime-core-bridge`、笔记门禁和差异检查。未启动完整 Rust/native 构建。
