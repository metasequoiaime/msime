# Agent Note: Go 接管临时英文首行候选读取

Status: implemented

## Problem

临时英文 `Y` 模式的首行只是用户原样输入的 Generated 候选，英文词典补全仍需底层资源。现有 Go 英文 owner 只处理数字吞键，首行读取仍回到 Rust。

## Decision

扩展 `englishSession` 的 `Candidate` 读取。在 `LocalModeTemporaryEnglish`、代次匹配且行号为 0 时，去掉不可编辑的 `Y` 前缀并返回原样文本的 `SourceGenerated` 行。其他行继续委托底层，以保留英文词典补全、排序和学习边界。

## Alternatives considered

复制英文词典读取和排序可以接管全部临时英文候选，但会重复数据库格式和词典行为，因此不采用。

只保留数字吞键守卫会让已经能独立判断的首行候选继续依赖 Rust，因此不满足这一片候选读取迁移。

## Consequences

Go 现在能为真实临时英文会话提供原样首行候选，英文词典补全、状态机、选择和提交仍由 Rust 维护。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
