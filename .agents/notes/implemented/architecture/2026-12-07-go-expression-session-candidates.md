# Agent Note: Go 接管 V 模式会话候选读取

Status: implemented

## Problem

算术和固定单位查询已经在 Go core 中具备独立实现，但真实输入会话的 `V` 模式仍由 Rust 查询候选。继续保留这条边界会让 Go 查询只能经 wire 方法使用，无法减少输入会话的 Rust 查询依赖。

## Decision

在 `core/input` 增加 `expressionSession` 包装器，并在两个输入注册表工厂中接入。包装器只在视图仍处于 `LocalModeExpression`、代次匹配且行号落在当前候选计数内时，从 `InputView.EditingText` 去掉不可编辑的 `V` 前缀，先查询 `units`，再查询 `expression`，将结果映射为 `SourceGenerated` 的单行候选。查询没有结果、代次过期、行号超出结果范围或视图读取失败时继续调用底层会话。

`CandidatesJSON` 等完整快照接口继续委托底层会话。单行 ABI 不能从一个查询结果重建引擎拥有的候选快照、座位映射和扩展字段，因此包装器只接管 `Candidate`。

## Alternatives considered

在 `CandidatesJSON` 上重新生成完整候选 JSON 可以覆盖更多读取入口，但会复制引擎快照格式并可能丢失会话代次和扩展字段，因此不采用。

只迁移 wire 查询而不接入真实会话改动更小，但输入会话仍会为相同的无状态规则进入 Rust 查询分发器，因此不满足这一迁移切片的边界目标。

## Consequences

Go 现在能为真实 `V` 模式会话提供算术和单位候选，Rust 继续拥有输入状态机、候选代次、选择和提交。日期时间仍由底层查询处理，查询结果与旧会话不一致时通过行号和底层回退保持可用。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
