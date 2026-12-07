# Agent Note: 删除 macOS 词库同步钩子的 Rust 回退

Status: implemented

## Problem

macOS 钩子已经把 `dictionary.sync` 转给共享 Go 同步边界，但 `macosHooksHost.forward` 仍保留直接调用总 Rust caller 的分支。只有旧测试夹具会省略 Go 回调，生产宿主不会走这条路径。

## Decision

macOS 钩子只通过 `syncGo` 调用 Go 的字典同步边界。没有该边界时直接返回 `host_unavailable`，测试夹具用显式闭包模拟宿主调用，不再把 Rust caller 放进生产结构体。

## Alternatives considered

保留 Rust 分支可以让旧夹具继续复用 dispatcher，但会让生产钩子保留无法审计的总 Rust 回退，因此不采用。

## Consequences

macOS 词库同步钩子的生产路径完全由 Go 拥有，租约观察和通知行为不变。macOS 交叉编译测试确认该平台代码仍可构建。
