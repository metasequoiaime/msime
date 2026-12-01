# Agent Note: 词库同步状态元数据规则迁到 Go

Status: implemented

## Problem

本地同步状态投影仍在服务路由内联判断 format 版本和设备编号。最后一块状态元数据边界没有与其他同步规则共享。

## Decision

`core/dictionary/sync.ValidStateMetadata` 统一校验状态格式版本为 1、设备编号为 32 位小写十六进制。路由继续负责不可应用条目和文件读取条件。

## Alternatives considered

- **继续在状态投影中内联判断。** 会让未来 Go 状态恢复复制相同边界，因此没有采用。
- **扩大为完整状态文件解码。** 已有状态结构和文件权限属于服务边界，超出元数据规则范围，因此没有采用。

## Consequences

状态投影和未来 Go 状态恢复共享同一元数据校验，现有本地状态响应行为保持不变。
