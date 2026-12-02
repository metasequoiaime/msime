# Agent Note: 插件导入无效动作收敛到 Go

Status: implemented

## Problem

插件 `import` 和 `import_helpcode_table` 已有 Go 解析与处理路径，但动作字段类型错误、操作名不匹配或导入源路径不是绝对路径时仍会回退 Rust。无效请求因此绕过 Go 的共享参数边界。

## Decision

插件导入动作在共享路由层先检查 JSON 形状、操作名和路径约束。检查失败统一返回 `invalid`，不创建存储，也不调用 Rust。合法但需要原生脚本能力的插件包继续保留 Rust fallback，Go 已能处理的包继续走 Go。

## Alternatives considered

- **继续把形状错误交给 Rust。** 这会让相同的无效请求在不同宿主得到不同错误，并允许未迁移 owner 读取本应由 Go 拒绝的数据，因此没有采用。
- **把所有插件导入都强制到 Go。** 脚本包仍需要原生验证能力，强制切换会丢失现有安全边界，因此只收窄明确无效请求。

## Consequences

插件导入的无效参数由 Go 稳定拒绝，合法原生脚本导入仍维持 Rust owner，现有 Go 包导入和帮助码表替换行为不变。
