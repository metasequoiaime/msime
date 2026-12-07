# Agent Note: 快捷短语候选快照投影到 Go

Status: implemented

## Problem

快捷短语表的过滤和排序已经由 Go 接管，但 K 模式的候选读取仍直接调用 Rust 的单候选和整批快照 ABI。快捷短语表合并、候选代次和提交语义继续由 Engine 持有。

## Decision

`quickPhraseSession` 在 K 模式统一读取 Engine 生成的 `CandidatesJSON` 快照，并使用共享候选解码器投影单候选或范围快照。代次或候选数不一致时回退原有 ABI，输入表仍通过既有 `PrepareQuickPhraseTables` 进入 Engine。

## Alternatives considered

直接在 Go 中按快捷短语表重新生成候选会重复 Engine 的混排、去重、座位和代次规则，因此不采用。

## Consequences

K 模式的单行和批量候选读取经过 Go 边界，Engine 继续拥有表合并、排序、选择和提交。测试覆盖范围投影、非目标模式回退和候选数不一致时的回退，SQLite 门禁不受影响。
