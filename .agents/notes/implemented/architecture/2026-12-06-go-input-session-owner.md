# Agent Note: Go core 输入会话生命周期边界

Status: implemented

## Problem

NSGo 的 Go core 已有 `engine-go` 绑定，但输入会话的创建、关闭和跨调用串行化还没有进入共享 Go 包。各宿主如果自行保存 `*engine-go.InputSession`，就会重复实现关闭失败后的重试和会话编号管理，也容易绕过 `msime_engine_input` 的 owner 线程约束。

这次切片需要先固定 Go core 的会话所有权，同时保留 `libmsime_engine` 对 SQLite、词库代次和组字算法的所有权。它不承诺已经迁移 Rust 输入算法。

## Decision

`core/engine` 暴露 `NewInputSession`、`NewInputSessionWithTables`、`NewInputRegistry`、`NewInputRegistryWithTables` 和 `FlushInputSessions`，原始 `host_json` 和表快照继续交给 `engine-go` 与 `libmsime_engine` 校验。两个 registry 构造函数把同一个 Engine 的创建函数接入共享注册表，避免宿主自行拼接 factory。`core/input.Registry` 为会话分配非零编号，复制创建文档，逐会话串行执行操作，并在关闭成功前保留注册项。所有 G1、G2 会话操作都通过编号提供类型化入口，宿主不需要借出底层 `Session`。

`Registry.Do` 在会话锁内运行回调，`Close` 使用同一把锁等待在途操作。底层关闭返回错误时，注册项和 worker 都保留，调用方可以修复存储后再次关闭。关闭成功后才从注册表移除编号。会话操作通过 `Session` 接口依赖 `engine-go` 的正式 G1 类型，这样测试可以使用合成会话而无需加载本地动态库。

本切片承接总设计 [nsgo Go core](../../proposed/architecture/2026-11-15-nsgo-go-core.md) 中的 G1 线程和生命周期约束。它只提供共享生命周期 façade，宿主接线和逐步 golden 回放继续由后续切片完成。

## Alternatives considered

直接在每个平台宿主中保存 `*engine-go.InputSession` 可以少一层代码，但会把关闭重试和并发规则复制到多个进程，并且没有统一的会话编号边界，因此不采用。

把 Rust `InputSession` 逻辑完整翻译到 Go 可以立即减少 Rust 行数，但会重复数据库访问、脚本和组字状态，无法在没有完整 golden 回放时证明等价，因此不采用。

## Consequences

Go core 获得了可以被宿主复用的输入会话 owner，关闭失败可恢复且不会丢失句柄。测试可以在纯 Go 环境验证会话生命周期和调用串行化。

当前 `core/input` 还没有连接 wire router 或原生宿主，Rust 引擎仍执行实际按键算法和资源数据库访问。后续接线必须使用同一个 Registry，并为每个平台补真实动态库 golden 回放，不能把这层单元测试当成设备验收。
