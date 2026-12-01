# Agent Note: 词库同步链头哈希规则迁到 Go

Status: implemented

## Problem

事件和 checkpoint 的链头需要对文件字节计算 SHA-256，Rust 日志实现之外的 Go 重放若自行实现，会有十六进制大小写或截断差异。

## Decision

`core/dictionary/sync.HashHex` 返回完整 64 位小写十六进制 SHA-256，作为事件链头和检查点位置的共享基础规则。

## Alternatives considered

- **让每个日志调用方直接使用 sha256。** 容易出现编码格式不一致，因此没有采用。
- **把哈希和链状态推进一起迁移。** 需要远端日志和持久化 ledger，超过纯字节规则范围，因此没有采用。

## Consequences

Go 重放路径拥有固定链头哈希编码，事件链推进和文件读取仍由后续切片接入。
