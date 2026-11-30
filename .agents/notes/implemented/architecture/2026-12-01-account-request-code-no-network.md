# Agent Note: 账号验证码申请无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `request_code` 已由 Go 负责 provider、target 和绑定用途校验，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下验证码申请的字段边界没有统一由 Go 执行。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `request_code` 复用 Go 账户层的 provider 与 target 校验。登录用途和邮箱绑定用途的合法请求在网络服务缺失时返回 `account_unavailable`，非法 provider、target 或绑定手机号返回 `account_invalid`，不调用 Rust。网络可用时的 challenge 请求、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络验证码申请回退 Rust可以保留旧宿主认证实现，但会让 provider 和绑定用途校验分裂。无网络时伪造 challenge 没有服务端凭据，不能替代真实申请，因此没有采用。

## Consequences

桌面目录账号在无网络时能区分合法登录或邮箱绑定验证码申请和非法字段，网络恢复后仍由现有 Go challenge 流程完成申请。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖登录邮箱、登录手机号、邮箱绑定、未知 provider、空邮箱目标和手机号绑定，确认合法请求返回 `account_unavailable`、非法请求返回 `account_invalid` 且 Rust caller 未被调用。
