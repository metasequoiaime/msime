# Agent Note: 账号旧目录语音删除无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `voice_delete` 已由 Go 管理匿名身份和远端删除。网络服务未注入且请求带 `legacy_directory` 时，入口没有进入现有的本地匿名身份判断，旧目录组合会落到 Rust fallback。

## Decision

带目录会话、没有 `session_store`、操作为 `voice_delete` 的无网络请求先校验空动作，再按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录登录会话，最后复用 `accountVoiceDeleteWithoutNetwork`。没有匿名身份时返回成功，有匿名身份时返回 `account_unavailable`，两种结果都不调用 Rust。网络可用时继续由 `accountAnonymousCall` 处理旧目录接管、匿名令牌刷新和远端删除。

## Alternatives considered

- **继续让旧目录无网络语音删除回退 Rust。** 会让已有 Go 的匿名身份边界只对当前目录生效。
- **无网络时删除本地匿名身份并返回成功。** 会把未完成的云端删除误报为成功，因此保留存在身份时的 `account_unavailable`。
- **为旧目录重复实现身份判断。** 会产生不同的文件读取和会话迁移语义，因此复用现有本地删除函数和统一会话接管。

## Consequences

旧版本目录在无网络时也能执行幂等的无身份语音删除，存在匿名身份时得到稳定不可用结果。旧登录会话按无覆盖规则迁移到新目录，网络可用时的匿名认证和远端删除行为保持不变。

移动端注入存储仍沿用现有 Rust 窄边界。

## Verification

服务测试使用合成匿名身份、旧目录登录会话和 Rust recorder，覆盖合法旧目录请求、会话移动、旧文件移除、非法 action 返回 `account_invalid` 和 Rust caller 未被调用。
