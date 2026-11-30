# Agent Note: Apple Web 登录启动无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `apple_web_start` 已由 Go 负责应用标识、PKCE challenge 和登录或绑定用途，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下应用标识边界没有统一由 Go 执行。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `apple_web_start` 复用 Go 账户层的应用标识与 `purpose` 校验。合法登录或绑定请求在网络服务缺失时返回 `account_unavailable`，非法请求返回 `account_invalid`，不调用 Rust。网络可用时的 PKCE challenge、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络 Apple Web 启动回退 Rust可以保留旧宿主认证实现，但会让应用标识校验分裂。无网络时伪造授权地址或 verifier 会让后续回调不可用，因此没有采用。

## Consequences

桌面目录账号在无网络时能区分合法 Apple Web 登录启动和非法应用标识，网络恢复后仍由现有 Go PKCE 流程完成认证准备。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖无网络登录用途、绑定用途和非法应用标识，确认合法请求返回 `account_unavailable`、非法请求返回 `account_invalid` 且 Rust caller 未被调用。
