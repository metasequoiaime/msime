# Agent Note: 词库同步状态换钥写回迁到 Go

Status: implemented

## Problem

远端换钥轮次已能写新 epoch 和检查点，但本机状态仍保存旧 ledger、旧 key id 和旧密钥索引。没有原子状态更新，下一次同步会继续使用旧密钥。

## Decision

`StateFile.RekeyState` 在同一份状态文档中更新 epoch、序号、链头、generation、lineage、当前 key id、密钥索引和 replica 设备表，并把被移除设备写入 retire。状态随后沿用现有 `Marshal` 和原子 `WriteStoredState` 路径保存。旧密钥继续保留在索引中，保证读取封口前旧事件所需的历史密钥。

## Alternatives considered

- **换钥后重新生成一份空状态。** 会丢掉本机未上传词条、共享 replica 和调度字段，因此没有采用。
- **只替换 ledger 的 key id。** 旧状态的密钥索引和 replica 仍与新检查点不一致，读取或回滚校验会失败，因此没有采用。

## Consequences

Go 已能把远端换钥结果安全写回 Rust 兼容状态格式，并保留旧密钥历史。`remove/reset` 路由还需要把这一步与远端轮次、密钥串原子替换和本机词库 run 组合起来。
