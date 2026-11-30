# Agent Note: 移除 Engine 快照激活 Rust 门面

Status: implemented

## Problem

桌面 NSGo 已经通过 Host API 的 `snapshot_prepare`、`snapshot_activate` 和 `snapshot_discard` 完成快照准备与目录换入。Engine 侧仍保留一套 `msime_engine_snapshot_activate` ABI、学习数据投影、目录发布回调和桌面 Go 暂存适配，生产调用方没有使用这套 Engine 激活路径，导致快照流程维护两套 Rust 门面。

## Decision

桌面快照处理器直接使用 Host API 的准备、激活和丢弃入口，并由 Host API 的快照模块持有学习数据投影、粤语词保留、学习合并和目录事务。删除 Engine 的 `snapshot` 与 `snapshot_activation` 模块、`msime_engine_snapshot_activate` 的 C ABI 及 Go binding，同时删除桌面 NSGo 侧旧的 Engine 暂存、发布回调和版本探针适配。Engine 的 `msime_engine_snapshot_stage` ABI 保留给仍有调用方的词库暂存能力。

当前迁移线中的 Engine ABI 1.22 激活函数没有生产调用方，也没有进入稳定发布包，因此 ABI 次版本恢复为 1.21。Host API 的原生宿主入口和移动端路径继续保留。

## Alternatives considered

- **继续保留 Engine 激活 ABI，桌面只切换默认实现。** 会继续维护两套学习合并和目录发布语义，且没有调用方需要这层 Engine 门面，因此不采用。
- **连 Host API 的快照实现一起删除。** 移动宿主和原生 Host API 仍通过这些入口处理快照，删除会越过现有宿主边界，因此不采用。
- **把激活目录事务再复制一份到 Go。** Host API 已经持有经过验证的目录句柄、租约和回滚逻辑，复制会产生第二套文件交换实现，因此不采用。

## Consequences

Rust 引擎删除约 538 行快照门面与激活实现，桌面 Go 删除旧 Engine 暂存和发布适配。快照学习和目录换入仍由共享 Host API Rust 实现，移动与原生宿主的 C ABI 不变。Engine C ABI 不再暴露快照激活函数，剩余快照暂存 ABI 继续保留。

## Verification

运行 `cargo check -p msime-engine-capi -p msime-host-api`、Host API 快照单测、`GOTOOLCHAIN=go1.27.4 go test ./apps/settings-nsgo/internal/rust -count=1`、Go 快照相关测试、`pnpm run verify-notes` 和 `git diff --check`。检查生产源码中不再存在 `SnapshotActivate`、`msime_engine_snapshot_activate` 或 Engine 快照激活模块调用。
