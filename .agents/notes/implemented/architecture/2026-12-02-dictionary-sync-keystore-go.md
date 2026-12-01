# Agent Note: 将同步密钥串文件解析迁到 Go

Status: implemented

## Problem

服务层仍直接定义和解析词库同步的密钥串包装文件，Go 同步包已有密钥串校验却没有统一文件边界。

## Decision

增加 `StoredKeystore` 与 `ParseStoredKeystore`，统一 8192 字节上限、空间匹配、拒绝未知字段和密钥串校验。服务层的缺失身份与本地身份读取改用该入口。

## Alternatives considered

- **继续在路由中维护一份包装结构。** 会让设备操作和完整 run 接入时重复解析，因此没有采用。

## Consequences

密钥串文件的本地解析已有 Go 同步包单一入口，服务层只负责安全文件读取和配置空间计算。
