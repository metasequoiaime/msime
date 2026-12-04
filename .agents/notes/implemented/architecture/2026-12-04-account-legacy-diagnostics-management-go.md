# Agent Note: 账号旧目录诊断管理无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `diagnostics_state`、`diagnostics_regenerate_token` 和 `diagnostics_delete` 已由 Go 负责用户标识校验、共享令牌和诊断接口调用。网络服务未注入且请求带 `legacy_directory` 时，入口没有使用统一的本地校验，而是落到 Rust fallback。

## Decision

带目录会话、没有 `session_store`、操作为三个诊断管理操作之一的无网络请求，先复用 `accountValidateDiagnosticsManagement` 校验 `operation` 和 `user_id`。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。非法用户标识返回 `account_invalid`，两种结果都不调用 Rust。网络可用时继续由 `accountDiagnosticsManagementCall` 完成具体诊断操作。

## Alternatives considered

- **继续让旧目录诊断管理回退 Rust。** 会让已有 Go 的用户标识和错误边界只对当前目录生效。
- **无网络时跳过校验直接返回不可用。** 会允许空或超长用户标识绕过服务层约束。
- **为三个操作分别复制校验和会话接管。** 会造成三条路径漂移，因此复用统一校验函数和会话迁移实现。

## Consequences

旧版本账号目录的诊断状态查询、令牌重置和删除在无网络时由 Go 给出一致结果，合法请求会迁移旧登录会话但不会联网。网络可用时的远端操作和账号选择保持不变。

移动端注入存储和其他尚未迁移的账号操作继续保留现有边界。

## Verification

服务测试使用合成会话和 Rust recorder，分别覆盖三个诊断管理操作的合法旧目录请求、会话移动、旧文件移除、空用户标识返回 `account_invalid` 以及 Rust caller 未被调用。
