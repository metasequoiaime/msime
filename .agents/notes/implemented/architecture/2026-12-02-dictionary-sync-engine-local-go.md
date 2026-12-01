# Agent Note: 词库同步 Go Engine 本地适配迁到 Go

Status: implemented

## Problem

Go 同步规则和 WebDAV 存储已经具备，但没有把现有 `PersonalDictionaryEngine` 接成同步核心需要的 `LocalDictionary`。没有这层，Go 主流程无法读取「我的词条」或按请求编号幂等写入。

## Decision

新增 `dictionarySyncLocal`，分页读取 Engine 个人词库并按共享 `WordKey` 规则过滤，缓存删除所需权重，写入时通过维护租约调用现有 `UserDictionaryEdit`。缺失词删除视为已应用，Engine 忙映射为 `LocalErrorBusy`，新增词使用 Engine 默认权重语义。

## Alternatives considered

- **在同步包里直接依赖 Engine 类型。** 会打破共享规则包无平台依赖的边界，因此没有采用。
- **复用个人词库页面的持久队列作为同步本地适配。** 页面队列包含分页和 UI 状态，不能提供同步需要的一致读视图和权重核对，因此没有采用。

## Consequences

Go 同步主流程已有 Engine 本地词库适配层，并覆盖权重删除与忙错误测试。它尚未接入 `dictionary_sync` 路由的完整 run 编排，网络日志状态机和租约生命周期仍需后续切片接线。
