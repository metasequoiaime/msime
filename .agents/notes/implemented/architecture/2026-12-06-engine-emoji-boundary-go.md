# Agent Note: 表情目录请求边界迁到 Go

Status: implemented

## Problem

表情、颜文字和符号目录的 Go 路由仍把所有请求交给 Rust。请求大小、资源路径、插件符号组拒绝和父分组条件属于边界规则，但资源 SQLite 的过滤、游标、分页和去重必须由 Engine 统一拥有。

## Decision

Go `engine-go` 先处理安全的请求边界，并对 `list_plugin_symbol_groups` 返回稳定的 `UNSUPPORTED`。需要读取目录数据库的请求继续调用 ABI 1.6 的 Engine 函数。Go 不复制 SQLite 查询、游标推进、目录格式检查或去重算法。

## Alternatives considered

- **让 Go 完整复制目录查询。** 这会复制资源表结构、版本检查、游标和去重语义，破坏 Engine 的唯一资源 owner，因此没有采用。
- **继续把所有请求交给 Rust。** 这样 Go 无法拥有插件组拒绝等无数据库边界，错误请求仍会跨语言调用，因此没有采用。

## Consequences

无数据库的表情目录边界由 Go 负责，目录内容和分页仍由 Engine 负责。ABI 不变，旧库兼容。后续迁移目录业务时必须先验证 SQLite owner、游标和资源代次契约。

验证覆盖 Go 全量测试、`vet`、`race`、边界单测、笔记门禁和差异检查。真实目录资源和设备宿主验收仍由 Engine 与平台 CI 覆盖。
