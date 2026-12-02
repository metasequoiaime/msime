# Agent Note: 个人词典文本导入排队迁到 Go

Status: implemented

## Problem

个人词典文本 `import` 已经有 Go 共享解析器，但请求仍整体交给 Rust，导致标准、Windows、Rime 和 Gboard 文本导入不能复用 Go 的失败行报告与队列事务。

## Decision

对带绝对 `preferences_directory`、可识别词条种类和成功解析出条目的文本导入，Go 复用 `core/dictionary/import` 解析器，把成功条目排入 `sync.json`，返回已导入数、失败数、首批失败行、截断标记和 pending 数。解析失败、重复冲突和需要 Engine 规范化的请求继续回退 Rust。

## Alternatives considered

在 Go 中重新实现导入格式和失败行规则会复制已有解析器并产生差异，因此复用共享 `importx`。把所有失败行强行写入队列会改变 Rust 对重复和冲突的事务语义，因此不接管无法完整排队的批次。

## Consequences

成功的文本导入由 Go 负责解析和排队，失败行报告与现有解析器一致，Engine 应用和不完整批次仍保留原边界。

## Verification

- `go test ./core/dictionary/personal ./core/svc -run 'PersonalDictionary|personalDictionary' -count=1`
- `go vet ./core/dictionary/personal ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
