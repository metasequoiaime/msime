# Agent Note: 词库同步设备刷新错误收敛到 Go

Status: implemented

## Problem

词库同步的 `devices` 已经由 Go 负责首次登记、远端缓存刷新和本地投影，但远端刷新失败、缓存不存在或网络依赖缺失时仍会把请求交给 Rust。这样同一动作的 WebDAV 错误和无网络边界由两套实现决定，也让 Go 迁移无法证明设备动作已经离开 Rust。

## Decision

`devices` 在同步配置有效时始终由 Go 处理。网络不可用时优先返回已验证的本地缓存，缓存不能证明当前密钥串归属时返回 `dictionary_sync_unavailable`。远端刷新失败时同样优先使用已验证缓存，否则把 WebDAV 错误映射为同步错误码。缓存写入失败返回 `dictionary_sync_storage`，不再隐式调用 Rust。

首次身份登记的 WebDAV 构造和 keyring 初始化失败也在 Go 中映射错误。配置无效仍交由统一边界返回原有校验结果，显式 Rust 路由不受这条默认路径影响。

## Alternatives considered

- **保留缓存缺失时的 Rust 回退。** 这样可以复用旧实现处理远端异常，但 Go 已经接管相同的 WebDAV 原语和缓存格式，继续回退会让错误语义和身份状态出现双重 owner，因此没有采用。
- **远端失败时直接返回错误并丢弃旧缓存。** 这会让短暂网络故障遮住已经可用的设备状态，所以先返回归属明确的缓存投影。

## Consequences

正常配置的 `devices` 请求在 Go 内完成，网络、缓存和存储故障都返回稳定的 Go 错误或已验证投影。缓存缺失时不再由 Rust 补做远端刷新，后续设备写操作可以沿用同一错误边界继续收窄回退。

与此前允许缓存缺失时回退的[设备状态投影笔记](2026-12-02-dictionary-sync-devices-route-go.md)互补，本篇只收窄错误路径，不改变已验证缓存的投影字段。
