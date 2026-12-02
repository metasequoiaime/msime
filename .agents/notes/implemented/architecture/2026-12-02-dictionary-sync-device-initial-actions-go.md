# Agent Note: 词库同步设备操作首次身份准备迁到 Go

Status: implemented

## Problem

`dictionary_sync.approve` 和 `dictionary_sync.reject` 在默认允许创建身份、但本机还没有密钥串时仍由 Rust 生成身份并继续设备操作。这样设备动作的首次身份副作用绕过了已经迁到 Go 的 keyring 初始化。

## Decision

两个设备操作在有效配置下先检查本机身份。允许创建身份时复用 Go 的首次 keyring 初始化原语，持有同步锁写入密钥串和缓存，再继续原有 Go 远端操作。`create_identity:false` 仍返回 `clipboard_identity_missing`，网络或存储依赖缺失由 Go 返回稳定错误。

## Alternatives considered

- **保留设备操作的 Rust 首次身份回退。** 这会让 `devices`、`run`、`approve` 和 `reject` 生成不同的本机身份流程，可能重复登记设备，因此没有采用。
- **只迁移 `approve`，让 `reject` 继续使用无身份 Rust 快路径。** 两个动作都可能收到同一份密钥串和缓存变化，分裂 owner 会保留并发与错误码差异，因此没有采用。

## Consequences

允许创建身份的设备批准和拒绝现在由 Go 统一准备本机身份，随后复用已迁移的密钥环远端实现。只用已有身份的调用方不会生成新密钥，仍保持身份缺失保护。
