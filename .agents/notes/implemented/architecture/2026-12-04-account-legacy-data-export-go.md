# Agent Note: 账号旧目录数据导出无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `data_export` 已由 Go 负责目标路径校验、远端归档下载和临时文件发布。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用 Go 的本地校验和旧会话接管，最终会落到 Rust fallback。

## Decision

带目录会话、没有 `session_store`、操作为 `data_export` 的无网络请求先复用 `accountValidateDataExport`。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。目标路径非法时返回现有 Go `account_invalid`，两种结果都不调用 Rust。网络可用时继续由 `accountDataExportCall` 处理下载、完整归档校验和文件发布。

## Alternatives considered

- **继续让旧目录无网络导出回退 Rust。** 会让现有 Go 的目标路径约束在旧目录请求中不可达。
- **无网络时跳过目标路径校验直接返回不可用。** 会让非法导出目标进入与当前目录不同的错误边界。
- **复制旧目录导出实现。** 会重复归档读取和发布事务，因此复用统一校验与会话迁移函数。

## Consequences

旧版本账号目录的数据导出请求在无网络时由 Go 给出一致的校验结果，合法请求会接管旧登录会话但不会创建导出文件或发送网络请求。网络可用时的下载和原子发布行为保持不变。

移动端注入存储和其他尚未迁移的账号操作仍保留原边界。

## Verification

服务测试使用合成会话、临时导出目标和 Rust recorder，覆盖合法旧目录请求返回 `account_unavailable`、会话移动、旧文件移除、相对目标返回 `account_invalid` 以及 Rust caller 未被调用。
