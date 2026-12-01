# Agent Note: 词库同步远端改动 apply 迁到 Go

Status: implemented

## Problem

Go 侧已经有 Engine 本地适配和 capture，但还没有把共享有效值转成本地写入批次。缺少这一层时，远端词条无法进入 Go 的本地应用流程。

## Decision

`PendingApply` 计算共享 Replica、outbox 和 applied 的差异，并生成稳定的 `dsync-` 请求编号。`ApplyRemote` 按 128 条分批调用 `LocalDictionary`，应用成功更新 applied，Engine 拒绝的词条按共享版本记入 `Unappliable`，忙错误返回 deferred。

## Alternatives considered

- **让 Engine 适配器直接比较共享状态。** 会把 LWW、批量和幂等规则耦合到平台层，因此没有采用。
- **一次性迁移完整 WebDAV run。** 还需要 state sink、密钥、事件拉取和压缩，先独立迁移本地 apply 状态转移。

## Consequences

Go 同步核心现在能够把远端有效词条批量应用到 Engine 本地适配器，后续完整 run 只需接入状态持久化和远端事件流程。
