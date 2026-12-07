# Agent Note: 超级简拼候选快照投影到 Go

Status: implemented

## Problem

前置模式的候选读取已经通过 Go 包装器投影 Engine 快照，后置超级简拼仍直接调用 Rust 的单候选和整批快照 ABI。超级简拼的转换状态、候选排序、学习和提交仍属于 Engine。

## Decision

`superJianpinSession` 在超级简拼模式统一读取 Engine 的 `CandidatesJSON` 快照。单候选读取和范围快照都只投影快照中的候选身份、编码、来源和高亮状态，快照异常、代次或候选数不一致时回退原 ABI，包装器接入两个输入 registry factory 共用的会话链。

## Alternatives considered

在 Go 重新实现超级简拼的转换和候选排序会复制 Rust 状态机及学习契约，因此不采用。

## Consequences

超级简拼的单候选和批量候选读取经过 Go，Engine 继续拥有状态和数据。测试覆盖范围投影、座位、来源、高亮以及坏快照回退，未引入数据库访问或新的 ABI。
