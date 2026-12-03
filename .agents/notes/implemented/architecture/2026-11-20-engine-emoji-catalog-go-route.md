# Agent Note: Engine 表情目录查询接入 Go

Status: implemented

## Problem

`emoji_catalog_request` 仍由 host-api Rust 直接解析请求并读取 Engine 的 `msime-others.db`。设置页和桌面面板已经由 Go 路由管理，继续让这个入口停在 Rust 会让本地表情目录成为 Go 路径上的剩余宿主调用。

## Decision

Engine C ABI 增加 1.6 的表情目录 JSON 接口。查询、分页游标、分类列表和符号父分类仍由 Engine 读取数据库，Go 只负责 wire 参数边界和响应信封。插件符号组继续由 host-api 的插件目录读取路径提供回退，因为它不属于 Engine 资源数据库。

## Alternatives considered

- **让 Go 直接打开 `msime-others.db`** — 会在 Go 中复制 Engine 的 SQLite schema、分页去重和文件替换边界，因此没有采用。
- **把整个 `emoji_catalog_request` 保留在 Rust** — 能避免 ABI 变更，但 Go 路由仍无法接管本地目录查询，和其它 Engine 冷路径迁移不一致，因此没有采用。

## Consequences

- Go 默认接管本地表情目录查询，Engine 仍是资源数据库的唯一所有者。
- 带插件符号组的请求继续保留 Rust fallback，避免在这一切片复制插件清单解析。
- Engine ABI 次版本升到 1.6，旧的 1.5 库会由 Go binding 报不支持并回到旧 host-api 路径。

iOS 的路由范围扩展见[2026-12-03 iOS 表情目录入口迁移](2026-12-03-ios-emoji-catalog-go-route.md)。
