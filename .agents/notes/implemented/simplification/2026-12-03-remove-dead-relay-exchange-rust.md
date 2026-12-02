# Agent Note: 清理云剪贴板 exchange 的死 Rust 辅助函数

Status: implemented

## Problem

云剪贴板低层 exchange 的 relay 和 WebDAV 分支已经在同一个 Go handler 中完成请求校验、网络传输和错误映射，但文件仍保留没有调用方的 Rust 转发函数。显式路由回退由 router 直接处理，不需要这个局部辅助函数。

## Decision

删除 `relayCloudClipboardExchangeRust` 及其专用 `router` 导入。保留 Go 的 relay/WebDAV exchange 实现、显式 `MSIME_CORE_ROUTE` 回退和上层 E2E 驱动回退。

## Alternatives considered

- **保留函数作为局部紧急回退。** 它没有调用方，不能改变显式路由行为，只会制造第二个不可见 owner，因此没有采用。
- **删除整个 Rust route 兼容机制。** 这会扩大到路由表和宿主兼容边界，超出本片范围，因此没有采用。

## Consequences

低层 exchange 文件只保留实际使用的 Go 网络路径，显式路由回退仍由 router 负责，WebDAV E2E 的 Rust fallback 不受影响。
