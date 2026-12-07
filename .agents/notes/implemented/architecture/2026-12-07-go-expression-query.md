# Agent Note: Go 接管算术表达式查询规则

Status: implemented

## Problem

`V` 本地模式中不依赖词库的算术表达式和中文数字格式化仍由 Rust `crates/engine/src/local/expression.rs` 执行。Go core 需要一条可独立验证的数字查询边界，才能继续减少桌面查询对 Rust dispatcher 的依赖。

## Decision

新增 `core/input/expression`，迁移数字格式化、中文小写和大写数字、金额大写、十五位有效数字舍入、算术运算优先级、有限值校验以及幂运算歧义守卫。`msime-core` 增加 `input_expression_query` wire 方法，返回 Generated 候选及降序权重。

本切片只接管无状态算术和纯数字查询。日期格式、单位换算和输入会话的 `V` 模式入口仍由底层引擎维护，后续分别迁移。

## Alternatives considered

直接引入与 Rust 相同的第三方表达式库可以减少解析代码，但会增加 Go 依赖并引入不同的优先级和错误行为，因此不采用。

一次迁移日期、单位和会话状态可以移除更多 Rust 代码，但缺少共享时钟、单位表和候选代次接缝，超出这条无状态查询切片。

## Consequences

Go core 可以独立计算算术表达式并生成中文数字、金额和等式候选，覆盖括号、优先级、余数、幂运算、有限值和争议幂表达式。日期、单位和真实 `V` 会话行为仍需后续切片。未运行 Rust/native 构建、真实动态库或设备验收。
