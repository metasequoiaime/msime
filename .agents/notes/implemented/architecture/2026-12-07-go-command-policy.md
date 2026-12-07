# Agent Note: Go 接管斜杠指令规则

Status: implemented

## Problem

`/` 指令模式的翻译触发、撇号分词和插件参数校验仍由 Rust `crates/engine/src/local/command.rs` 持有。Go 输入会话无法复用这些无状态决定，桌面宿主继续依赖 Rust 规则。

## Decision

新增 `core/input/command`，迁移翻译触发词优先级、单词分隔、插件参数、extended 参数符号、插件触发词冲突过滤和插件来源解析。`msime-core` 通过 `input_command_*` wire 方法公开这些规则。插件和宿主指令表由调用方传入，Go 不读取文件、不执行模板、不连接网络。

完整日期时间查询、候选排序、模板展开和命令状态机仍由现有输入引擎维护。这个切片只迁移可以独立验证的输入边界，避免复制时间库和候选状态。

## Alternatives considered

直接在 Go 中重写 `/` 模式的候选查询和模板展开可以减少更多 Rust 调用，但会复制时间格式、农历和宿主指令表候选语义，因此不在本切片采用。

继续让 Go core 通过 Rust 请求这些规则可以少加 wire 方法，但会让 Go 输入边界继续依赖 Rust，后续无法独立替换指令状态机，因此不采用。

## Consequences

Go core 已拥有可被桌面宿主调用的斜杠指令边界规则。Rust 仍负责日期时间、模板、候选和 `/` 会话状态。Go 单测和 wire 测试覆盖翻译触发、分词、插件冲突和参数边界。未运行真实动态库、Linux 编辑器或设备验收。
