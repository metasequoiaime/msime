# Agent Note: 桥接进程注入表情目录 Engine owner

Status: implemented

## Problem

桥接进程虽然已经加载并注入多个 Go Engine 能力，但没有接入 `EmojiCatalogEngine`。桥接进程的本地表情、颜文字和符号目录请求因此仍会因适配器缺失回退 Rust。

## Decision

桥接进程复用同一个 `engine.Engine`，通过一个窄适配器把 `[]byte` 请求转换为 Engine 使用的 `json.RawMessage`，注入 `svc.EmojiCatalogEngine`。未配置 Engine 时保持原有 fallback。

## Alternatives considered

继续调用 Rust 会保留桥接进程的 Engine 接线缺口。复制目录查询会绕过 Engine 对资源数据库、分页和版本边界的统一处理，因此只做类型适配。

## Consequences

桥接进程加载 Engine 后，本地表情目录请求走 Go Engine 适配器并复用当前 Engine 资源。插件符号组等没有 Engine 资源依赖的请求仍按既有 Go 路径处理。

## Verification

运行 `go test ./cmd/msime-core-bridge -count=1`、`go vet ./cmd/msime-core-bridge`、笔记门禁和差异检查。未启动完整 Rust/native 构建。
