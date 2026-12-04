# Agent Note: 移除偏好文档替换旧目录的 Rust 回退

Status: implemented

## Problem

目录账号的 `preferences_put` 已由 Go 负责文档解析、偏好键校验、账号绑定和修订号处理。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用无网络校验，仍会把请求交给 Rust。

## Decision

当请求使用目录会话、没有 `session_store`、操作为 `preferences_put` 且带 `legacy_directory` 时，入口先复用 `parseAccountPreferencesPutAction`。有效请求按无覆盖规则接管旧目录会话并返回 `account_unavailable`，非法请求返回 `account_invalid` 或已有偏好错误，两种结果都不调用 Rust。网络可用时继续由现有 Go 更新路径处理旧会话。

## Alternatives considered

- **继续让旧目录请求回退 Rust。** 改动最小，但同一操作会因旧目录和网络状态切换实现。
- **无网络时直接返回不可用而跳过解析。** 会把格式错误误报成服务不可用，破坏现有校验顺序。
- **复制旧目录偏好解析。** 会产生两套字段规则，因此复用统一解析函数。

## Consequences

旧版本目录的偏好文档替换在网络缺失时也由 Go 给出一致错误边界，合法请求会迁移旧会话但不写远端文档。注入会话和其他账号操作的边界保持不变。

## Verification

服务测试使用合成旧目录会话和 Rust recorder，覆盖合法请求返回 `account_unavailable`、会话移动、旧文件移除、含未知字段的请求返回 `account_invalid` 以及 Rust caller 未被调用。
