# Agent Note: 资源包删除入口迁到 Go

Status: implemented

## Problem

`resource_pack_remove` 删除已发布资源包目录，要求状态根路径安全、目标目录真实且带普通 `msime-model.json`，并返回是否删除。未知锁格式和运行库包还包含 Rust 专有的任务登记或映射行为。

## Decision

Go 在 macOS、Linux、Windows 和 Android 默认接管直接 `ResourceSet` 锁格式包的删除，复用 `core/resources.ResourcePackSet` 和 `core/base/storage` 的符号链接安全目录删除。未知或归档格式交给 Rust handler，逐方法 Rust 回退仍可用。

## Alternatives considered

一次迁移所有资源包删除会把归档运行库映射、语法模型缓存驱逐和 Rust 的任务登记一起复制到 Go。先迁移直接锁格式可以复用已验证的资源包目录边界。

## Consequences

直接锁格式包的删除入口进入 Go。扩展资源包清单时必须同时扩展 Go 的锁映射和删除路由测试，归档包仍由 Rust 负责。

## Verification

- `go generate ./core/router`
- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由编译
- `pnpm run verify-notes`
- `git diff --check`
