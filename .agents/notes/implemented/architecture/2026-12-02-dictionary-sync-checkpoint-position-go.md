# Agent Note: 词库同步 checkpoint 位置规则迁到 Go

Status: implemented

## Problem

检查点头部解析已经迁到 Go，但读取某个 epoch 目录时必须再次确认头部 epoch 与目录编号一致，这条位置边界仍待未来调用方自行实现。

## Decision

`ValidCheckpointPosition` 在头部格式校验基础上确认 checkpoint 的 epoch 与所在目录编号一致。错误位置直接拒绝，避免把另一份检查点当作当前日志位置。

## Alternatives considered

- **让调用方在读取路径后自行比较 epoch。** 容易在 bootstrap 和跨 epoch 路径漏掉，因此没有采用。
- **把解密和 Replica 恢复一起迁移。** 依赖密钥和状态格式，超过无密钥位置校验的独立范围，因此没有采用。

## Consequences

Go 日志重放拥有完整的 checkpoint 明文位置校验，解密、Replica 恢复和远端读取仍由后续切片负责。
