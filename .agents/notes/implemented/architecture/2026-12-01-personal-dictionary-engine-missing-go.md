# Agent Note: 个人词库同步缺少 Go Engine 时停止 Rust 回退

Status: implemented

## Problem

个人词库同步已经由 Go 负责同步队列和请求边界，但在合法 HostOptions 指向桌面词库、而当前宿主没有注入 Go Engine 时仍回退到 Rust。这样同一个同步入口在不同宿主上有两套业务 owner，Go 无法明确报告本地词库不可用。

## Decision

当请求完整解析为合法 HostOptions、包含绝对 `preferences_directory` 且没有 `PersonalDictionaryEngine` 时，Go 直接返回 `dictionary access unavailable`。格式不完整的请求继续交给既有 Rust 边界处理，已有 Go Engine 的刷新、应用和维护租约路径不变。

## Alternatives considered

- **继续回退 Rust。** 这样可以让旧宿主继续同步，但会长期保留重复业务实现，且路由表标成 Go 后实际 owner 仍不确定，因此没有采用。
- **无论请求形状都返回 Go 错误。** 这会改变 malformed 请求的既有错误和回退语义，因此没有采用。

## Consequences

没有 Go Engine 的移动或旧宿主会得到稳定的本地访问不可用错误，不会静默执行 Rust 同步。接入 Go Engine 后无需改变请求协议即可恢复 Go 同步路径。
