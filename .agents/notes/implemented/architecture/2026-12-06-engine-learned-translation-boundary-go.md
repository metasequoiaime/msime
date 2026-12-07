# Agent Note: 已学习释义非英文边界迁到 Go

Status: implemented

## Problem

已学习释义请求的非英文目标语言在 Engine 中经过完整的请求解析后直接返回空结果，不读取数据库。Go 路由因此为一个确定性短路保留了不必要的 Rust 调用。

## Decision

Go `engine-go` 在 `LearnedTranslation` 中先解析并验证非英文目标语言请求，验证通过后直接返回同样的 `{generation, translations: [], saved: 0}`。英文目标语言和所有需要读取或写入已学习释义数据库的请求继续调用 ABI 1.11 的 Engine 函数。

Go 不复制英文释义资格判断、简繁回查、格式化、文件锁或 SQLite 写入逻辑。请求不完整、格式不确定或目标语言为英文时交给旧 Engine 保持原错误和业务语义。

## Alternatives considered

- **把所有已学习释义读写迁到 Go。** 这会复制 Engine 的数据库、锁和简繁回查规则，越过唯一数据 owner 边界，因此没有采用。
- **继续把非英文短路交给 Rust。** 这样 Go 无法拥有不依赖数据库的确定性路径，保留了不必要的跨语言调用，因此没有采用。

## Consequences

非英文空结果短路由 Go 负责，英文读写仍由 Engine 负责，ABI 不变。后续如果增加新的目标语言，必须同步更新 Go 短路白名单和 Engine 支持语言集合。验证覆盖 Go 全量测试、`vet`、`race`、边界单测、笔记门禁和差异检查。
