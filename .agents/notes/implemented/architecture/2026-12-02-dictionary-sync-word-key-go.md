# Agent Note: 词库同步词条身份校验迁到 Go

Status: implemented

## Problem

词库同步状态投影需要判断词条三元组是否是 Rust 可接受的身份，但校验规则仍嵌在路由文件中。后续事件日志和检查点迁移若重新实现，会有编码类别、控制字符和长度边界分叉的风险。

## Decision

共享包 `core/dictionary/sync` 持有拼音、粤语、五笔、快捷短语和英文词条身份的编码与词边界。路由解析 `outbox`、`applied` 和 `ledger` 时统一调用该包，`wubixsj` 仍可作为本机词条键读取，但事件日志类别继续由上层按 Rust 的向前兼容规则跳过。

## Alternatives considered

- **继续在路由层保留一份校验。** 后续同步主流程仍会复制同一规则，因此没有采用。
- **放宽为只检查三元组形状。** 会把 Rust 不接受的词条纳入状态投影，导致 `pending_apply` 与真实同步结果不一致，因此没有采用。

## Consequences

状态解析和未来同步主流程共享一套词条身份校验，并有独立测试覆盖各类别边界。网络、密钥串、Engine 和事件日志主流程仍未迁移。
