# Agent Note: 词库同步拒绝设备迁到 Go

Status: implemented

## Problem

密钥环远端读取已经由 Go 接管，但 `reject` 仍调用 Rust。拒绝设备只需要在当前 epoch 追加 `reject` 事件，继续走 Rust 会让设备写操作和刚迁移的 Go 事件链分成两套实现。

## Decision

Go 在 `dictionary-sync.lock` 内读取最新密钥环 ledger，确认目标设备存在，生成带当前序号、前驱哈希、随机 nonce 和 Unix 时间的 `reject` 事件，并使用 WebDAV 的独占创建抢占下一个事件编号。抢占失败时重新读取 ledger，最多重试六轮。成功后立即应用事件并原子写回本机缓存，设备结果继续复用 Go 投影。

缺少有效本机密钥串、网络依赖或远端日志时保持 Rust 回退。目标设备不存在时直接返回 `not_found`，不生成本地缓存或删除其他设备。

## Alternatives considered

- **先调用 `devices` 再由 Rust 发送拒绝请求。** 这样仍让 Rust 持有事件写入和缓存更新，无法验证 Go 的独占事件路径，因此没有采用。
- **在本机缓存中删除设备后再异步上传。** 会让设备列表先于远端事实变化，进程中断会留下错误的批准状态，因此没有采用。

## Consequences

待批准设备的拒绝操作已经由 Go 完成，并沿用 WebDAV 日志的并发序号竞争。批准、移除、重置和首次身份登记仍保留 Rust，之后迁移这些操作时应复用同一份远端 ledger 读取、事件创建和缓存写回逻辑。
