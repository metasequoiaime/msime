# Agent Note: 词库同步错误码契约迁到 Go

Status: implemented

## Problem

同步调度、探测映射和路由短路中重复出现 `dictionary_sync_*` 错误字符串。后续 Go 同步执行若自行拼接错误码，会让自动退避与用户处理分类不一致。

## Decision

`core/dictionary/sync` 集中定义同步错误码，并提供 `IsAttentionError` 分类。探测映射和调度限流判断复用这些常量，路由仍负责传输层错误转换和响应包装。

## Alternatives considered

- **继续散落字符串常量。** 代码改动小，但错误码是跨层契约，重复书写容易漏改，因此没有采用。
- **把路由错误响应整体迁入共享包。** 会让无网络规则包依赖 wire 响应格式，破坏分层边界，因此没有采用。

## Consequences

错误码和需人工处理分类只有一份 Go 定义，探测与调度共享同一契约。网络错误识别、wire 响应和 Rust 主流程仍保留在各自边界。
