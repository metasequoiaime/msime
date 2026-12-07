# Agent Note: Go 接管日期时间查询规则

Status: implemented

## Problem

`T` 模式和独立日期时间查询的格式规则、农历换算仍由 Rust `crates/engine/src/local/date_time.rs` 提供。Go core 已经接管 Unicode 这类无词库查询，但缺少日期、时间、星期、农历和相对日期的同一套规则。

## Decision

新增 `core/input/datetime`，迁移日期时间候选的格式顺序、权重、星期和生肖规则、公历日期运算、周数、相对日期以及 lunar-lite 1850 到 2150 的农历年表换算。农历年表保留原 MIT 来源和仓库已有的许可证说明。`msime-core` 增加 `input_datetime_query` wire 方法，按现有独立查询的 `keyword`、`date` 和 `limit` 字段校验并返回 Go 生成的候选。

本切片只迁移无状态查询 owner。输入会话的 `T` 模式入口、光标编辑、候选代次和提交仍由底层引擎维护，避免在没有完整候选快照接缝时复制状态机。

## Alternatives considered

直接把 `T` 模式会话接到 Go 可以更早移除 Rust 查询，但需要同时接管时钟注入、行内日期混排、日期菜单、候选选择和提交学习排除，当前 wire 会话没有足够的状态字段，因此不采用。

继续让 Go core 通过 Rust backend 查询可以避免携带农历年表，但会保留已经可以独立验证的 Go 算法边界，因此不采用。

## Consequences

Go core 可以在不加载 Rust dispatcher 的情况下完成日期时间查询，结果覆盖公历、时间、星期、农历、季度、天数、周数、生肖和相对日期。农历年表增加了约 301 个固定年记录，来源和许可证随仓库已有 notice 保留。真实动态库、输入会话和设备验收仍待后续切片。
