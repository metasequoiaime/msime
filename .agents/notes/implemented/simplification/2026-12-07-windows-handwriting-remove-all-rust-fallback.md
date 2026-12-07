# Agent Note: Windows 手写入口移除剩余 Rust 回退

Status: implemented

## Problem

Windows 手写入口的中文 `recognize` 请求缺少 Go Engine 时已经返回 `engine_unavailable`，但未知操作和非中文语言仍转给 Rust。这样同一个 Go 路由仍存在隐式的跨语言 owner，运行时行为取决于请求形状。

## Decision

Windows 手写 Go 路由对未知操作、缺少模型和非 `zh-CN` 语言统一返回 `engine_unavailable`。中文 `recognize` 请求继续按现有 Go 校验和 `HandwritingEngine` 执行。入口不再调用 Rust。

## Alternatives considered

继续保留非中文和未知操作的 Rust owner 可以兼容旧宿主，但会让 Go 路由的所有权按输入分支变化，因此不采用。扩展 Go Engine 支持其它语言需要新的识别适配器和平台验证，超出这次边界，因此不采用。

## Consequences

Windows 手写路由的 owner 固定为 Go。未支持的请求明确报告 `engine_unavailable`，避免旧 Rust 实现被隐式调用。旧笔记[Windows 手写引擎移除 Rust 回退](2026-12-04-windows-handwriting-engine-no-rust-fallback.md)中保留的非中文和未知操作回退范围由本决定收窄。

## Verification

测试覆盖 Go Engine 正常识别、非中文语言和未知操作禁止 Rust 调用。Windows 专属编译与设备验收仍需按仓库平台门禁执行。
