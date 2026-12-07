# Agent Note: Go 接管 C/S 模式会话候选读取

Status: implemented

## Problem

拆字反查和符号模式的固定表查询已经在 Go core 中具备独立实现，但真实输入会话的 `C`、`S` 模式仍由 Rust 查询。输入会话读取因此继续依赖 Rust 的本地模式查询分发器。

## Decision

在 `core/input` 增加 `tableSession` 包装器，并在两个输入注册表工厂中接入。`C` 模式在全拼和五笔方案下调用 Go 拆字表，双拼继续委托底层以保留其自定义双拼转全拼规则。`S` 模式调用 Go 符号分组、名称和 LaTeX 表。包装器只在代次匹配、行号有效且视图编辑串带有对应入口标记时生成单行候选，繁体输出沿用 host 文档中的 `traditional_chinese_output`。

完整候选 JSON、候选代次、输入状态机、选择和提交继续委托底层会话。`Reload` 成功后同步 Go 侧的繁体输出偏好。单行 ABI 不能重建完整快照和扩展字段，因此 Go 只接管固定表的行读取。

## Alternatives considered

在 Go 中复制双拼自定义表转换，以便 C 模式所有方案都走 Go，可以减少更多 Rust 查询，但会复制复杂的方案校验和转码边界，因此保留双拼委托。

重建完整候选 JSON 可以覆盖更多读取入口，但会复制快照协议和底层会话状态，因此不采用。

## Consequences

Go 现在能为真实 C/S 模式会话提供固定表候选，双拼 C 模式和所有模式的输入状态仍由 Rust 维护。繁体输出偏好在会话创建和偏好重载后都同步到 Go 查询 owner。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
