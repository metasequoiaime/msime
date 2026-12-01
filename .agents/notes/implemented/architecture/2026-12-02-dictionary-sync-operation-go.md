# Agent Note: 词库同步事件操作解析迁到 Go

Status: implemented

## Problem

事件 payload 内单条操作的元组解析仍只有 Rust 实现。后续 Go 日志重放如果重新解析，会在数组长度、HLC、词条身份和暂不支持类别上产生分歧。

## Decision

`core/dictionary/sync.ParseOperation` 解析并校验 `[类别, 编码, 词, HLC, live]`，复用词条身份、同步类别和 HLC 规则。暂不支持的新世纪五笔与不合规操作都按 Rust 语义跳过。

## Alternatives considered

- **在事件重放里直接解码字段。** 会重复已有状态记录解析规则，因此没有采用。
- **放宽未知类别后再交给 Engine。** 会把当前版本不应同步的词条写入共享状态，因此没有采用。

## Consequences

Go 事件重放具备单条操作解析契约，后续可直接把合规操作交给 Replica。事件加密、payload 上限和日志链校验仍由 Rust/后续独立切片负责。
