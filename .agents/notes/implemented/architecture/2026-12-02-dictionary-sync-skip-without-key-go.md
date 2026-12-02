# Agent Note: 词库同步无密钥事件链推进迁到 Go

Status: implemented

## Problem

`restart` 发生在本机只有新密钥、无法解开旧 epoch 的场景。Rust 会读取每个事件的前驱哈希和 seal 位置，不解密 ops，Go 尚无对应入口。

## Decision

Go 顺序读取当前 epoch 的事件，只校验 `prev` 链头、文件序号和合法的当前 epoch seal。ops 内容即使使用未知密钥也只推进位置，遇到链断裂返回事件链错误，遇到 seal 返回最终序号和链头。

## Alternatives considered

- **把旧 epoch 当作不可读并直接从最新 checkpoint 开始。** 无法证明 checkpoint 没有被回退或删除，绕过链校验会恢复到错误状态，因此没有采用。
- **尝试用新密钥解密旧 ops。** 新密钥不可能解开旧 epoch，且会把“只定位位置”的 restart 逻辑错误地变成数据读取逻辑，因此没有采用。

## Consequences

Go 已具备 restart 所需的无密钥链定位能力，并覆盖封口和篡改链测试。按本机词库重建 Replica、生成新 lineage 和 restart 路由仍在后续切片完成。
