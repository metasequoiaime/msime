# Agent Note: 账号旧目录 Google 登录取消无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `google_cancel` 只清理 Go 会话中的本地登录取消状态。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用旧目录会话接管和本地取消逻辑，仍会进入 Rust fallback。

## Decision

带目录会话、没有 `session_store`、操作为 `google_cancel` 的无网络请求先校验空 action，再按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话，调用现有 `account.Session.CancelGoogleSignIn` 并返回成功。非法 action 返回 `account_invalid`，两种结果都不调用 Rust。网络可用时的旧目录路径和移动存储边界保持不变。

## Alternatives considered

- **继续让旧目录无网络取消回退 Rust。** 会让不需要网络的本地取消依赖原生实现。
- **无网络时只返回成功而跳过会话接管。** 会留下旧目录会话和新目录状态不一致。
- **复制会话文件和取消状态处理。** 会绕过统一文件校验和锁，因此复用现有 Go 会话迁移与取消方法。

## Consequences

旧版本账号目录在无网络时也能由 Go 清理待处理 Google 登录状态，旧登录会话按无覆盖规则迁移到新目录。网络可用时的登录流程和移动端注入存储保持不变。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖成功取消、会话移动、旧文件移除、未知字段返回 `account_invalid` 以及 Rust caller 未被调用。
