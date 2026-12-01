# Agent Note: 清理同步状态的重复服务层实现

Status: implemented

## Problem

同步状态投影迁到 Go 包后，服务层仍保留同一套状态结构、账本解析和预算投影辅助函数，造成重复维护和误把服务层当成 Rust 边界。

## Decision

删除 `rust_route_boundaries.go` 中已经没有调用者的状态结构与投影辅助函数，保留文件定位、配置匹配和身份补充。状态内容继续由 `dictionarysync.StateStatus` 处理。

## Alternatives considered

- **保留死代码等待完整 run 接入。** 会让旧契约继续被误用，也无法确认后续接线使用的是哪套解析，因此没有采用。

## Consequences

服务层不再编译重复的状态投影实现，`dictionary_sync` 的状态逻辑只有 Go 同步包一份来源。
