# Agent Note: Go 接管网址模式候选读取

Status: implemented

## Problem

网址长度守卫和补全规则已经在 Go core 中具备独立实现，但真实网址模式的兜底行、邮箱后缀和顶级域名候选仍由 Rust 读取。Go owner 只能拦截输入上限，不能提供当前候选行。

## Decision

扩展 `urlSession` 的 `Candidate` 读取。网址模式的第 0 行由 Go 返回当前预编辑兜底文本，后续行按既有顺序合并 Go 邮箱后缀和顶级域名补全，全部标记为 `SourceFallback`。代次、候选计数、未知行和完整候选 JSON 继续委托底层会话。

## Alternatives considered

在 Go 中复制完整网址状态机和提交逻辑会同时改动光标、候选选择、结束标点和提交来源，超出当前候选读取边界，因此不采用。

只保留长度守卫会让已经迁移的补全规则仍在真实候选读取时回到 Rust，因此不满足这一切片。

## Consequences

Go 现在能为真实网址模式提供兜底、邮箱和顶级域名候选，Rust 继续维护网址进入、编辑、代次、选择和提交。候选顺序复用既有 Go 规则，未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
