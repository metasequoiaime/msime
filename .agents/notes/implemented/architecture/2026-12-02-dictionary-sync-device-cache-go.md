# Agent Note: 迁移同步密钥环缓存模型

Status: implemented

## Problem

Go 只能用缓存判断当前设备是否登记，无法复用缓存中的 key id 和完整已登记设备编号集合。

## Decision

增加 `CachedKeyring`、`CachedDevice` 和 `ParseCachedKeyring`，校验空间、设备编号和最多 20 台设备，并让现有 `CacheHasDevice` 复用它。

## Alternatives considered

- **让设备路由继续自行解码缓存。** 会重复密钥环格式和边界校验，因此没有采用。

## Consequences

后续 `devices`、approve 和 reject 接线可以使用统一缓存模型，并区分缓存损坏和设备不存在。
