# Agent Note: 迁移词库同步本地运行编排

Status: implemented

## Problem

Go 已分别实现首次加入、capture 和远端 apply，但完整同步还没有一个能按 Rust 顺序复用这些步骤的本地运行入口。

## Decision

增加 `RunLocal`，统一读取本机词库、恢复删除保护、首次加入或 capture，再执行远端改动 apply。忙状态作为 deferred 返回，其他错误交给调用方处理。

## Alternatives considered

- **让宿主自己拼接这些步骤。** 会让状态转移顺序和错误处理在各宿主重复，因此没有采用。

## Consequences

完整网络 run 可以把 `RunLocal` 放在拉取前后复用，保证本机词库和同步状态的处理顺序一致。
