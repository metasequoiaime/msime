# Agent Note: Google challenge 无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `google_challenge` 已由 Go 负责 ID token challenge 与回环登录地址校验，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下合法和非法回环地址没有统一的 Go 边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `google_challenge` 复用 Go 的用途、绑定模式和回环地址校验。合法请求在网络服务缺失时返回 `account_unavailable`，非法用途或地址返回 `account_invalid`，不调用 Rust。网络可用时的 challenge 请求、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络 challenge 回退 Rust可以保留旧宿主的内部网络实现，但会让回环地址校验分裂。无网络时只检查字段形状而放过非法地址，会让认证请求越过 Go 已有的本地安全边界，因此没有采用。

## Consequences

桌面目录账号在无网络时能区分合法 challenge 与非法回环地址，网络恢复后仍由现有 Go challenge 流程完成认证准备。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖无网络无目标 challenge、合法回环目标和非法目标，确认合法请求返回 `account_unavailable`、非法请求返回 `account_invalid` 且 Rust caller 未被调用。
