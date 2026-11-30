# Agent Note: Huawei 登录无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `huawei_login` 已由 Go 负责 Huawei ID token 登录和会话写入，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下登录请求没有统一复用 Go 的凭据字段边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `huawei_login` 复用 Go 账户层的 challenge 和凭据校验。合法请求在网络服务缺失时返回 `account_unavailable`，非法请求返回 `account_invalid`，不调用 Rust。网络可用时的登录写入、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络登录回退 Rust可以保留旧宿主的认证实现，但会让 challenge 和身份令牌校验分裂。无网络时伪造登录成功会写入不可用会话，因此没有采用。

## Consequences

桌面目录账号在无网络时能区分合法 Huawei 登录请求和空凭据，网络恢复后仍由现有 Go 登录流程完成认证。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖无网络合法 Huawei 登录和空凭据，确认合法请求返回 `account_unavailable`、非法请求返回 `account_invalid` 且 Rust caller 未被调用。
