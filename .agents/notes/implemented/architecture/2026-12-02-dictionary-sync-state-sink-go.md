# Agent Note: 迁移词库同步状态原子文件 sink

Status: implemented

## Problem

Go 状态编码已经完成，但服务层还没有使用仓库统一的私有目录、0600 文件和暂存替换规则写入 `dictionary-sync-state`。

## Decision

增加 `WriteStoredState` 和 `ReadStoredState`，通过 `core/base/storage` 创建目录、打开私有文件、原子替换和有界读取，并统一状态外壳编码。

## Alternatives considered

- **直接调用 `os.WriteFile`。** 无法保证 Rust 同样的权限、符号链接防护和原子替换，因此没有采用。

## Consequences

后续 Go `StateSink` 可以直接复用这一入口接入服务层同步运行，不需要重新实现文件安全边界。
