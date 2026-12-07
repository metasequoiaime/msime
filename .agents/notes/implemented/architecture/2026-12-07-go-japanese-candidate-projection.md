# Agent Note: 临时日文候选快照投影到 Go

Status: implemented

## Problem

输入会话的临时日文模式仍从 Go 外壳直接调用单行 Rust C ABI。日文模型读取、排序、代次、选择和提交属于 Engine，Go 不能自行打开模型文件或复制查询算法。

## Decision

新增 `japaneseSession`，只在临时日文模式读取 Engine 已生成的 `CandidatesJSON` 快照并投影为 `InputCandidate`。快照字段由共享解码器转换，格式异常或代次不一致时回退原有单候选 ABI。输入会话工厂把它接在 E/M 包装之后，两个 registry factory 共用同一链路。

## Alternatives considered

直接在 Go 中解析 `msime-japanese.dat` 并重写日文查询会复制模型格式和排序契约，且无法证明与 Engine 的学习、代次和选择语义一致，因此不采用。

## Consequences

日文候选的读取投影经过 Go，Engine 继续拥有模型访问和候选语义。共享快照解码器同时减少 E/M 与临时日文包装的字段重复。候选快照格式仍是内部接口，投影失败会保留 ABI 回退，测试覆盖投影和非目标模式回退。
