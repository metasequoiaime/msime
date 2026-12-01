# Agent Note: 词库同步本地状态迁到 Go

Status: implemented

## Problem

`dictionary_sync` 的 `status` 动作只读取偏好和本机同步目录。它没有网络请求，也不需要 Engine 维护租约，但此前仍把整次请求交给 Rust，导致无网状态查询继续依赖 Rust fallback。

## Decision

Go 在能够完整确认 HostOptions、偏好和同步目录仍处于未初始化状态时直接回答 `status`。偏好未配置时返回 `dictionary_sync_not_configured`，偏好已配置且同步状态与密钥串文件都不存在时返回与 Rust 相同的空状态对象。已有状态文件、密钥串或无法安全读取目录时继续交给 Rust，避免在本片复制密钥串协议和状态格式。

## Alternatives considered

- **一次迁移完整 WebDAV 状态读取和密钥串解析。** 这会同时引入端到端密钥检查、远端登记缓存和状态格式解析，超出无网络状态切片，因此保留 Rust。
- **所有 `status` 都直接返回空状态。** 这会丢失已有设备和同步进度，破坏用户界面显示，因此没有采用。

## Consequences

首次配置前和刚配置但尚未产生状态的查询不再调用 Rust。已有状态继续使用原实现，后续可在同一边界上迁移状态文件解析、密钥串检查和完整同步动作。测试覆盖未初始化目录、未配置偏好以及已有状态回退。
