# Agent Note: 世界时钟城市目录入口迁到 Go

Status: implemented

## Problem

`world_clock` 的 `catalog` 操作只读取编译期固定的 `zone.tab` 和一个北京补充城市，却仍经 Rust 核心返回。`snapshot` 的时区数据库和太阳事件算法仍然需要 Rust 的精确实现。持久化动作后来由[世界时钟持久化迁移笔记](../architecture/2026-11-20-world-clock-storage-go-route.md)单独接管。

## Decision

Go 内嵌同一份 `zone.tab`，按 Rust 的坐标解析规则构造城市目录，并处理 `city:beijing` 补充项。`catalog` 和城市持久化动作由 Go 回答，`snapshot` 和未知动作继续通过 `Deps.Rust` 回退。路由覆盖 macOS、Linux、Windows、Android，逐方法 `MSIME_CORE_ROUTE=world_clock=rust` 回退保留。

## Alternatives considered

把 snapshot 和存储操作一起迁移会复制 Jiff 的固定时区数据库和 sunrise 的太阳事件计算，容易改变跨时区边界行为。先迁移 catalog，再单独迁移使用共享存储契约的持久化动作，保留 snapshot 的算法边界。

## Consequences

城市目录和文件状态不再为 Go 路由跨核心调用，时间快照仍由 Rust 持有。`zone.tab` 作为 Go 资源副本随代码发布，后续更新目录时必须同步 Rust 和 Go 两份来源。

## Verification

- `go test ./core/...`
- `go test -race ./core/svc ./core/router`
- `go vet ./core/theme/... ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `pnpm run verify-notes`
- `git diff --check`


## 移动端路由扩展

本切片把 `world_clock` 默认 Go 路由扩展到 iOS 与 HarmonyOS，继续复用内嵌时区表、快照算法、目录锁和私有存储边界，显式 Rust 回退保持不变。移动交叉目标和真机验收未在本机启动。
