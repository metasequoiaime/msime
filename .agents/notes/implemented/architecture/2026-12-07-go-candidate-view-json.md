# Agent Note: 完整输入视图的候选数组投影到 Go

Status: implemented

## Problem

输入会话的单候选和范围候选读取已经由 Go 包装器投影 Engine 快照，但 `ViewJSON` 仍直接返回 Rust 生成的候选数组。三个读取入口因此可能暴露不同的候选身份、座位和高亮字段。

## Decision

新增 `candidateViewSession`，在输入会话链最外层读取底层完整视图和 Go 候选快照。快照代次与候选数一致时，只替换视图 JSON 的 `candidates` 字段，其他视图字段原样保留。快照异常、代次不一致或候选数不一致时返回底层视图 JSON。候选生成、排序、学习、组字和提交继续由 Engine 维护。

## Alternatives considered

在 Go 重新组装完整视图会复制 Engine 的生命周期、光标、分页和模式状态，因此不采用。继续让三个读取入口各自返回结果会保留候选身份不一致，因此不采用。

## Consequences

完整视图、单候选和范围候选读取共用 Go 投影后的候选数组。视图字段的 Rust JSON 契约继续保留，候选快照格式异常时仍可回退底层结果。测试覆盖候选身份替换和代次不一致回退，没有新增数据库或 ABI 依赖。
