# Agent Note: Go 接管 `@` 模式内置地名会话候选

Status: implemented

## Problem

`@` 模式的用户名单候选已经由 Go 生成，但启用 `local_modes.mention_places` 时仍把整行候选读取交给 Rust。地名表是编译期固定数据，不依赖词库文件、数据库或输入状态机，这条回退让同一个 Go 会话在设置开关后重新进入 native engine 查询。

此前的[@ 模式名单会话候选读取](2026-12-07-go-mention-session-candidates.md)有意把地名目录留在 Rust，本次目标把这个边界继续收窄。

## Decision

将 Engine 使用的 `places.tsv` 原样编译进 `core/input/mention`，Go 在首次查询时解析地名、无声调拼写、首字母索引和上级行政区映射。查询保持 Engine 的源表顺序、完整拼写优先、首字母或完整拼写前缀随后、用户名单同名去重和最多 18 行限制。地名候选的 `Annotation` 使用上级行政区名称，省级条目为空。用户名单继续排在地名前面，用户名单已经提供同名地名时不再追加第二行。

`mentionSession` 在 `mention_places` 开启时调用同一份 Go 查询。当查询结果数量与当前视图候选计数一致时，`CandidatesJSON` 也投影相同的用户名单和地名行，并保留代次、座位索引、代码、释义和高亮行。数量不一致时回退底层会话。输入状态、候选代次、选择和提交仍由底层会话维护。`Reload` 成功后同步 Go 侧的 `mention_places` 开关，`SetTables` 继续只更新用户名单快照，固定地名表不随用户表变化。

固定表的来源、提交和 WTFPL 许可继续由现有 `resources/dictionary-sources.lock.json`、`docs/third-party.md` 和许可证文件说明，不新增运行时文件或网络读取。

## Alternatives considered

继续把启用地名的请求交给 Rust 可以避免复制 3302 行固定表，但会保留本次已经能独立迁移的查询依赖，也使 Go 会话在开关变化后重新进入 native engine，因此不采用。

在 Go 中只读取地名表而不接入 `mentionSession` 可以先提供无状态查询，但真实输入仍会走 Rust，不能减少用户实际按键路径上的 native 查询，因此不采用。

无条件重建完整候选快照可以一次替换更多入口，但会复制代次、座位、权重和扩展字段契约，因此只在 Go 查询结果与视图数量一致时投影，其他情况保留底层快照。

## Consequences

Go 输入会话在用户名单和内置地名两种 `@` 模式下都能生成单行候选和完整候选快照，并保留地名上级行政区释义。偏好重载后 Go 与底层会话使用同一份地名开关。Rust 仍保留 `@` 状态机、候选代次和提交 owner，固定地名表暂时在 Rust 与 Go 各保留一份，更新上游地名数据时必须同步两处并用顺序与候选差分测试复核。
