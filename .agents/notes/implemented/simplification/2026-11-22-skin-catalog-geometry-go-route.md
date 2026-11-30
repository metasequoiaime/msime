# Agent Note: 候选皮肤几何清单由 Go 扫描

Status: implemented

## Problem

候选皮肤目录扫描已经在 Go 中实现了 `candidate_window` 的公共几何、横排几何和竖排几何字段，但 `unsupportedManifest` 仍把 `candidate_window.geometry` 标记为 Rust-only。这个遗留边界让包含该键的清单放弃 Go 扫描，几何字段的实际解析能力也没有完整反映在迁移边界中。

## Decision

Go 扫描器移除 `geometry` 的 Rust-only 标记，继续使用现有的 `scanGeometry` 读取 `[candidate_window]`、`[candidate_window.horizontal]` 和 `[candidate_window.vertical]` 下的直接字段。长度、数值、布尔值、箭头样式和四向内边距的范围与展开规则保持和 Rust `read_geometry` 一致。

Rust 的清单读取同样从 `candidate_window` 表直接读取这些字段，因此这次调整没有新增另一种清单结构。Rust 未使用的同名未知键继续被忽略，Go 也不会把它误解释成几何字段。

## Alternatives considered

继续保留 Rust fallback 可以避免改变支持状态，但会让已有的 Go 解析能力无法覆盖完整的几何清单边界，并延长双实现维护时间。没有选择它。

## Consequences

合法的候选窗几何清单可以由 Go 完成扫描，非法范围仍以目录问题返回，不会静默交给 Rust。回归测试覆盖所有几何字段、方向版式以及长度、数值、布尔值、枚举和内边距的非法输入。
