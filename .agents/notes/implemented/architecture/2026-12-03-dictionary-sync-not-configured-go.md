# Agent Note: 将词库同步未配置边界迁到 Go

Status: implemented

## Problem

`dictionary_sync` 的状态、设备和运行路径已经有 Go 实现，但合法的 `HostOptions` 使用默认空 WebDAV 偏好时仍会落到 Rust。Rust 在这个边界只根据偏好返回 `dictionary_sync_not_configured`，不读取账号目录、不使用 Engine，也不需要网络，因此继续回退会让同一个配置错误依赖第二个 owner。

## Decision

Go 在 probe 之外先解析完整的 `HostOptions`。当 API 版本和偏好文档有效、且 `DictionarySyncWebDav` 为零值时，所有合法同步动作直接返回 `dictionary_sync_not_configured`。HostOptions 解析失败、版本或偏好无效、部分填写的 WebDAV 配置继续沿用现有边界和 Rust 回退。probe 仍只校验动作内的 URL、账号和密码，不读取 HostOptions。

## Alternatives considered

- **继续把未配置请求交给 Rust。** 这样可以复用旧入口，但这个分支不需要 Engine、存储或网络，会让 Go 已有的错误边界继续被绕过，因此没有采用。
- **对所有无法配置的文档都返回 `dictionary_sync_not_configured`。** 部分填写或结构损坏的偏好需要保留原有无效配置和存储错误语义，不能把解析失败伪装成未配置，因此没有采用。
- **在每个 status/devices/run 动作中分别判断。** 这会让新动作遗漏同一边界，统一放在 probe 之后的请求入口更容易保持一致。

## Consequences

合法未配置的同步请求在 Go 中稳定结束，Rust 不再接收这组动作。probe、损坏或部分配置文档仍保留原有路径，显式 `MSIME_CORE_ROUTE=dictionary_sync=rust` 仍可用于紧急回退。以后新增同步动作会自动继承入口级未配置判断。
