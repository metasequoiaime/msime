# Agent Note: 普通候选快照投影到 Go

Status: implemented

## Problem

本地模式候选读取已经通过 Go 包装器投影 Engine 快照，但普通 `LocalModeNone` 仍直接调用 Rust 单候选 ABI。普通候选包含词库、云占位和 AI 行，排序、学习、代次和提交仍由 Engine 持有。

## Decision

新增 `normalCandidateSession`，仅在普通组字模式读取 Engine 的 `CandidatesJSON` 快照并使用共享解码器投影为 `InputCandidate`。快照异常或代次不一致时回退原 ABI，包装器加入两个 registry factory 共用的会话链。

## Alternatives considered

在 Go 重建普通候选的词库查询、云占位和重排会复制 Engine 的数据库、排序和学习契约，因此不采用。直接在 Go 打开 SQLite 也违反 `scripts/test-go-no-sqlite.py`。

## Consequences

普通候选读取经过 Go 投影边界，Engine 继续拥有候选生成和提交语义。测试覆盖云来源和高亮标志的投影，以及本地模式回退，没有新增数据库依赖。
