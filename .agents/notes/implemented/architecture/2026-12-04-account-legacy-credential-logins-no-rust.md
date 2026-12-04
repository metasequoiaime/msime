# Agent Note: 账号旧目录凭据登录无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `apple_login`、`google_code_login`、`google_token_login` 和 `huawei_login` 已由 Go 负责凭据格式校验和网络登录。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用这些校验，旧目录请求会回退 Rust。

## Decision

四个凭据登录操作的旧目录无网络请求先复用各自 Go action 校验。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。空 challenge、凭据或非法 purpose 返回 `account_invalid`，所有结果都不调用 Rust。网络可用时继续使用既有 Go 登录流程。

## Alternatives considered

- **继续让旧目录凭据登录回退 Rust。** 会让 Go 凭据边界只覆盖当前目录。
- **无网络时跳过校验直接返回不可用。** 会隐藏空凭据请求。
- **复制四套旧目录登录处理。** 会重复会话写入和错误映射，因此复用现有 action 类型与校验函数。

## Consequences

旧版本账号目录的四种凭据登录请求在无网络时由 Go 给出一致结果，合法请求会迁移旧会话但不会发送登录请求。网络恢复后仍由原有 Go 登录路径写入会话。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖四种合法凭据登录、会话移动、旧文件移除、空凭据返回 `account_invalid` 以及 Rust caller 未被调用。
