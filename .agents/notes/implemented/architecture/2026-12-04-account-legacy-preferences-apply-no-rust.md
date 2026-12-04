# Agent Note: 账号旧目录偏好应用无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `preferences_apply` 已由 Go 负责偏好目录校验、文档解析和应用写回。网络服务未注入且请求带 `legacy_directory` 时，入口虽然返回不可用，却没有接管旧目录会话，和网络可用路径的会话来源不一致。

## Decision

带目录会话、没有 `session_store`、操作为 `preferences_apply` 的无网络请求先校验 action 和偏好目录，再按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。非法偏好目录返回 `account_invalid`，两种结果都不调用 Rust。网络可用时继续使用现有 Go 偏好应用事务。

## Alternatives considered

- **保持无网络旧目录不接管会话。** 会让同一请求在网络恢复前后使用不同的会话来源。
- **无网络时只返回不可用而跳过校验。** 会让非法偏好目录绕过现有 Go 边界。
- **复制旧目录偏好应用。** 会重复本机存储、文档校验和写回事务，因此复用现有校验和会话接管。

## Consequences

旧版本账号目录的偏好应用在无网络时会先完成一致的本地校验和会话迁移，再报告不可用，不会写入本机偏好或远端文档。网络可用时的应用事务保持不变。

## Verification

服务测试使用合成旧目录会话、临时偏好目录和 Rust recorder，覆盖合法请求、会话移动、旧文件移除、非法偏好目录返回 `account_invalid` 以及 Rust caller 未被调用。
