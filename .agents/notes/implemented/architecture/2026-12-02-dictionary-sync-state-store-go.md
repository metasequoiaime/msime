# Agent Note: 迁移词库同步状态写回编码

Status: implemented

## Problem

Go 能加载 Rust 状态并修改内存状态，但没有保留账本、密钥和调度字段的写回入口，capture/apply 结果无法安全持久化。

## Decision

增加 `StateFile`，加载时保存完整状态文档，更新时只替换 device、clock、outbox、applied、unappliable 和 guard，tuple 按 `WordKey` 排序并通过 `sjson` 编码。

## Alternatives considered

- **从 `CaptureState` 重新生成完整状态文件。** 会丢失账本、密钥和调度元数据，因此没有采用。

## Consequences

后续 `StateSink` 只需把 `StateFile.Marshal()` 结果原子写入即可，现有 Rust 状态的未迁移字段仍被保留。
