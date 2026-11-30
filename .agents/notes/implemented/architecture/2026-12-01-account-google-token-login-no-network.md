# Agent Note: Google ID token 登录无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `google_token_login` 已由 Go 负责 Google ID token 登录和绑定用途，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下两种用途没有统一复用 Go 的凭据字段边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `google_token_login` 复用 Go 账户层的 challenge、令牌和 `purpose` 校验。合法登录或绑定请求在网络服务缺失时返回 `account_unavailable`，非法用途或空凭据返回 `account_invalid`，不调用 Rust。网络可用时的会话绑定、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络 Google ID token 请求回退 Rust可以保留旧宿主认证实现，但会让登录与绑定用途的字段边界分裂。无网络时伪造认证成功会写入错误会话，因此没有采用。

## Consequences

桌面目录账号在无网络时能区分合法登录或绑定请求和非法字段，网络恢复后仍由现有 Go 认证流程完成操作。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖无网络登录用途、绑定用途和空凭据，确认合法请求返回 `account_unavailable`、非法请求返回 `account_invalid` 且 Rust caller 未被调用。
