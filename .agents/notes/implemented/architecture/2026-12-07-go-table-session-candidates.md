# Agent Note: Go 接管 C/S 模式会话候选读取

Status: implemented

## Problem

拆字反查和符号模式的固定表查询已经在 Go core 中具备独立实现，但真实输入会话的 `C`、`S` 模式仍由 Rust 查询。输入会话读取因此继续依赖 Rust 的本地模式查询分发器。

## Decision

在 `core/input` 增加 `tableSession` 包装器，并在两个输入注册表工厂中接入。`C` 模式在全拼和五笔方案下调用 Go 拆字表，双拼继续委托底层以保留其自定义双拼转全拼规则。`S` 模式调用 Go 符号分组、名称和 LaTeX 表。包装器也在宿主会话交给底层前复用 `local_modes.date_time`、`quick_phrase`、`symbol`、显式 `chaizi` 和 `shift_letter_entry` 的 `Shift+T/K/S/C` 门禁。包装器只在代次匹配、行号有效且视图编辑串带有对应入口标记时生成单行候选，繁体输出沿用 host 文档中的 `traditional_chinese_output`。

当 Go 固定表查询结果数量与当前视图候选计数相同时，`CandidatesJSON` 也按同一顺序投影完整候选范围，并保留代次、座位索引、代码和高亮行。数量不一致时继续委托底层，避免遗漏引擎扩展行。候选代次、输入状态机、选择和提交继续委托底层会话。`Reload` 成功后同步 Go 侧的繁体输出偏好。

## Alternatives considered

在 Go 中复制双拼自定义表转换，以便 C 模式所有方案都走 Go，可以减少更多 Rust 查询，但会复制复杂的方案校验和转码边界，因此保留双拼委托。

无条件重建完整候选 JSON 会复制快照协议并可能遗漏引擎扩展行，因此不采用。只有查询结果数量与视图一致时才投影，其他情况保留底层快照。入口门禁只在 Go 能准确读取开关和视图边界时接管，候选状态仍由底层维护。

## Consequences

Go 现在能为真实 C/S 模式会话提供固定表候选及其完整候选快照，并在 T/K/S 模式入口前执行 Go 门禁。双拼 C 模式和所有模式的输入状态、实际模式切换仍由 Rust 维护。繁体输出偏好在会话创建和偏好重载后都同步到 Go 查询 owner。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
