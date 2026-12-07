# Agent Note: Go 接管 V 模式会话候选读取

Status: implemented

## Problem

算术和固定单位查询已经在 Go core 中具备独立实现，但真实输入会话的 `V` 模式仍由 Rust 查询候选。继续保留这条边界会让 Go 查询只能经 wire 方法使用，无法减少输入会话的 Rust 查询依赖。

## Decision

在 `core/input` 增加 `expressionSession` 包装器，并在两个输入注册表工厂中接入。包装器在真实派发前复用 `local_modes.expression` 与 `shift_letter_entry` 处理首个 `Shift+V`，连续大写和五笔方案继续交还底层。候选读取只在视图仍处于 `LocalModeExpression`、代次匹配且行号落在当前候选计数内时，从 `InputView.EditingText` 去掉不可编辑的 `V` 前缀，先查询 `units`，再查询 `expression`，将结果映射为 `SourceGenerated` 的单行候选。查询没有结果、代次过期、行号超出结果范围或视图读取失败时继续调用底层会话。

当 Go 查询结果数量与当前视图的候选计数相同时，`CandidatesJSON` 也按同一顺序投影 Go 生成的行，并保留请求的范围、会话代次、座位索引和高亮行。数量不一致时继续委托底层会话，避免遗漏引擎加入的兜底、插件或其它扩展行。单行 ABI 仍由同一查询路径提供。

## Alternatives considered

无条件在 `CandidatesJSON` 上重新生成完整候选 JSON 会覆盖引擎加入的兜底、插件或其它扩展行，并可能丢失会话代次和扩展字段，因此不采用。只有查询结果数量与视图一致时才投影，其他情况保留底层快照。

只迁移 wire 查询而不接入真实会话改动更小，但输入会话仍会为相同的无状态规则进入 Rust 查询分发器，入口开关也仍由 Rust 判断，因此不满足这一迁移切片的边界目标。

## Consequences

Go 现在能为真实 `V` 模式会话提供入口门禁、算术和单位候选及其完整候选快照，Rust 继续拥有输入状态机、候选代次、选择和提交。日期时间仍由底层查询处理，查询结果与旧会话不一致时通过数量检查和底层回退保持可用。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
