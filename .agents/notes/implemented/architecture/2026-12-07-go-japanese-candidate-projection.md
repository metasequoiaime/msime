# Agent Note: 临时日文候选快照投影到 Go

Status: implemented

## Problem

输入会话的临时日文模式仍从 Go 外壳直接调用单行和整批 Rust C ABI。日文模型读取、排序、代次、选择和提交属于 Engine，Go 不能自行打开模型文件或复制查询算法。

## Decision

`japaneseSession` 在临时日文模式统一读取 Engine 已生成的 `CandidatesJSON` 快照。单候选和范围读取都通过共享解码器投影候选字段，格式异常、代次或候选数不一致时回退原有 ABI。输入会话工厂把它接在 E/M 包装之后，两个 registry factory 共用同一链路。

## Alternatives considered

直接在 Go 中解析 `msime-japanese.dat` 并重写日文查询会复制模型格式和排序契约，且无法证明与 Engine 的学习、代次和选择语义一致，因此不采用。

## Consequences

日文候选的单行和批量读取投影经过 Go，Engine 继续拥有模型访问和候选语义。共享快照解码器同时减少 E/M 与临时日文包装的字段重复。候选快照格式仍是内部接口，投影失败会保留原 ABI 回退，测试覆盖范围投影和候选数不一致时的回退。
