# Agent Note: 基础皮肤目录主题解析移除 Rust 回退

Status: implemented

## Problem

桌面 Go 核心已经能解析无皮肤包主题和 Linux catalog 条目，但带 `skins_directory` 的 `resolve_theme` 请求始终调用 Rust。基础清单本身已经由 Go `core/skin/catalog` 读取，继续把这类请求交给 Rust 会让同一份基础清单在 Go 和 Rust 间保留两条业务路径。

此前的[主题解析 Go 路由](../feature/2026-11-19-resolve-theme-go-route.md)保留目录回退，理由是 Go 尚未覆盖高级清单、图片安全校验和 Windows 版式继承。本次只收窄已由 Go 完整支持的基础清单范围，不改变高级清单的边界。

## Decision

`resolve_theme` 在 `skins_directory` 指向基础清单时调用 `catalog.LoadBasic`，把 `SkinSummary` 的布局、明暗候选配色、canvas 面板配色和已解析版式转换成现有 Go 主题包模型，再复用同一个 `resolveThemeValue`。基础清单不存在、损坏或不匹配当前皮肤槽位时，主题按没有皮肤包继续解析，与 Rust 忽略加载失败的行为一致。

Go 扫描器遇到尚未覆盖的高级清单时仍把原始请求交给 Rust。目录和 `package` 同时出现、目录不是绝对路径时由 Go 返回与 Rust 一致的参数错误。显式 `MSIME_CORE_ROUTE=resolve_theme=rust` 仍可整方法回退。

## Alternatives considered

- **继续让所有 `skins_directory` 请求回退 Rust** — 可以避免基础清单的边界转换，但会让 Go 已拥有的清单解析能力无法覆盖真实桌面目录，因此没有继续采用。
- **把高级清单、图片校验和 Windows 版式继承一起迁到 Go** — 这会复制尚未完成的 manifest 和资源安全规则，超出本切片的可验证范围，因此保留高级清单的 Rust owner。
- **只在目录扫描入口复用 Go，主题解析仍调用 Rust** — 会让主题解析再次读取同一目录，且 Go 扫描结果无法成为主题解析的输入，因此没有采用。

## Consequences

基础皮肤包的桌面主题解析不再依赖 Rust caller，Go 缺少 Rust transport 时也能完成这条路径。高级清单、图片和其他尚未迁移的皮肤能力继续由 Rust 提供，移动端和显式 Rust 路由不变。回归测试覆盖基础清单走 Go、高级清单保留 Rust，以及基础包颜色进入最终主题结果。
