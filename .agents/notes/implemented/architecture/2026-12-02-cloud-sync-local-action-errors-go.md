# Agent Note: 云同步本地动作参数错误收敛到 Go

Status: implemented

## Problem

`cloud_sync.set_enabled` 已由 Go 处理目录会话状态，但缺少 `enabled` 字段时会继续进入会话分支，最后把请求交给 Rust。一个 Go owner 的参数错误因此仍依赖旧实现。

## Decision

在动作分发完成后，`set_enabled` 没有布尔值时统一返回 `cloud_sync_invalid`，不创建会话、不读取网络、不调用 Rust。合法请求继续沿用现有目录会话、session store 和状态事务。

## Alternatives considered

- **让各个会话分支自行判断缺少字段。** 这会让目录会话和 session store 的错误边界再次分叉，因此在共享动作入口统一校验。
- **把缺少字段交给 Rust 兼容旧错误。** 该动作已经由 Go 持有本地状态 owner，继续回退只会隐藏参数错误并扩大 Rust 依赖，因此没有采用。

## Consequences

云同步本地 `set_enabled` 的无效请求现在由 Go 稳定拒绝，合法请求行为保持不变。网络同步和复杂账号操作的既有边界不变。
