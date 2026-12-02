# Agent Note: 词库同步 remove/reset 路由迁到 Go

Status: implemented

## Problem

Go 已具备密钥环换钥、远端 seal/新 epoch 检查点和本机状态换 key，但 `remove/reset` 仍整体进入 Rust，设备换钥和词库重写无法复用这些迁移结果。

## Decision

在同一 `dictionary-sync.lock` 下，Go 读取状态和密钥串，执行 keyring rotate，向词库日志追加 seal 并写入新密钥检查点，更新状态文件、密钥串和 WebDAV 缓存。释放锁后再调用已有 Go 网络轮次，以返回与 Rust 相同形状的 `devices` 和 `run`。缺少 Engine、身份、配置或远端能力时保留 Rust 回退。

`remove` 将目标设备加入 revoke 和本地 replica 的 retire，`reset` 只换钥不撤销指定设备。写回失败返回存储错误，不伪造成功结果。

## Alternatives considered

- **只换密钥环，不重写词库检查点。** 词库 ledger 仍引用旧 key id，下一次同步无法读取新 epoch，因此没有采用。
- **在锁内直接调用已有 Go 网络轮次。** 网络轮次会再次获取同一把锁，造成自锁等待，因此先完成状态写回并释放锁，再按正常入口执行 run。

## Consequences

`remove/reset` 的默认 Go 路径已串起密钥环、远端日志、本机状态和后续网络轮次。设备身份首次登记、无法取得 Engine 或任一中间步骤失败时仍保留 Rust 回退，后续可再收窄回退边界。
