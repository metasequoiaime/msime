# Agent Note: 收窄插件归档路径的原生回退

Status: implemented

## Problem

插件来源读取已经由 Go 完成 ZIP 预算、成员类型、清单和内容校验，但 ZIP 成员名含反斜杠或不是 UTF-8 时仍返回 `ErrNeedsNative`。这让不需要 Engine 的路径判断继续依赖 Rust，也使同一份归档在不同平台的处理边界不完整。

## Decision

`core/plugins` 在 Go 内核对 ZIP 成员名的 UTF-8 和平台路径组件。非法 UTF-8 直接返回 `plugin_archive`。反斜杠按宿主平台解释，Unix 保留为文件名字符并由既有文件名校验拒绝，Windows 与 `/` 一样作为路径分隔符。绝对路径、盘符和 `..` 仍在平台解析前统一拒绝。脚本模块校验和其他仍未迁移的内容类型继续保持 Engine 边界。

这部分决定接续并收窄了[插件来源的原生回退](2026-12-04-plugin-source-native-fallback.md)，原笔记中保留 ZIP 反斜杠与字符集回退的理由已由本决定取代。

## Alternatives considered

- **继续返回 `ErrNeedsNative`。** 这能保留旧边界，但路径安全和归档格式判断不需要原生能力，Go 导入会对这些输入停在 `engine_unavailable`。
- **所有平台都把反斜杠规范化成 `/`。** 这会改变 Unix 下反斜杠文件名的既有拒绝规则，也不符合 Windows `Path::components` 的分隔符语义，因此按宿主平台解析。

## Consequences

普通归档路径和非法编码归档名不再要求 Rust 回退，导入前不会创建插件目录。Windows 和 Unix 保留 Rust 原实现的路径组件差异，既有脚本模块校验与内容类型边界不变。测试覆盖 Windows 反斜杠分隔符、Unix 文件名拒绝和非法 UTF-8 成员名。
