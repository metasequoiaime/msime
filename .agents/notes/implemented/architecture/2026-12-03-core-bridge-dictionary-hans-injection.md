# Agent Note: 桥接进程注入汉字导入 Engine owner

Status: implemented

## Problem

桥接进程虽然加载了 Engine，但没有把汉字导入拼音预览的 `DictionaryHansEngine` 注入 Go。设置词库的 `hans` 导入因此因适配器缺失回退 Rust。

## Decision

桥接进程复用同一 `engine.Engine`，通过一个窄适配器把 `[]byte` 请求转换为 Engine 使用的 `json.RawMessage`，注入 `svc.DictionaryHansEngine`。未配置 Engine 时保持原有 fallback。

## Alternatives considered

继续调用 Rust 会保留桥接进程的 Engine 接线缺口。把汉字解析复制到 Go 会绕过 Engine 资源和版本边界，因此只做类型适配。

## Consequences

桥接进程加载 Engine 后，汉字导入预览走 Go Engine 适配器。请求形状和 Engine 返回的 JSON 保持不变。

## Verification

运行 `go test ./cmd/msime-core-bridge -count=1`、`go vet ./cmd/msime-core-bridge`、笔记门禁和差异检查。未启动完整 Rust/native 构建。
