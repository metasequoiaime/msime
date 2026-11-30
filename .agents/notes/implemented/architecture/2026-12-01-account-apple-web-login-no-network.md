# Agent Note: Apple Web 登录完成无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `apple_web_login` 已由 Go 负责授权码、PKCE verifier 和登录或绑定用途，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下完成请求的凭据边界没有统一由 Go 执行。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `apple_web_login` 复用 Go 账户层的授权码、verifier 与 `purpose` 校验。合法登录或绑定请求在网络服务缺失时返回 `account_unavailable`，非法凭据返回 `account_invalid`，不调用 Rust。网络可用时的会话换取、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络 Apple Web 完成请求回退 Rust可以保留旧宿主认证实现，但会让授权码和 PKCE verifier 的边界分裂。无网络时伪造登录成功会写入错误会话，因此没有采用。

## Consequences

桌面目录账号在无网络时能区分合法 Apple Web 登录或绑定完成请求和非法凭据，网络恢复后仍由现有 Go PKCE 流程完成会话换取。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖无网络登录用途、显式登录用途、绑定用途、空授权码和短 verifier，确认合法请求返回 `account_unavailable`、非法请求返回 `account_invalid` 且 Rust caller 未被调用。
