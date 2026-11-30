# Agent Note: 账号匿名会话无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `ensure_anonymous` 已由 Go 负责匿名身份和会话准备，但网络服务未注入时入口仍把请求交给 Rust。已有有效匿名会话不需要联网，却仍依赖 Rust 才能返回成功。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `ensure_anonymous` 先由 Go 校验空 action。已有有效匿名会话时直接返回 `true`，没有会话时返回 `account_unavailable`，不调用 Rust。网络可用时的身份生成、刷新锁和匿名登录保持不变，移动会话与旧目录继续保留 Rust。

## Alternatives considered

无网络时所有请求都返回不可用可以避免读取会话文件，但会让幂等的已有会话操作依赖网络。无网络时生成匿名身份或写入未登录会话会留下无法使用的账号状态，因此没有采用。

## Consequences

已有匿名会话的桌面目录可以在无网络时完成幂等准备，没有会话时得到明确不可用错误。网络可用时的匿名注册和认证行为不变。

## Verification

服务测试覆盖无网络已有匿名会话成功、无会话返回 `account_unavailable`，并确认两种情况都不调用 Rust。现有匿名账号网络测试继续覆盖身份生成和会话刷新。
