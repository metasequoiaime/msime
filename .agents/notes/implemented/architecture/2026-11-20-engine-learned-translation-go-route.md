# Agent Note: 已学习释义迁到 Go Engine 路由

Status: implemented

## Problem

桌面 `learned_translation_request` 仍由 Rust host-api 直接编排私有释义的查询与写入。这个接口只依赖 Engine 已有的释义数据库能力和繁简查询规则，继续留在 Rust 会让无会话翻译路径无法统一迁移到 Go。

## Decision

Engine ABI 1.11 增加 `msime_engine_learned_translation`，接收完整请求并返回原有 `{generation, translations, saved}`。Engine 负责请求校验、英文和中文可翻译判断、繁体回退、私有释义数据库查询与写入。Go `core/svc` 只负责 65536 字节边界、标准封装、Engine 注入和 Rust 回退。桌面路由切到 Go，移动平台继续使用 Rust。

## Alternatives considered

让 Go 直接打开 `translation-glosses.db` 可以避免新增 ABI，但会把 Engine 所有的数据库安全和写入规则复制到 Go，破坏唯一数据所有者边界，因此没有采用。把查询和写入拆成两个 ABI 会增加跨语言状态和错误映射面，单一完整请求更接近现有 host-api 契约。

## Consequences

Engine 继续统一维护私有释义数据库，Go 不接触 SQLite。ABI 次版本升到 1.11，旧库会通过绑定的 `UNSUPPORTED` 回退 Rust。已覆盖目标语言门控、双向 remember/lookup 和 Engine 数据库往返。

## Verification

- `go test ./core/engine ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test ./...` in `crates/engine-capi/go`
- `MSIME_ENGINE_LIB=target/debug/libmsime_engine_capi.dylib go test ./...` in `crates/engine-capi/go`
- `rbuild --pull target/debug/libmsime_engine_capi.dylib -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi`
- `rbuild cargo test -p msime-engine-capi --lib`，43 项通过
- `cargo fmt --all -- --check`
- `git diff --check`

本篇的桌面 Engine fallback 事实由[桌面 Engine 查询移除 Rust 回退](2026-11-21-engine-query-fallback-removal.md)取代，Engine ABI 和数据所有权决定仍然有效。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 已学习释义入口迁移](2026-12-03-ios-learned-translation-go-route.md)。
