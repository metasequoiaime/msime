# Agent Note: 迁移词库同步 push 事件编码

Status: implemented

## Problem

Go 已能 pull 和解密事件，但无法把 outbox 操作编码成 Rust 兼容的加密 ops 事件或封口事件。

## Decision

增加 `EncodeOpsEvent`、`EncodeSealEvent` 和 `EventDraft`，统一 payload 上限、HLC/词条校验、ack 截断、AAD 和事件头编码。

## Alternatives considered

- **让网络适配层自行拼 JSON 和密文。** 会重复协议字段和认证数据规则，因此没有采用。

## Consequences

后续 push 只需实现序号竞争和 WebDAV `Create`，事件内容生成已经由 Go 同步核心负责。
