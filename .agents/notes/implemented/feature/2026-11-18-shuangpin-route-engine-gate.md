# Agent Note: 双拼设置路由按 Engine 注入切换

Status: implemented

## Problem

Go 已经实现双拼内置表和自定义表校验，但设置应用的当前 Go Router 没有注入 Engine 动态库。直接把路由切到 Go 会让设置应用收到 `engine_unavailable`，破坏现有 Rust 处理路径。

## Decision

把两个双拼设置方法标记为 macOS/Linux 的 Go 路由。`svc.RouterOptions` 在 `Deps.Engine` 为空时逐方法覆盖为 Rust，设置应用继续使用 Rust。显式注入 Engine 的 bridge 和宿主使用 Go。路由测试同时覆盖两种启动条件。

## Alternatives considered

保持路由全 Rust 会让现有 Go 双拼实现无法进入任何生产路径。让无 Engine 的设置应用直接返回 `engine_unavailable` 会破坏现有功能。把原生 Engine 加载器强行带入设置应用会扩大平台依赖和打包范围，因此先使用显式依赖门控。

## Consequences

[Go 双拼表和校验](../architecture/2026-11-22-shuangpin-native-go-validation.md)接管这两个方法后，移除了这里的 Engine 依赖门控。

双拼 Go 迁移可以在已有 Engine 注入的进程中落地，设置应用保持 Rust fallback。后续 settings-nsgo 完成 Engine 注入后，删除 `RouterOptions` 的两个 Rust 覆盖即可让设置应用默认使用 Go。

## Verification

运行 router、svc 的 Go vet/race、路由生成测试及 Linux/Windows 交叉 vet。路由入口测试用合成 Engine 验证 Go 响应，并用无 Engine 验证设置应用的 Rust fallback。
