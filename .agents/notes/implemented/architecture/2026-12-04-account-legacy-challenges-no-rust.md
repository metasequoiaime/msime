# Agent Note: 账号旧目录登录挑战无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `apple_challenge`、`huawei_challenge` 和 `google_challenge` 已由 Go 负责 action 校验和网络挑战请求。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用这些边界，旧目录请求会落到 Rust fallback。

## Decision

三个 challenge 操作的旧目录无网络请求先分别复用 Go action 校验。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。未知字段、错误用途或无效 loopback target 返回 `account_invalid`，所有结果都不调用 Rust。网络可用时继续由既有 Go challenge 流程处理。

## Alternatives considered

- **继续让旧目录 challenge 请求回退 Rust。** 会让 Go 输入边界只覆盖当前目录。
- **无网络时跳过校验直接返回不可用。** 会隐藏无效 challenge 参数。
- **复制三个 challenge 的校验实现。** 会使用途和 loopback 规则分叉，因此复用现有 action 类型和验证函数。

## Consequences

旧版本账号目录的三个登录挑战请求在无网络时由 Go 给出一致结果，合法请求会接管旧会话但不会联网。网络恢复后仍使用原有 Go challenge 请求和响应形状。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖三个合法 challenge 请求、会话移动、旧文件移除、非法 action 返回 `account_invalid` 以及 Rust caller 未被调用。
