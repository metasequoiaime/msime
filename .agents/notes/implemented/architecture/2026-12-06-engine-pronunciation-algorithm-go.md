# Agent Note: 读音查询算法迁到 Go

Status: implemented

## Problem

ABI 1.8 的读音查询同时负责资源旁数据库的读取、英文释义行拆词、目标语言首项清洗、大小写回查和结果编排。Go 已经拥有读音请求路由，但 Rust 仍承担完整的请求业务，native engine 的迁移边界无法继续收窄。

## Decision

ABI 1.27 增加 `msime_engine_pronunciation_lookup`。Engine 只读取并校验英文及六种目标语言的读音数据库，按 Go 交付的语言和去重词项返回读音数组。Go `engine-go` 完成请求边界、英文词项清洗、介词和冠词去除、目标语言释义首项清洗、大小写回查、英文多词组合和最终响应编排。ABI 1.26 及更早库继续走完整的 ABI 1.8 函数。

Go 不直接打开读音 SQLite，也不复制 Engine 的版本、`kind`、无符号链接和数据库错误规则。缺失或不可读的单张读音表保持当前行为，相关结果为空而不让其它语言的结果消失。

## Alternatives considered

- **让 Go 直接读取读音 SQLite。** 这样可以少一个 ABI 函数，但会复制资源版本、表名、文件安全和错误映射规则，破坏 Engine 的唯一数据库 owner，因此没有采用。
- **只迁移英文读音。** 同一请求按语言拆成两个 owner 会改变缺表和返回顺序语义，因此没有采用。
- **继续让 Rust 返回完整结果。** 这无法迁移读音解析和结果编排，Go 仍只是 ABI 薄包装，因此没有采用。

## Consequences

Go 现在拥有读音请求的解析与结果规则，Engine 保留唯一资源读取 owner。ABI 次版本增加一个只读冷路径函数，旧库继续兼容。后续修改读音清洗规则时必须同时检查 Go 算法测试、Engine 数据库查询测试和旧 ABI 回退测试。

验证覆盖 Go 全量测试、Go `vet`、Go `race`、真实动态库和静态 cgo 的读音测试、Rust `cargo check`、Rust C API 单测、头文件生成差异和 `git diff --check`。真实设备和带完整资源包的宿主验收仍由平台 CI 覆盖。
