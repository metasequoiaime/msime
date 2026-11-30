# Agent Note: 账号云端数据移除网络缺失时的 Rust 回退

Status: implemented

## Problem

目录账号的 `data_summary` 和 `data_delete` 已经由 Go 负责请求解析、账号会话和云端数据操作。网络依赖未注入时，账号总入口仍会把这两个目录请求交给 Rust，使同一动作在依赖配置错误时切换实现。

## Decision

目录会话的 `data_summary` 和 `data_delete` 在动作校验通过后，网络未注入时直接返回 `account_unavailable`，不调用 `Deps.Rust`。无效动作仍返回 `account_invalid`。旧目录请求沿用已有的会话接管校验，注入 `session_store` 的请求和未迁移动作继续由 Rust 负责。

## Alternatives considered

- **继续在网络缺失时调用 Rust。** 改动最小，但会让已经迁移的目录动作依赖另一套账号实现并隐藏网络服务缺失，因此不采用。
- **删除整个账号方法的 Rust 回退。** 会越过移动宿主的 `session_store` 边界和仍未迁移的账号动作，因此只收窄这两个目录动作。

## Consequences

目录账号的云端数据请求在网络依赖缺失时具有稳定的 Go 错误边界，格式错误不会被误报为服务不可用。移动会话和未迁移账号操作继续保留 Rust 路径，Rust 实现暂不能整体删除。

## Verification

覆盖 `data_summary`、`data_delete` 的无网络成功校验和无效动作校验，确认 Rust caller 未被调用。提交前运行 Go 定向测试、`pnpm run verify-notes` 和 `git diff --check`。
