# Agent Note: 词库同步未加入状态读取迁到 Go

Status: implemented

## Problem

词库同步已有 Go 的无状态和缺少身份短路，但状态文件已经存在、远端 `ledger` 和本机 `applied` 仍为空时，纯本地 `status` 查询仍回 Rust。这个阶段不需要 WebDAV、密钥串或 Engine。

## Decision

Go 只接管配置匹配、状态文件安全读取以及未加入状态的字段投影。它校验 WebDAV 归属的规范化地址和空间摘要，读取 `outbox`、删除保护、时钟偏移和调度错误字段。状态文件损坏、归属不匹配或已经建立 ledger/applied 时继续回 Rust，避免在本片复制合并协议和 pending apply 计算。

## Alternatives considered

- **直接把所有状态文件交给 Go。** 已加入状态的 `pending_apply` 和共享词条计数依赖 ledger 合并语义，部分解析会产生错误状态，因此没有采用。
- **所有已有状态继续回 Rust。** 会让未加入阶段的无网络查询继续依赖 Rust，未能收口已经明确的本地边界，因此没有采用。

## Consequences

首次登记失败或加入前的状态查询不再启动 Rust。已经进入远端同步流程的状态仍使用原实现，后续可继续按 ledger、密钥串和 Engine owner 分阶段迁移。
