# Agent Note: 账号旧目录验证码请求无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `request_code` 和 `login` 已由 Go 负责验证码参数校验和网络请求。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用这些校验，旧目录请求会落到 Rust fallback。

## Decision

带目录会话、没有 `session_store`、操作为 `request_code` 或 `login` 的无网络请求先复用现有 Go action 校验。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`，非法 provider、目标、challenge、code 或 purpose 返回 `account_invalid`。两种结果都不调用 Rust。网络可用时继续使用现有 Go 验证码流程。

## Alternatives considered

- **继续让旧目录验证码请求回退 Rust。** 会让 Go 的输入边界只覆盖当前目录。
- **无网络时跳过校验直接返回不可用。** 会隐藏非法验证码请求并造成错误边界差异。
- **复制旧目录校验。** 会让 provider 和验证码规则分叉，因此复用现有 Go 类型和校验函数。

## Consequences

旧版本账号目录的验证码请求在无网络时由 Go 给出稳定结果，合法请求会接管旧会话但不会发送网络请求。网络恢复后仍由原有 Go 登录和验证码接口处理。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖两个操作的合法请求、会话移动、旧文件移除、非法请求返回 `account_invalid` 以及 Rust caller 未被调用。
