# Agent Note: 资源包未知 ID 不再隐式回退 Rust

Status: implemented

## Problem

`resource_pack_install`、`resource_pack_remove`、`resource_pack_adopt` 和 `resource_pack_verify` 用 `ResourcePackSet` 是否能表达锁格式来决定是否调用 Rust。真正未知的包 ID 因此也会进入 Rust handler，再由 Rust 返回相同的 `resource_pack_unknown` 错误。

## Decision

资源包入口先使用编译期资源包清单确认 ID 是否是已固定、可提供的包。未知 ID 直接由 Go 返回 `resource_pack_unknown`，不调用 Rust。已知但尚未迁移锁格式的语法模型、运行库和其他动态包仍沿用原有 Rust owner。`ResourcePackSet` 继续只表示 Go 能直接校验或导入的锁格式。

## Alternatives considered

继续把未知 ID 交给 Rust 可以保持分支最少，但会让无效输入绕过 Go 的请求边界并依赖另一个 dispatcher。把所有已知 Rust-owned 格式并入 `ResourcePackSet` 会误把语法模型快照或归档运行库当成普通锁格式，违反资源包迁移边界，因此只增加独立的 ID 清单判断。

## Consequences

无效资源包 ID 在 Go 入口稳定返回 `resource_pack_unknown`，不会创建目录、登记任务或触发 Rust。已知未迁移格式的网络、归档、语法模型和平台运行库行为保持不变。新增资源包时必须同时更新编译期清单和对应的 Go/Rust owner 测试。

## Verification

- 未知 ID 的四个入口均返回 `resource_pack_unknown` 且 Rust caller 调用次数为零
- 已知未迁移语法模型的四个入口仍调用 Rust
- `go test ./core/resources ./core/svc`
- `go test -race ./core/resources ./core/svc ./core/router/...`
- `go vet ./core/resources ./core/svc ./core/router/...`
- `pnpm run verify-notes`
- `git diff --check`
