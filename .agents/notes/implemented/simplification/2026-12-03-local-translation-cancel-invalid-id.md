# Agent Note: 收口本地翻译空取消 ID

Status: implemented

## Problem

本地翻译取消入口在收到空字符串时仍把请求交给 Rust。旧入口把空 ID 解释成取消全部任务，而 Go wire 契约要求取消操作必须带非空请求 ID。

## Decision

`local_translation_cancel` 先按 `NonEmptyText` 解码请求 ID。空值或形状错误直接返回 `local_translation_invalid_input`，合法 ID 继续交给本地翻译 worker 的 Rust 取消实现。

## Alternatives considered

继续允许空 ID 会保留旧的全量取消语义，但与 Go 分发契约不一致，也可能让一个面板取消其他请求。把实际推理和取消 worker 一起迁移超出本片边界，因此只收口输入校验。

## Consequences

无效取消请求不会进入 Rust，合法取消的 worker 行为保持不变。调用方需要为每次取消提供具体请求 ID。

## Verification

新增测试断言空取消 ID 在 Rust 调用前返回 `local_translation_invalid_input`。提交前运行定向 Go 测试、race、`go vet ./core/svc`、笔记门禁和差异检查。
