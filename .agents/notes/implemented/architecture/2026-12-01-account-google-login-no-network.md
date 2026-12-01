# Agent Note: Google 浏览器登录无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `google_login` 已由 Go 负责浏览器回环登录和会话写入，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下浏览器登录动作没有统一由 Go 返回不可用状态。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `google_login` 严格解析无字段 action。合法请求在网络服务缺失时返回 `account_unavailable`，未知字段或错误 operation 返回 `account_invalid`，不调用 Rust。网络可用时的浏览器打开、回环监听、会话写入、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络 Google 浏览器登录回退 Rust可以保留旧宿主的浏览器实现，但会让同一个账号入口在 Go 和 Rust 间分裂。无网络时无法打开授权页面或完成回环交换，因此没有采用。

## Consequences

桌面目录账号在无网络时能稳定返回 Google 登录不可用，网络恢复后仍由现有 Go 浏览器流程完成认证。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖无网络 `google_login`，确认合法请求返回 `account_unavailable` 且 Rust caller 未被调用。
