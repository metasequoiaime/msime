# Agent Note: 命名词库未知操作不再回退 Rust

Status: implemented

## Problem

`dictionary_collections` 在 HostOptions 和 action JSON 都能解析时，未知 `operation` 仍把请求交给 Rust。Go 已持有命名词库集合的状态操作分派，未知操作没有可执行的 Rust 兼容能力，回退只会隐藏调用方和版本不匹配。

## Decision

合法请求结构中的空或未知操作由 Go 返回 `collections_invalid`，不调用 Rust。JSON 结构损坏、缺少请求成员或 HostOptions 无法解析的请求继续保留原 Rust 边界，导入中尚未迁移的格式也保持既有回退。

## Alternatives considered

- **继续把未知操作交给 Rust。** 可以让旧 dispatcher 决定错误码，但会让合法 JSON 绕过 Go owner，并掩盖客户端与当前协议版本不匹配，因此不采用。
- **删除所有 `dictionary_collections` 的 Rust fallback。** 结构兼容和部分导入能力仍由 Rust 持有，超出本片范围，因此不采用。

## Consequences

Go 对已解析请求的操作集合拥有明确边界，未知操作稳定返回 `collections_invalid`。旧请求形状和未迁移导入能力继续复用 Rust。

## Verification

覆盖未知操作不触发 Rust，并继续运行 `GOTOOLCHAIN=go1.27.4 go test ./core/svc -run '^TestDictionaryCollections' -count=1`、`pnpm run verify-notes` 和 `git diff --check`。
