# Agent Note: 词库同步事件链位置规则迁到 Go

Status: implemented

## Problem

事件头部解析已经迁到 Go，但序号、prev 链头和封口 next_epoch 的组合校验仍需由未来日志重放重复实现。

## Decision

`ValidEventPosition` 统一校验事件序号和前一事件链头，`IsSealForEpoch` 校验封口事件是否指向下一个 epoch。事件类型、格式和版本继续由头部解析函数校验。

## Alternatives considered

- **在日志读取循环中直接比较字段。** 会让带密钥读取和无密钥跳过路径分别维护链规则，因此没有采用。
- **把链哈希计算一起迁移。** 需要接入事件字节和持久化 ledger，超过位置校验的独立边界，因此没有采用。

## Consequences

Go 日志重放具备统一的顺序和封口位置校验，事件链哈希、加密和远端读取仍由后续切片负责。
