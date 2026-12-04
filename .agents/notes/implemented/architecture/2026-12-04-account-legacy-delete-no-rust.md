# Agent Note: 账号旧目录删除无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `delete` 和 `account_delete` 已有 Go 删除实现，并在网络缺失时对当前目录请求返回 `account_unavailable`。请求带 `legacy_directory` 时，入口仍会在无网络场景回退 Rust。

## Decision

带目录会话、没有 `session_store`、操作为 `delete` 或 `account_delete` 的无网络请求先校验空 action，按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话，再返回 `account_unavailable`。非法 action 返回 `account_invalid`，两种结果都不调用 Rust。网络可用时继续由现有 Go 删除路径执行远端删除和匿名语音清理。

## Alternatives considered

- **继续让旧目录删除回退 Rust。** 会让现有 Go 的生命周期错误边界只覆盖当前目录。
- **无网络时直接返回不可用而跳过 action 校验。** 会把未知字段误报成服务不可用。
- **复制旧目录删除和会话迁移。** 会重复账号删除与文件清理顺序，因此复用既有校验和迁移函数。

## Consequences

旧版本账号目录在无网络时也由 Go 给出稳定删除结果，合法请求会迁移旧会话但不会伪造远端删除成功。网络可用时的删除、匿名语音清理和详细错误保持不变。

移动端注入存储和其他未迁移操作继续沿用现有边界。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖两个删除操作的合法请求、会话移动、旧文件移除、未知字段返回 `account_invalid` 以及 Rust caller 未被调用。
