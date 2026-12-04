# Agent Note: 账号旧目录匿名账号确保无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `ensure_anonymous` 在本地已有匿名会话时可以由 Go 直接返回成功。请求带 `legacy_directory` 且网络服务未注入时，入口没有复用这条匿名身份边界，仍会回退 Rust。实名会话按既有契约不应从旧目录迁移到当前目录。

## Decision

带目录会话、没有 `session_store`、操作为 `ensure_anonymous` 的无网络请求先校验空 action，再直接调用 `accountEnsureAnonymousWithoutNetwork` 检查当前目录匿名会话。当前目录已有匿名会话返回成功，没有匿名会话返回 `account_unavailable`。旧目录实名会话保持原处，不调用 Rust。网络可用时继续由 `accountAnonymousCall` 处理匿名账号注册，并保留不接管实名旧会话的行为。

## Alternatives considered

- **继续让旧目录无网络请求回退 Rust。** 会让本地匿名会话检查依赖 Rust，并破坏当前目录与旧目录的一致性。
- **无网络时接管旧目录实名会话。** 会改变匿名注册的既有边界，网络路径已有测试明确要求实名会话留在旧目录。
- **无网络时总是返回成功。** 没有匿名会话时会伪造注册成功，因此保留现有不可用结果。

## Consequences

旧版本目录在无网络时可以复用当前目录已有的匿名会话状态，同时不移动实名登录会话。网络可用时的匿名账号创建和会话存储行为保持不变。

## Verification

服务测试使用合成实名旧会话、当前目录匿名会话和 Rust recorder，覆盖成功结果、实名会话不移动、当前目录没有实名会话，以及未知字段返回 `account_invalid`。
