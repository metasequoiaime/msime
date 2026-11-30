# Agent Note: 账号常用语移除网络缺失时的 Rust 回退

Status: implemented

## Problem

`account` 的 `phrases_load` 和 `phrases_save` 已经由 Go 负责请求解析、账号会话、HTTP 请求和错误映射，但 `Network` 未注入时仍把目录会话请求转给 Rust。这样 Go 账号入口的网络接线错误会被旧实现掩盖，且同一请求会因依赖注入状态切换 owner。

已有的[账号常用语读写迁到 Go](../architecture/2026-11-30-account-phrases-go.md)继续保留移动 `session_store`、显式整方法 Rust 回退和网络可用时的旧目录接管边界。本篇只收窄网络缺失分支。

## Decision

目录会话的 `phrases_load` 和 `phrases_save` 在请求动作校验通过后，`Network` 未注入时直接返回 `account_unavailable`，不调用 `Deps.Rust`。带 `legacy_directory` 的请求先沿用既有无覆盖接管，再返回同一错误。注入 `session_store` 的请求、未迁移的操作和 `MSIME_CORE_ROUTE=account=rust` 整方法回退保持 Rust owner。

## Alternatives considered

- **继续在网络缺失时调用 Rust。** 可以兼容旧宿主，但会让已经迁移的 Go 账号动作依赖额外接线，并隐藏网络服务缺失。
- **删除整个账号方法的 Rust 回退。** 会越过移动会话和未迁移账号操作的边界，因此只收窄两个已迁移动作的目录路径。

## Consequences

桌面目录账号的常用语请求在依赖缺失时具有稳定的 Go 错误边界，不会静默切换到 Rust。网络可用时的服务端请求、账号刷新、旧目录接管和错误码保持不变，移动会话与显式回退继续兼容旧宿主。

验证覆盖无网络请求不调用 Rust，以及无网络时仍拒绝非法常用语动作。
