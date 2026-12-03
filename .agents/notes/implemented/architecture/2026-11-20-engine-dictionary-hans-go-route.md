# Agent Note: 汉字导入拼音预览迁到 Go Engine 路由

Status: implemented

## Problem

桌面 `dictionary_hans_entries` 仍由 Rust host-api 读取主词库，把纯汉字文本转换成个人词典导入条目。Go 核心缺少这条只读字典能力，设置端的导入预览因此仍依赖 Rust 调度。

## Decision

Engine ABI 1.12 增加 `msime_engine_dictionary_hans_entries`，由 Engine 负责文本边界、汉字行解析、只读运行时选项和主词库拼音查询。Go `core/svc` 只负责 wire 参数边界、Engine 注入和 Rust 回退。桌面路由切到 Go，移动平台继续使用 Rust。

## Alternatives considered

让 Go 直接读取 `msime-pinyin.db` 会复制 Engine 的整词和单字拼音选择规则，也会让 Go 承担数据库打开边界，因此没有采用。把拼音查询拆成逐字 ABI 会让导入行的整词优先规则落回 Go，单一批量 ABI 更接近原 host-api 行为。

## Consequences

Engine 保持主词库读取的唯一所有者，Go 不直接打开数据库。ABI 次版本升到 1.12，旧库通过 `UNSUPPORTED` 回退 Rust。只读预览不写个人词库，结果仍使用原有 `{entries:[...]}` 形状。

## Verification

- `go test ./core/engine ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test ./...` in `crates/engine-capi/go`
- `MSIME_ENGINE_LIB=target/debug/libmsime_engine_capi.dylib go test ./...` in `crates/engine-capi/go`
- `rbuild --pull target/debug/libmsime_engine_capi.dylib -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi`
- `rbuild cargo test -p msime-engine-capi --lib`，43 项通过
- `cargo fmt --all -- --check`
- `git diff --check`

本篇的桌面 Engine fallback 事实由[桌面 Engine 查询移除 Rust 回退](2026-11-21-engine-query-fallback-removal.md)取代，Engine ABI 和数据所有权决定仍然有效。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 汉字词条预览入口迁移](2026-12-03-ios-dictionary-hans-go-route.md)。
