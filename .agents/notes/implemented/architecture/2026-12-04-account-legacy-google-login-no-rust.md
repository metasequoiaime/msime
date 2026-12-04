# Agent Note: 账号旧目录 Google 登录无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `google_login` 已由 Go 负责登录 action 校验、浏览器授权和回调流程。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用空 action 校验和旧目录会话接管，仍会回退 Rust。

## Decision

带目录会话、没有 `session_store`、操作为 `google_login` 的无网络请求先校验现有空 action，再按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。未知字段返回 `account_invalid`，两种结果都不调用 Rust。网络可用时继续由 Go 浏览器登录流程处理。

## Alternatives considered

- **继续让旧目录 Google 登录回退 Rust。** 会让 Go 的 action 边界和旧会话接管无法覆盖旧版本目录。
- **无网络时跳过 action 校验。** 会把未知字段请求误报成服务不可用。
- **复制旧目录浏览器登录流程。** 会重复回调、取消和会话写入逻辑，因此只接入现有 Go 入口边界。

## Consequences

旧版本账号目录的 Google 登录请求在无网络时由 Go 给出稳定结果，合法请求会迁移旧会话但不会尝试浏览器或网络操作。网络可用时的登录回调和会话写入保持不变。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖合法请求、会话移动、旧文件移除、未知字段返回 `account_invalid` 以及 Rust caller 未被调用。
