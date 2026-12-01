# Agent Note: 完善同步设备缓存投影

Status: implemented

## Problem

密钥环缓存模型只暴露设备编号，设备管理页面无法复用本地缓存中的设备名称、创建时间和批准状态。

## Decision

扩展 `CachedDevice` 并解析 `wraps`，按当前 `key_id` 判断设备是否已批准，同时保留名称和创建时间。

## Alternatives considered

- **让路由重新解析缓存 JSON。** 会重复缓存协议校验，因此没有采用。

## Consequences

后续 Go `devices` 路由可以直接投影与账号端模型一致的设备字段。
