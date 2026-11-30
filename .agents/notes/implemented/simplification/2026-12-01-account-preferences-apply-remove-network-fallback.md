# Agent Note: 账号偏好应用移除网络缺失时的 Rust 回退

Status: implemented

## Problem

`account` 的 `preferences_apply` 已经由 Go 负责偏好方案校验、账号设置准备、CAS 保存和本地剪贴板历史清理，但 `Network` 未注入时仍把目录会话请求转给 Rust。这个隐式分支会让 Go 网络依赖缺失被旧账号实现掩盖。

账号桌面设置同步的既有决定继续保留移动 `session_store`、偏好发布失败回退、显式整方法 Rust 回退和网络可用时的旧目录边界。本篇只收窄网络缺失分支。

## Decision

目录会话的 `preferences_apply` 在动作和偏好目录校验通过后，`Network` 未注入时直接返回 `account_unavailable`，不调用 `Deps.Rust`。非法目录和未知字段仍返回 `account_invalid`。注入 `session_store` 的请求、未迁移的宿主路径和 `MSIME_CORE_ROUTE=account=rust` 整方法回退保持 Rust owner。

## Alternatives considered

- **继续在网络缺失时调用 Rust。** 可以兼容旧宿主，但会让已迁移的账号设置同步依赖额外接线并隐藏网络服务缺失。
- **删除整个账号方法的 Rust 回退。** 会越过移动会话和平台宿主偏好边界，因此只收窄目录 `preferences_apply` 分支。

## Consequences

桌面目录账号的偏好应用在依赖缺失时具有稳定的 Go 错误边界，不会静默切换到 Rust。网络可用时的 CAS、版本冲突、偏好清理和旧目录接管保持不变，移动会话与显式回退继续兼容旧宿主。

验证覆盖无网络请求不调用 Rust，以及无网络时仍拒绝非法目录。
