# Agent Note: 词库同步配置空间标识迁到 Go

Status: implemented

## Problem

同步身份检查、状态读取和缓存登记路径都重复计算 WebDAV 配置空间标识。重复实现会让 URL 规范化、用户名绑定和摘要前缀在后续迁移中分叉。

## Decision

`core/dictionary/sync.ConfigSpaceID` 统一按 `webdav\0`、规范化 URL、空字节和用户名的 SHA-256 前 16 字节生成空间标识。路由保留 URL 规范化和配置读取，只调用共享哈希规则。

## Alternatives considered

- **继续在路由里重复计算。** 现有逻辑能工作，但后续同步主流程还会复制同一配置绑定规则，因此没有采用。
- **把 URL 规范化也放进同步包。** URL 校验和配置字段属于服务入口边界，混入无网络规则包会扩大职责，因此没有采用。

## Consequences

不同同步状态路径共享同一空间标识实现，并有固定向量测试。配置校验、目录访问和密钥存储仍由服务层负责。
