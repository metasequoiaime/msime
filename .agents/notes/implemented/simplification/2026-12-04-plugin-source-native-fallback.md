# Agent Note: 收窄插件来源的原生回退

Status: implemented

## Problem

插件来源读取已经由 Go 完成文件预算、清单和内容校验，但目录中的符号链接、子目录、非普通文件和非 UTF-8 文件名仍以 `ErrNeedsNative` 回退 Rust。它们不需要 Engine 或平台原生 API，导致同一份无效来源在不同路径使用两套诊断边界。

## Decision

`plugins.Reader` 在打开文件前使用 `Lstat` 核对目录成员。符号链接、子目录、非普通文件和非 UTF-8 文件名直接返回 `plugin_invalid`，并保留原子导入不会创建插件目录的行为。ZIP 中脚本模块校验仍保持 Engine 边界。ZIP 反斜杠路径和成员字符集边界随后由[归档路径边界](2026-12-05-plugin-archive-path-boundary.md)接管。

## Alternatives considered

- **继续回退 Rust。** 可以保留原来的细分诊断，但 Go 已能确定这些来源不满足插件规则，继续回退会让已迁移的导入路径依赖 Rust。
- **把所有 ZIP 路径都强制按 Go 规则规范化。** 这会改变 Windows 与 Unix 对反斜杠路径的既有差异，因此只收窄无平台依赖的目录来源检查。

## Consequences

普通目录来源的无效文件类型由 Go 稳定拒绝，Rust 回退范围缩小到脚本模块和平台路径或字符集边界。新增测试覆盖符号链接和子目录，已有插件包、服务层和目录行为测试继续通过。
