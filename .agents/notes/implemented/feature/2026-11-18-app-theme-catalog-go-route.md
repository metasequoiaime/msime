# Agent Note: 应用主题目录迁到 Go

Status: implemented

## Problem

`app_theme_catalog` 仍由 Rust host-api 返回。应用主题的五个 ID、四季种子色、浅深色派生色和选择器目录没有 Go 生产实现，设置进程仍依赖 Rust 业务代码。

## Decision

在 `core/theme/app.go` 实现应用主题 ID、四季、种子色、颜色派生、目录和按月份解析。水杉四季在目录中固定使用秋季预览，固定主题保留各自季节、`seasonal` 标志、浅色和深色字段。`core/svc/theme.go` 注册 `app_theme_catalog` 和 `resolve_app_theme`，在 macOS、Linux、Windows 默认路由到 Go，并保留逐方法 Rust 回退。

深色 `on_accent` 继续使用 Rust 的 25% 黑色混合和偶数舍入规则，浅色默认白色，种子显式指定的颜色优先。目录和解析都只做纯计算，不访问文件或网络。

## Alternatives considered

- **只把 Rust catalog 的 JSON 固定复制到 Go**：可以减少实现量，但颜色种子和派生规则会出现两份真源，后续解析方法会继续依赖 Rust。
- **把应用主题并入全局主题枚举**：两者存储和用途不同，合并会改变现有模型边界和调用方契约。

## Verification

- `core/theme` 测试覆盖五个主题、季节字段、秋季预览、浅深色派生色和序列化。
- `core/svc` 测试覆盖 app theme catalog、按月份解析和颜色 envelope。
- Router 入口测试覆盖 Go 目录、解析、Rust 逐方法回退和 `dispatch.describe` 注册。
- Go 1.27.3 下主题、svc、router race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面和移动设置进程可由 Go 提供应用主题目录和按月份解析。全局主题解析也已在六个平台复用同一 Go handler，显式回退保持不变。

## Existing notes audit

检索 `app_theme_catalog`、`AppTheme`、四季种子和 `resolve_app_theme` 相关笔记，没有发现需要覆盖的旧决定或冲突提案。本片与全局 `theme_catalog` 迁移分开记录，两个目录继续使用各自模型。
