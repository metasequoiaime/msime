# Agent Note: Go 接管 `@` 模式名单会话候选读取

Status: implemented

## Problem

`@` 模式的本机名单匹配规则可以脱离词库查询，但真实输入会话仍由 Rust 生成名单候选。Go 会话因此还不能独立处理用户提供的联系人名单。

## Decision

新增 `core/input/mention` 查询包和 `mentionSession` 包装器，并在两个输入注册表工厂中接入。包装器在空闲 `@` 派发前复用 `local_modes.mention` 门禁，从 `InputView.EditingText` 去掉 `@`，读取初始或更新后的 `mention_entries`，按完整拼音和首字母生成精确及前缀候选。启用 `local_modes.mention_places` 时保守委托底层，因为地点目录仍由 Rust 持有。`SetTables` 同步 Go 侧名单，完整候选 JSON、候选代次、输入状态机、选择和提交继续委托底层。

## Alternatives considered

复制内置地点目录到 Go 可以覆盖地点候选，但会引入大块数据、许可证和排序同步，且本次目标是本机名单边界，因此不采用。

只迁移无状态查询而不接入注册表不能影响真实输入会话，无法减少实际候选读取对 Rust 的依赖，因此不采用。

## Consequences

Go 现在能为不含内置地点的真实 `@` 模式会话执行入口门禁并生成用户名单候选，地点开启时保持 Rust 完整路径。名单更新通过现有表快照入口同步，地点目录和底层候选快照仍未迁移。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
