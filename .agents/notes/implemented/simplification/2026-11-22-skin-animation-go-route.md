# Agent Note: 候选窗动画清单由 Go 扫描

Status: implemented

## Problem

Go 的 `SkinAnimation` 类型已经覆盖 Rust 清单输出，但基础皮肤扫描仍把 `[animation]` 整体标记为 Rust-only，并把所有包的动画值固定成关闭。这样 schema 2 的默认动效和清单显式覆盖都无法由 Go 扫描得到。

## Decision

Go 扫描器读取 `[animation]` 的三个预设、`duration_ms`、`stagger_ms` 和显式声明标记。schema 2 缺省值沿用 Rust 的 `fade_scale`、`fade`、`spring`、180 毫秒和 14 毫秒，schema 1 缺省值保持关闭。schema 1 显式写动画、未知预设、错误类型和越界时长都由 Go 返回清单错误。

带 `toolbar` 图片模式的清单仍留在 Rust-only 边界，动画迁移不改变图片资源和帧预算的责任范围。

## Alternatives considered

继续把所有动画清单交给 Rust 可以避免重复校验，但会让 Go 已有类型无法表达 schema 2 的实际默认值，也不能继续收窄迁移边界。没有选择它。

## Consequences

Go 基础扫描能完整保留动画字段和 Rust 的默认、声明及校验语义。图片工具栏、背景、预览和画布资源仍需分别迁移，不能把本切片视为完整皮肤清单迁移。
