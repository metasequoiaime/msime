# Agent Note: 迁移词库同步日志编码和 AAD

Status: implemented

## Problem

Go 已有事件和检查点头部读取规则，但没有 Rust 兼容的 AAD 生成和确定字段顺序的写入入口，无法安全接远端解密与发布。

## Decision

增加事件和检查点 AAD、严格头部校验以及基于 `sjson` 的编码结构，字段顺序与 Rust 序列化顺序一致。

## Alternatives considered

- **让调用方自行拼接 AAD 或使用标准 `encoding/json` 写文件。** 容易出现字段顺序或认证数据不一致，因此没有采用。

## Consequences

远端事件和检查点的读取、解密、写入现在有统一的协议编码入口。
