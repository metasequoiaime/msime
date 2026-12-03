# Agent Note: 本地皮肤目录扫描入口迁到 Go

Status: implemented

## Problem

`skin_catalog` 和 `skin.catalog` 是本地皮肤清单读取入口，Go 已经有完整的目录数据类型和候选宿主投影，但扫描入口仍全部绕过 Go。iOS 已通过 `msime_client_skin_catalog` 使用同一目录契约，路由表此前未覆盖 iOS。

## Decision

`skin_catalog` 和 `skin.catalog` 直接调用 `catalog.Scan`。Go 读取基础清单、候选布局、画布、工具栏、资源和[旧图片的兼容计费](../simplification/2026-11-22-skin-preview-go-route.md)，单包错误进入 `issues`。本地资源、样式表、导入和主题解析共用 `catalog.Load`。Linux 向 IBus 和 Fcitx5 发布运行时选项时也直接扫描本地皮肤。`skin_catalog` 在 iOS 也路由到 Go，`skin.catalog` 保持现有桌面范围。两个目录方法保留路由层的显式回滚。

## Alternatives considered

- 扫描时继续把旧图片转给 Rust。这样单个旧资源会让 Go 重新读取整个目录，并使依赖本地目录的删除和主题解析同时需要 Rust。
- 在各个宿主界面自行解析 TOML。会重新复制目录排序、字段校验与路径安全规则。

## Consequences

同一份 Go 扫描器服务目录、包详情及资源入口。Go 测试直接执行 Rust 目录、社区和 Windows 共用的 240 条 `client_dialect.json` 用例，核对每条接受或拒绝、拒绝原因以及声明的基底。带大图、坏帧和旧预览的包另有行为测试。[候选皮肤编辑器](../feature/2026-11-20-candidate-skin-editor-go-route.md)在目录扫描之外还检查完整像素数据与分享规则。iOS 的目录调用继续可以逐方法回退到 Rust。

## Verification

- `go test ./core/skin/... ./core/svc ./core/router/...`
- `pnpm run verify-notes`
- `git diff --check`
