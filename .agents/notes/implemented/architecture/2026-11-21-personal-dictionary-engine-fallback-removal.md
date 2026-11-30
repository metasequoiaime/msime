# Agent Note: 个人词库 Engine 子集移除 Rust 回退

Status: implemented

## Problem

桌面 `personal_dictionary_request` 已经把 `list`、`edit` 和无偏好目录的 `reset` 交给 `PersonalDictionaryEngine`，但 Engine 未注入时仍把这些已迁移动作隐式交给 Rust。这样会掩盖 Go 核心的接线错误，也让同一个动作依赖两套词库实现。

## Decision

请求和动作校验通过后，`list`、`edit` 和无偏好目录的 `reset` 在 `PersonalDictionaryEngine` 缺失时直接返回 `engine_unavailable`，不调用 Rust。缺少路径、未迁移的操作、带 `preferences_directory` 的 `reset` 以及 `personal_dictionary_sync` 继续保留 Rust 边界。显式 `MSIME_CORE_ROUTE=personal_dictionary_request=rust` 仍可整方法回退。

## Alternatives considered

- **继续在 Engine 缺失时回退 Rust。** 可以兼容旧 settings-host，但会把已迁移的桌面动作重新绑定到 Rust，并隐藏生产接线缺失，因此没有采用。
- **删除所有 `personal_dictionary_request` 的 Rust 回退。** `browse`、批量同步、移动端队列和带偏好目录的重置仍需要 Rust 的队列与维护租约语义，超出本片范围，因此保留这些边界。

## Consequences

Engine-owned 的桌面动作在依赖缺失时会显式报告配置错误，Rust 不再作为隐式第二实现。词库文件、排序、租约和同步队列仍由 Engine 或 Rust 各自持有，后续迁移同步业务必须继续复用当前动作分类。
