# Agent Note: 词库同步状态外壳解析迁到 Go

Status: implemented

## Problem

词库同步状态文件的外壳仍由服务层重复解析，Go 同步包没有统一的大小限制和空状态判断。

## Decision

在 `core/dictionary/sync` 增加 `StoredState` 与 `ParseStoredState`，沿用 `sjson` 的拒绝未知字段语义，并把现有状态查询路由改为使用这一解析入口。保留原有 64 MiB 读入上限与状态字段格式。

## Alternatives considered

- **在服务层继续保留独立结构。** 会让后续 Go run 编排再次复制状态文件边界，因此没有采用。
- **现在直接替换完整同步状态模型。** 账本、密钥和调度状态还需要后续切片，先只收口文件外壳解析。

## Consequences

状态文件读取已经有共享的 Go 入口，后续状态 sink 和完整 run 可以复用同一外壳契约。
