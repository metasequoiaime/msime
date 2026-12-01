# Agent Note: 接管同步状态中的派生密钥

Status: implemented

## Problem

状态加载保留了 `keys` 字段但没有解析其中的事件和检查点子密钥，Go pull 无法复用既有安装的密钥。

## Decision

增加 `ParseStoredDataKey`，校验 Rust 状态里的 32 字节小写十六进制子密钥，并将其挂到 `CaptureState.Keys`。`DataKey` 的 JSON 写法也固定为 Rust 的 `key_id/event/checkpoint` 字段。

## Alternatives considered

- **重新从密钥串派生并忽略状态缓存。** 输入法进程可能只有缓存而没有可联网的密钥串材料，因此不能接管已有状态。

## Consequences

后续 Go pull 可以直接按 ledger `key_id` 选择状态缓存中的 `DataKey`，支持只用已有身份的输入法进程。
