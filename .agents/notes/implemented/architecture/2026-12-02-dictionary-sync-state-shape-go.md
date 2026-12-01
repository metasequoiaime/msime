# Agent Note: 词库同步状态结构规则迁到 Go

Status: implemented

## Problem

同步状态文件的嵌套字段存在性和密钥索引长度校验仍写在服务路由中。后续 Go 同步状态读写若复用不同的结构检查，会在可选的 ledger、sealed、guard 字段上出现不一致。

## Decision

`core/dictionary/sync.ValidStateShape` 持有根状态、ledger/replica、sealed、guard 和密钥索引的结构规则。路由保留严格反序列化，并把解析出的可选字段状态与密钥索引传入共享校验。

## Alternatives considered

- **继续保留路由内联结构检查。** 当前代码可运行，但未来状态读写迁移会复制嵌套字段契约，因此没有采用。
- **把整个状态文件类型直接搬进共享包。** 会同时迁移文件存储、私有目录和状态投影，范围超过结构规则的独立切片，因此没有采用。

## Consequences

同步状态结构在 Go 包内有独立测试和单一实现。文件 I/O、严格业务字段反序列化和状态投影仍由服务路由负责，未扩大本片的迁移范围。
