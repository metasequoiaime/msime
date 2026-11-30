# Agent Note: 离线手写识别迁到 Go Engine 路由

Status: implemented

## Problem

桌面 `handwriting_local_request` 仍由 Rust host-api 直接调用 Engine 的单字识别。这样设置宿主的桌面请求在 Go 核心迁移后仍要回到 Rust，且横向或纵向多字手写的分格规则继续隐藏在 Rust 门面中。

## Decision

Engine ABI 1.9 增加 `msime_engine_handwriting_local`，只负责对一个 420×420 画布上的笔画单元加载受信模型并返回候选。Go `core/engine` 暴露窄包装，`core/svc` 复刻 host-api 的分格、单元识别和候选组合规则，再把桌面 `handwriting` 与 `handwriting_local_request` 路由切到 Go。Engine 不接收模型目录之外的路径，也不承担多字分格。没有 Engine 注入时保留 Rust 回退，移动平台继续使用原有 Rust 路径。

## Alternatives considered

把完整手写面板请求继续放进 Engine 可以减少 Go 编排代码，但会把宿主的多字分格规则和面板契约带进 Engine，扩大 Engine ABI 的职责边界，因此没有采用。只迁移单字请求会改变横向书写的候选结果，无法保持桌面行为，也没有采用。

## Consequences

桌面 Go 核心可以直接拥有离线手写请求，Engine 继续是模型读取和单字识别的唯一数据所有者。ABI 次版本升到 1.9，旧库会通过绑定的 `UNSUPPORTED` 结果回退 Rust。分格算法在 Go 与旧 Rust host-api 并存期间必须保持同步。

## Verification

- `go test ./core/engine ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test ./...` in `crates/engine-capi/go`
- `MSIME_ENGINE_LIB=target/debug/libmsime_engine_capi.dylib go test ./...` in `crates/engine-capi/go`
- `rbuild --pull target/debug/libmsime_engine_capi.dylib -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi`
- `cargo fmt --all -- --check`
- `git diff --check`

本篇的桌面 Engine fallback 事实由[桌面 Engine 查询移除 Rust 回退](2026-11-21-engine-query-fallback-removal.md)取代，Engine ABI 和模型所有权决定仍然有效。
