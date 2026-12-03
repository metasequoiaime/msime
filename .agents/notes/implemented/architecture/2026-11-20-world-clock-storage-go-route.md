# Agent Note: 世界时钟持久化动作迁到 Go

Status: implemented

## Problem

`world_clock` 的城市目录已经由 Go 处理，但实际请求使用的 `load`、`add` 和 `remove` 仍然全部转到 Rust。这样每次设置城市都跨核心调用，Go 路由没有覆盖世界时钟的文件状态。此前的[世界时钟目录入口迁移笔记](../feature/2026-11-19-world-clock-catalog-go-route.md)把持久化留在 Rust，以避免复制时区和太阳事件算法。

## Decision

Go 只接管 `world_clock` 的持久化动作。请求仍使用 Rust 的 `{directory, action}` 形状，Go 在 `WorldClock.json.lock` 下读取和校验 `WorldClock.json`，按固定城市目录验证城市 id，支持幂等添加和删除、32 个城市上限、损坏文档错误和原子替换写入。`snapshot` 及未知动作继续转发 Rust，因此固定时区数据库和太阳事件算法仍由原实现提供。旧笔记的目录范围保持不变，本篇接管其中的存储子范围。

## Alternatives considered

- 把 `snapshot` 也迁到 Go。这样可以消除这个方法的 Rust 回退，但需要复制 Jiff 的内嵌时区数据库和 sunrise 的日期变更线规则，当前没有零差异证据。
- 继续把所有非 `catalog` 操作转发 Rust。实现风险最低，但 Go 仍无法持有世界时钟状态，设置操作继续跨核心调用。
- 直接用路径 API 读写 `WorldClock.json`。目录锁、符号链接拒绝和临时文件发布都与 Rust 的共享存储契约不同，无法安全地与旧核心并行使用。

## Consequences

- 城市列表的增删和读取现在使用 Go 的共享锁与私有存储实现，文件格式和错误码保持 Rust 契约。
- 时间快照仍由 Rust 计算，Go 与 Rust 继续共享同一份城市目录。
- 迁移边界仍按动作分流，后续若迁移快照必须单独验证时区和太阳事件结果。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`


## 移动端路由扩展

本切片把 `world_clock` 默认 Go 路由扩展到 iOS 与 HarmonyOS，继续复用内嵌时区表、快照算法、目录锁和私有存储边界，显式 Rust 回退保持不变。移动交叉目标和真机验收未在本机启动。
