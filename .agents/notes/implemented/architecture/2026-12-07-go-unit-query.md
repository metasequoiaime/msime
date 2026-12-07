# Agent Note: Go 接管固定单位换算查询

Status: implemented

## Problem

`V` 模式的固定单位表和温度换算仍由 Rust `crates/engine/src/local/units.rs` 执行。算术查询已经进入 Go，但单位输入仍会把无状态候选查询带回 Rust。

## Decision

新增 `core/input/units`，用固定的 Go 单位表迁移质量、长度、面积、体积和摄氏/华氏/开尔文换算。保留单位别名、最长源单位拆分、`to` 和撇号分隔、源目标同量纲校验、16 字节数值上限、目标列表顺序、结果上限和温度偏移规则。`msime-core` 增加 `input_units_query` wire 方法，返回 Generated 候选。

单位倍率在编译期固定于 Go 表中，不再依赖 `rink-core`。输入会话的 `V` 模式入口、单位字母接收和候选代次仍由底层引擎维护。

## Alternatives considered

继续在 Go 中调用 Rust 的 `rink-core` 可以减少表格迁移，但会让这条纯规则继续依赖 Rust 和第三方运行时，因此不采用。

一次迁移表达式、日期、单位和会话状态可以减少更多 Rust，但会把时钟、单位表和候选生命周期混在一个切片里，因此不采用。

## Consequences

Go core 可以独立处理固定单位和温度查询，包含隐式目标列表及显式等式候选。单位换算不再创建 Rust `rink-core` 上下文，依赖边界更小。真实输入会话、日期和单位接收状态仍需后续接线，未运行 Rust/native 构建、真实动态库或设备验收。
