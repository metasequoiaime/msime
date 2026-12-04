# Agent Note: 账号旧目录 Apple Web 登录无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `apple_web_start` 和 `apple_web_login` 已由 Go 负责应用标识、授权码和 PKCE verifier 校验。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用这些校验，旧目录请求会回退 Rust。

## Decision

两个 Apple Web 操作的旧目录无网络请求先复用各自 Go action 校验。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。非法 app、grant、verifier 或 purpose 返回 `account_invalid`，所有结果都不调用 Rust。网络可用时继续由既有 Go Apple Web 流程处理。

## Alternatives considered

- **继续让旧目录 Apple Web 请求回退 Rust。** 会让 Go 的应用和 PKCE 边界只覆盖当前目录。
- **无网络时跳过校验直接返回不可用。** 会隐藏非法应用和授权码请求。
- **复制旧目录 Web 登录流程。** 会重复授权码和会话写入逻辑，因此复用现有 action 校验和会话迁移。

## Consequences

旧版本账号目录的 Apple Web 请求在无网络时由 Go 给出一致结果，合法请求会迁移旧会话但不会启动授权或发送网络请求。网络恢复后仍由原有 Go Web 登录路径处理。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖两个合法 Web 请求、会话移动、旧文件移除、非法 app 或 PKCE 参数返回 `account_invalid` 以及 Rust caller 未被调用。
