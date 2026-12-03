# Agent Note: 主题目录查询迁到 Go

Status: implemented

## Problem

`theme_catalog` 仍由 Rust host-api 直接调用共享主题表。Go 已经有完整的主题枚举、内置调色板和 Rust bridge 对照测试，但生产 svc 没有接入这份目录。

## Decision

把原来只存在于 `core/theme/catalog_test.go` 的目录构造提升为 `theme.CatalogFor`，由 `core/svc/theme.go` 根据编译目标选择宿主平台并返回同样的 `{themes, default}` envelope。`theme_catalog` 在 macOS、Linux 和 Windows 默认走 Go，环境变量仍可逐方法回退 Rust。目录顺序、平台过滤、标题和五套内置调色板继续由 `core/theme` 的共享表拥有。

## Alternatives considered

- **继续从测试夹具复制一份目录构造**：可以保持生产代码不动，但业务调用仍无法使用 Go 主题表，且会形成测试和生产两份逻辑。
- **让 svc 自己拼接主题字段**：会把主题模型和序列化细节带进 wire 层，破坏现有 `core/theme` 边界。

## Verification

- `core/theme` 原有主题表和 Rust bridge 对照测试继续通过。
- 新增 svc envelope 测试和真实 Router Go/Rust 回退测试。
- Go 1.27.3 下 `go test -race ./core/theme ./core/svc ./core/router`、`go vet`、Windows 交叉编译、`pnpm run verify-notes` 和 `git diff --check` 通过。

## Consequences

桌面和移动设置进程都可以由 Go 直接提供主题目录，Rust 仍保留显式回退。移动端扩展使用 `core/theme.CatalogFor` 已有的 iOS/HarmonyOS 平台表，不改变主题默认值。

## Existing notes audit

检索 `theme_catalog`、`CatalogEntry`、`theme catalog` 和主题 provider 相关笔记，没有发现需要更新的旧决定或冲突提案。本片沿用 `core/theme` 已有的 Rust bridge 对照边界。
