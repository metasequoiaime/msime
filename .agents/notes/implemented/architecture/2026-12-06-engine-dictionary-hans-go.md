# Agent Note: 汉字导入拼音编排迁到 Go

Status: implemented

## Problem

汉字导入预览的 Rust ABI 同时负责输入文本过滤、逐行限制、主词库读音查询和导入条目 JSON。Go 已经拥有词库导入路由，但仍需把完整请求交给 Rust，无法继续收窄 native engine 业务边界。

## Decision

ABI 1.27 增加 `msime_engine_dictionary_hans_lookup`。Engine 只读取主词库并按词条顺序返回拼音数组。Go `engine-go` 负责文本行拆分、注释和空行过滤、汉字范围、行数与长度限制、拼音结果检查以及 `{entries}` JSON 组装。ABI 1.26 及更早库继续使用完整的 ABI 1.12 函数。

Go 不直接打开主词库，也不复制 Engine 的资源代次和只读布局规则。返回数组必须与输入词条一一对应，缺失拼音由 Go 映射为稳定失败。

## Alternatives considered

- **让 Go 直接读取主词库。** 这会复制拼音表、资源布局和文件安全规则，破坏 Engine 的唯一数据库 owner，因此没有采用。
- **只把文本校验迁到 Go。** 这样条目 JSON 和错误编排仍在 Rust，Go 仍无法拥有完整导入预览边界，因此没有采用。

## Consequences

汉字导入的无状态编排由 Go 拥有，Engine 只提供主词库查询。ABI 增加一个只读函数，旧库保持兼容。后续修改导入行限制或条目格式时必须同时检查 Go 编排测试和 Engine 查询契约。

验证覆盖 Go 全量测试、`vet`、`race`、Rust `cargo check`、Rust C API 单测、笔记门禁和差异检查。真实词库 golden 与设备宿主验收仍由平台 CI 覆盖。
