# Agent Note: 命名词库 Gboard 文本导入迁到 Go

Status: implemented

## Problem

Go 的共享文本解析器已经支持 Gboard v1 的三列词条，但命名词库集合导入的格式分派没有把 `gboard` 接到 `collections.Import`，因此合法的 Gboard 导入仍回退 Rust。

## Decision

集合导入把 `gboard` 映射到 Go 的 `FormatGboard`，沿用现有 Gboard 列解析、语言列和默认权重规则。其它未知格式仍保留原 Rust 回退，集合状态、去重和 outbox 写入继续使用现有 Go 实现。

## Alternatives considered

- **继续让 `gboard` 回退 Rust。** 会让已有 Go 解析器无法覆盖集合入口，保留重复实现，因此没有采用。
- **把 Gboard 文本先改写成 standard。** 会改变来源格式和三列语义，不能复用现有格式契约，因此没有采用。

## Consequences

命名词库的 Gboard v1 文本现在由 Go 完成导入，来源格式保存为 `gboard`。未识别格式仍由 Rust 处理，回滚范围保持按格式划分。
