# Agent Note: 中文候选拆词释义迁到 Go Engine 路由

Status: implemented

## Problem

桌面 `gloss_breakdown_request` 仍在 Rust host-api 读取资源旁的单字和词语英文释义表，并完成候选的最长匹配拆词。Go 核心已经接管相邻的候选释义和读音请求，这条路径继续留在 Rust 会让桌面释义功能分裂在两个调度边界。

## Decision

Engine ABI 1.10 增加 `msime_engine_gloss_breakdown`，由 Engine 读取 `character-glosses/zh-en.db` 与 `word-glosses/zh-en.db`，执行最长匹配、学习者短语替换和拆词结果限制。Go `core/engine` 暴露窄包装，`core/svc` 只做参数边界和标准封装，桌面路由切到 Go。没有 Engine 注入时保留 Rust 回退，移动端继续使用 Rust。

## Alternatives considered

让 Go 直接打开 SQLite 表可以少一个 ABI 函数，但会让资源数据库的格式、路径和读取维护权进入 Go，破坏 Engine 的唯一数据所有者边界，因此没有采用。只迁移结果拼接而让 Rust 继续拆词会保留同一个跨语言编排边界，也没有采用。

## Consequences

拆词数据库和学习者短语规则由 Engine 统一执行，Go 与 Rust host-api 的候选结果保持同一 JSON 形状。ABI 次版本升到 1.10，旧库通过 `UNSUPPORTED` 回退 Rust。以后变更拆词规则时需要同步 Engine CAPI 测试与 host-api 兼容测试。

## Verification

- `go test ./core/engine ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go vet ./core/engine ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test ./...` in `crates/engine-capi/go`
- `MSIME_ENGINE_LIB=target/debug/libmsime_engine_capi.dylib go test ./...` in `crates/engine-capi/go`
- `rbuild --pull target/debug/libmsime_engine_capi.dylib -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi`
- `rbuild cargo test -p msime-engine-capi --lib`，41 项通过
- `cargo fmt --all -- --check`
- `git diff --check`

本篇的桌面 Engine fallback 事实由[桌面 Engine 查询移除 Rust 回退](2026-11-21-engine-query-fallback-removal.md)取代，Engine ABI 和数据所有权决定仍然有效。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 候选拆词释义入口迁移](2026-12-03-ios-gloss-breakdown-go-route.md)。
