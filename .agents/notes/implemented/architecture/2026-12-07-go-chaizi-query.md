# Agent Note: Go 接管全拼拆字查询

Status: implemented

## Problem

`C` 本地模式的拆字表查询仍由 Rust `crates/engine/src/local/chaizi.rs` 执行。两张固定 TSV 表已经是纯数据算法，Go core 缺少对应的查询和繁体去重边界。

## Decision

新增 `core/input/chaizi`，内嵌 `chaizi.tsv` 和 `chaizi_chars.tsv`，迁移全拼查询的精确命中、两部件前缀补全、撇号分隔校验、名次排序、36 行上限、Generated 权重、命中键回传以及繁体输出去重。`msime-core` 增加 `input_chaizi_query` wire 方法。

本切片只接管全拼无状态表查询。双拼到全拼的方案转换、输入会话的 `C` 模式接收和候选代次仍由底层引擎维护，避免复制方案配置和会话状态。

## Alternatives considered

继续让 Go 调用 Rust 查询可以避免复制约 600 KiB 的固定表，但会保留纯 Go 可验证的表查询依赖，因此不采用。

一次迁移双拼转换和真实会话可以减少更多 Rust，但需要同步双拼 profile、传统输出配置和候选生命周期，超出这条固定表切片。

## Consequences

Go core 可以独立完成全拼拆字查询和繁体去重，固定表在编译期内嵌，不读文件、不读词库和不访问网络。数据来源和许可证说明随仓库保留。双拼与真实 `C` 会话仍需后续接线，未运行 Rust/native 构建、真实动态库或设备验收。
