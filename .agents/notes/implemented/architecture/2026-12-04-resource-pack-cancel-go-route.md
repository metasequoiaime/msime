# Agent Note: 资源包取消入口迁到 NSGo

Status: implemented

## Problem

资源包安装任务已经由 Go 的 `resourcePackTask` 注册表统一持有取消上下文，但取消入口仍按资源包类型把未知任务交给 Rust。这样取消动作的实际 owner 取决于资源包名称，Go 无法保证请求不会跨语言触发第二套任务状态。

## Decision

`resource_pack_cancel` 解析并校验非空资源包名后，统一调用 `resources.CancelResourcePack` 并返回成功。不存在 Go 任务时取消仍是幂等操作，后续安装请求会重新建立自己的任务上下文。

## Alternatives considered

保留 Rust fallback 可以继续取消旧 Rust 安装任务，但会让 Go 取消入口依赖另一进程的任务注册和状态，无法与已迁移的资源包安装保持一致。为不同资源包保留两套分发也会继续扩大 Rust 边界，因此统一由 Go 处理。

## Consequences

所有资源包取消请求不再跨语言调用，Go 任务的取消测试覆盖资源包名称匹配和空名称校验。仍由 Rust 承载的旧安装任务不会被新取消入口追踪，相关安装迁移后才会获得完整取消能力。

