# Agent Note: 词库同步换钥与重启错误收敛到 Go

Status: implemented

## Problem

`dictionary_sync` 的 `remove`、`reset` 和 `restart` 已经具备 Go 状态与 WebDAV 编排，但缺少网络、Engine 或依赖对象时仍把有效身份请求交给 Rust。这样换钥与重建状态的不可用错误边界会随宿主实现变化。

## Decision

同步配置和本机密钥串有效时，`remove`、`reset` 与 `restart` 在 Go 入口先检查必要的网络和个人词库 Engine 依赖。依赖缺失直接返回 `dictionary_sync_unavailable`，不启动 Rust。无效配置和缺少身份仍保留统一边界的既有处理，显式 Rust 回退不受影响。

## Alternatives considered

- **依赖缺失时继续回退 Rust。** 这会让同一个状态迁移操作在不同宿主里出现不同 owner，也可能在 Go 已写入远端后由 Rust重复执行，因此没有采用。
- **在 Go 中为缺失 Engine 建立临时词库实现。** 换钥和重启必须读取真实个人词库并持有维护租约，临时实现会绕过 Engine 的数据所有权，因此没有采用。

## Consequences

有效身份的换钥和重启动作在依赖不完整时返回稳定的 Go 错误，不再隐式进入 Rust。依赖完整时继续使用已有 Go 远端轮次、状态写回和本地重建流程。
