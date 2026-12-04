# Agent Note: macOS dictionary.sync 包装接入 Go

Status: implemented

## Problem

macOS 的 `dictionary.sync` hook 已经在 Go 中负责输入法唤醒和租约观察，但业务请求仍通过 wrapper 直接调用 Rust。共享的 `dictionary_sync` Go 边界已经覆盖相同的 HostOptions、设备、重置、重启和运行操作，macOS 仍保留 Rust owner 会使两个入口继续分叉。

## Decision

真实 macOS hook 默认把 `dictionary.sync` 请求交给 `dictionarySyncBoundary`，继续在同一调用期间观察 `.msime-dictionary-quiesce` 租约并发送唤醒通知。hook 保留 Rust 函数指针作为测试替身和显式回退通道，路由层选择 Rust 时不经过默认 Go handler。请求形状和响应仍由现有 `dictionary.sync` wire 注册保持。

## Alternatives considered

- **继续由 hook 转发 Rust。** 能保持旧实现，但 Go `dictionary_sync` 与 macOS 入口会继续使用两套同步业务和错误边界。
- **复制一套 macOS 专用同步实现。** 会让 WebDAV、密钥环和本地 Engine 状态再次分叉，因此复用已有 Go `dictionarySyncBoundary`。

## Consequences

macOS 默认同步业务进入 Go，租约监听仍由 macOS hook 保留。Rust 只作为显式路由或测试替身使用。新增测试确认默认 hook 的 `dictionary.sync` 不调用 Rust，并由 Go 校验 probe action。
