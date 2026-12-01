# Agent Note: 让状态查询复用 Go 状态读取入口

Status: implemented

## Problem

状态查询路由仍自行打开 `dictionary-sync-state`、读取上限和解析外壳，刚迁移的 Go 原子状态读取入口没有被实际服务路径使用。

## Decision

将状态查询改为调用 `dictionarysync.ReadStoredState`，保留路由的配置空间匹配、状态投影和身份补充。

## Alternatives considered

- **保留两套读取实现。** 会让状态查询和未来 run 的文件安全行为分叉，因此没有采用。

## Consequences

状态查询和后续状态 sink 共享同一文件边界与大小限制。
