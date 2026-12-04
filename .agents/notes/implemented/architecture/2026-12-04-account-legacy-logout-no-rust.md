# Agent Note: 账号旧目录注销无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `logout` 已由 Go 负责本地会话清理和无网络错误边界。请求同时带 `legacy_directory` 且网络服务未注入时，入口没有复用这条路径，旧目录组合会回退 Rust。

## Decision

带目录会话、没有 `session_store`、操作为 `logout` 的无网络请求先校验 `all` 字段，按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话，再调用 `accountLogoutWithoutNetwork` 清除本地会话并返回 `account_unavailable`。非法 action 返回 `account_invalid`，两种结果都不调用 Rust。网络可用时继续使用现有 Go 注销路径。

## Alternatives considered

- **继续让旧目录无网络注销回退 Rust。** 会让已有 Go 的本地清理契约只覆盖当前目录。
- **无网络时直接返回不可用而保留旧会话。** 会使本地身份在调用方看到注销失败后仍然存在。
- **复制旧目录注销和会话清理。** 会绕过统一会话文件校验和锁，因此复用现有迁移及本地注销函数。

## Consequences

旧版本账号目录在无网络时也会由 Go 清除本地实名会话，并明确报告远端不可用。网络恢复后可重新登录，网络可用时的远端注销行为不变。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖合法注销、本地会话清除、旧文件移除、缺少 `all` 返回 `account_invalid` 以及 Rust caller 未被调用。
