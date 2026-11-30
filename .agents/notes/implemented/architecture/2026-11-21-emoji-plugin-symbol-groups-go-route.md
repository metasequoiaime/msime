# Agent Note: 插件符号集查询接入 Go

Status: implemented

## Problem

`emoji_catalog_request` 的本地表情目录查询已经由 Go 路由接入 Engine，但 `list_plugin_symbol_groups` 仍调用 Rust host-api。这样同一个入口在插件符号集请求上继续绕过 Go，插件清单的读取规则也无法与已迁移的 Go 插件模块复用。

此前的 [Engine 表情目录 Go 路由笔记](2026-11-20-engine-emoji-catalog-go-route.md) 保留 Rust fallback，是因为当时 Go 还没有这条插件清单解析路径。

## Decision

Go 在 `core/plugins/symbols` 中读取 `<plugins>/symbol_set/<id>/plugin.toml`，按 Rust 的数据包契约校验清单和目录，再返回 `PluginSymbolGroup` 的同形 JSON。包按清单名和 id 排序，组保留清单顺序。缺少 `plugins` 时返回空数组，相对插件路径和相对资源路径拒绝请求。

清单读取复用[插件包快照加载器](2026-11-22-plugin-source-import-go.md)，从打开的目录读取，和安装共用文件及内容校验；目录、普通文件、符号链接、硬链接和清单大小沿用共享存储规则。未知字段、权限、组数量、项目数量、标题、关键词和项目文本的限制与 Rust 保持一致。普通 Engine 表情查询继续使用注入的 `EmojiCatalogEngine`，未注入时返回 `host_unavailable`。

## Alternatives considered

- **继续由 Rust fallback 读取插件组**：实现改动最小，但会让已经由 Go 接管的入口保留一个不必要的 Rust 分支，也无法验证 Go 对插件清单契约的独立实现，因此没有采用。
- **在 `core/svc` 内复制插件清单解析**：可以避免新增包，但会把目录安全和清单校验从插件模块拆开，形成第二套实现，因此没有采用。

## Consequences

- `emoji_catalog_request` 的插件符号组查询在 Go 路由中完成，不需要 Engine 资源目录或 Rust host-api。
- Go 的查询与导入共用同一份清单和内容契约，Rust 尚未删除的实现通过共享夹具及实库对照检查。
- 这只迁移了插件符号组查询，其他插件操作以及尚未迁移的 Rust 路由仍然保留，整体 Rust 核心迁移尚未完成。
