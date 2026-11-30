# Agent Note: 账号设备管理移除网络缺失时的 Rust 回退

Status: implemented

## Problem

`account` 的 `sessions_list` 和 `session_revoke` 已经由 Go 负责动作校验、账号会话、设备 HTTP 请求和当前设备注销语义，但 `Network` 未注入时仍把目录会话请求转给 Rust。这个隐式分支会让 Go 网络依赖缺失被旧账号实现掩盖。

已有的[账号设备列表与撤销迁到 Go](../architecture/2026-11-30-account-devices-go.md)继续保留移动 `session_store`、显式整方法 Rust 回退和网络可用时的旧目录接管边界。本篇只收窄网络缺失分支。

## Decision

目录会话的 `sessions_list` 和 `session_revoke` 在动作校验通过后，`Network` 未注入时直接返回 `account_unavailable`，不调用 `Deps.Rust`。无效设备编号和未知字段仍返回 `account_invalid`。注入 `session_store` 的请求、未迁移的操作和 `MSIME_CORE_ROUTE=account=rust` 整方法回退保持 Rust owner。

## Alternatives considered

- **继续在网络缺失时调用 Rust。** 可以兼容旧宿主，但会让已迁移的账号动作依赖额外接线并隐藏网络服务缺失。
- **删除整个账号方法的 Rust 回退。** 会越过移动会话和未迁移账号操作的边界，因此只收窄目录设备管理分支。

## Consequences

桌面目录账号的设备列表和撤销请求在依赖缺失时具有稳定的 Go 错误边界，不会静默切换到 Rust。网络可用时的设备协议、当前设备注销和旧目录接管保持不变，移动会话与显式回退继续兼容旧宿主。

验证覆盖无网络请求不调用 Rust，以及无网络时仍拒绝非法设备动作。
