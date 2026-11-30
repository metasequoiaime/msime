# Agent Note: 插件 @ 名单迁到 Go 路由

Status: implemented

## Problem

`plugins` 是一个复合 wire 方法。目录扫描、插件导入、编辑器保存和脚本授权仍依赖 Rust 的插件服务，不能把整个方法直接切到 Go。`load_mentions` 与 `save_mentions` 只读写 `<state_root>/plugins/mentions.json`，但它们仍受私有目录、跨语言锁、原子替换、格式版本和用户文本校验约束。

## Decision

Go 在六个平台接管 `plugins` 方法，并在处理器内按 `action.operation` 分流。`load_mentions` 和 `save_mentions` 使用 `core/plugins/mentions`，复用 Go 的私有存储、文件锁、有界读取和文本校验，保持 Rust 的 `format_version=1`、`mentions.json`、`mentions.lock`、字段顺序、1000 条上限、UTF-16 长度、拼音和手机号规则。其他插件操作继续通过同一个 Rust fallback 返回，因此目录、导入、删除、编辑器和脚本授权的现有能力不变。

Go 将名单错误映射为 Rust 页面契约使用的 `mention_invalid`、`mention_format`、`mention_storage` 和 `storage`。缺失的名单文件按空数组处理，保存通过私有目录句柄持独占锁并原子发布新文档。

## Alternatives considered

- **把整个 `plugins` 方法切到 Go。** 这样路由表更简单，但会让尚未迁移的插件目录、归档校验和脚本授权失去 Rust 实现，不能接受。
- **继续让所有 `plugins` 操作走 Rust。** 这样不需要新的 Go 存储层，但会留下一个已有明确边界、可独立验证的用户状态操作，延后 Engine 以外宿主逻辑的迁移。

## Consequences

新增 Go 侧名单存储包和复合路由处理器，Rust 与 Go 进程可以继续共享同一份名单文件和锁。路由测试覆盖六个平台、名单保存与读取，以及未迁移的 `catalog` 回退 Rust。插件其余操作仍是 Rust 路由内的下一步迁移对象。
