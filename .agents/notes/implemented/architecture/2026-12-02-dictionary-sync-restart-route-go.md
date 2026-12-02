# Agent Note: 词库同步 restart 路由迁到 Go

Status: implemented

## Problem

Go 已具备无密钥链定位、Replica 检查点编码和状态换 key，但 `restart` 仍整体回退 Rust，无法在本机只剩新密钥时按本机词库重建共享状态。

## Decision

Go 路由要求已有批准身份、有效状态、Engine 和 WebDAV。它读取本机同步词库，沿旧 epoch 推进到 seal，按确定顺序重建本机 Replica，生成新 lineage，用当前密钥写入新 epoch 检查点，再原子更新状态文件并返回状态投影。缺少这些条件或中间远端操作失败时保留 Rust 回退。

## Alternatives considered

- **把 restart 当作普通 remove/reset 换钥。** restart 需要跳过无法解密的旧 ops，并以本机词库重建 Replica，普通换钥会错误保留旧共享状态，因此没有采用。
- **只清空本机状态后重新加入。** 会失去远端链头回退校验，也不能保证其他设备在新 lineage 上正确合并，因此没有采用。

## Consequences

`restart` 已接入 Go 默认路由，并复用无密钥链定位和检查点写入。首次身份登记、无法读取本机词库或远端日志异常时仍保持 Rust 回退。
