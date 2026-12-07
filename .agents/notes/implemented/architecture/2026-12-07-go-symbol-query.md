# Agent Note: Go 接管符号模式查询

Status: implemented

## Problem

`S` 符号模式的分组码、LaTeX 命令名和符号名称查询仍由 Rust 固定表实现。前面的 Go 迁移已经覆盖多个无状态本地模式，但符号表仍是独立的 Rust 查询边界。

## Decision

新增 `core/input/symbol`，内嵌分组码、LaTeX 命令名和符号名称表，迁移 ASCII 规范化、整串命令名优先、LaTeX 大小写合并、分组码精确/前缀查询、结果去重和 200 行上限。`msime-core` 增加 `input_symbol_query` wire 方法，保留 Emoji 来源。

本切片只接管无状态符号查询。混排符号定位、双拼转换和输入会话的 `S` 模式接收仍由底层引擎维护。

## Alternatives considered

继续让 Go 通过 Rust 查询表可以避免复制三张小表，但会保留不必要的 Rust 查询依赖，因此不采用。

一次迁移混排候选定位和双拼会话可以减少更多 Rust，但需要同步词库候选位置和方案配置，超出固定表查询边界。

## Consequences

Go core 可以独立完成符号分组、LaTeX 命令名和整串符号名称查询，数据编译期内嵌，不读文件、不读词库和不访问网络。真实符号会话和混排定位仍需后续接线，未运行 Rust/native 构建、真实动态库或设备验收。
