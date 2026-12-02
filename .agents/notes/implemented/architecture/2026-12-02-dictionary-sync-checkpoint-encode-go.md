# Agent Note: 词库同步检查点编码迁到 Go

Status: implemented

## Problem

换钥后必须在新 epoch 写入用新 `DataKey` 加密的检查点。Go 已能解析和合并 `Replica`，但没有生成 Rust 兼容的 `writers/devices/entries` 紧凑明文和检查点盒子。

## Decision

Go 按 Rust 的确定性顺序编码设备、词条写入者索引和记录元组，使用检查点 AAD 与新数据密钥加密，输出完整 `CheckpointBox`。编码前校验词条、HLC、头哈希、lineage 和 key id，避免把无法被其他客户端读取的检查点写入 WebDAV。

## Alternatives considered

- **直接序列化 Go `Replica`。** 字段结构、设备索引和集合顺序与 Rust 格式不同，其他版本无法读取，因此没有采用。
- **继续让 Rust 生成检查点。** 会让换钥路由依赖 Rust 核心，无法完成同步轮次的 Go 接管，因此没有采用。

## Consequences

Go 现在具备跨语言检查点写入的独立基础，并有解密回读测试。封口事件、新 epoch 目录、远端独占写入和状态文件换钥仍是后续切片。
