# Agent Note: 词库同步边界不再回落 Rust

Status: implemented

## Problem

`dictionary_sync` 的设备、状态、WebDAV 和本地变更路径已经由 Go 处理，但依赖缺失或未命中的请求仍可能交给 Rust，造成同一个同步入口在运行时跨两套状态机，错误语义也随宿主是否注入 Rust 而变化。

## Decision

`dictionarySyncBoundary` 在 Go 已识别但当前依赖不可用时统一返回 `dictionary_sync_unavailable`。非法请求继续返回 `invalid_dictionary_sync`，未配置继续返回 `dictionary_sync_not_configured`，已经实现的本地、网络和设备动作保持原有 Go 错误映射。同步入口不再调用 Rust caller。

## Alternatives considered

保留 Rust fallback 能兼容旧宿主的隐藏同步动作，但会让状态文件和密钥串由两个实现竞争写入。为每个未识别动作继续补 Rust 代理也会延长迁移边界，因此统一在 Go 返回不可用或参数错误。

## Consequences

同步入口的实现归属固定为 Go，依赖缺失时不会跨语言改变状态。尚未覆盖的新同步动作需要在 Go 中显式实现并增加行为测试，不能重新接回 Rust fallback。

